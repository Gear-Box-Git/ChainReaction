package ui

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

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
