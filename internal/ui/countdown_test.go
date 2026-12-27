package ui

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/match"
)

func TestCountdownPlaysALegalMove(t *testing.T) {
	r := newRig(t, both, moves(at(0, 0)))
	r.s.setLimit(10)
	if r.s.countDown(9.9) || r.s.secondsLeft() != 1 || len(r.m.submitted) != 0 {
		t.Fatal("ran out early")
	}
	if !r.s.countDown(0.2) || len(r.m.submitted) != 1 {
		t.Fatal("no move was made")
	}
	to := r.m.submitted[0]
	if r.s.state.Validate(game.Move{Player: game.P2, Pos: to}) != nil {
		t.Fatalf("%v is not legal", to)
	}
	if r.s.countDown(20) || r.s.place(at(4, 4)) || len(r.m.submitted) != 1 {
		t.Fatal("a second move was made")
	}
	r.push(played(game.P2, to))
	if n := r.s.takeNotice(); n != "Time's up! Ben's orb went to "+to.String() {
		t.Fatalf("notice = %q", n)
	}
	if r.s.countDown(20) {
		t.Fatal("the clock ran during the animation")
	}
	r.finish()
	if !r.s.counting() || r.s.left != 10 {
		t.Fatalf("the next turn has %v seconds", r.s.left)
	}
	r.s.place(at(5, 5))
	r.push(played(game.P1, at(5, 5)))
	if n := r.s.takeNotice(); n != "" {
		t.Fatalf("notice after a move in time: %q", n)
	}
}

func TestCountdownDuringQuestionsAndReviews(t *testing.T) {
	r := newRig(t, both, moves(at(0, 0), at(7, 7)))
	r.s.setLimit(10)
	r.s.hold = true
	r.s.countDown(20)
	if r.s.left != 10 {
		t.Fatal("the clock ran while a question was open")
	}
	r.s.hold = false
	r.s.lookBack(0)
	if !r.s.countDown(20) || r.s.review != live {
		t.Fatal("looking back stopped the clock")
	}
	r.push(played(game.P1, at(3, 3)))
	r.s.lookBack(0) // in the middle of the animation
	if !r.s.countDown(20) || r.s.review != live {
		t.Fatal("looking back during an animation stopped the clock")
	}
	r.push(match.RoundStarted{Round: 1, Starter: game.P1})
	if r.s.limit != 10 || r.s.left != 10 || r.s.timedOut {
		t.Fatal("a new round should start with a full clock")
	}
}

func TestOnlyTurnsMadeHereAreTimed(t *testing.T) {
	r := newRig(t, onlyP1, moves(at(0, 0)))
	r.s.setLimit(10)
	if r.s.countDown(20) {
		t.Fatal("moved for the opponent")
	}
	r = newRig(t, both, nil)
	if r.s.countDown(1000) {
		t.Fatal("a match without a limit ran out of time")
	}
	r = newRig(t, both, almostWon)
	r.s.setLimit(10)
	r.push(winning)
	r.finish()
	if r.s.countDown(20) {
		t.Fatal("the clock ran after the end")
	}
}

func TestCountdownByKeyboard(t *testing.T) {
	a := newTestApp()
	for range 3 {
		a.run(key(ebiten.KeyArrowDown))
	}
	a.run(key(ebiten.KeyEnter))
	s, ok := a.screen.(*countdownScreen)
	if !ok {
		t.Fatalf("on %T", a.screen)
	}
	if n := turnTimes[s.time.chosen]; n != 10 {
		t.Fatalf("suggests %d seconds", n)
	}
	a.run(key(ebiten.KeyArrowRight)) // a friend
	for range 3 {
		a.run(key(ebiten.KeyTab))
	}
	a.run(key(ebiten.KeyArrowLeft)) // 5 seconds
	a.run(key(ebiten.KeyEnter))
	p, ok := a.screen.(*playScreen)
	if !ok || !p.s.shared() || p.s.limit != 5 || a.settings.TurnTime != 5 {
		t.Fatalf("on %T, %d seconds", a.screen, a.settings.TurnTime)
	}
	for range 6 {
		a.run(key())
	}
	if len(p.s.turns) != 1 {
		t.Fatalf("%d turns after six seconds", len(p.s.turns))
	}
}

// A finger still on the board when time runs out must not play for the opponent.
func TestCountdownDropsTheTouch(t *testing.T) {
	a, _ := newTabletApp(t)
	a.playTimed(match.NewLocal([2]string{"Ada", "Ben"}), 5)
	p := a.screen.(*playScreen)
	finger := func() *input {
		in := key()
		in.touch, in.x, in.y = true, spot(3, 3)[0], spot(3, 3)[1]
		return in
	}
	down := finger()
	down.click, down.down = true, true
	a.tick(down)
	for range 7 * 60 {
		held := finger()
		held.down = true
		a.tick(held)
	}
	up := finger()
	up.release = true
	a.run(up)
	if len(p.s.turns) != 1 {
		t.Fatalf("%d turns", len(p.s.turns))
	}
}
