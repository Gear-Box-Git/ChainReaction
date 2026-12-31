package ui

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/ai"
	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/match"
)

type silence struct{ muted bool }

func (*silence) Place(int)         {}
func (*silence) Explode(int, int)  {}
func (*silence) Win()              {}
func (*silence) Click()            {}
func (*silence) Reject()           {}
func (*silence) Tick()             {}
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
	a.play(match.NewLocal([2]string{"Ada", "Ben"}, 0), nil)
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
		m := match.NewLocal([2]string{"Ada", "Ben"}, 0)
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
	m := match.NewLocal([2]string{"Ada", "Ben"}, 0)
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

func TestSoloByKeyboard(t *testing.T) {
	a := newTestApp()
	a.run(key(ebiten.KeyArrowDown))
	a.run(key(ebiten.KeyEnter))
	if _, ok := a.screen.(*soloScreen); !ok {
		t.Fatalf("on %T", a.screen)
	}
	a.run(key(ebiten.KeyTab))
	a.run(key(ebiten.KeyArrowRight))
	a.run(key(ebiten.KeyEnter))
	p, ok := a.screen.(*playScreen)
	if !ok || !p.s.solo() || p.s.networked() || p.s.me() != game.P1 || a.settings.level() != 2 {
		t.Fatalf("on %T, level %d", a.screen, a.settings.level())
	}
}

// soloFake is a fakeMatch against the computer that counts its cues.
type soloFake struct {
	fakeMatch
	cues int
}

func (m *soloFake) Proceed() { m.cues++ }

func TestComputerWaitsForThePlayer(t *testing.T) {
	m := &soloFake{fakeMatch: fakeMatch{controls: onlyP1}}
	b := &fakeBoard{}
	s := newSession(m, b, []match.Event{match.RoundStarted{Round: 1, Starter: game.P1}})
	cued := func() bool {
		m.cues = 0
		s.update()
		return m.cues > 0
	}
	m.Push(played(game.P1, at(2, 2)))
	if cued() {
		t.Fatal("cued while the player's orb was dropping")
	}
	b.finish()
	s.hold = true
	if cued() {
		t.Fatal("cued while a question was open")
	}
	s.hold = false
	if !cued() {
		t.Fatal("never cued")
	}
	m.Push(played(game.P2, at(5, 5)))
	s.update()
	b.finish()
	s.update()
	s.lookBack(0)
	if cued() {
		t.Fatal("cued while the player was looking back")
	}
}

// Plays a whole round on the game screen and then the start of a
// rematch, which the computer opens because it went second before.
func TestSoloRoundAndRematch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newTestApp()
		easy := func(b game.Board, me game.Player) game.Pos { return ai.Choose(b, me, ai.Easy, 1) }
		a.play(match.NewSolo([2]string{"Ada", "Computer"}, 0, easy), nil)
		p := a.screen.(*playScreen)
		until := func(what string, done func() bool) {
			for range 100_000 {
				if done() {
					return
				}
				if p.s.canPlay() {
					p.s.place(ai.Choose(p.s.state.Board(), game.P1, ai.Easy, 2))
				}
				a.tick(key())
				time.Sleep(time.Second / 60)
			}
			t.Fatalf("waited in vain for %s", what)
		}
		until("a winner", func() bool { return p.s.winner().Valid() })
		if w := p.s.wins(); w[0]+w[1] != 1 {
			t.Fatalf("score %v", w)
		}
		rematch := key()
		rematch.letters = "r"
		a.tick(rematch)
		until("the computer to open", func() bool { return p.s.round == 2 && p.s.revealed > 0 })
		if m := p.s.turns[0].Move; m.Player != game.P2 {
			t.Fatalf("%v opened the rematch", m.Player)
		}
		a.showTitle()
	})
}
