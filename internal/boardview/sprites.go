package boardview

import (
	_ "embed"
	"image"
	"image/color"
	"math"
	"strconv"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
	"github.com/Gear-Box-Git/ChainReaction/internal/theme"
)

//go:embed sprites.kage
var shaderSource []byte

var shader = sync.OnceValue(func() *ebiten.Shader {
	s, err := ebiten.NewShader(shaderSource)
	if err != nil {
		panic(err) // the source is compiled in and covered by a test
	}
	return s
})

// kind selects a shape in sprites.kage.
type kind int

const (
	kTray kind = iota
	kWell
	kOrb1
	kOrb2
	kSoft
	kDot
	kShock
	kTint
	kOutline
	kBrackets
	kChevron
	kBadge
	kPip
	kinds
)

// Native radii of the round sprites in well widths. They are close to the
// sizes in use, so that linear filtering stays sharp.
var radius = [kinds]float64{
	kOrb1:    orbRadius * 1.1,
	kOrb2:    orbRadius * 1.1,
	kSoft:    0.5,
	kDot:     0.035,
	kShock:   0.62,
	kChevron: 0.085,
	kBadge:   0.115,
	kPip:     0.024,
}

const (
	wellCorner = 0.2  // corner radius of a well in well widths
	trayShadow = 24.0 // room for the tray's shadow in design units
)

// sprites holds everything rendered for one canvas scale and offset. All the
// moving pieces share one sheet so that a frame needs few draw calls.
type sprites struct {
	scale, offX, offY float64

	board          *ebiten.Image // tray, wells and labels
	boardX, boardY float64       // its physical position

	sheet *ebiten.Image
	tile  [kinds]*ebiten.Image
	size  [kinds]float64 // native radius or half width in pixels
}

func (s *sprites) fits(c *gfx.Canvas) bool {
	return s != nil && s.scale == c.Scale && s.offX == c.OffX && s.offY == c.OffY
}

func (s *sprites) dispose() {
	s.board.Deallocate()
	s.sheet.Deallocate()
}

func newSprites(c *gfx.Canvas, l layout) *sprites {
	s := &sprites{scale: c.Scale, offX: c.OffX, offY: c.OffY}
	well := l.well * c.Scale
	unit := max(c.Scale*l.well/70, 0.8) // keeps hairlines visible in tiny windows

	var at [kinds]image.Rectangle
	x, height := 0, 0
	for k := kWell; k < kinds; k++ {
		s.size[k] = radius[k] * well
		if s.size[k] == 0 { // the well-shaped sprites
			s.size[k] = math.Round(well) / 2
		}
		side := 2*int(math.Ceil(s.size[k]+3*unit)) + int(math.Round(well))%2
		at[k] = image.Rect(x, 0, x+side, side)
		x += side
		height = max(height, side)
	}
	s.sheet = ebiten.NewImageWithOptions(image.Rect(0, 0, x, height), &ebiten.NewImageOptions{Unmanaged: true})
	for k := kWell; k < kinds; k++ {
		paint(s.sheet, at[k], k, s.size[k], wellCorner*well, unit, colorsOf(k))
		s.tile[k] = s.sheet.SubImage(at[k]).(*ebiten.Image)
	}
	s.renderBoard(c, l, unit)
	return s
}

func (s *sprites) renderBoard(c *gfx.Canvas, l layout, unit float64) {
	x, y := c.ToScreen(l.tray.X-trayShadow, l.tray.Y-trayShadow)
	s.boardX, s.boardY = math.Floor(x), math.Floor(y)
	side := int(math.Ceil((l.tray.W+2*trayShadow)*c.Scale)) + 1
	s.board = ebiten.NewImageWithOptions(image.Rect(0, 0, side, side), &ebiten.NewImageOptions{Unmanaged: true})
	half := l.tray.W / 2 * c.Scale
	paint(s.board, s.board.Bounds(), kTray, half, 0.17*l.pitch*c.Scale+l.tray.W*rimShare*0.3*c.Scale, unit, colorsOf(kTray))

	pen := newPainter(s.board, s, c.Scale, c.OffX-s.boardX, c.OffY-s.boardY)
	labels := &gfx.Canvas{Dst: s.board, Scale: c.Scale, OffX: pen.offX, OffY: pen.offY}
	for i := range game.Size {
		for j := range game.Size {
			p := game.Pos{Row: i, Col: j}
			x, y := l.center(p)
			pen.stamp(kWell, x, y, color.NRGBA{255, 255, 255, 255}, 1)
			// Pips in the corner, laid out as on a die, count what the cell can take.
			for _, q := range pips(game.Capacity(p)) {
				pen.sprite(kPip, x+(0.378+q[0]*0.037)*l.well, y+(0.378+q[1]*0.037)*l.well, 1, 1, 0, color.NRGBA{255, 255, 255, 255}, 1, false)
			}
		}
		drawLabel(labels, l, i, true, theme.Muted, 0.75)
		drawLabel(labels, l, i, false, theme.Muted, 0.75)
	}
}

func pips(capacity int) [][2]float64 {
	switch capacity {
	case 2:
		return [][2]float64{{-1, 1}, {1, -1}}
	case 3:
		return [][2]float64{{-1, 1}, {1, 1}, {1, -1}}
	}
	return [][2]float64{{-1, 1}, {1, 1}, {1, -1}, {-1, -1}}
}

