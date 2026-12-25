// Package boardview draws the board and plays its moves as animations.
//
// Update owns every piece of state, including a private clock; Draw only reads
// it, apart from a cache of sprites rendered for the current window scale.
package boardview

import (
	"math"
	"math/rand/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
)

// Sound names a sound effect.
type Sound int

const (
	SoundPlace Sound = iota
	SoundExplode
)

// Cue is a sound the shell should play. Wave is the 0-based wave index and
// Size the number of cells exploding.
type Cue struct {
	Sound Sound
	Wave  int
	Size  int
}

// Highlight describes the cell under the player's cursor.
type Highlight struct {
	Player game.Player // whose turn it is; None = not interactive right now
	Hover  *game.Pos   // cell under mouse or keyboard cursor
	Legal  bool        // whether Player may place at Hover
}

// Timing, in seconds.
const (
	placeTime    = 0.16
	slowWave     = 0.36
	fastWave     = 0.10
	slowWaves    = 3    // waves at full length before a chain speeds up
	waveSpeedup  = 0.88 // each later wave lasts this share of the one before
	chargeShare  = 0.32 // share of a wave in which its cells swell
	squashTime   = 0.26
	flipTime     = 0.12
	burstTime    = 0.42
	hoverFade    = 0.10
	longAgo      = -1e6
	maxParticles = 360
)

// waveTime returns the length of the i-th wave (0-based) of a chain.
func waveTime(i int) float64 {
	return max(fastWave, slowWave*math.Pow(waveSpeedup, float64(max(0, i-slowWaves+1))))
}

// calm returns how strongly the i-th wave may flash. Fast waves repeat several
// times a second, so they are drawn much more softly to avoid strobing.
func calm(i int) float64 {
	return 0.15 + 0.85*(waveTime(i)-fastWave)/(slowWave-fastWave)
}

type phase int

const (
	idle   phase = iota
	place        // the new orb drops in
	charge       // the wave's critical cells swell
	fly          // their orbs are on the way to the neighbours
)

// orb is one resting orb. Its position is relative to the cell centre, before
// the cluster's rotation, in well widths.
type orb struct {
	x, y, r float64
	dropped float64 // clock time at which a player dropped it in
	flipped float64 // clock time at which it last changed sides
}

// cell is how one square currently looks. Its orbs always number what the
// displayed board says; the rest eases towards what the board implies.
type cell struct {
	orbs     []orb
	angle    float64
	danger   float64    // 0..1: one orb short of exploding
	tint     [3]float64 // ownership tint, indexed by player
	arriving int        // orbs in flight towards this cell
	swelling bool
	landed   float64 // clock time of the last landing
}

// flight is an orb between two cells.
type flight struct {
	x, y, r float64 // where it took off, in design units, and its radius then
	to      game.Pos
	count   int // the orbs that `to` will hold after the landing
	slot    int // this orb's place among them
}

type burst struct {
	at       game.Pos
	owner    game.Player
	start    float64
	strength float64
}

type particle struct {
	x, y, vx, vy float64
	size         float64
	start, life  float64
	owner        game.Player
}

// View is the animated board.
type View struct {
	lay   layout
	clock float64

	board game.Board // exactly what is on display, orbs in flight excepted
	cells [game.Size][game.Size]cell
	last  *game.Move

	queue   []game.Turn // queue[0] is the turn being played
	phase   phase
	left    float64 // time left in phase
	length  float64 // total length of phase
	wave    int
	flights []flight

	bursts     []burst
	particles  []particle
	shakeAmp   float64
	shakeStart float64

	high       Highlight
	hover      game.Pos // where high.Hover points; copied because the caller may reuse it
	hoverStart float64

	rng   *rand.Rand
	cache *sprites
}

