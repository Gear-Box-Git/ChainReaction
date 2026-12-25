package boardview

import (
	"math"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
)

const (
	rimShare    = 0.05  // width of the tray's rim, which holds the labels, as a share of the board
	gapShare    = 0.075 // gap between two wells as a share of the cell pitch
	clusterSize = 0.46  // radius that a cell's orbs stay within, in well widths
	orbRadius   = 0.23  // largest resting orb, in well widths
)

// layout is the board's geometry in design units.
type layout struct {
	tray  gfx.Rect
	grid  gfx.Rect
	pitch float64 // distance between neighbouring cell centres
	well  float64 // width of a well
}

func newLayout(area gfx.Rect) layout {
	side := min(area.W, area.H)
	cx, cy := area.Center()
	tray := gfx.Rect{X: cx - side/2, Y: cy - side/2, W: side, H: side}
	grid := tray.Inset(side * rimShare)
	pitch := grid.W / game.Size
	return layout{tray: tray, grid: grid, pitch: pitch, well: pitch * (1 - gapShare)}
}

func (l layout) center(p game.Pos) (x, y float64) {
	return l.grid.X + (float64(p.Col)+0.5)*l.pitch, l.grid.Y + (float64(p.Row)+0.5)*l.pitch
}

// cellAt includes the gaps between wells, so that sweeping the mouse across
// the board never flickers through dead zones.
func (l layout) cellAt(x, y float64) (game.Pos, bool) {
	p := game.Pos{
		Row: int(math.Floor((y - l.grid.Y) / l.pitch)),
		Col: int(math.Floor((x - l.grid.X) / l.pitch)),
	}
	if !p.InBounds() {
		return game.Pos{}, false
	}
	return p, true
}

// slot returns where orb i of an n-orb cluster rests, relative to the cell
// centre, and its radius, all in well widths. The orbs of a cluster touch but
// never overlap, so no drawing order can look wrong as it turns. From six orbs
// up the last one sits in the middle of the ring.
func slot(n, i int) (x, y, r float64) {
	if n <= 1 {
		return 0, 0, orbRadius
	}
	ring := n
	r = orbRadius
	if n >= 6 {
		ring--
		r = clusterSize / 3
	}
	s := math.Sin(math.Pi / float64(ring))
	r = min(r, clusterSize*s/(1+s))
	if i >= ring {
		return 0, 0, r
	}
	dist := r / s
	if n >= 6 {
		dist = max(dist, 2*r)
	}
	sin, cos := math.Sincos(2 * math.Pi * float64(i) / float64(ring))
	return dist * cos, dist * sin, r
}
