package ui

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/match"
)

type silence struct{ muted bool }

func (*silence) Place(int)         {}
func (*silence) Explode(int, int)  {}
func (*silence) Win()              {}
func (*silence) Click()            {}
func (*silence) Reject()           {}
func (s *silence) SetMuted(m bool) { s.muted = m }
func (s *silence) Muted() bool     { return s.muted }

func newTestApp() *App {
	a := &App{sound: &silence{}, settings: &settings{}, demo: newDemo()}
	a.showTitle()
	return a
}

// run feeds one tick of input to the app and then a second of silence.
func (a *App) run(in *input) {
	a.tick(in)
	for range 60 {
		a.tick(key())
	}
}

func TestPlayingByKeyboard(t *testing.T) {
	a := newTestApp()
	a.play(match.NewLocal([2]string{"Ada", "Ben"}), nil)
	p := a.screen.(*playScreen)
	for _, k := range []ebiten.Key{
		ebiten.KeyArrowDown, ebiten.KeyEnter, // the first arrow only shows the cursor
		ebiten.KeyArrowRight, ebiten.KeySpace,
		ebiten.KeyPageUp,
	} {
		a.run(key(k))
	}
	if len(p.s.turns) != 2 || p.s.review != 0 {
		t.Fatalf("%d turns, review %d", len(p.s.turns), p.s.review)
	}
	a.run(key(ebiten.KeyArrowDown)) // turns the page, as the board is not live
	if p.s.review != live {
		t.Fatal("still looking back")
	}
	if !p.form.focused(p.grid) {
		t.Fatal("the arrow keys did not return to the board")
	}

	restart := key()
	restart.letters = "r"
	a.run(restart)
	if p.confirm == nil {
		t.Fatal("restarting must be confirmed")
	}
	a.run(key(ebiten.KeyTab))
	if !p.confirm.form.ring || p.confirm.form.focus != 0 {
		t.Fatal("Tab did not reach the dialog")
	}
	a.run(key(ebiten.KeyEscape))
	if p.confirm != nil || a.screen != screen(p) {
		t.Fatal("Escape should close the dialog and nothing else")
	}
	a.run(restart)
	a.run(key(ebiten.KeyTab))
	a.run(key(ebiten.KeyTab))
	a.run(key(ebiten.KeyEnter))
	if p.confirm != nil || len(p.s.turns) != 0 {
		t.Fatal("the round was not restarted")
	}
	a.run(key(ebiten.KeyEscape)) // nothing to lose, so no question
	if _, ok := a.screen.(*titleScreen); !ok {
		t.Fatalf("on %T", a.screen)
	}
}

// A restart during a chain that wins must show the win rather than swallow it.
func TestRestartDuringWinningChain(t *testing.T) {
	for _, lookBack := range []bool{false, true} {
		a := newTestApp()
		m := match.NewLocal([2]string{"Ada", "Ben"})
		a.play(m, nil)
		p := a.screen.(*playScreen)
		for _, at := range []game.Pos{{}, {Col: 1}} {
			m.Submit(at)
			a.run(key())
		}
		m.Submit(game.Pos{}) // takes B1, and with it the round
		a.tick(key())
		if p.s.winner().Valid() || p.s.chain() == nil {
			t.Fatal("no chain is running")
		}
		if lookBack {
			a.tick(key(ebiten.KeyPageUp))
		}
		restart := key()
		restart.letters = "r"
		a.run(restart)
		if p.confirm != nil || p.s.round != 1 || p.s.review != live || p.s.winner() != game.P1 {
			t.Fatalf("look back %v: round %d, review %d, winner %v", lookBack, p.s.round, p.s.review, p.s.winner())
		}
	}
}

func TestToastGivesWayToTheNextTurn(t *testing.T) {
	a := newTestApp()
	m := match.NewLocal([2]string{"Ada", "Ben"})
	a.play(m, nil)
	p := a.screen.(*playScreen)
	m.Submit(game.Pos{})
	a.run(key())
	p.s.place(game.Pos{})
	a.run(key())
	if p.toastLeft == 0 {
		t.Fatal("no word about the refused cell")
	}
	m.Submit(game.Pos{Row: 3})
	a.run(key())
	if p.toastLeft > 0 {
		t.Fatalf("%q still showing", p.toast)
	}
}

func TestMenusByKeyboard(t *testing.T) {
	a := newTestApp()
	a.run(key(ebiten.KeyArrowDown))
	a.run(key(ebiten.KeyEnter))
	if _, ok := a.screen.(*setupScreen); !ok {
		t.Fatalf("on %T", a.screen)
	}
	a.run(typed("Ada"))
	a.run(key(ebiten.KeyEnter))
	p, ok := a.screen.(*playScreen)
	if !ok || p.s.name(1) != "Ada" || p.s.name(2) != "Player 2" {
		t.Fatalf("on %T", a.screen)
	}
}
