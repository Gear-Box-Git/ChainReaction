package ui

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
	"github.com/Gear-Box-Git/ChainReaction/internal/match"
)

type fakeSystem struct {
	asked  string // label of the field being edited
	online bool
	left   bool
}

func (s *fakeSystem) EditText(label, _ string, _ int) { s.asked = label }
func (s *fakeSystem) StopEditing()                    { s.asked = "" }
func (s *fakeSystem) ReadClipboard() string           { return "" }
func (s *fakeSystem) WriteClipboard(string) bool      { return true }
func (s *fakeSystem) Share(string)                    {}
func (s *fakeSystem) SetOnline(on bool)               { s.online = on }
func (s *fakeSystem) Leave()                          { s.left = true }

func newTabletApp(t *testing.T) (*App, *fakeSystem) {
	s := &fakeSystem{}
	system, tablet = s, true
	t.Cleanup(func() { system, tablet = nil, false })
	return newTestApp(), s
}

// touch moves a finger down at the first point, over the others, and off again.
func (a *App) touch(points ...[2]float64) {
	in := func(p [2]float64) *input {
		i := key()
		i.touch, i.moved, i.x, i.y = true, true, p[0], p[1]
		return i
	}
	for i, p := range points {
		down := in(p)
		down.down, down.click = true, i == 0
		a.tick(down)
	}
	up := in(points[len(points)-1])
	up.release = true
	a.tick(up)
	for range 60 {
		a.tick(in([2]float64{nowhere, nowhere}))
	}
}

func centre(r gfx.Rect) [2]float64 {
	x, y := r.Center()
	return [2]float64{x, y}
}

// spot returns the middle of a cell in design units.
func spot(row, col int) [2]float64 {
	grid := boardRect.Inset(boardRect.W * 0.05)
	pitch := grid.W / game.Size
	return [2]float64{grid.X + (float64(col)+0.5)*pitch, grid.Y + (float64(row)+0.5)*pitch}
}

func TestPlayingByTouch(t *testing.T) {
	a, _ := newTabletApp(t)
	a.play(match.NewLocal([2]string{"Ada", "Ben"}, 0), nil)
	p := a.screen.(*playScreen)

	a.touch(spot(2, 2), spot(2, 3)) // corrected before lifting
	if len(p.s.turns) != 1 || p.s.turns[0].Move.Pos != (game.Pos{Row: 2, Col: 3}) {
		t.Fatalf("turns after the first touch: %+v", p.s.turns)
	}
	if p.grid.pointing {
		t.Fatal("a cell is still lit after the finger left")
	}
	a.touch(spot(5, 5), centre(historyRect)) // taken back
	a.touch(centre(historyRect), spot(5, 5)) // never meant for the board
	if len(p.s.turns) != 1 {
		t.Fatalf("%d turns", len(p.s.turns))
	}

	// Closing a dialog must not place an orb on what is behind it.
	a.Back()
	in := key()
	a.pollSystem(in)
	a.run(in)
	if p.confirm == nil {
		t.Fatal("the back button did not ask")
	}
	a.touch(centre(p.confirm.form.widgets[0].bounds()))
	if p.confirm != nil || len(p.s.turns) != 1 {
		t.Fatalf("dialog open: %v, %d turns", p.confirm != nil, len(p.s.turns))
	}
}

func TestHistoryByTouch(t *testing.T) {
	a, _ := newTabletApp(t)
	a.play(match.NewLocal([2]string{"Ada", "Ben"}, 0), nil)
	p := a.screen.(*playScreen)
	for i := range 32 { // spread out, so that nothing explodes
		row := i / 8
		a.touch(spot(row*2+(i%8)%2, i%8))
	}
	if p.history.maxScroll() == 0 {
		t.Fatal("the list fits")
	}
	x, y := historyRect.Center()
	bottom := p.history.scroll
	a.touch([2]float64{x, y}, [2]float64{x, y + 60}, [2]float64{x, y + 120})
	if p.s.review != live || p.history.scroll != bottom-120 {
		t.Fatalf("review %d, scrolled by %v", p.s.review, bottom-p.history.scroll)
	}
	// On a slow tablet the whole movement can fall between two ticks.
	down, up := key(), key()
	down.touch, down.click, down.down, down.x, down.y = true, true, true, x, y
	up.touch, up.release, up.x, up.y = true, true, x, y+60
	a.tick(down)
	a.run(up)
	if p.s.review != live || p.history.scroll > bottom-179 {
		t.Fatalf("quick drag: review %d, scrolled by %v", p.s.review, bottom-p.history.scroll)
	}
	a.touch([2]float64{x, y})
	if p.s.review == live {
		t.Fatal("a tap did not open the turn")
	}
}

func TestEditingByTouch(t *testing.T) {
	a, s := newTabletApp(t)
	a.show(newInternetScreen(a, "", ""))
	screen := a.screen.(*internetScreen)
	a.touch(centre(screen.name.rect))
	if s.asked != "Your name" {
		t.Fatalf("asked for %q", s.asked)
	}
	a.Edited("Grace")
	a.pollSystem(key())
	if screen.name.value() != "Grace" {
		t.Fatalf("name is %q", screen.name.value())
	}
	a.touch(centre(screen.invite.rect))
	a.showTitle()
	if s.asked != "" {
		t.Fatal("the keyboard outlived the screen")
	}
	a.Edited("late")
	a.pollSystem(key())
	a.run(key(ebiten.KeyEscape))
	if !s.left {
		t.Fatal("back on the title screen should leave the app")
	}
}

func TestOnlineIsReported(t *testing.T) {
	a, s := newTabletApp(t)
	a.play(&fakeMatch{controls: onlyP1}, nil)
	a.run(key())
	if !s.online {
		t.Fatal("a network match was not reported")
	}
	a.showTitle()
	a.run(key())
	if s.online {
		t.Fatal("still online on the title screen")
	}
}

func TestPollTouch(t *testing.T) {
	c := &gfx.Canvas{Scale: 2}
	var in input
	var q touches
	type state struct {
		x                    float64
		click, down, release bool
	}
	expect := func(what string, want state) {
		t.Helper()
		in.pollTouch(c, &q)
		if got := (state{in.x, in.click, in.down, in.release}); got != want {
			t.Fatalf("%s: got %+v, want %+v", what, got, want)
		}
	}
	add := func(p TouchPhase, x float64) { q.add(touchEvent{p, x, 0}) }

	add(TouchDown, 20) // two taps between two ticks
	add(TouchUp, 20)
	add(TouchDown, 40)
	add(TouchMove, 60)
	add(TouchUp, 60)
	expect("first tap", state{10, true, true, false})
	expect("its end", state{10, false, false, true})
	expect("second tap", state{30, true, true, false})
	expect("its end", state{30, false, false, true})
	expect("rest", state{nowhere, false, false, false})

	add(TouchDown, 20)
	expect("touch", state{10, true, true, false})
	expect("held", state{10, false, true, false})
	add(TouchCancel, 0)
	expect("cancelled", state{nowhere, false, false, false})
	add(TouchUp, 20)
	expect("stray end", state{nowhere, false, false, false})
}
