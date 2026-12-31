package netplay

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/match"
)

// maxLinks bounds the connections a host serves at once, most of which can only
// be strangers that have yet to say hello.
const maxLinks = 32

// Refusals the engine does not know about, worded like its own.
const (
	reasonNoOpponent = "your opponent is not connected"
	reasonStale      = "the board changed before that move arrived"
)

// HostMatch is the hosting side of a network match. The host plays P1.
type HostMatch struct {
	listener net.Listener
	release  func() // called once every connection is closed
	timing   timing
	queue    match.Queue
	work     sync.WaitGroup
	done     chan struct{}

	mu      sync.Mutex // guards everything below, and orders events with messages
	series  *match.Series
	epoch   int
	links   map[*link]struct{} // every open connection
	peer    *link              // the seated opponent's; nil while disconnected
	token   string             // reclaims the seat; empty until someone first joins
	expiry  *time.Timer        // ends the match if the opponent stays away
	request game.Player        // who is waiting for an answer about a new round
	over    bool

	deadline *time.Timer // moves for a player whose time ran out long ago
	settled  time.Time   // when someone who skips no animation has seen every move
}

var _ match.Match = (*HostMatch)(nil)

// Host starts listening on all interfaces and returns at once. The match begins
// with a RoundStarted event when an opponent joins. Port 0 picks a free port.
// Both players have turnTime seconds for each turn, or no limit if it is 0.
func Host(name string, port, turnTime int) (*HostMatch, error) {
	return host(name, port, turnTime, defaultTiming)
}

func host(name string, port, turnTime int, t timing) (*HostMatch, error) {
	listener, err := net.Listen("tcp", ":"+strconv.Itoa(port))
	if isErrno(err, syscall.EADDRINUSE, wsaAddrInUse) {
		return nil, fmt.Errorf("Port %d is already in use on this device, perhaps by another match", port)
	}
	if err != nil {
		return nil, fmt.Errorf("Could not host on port %d: %w", port, err)
	}
	return hostOn(name, turnTime, listener, func() {}, t), nil
}

// Listener is a way for the opponent to reach the host other than a TCP port.
// Closing it keeps newcomers out; Release ends the accepted connections too.
type Listener interface {
	net.Listener
	Release()
}

// HostOn is Host for opponents who arrive through l, which the match takes over.
func HostOn(name string, turnTime int, l Listener) *HostMatch {
	return hostOn(name, turnTime, l, l.Release, defaultTiming)
}

func hostOn(name string, turnTime int, listener net.Listener, release func(), t timing) *HostMatch {
	h := &HostMatch{
		listener: listener,
		release:  release,
		timing:   t,
		done:     make(chan struct{}),
		series:   match.NewSeries([2]string{cleanName(name, game.P1), ""}, turnTime),
		epoch:    1,
		links:    make(map[*link]struct{}),
	}
	h.work.Go(h.accept)
	return h
}

// Port returns the TCP port the host listens on. It is not for use after HostOn.
func (h *HostMatch) Port() int { return h.listener.Addr().(*net.TCPAddr).Port }

// Connected reports whether an opponent has ever joined.
func (h *HostMatch) Connected() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.token != ""
}

// Done is closed once the match is over and its goodbye has been delivered or
// given up on. Wait for it briefly after Close when the program is about to
// exit, or the opponent will take the exit for a lost connection.
func (h *HostMatch) Done() <-chan struct{} { return h.done }

// Controls implements match.Match.
func (h *HostMatch) Controls(p game.Player) bool { return p == game.P1 }

// Submit implements match.Match.
func (h *HostMatch) Submit(at game.Pos) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.over {
		return
	}
	if h.peer == nil {
		h.queue.Push(match.MoveRejected{Reason: reasonNoOpponent})
		return
	}
	if err := h.play(game.Move{Player: game.P1, Pos: at}); err != nil {
		h.queue.Push(match.MoveRejected{Reason: err.Error()})
	}
}

// TimeUp implements match.Match.
func (h *HostMatch) TimeUp() {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch {
	case h.over:
	case h.peer == nil:
		h.queue.Push(match.MoveRejected{Reason: reasonNoOpponent})
	case h.series.State.Turn() == game.P1:
		h.playRandom()
	}
}

// RequestNewRound implements match.Match. It does nothing while the opponent is
// disconnected.
func (h *HostMatch) RequestNewRound() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.peer != nil {
		h.ask(game.P1)
	}
}

// AnswerNewRound implements match.Match. It does nothing if the request it
// answers has lapsed.
func (h *HostMatch) AnswerNewRound(accept bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.answer(game.P1, accept)
}

// Poll implements match.Match.
func (h *HostMatch) Poll() []match.Event { return h.queue.Drain() }

// Close implements match.Match. The opponent is told that we left.
func (h *HostMatch) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.queue.Drain()
	h.shut(codeLeft)
}

