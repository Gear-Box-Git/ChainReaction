package ui

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
	"github.com/Gear-Box-Git/ChainReaction/internal/theme"
)

const rowHeight = 36.0

// history is the scrollable list of turns. It is a widget: focused, the arrow
// keys walk through the turns.
type history struct {
	s    *session
	rect gfx.Rect

	scroll, target float64 // offset of the content, now and once settled
	follow         bool    // stay with the newest turn
	hover          int     // row under the pointer, or -1
	grabbed        bool    // the scrollbar is being dragged
	grab           float64 // where on the thumb it was taken hold of
	shown          int     // the reviewed turn that was last scrolled to

	held   bool    // a finger came down on the list and is still there
	slides bool    // it has moved too far for a tap
	heldAt float64 // the y it came down at
	heldTo float64 // the target offset at that time
}

func newHistory(s *session, rect gfx.Rect) *history {
	return &history{s: s, rect: rect, follow: true, hover: -1, shown: live}
}

func (h *history) bounds() gfx.Rect { return h.rect }
func (h *history) enabled() bool    { return h.rows() > 0 }

func (h *history) cursor() ebiten.CursorShapeType {
	if h.hover >= 0 {
		return ebiten.CursorShapePointer
	}
	return ebiten.CursorShapeDefault
}

// rows is the number of turns listed: those shown, and the one being played.
func (h *history) rows() int {
	if h.s.animating {
		return h.s.revealed + 1
	}
	return h.s.revealed
}

func (h *history) list() gfx.Rect {
	return gfx.Rect{X: h.rect.X, Y: h.rect.Y + 6, W: h.rect.W, H: h.rect.H - 12}
}

func (h *history) maxScroll() float64 {
	return max(0, float64(h.rows())*rowHeight-h.list().H)
}

// thumb returns the scrollbar's handle; ok is false if everything fits.
func (h *history) thumb() (r gfx.Rect, ok bool) {
	limit := h.maxScroll()
	if limit == 0 {
		return gfx.Rect{}, false
	}
	l := h.list()
	size := max(36, l.H*l.H/(l.H+limit))
	return gfx.Rect{X: l.X + l.W - 12, Y: l.Y + (l.H-size)*h.scroll/limit, W: 6, H: size}, true
}

func (h *history) update(in *input, focused bool) bool {
	l := h.list()
	if in.touch {
		h.slide(in)
	} else {
		h.drag(in)
	}
	if in.over(h.rect) && in.wheel != 0 {
		h.target -= in.wheel * rowHeight * 2
		h.follow = h.target >= h.maxScroll()-1
	}

	h.hover = -1
	if in.over(l) && in.x < l.X+l.W-20 && !h.grabbed && !h.slides {
		if i := int((in.y - l.Y + h.scroll) / rowHeight); i < h.rows() {
			h.hover = i
		}
	}
	chosen := in.click
	if in.touch {
		chosen = in.release && h.held && !h.slides
		if in.release {
			h.held, h.slides = false, false
		}
	}
	if chosen && h.hover >= 0 && h.hover < h.s.revealed {
		h.s.lookBack(h.hover)
	}
	if focused {
		switch {
		case in.repeat(ebiten.KeyArrowUp):
			h.s.step(-1)
		case in.repeat(ebiten.KeyArrowDown):
			h.s.step(1)
		case in.hit(ebiten.KeyHome):
			h.s.lookBack(0)
		case in.hit(ebiten.KeyEnd):
			h.s.goLive()
		}
	}
	h.track()

	h.target = min(max(h.target, 0), h.maxScroll())
	if h.maxScroll() == 0 && h.shown == live {
		h.follow = true // nothing to scroll, so nothing to hold on to
	}
	if h.follow {
		h.target = h.maxScroll()
	}
	if h.grabbed || h.slides {
		h.scroll = h.target
	}
	h.scroll += (h.target - h.scroll) * (1 - math.Exp(-22*in.dt))
	if math.Abs(h.target-h.scroll) < 0.2 {
		h.scroll = h.target
	}
	return false
}

