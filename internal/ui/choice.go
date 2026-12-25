package ui

import (
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
	"github.com/Gear-Box-Git/ChainReaction/internal/theme"
)

// choice is a row of options of which exactly one is chosen, with a label
// above it.
type choice struct {
	rect    gfx.Rect // the row, without the label
	label   string
	options []string
	chosen  int

	hover int // index of the option under the pointer, or -1
}

func (o *choice) bounds() gfx.Rect               { return o.rect }
func (o *choice) enabled() bool                  { return true }
func (o *choice) cursor() ebiten.CursorShapeType { return ebiten.CursorShapePointer }

func (o *choice) option(i int) gfx.Rect {
	w := o.rect.W / float64(len(o.options))
	return gfx.Rect{X: o.rect.X + float64(i)*w, Y: o.rect.Y, W: w, H: o.rect.H}
}

// update changes the choice and, like a field, reports whether Enter was
// pressed.
func (o *choice) update(in *input, focused bool) bool {
	o.hover = -1
	for i := range o.options {
		if in.over(o.option(i)) {
			o.hover = i
		}
	}
	if in.click && o.hover >= 0 {
		o.chosen = o.hover
	}
	if !focused {
		return false
	}
	if in.repeat(ebiten.KeyArrowLeft) {
		o.chosen = max(0, o.chosen-1)
	}
	if in.repeat(ebiten.KeyArrowRight) {
		o.chosen = min(len(o.options)-1, o.chosen+1)
	}
	return in.hit(ebiten.KeyEnter, ebiten.KeyNumpadEnter)
}

func (o *choice) draw(c *gfx.Canvas, focused bool) {
	c.Text(o.label, theme.BodyBold, sizeBody, o.rect.X, o.rect.Y-18, gfx.Left, theme.Muted)
	c.FillRect(o.rect, 6, theme.Panel)
	c.StrokeRect(o.rect, 6, 1.5, theme.Line)
	for i, label := range o.options {
		r := o.option(i)
		ink := theme.Muted
		switch i {
		case o.chosen:
			c.FillRect(r.Inset(5), 4, theme.Text)
			ink = theme.Background
		case o.hover:
			c.FillRect(r.Inset(5), 4, theme.Raised)
			ink = theme.Text
		}
		c.Text(label, theme.Display, sizeLabel, r.X+r.W/2, r.Y+r.H/2, gfx.Center, ink)
	}
	if focused {
		focusRing(c, o.rect)
	}
}
