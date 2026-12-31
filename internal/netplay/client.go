package netplay

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"syscall"
	"time"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/match"
)

// maxResyncs is how many times in a row the mirror may be repaired without a
// single move applying cleanly in between.
const maxResyncs = 2

// ClientMatch is the joining side of a network match. The client plays P2.
type ClientMatch struct {
	dial    func(context.Context) (net.Conn, error)
	release func() // called once every connection is closed
	stray   error  // what to say if whatever answers is not a host
	name    string
	timing  timing
	queue   match.Queue
	work    sync.WaitGroup
	done    chan struct{}
	ctx     context.Context // cancelled when the match is over
	cancel  context.CancelFunc

	mu        sync.Mutex // guards everything below, and orders events with messages
	link      *link      // nil while disconnected
	token     string
	hostName  string
	state     *game.State // mirrors the host's
	epoch     int
	request   game.Player // who is waiting for an answer about a new round
	resyncing bool        // the mirror is wrong until the next snapshot
	resyncs   int
	over      bool
}

var _ match.Match = (*ClientMatch)(nil)

// Join connects to a host and blocks until the match has begun, the attempt
// failed or ctx is cancelled, which can take a moment if the host has to be
// told; ctx has no influence afterwards. The port may be left out of addr.
// Errors, other than ctx's own, are meant for the player.
func Join(ctx context.Context, name, addr string) (*ClientMatch, error) {
	return join(ctx, name, addr, defaultTiming)
}

func join(ctx context.Context, name, addr string, t timing) (*ClientMatch, error) {
	addr, err := normaliseAddr(addr)
	if err != nil {
		return nil, err
	}
	return joinVia(ctx, &ClientMatch{
		dial: func(ctx context.Context) (net.Conn, error) {
			dialer := net.Dialer{Timeout: t.dial}
			conn, err := dialer.DialContext(ctx, "tcp", addr)
			if err != nil && ctx.Err() == nil {
				err = explainDial(addr, err)
			}
			return conn, err
		},
		release: func() {},
		stray:   fmt.Errorf("Something answered at %s, but not a Chain Reaction host: check the address and port", addr),
		name:    name, timing: t,
	})
}

// Dialer is a way to reach the host other than a TCP address. Dial keeps trying
// until ctx is done, and is called again if the connection is lost. Release
// ends the connections it made.
type Dialer interface {
	Dial(context.Context) (net.Conn, error)
	Release()
}

// JoinVia is Join for a host reached through d, which the match takes over even
// if joining fails.
func JoinVia(ctx context.Context, name string, d Dialer) (*ClientMatch, error) {
	return joinVia(ctx, &ClientMatch{
		dial: d.Dial, release: d.Release,
		stray: errors.New("The other side answered, but not as a Chain Reaction host: ask for a new invite"),
		name:  name, timing: defaultTiming,
	})
}

// joinVia starts a match described by the fields that stay the same throughout.
func joinVia(ctx context.Context, c *ClientMatch) (*ClientMatch, error) {
	c.name = cleanName(c.name, game.P2)
	c.done = make(chan struct{})
	l, welcome, err := c.connect(ctx)
	if err != nil {
		c.work.Wait()
		c.release()
		return nil, err
	}
	c.ctx, c.cancel = context.WithCancel(context.Background())
	if err := c.resume(l, welcome); err != nil {
		c.cancel()
		l.drop()
		c.work.Wait()
		c.release()
		return nil, c.stray
	}
	c.work.Go(func() { c.run(l) })
	return c, nil
}

// Done is closed once the match is over and its goodbye has been delivered or
// given up on. Wait for it briefly after Close when the program is about to
// exit, or the opponent will take the exit for a lost connection.
func (c *ClientMatch) Done() <-chan struct{} { return c.done }

// Controls implements match.Match.
func (c *ClientMatch) Controls(p game.Player) bool { return p == game.P2 }

// Submit implements match.Match.
func (c *ClientMatch) Submit(at game.Pos) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.over {
		return
	}
	if c.link == nil {
		c.queue.Push(match.MoveRejected{Reason: reasonNoOpponent})
		return
	}
	c.sendAtPosition(message{Type: msgMove, Cell: &at})
}

// TimeUp implements match.Match.
func (c *ClientMatch) TimeUp() {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case c.over:
	case c.link == nil:
		c.queue.Push(match.MoveRejected{Reason: reasonNoOpponent})
	default:
		c.sendAtPosition(message{Type: msgTimeUp})
	}
}

