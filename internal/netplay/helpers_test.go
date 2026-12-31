package netplay

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/match"
)

const patience = 10 * time.Second

// quick has short waits where a test has to sit them out, and generous limits
// where a busy machine might otherwise trip them.
var quick = timing{
	dial: 5 * time.Second, handshake: 5 * time.Second,
	beat: 50 * time.Millisecond, silence: 5 * time.Second,
	linger: 500 * time.Millisecond, grace: 10 * time.Second,
	retryMin: 5 * time.Millisecond, retryMax: 50 * time.Millisecond,
	slack: 5 * time.Second,
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(patience); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// player reads a match's events one at a time.
type player struct {
	t *testing.T
	match.Match
	buffered []match.Event
}

func (p *player) next() match.Event {
	p.t.Helper()
	eventually(p.t, "an event", func() bool {
		if len(p.buffered) == 0 {
			p.buffered = p.Poll()
		}
		return len(p.buffered) > 0
	})
	e := p.buffered[0]
	p.buffered = p.buffered[1:]
	return e
}

func (p *player) quiet() {
	p.t.Helper()
	if p.buffered = append(p.buffered, p.Poll()...); len(p.buffered) > 0 {
		p.t.Fatalf("unexpected events: %+v", p.buffered)
	}
}

// expect returns the next event, which must be of type E.
func expect[E match.Event](p *player) E {
	p.t.Helper()
	e := p.next()
	got, ok := e.(E)
	if !ok {
		p.t.Fatalf("got %T %+v, want %T", e, e, got)
	}
	return got
}

func startHost(t *testing.T, tm timing) (*HostMatch, *player) {
	t.Helper()
	h, err := host("Ann", 0, 0, tm)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.Close(); waitDone(t, h.Done()) })
	return h, &player{t: t, Match: h}
}

func startClient(t *testing.T, addr string, tm timing) (*ClientMatch, *player) {
	t.Helper()
	c, err := join(t.Context(), "Bo", addr, tm)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close(); waitDone(t, c.Done()) })
	return c, &player{t: t, Match: c}
}

func waitDone(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(patience):
		t.Error("the match did not release its resources")
	}
}

func local(h *HostMatch) string { return fmt.Sprintf("127.0.0.1:%d", h.Port()) }

// pair connects two players and consumes their opening events.
func pair(t *testing.T) (h, c *player) {
	t.Helper()
	hm, h := startHost(t, quick)
	_, c = startClient(t, local(hm), quick)
	expect[match.RoundStarted](h)
	expect[match.RoundStarted](c)
	return h, c
}

// playMove submits a legal move and checks that both sides report it alike.
func playMove(t *testing.T, mover, other *player, at game.Pos) match.MovePlayed {
	t.Helper()
	mover.Submit(at)
	a, b := expect[match.MovePlayed](mover), expect[match.MovePlayed](other)
	if a != b || a.Move.Pos != at {
		t.Fatalf("events differ: %+v and %+v for %v", a, b, at)
	}
	return a
}

// winQuickly plays the shortest game, which the host wins.
func winQuickly(t *testing.T, h, c *player) {
	t.Helper()
	playMove(t, h, c, game.Pos{})
	playMove(t, c, h, game.Pos{Col: 1})
	if m := playMove(t, h, c, game.Pos{}); m.Wins != [2]int{1, 0} {
		t.Fatalf("wins = %v", m.Wins)
	}
}

func sameRound(t *testing.T, h, c *player) match.RoundStarted {
	t.Helper()
	a, b := expect[match.RoundStarted](h), expect[match.RoundStarted](c)
	if len(a.Moves) == 0 && len(b.Moves) == 0 {
		a.Moves, b.Moves = nil, nil
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("rounds differ:\n%+v\n%+v", a, b)
	}
	return a
}

// raw is a hand-driven peer that can say anything.
type raw struct {
	t    *testing.T
	conn net.Conn
	in   *bufio.Reader
}

func dialRaw(t *testing.T, h *HostMatch) *raw {
	t.Helper()
	conn, err := net.Dial("tcp", local(h))
	if err != nil {
		t.Fatal(err)
	}
	return newRaw(t, conn)
}

func newRaw(t *testing.T, conn net.Conn) *raw {
	t.Cleanup(func() { conn.Close() })
	return &raw{t: t, conn: conn, in: bufio.NewReader(conn)}
}

func (r *raw) write(s string) {
	r.t.Helper()
	if _, err := io.WriteString(r.conn, s); err != nil {
		r.t.Fatal(err)
	}
}

