package match

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
)

func TestSoloReplies(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewSolo([2]string{"Ann", "Computer"}, 0, func(b game.Board, me game.Player) game.Pos {
			if me != game.P2 || b.Orbs(game.P1) != 1 {
				t.Errorf("asked to move for %v on %v", me, b)
			}
			return game.Pos{Row: 7}
		})
		s.Proceed() // not the computer's turn
		s.Submit(game.Pos{})
		s.Submit(game.Pos{}) // nor the player's
		time.Sleep(time.Minute)
		if ev := s.Poll(); len(ev) != 3 || ev[2] != (MoveRejected{Reason: game.ErrNotYourTurn.Error()}) {
			t.Fatalf("events = %+v", ev)
		}
		s.Proceed()
		s.Proceed()
		time.Sleep(thinkTime / 2)
		if ev := s.Poll(); len(ev) != 0 {
			t.Fatalf("moved at once: %+v", ev)
		}
		time.Sleep(thinkTime)
		ev := s.Poll()
		if len(ev) != 1 || ev[0].(MovePlayed).Move != (game.Move{Player: game.P2, Pos: game.Pos{Row: 7}}) {
			t.Fatalf("events = %+v", ev)
		}
	})
}

func TestSoloForgetsAMoveForAnOldRound(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewSolo([2]string{}, 0, func(game.Board, game.Player) game.Pos { return game.Pos{Row: 7} })
		s.Submit(game.Pos{})
		s.Proceed()
		s.RequestNewRound()
		s.Submit(game.Pos{Row: 1}) // the computer is to move again
		s.Poll()
		time.Sleep(2 * thinkTime)
		if ev := s.Poll(); len(ev) != 0 {
			t.Fatalf("events = %+v", ev)
		}
		s.Proceed()
		s.Close()
		s.Proceed()
		time.Sleep(2 * thinkTime)
		if ev := s.Poll(); len(ev) != 0 {
			t.Fatalf("moved after closing: %+v", ev)
		}
	})
}
