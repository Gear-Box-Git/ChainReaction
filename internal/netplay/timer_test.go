package netplay

import (
	"testing"
	"time"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/match"
)

// timedHost hosts with one second for each turn and little patience after it.
func timedHost(t *testing.T) (*HostMatch, *player) {
	t.Helper()
	tm := quick
	tm.slack = 100 * time.Millisecond
	h, err := host("Ann", 0, 1, tm)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.Close(); waitDone(t, h.Done()) })
	return h, &player{t: t, Match: h}
}

func TestTimeUp(t *testing.T) {
	hm, h := timedHost(t)
	_, c := startClient(t, local(hm), quick)
	if r := sameRound(t, h, c); r.TurnTime != 1 {
		t.Fatalf("%d seconds per turn", r.TurnTime)
	}
	c.TimeUp() // not their turn
	h.TimeUp()
	h.TimeUp() // not theirs any more
	for i, who := range []game.Player{game.P1, game.P2} {
		if i == 1 {
			c.TimeUp()
		}
		a, b := expect[match.MovePlayed](h), expect[match.MovePlayed](c)
		if a != b || !a.TimedOut || a.Move.Player != who {
			t.Fatalf("events for %v: %+v and %+v", who, a, b)
		}
	}
	if m := playMoveAnywhere(t, hm, h, c); m.TimedOut {
		t.Fatal("a move in time counts as late")
	}
}

// playMoveAnywhere makes the host play the first cell it may.
func playMoveAnywhere(t *testing.T, hm *HostMatch, h, c *player) match.MovePlayed {
	t.Helper()
	hm.mu.Lock()
	at := hm.series.State.Legal()[0]
	hm.mu.Unlock()
	return playMove(t, h, c, at)
}

// The host moves for whoever never reports that their time is up.
func TestDeadline(t *testing.T) {
	hm, h := timedHost(t)
	r, welcome := joinRaw(t, hm, "")
	expect[match.RoundStarted](h)
	start := time.Now()
	h.Submit(game.Pos{})
	expect[match.MovePlayed](h)
	r.expect(msgPlayed)
	m := r.expect(msgPlayed)
	if m.Player != game.P2 || !m.Late || time.Since(start) < time.Second {
		t.Fatalf("after %v: %+v", time.Since(start), m)
	}
	if !expect[match.MovePlayed](h).TimedOut {
		t.Fatal("the host was not told why")
	}

	// Nobody's time runs out while the opponent is away.
	r.conn.Close()
	expect[match.ConnectionLost](h)
	time.Sleep(1500 * time.Millisecond)
	h.quiet()
	r, _ = joinRaw(t, hm, welcome.Token)
	expect[match.RoundStarted](h)
	if m := r.expect(msgPlayed); m.Player != game.P1 || !m.Late {
		t.Fatalf("after the return: %+v", m)
	}
}

func TestNoDeadlineWithoutALimit(t *testing.T) {
	hm, h := startHost(t, quick)
	r, welcome := joinRaw(t, hm, "")
	expect[match.RoundStarted](h)
	h.Submit(game.Pos{})
	expect[match.MovePlayed](h)
	r.expect(msgPlayed)
	r.send(message{Type: msgTimeUp, Epoch: welcome.Snapshot.Epoch, Count: 1})
	r.send(message{Type: msgResync})
	r.expect(msgRound)
	h.quiet()
}

// A client from before the timer can join, but not a match that has one.
func TestClientWithoutTimer(t *testing.T) {
	old := hello("")
	old.Timer = false
	hm, _ := timedHost(t)
	r := dialRaw(t, hm)
	r.send(old)
	if m := r.expect(msgRefuse); m.Reason != codeVersion || m.Version == ProtocolVersion {
		t.Fatalf("refused with %+v", m)
	}
	hm, _ = startHost(t, quick)
	r = dialRaw(t, hm)
	r.send(old)
	r.expect(msgWelcome)
}