// RequestNewRound implements match.Match. It does nothing while the host is
// disconnected.
func (c *ClientMatch) RequestNewRound() {
	c.mu.Lock()
	defer c.mu.Unlock()
	// A repeat could arrive after the answer and pass for a new request.
	if c.link != nil && c.request != game.P2 {
		c.request = game.P2
		c.sendAtPosition(message{Type: msgAsk})
	}
}

// AnswerNewRound implements match.Match. It does nothing if the request it
// answers has lapsed.
func (c *ClientMatch) AnswerNewRound(accept bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.request == game.P1 {
		c.request = game.None
		c.sendAtPosition(message{Type: msgAnswer, Accept: accept})
	}
}

// Poll implements match.Match.
func (c *ClientMatch) Poll() []match.Event { return c.queue.Drain() }

// Close implements match.Match. The host is told that we left.
func (c *ClientMatch) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.queue.Drain()
	c.shut(codeLeft)
}

// sendAtPosition stamps an intention with the position it was formed in, so
// that the host can tell when it is out of date.
func (c *ClientMatch) sendAtPosition(m message) {
	m.Epoch, m.Count = c.epoch, c.state.MoveCount()
	c.link.send(m)
}

// end finishes the match for a reason of the network's rather than the user's.
func (c *ClientMatch) end(reason, code string) {
	if c.over {
		return
	}
	c.queue.Push(match.Ended{Reason: reason})
	c.shut(code)
}

// shut releases everything, telling the host why.
func (c *ClientMatch) shut(code string) {
	if c.over {
		return
	}
	c.over = true
	c.request = game.None
	c.cancel()
	if c.link != nil {
		c.link.finish(message{Type: msgBye, Reason: code})
		c.link = nil
	}
	go func() {
		c.work.Wait()
		c.release()
		close(c.done)
	}()
}

// connect dials the host and shakes hands, presenting the token if there is one.
func (c *ClientMatch) connect(ctx context.Context) (*link, message, error) {
	conn, err := c.dial(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil, message{}, ctx.Err()
		}
		return nil, message{}, err
	}
	l := newLink(conn, c.timing, &c.work)
	l.send(message{
		Type: msgHello, Game: magic, Version: ProtocolVersion, Name: c.name, Token: c.token, Timer: true,
	})
	// The host may have seated us by the time we give up, so it has to be told.
	stop := context.AfterFunc(ctx, func() { l.finish(message{Type: msgBye, Reason: codeLeft}) })
	reply, err := l.receive(c.timing.handshake)
	if !stop() {
		l.drain()
		return nil, message{}, ctx.Err()
	}
	switch {
	case err == nil && reply.Type == msgBye: // the host closed before seating us
		err = refusedError{code: reply.Reason}
	case err != nil || reply.Game != magic:
		err = c.stray
	case reply.Type == msgRefuse:
		err = refusedError{code: reply.Reason, version: reply.Version}
	case reply.Type != msgWelcome:
		err = c.stray
	default:
		return l, reply, nil
	}
	l.drop()
	return nil, message{}, err
}

// run receives from one link after another until the match is over.
func (c *ClientMatch) run(l *link) {
	for l != nil {
		c.receive(l)
		l.drain()
		l = c.reconnect()
	}
}

// receive handles messages until the link fails or is finished with.
func (c *ClientMatch) receive(l *link) {
	for {
		m, err := l.receive(c.timing.silence)
		if err == nil {
			err = c.handle(l, m)
		}
		if err != nil {
			c.lose(l, err)
			return
		}
	}
}

// reconnect tries to reclaim our seat, waiting longer after each failure. It
// returns nil if the match is over.
func (c *ClientMatch) reconnect() *link {
	ctx, cancel := context.WithTimeout(c.ctx, c.timing.grace)
	defer cancel()
	for wait := c.timing.retryMin; ; wait = min(2*wait, c.timing.retryMax) {
		l, welcome, err := c.connect(ctx)
		if err == nil {
			if err = c.resume(l, welcome); err == nil {
				return l
			}
			l.finish(message{Type: msgBye, Reason: codeLeft})
			l.drain()
		}
		var refused refusedError
		if errors.As(err, &refused) || isProtocolError(err) {
			c.mu.Lock()
			c.end(c.hostName+" is no longer hosting this match", codeLeft)
			c.mu.Unlock()
			return nil
		}
		select {
		case <-ctx.Done():
			c.mu.Lock()
			c.end("Could not reconnect to "+c.hostName, codeLeft)
			c.mu.Unlock()
			return nil
		case <-time.After(wait):
		}
	}
}

