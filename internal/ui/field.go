package ui

import (
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
	"github.com/Gear-Box-Git/ChainReaction/internal/theme"
)

const (
	fieldHeight  = 52.0
	fieldPadding = 16.0
	fieldSize    = 20.0
)

// field is a single-line text field with a label above it.
type field struct {
	rect        gfx.Rect // the box, without the label
	label       string
	placeholder string
	limit       int // maximum length in characters
	disabled    bool
	swatch      game.Player // shows this player's orb beside the label

	text   []rune
	caret  int
	all    bool // everything is selected, as after tabbing into the field
	had    bool // was focused on the last tick
	blink  float64
	hover  float64
	scroll float64 // how far the text is shifted left to keep the caret visible
}

func newField(rect gfx.Rect, label, placeholder, value string, limit int) *field {
	f := &field{rect: rect, label: label, placeholder: placeholder, limit: limit}
	f.insert([]rune(value))
	return f
}

func (f *field) bounds() gfx.Rect               { return f.rect }
func (f *field) enabled() bool                  { return !f.disabled }
func (f *field) cursor() ebiten.CursorShapeType { return ebiten.CursorShapeText }

// value returns the text without surrounding blanks.
func (f *field) value() string { return strings.TrimSpace(string(f.text)) }

// set replaces the text with s.
func (f *field) set(s string) {
	f.text, f.caret, f.all = nil, 0, false
	f.insert([]rune(strings.TrimSpace(s)))
}

// insert types r at the caret, dropping what cannot be shown or does not fit.
func (f *field) insert(r []rune) {
	r = slices.DeleteFunc(slices.Clone(r), func(c rune) bool { return !typeable(c) })
	if len(r) == 0 {
		return
	}
	f.clearSelection()
	r = r[:min(len(r), f.limit-len(f.text))]
	f.text = slices.Insert(f.text, f.caret, r...)
	f.caret += len(r)
}

// typeable reports whether the embedded typefaces are sure to have c.
func typeable(c rune) bool { return unicode.IsPrint(c) && c < 0x180 }

func (f *field) clearSelection() {
	if f.all {
		f.text, f.caret, f.all = nil, 0, false
	}
}

func (f *field) erase(from, to int) {
	if f.all {
		f.clearSelection()
		return
	}
	from, to = max(from, 0), min(to, len(f.text))
	if from < to {
		f.text = slices.Delete(f.text, from, to)
		f.caret = from
	}
}

// update edits the text and reports whether Enter was pressed.
func (f *field) update(in *input, focused bool) bool {
	ease(&f.hover, in.over(f.rect) && !f.disabled, in.dt)
	if !focused {
		f.had, f.all = false, false
		return false
	}
	caret, length := f.caret, len(f.text)
	if !f.had {
		f.had = true
		f.caret = len(f.text)
		f.all = !in.click && len(f.text) > 0 && in.hit(ebiten.KeyTab)
	}
	if in.click && in.over(f.rect) {
		f.all = false
		f.caret = f.caretAt(in.x)
	}
	f.keys(in)
	if caret != f.caret || length != len(f.text) {
		f.blink = 0
	}
	f.blink += in.dt
	f.reveal()
	return in.hit(ebiten.KeyEnter, ebiten.KeyNumpadEnter)
}

func (f *field) keys(in *input) {
	to := -1
	switch {
	case in.repeat(ebiten.KeyArrowLeft):
		to = f.caret - 1
		if f.all {
			to = 0
		}
	case in.repeat(ebiten.KeyArrowRight):
		to = f.caret + 1
	case in.hit(ebiten.KeyHome):
		to = 0
	case in.hit(ebiten.KeyEnd):
		to = len(f.text)
	}
	if to >= 0 {
		f.all = false
		f.caret = min(to, len(f.text))
	}
	if in.repeat(ebiten.KeyBackspace) {
		from := f.caret - 1
		if in.control {
			from = 0
		}
		f.erase(from, f.caret)
	}
	if in.repeat(ebiten.KeyDelete) {
		f.erase(f.caret, f.caret+1)
	}
	if in.control && in.letter("a") {
		f.all = len(f.text) > 0
	}
	if in.control && in.letter("v") {
		f.insert([]rune(strings.TrimSpace(readClipboard())))
	}
	f.insert(in.chars)
}

func (f *field) advance(n int) float64 {
	return gfx.TextWidth(string(f.text[:n]), theme.Body, fieldSize)
}

// caretAt returns the gap between characters nearest to x.
func (f *field) caretAt(x float64) int {
	x -= f.rect.X + fieldPadding - f.scroll
	best, dist := 0, math.Inf(1)
	for i := 0; i <= len(f.text); i++ {
		if d := math.Abs(f.advance(i) - x); d < dist {
			best, dist = i, d
		}
	}
	return best
}

func (f *field) reveal() {
	at, w := f.advance(f.caret), f.rect.W-2*fieldPadding
	f.scroll = max(min(f.scroll, at), at-w, 0)
}

func (f *field) draw(c *gfx.Canvas, focused bool) {
	r := f.rect
	x0 := r.X
	if f.swatch.Valid() {
		orb(c, x0+7, r.Y-19, 7, f.swatch)
		x0 += 22
	}
	c.Text(f.label, theme.BodyBold, sizeBody, x0, r.Y-18, gfx.Left, theme.Muted)
	c.FillRect(r, 6, theme.Panel)
	edge, width := theme.Mix(theme.Line, theme.Muted, f.hover*0.6), 1.5
	if focused {
		edge, width = theme.Text, 2
	}
	c.StrokeRect(r, 6, width, edge)

	inner := gfx.Rect{X: r.X + fieldPadding, Y: r.Y, W: r.W - 2*fieldPadding, H: r.H}
	clip := c.Clip(inner.Inset(-3))
	mid := r.Y + r.H/2
	x := inner.X - f.scroll
	ink := theme.Text
	if f.disabled {
		ink = theme.Muted
	}
	if len(f.text) == 0 {
		clip.Text(f.placeholder, theme.Body, fieldSize, inner.X, mid, gfx.Left, theme.Alpha(theme.Muted, 0.6))
	}
	if focused && f.all {
		clip.FillRect(gfx.Rect{X: x - 2, Y: mid - 15, W: f.advance(len(f.text)) + 4, H: 30}, 3, theme.Line)
	}
	clip.Text(string(f.text), theme.Body, fieldSize, x, mid, gfx.Left, ink)
	if focused && !f.all && math.Mod(f.blink, 1.06) < 0.53 {
		cx := x + f.advance(f.caret)
		clip.Line(cx, mid-13, cx, mid+13, 2, theme.Text)
	}
}
