package netplay

import (
	"context"
	"errors"
	"maps"
	"math/rand/v2"
	"net"
	"net/netip"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/match"
)

func TestRandomGames(t *testing.T) {
	hm, h := startHost(t, quick)
	if hm.Connected() || len(hm.Poll()) != 0 {
		t.Fatal("something happened before anyone joined")
	}
	cm, c := startClient(t, local(hm), quick)
	if !hm.Connected() || !h.Controls(game.P1) || h.Controls(game.P2) || c.Controls(game.P1) || !c.Controls(game.P2) {
		t.Fatal("wrong seats")
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for round := 1; round <= 5; round++ {
		start := sameRound(t, h, c)
		if start.Round != round || start.Names != [2]string{"Ann", "Bo"} {
			t.Fatalf("round %d started as %+v", round, start)
		}
		state := game.New(start.Starter)
		for state.Winner() == game.None {
			var legal []game.Pos
			for i := range game.Size * game.Size {
				at := game.Pos{Row: i / game.Size, Col: i % game.Size}
				if state.Validate(game.Move{Player: state.Turn(), Pos: at}) == nil {
					legal = append(legal, at)
				}
			}
			mover, other := h, c
			if state.Turn() == game.P2 {
				mover, other = c, h
			}
			played := playMove(t, mover, other, legal[rng.IntN(len(legal))])
			if _, err := state.Play(played.Move); err != nil {
				t.Fatal(err)
			}
			hm.mu.Lock()
			hostHash, size := hm.series.State.Hash(), len(encode(message{Type: msgRound, Snapshot: hm.snapshot()}))
			hm.mu.Unlock()
			cm.mu.Lock()
			clientHash := cm.state.Hash()
			cm.mu.Unlock()
			if hostHash != state.Hash() || clientHash != state.Hash() {
				t.Fatal("hashes differ")
			}
			if size > maxMessage {
				t.Fatalf("a snapshot of %d moves takes %d bytes", state.MoveCount(), size)
			}
		}
		h.RequestNewRound()
		if !expect[match.NewRoundRequested](c).Rematch {
			t.Fatal("a rematch was announced as a restart")
		}
		c.AnswerNewRound(true)
	}
}

func TestIllegalMoves(t *testing.T) {
	h, c := pair(t)
	reject := func(p *player, at game.Pos, want string) {
		t.Helper()
		p.Submit(at)
		if got := expect[match.MoveRejected](p).Reason; got != want {
			t.Fatalf("rejected with %q, want %q", got, want)
		}
	}
	reject(c, game.Pos{}, game.ErrNotYourTurn.Error())
	reject(h, game.Pos{Row: -1}, game.ErrOutOfBounds.Error())
	playMove(t, h, c, game.Pos{})
	reject(h, game.Pos{}, game.ErrNotYourTurn.Error())
	reject(c, game.Pos{}, game.ErrOccupied.Error())
	reject(c, game.Pos{Row: 99}, game.ErrOutOfBounds.Error())
	playMove(t, c, h, game.Pos{Row: 7})
	h.quiet()
	c.quiet()
}

func TestCheatingClient(t *testing.T) {
	hm, h := startHost(t, quick)
	r, welcome := joinRaw(t, hm, "")
	expect[match.RoundStarted](h)
	epoch := welcome.Snapshot.Epoch
	cell := game.Pos{Row: 3, Col: 3}

	// Claiming to be the host changes nothing.
	r.send(message{Type: msgMove, Epoch: epoch, Cell: &cell, Player: game.P1})
	if m := r.expect(msgRejected); m.Reason != game.ErrNotYourTurn.Error() {
		t.Fatalf("rejected with %q", m.Reason)
	}
	h.Submit(game.Pos{})
	expect[match.MovePlayed](h)
	r.expect(msgPlayed)

	// Only the first of two identical moves counts, and old epochs never do.
	r.send(message{Type: msgMove, Epoch: epoch - 1, Count: 1, Cell: &cell})
	r.expect(msgRejected)
	r.send(message{Type: msgMove, Epoch: epoch, Count: 1, Cell: &cell})
	r.send(message{Type: msgMove, Epoch: epoch, Count: 1, Cell: &cell})
	if m := r.expect(msgPlayed); m.Player != game.P2 || m.Count != 2 {
		t.Fatalf("played = %+v", m)
	}
	if m := r.expect(msgRejected); m.Reason != reasonStale {
		t.Fatalf("rejected with %q", m.Reason)
	}
	if m := expect[match.MovePlayed](h); m.Move != (game.Move{Player: game.P2, Pos: cell}) {
		t.Fatalf("move = %+v", m)
	}

	// Nobody can accept their own request.
	r.send(message{Type: msgAsk, Epoch: epoch, Count: 2})
	r.send(message{Type: msgAnswer, Epoch: epoch, Count: 2, Accept: true})
	r.send(message{Type: msgResync})
	if m := r.expect(msgRound); m.Snapshot.Epoch != epoch || len(m.Snapshot.Moves) != 2 {
		t.Fatalf("snapshot = %+v", m.Snapshot)
	}
	expect[match.NewRoundRequested](h)

	// An answer from before the latest move is out of date.
	h.Submit(game.Pos{})
	expect[match.MovePlayed](h)
	r.expect(msgPlayed)
	h.RequestNewRound()
	r.expect(msgAsk)
	r.send(message{Type: msgAnswer, Epoch: epoch, Count: 2, Accept: true})
	r.send(message{Type: msgResync})
	if m := r.expect(msgRound); m.Snapshot.Epoch != epoch {
		t.Fatal("a stale answer started a round")
	}
	r.expect(msgAsk) // still open, so repeated after the snapshot
	h.quiet()
}

var garbage = map[string]string{
	"malformed":    "{\"t\":\n",
	"not json":     "GET / HTTP/1.1\r\n\r\n",
	"binary":       "\x00\xff\x16\x03\x01\n",
	"null":         "null\n",
	"wrong type":   "{\"t\":\"move\",\"at\":7}\n",
	"huge number":  "{\"t\":\"move\",\"n\":1e99}\n",
	"unknown":      "{\"t\":\"dance\"}\n",
	"out of place": "{\"t\":\"welcome\"}\n",
	"no cell":      "{\"t\":\"move\"}\n",
	"oversize":     strings.Repeat("x", 3*maxMessage),
	"deep":         strings.Repeat("[", maxMessage-1) + "\n",
}

func TestGarbageFromStrangers(t *testing.T) {
	hm, h := startHost(t, quick)
	for name, input := range garbage {
		r := dialRaw(t, hm)
		r.write(input)
		if m := r.expect(msgRefuse); m.Reason != codeInvalid {
			t.Errorf("%s: refused with %q", name, m.Reason)
		}
		r.expectClosed()
	}
	h.quiet()
	startClient(t, local(hm), quick)
	expect[match.RoundStarted](h)
}

func TestGarbageFromOpponent(t *testing.T) {
	inputs := maps.Clone(garbage)
	inputs["second hello"] = string(encode(hello("")))
	inputs["host's message"] = string(encode(message{Type: msgPlayed}))
	for name, input := range inputs {
		t.Run(name, func(t *testing.T) {
			hm, h := startHost(t, quick)
			r, _ := joinRaw(t, hm, "")
			expect[match.RoundStarted](h)
			r.write(input)
			if m := r.expect(msgBye); m.Reason != codeInvalid {
				t.Fatalf("goodbye = %+v", m)
			}
			r.expectClosed()
			expect[match.Ended](h)
			waitDone(t, hm.Done())
		})
	}
}

func TestGarbageFromHost(t *testing.T) {
	for name, input := range garbage {
		t.Run(name, func(t *testing.T) {
			addr := fakeHost(t, func(r *raw) { r.read(); r.write(input) })
			if _, err := join(t.Context(), "Bo", addr, quick); err == nil || !strings.Contains(err.Error(), "not a Chain Reaction host") {
				t.Errorf("handshake: %v", err)
			}
			addr = fakeHost(t, func(r *raw) {
				r.read()
				r.send(welcomeWith(game.New(game.P1)))
				r.write(input)
			})
			_, c := startClient(t, addr, quick)
			expect[match.RoundStarted](c)
			expect[match.Ended](c)
		})
	}
}

// welcomeWith is the welcome of a host whose game is in the given state.
func welcomeWith(s *game.State) message {
	return message{
		Type: msgWelcome, Game: magic, Version: ProtocolVersion, Token: "token",
		Snapshot: &snapshot{Epoch: 1, Round: 1, Starter: s.Starter(), Moves: s.Moves(), Hash: hashOf(s)},
	}
}

func TestResync(t *testing.T) {
	state := game.New(game.P1)
	cell := game.Pos{Row: 2, Col: 2}
	if _, err := state.Play(game.Move{Player: game.P1, Pos: cell}); err != nil {
		t.Fatal(err)
	}
	asked := make(chan struct{}, 10)
	addr := fakeHost(t, func(r *raw) {
		r.read()
		welcome := welcomeWith(game.New(game.P1))
		r.send(welcome)
		// Every move disagrees with its hash, so every repair is in vain.
		for range maxResyncs {
			r.send(message{Type: msgPlayed, Epoch: 1, Count: 1, Player: game.P1, Cell: &cell, Hash: "bad"})
			r.send(message{Type: msgPlayed, Epoch: 1, Count: 2, Player: game.P2, Cell: &cell, Hash: "bad"})
			r.expect(msgResync)
			asked <- struct{}{}
			r.send(message{Type: msgRound, Snapshot: welcomeWith(state).Snapshot})
			r.send(message{Type: msgRound, Snapshot: welcome.Snapshot})
		}
		r.send(message{Type: msgPlayed, Epoch: 1, Count: 1, Player: game.P1, Cell: &cell, Hash: "bad"})
		if m := r.expect(msgBye); m.Reason != codeInvalid {
			t.Errorf("goodbye = %+v", m)
		}
	})
	_, c := startClient(t, addr, quick)
	expect[match.RoundStarted](c)
	for range maxResyncs {
		if s := expect[match.RoundStarted](c); !reflect.DeepEqual(s.Moves, state.Moves()) {
			t.Fatalf("resynchronised to %+v", s)
		}
		expect[match.RoundStarted](c)
	}
	expect[match.Ended](c)
	if len(asked) != maxResyncs {
		t.Fatalf("asked for %d snapshots", len(asked))
	}
}

func TestFull(t *testing.T) {
	hm, h := startHost(t, quick)
	_, c := startClient(t, local(hm), quick)
	sameRound(t, h, c)
	if _, err := join(t.Context(), "Cy", local(hm), quick); err == nil || !strings.Contains(err.Error(), "already has two players") {
		t.Fatalf("err = %v", err)
	}
	playMove(t, h, c, game.Pos{})
}

func TestVersionMismatch(t *testing.T) {
	hm, h := startHost(t, quick)
	r := dialRaw(t, hm)
	r.write(`{"t":"hello","game":"chain-reaction","v":99,"news":[1]}` + "\n")
	if m := r.expect(msgRefuse); m.Reason != codeVersion || m.Version != ProtocolVersion {
		t.Fatalf("refusal = %+v", m)
	}
	r.expectClosed()
	h.quiet()

	addr := fakeHost(t, func(r *raw) {
		r.read()
		r.send(message{Type: msgRefuse, Game: magic, Version: 99, Reason: codeVersion})
	})
	if _, err := join(t.Context(), "Bo", addr, quick); err == nil || !strings.Contains(err.Error(), "protocol 99") {
		t.Fatalf("err = %v", err)
	}
}

func TestNewRounds(t *testing.T) {
	h, c := pair(t)
	sides := [2]*player{h, c}
	playMove(t, h, c, game.Pos{})

	for i, asker := range sides {
		other := sides[1-i]
		asker.RequestNewRound()
		asker.RequestNewRound() // impatience is harmless
		if expect[match.NewRoundRequested](other).Rematch {
			t.Fatal("a restart was announced as a rematch")
		}
		other.AnswerNewRound(false)
		expect[match.NewRoundDeclined](asker)
		other.AnswerNewRound(true) // too late to change one's mind

		asker.RequestNewRound()
		expect[match.NewRoundRequested](other)
		other.AnswerNewRound(true)
		if s := sameRound(t, h, c); s.Round != 1 || s.Starter != game.P1 || len(s.Moves) != 0 {
			t.Fatalf("restart = %+v", s)
		}
	}
	h.quiet()
	c.quiet()

	winQuickly(t, h, c)
	c.RequestNewRound()
	if !expect[match.NewRoundRequested](h).Rematch {
		t.Fatal("a rematch was announced as a restart")
	}
	h.RequestNewRound() // asking back accepts
	if s := sameRound(t, h, c); s.Round != 2 || s.Starter != game.P2 || s.Wins != [2]int{1, 0} {
		t.Fatalf("rematch = %+v", s)
	}
}

func TestSimultaneousRequests(t *testing.T) {
	hm, h := startHost(t, quick)
	r, welcome := joinRaw(t, hm, "")
	expect[match.RoundStarted](h)
	h.RequestNewRound()
	// The client's request leaves before it has seen the host's.
	r.send(message{Type: msgAsk, Epoch: welcome.Snapshot.Epoch})
	r.expect(msgAsk)
	if m := r.expect(msgRound); m.Snapshot.Epoch != welcome.Snapshot.Epoch+1 {
		t.Fatalf("round = %+v", m.Snapshot)
	}
	expect[match.RoundStarted](h)
	h.quiet()
}

func TestMoveCancelsRequest(t *testing.T) {
	h, c := pair(t)
	h.RequestNewRound()
	expect[match.NewRoundRequested](c)
	playMove(t, h, c, game.Pos{})
	c.AnswerNewRound(true)
	playMove(t, c, h, game.Pos{Row: 5}) // would have been overtaken by a new round
	h.quiet()
	c.quiet()
}

func TestReconnect(t *testing.T) {
	h, c, p := pairVia(t, quick)
	playMove(t, h, c, game.Pos{})
	playMove(t, c, h, game.Pos{Col: 1})
	playMove(t, h, c, game.Pos{})
	h.RequestNewRound()
	expect[match.NewRoundRequested](c)
	h.AnswerNewRound(true) // not the host's to answer

	p.cut()
	for _, side := range []*player{h, c} {
		expect[match.ConnectionLost](side)
		side.Submit(game.Pos{Row: 4})
		if got := expect[match.MoveRejected](side).Reason; got != reasonNoOpponent {
			t.Fatalf("rejected with %q", got)
		}
		side.RequestNewRound()
		side.AnswerNewRound(true)
	}
	p.restore(p.target)
	s := sameRound(t, h, c)
	if len(s.Moves) != 3 || s.Wins != [2]int{1, 0} || s.Round != 1 {
		t.Fatalf("resumed as %+v", s)
	}
	c.AnswerNewRound(true) // the request did not survive
	c.RequestNewRound()
	expect[match.NewRoundRequested](h)
	h.AnswerNewRound(true)
	if s := sameRound(t, h, c); s.Round != 2 {
		t.Fatalf("rematch = %+v", s)
	}
	playMove(t, c, h, game.Pos{Row: 6})
}

func TestReconnectToAnotherMatch(t *testing.T) {
	_, c, p := pairVia(t, quick)
	p.cut()
	expect[match.ConnectionLost](c)
	other, o := startHost(t, quick)
	p.restore(local(other))
	if got := expect[match.Ended](c).Reason; got != "Ann is no longer hosting this match" {
		t.Fatalf("ended with %q", got)
	}
	o.quiet()
}

func TestPulledCable(t *testing.T) {
	tm := quick
	tm.silence = 400 * time.Millisecond
	tm.grace = 400 * time.Millisecond
	h, c, p := pairVia(t, tm)
	p.freeze()
	for _, side := range []*player{h, c} {
		expect[match.ConnectionLost](side)
		expect[match.Ended](side)
		side.Submit(game.Pos{})
		side.RequestNewRound()
		side.quiet()
	}
}

func TestSeatIsKeptForItsOwner(t *testing.T) {
	hm, h := startHost(t, quick)
	r, welcome := joinRaw(t, hm, "")
	expect[match.RoundStarted](h)
	check := func() {
		t.Helper()
		for token, code := range map[string]string{"": codeFull, "guess": codeUnknown, strings.ToLower(welcome.Token): codeUnknown} {
			impostor := dialRaw(t, hm)
			impostor.send(hello(token))
			if m := impostor.expect(msgRefuse); m.Reason != code {
				t.Fatalf("token %q refused with %q", token, m.Reason)
			}
			impostor.expectClosed()
		}
	}
	check()
	r.conn.Close()
	expect[match.ConnectionLost](h)
	check()
	h.quiet()

	r, _ = joinRaw(t, hm, welcome.Token)
	expect[match.RoundStarted](h)
	// The owner may also come back before the host has noticed any trouble.
	again, _ := joinRaw(t, hm, welcome.Token)
	expect[match.RoundStarted](h)
	r.expectClosed()
	h.Submit(game.Pos{})
	expect[match.MovePlayed](h)
	again.expect(msgPlayed)
	h.quiet()
}

func TestTokenFromAnotherMatch(t *testing.T) {
	hm, h := startHost(t, quick)
	r := dialRaw(t, hm)
	r.send(hello("old"))
	if m := r.expect(msgRefuse); m.Reason != codeUnknown {
		t.Fatalf("refused with %q", m.Reason)
	}
	h.quiet()
}

func TestGoodbye(t *testing.T) {
	for i, name := range []string{"Ann", "Bo"} {
		h, c := pair(t)
		leaver, stayer := h, c
		if i == 1 {
			leaver, stayer = c, h
		}
		leaver.Submit(game.Pos{Row: -1})
		leaver.Close()
		leaver.Close()
		if got := expect[match.Ended](stayer).Reason; got != name+" left the match" {
			t.Fatalf("ended with %q", got)
		}
		for _, side := range []*player{leaver, stayer} {
			side.Submit(game.Pos{})
			side.RequestNewRound()
			side.AnswerNewRound(true)
			side.quiet()
		}
	}
}

func TestSilentStrangersHoldUpNobody(t *testing.T) {
	hm, h := startHost(t, quick)
	for range 5 {
		dialRaw(t, hm).write(`{"t":`)
	}
	_, c := startClient(t, local(hm), quick)
	sameRound(t, h, c)
	playMove(t, h, c, game.Pos{})
}

func TestSilentStrangersAreHungUpOn(t *testing.T) {
	tm := quick
	tm.handshake = 50 * time.Millisecond
	hm, _ := startHost(t, tm)
	dialRaw(t, hm).expectClosed()
}

func TestJoinCancelled(t *testing.T) {
	greeted := make(chan struct{})
	addr := fakeHost(t, func(r *raw) { r.read(); close(greeted) })
	ctx, cancel := context.WithCancel(t.Context())
	go func() { <-greeted; cancel() }()
	begun := time.Now()
	if _, err := join(ctx, "Bo", addr, quick); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if took := time.Since(begun); took > quick.handshake/2 {
		t.Fatalf("cancelling took %v", took)
	}
	if _, err := Join(ctx, "Bo", "127.0.0.1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

func TestJoinErrors(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	silent := fakeHost(t, func(*raw) {})
	short := quick
	short.handshake = 50 * time.Millisecond
	for _, tc := range []struct{ addr, want string }{
		{addr, "Nobody is hosting"},
		{silent, "not a Chain Reaction host"},
		{" ", "Enter the address"},
		{"127.0.0.1:x", "not a port"},
	} {
		if _, err := join(t.Context(), "Bo", tc.addr, short); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("joining %q: %v, want %q", tc.addr, err, tc.want)
		}
	}
	timeout := &net.OpError{Op: "dial", Err: context.DeadlineExceeded}
	if err := explainDial("10.0.0.1:1", timeout); !strings.Contains(err.Error(), "No answer") {
		t.Errorf("timeout explained as %q", err)
	}
}

func TestPortInUse(t *testing.T) {
	hm, _ := startHost(t, quick)
	if _, err := Host("Cy", hm.Port(), 0); err == nil || !strings.Contains(err.Error(), "already in use") {
		t.Fatalf("err = %v", err)
	}
}

func TestNoGoroutineLeaks(t *testing.T) {
	before := runtime.NumGoroutine()
	for range 3 {
		h, err := host("Ann", 0, 0, quick)
		if err != nil {
			t.Fatal(err)
		}
		p := startProxy(t, local(h))
		stranger := dialRaw(t, h)
		c, err := join(t.Context(), "Bo", p.addr(), quick)
		if err != nil {
			t.Fatal(err)
		}
		p.cut()
		cp := &player{t: t, Match: c}
		expect[match.RoundStarted](cp)
		expect[match.ConnectionLost](cp)
		c.Close() // in the middle of reconnecting
		h.Close()
		waitDone(t, c.Done())
		waitDone(t, h.Done())
		stranger.conn.Close()
		p.stop()
	}
	eventually(t, "goroutines to finish", func() bool { return runtime.NumGoroutine() <= before })
}

func TestStalledPeerDoesNotBlockTheGame(t *testing.T) {
	hm, h := startHost(t, quick)
	joinRaw(t, hm, "")
	expect[match.RoundStarted](h)
	hm.mu.Lock()
	l := hm.peer
	hm.mu.Unlock()
	// Fill the socket's buffers and then the outbox without ever reading.
	big := message{Type: msgRejected, Reason: strings.Repeat("x", 1<<20)}
	eventually(t, "the link to give up", func() bool {
		l.send(big)
		l.mu.Lock()
		defer l.mu.Unlock()
		return l.closing
	})
	expect[match.ConnectionLost](h)
}

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		"  Ann \t Lee\n":               "Ann Lee",
		"":                             "Player 2",
		"\x00\x1b\u202e":               "Player 2",
		"\xff\xfeZoë":                  "Zoë",
		strings.Repeat("é", 50):        strings.Repeat("é", maxName),
		strings.Repeat("a", 19) + " b": strings.Repeat("a", 19),
	} {
		if got := cleanName(in, game.P2); got != want {
			t.Errorf("cleanName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormaliseAddr(t *testing.T) {
	for in, want := range map[string]string{
		" 192.168.1.5\n":    "192.168.1.5:47820",
		"192.168.1.5 : 99":  "192.168.1.5:99",
		"192.168.1.5:":      "192.168.1.5:47820",
		"box.local":         "box.local:47820",
		"::1":               "[::1]:47820",
		"[::1]":             "[::1]:47820",
		"[::1]:99":          "[::1]:99",
		"fe80::1%eth0":      "[fe80::1%eth0]:47820",
		"":                  "",
		":99":               "",
		"a:b:c":             "",
		"192.168.1.5:0":     "",
		"192.168.1.5:70000": "",
	} {
		got, err := normaliseAddr(in)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("normaliseAddr(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
}

func TestLocalAddresses(t *testing.T) {
	var ips []netip.Addr
	for _, s := range []string{"127.0.0.1", "8.8.8.8", "169.254.3.4", "192.168.1.5", "fe80::1", "10.0.0.2"} {
		ips = append(ips, netip.MustParseAddr(s))
	}
	if got, want := lanAddresses(ips), []string{"192.168.1.5", "10.0.0.2", "8.8.8.8"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	for _, s := range LocalAddresses() {
		if ip, err := netip.ParseAddr(s); err != nil || !ip.Is4() || ip.IsLoopback() {
			t.Errorf("unusable address %q", s)
		}
	}
}

// Someone who gives up while the host is already welcoming them must say so, or
// the host is left waiting for a player who does not know they had joined.
func TestGivingUpDuringTheHandshake(t *testing.T) {
	t.Run("joining", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		hung := make(chan string, 1)
		addr := fakeHost(t, func(r *raw) {
			r.read()
			cancel()
			hung <- lastWord(r)
		})
		if _, err := join(ctx, "Bo", addr, quick); !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v", err)
		}
		if got := <-hung; got != msgBye {
			t.Fatalf("the host heard %q", got)
		}
	})
	t.Run("reconnecting", func(t *testing.T) {
		hung, again := make(chan string, 1), make(chan struct{})
		var returning atomic.Bool
		addr := fakeHost(t, func(r *raw) {
			if r.read(); !returning.Swap(true) {
				r.send(welcomeWith(game.New(game.P1)))
				r.conn.Close()
				return
			}
			close(again)
			hung <- lastWord(r)
		})
		c, _ := startClient(t, addr, quick)
		<-again
		c.Close()
		if got := <-hung; got != msgBye {
			t.Fatalf("the host heard %q", got)
		}
	})
}

// lastWord returns the type of the next message, or why there is none.
func lastWord(r *raw) string {
	r.conn.SetReadDeadline(time.Now().Add(patience))
	line, err := r.in.ReadBytes('\n')
	if err != nil {
		return err.Error()
	}
	m, _ := decode(line)
	return m.Type
}

// A host that closes tells every connection, including one that has not been
// seated yet. That is no reason to doubt that it was a host.
func TestHostClosesDuringTheHandshake(t *testing.T) {
	hm, _ := startHost(t, quick)
	stranger := dialRaw(t, hm)
	eventually(t, "the connection", func() bool {
		hm.mu.Lock()
		defer hm.mu.Unlock()
		return len(hm.links) == 1
	})
	hm.Close()
	bye := stranger.expect(msgBye)

	addr := fakeHost(t, func(r *raw) { r.read(); r.send(bye) })
	if _, err := join(t.Context(), "Bo", addr, quick); err == nil || !strings.Contains(err.Error(), "host a new match") {
		t.Fatalf("err = %v", err)
	}
	var returning atomic.Bool
	addr = fakeHost(t, func(r *raw) {
		if r.read(); !returning.Swap(true) {
			r.send(welcomeWith(game.New(game.P1)))
			r.conn.Close()
			return
		}
		r.send(bye)
	})
	_, c := startClient(t, addr, quick)
	expect[match.RoundStarted](c)
	expect[match.ConnectionLost](c)
	if got := expect[match.Ended](c).Reason; got != "Player 1 is no longer hosting this match" {
		t.Fatalf("ended with %q", got)
	}
}

// The longest possible round fills every cell to one below its capacity, which
// takes 160 orbs; the next one starts a chain that only a win can stop.
func TestLongestRoundFitsInAMessage(t *testing.T) {
	var script [2][]game.Pos
	for i := range game.Size * game.Size {
		at := game.Pos{Row: i / game.Size, Col: i % game.Size}
		side, n := 0, game.Capacity(at)-1
		if len(script[0])+n > 80 {
			side = 1
		}
		for range n {
			script[side] = append(script[side], at)
		}
	}
	widest := strings.Repeat("<", maxName) // six bytes each in JSON
	h := &HostMatch{series: match.NewSeries([2]string{widest, widest}, maxTurnTime), epoch: 1 << 30}
	h.series.Round, h.series.Wins = 1<<30, [2]int{1 << 30, 1 << 30}
	for i := range 160 {
		if _, err := h.series.Play(game.Move{Player: game.Player(1 + i%2), Pos: script[i%2][i/2]}); err != nil {
			t.Fatal(err)
		}
		if h.series.State.Winner() != game.None {
			t.Fatalf("move %d ended the round", i+1)
		}
	}
	if _, err := h.series.Play(game.Move{Player: game.P1, Pos: script[0][0]}); err != nil {
		t.Fatal(err)
	}
	if h.series.State.Winner() != game.P1 {
		t.Fatal("a round can outlast 161 moves")
	}
	line := encode(message{
		Type: msgWelcome, Game: magic, Version: ProtocolVersion,
		Token: strings.Repeat("T", 26), Snapshot: h.snapshot(),
	})
	t.Logf("%d bytes", len(line))
	if len(line) > maxMessage {
		t.Fatalf("a welcome takes %d bytes", len(line))
	}
	m, err := decode(line)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.Snapshot.restore(); err != nil {
		t.Fatal(err)
	}
}