// play puts a move by either side through the engine and announces it.
func (h *HostMatch) play(m game.Move) error {
	played, err := h.series.Play(m)
	if err != nil {
		return err
	}
	h.announce(played)
	return nil
}

// playRandom moves for the player to move, who ran out of time.
func (h *HostMatch) playRandom() {
	if played, err := h.series.PlayRandom(); err == nil {
		h.announce(played)
	}
}

func (h *HostMatch) announce(played match.MovePlayed) {
	h.request = game.None
	h.queue.Push(played)
	h.peer.send(message{
		Type: msgPlayed, Epoch: h.epoch, Count: h.series.State.MoveCount(),
		Player: played.Move.Player, Cell: &played.Move.Pos, Hash: hashOf(h.series.State),
		Wins: played.Wins, Late: played.TimedOut,
	})
	if now := time.Now(); h.settled.Before(now) {
		h.settled = now
	}
	h.settled = h.settled.Add(animation(h.series.Waves))
	h.setDeadline()
}

// animation is the longest the interface takes to show a move that set off a
// number of waves.
func animation(waves int) time.Duration {
	// The first waves are slow and the later ones ever quicker.
	return 200*time.Millisecond + time.Duration(min(waves, 11))*360*time.Millisecond + time.Duration(waves)*100*time.Millisecond
}

// setDeadline gives the player to move their time. Each side runs its own clock,
// which starts once the player has seen the last move, and reports when it ends.
// The deadline is for a side that does not, such as a tablet showing another app.
func (h *HostMatch) setDeadline() {
	h.stopDeadline()
	if h.series.TurnTime == 0 || h.peer == nil || h.series.State.Turn() == game.None {
		return
	}
	wait := time.Until(h.settled) + time.Duration(h.series.TurnTime)*time.Second + h.timing.slack
	var deadline *time.Timer
	deadline = time.AfterFunc(wait, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		// A stopped timer may already have fired and be waiting for the lock.
		if h.deadline == deadline {
			h.playRandom()
		}
	})
	h.deadline = deadline
}

func (h *HostMatch) stopDeadline() {
	if h.deadline != nil {
		h.deadline.Stop()
		h.deadline = nil
	}
}

// ask records that a side wants a new round. If the other side already asked
// for the same thing, they agree.
func (h *HostMatch) ask(by game.Player) {
	switch h.request {
	case by:
	case by.Other():
		h.newRound()
	default:
		h.request = by
		if by == game.P1 {
			h.peer.send(message{Type: msgAsk})
		} else {
			h.queue.Push(match.NewRoundRequested{Rematch: h.series.State.Winner() != game.None})
		}
	}
}

func (h *HostMatch) answer(by game.Player, accept bool) {
	switch {
	case h.request != by.Other():
	case accept:
		h.newRound()
	default:
		h.request = game.None
		if by == game.P1 {
			h.peer.send(message{Type: msgDeclined})
		} else {
			h.queue.Push(match.NewRoundDeclined{})
		}
	}
}

func (h *HostMatch) newRound() {
	h.request = game.None
	h.epoch++
	h.queue.Push(h.series.NextRound())
	h.peer.send(message{Type: msgRound, Snapshot: h.snapshot()})
	h.settled = time.Now()
	h.setDeadline()
}

func (h *HostMatch) snapshot() *snapshot {
	s := h.series.Snapshot()
	return &snapshot{
		Epoch: h.epoch, Round: s.Round, Starter: s.Starter, Moves: s.Moves,
		Wins: s.Wins, Names: s.Names, Hash: hashOf(h.series.State), TurnTime: s.TurnTime,
	}
}

// end finishes the match for a reason of the network's rather than the user's.
func (h *HostMatch) end(reason, code string) {
	if h.over {
		return
	}
	h.queue.Push(match.Ended{Reason: reason})
	h.shut(code)
}

// shut releases everything, telling whoever is connected why.
func (h *HostMatch) shut(code string) {
	if h.over {
		return
	}
	h.over = true
	h.peer = nil
	h.request = game.None
	h.stopExpiry()
	h.stopDeadline()
	h.listener.Close()
	for l := range h.links {
		l.finish(message{Type: msgBye, Reason: code})
	}
	go func() {
		h.work.Wait()
		h.release()
		close(h.done)
	}()
}

func (h *HostMatch) stopExpiry() {
	if h.expiry != nil {
		h.expiry.Stop()
		h.expiry = nil
	}
}

func (h *HostMatch) accept() {
	for {
		conn, err := h.listener.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil { // such as running out of file descriptors
			time.Sleep(50 * time.Millisecond)
			continue
		}
		h.mu.Lock()
		if h.over || len(h.links) >= maxLinks {
			h.mu.Unlock()
			conn.Close()
			continue
		}
		l := newLink(conn, h.timing, &h.work)
		h.links[l] = struct{}{}
		h.mu.Unlock()
		h.work.Go(func() { h.serve(l) })
	}
}