// slide lets a finger move the list itself, as a scrollbar is too thin for one.
func (h *history) slide(in *input) {
	const slack = 10
	if in.click && in.over(h.list()) {
		h.held, h.slides, h.heldAt, h.heldTo = true, false, in.y, h.target
	}
	if !in.down && !in.release {
		h.held, h.slides = false, false
	}
	if !h.held || !in.down && !in.release {
		return
	}
	if by := h.heldAt - in.y; h.slides || math.Abs(by) > slack {
		h.slides = true
		h.target = h.heldTo + by
		h.follow = h.target >= h.maxScroll()-1
	}
}

func (h *history) drag(in *input) {
	t, ok := h.thumb()
	l := h.list()
	if in.click && ok && in.over(gfx.Rect{X: l.X + l.W - 20, Y: l.Y, W: 20, H: l.H}) {
		h.grabbed = true
		h.grab = in.y - t.Y
		if h.grab < 0 || h.grab > t.H { // a click on the track jumps there
			h.grab = t.H / 2
		}
	}
	if !in.down || !ok {
		h.grabbed = false
	}
	if h.grabbed && l.H > t.H {
		h.target = (in.y - h.grab - l.Y) / (l.H - t.H) * h.maxScroll()
		h.follow = h.target >= h.maxScroll()-1
	}
}

// track scrolls to the reviewed turn when it changes, however it was chosen.
func (h *history) track() {
	if h.s.review == h.shown {
		return
	}
	h.shown = h.s.review
	if h.shown == live {
		h.follow = true
		return
	}
	top := float64(h.shown) * rowHeight
	h.target = max(min(h.target, top), top+rowHeight-h.list().H)
	h.follow = false
}

func (h *history) draw(c *gfx.Canvas, focused bool) {
	c.FillRect(h.rect, 8, theme.Panel)
	if focused {
		focusRing(c, h.rect)
	}
	l := h.list()
	if h.rows() == 0 {
		c.Text("Turns will be listed here.", theme.Body, sizeBody, h.rect.X+20, l.Y+rowHeight/2+4, gfx.Left, theme.Muted)
		return
	}
	clip := c.Clip(l)
	first := int(h.scroll / rowHeight)
	for i := first; i < h.rows() && float64(i)*rowHeight < h.scroll+l.H; i++ {
		h.drawRow(clip, i, l.Y+float64(i)*rowHeight-h.scroll)
	}
	if t, ok := h.thumb(); ok {
		col := theme.Line
		if h.grabbed {
			col = theme.Muted
		}
		c.FillRect(t, 3, col)
	}
}

func (h *history) drawRow(c *gfx.Canvas, i int, y float64) {
	t := &h.s.turns[i]
	shown := i < h.s.revealed
	won := shown && t.Winner.Valid()
	row := gfx.Rect{X: h.rect.X + 6, Y: y, W: h.rect.W - 28, H: rowHeight}
	mid := y + rowHeight/2
	switch {
	case i == h.s.review:
		c.FillRect(row, 5, theme.Text)
	case won:
		c.FillRect(row, 5, theme.Alpha(theme.PlayerColor(t.Winner), 0.2))
	case i == h.hover && shown:
		c.FillRect(row, 5, theme.Raised)
	}
	ink, soft := theme.Text, theme.Muted
	if i == h.s.review {
		ink, soft = theme.Background, theme.Mix(theme.Background, theme.Muted, 0.35)
	}
	c.Text(itoa(t.Number), theme.Display, sizeSmall, row.X+42, mid, gfx.Right, soft)
	orb(c, row.X+64, mid, 7, t.Move.Player)
	c.Text(t.Move.Pos.String(), theme.Display, sizeBody, row.X+84, mid, gfx.Left, ink)
	if shown {
		if won {
			soft = ink
		}
		c.Text(describe(t), theme.Body, sizeBody-1, row.X+128, mid, gfx.Left, soft)
	}
}

// describe says in a few words what a turn did.
func describe(t *game.Turn) string {
	n := t.Exploded()
	if n == 0 {
		switch placed := t.Placed.At(t.Move.Pos).Count; placed {
		case 1:
			return "First orb"
		case 2:
			return "Second orb"
		default:
			return "Third orb"
		}
	}
	s := count(n, "explosion")
	if t.Winner.Valid() {
		return "Wins with " + s
	}
	if t.Captured > 0 {
		s += ", " + count(t.Captured, "cell") + " taken"
	}
	return s
}
