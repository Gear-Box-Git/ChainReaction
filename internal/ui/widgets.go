package ui

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
	"github.com/Gear-Box-Git/ChainReaction/internal/theme"
)

func orDefault(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

// failure draws an error below a form. s may be empty.
func failure(c *gfx.Canvas, s string, y float64) {
	if s == "" {
		return
	}
	lines := wrap(s, theme.Body, sizeBody, 540)
	c.FillRect(gfx.Rect{X: margin, Y: y - 14, W: 3, H: float64(len(lines))*24 + 4}, 1.5, theme.Danger)
	paragraph(c, s, margin+16, y, 540, theme.Text)
}

// waiting is an orb passed back and forth between two cells, one per player,
// shown while the other computer is expected to do something.
type waiting struct{ t float64 }

func (w *waiting) update(dt float64) { w.t = math.Mod(w.t+dt, 3) }

func (w *waiting) draw(c *gfx.Canvas, x, y float64) {
	const gap = 40.0
	// Each half of the cycle rests, then crosses over.
	half := math.Mod(w.t, 1.5) / 1.5
	k := min(max((half-0.6)/0.4, 0), 1)
	k = k * k * (3 - 2*k)
	from, col := x, theme.Mix(theme.Orange, theme.Blue, k)
	if w.t >= 1.5 {
		from, col = x+gap, theme.Mix(theme.Blue, theme.Orange, k)
		k = -k
	}
	for _, cx := range []float64{x, x + gap} {
		c.FillRect(gfx.Rect{X: cx - 16, Y: y - 16, W: 32, H: 32}, 6, theme.Raised)
	}
	c.FillCircle(from+k*gap, y, 8, col)
}

// orb draws a player's orb as a flat mark for use beside text.
func orb(c *gfx.Canvas, x, y, r float64, p game.Player) {
	c.FillCircle(x, y, r, theme.PlayerColor(p))
	if p == game.P2 {
		c.StrokeCircle(x, y, r*0.52, max(1.2, r*0.2), theme.Mix(theme.Blue, theme.Background, 0.75))
	}
}

// dialog is a question or message that has to be dealt with first.
type dialog struct {
	title string
	lines []string
	form  *form
	wait  *waiting // set while something is still going on
	esc   func()   // what Escape does; nil if it cannot be dismissed
	rect  gfx.Rect
	shown float64 // transition, 0..1
}

const dialogWidth = 480.0

// newDialog lays out buttons from the right edge, the last one outermost.
func newDialog(title, body string, esc func(), buttons ...*button) *dialog {
	d := &dialog{title: title, lines: wrap(body, theme.Body, sizeBody, dialogWidth-64), esc: esc, form: newForm()}
	h := 164 + float64(len(d.lines))*24
	d.rect = gfx.Rect{X: (gfx.Width - dialogWidth) / 2, Y: (gfx.Height - h) / 2, W: dialogWidth, H: h}
	x := d.rect.X + dialogWidth - 32
	for i := len(buttons) - 1; i >= 0; i-- {
		b := buttons[i]
		w := max(104, gfx.TextWidth(b.label, theme.Display, sizeLabel)+40)
		x -= w
		b.rect = gfx.Rect{X: x, Y: d.rect.Y + h - 28 - buttonHeight, W: w, H: buttonHeight}
		x -= 12
	}
	for _, b := range buttons {
		d.form.widgets = append(d.form.widgets, b)
	}
	return d
}

func (d *dialog) update(a *App, in *input) {
	ease(&d.shown, true, in.dt)
	if d.wait != nil {
		d.wait.update(in.dt)
	}
	if d.esc != nil && in.hit(ebiten.KeyEscape) {
		d.esc()
		return
	}
	d.form.update(a, in)
}

func (d *dialog) draw(c *gfx.Canvas) {
	veil(c.Dst, 0.62*d.shown)
	r := d.rect
	c.FillRect(r, 10, theme.Panel)
	c.StrokeRect(r, 10, 1.5, theme.Line)
	c.Text(fit(d.title, theme.DisplayBold, 26, r.W-64), theme.DisplayBold, 26, r.X+32, r.Y+42, gfx.Left, theme.Text)
	y := r.Y + 80
	for _, l := range d.lines {
		c.Text(l, theme.Body, sizeBody, r.X+32, y, gfx.Left, theme.Muted)
		y += 24
	}
	if d.wait != nil {
		d.wait.draw(c, r.X+48, r.Y+r.H-52)
	}
	d.form.draw(c)
}
