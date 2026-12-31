package match

import (
	"testing"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
)

func TestLocalRoundsAndScore(t *testing.T) {
	l := NewLocal([2]string{"Ann", "Bo"}, 0)
	start := l.Poll()[0].(RoundStarted)
	if start.Round != 1 || start.Starter != game.P1 || start.Names[1] != "Bo" {
		t.Fatalf("start = %+v", start)
	}
	l.Submit(game.Pos{Row: 4, Col: 4})
	l.RequestNewRound()
	ev := l.Poll()
	if r := ev[1].(RoundStarted); r.Round != 1 || r.Starter != game.P1 || len(r.Moves) != 0 || r.Wins != [2]int{} {
		t.Fatalf("restart = %+v", r)
	}
	l.Submit(game.Pos{})
	l.Submit(game.Pos{})
	l.Submit(game.Pos{Col: 1})
	l.Submit(game.Pos{})
	ev = l.Poll()
	if _, ok := ev[1].(MoveRejected); !ok {
		t.Fatalf("placing on the opponent gave %+v", ev[1])
	}
	if m := ev[3].(MovePlayed); m.Wins != [2]int{1, 0} {
		t.Fatalf("winning move = %+v", m)
	}
	l.RequestNewRound()
	if r := l.Poll()[0].(RoundStarted); r.Round != 2 || r.Starter != game.P2 || r.Wins != [2]int{1, 0} {
		t.Fatalf("rematch = %+v", r)
	}
}

func TestTimeUpPlaysARandomLegalMove(t *testing.T) {
	seen := map[game.Pos]bool{}
	for range 50 {
		l := NewLocal([2]string{"Ann", "Bo"}, 10)
		l.Submit(game.Pos{})
		l.TimeUp()
		ev := l.Poll()
		if n := ev[0].(RoundStarted).TurnTime; n != 10 {
			t.Fatalf("%d seconds per turn", n)
		}
		m := ev[2].(MovePlayed)
		if !m.TimedOut || m.Move.Player != game.P2 || m.Move.Pos == (game.Pos{}) {
			t.Fatalf("move = %+v", m)
		}
		seen[m.Move.Pos] = true
	}
	if len(seen) < 10 {
		t.Fatalf("only ever picks %v", seen)
	}
}
