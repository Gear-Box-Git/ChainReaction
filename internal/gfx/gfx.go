// Package gfx draws in a fixed 1280x800 design space that is scaled to fit and
// centred in a window of any size, at the display's full resolution.
package gfx

import (
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// Design-space dimensions.
const (
	Width  = 1280.0
	Height = 800.0
)

// Rect is an axis-aligned rectangle in design units.
type Rect struct{ X, Y, W, H float64 }

func (r Rect) Contains(x, y float64) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// Center returns the middle of r.
func (r Rect) Center() (x, y float64) { return r.X + r.W/2, r.Y + r.H/2 }

// Inset returns r shrunk by d on every side.
func (r Rect) Inset(d float64) Rect { return Rect{r.X + d, r.Y + d, r.W - 2*d, r.H - 2*d} }

// Canvas draws design-space shapes onto an image.
type Canvas struct {
	Dst        *ebiten.Image
	Scale      float64 // physical pixels per design unit
	OffX, OffY float64 // physical position of the design origin
}

// NewCanvas fits the design space into dst.
func NewCanvas(dst *ebiten.Image) *Canvas {
	w, h := float64(dst.Bounds().Dx()), float64(dst.Bounds().Dy())
	s := math.Min(w/Width, h/Height)
	return &Canvas{Dst: dst, Scale: s, OffX: (w - Width*s) / 2, OffY: (h - Height*s) / 2}
}

// ToDesign converts a physical position, such as the cursor's, to design units.
func (c *Canvas) ToDesign(px, py float64) (x, y float64) {
	return (px - c.OffX) / c.Scale, (py - c.OffY) / c.Scale
}

// ToScreen converts design units to physical pixels.
func (c *Canvas) ToScreen(x, y float64) (px, py float64) {
	return x*c.Scale + c.OffX, y*c.Scale + c.OffY
}

func (c *Canvas) xy(x, y float64) (float32, float32) {
	px, py := c.ToScreen(x, y)
	return float32(px), float32(py)
}

func (c *Canvas) options(col color.Color) *vector.DrawPathOptions {
	op := &vector.DrawPathOptions{AntiAlias: true}
	op.ColorScale.ScaleWithColor(col)
	return op
}

func (c *Canvas) roundRect(r Rect, radius float64) *vector.Path {
	radius = max(0, min(radius, r.W/2, r.H/2))
	x0, y0 := c.xy(r.X, r.Y)
	x1, y1 := c.xy(r.X+r.W, r.Y+r.H)
	q := float32(radius * c.Scale)
	var p vector.Path
	p.MoveTo(x0+q, y0)
	p.LineTo(x1-q, y0)
	p.ArcTo(x1, y0, x1, y0+q, q)
	p.LineTo(x1, y1-q)
	p.ArcTo(x1, y1, x1-q, y1, q)
	p.LineTo(x0+q, y1)
	p.ArcTo(x0, y1, x0, y1-q, q)
	p.LineTo(x0, y0+q)
	p.ArcTo(x0, y0, x0+q, y0, q)
	p.Close()
	return &p
}

// FillRect fills r with corners of the given radius.
func (c *Canvas) FillRect(r Rect, radius float64, col color.Color) {
	if radius == 0 {
		// A plain quad. Rasterising a path costs far more, and the plain
		// rectangles are the big ones that dim the whole window.
		x0, y0 := c.xy(r.X, r.Y)
		x1, y1 := c.xy(r.X+r.W, r.Y+r.H)
		vector.FillRect(c.Dst, x0, y0, x1-x0, y1-y0, col, false)
		return
	}
	vector.FillPath(c.Dst, c.roundRect(r, radius), nil, c.options(col))
}

// StrokeRect outlines r with a line centred on its edge.
func (c *Canvas) StrokeRect(r Rect, radius, width float64, col color.Color) {
	so := &vector.StrokeOptions{Width: float32(width * c.Scale), LineJoin: vector.LineJoinRound}
	vector.StrokePath(c.Dst, c.roundRect(r, radius), so, c.options(col))
}

// FillCircle fills a circle.
func (c *Canvas) FillCircle(x, y, radius float64, col color.Color) {
	px, py := c.xy(x, y)
	vector.FillCircle(c.Dst, px, py, float32(radius*c.Scale), col, true)
}

// StrokeCircle outlines a circle.
func (c *Canvas) StrokeCircle(x, y, radius, width float64, col color.Color) {
	px, py := c.xy(x, y)
	vector.StrokeCircle(c.Dst, px, py, float32(radius*c.Scale), float32(width*c.Scale), col, true)
}

// Line draws a straight line.
func (c *Canvas) Line(x0, y0, x1, y1, width float64, col color.Color) {
	ax, ay := c.xy(x0, y0)
	bx, by := c.xy(x1, y1)
	vector.StrokeLine(c.Dst, ax, ay, bx, by, float32(width*c.Scale), col, true)
}

// Align says which part of a line of text sits on the given x.
type Align int

const (
	Left Align = iota
	Center
	Right
)

// Text draws one line of text, vertically centred on y.
func (c *Canvas) Text(s string, src *text.GoTextFaceSource, size, x, y float64, align Align, col color.Color) {
	op := &text.DrawOptions{}
	op.PrimaryAlign = [...]text.Align{text.AlignStart, text.AlignCenter, text.AlignEnd}[align]
	op.SecondaryAlign = text.AlignCenter
	px, py := c.ToScreen(x, y)
	op.GeoM.Translate(px, py)
	op.ColorScale.ScaleWithColor(col)
	text.Draw(c.Dst, s, &text.GoTextFace{Source: src, Size: size * c.Scale}, op)
}

// TextWidth measures one line of text in design units.
func TextWidth(s string, src *text.GoTextFaceSource, size float64) float64 {
	return text.Advance(s, &text.GoTextFace{Source: src, Size: size})
}

// Clip returns a canvas that draws in the same place but only inside r.
func (c *Canvas) Clip(r Rect) *Canvas {
	x0, y0 := c.ToScreen(r.X, r.Y)
	x1, y1 := c.ToScreen(r.X+r.W, r.Y+r.H)
	clip := *c
	clip.Dst = c.Dst.SubImage(image.Rect(int(x0), int(y0), int(math.Ceil(x1)), int(math.Ceil(y1)))).(*ebiten.Image)
	return &clip
}
