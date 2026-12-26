package ui

import (
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
)

// widget is a control that can hold the keyboard focus.
type widget interface {
	bounds() gfx.Rect
	enabled() bool
	cursor() ebiten.CursorShapeType
	// update reports whether the widget was activated.
	update(in *input, focused bool) bool
	draw(c *gfx.Canvas, focused bool)
}

// form is a group of widgets sharing one keyboard focus.
type form struct {
	widgets []widget
	focus   int  // index of the focused widget, or -1
	ring    bool // the keyboard is in use, so show where the focus is
	submit  func()
}

func newForm(widgets ...widget) *form { return &form{widgets: widgets, focus: -1} }

// focusOn gives w the focus without drawing attention to it.
func (f *form) focusOn(w widget) {
	for i := range f.widgets {
		if f.widgets[i] == w {
			f.focus = i
		}
	}
}

func (f *form) focused(w widget) bool { return f.focus >= 0 && f.widgets[f.focus] == w }

// move shifts the focus to the next enabled widget in direction d.
func (f *form) move(d int) {
	f.ring = true
	n := len(f.widgets)
	at := f.focus
	if at < 0 && d < 0 {
		at = 0
	}
	for range n {
		at = (at + d + n) % n
		if f.widgets[at].enabled() {
			f.focus = at
			return
		}
	}
	f.focus = -1
}

// update runs the widgets and performs the action of an activated button.
func (f *form) update(a *App, in *input) {
	if in.click {
		f.ring = false
		f.focus = -1
		for i, w := range f.widgets {
			if w.enabled() && in.over(w.bounds()) {
				f.focus = i
			}
		}
	}
	if in.hit(ebiten.KeyTab) {
		if in.shift {
			f.move(-1)
		} else {
			f.move(1)
		}
	}
	if f.focus >= 0 && !f.widgets[f.focus].enabled() {
		f.focus = -1
	}
	if fl, ok := f.touched(in); ok {
		a.edit(fl)
	}
	var fired func()
	for i, w := range f.widgets {
		if w.enabled() && in.over(w.bounds()) {
			a.cursor = w.cursor()
		}
		if !w.update(in, i == f.focus) {
			continue
		}
		if b, ok := w.(*button); ok {
			fired = b.action
		} else {
			fired = f.submit
		}
	}
	// Run last: an action may replace this very form.
	if fired != nil {
		a.sound.Click()
		fired()
	}
}

// touched returns the field a finger has just tapped, if it was one.
func (f *form) touched(in *input) (*field, bool) {
	if !in.touch || !in.release || f.focus < 0 || !in.over(f.widgets[f.focus].bounds()) {
		return nil, false
	}
	fl, ok := f.widgets[f.focus].(*field)
	return fl, ok
}

// arrows lets the up and down keys walk the focus, for menus.
func (f *form) arrows(in *input) {
	if in.repeat(ebiten.KeyArrowDown) {
		f.move(1)
	}
	if in.repeat(ebiten.KeyArrowUp) {
		f.move(-1)
	}
}

func (f *form) draw(c *gfx.Canvas) {
	for i, w := range f.widgets {
		_, isField := w.(*field)
		w.draw(c, i == f.focus && (f.ring || isField))
	}
}