// New returns an empty board filling the largest square centred in area,
// which is in design units and includes the coordinate labels.
func New(area gfx.Rect) *View {
	v := &View{lay: newLayout(area), rng: rand.New(rand.NewPCG(8, 64))}
	v.eachCell(func(_ game.Pos, c *cell) {
		// Neighbouring clusters should not turn in lockstep.
		c.angle = v.rng.Float64() * 2 * math.Pi
	})
	v.Show(game.Board{}, nil)
	return v
}

func (v *View) eachCell(f func(game.Pos, *cell)) {
	for r := range v.cells {
		for c := range v.cells[r] {
			f(game.Pos{Row: r, Col: c}, &v.cells[r][c])
		}
	}
}

func (v *View) cell(p game.Pos) *cell { return &v.cells[p.Row][p.Col] }

// Show jumps to a position without animating, cancelling anything in progress.
func (v *View) Show(b game.Board, last *game.Move) {
	v.queue, v.phase, v.left, v.flights = nil, idle, 0, nil
	v.bursts, v.particles, v.shakeAmp = nil, nil, 0
	v.last = nil
	if last != nil {
		m := *last
		v.last = &m
	}
	v.setBoard(b)
	v.eachCell(func(p game.Pos, c *cell) {
		c.arriving, c.swelling = 0, false
		c.landed = longAgo
		for i := range c.orbs {
			x, y, r := slot(len(c.orbs), i)
			c.orbs[i] = orb{x, y, r, longAgo, longAgo}
		}
		c.danger = v.dangerAt(p)
		c.tint = [3]float64{}
		c.tint[b.At(p).Owner] = 1
	})
}

// setBoard changes the displayed counts. Orbs that appear do so in the slots
// they will rest in; the others make room over the next few ticks.
func (v *View) setBoard(b game.Board) {
	v.board = b
	v.eachCell(func(p game.Pos, c *cell) {
		n := b.At(p).Count
		if len(c.orbs) > n {
			c.orbs = c.orbs[:n]
		}
		for i := len(c.orbs); i < n; i++ {
			x, y, r := slot(n, i)
			c.orbs = append(c.orbs, orb{x, y, r, longAgo, longAgo})
		}
	})
}

func (v *View) dangerAt(p game.Pos) float64 {
	if n := v.board.At(p).Count; n > 0 && n >= game.Capacity(p)-1 {
		return 1
	}
	return 0
}

// Animate queues a turn. Queued turns play in order.
func (v *View) Animate(t game.Turn) { v.queue = append(v.queue, t) }

// Busy reports whether an animation is playing or queued.
func (v *View) Busy() bool { return len(v.queue) > 0 }

// Skip jumps to the end of everything queued.
func (v *View) Skip() {
	if n := len(v.queue); n > 0 {
		t := v.queue[n-1]
		v.Show(t.Final(), &t.Move)
	}
}

// CellAt returns the cell at a position in design units.
func (v *View) CellAt(x, y float64) (game.Pos, bool) { return v.lay.cellAt(x, y) }

// Update advances the animation by dt seconds and returns the sounds that
// became due.
func (v *View) Update(dt float64, h Highlight) []Cue {
	v.setHighlight(h)
	var cues []Cue
	for dt = max(dt, 0); v.Busy(); {
		if v.phase == idle {
			cues = append(cues, v.beginTurn())
		}
		step := min(dt, v.left)
		v.advance(step)
		dt -= step
		v.left -= step
		if v.left > 1e-9 {
			return cues
		}
		if cue, ok := v.endPhase(); ok {
			cues = append(cues, cue)
		}
	}
	v.advance(dt)
	return cues
}

func (v *View) setHighlight(h Highlight) {
	if h.Player == game.None || h.Hover == nil || !h.Hover.InBounds() || v.Busy() {
		v.high = Highlight{}
		return
	}
	if v.high.Hover == nil || v.hover != *h.Hover || v.high.Player != h.Player {
		v.hoverStart = v.clock
	}
	v.hover = *h.Hover
	h.Hover = &v.hover
	v.high = h
}

