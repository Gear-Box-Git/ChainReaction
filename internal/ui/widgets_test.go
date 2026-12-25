package ui

import (
	"path/filepath"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
	"github.com/Gear-Box-Git/ChainReaction/internal/theme"
)

func key(k ...ebiten.Key) *input {
	return &input{dt: 1.0 / 60, x: nowhere, y: nowhere, hits: k, repeats: k}
}

func typed(s string) *input {
	in := key()
	in.chars = []rune(s)
	return in
}

func TestFieldEditing(t *testing.T) {
	f := newField(gfx.Rect{W: 200, H: 50}, "Name", "", "Ada", 8)
	f.update(key(), true)
	for _, step := range []struct {
		in   *input
		want string
	}{
		{typed("m"), "Adam"},
		{key(ebiten.KeyHome), "Adam"},
		{typed("X"), "XAdam"},
		{key(ebiten.KeyDelete), "Xdam"},
		{key(ebiten.KeyArrowRight), "Xdam"},
		{key(ebiten.KeyBackspace), "Xam"},
		{key(ebiten.KeyEnd), "Xam"},
		{typed("\t漢12345678"), "Xam12345"},
	} {
		f.update(step.in, true)
		if f.value() != step.want {
			t.Fatalf("got %q, want %q", f.value(), step.want)
		}
	}
	all := key()
	all.control, all.letters = true, "a"
	f.update(all, true)
	f.update(typed("B"), true)
	if f.value() != "B" {
		t.Fatalf("typing over a selection gave %q", f.value())
	}
	if !f.update(key(ebiten.KeyEnter), true) {
		t.Fatal("Enter was not reported")
	}
}

func TestFocusSkipsDisabledWidgets(t *testing.T) {
	a, b, c := &button{}, &button{disabled: true}, &button{}
	f := newForm(a, b, c)
	f.move(1)
	f.move(1)
	if !f.focused(c) {
		t.Fatalf("focus = %d", f.focus)
	}
	f.move(-1)
	if !f.focused(a) {
		t.Fatalf("focus = %d", f.focus)
	}
}

func TestButtonFiresOnlyWhenReleasedOverIt(t *testing.T) {
	b := &button{rect: gfx.Rect{W: 10, H: 10}}
	press := &input{x: 5, y: 5, click: true, down: true}
	b.update(press, false)
	if b.update(&input{x: 50, y: 5, release: true}, false) {
		t.Fatal("fired although the pointer had left")
	}
	b.update(press, false)
	if !b.update(&input{x: 5, y: 5, release: true}, false) {
		t.Fatal("did not fire")
	}
}

func TestHistoryFollowsUntilScrolled(t *testing.T) {
	var cells []game.Pos
	for i := range 40 { // both players fill cells of their own, far apart
		cells = append(cells, at(i%2*4+i/2%3, i/6))
	}
	r := newRig(t, both, moves(cells...))
	h := newHistory(r.s, gfx.Rect{W: 300, H: 200})
	settle := func(in *input) {
		h.update(in, false)
		for range 120 {
			h.update(key(), false)
		}
	}
	settle(key())
	if h.scroll != h.maxScroll() || h.scroll == 0 {
		t.Fatalf("scroll = %v, want the end", h.scroll)
	}
	settle(&input{x: 10, y: 50, wheel: 3})
	was := h.scroll
	if h.follow || was >= h.maxScroll() {
		t.Fatal("the wheel did not scroll up")
	}
	next := r.s.state.Turn()
	r.push(played(next, cells[int(next)-1]))
	settle(key())
	if h.scroll != was {
		t.Fatal("a new turn moved the list away from where the user left it")
	}
	h.update(&input{x: 10, y: 20, click: true}, false)
	if r.s.review != int((20-6+was)/rowHeight) {
		t.Fatalf("review = %d", r.s.review)
	}
}

func TestHistoryFollowsAgainInANewRound(t *testing.T) {
	r := newRig(t, both, moves(at(0, 0), at(7, 7)))
	h := newHistory(r.s, gfx.Rect{W: 300, H: 200})
	h.update(&input{x: 10, y: 50, wheel: 3}, false) // with nothing to scroll yet
	h.update(key(), false)
	if !h.follow {
		t.Fatal("the wheel stopped a short list from following")
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "settings.json")
	s := loadSettings(path)
	s.Players[1], s.Muted = "Ben", true
	s.save()
	if got := loadSettings(path); got.Players[1] != "Ben" || !got.Muted {
		t.Fatalf("loaded %+v", got)
	}
	loadSettings("").save() // must not fail or write anywhere
}

func TestFitShortensWithEllipsis(t *testing.T) {
	got := fit("Wilhelmina Featherstonehaugh", theme.Display, 22, 120)
	if got == "" || gfx.TextWidth(got, theme.Display, 22) > 120 {
		t.Fatalf("got %q", got)
	}
}

func TestHelpFiguresExplode(t *testing.T) {
	for i, f := range newHelpScreen(&App{}).figures {
		if len(f.turn.Waves) == 0 || f.turn.Winner != game.None {
			t.Errorf("figure %d: %d waves, winner %d", i, len(f.turn.Waves), f.turn.Winner)
		}
	}
}