// serve handles one connection for as long as it lasts. Each has a goroutine of
// its own from the start, so a silent stranger holds up nobody.
func (h *HostMatch) serve(l *link) {
	defer func() {
		l.drain()
		h.mu.Lock()
		delete(h.links, l)
		h.mu.Unlock()
	}()

	hello, err := l.receive(h.timing.handshake)
	if err == nil && (hello.Type != msgHello || hello.Game != magic) {
		err = protocolError("no hello")
	}
	if isProtocolError(err) {
		l.finish(refusal(codeInvalid))
		return
	}
	if err != nil {
		l.drop()
		return
	}
	if code := h.seat(l, hello); code != "" {
		m := refusal(code)
		if code == codeVersion && hello.Version == ProtocolVersion {
			m.Version++ // the client is from before the timer, and only this tells it so
		}
		l.finish(m)
		return
	}
	for {
		m, err := l.receive(h.timing.silence)
		if err == nil {
			err = h.handle(l, m)
		}
		if err != nil {
			h.lose(l, err)
			return
		}
	}
}

func refusal(code string) message {
	return message{Type: msgRefuse, Game: magic, Version: ProtocolVersion, Reason: code}
}

// seat gives the opponent's seat to a new connection or returns the code to
// refuse it with. Once taken, the seat belongs to the holder of the token.
func (h *HostMatch) seat(l *link, hello message) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch {
	case hello.Version != ProtocolVersion, h.series.TurnTime > 0 && !hello.Timer:
		return codeVersion
	case h.over:
		return codeUnknown
	case hello.Token != "":
		if subtle.ConstantTimeCompare([]byte(hello.Token), []byte(h.token)) != 1 {
			return codeUnknown
		}
	case h.token != "":
		return codeFull
	default:
		h.token = rand.Text()
		h.series.Names[1] = cleanName(hello.Name, game.P2)
	}
	if h.peer != nil {
		// The opponent noticed before we did that the old connection is dead.
		h.peer.drop()
	}
	h.stopExpiry()
	h.peer = l
	h.request = game.None
	h.queue.Push(h.series.Snapshot())
	l.send(message{
		Type: msgWelcome, Game: magic, Version: ProtocolVersion,
		Token: h.token, Snapshot: h.snapshot(),
	})
	h.settled = time.Now()
	h.setDeadline()
	return ""
}

// handle acts on a message from the seated opponent. Whatever it claims, the
// sender is P2.
func (h *HostMatch) handle(l *link, m message) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.peer != l {
		return nil
	}
	current := m.Epoch == h.epoch && m.Count == h.series.State.MoveCount()
	switch m.Type {
	case msgPing:
	case msgMove:
		if m.Cell == nil {
			return protocolError("move without a cell")
		}
		if !current {
			l.send(message{Type: msgRejected, Reason: reasonStale})
		} else if err := h.play(game.Move{Player: game.P2, Pos: *m.Cell}); err != nil {
			l.send(message{Type: msgRejected, Reason: err.Error()})
		}
	case msgTimeUp:
		// If the position is an old one, the move that replaced it is on its way.
		if current && h.series.TurnTime > 0 && h.series.State.Turn() == game.P2 {
			h.playRandom()
		}
	case msgAsk:
		if current {
			h.ask(game.P2)
		}
	case msgAnswer:
		if current {
			h.answer(game.P2, m.Accept)
		}
	case msgResync:
		l.send(message{Type: msgRound, Snapshot: h.snapshot()})
		if h.request == game.P1 { // the snapshot made the client forget it
			l.send(message{Type: msgAsk})
		}
	case msgBye:
		h.end(farewell(h.series.Names[1], m.Reason), codeLeft)
	default:
		return protocolError("unexpected message")
	}
	return nil
}

// lose reacts to the failure of a connection. A network failure leaves the seat
// open for its owner; a peer that talks nonsense would only do so again.
func (h *HostMatch) lose(l *link, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.peer != l { // replaced, or already saying goodbye
		return
	}
	name := h.series.Names[1]
	if isProtocolError(err) {
		h.end(nonsense(name), codeInvalid)
		return
	}
	l.drop()
	h.peer = nil
	h.request = game.None
	h.stopDeadline()
	h.queue.Push(match.ConnectionLost{Reason: "Lost the connection to " + name})

	var expiry *time.Timer
	expiry = time.AfterFunc(h.timing.grace, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		// A stopped timer may already have fired and be waiting for the lock.
		if h.expiry == expiry {
			h.end(name+" did not come back", codeLeft)
		}
	})
	h.expiry = expiry
}

func isProtocolError(err error) bool {
	var p protocolError
	return errors.As(err, &p)
}

// farewell explains a goodbye from the named player.
func farewell(name, code string) string {
	if code == codeInvalid {
		return "The match with " + name + " broke down because the two games did not understand each other"
	}
	return name + " left the match"
}

func nonsense(name string) string { return farewell(name, codeInvalid) }
