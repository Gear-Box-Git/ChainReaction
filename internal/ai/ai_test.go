package ai

import (
	"math/rand/v2"
	"testing"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
)

// The search has its own fast version of the rules, which must never disagree
// with the real ones.
func TestSearchFollowsTheRules(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for range 300 {
		s := game.New(game.P1)
		for s.Winner() == game.None {
			me, b := s.Turn(), s.Board()
			fast := newBoard(&b, me)
			moves := fast.moves(1, nil)
			m := moves[rng.IntN(len(moves))]
			won := fast.play(int(m), 1)
			if _, err := s.Play(game.Move{Player: me, Pos: position(int(m))}); err != nil {
				t.Fatal(err)
			}
			b = s.Board()
			if won != (s.Winner() == me) || fast != newBoard(&b, me) {
				t.Fatalf("different outcome after %d moves", s.MoveCount())
			}
		}
	}
}

// play lets two levels play one game and returns the winner.
func play(t *testing.T, p1, p2 Level, seed uint64) game.Player {
	s := game.New(game.P1)
	for s.Winner() == game.None {
		level := p1
		if s.Turn() == game.P2 {
			level = p2
		}
		at := Choose(s.Board(), s.Turn(), level, seed+uint64(s.MoveCount()))
		if _, err := s.Play(game.Move{Player: s.Turn(), Pos: at}); err != nil {
			t.Fatalf("%v played %v: %v", s.Turn(), at, err)
		}
	}
	return s.Winner()
}

func TestMediumBeatsEasy(t *testing.T) {
	const games = 40
	won := 0
	for i := range games {
		levels, medium := [2]Level{Medium, Easy}, game.P1
		if i%2 == 1 {
			levels, medium = [2]Level{Easy, Medium}, game.P2
		}
		if play(t, levels[0], levels[1], uint64(i)*1000) == medium {
			won++
		}
	}
	if won < games*3/4 {
		t.Fatalf("Medium won %d of %d", won, games)
	}
}

func TestTakesAWin(t *testing.T) {
	var b game.Board
	b[0][0] = game.Cell{Owner: game.P2, Count: 1}
	b[0][1] = game.Cell{Owner: game.P1, Count: 1}
	b[5][5] = game.Cell{Owner: game.P2, Count: 3}
	for _, level := range []Level{Medium, Hard} {
		if at := Choose(b, game.P2, level, 7); at != (game.Pos{}) {
			t.Errorf("level %d played %v instead of winning with A1", level, at)
		}
	}
}

// P1 threatens to win from A1 by taking B1, P2's only cell. P2 has to answer.
func TestAvoidsALoss(t *testing.T) {
	var b game.Board
	b[0][0] = game.Cell{Owner: game.P1, Count: 1}
	b[0][1] = game.Cell{Owner: game.P2, Count: 1}
	for _, level := range []Level{Medium, Hard} {
		s := newBoard(&b, game.P2)
		at := Choose(b, game.P2, level, 3)
		s.play(at.Row*game.Size+at.Col, 1)
		for _, m := range s.moves(-1, nil) {
			next := s
			if next.play(int(m), -1) {
				t.Errorf("level %d played %v and loses to %v", level, at, position(int(m)))
			}
		}
	}
}

func TestSameSeedSameMove(t *testing.T) {
	var b game.Board
	b[2][2] = game.Cell{Owner: game.P1, Count: 2}
	for level := range Level(Levels) {
		if x, y := Choose(b, game.P2, level, 42), Choose(b, game.P2, level, 42); x != y {
			t.Errorf("level %d played %v, then %v", level, x, y)
		}
	}
}

func BenchmarkHard(b *testing.B) {
	s := game.New(game.P1)
	for i := range 24 {
		at := Choose(s.Board(), s.Turn(), Medium, uint64(i))
		if _, err := s.Play(game.Move{Player: s.Turn(), Pos: at}); err != nil {
			b.Fatal(err)
		}
	}
	for b.Loop() {
		Choose(s.Board(), s.Turn(), Hard, 1)
	}
}