// resume starts or continues the match on a freshly welcomed link.
func (c *ClientMatch) resume(l *link, welcome message) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.over { // closed while the welcome was on its way
		return context.Canceled
	}
	if err := c.adopt(welcome.Snapshot); err != nil {
		return err
	}
	c.link = l
	c.token = welcome.Token
	return nil
}

// adopt replaces the mirror with the host's snapshot.
func (c *ClientMatch) adopt(s *snapshot) error {
	state, started, err := s.restore()
	if err != nil {
		return err
	}
	c.state = state
	c.epoch = s.Epoch
	c.hostName = started.Names[0]
	c.request = game.None
	c.resyncing = false
	c.queue.Push(started)
	return nil
}

// handle acts on a message from the host.
func (c *ClientMatch) handle(l *link, m message) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.link != l {
		return nil
	}
	switch m.Type {
	case msgPing:
	case msgPlayed:
		if m.Cell == nil {
			return protocolError("move without a cell")
		}
		return c.apply(m)
	case msgRejected:
		c.queue.Push(match.MoveRejected{Reason: cleanText(m.Reason, maxReason)})
	case msgAsk:
		c.request = game.P1
		c.queue.Push(match.NewRoundRequested{Rematch: c.state.Winner() != game.None})
	case msgDeclined:
		c.request = game.None
		c.queue.Push(match.NewRoundDeclined{})
	case msgRound:
		return c.adopt(m.Snapshot)
	case msgBye:
		c.end(farewell(c.hostName, m.Reason), codeLeft)
	default:
		return protocolError("unexpected message")
	}
	return nil
}

// apply plays an accepted move on the mirror and checks that it led to the same
// position as on the host.
func (c *ClientMatch) apply(m message) error {
	if c.resyncing {
		return nil // the snapshot on its way includes this move
	}
	c.request = game.None
	move := game.Move{Player: m.Player, Pos: *m.Cell}
	if m.Epoch == c.epoch && m.Count == c.state.MoveCount()+1 {
		if _, err := c.state.Play(move); err == nil && hashOf(c.state) == m.Hash {
			c.resyncs = 0
			c.queue.Push(match.MovePlayed{Move: move, Wins: m.Wins, TimedOut: m.Late})
			return nil
		}
	}
	if c.resyncs++; c.resyncs > maxResyncs {
		return protocolError("the games keep diverging")
	}
	c.resyncing = true
	c.link.send(message{Type: msgResync})
	return nil
}

// lose reacts to the failure of the link. Only a network failure is worth
// reconnecting for.
func (c *ClientMatch) lose(l *link, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.link != l { // already saying goodbye
		return
	}
	if isProtocolError(err) {
		c.end(nonsense(c.hostName), codeInvalid)
		return
	}
	l.drop()
	c.link = nil
	c.request = game.None
	c.queue.Push(match.ConnectionLost{Reason: "Lost the connection to " + c.hostName})
}

// refusedError is a host's decision not to let us in, as opposed to a failure
// to reach it.
type refusedError struct {
	code    string
	version int
}

func (e refusedError) Error() string {
	switch e.code {
	case codeVersion:
		return fmt.Sprintf("The host has a different version of the game (protocol %d, yours is %d): both players need the same one", e.version, ProtocolVersion)
	case codeFull:
		return "That match already has two players"
	}
	return "The host did not accept the connection: ask them to host a new match"
}

func explainDial(addr string, err error) error {
	var dns *net.DNSError
	var network net.Error
	switch {
	case isErrno(err, syscall.ECONNREFUSED, wsaConnRefused):
		return fmt.Errorf("Nobody is hosting at %s: check the address and that the host is waiting for an opponent", addr)
	case errors.As(err, &dns):
		return fmt.Errorf("There is no device called %q on this network: check the address", dns.Name)
	case errors.As(err, &network) && network.Timeout():
		return fmt.Errorf("No answer from %s: check the address, that both devices are on the same network, and the host's firewall", addr)
	}
	return fmt.Errorf("Could not reach %s: check the address and that both devices are on the same network", addr)
}