// hovering reports whether a legal placement is being previewed at p.
func (v *View) hovering(p game.Pos) bool {
	return v.high.Hover != nil && v.high.Legal && v.hover == p
}

func (v *View) start(p phase, length float64) { v.phase, v.left, v.length = p, length, length }

// progress returns how far the current phase has come, from 0 to 1.
func (v *View) progress() float64 {
	if v.length == 0 {
		return 0
	}
	return min(max(1-v.left/v.length, 0), 1)
}

func (v *View) beginTurn() Cue {
	t := &v.queue[0]
	v.setBoard(t.Placed)
	if c := v.cell(t.Move.Pos); len(c.orbs) > 0 {
		o := &c.orbs[len(c.orbs)-1]
		o.x, o.y, o.r = slot(len(c.orbs), len(c.orbs)-1)
		o.dropped = v.clock
	}
	m := t.Move
	v.last = &m
	v.wave = 0
	v.start(place, placeTime)
	return Cue{Sound: SoundPlace}
}

// endPhase moves on from a phase whose time is up.
func (v *View) endPhase() (Cue, bool) {
	t := &v.queue[0]
	switch v.phase {
	case charge:
		v.explode(t.Waves[v.wave], t.Move.Player)
		v.start(fly, waveTime(v.wave)*(1-chargeShare))
		return Cue{SoundExplode, v.wave, len(t.Waves[v.wave].Exploding)}, true
	case fly:
		v.land(t.Waves[v.wave])
		v.wave++
	}
	if v.wave < len(t.Waves) {
		for _, p := range t.Waves[v.wave].Exploding {
			v.cell(p).swelling = true
		}
		v.start(charge, waveTime(v.wave)*chargeShare)
		return Cue{}, false
	}
	v.queue = v.queue[1:]
	v.phase = idle
	return Cue{}, false
}

// explode takes each exploding cell's capacity in orbs off the board and sends
// them on their way. Any surplus stays behind.
func (v *View) explode(w game.Wave, by game.Player) {
	v.flights = v.flights[:0]
	b := v.board
	for _, p := range w.Exploding {
		c := v.cell(p)
		c.swelling = false
		cx, cy := v.lay.center(p)
		sin, cos := math.Sincos(c.angle)
		for _, n := range p.Neighbours() {
			// The orb already nearest to that side goes there, so that the
			// cluster flies apart instead of crossing over itself.
			dx, dy := float64(n.Col-p.Col), float64(n.Row-p.Row)
			best, reach := 0, math.Inf(-1)
			for i, o := range c.orbs {
				if d := (o.x*cos-o.y*sin)*dx + (o.x*sin+o.y*cos)*dy; d > reach {
					best, reach = i, d
				}
			}
			o := c.orbs[best]
			c.orbs = append(c.orbs[:best], c.orbs[best+1:]...)
			v.flights = append(v.flights, flight{
				x:  cx + (o.x*cos-o.y*sin)*v.lay.well,
				y:  cy + (o.x*sin+o.y*cos)*v.lay.well,
				r:  o.r * v.lay.well,
				to: n,
			})
			v.cell(n).arriving++
		}
		bc := &b[p.Row][p.Col]
		if bc.Count -= game.Capacity(p); bc.Count == 0 {
			bc.Owner = game.None
		}
		v.burst(p, by, len(w.Exploding))
	}
	v.setBoard(b)

	var filled [game.Size][game.Size]int
	for i := range v.flights {
		f := &v.flights[i]
		k := &filled[f.to.Row][f.to.Col]
		have := b.At(f.to).Count
		f.slot = have + *k
		f.count = have + v.cell(f.to).arriving
		*k++
	}
	v.shake(len(w.Exploding))
}

