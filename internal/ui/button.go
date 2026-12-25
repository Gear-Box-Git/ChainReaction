package ui

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
	"github.com/Gear-Box-Git/ChainReaction/internal/theme"
)

type buttonKind int

const (
	secondary buttonKind = iota
	primary              // the one thing most people come to a screen for
	quiet                // no surface until pointed at
)

const buttonHeight = 48.0

// ease moves v towards its target in about a tenth of a second.
func ease(v *float64, on bool, dt float64) {
	step := dt / 0.1
	if on {
		*v = min(1, *v+step)
	} else {
		*v = max(0, *v-step)
	}
}

type button struct {
	rect     gfx.Rect
	label    string
	kind     buttonKind
	menu     bool // an entry of a menu, with its label on the left
	disabled bool
	action   func()

	hover, press float64 // transitions, 0..1
	held         bool    // the press began on this button
}

func (b *button) bounds() gfx.Rect { return b.rect }
func (b *button) enabled() bool    { return !b.disabled }

func (b *button) cursor() ebiten.CursorShapeType { return ebiten.CursorShapePointer }

// update reports whether the button was activated.
func (b *button) update(in *input, focused bool) bool {
	over := in.over(b.rect) && !b.disabled
	if in.click {
		b.held = over
	}
	fired := b.held && in.release && over
	if !in.down {
		b.held = false
	}
	ease(&b.hover, over, in.dt)
	ease(&b.press, b.held && over, in.dt*2)
	return !b.disabled && (fired || focused && in.hit(ebiten.KeyEnter, ebiten.KeyNumpadEnter, ebiten.KeySpace))
}

func (b *button) draw(c *gfx.Canvas, focused bool) {
	var fill, ink color.NRGBA
	switch b.kind {
	case primary:
		fill = theme.Mix(theme.Mix(theme.Text, theme.Line, 0.12), theme.Text, b.hover)
		ink = theme.Background
	case quiet:
		fill = theme.Alpha(theme.Raised, b.hover)
		ink = theme.Mix(theme.Muted, theme.Text, b.hover)
	default:
		fill = theme.Mix(theme.Raised, theme.Line, b.hover)
		ink = theme.Text
	}
	if b.disabled {
		ink = theme.Alpha(theme.Muted, 0.55)
		if b.kind != quiet {
			fill = theme.Panel
		}
	}
	fill = theme.Mix(fill, theme.Background, 0.25*b.press)
	r := b.rect
	if fill.A > 0 {
		c.FillRect(r, 6, fill)
	}
	if focused {
		focusRing(c, r)
	}
	x, align := r.X+r.W/2, gfx.Center
	if b.menu {
		x, align = r.X+20, gfx.Left
	}
	c.Text(b.label, theme.Display, sizeLabel, x, r.Y+r.H/2, align, ink)
}

func focusRing(c *gfx.Canvas, r gfx.Rect) {
	c.StrokeRect(r.Inset(-4), 9, 2, theme.Text)
}
