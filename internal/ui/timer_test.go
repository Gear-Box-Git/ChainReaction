package ui

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/match"
)

func TestCountdown(t *testing.T) {
	r := newTimedRig(t, both, moves(at(0, 0)))
	if r.s.countDown(9.9) || r.s.secondsLeft() != 1 || r.m.timeUps != 0 {
		t.Fatal("ran out early")
	}
	if !r.s.countDown(0.2) || r.m.timeUps != 1 {
		t.Fatal("the match was not told")
	}
	if r.s.countDown(20) || r.s.place(at(4, 4)) || r.m.timeUps != 1 || len(r.m.submitted) != 0 {
		t.Fatal("acted again before the match answered")
	}
	late := played(game.P2, at(3, 3))
	late.TimedOut = true
	r.push(late)
	if n := r.s.takeNotice(); n != "Time's up! Ben's orb went to D4" {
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
	r := newTimedRig(t, both, moves(at(0, 0), at(7, 7)))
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
	r.push(match.RoundStarted{Round: 1, Starter: game.P1, TurnTime: 10})
	if r.s.limit != 10 || r.s.left != 10 {
		t.Fatal("a new round should start with a full clock")
	}
}

func TestOnlyTurnsMadeHereAreTimed(t *testing.T) {
	r := newTimedRig(t, onlyP1, moves(at(0, 0)))
	if r.s.countDown(20) {
		t.Fatal("moved for the opponent")
	}
	if r.s.left != 0 {
		t.Fatal("the opponent's clock is not shown")
	}
	r.push(played(game.P2, at(3, 3)))
	r.finish()
	r.s.hold = true // the opponent should not have to wait for an answer
	if !r.s.countDown(20) {
		t.Fatal("a question stopped the clock of a network match")
	}
	r = newRig(t, both, nil)
	if r.s.countDown(1000) {
		t.Fatal("a match without a limit ran out of time")
	}
	r = newTimedRig(t, both, almostWon)
	r.push(winning)
	r.finish()
	if r.s.countDown(20) {
		t.Fatal("the clock ran after the end")
	}
}

func TestTimeSettingByKeyboard(t *testing.T) {
	a := newTestApp()
	a.show(newSetupScreen(a))
	s := a.screen.(*setupScreen)
	if turnTimes[s.time.chosen] != 0 {
		t.Fatal("a game is timed without being asked to")
	}
	a.run(key(ebiten.KeyTab))
	a.run(key(ebiten.KeyTab))
	a.run(key(ebiten.KeyArrowRight)) // 5 seconds
	a.run(key(ebiten.KeyEnter))
	p, ok := a.screen.(*playScreen)
	if !ok || !p.s.shared() || p.s.limit != 5 {
		t.Fatalf("on %T", a.screen)
	}
	for range 6 {
		a.run(key())
	}
	if len(p.s.turns) != 1 {
		t.Fatalf("%d turns after six seconds", len(p.s.turns))
	}

	// The game against the computer suggests the same limit, and can drop it.
	a.show(newSoloScreen(a))
	if n := turnTimes[a.screen.(*soloScreen).time.chosen]; n != 5 {
		t.Fatalf("suggests %d seconds", n)
	}
	a.run(key(ebiten.KeyTab))
	a.run(key(ebiten.KeyTab))
	a.run(key(ebiten.KeyArrowLeft))
	a.run(key(ebiten.KeyEnter))
	if p, ok := a.screen.(*playScreen); !ok || !p.s.solo() || p.s.limit != 0 || a.settings.TurnTime != 0 {
		t.Fatalf("on %T, %d seconds", a.screen, a.settings.TurnTime)
	}
}

// A finger still on the board when time runs out must not play for the opponent.
func TestCountdownDropsTheTouch(t *testing.T) {
	a, _ := newTabletApp(t)
	a.play(match.NewLocal([2]string{"Ada", "Ben"}, 5), nil)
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