func (v *View) land(w game.Wave) {
	for r := range v.cells {
		for col := range v.cells[r] {
			c := &v.cells[r][col]
			if c.arriving == 0 {
				continue
			}
			c.arriving = 0
			c.landed = v.clock
			if was := v.board[r][col].Owner; was != game.None && was != w.After[r][col].Owner {
				for i := range c.orbs {
					c.orbs[i].flipped = v.clock
				}
			}
		}
	}
	v.flights = v.flights[:0]
	v.setBoard(w.After)
}

// burst adds the flash, shockwave and sparks of one exploding cell in a wave
// of the given size.
func (v *View) burst(p game.Pos, by game.Player, size int) {
	v.bursts = append(v.bursts, burst{p, by, v.clock, calm(v.wave)})
	x, y := v.lay.center(p)
	// Big waves throw sparks further, but fewer from each cell.
	push := v.lay.well * (1 + 0.04*float64(min(size, 20)))
	for range max(4, 11-size/3) {
		if len(v.particles) >= maxParticles {
			return
		}
		sin, cos := math.Sincos(v.rng.Float64() * 2 * math.Pi)
		speed := push * (1.6 + 3.4*v.rng.Float64())
		v.particles = append(v.particles, particle{
			x: x + cos*v.lay.well*0.2, y: y + sin*v.lay.well*0.2,
			vx: cos * speed, vy: sin * speed,
			size:  v.lay.well * (0.016 + 0.024*v.rng.Float64()),
			start: v.clock, life: 0.28 + 0.3*v.rng.Float64(),
			owner: by,
		})
	}
}

// shake nudges the board when a wave is big enough to deserve it.
func (v *View) shake(size int) {
	if size < 4 {
		return
	}
	amp := min(3, 0.45*math.Sqrt(float64(size))) * (0.4 + 0.6*calm(v.wave))
	if amp > v.shakeAmp*v.shakeFade() {
		v.shakeAmp, v.shakeStart = amp, v.clock
	}
}

func (v *View) shakeFade() float64 { return math.Exp(-9 * (v.clock - v.shakeStart)) }

func (v *View) shakeOffset() (dx, dy float64) {
	age := v.clock - v.shakeStart
	a := v.shakeAmp * v.shakeFade()
	return a * math.Sin(age*62), a * math.Cos(age*49) * 0.8
}

// advance moves the clock and everything that eases with it.
func (v *View) advance(dt float64) {
	if dt <= 0 {
		return
	}
	v.clock += dt
	settle := 1 - math.Exp(-20*dt)
	mood := 1 - math.Exp(-9*dt)
	v.eachCell(func(p game.Pos, c *cell) {
		c.danger += (v.dangerAt(p) - c.danger) * mood
		// Neighbours turn opposite ways, like meshing gears.
		turn := 0.3 + 2.0*c.danger
		if (p.Row+p.Col)%2 == 1 {
			turn = -turn
		}
		c.angle = math.Mod(c.angle+turn*dt, 2*math.Pi)

		owner := v.board.At(p).Owner
		for pl := game.P1; pl <= game.P2; pl++ {
			want := 0.0
			if pl == owner {
				want = 1
			}
			c.tint[pl] += (want - c.tint[pl]) * mood
		}

		// Make room shortly before new orbs get here, or for the preview.
		n := len(c.orbs)
		if c.arriving > 0 && v.progress() > 0.25 {
			n += c.arriving
		} else if v.hovering(p) {
			n++
		}
		for i := range c.orbs {
			o := &c.orbs[i]
			x, y, r := slot(n, i)
			o.x += (x - o.x) * settle
			o.y += (y - o.y) * settle
			o.r += (r - o.r) * settle
		}
	})

	bursts := v.bursts[:0]
	for _, b := range v.bursts {
		if v.clock-b.start < burstTime {
			bursts = append(bursts, b)
		}
	}
	v.bursts = bursts
	alive := v.particles[:0]
	for _, q := range v.particles {
		if v.clock-q.start < q.life {
			alive = append(alive, q)
		}
	}
	v.particles = alive
}