func (r *raw) send(m message) {
	r.t.Helper()
	r.write(string(encode(m)))
}

// read returns the next message other than a ping.
func (r *raw) read() message {
	r.t.Helper()
	r.conn.SetReadDeadline(time.Now().Add(patience))
	for {
		line, err := r.in.ReadBytes('\n')
		if err != nil {
			r.t.Fatalf("reading: %v", err)
		}
		var m message
		if err := json.Unmarshal(line, &m); err != nil {
			r.t.Fatal(err)
		}
		if m.Type != msgPing {
			return m
		}
	}
}

func (r *raw) expect(kind string) message {
	r.t.Helper()
	m := r.read()
	if m.Type != kind {
		r.t.Fatalf("got %+v, want %q", m, kind)
	}
	return m
}

// expectClosed checks that the peer hangs up without another word.
func (r *raw) expectClosed() {
	r.t.Helper()
	r.conn.SetReadDeadline(time.Now().Add(patience))
	rest, err := io.ReadAll(r.in)
	if err != nil || len(rest) > 0 {
		r.t.Fatalf("connection not closed cleanly: %q, %v", rest, err)
	}
	r.conn.Close()
}

func hello(token string) message {
	return message{Type: msgHello, Game: magic, Version: ProtocolVersion, Name: "Bo", Token: token, Timer: true}
}

// joinRaw takes the opponent's seat by hand.
func joinRaw(t *testing.T, h *HostMatch, token string) (*raw, message) {
	t.Helper()
	r := dialRaw(t, h)
	r.send(hello(token))
	return r, r.expect(msgWelcome)
}

// fakeHost serves connections with a script.
func fakeHost(t *testing.T, script func(*raw)) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var work sync.WaitGroup
	t.Cleanup(func() { l.Close(); work.Wait() })
	work.Go(func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			r := newRaw(t, conn)
			work.Go(func() {
				defer conn.Close()
				script(r)
				io.Copy(io.Discard, r.in) // until the client hangs up
			})
		}
	})
	return l.Addr().String()
}

// proxy relays TCP connections until told to misbehave.
type proxy struct {
	listener net.Listener
	work     sync.WaitGroup

	mu     sync.Mutex
	target string
	conns  []net.Conn
	down   bool // new connections are hung up on
	frozen bool // data vanishes, as if the cable were pulled
}

func startProxy(t *testing.T, target string) *proxy {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &proxy{listener: l, target: target}
	p.work.Go(p.accept)
	t.Cleanup(p.stop)
	return p
}

func (p *proxy) addr() string { return p.listener.Addr().String() }

func (p *proxy) accept() {
	for {
		in, err := p.listener.Accept()
		if err != nil {
			return
		}
		p.mu.Lock()
		down, target := p.down, p.target
		p.mu.Unlock()
		if down {
			in.Close()
			continue
		}
		out, err := net.Dial("tcp", target)
		if err != nil {
			in.Close()
			continue
		}
		p.mu.Lock()
		p.conns = append(p.conns, in, out)
		p.mu.Unlock()
		p.work.Go(func() { p.relay(in, out) })
		p.work.Go(func() { p.relay(out, in) })
	}
}

func (p *proxy) relay(from, to net.Conn) {
	defer from.Close()
	defer to.Close()
	buf := make([]byte, 4096)
	for {
		n, err := from.Read(buf)
		if err != nil {
			return
		}
		p.mu.Lock()
		frozen := p.frozen
		p.mu.Unlock()
		if !frozen {
			if _, err := to.Write(buf[:n]); err != nil {
				return
			}
		}
	}
}

// cut breaks every connection, and keeps new ones out until restore.
func (p *proxy) cut() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.down = true
	for _, c := range p.conns {
		c.Close()
	}
	p.conns = nil
}

// restore lets connections through again, to target.
func (p *proxy) restore(target string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.down = false
	p.target = target
}

func (p *proxy) freeze() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.frozen = true
	p.down = true
}

func (p *proxy) stop() {
	p.listener.Close()
	p.cut()
	p.work.Wait()
}

// pairVia is pair with a proxy in between.
func pairVia(t *testing.T, tm timing) (h, c *player, p *proxy) {
	t.Helper()
	hm, h := startHost(t, tm)
	p = startProxy(t, local(hm))
	_, c = startClient(t, p.addr(), tm)
	expect[match.RoundStarted](h)
	expect[match.RoundStarted](c)
	return h, c, p
}