// drawLabel writes the i-th column letter or row number on the rim.
func drawLabel(c *gfx.Canvas, l layout, i int, column bool, col color.NRGBA, alpha float64) {
	rim := l.tray.W * rimShare / 2
	x, y := l.center(game.Pos{Row: i, Col: i})
	s := strconv.Itoa(i + 1)
	if column {
		s = string(rune('A' + i))
		y = l.tray.Y + rim + rim*0.08
	} else {
		x = l.tray.X + rim + rim*0.08
	}
	c.Text(s, theme.Display, rim*0.95, x, y, gfx.Center, theme.Alpha(col, alpha))
}

type palette struct{ light, mid, dark color.NRGBA }

func colorsOf(k kind) palette {
	switch k {
	case kTray:
		return palette{light: theme.Mix(theme.Raised, theme.Panel, 0.25), mid: theme.Panel}
	case kWell:
		return palette{
			mid:  theme.Mix(theme.Background, color.NRGBA{A: 255}, 0.12),
			dark: theme.Mix(theme.Background, color.NRGBA{A: 255}, 0.62),
		}
	case kOrb1:
		return orbColors(game.P1, color.NRGBA{0x7A, 0x22, 0x08, 255})
	case kOrb2:
		return orbColors(game.P2, color.NRGBA{0x0B, 0x2C, 0x78, 255})
	}
	return palette{}
}

// orbColors shades towards a deeper hue rather than towards grey, as tinted
// glass does.
func orbColors(p game.Player, dark color.NRGBA) palette {
	c := theme.PlayerColor(p)
	return palette{light: theme.Mix(c, color.NRGBA{255, 255, 255, 255}, 0.55), mid: c, dark: dark}
}

// paint renders one shape into the middle of r.
func paint(dst *ebiten.Image, r image.Rectangle, k kind, half, corner, unit float64, pal palette) {
	vec := func(c color.NRGBA) []float32 {
		return []float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255}
	}
	op := &ebiten.DrawRectShaderOptions{}
	op.GeoM.Translate(float64(r.Min.X), float64(r.Min.Y))
	op.Uniforms = map[string]any{
		"Kind":   int(k),
		"Center": []float32{float32(r.Min.X+r.Max.X) / 2, float32(r.Min.Y+r.Max.Y) / 2},
		"Half":   []float32{float32(half), float32(half)},
		"Radius": float32(corner),
		"Unit":   float32(unit),
		"Light":  vec(pal.light),
		"Mid":    vec(pal.mid),
		"Dark":   vec(pal.dark),
	}
	dst.DrawRectShader(r.Dx(), r.Dy(), shader(), op)
}

// painter places sprites given in design units.
type painter struct {
	dst        *ebiten.Image
	spr        *sprites
	scale      float64
	offX, offY float64
	op         ebiten.DrawImageOptions // reused: a frame draws hundreds of sprites
}

func newPainter(dst *ebiten.Image, s *sprites, scale, offX, offY float64) *painter {
	p := &painter{dst: dst, spr: s, scale: scale, offX: offX, offY: offY}
	p.op.Filter = ebiten.FilterLinear
	// Mipmaps are separate textures. Sparks would keep switching to them and
	// back, which costs a draw call each time.
	p.op.DisableMipmaps = true
	return p
}

func (p *painter) color(col color.NRGBA, alpha float64, glow bool) {
	a := float32(min(max(alpha, 0), 1)) * float32(col.A) / 255
	p.op.ColorScale.Reset()
	cover := a
	if glow {
		// In premultiplied colour, light without coverage adds to what is
		// below. Unlike a blend mode this does not break up the batch.
		cover = a * 0.25
	}
	p.op.ColorScale.Scale(float32(col.R)/255*a, float32(col.G)/255*a, float32(col.B)/255*a, cover)
}

// sprite draws k centred on x, y at sx, sy times its native size.
func (p *painter) sprite(k kind, x, y, sx, sy, angle float64, col color.NRGBA, alpha float64, glow bool) {
	if alpha <= 0.004 {
		return
	}
	half := float64(p.spr.tile[k].Bounds().Dx()) / 2
	p.op.GeoM.Reset()
	p.op.GeoM.Translate(-half, -half)
	p.op.GeoM.Scale(sx, sy)
	if angle != 0 {
		p.op.GeoM.Rotate(angle)
	}
	p.op.GeoM.Translate(x*p.scale+p.offX, y*p.scale+p.offY)
	p.color(col, alpha, glow)
	p.dst.DrawImage(p.spr.tile[k], &p.op)
}

// disc draws a round sprite with the given radius in design units.
func (p *painter) disc(k kind, x, y, r float64, col color.NRGBA, alpha float64, glow bool) {
	s := r * p.scale / p.spr.size[k]
	p.sprite(k, x, y, s, s, 0, col, alpha, glow)
}

// stamp draws a well-shaped sprite on whole pixels, where its edges are
// sharpest and match the wells in the pre-rendered board.
func (p *painter) stamp(k kind, x, y float64, col color.NRGBA, alpha float64) {
	if alpha <= 0.004 {
		return
	}
	half := float64(p.spr.tile[k].Bounds().Dx()) / 2
	p.op.GeoM.Reset()
	p.op.GeoM.Translate(math.Round(x*p.scale+p.offX-half), math.Round(y*p.scale+p.offY-half))
	p.color(col, alpha, false)
	p.dst.DrawImage(p.spr.tile[k], &p.op)
}
