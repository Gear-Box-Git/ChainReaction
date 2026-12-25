package boardview

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
	"github.com/Gear-Box-Git/ChainReaction/internal/theme"
)

var (
	white = color.NRGBA{255, 255, 255, 255}
	black = color.NRGBA{A: 255}
)

// Draw paints the board as of the last Update.
func (v *View) Draw(c *gfx.Canvas) {
	if !v.cache.fits(c) {
		if v.cache != nil {
			v.cache.dispose()
		}
		v.cache = newSprites(c, v.lay)
	}
	dx, dy := v.shakeOffset()
	// Whole pixels, so that the board stays sharp while it shakes.
	dx, dy = math.Round(dx*c.Scale), math.Round(dy*c.Scale)
	p := newPainter(c.Dst, v.cache, c.Scale, c.OffX+dx, c.OffY+dy)

	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(v.cache.boardX+dx, v.cache.boardY+dy)
	c.Dst.DrawImage(v.cache.board, op)

	v.drawTints(p)
	v.drawMarkers(p)
	v.drawBursts(p)
	v.drawClusters(p)
	v.drawFlights(p)
	v.drawParticles(p)
	v.drawRefusal(p)
	if v.high.Hover != nil {
		// Text last: its glyphs live on another texture.
		labels := &gfx.Canvas{Dst: c.Dst, Scale: p.scale, OffX: p.offX, OffY: p.offY}
		drawLabel(labels, v.lay, v.hover.Col, true, theme.Text, v.hoverFade())
		drawLabel(labels, v.lay, v.hover.Row, false, theme.Text, v.hoverFade())
	}
}

func (v *View) drawTints(p *painter) {
	v.eachCell(func(pos game.Pos, c *cell) {
		x, y := v.lay.center(pos)
		a := 0.12 + c.danger*(0.12+0.04*math.Sin(v.clock*5))
		if c.swelling {
			a += 0.25 * v.progress() * calm(v.wave)
		}
		for pl := game.P1; pl <= game.P2; pl++ {
			p.stamp(kTint, x, y, theme.PlayerColor(pl), a*c.tint[pl])
		}
	})
}

func (v *View) hoverFade() float64 { return min((v.clock-v.hoverStart)/hoverFade, 1) }

// drawMarkers shows the last move and what a legal placement would do.
func (v *View) drawMarkers(p *painter) {
	if v.last != nil && v.last.Pos.InBounds() {
		x, y := v.lay.center(v.last.Pos)
		p.stamp(kBrackets, x, y, theme.Text, 0.8)
	}
	if v.high.Hover == nil || !v.high.Legal {
		return
	}
	col, fade := theme.PlayerColor(v.high.Player), v.hoverFade()
	x, y := v.lay.center(v.hover)
	p.stamp(kOutline, x, y, col, 0.95*fade)
	if v.board.At(v.hover).Count+1 < game.Capacity(v.hover) {
		return
	}
	for _, n := range v.hover.Neighbours() {
		nx, ny := v.lay.center(n)
		p.stamp(kOutline, nx, ny, col, 0.5*fade)
	}
}

// drawRefusal marks a cell that cannot be played. It sits above the orbs,
// because such a cell always has some.
func (v *View) drawRefusal(p *painter) {
	if v.high.Hover == nil {
		return
	}
	fade := v.hoverFade()
	x, y := v.lay.center(v.hover)
	if !v.high.Legal {
		off := 0.36 * v.lay.well
		p.stamp(kOutline, x, y, theme.Muted, 0.55*fade)
		p.disc(kDot, x+off, y-off, 0.14*v.lay.well, theme.Background, 0.95*fade, false)
		p.disc(kBadge, x+off, y-off, 0.115*v.lay.well, theme.Danger, fade, false)
		return
	}
	if v.board.At(v.hover).Count+1 < game.Capacity(v.hover) {
		return
	}
	// Arrows on the gaps point at the neighbours an explosion would reach.
	reach := v.lay.pitch * (0.5 + 0.03*math.Sin(v.clock*5))
	for _, n := range v.hover.Neighbours() {
		dx, dy := float64(n.Col-v.hover.Col), float64(n.Row-v.hover.Row)
		p.disc(kSoft, x+dx*reach, y+dy*reach, 0.2*v.lay.well, black, 0.8*fade, false)
		p.sprite(kChevron, x+dx*reach, y+dy*reach, 1, 1, math.Atan2(dy, dx), theme.PlayerColor(v.high.Player), fade, false)
	}
}

func orbKind(p game.Player) kind {
	if p == game.P2 {
		return kOrb2
	}
	return kOrb1
}

// shadow draws the shadow of an orb of radius r floating `height` radii above
// the floor.
func (p *painter) shadow(x, y, r, height, alpha float64) {
	p.disc(kSoft, x+r*(0.10+0.35*height), y+r*(0.34+0.8*height), r*(1.55+0.5*height), black, alpha*(0.85-0.35*min(height, 1)), false)
}

func (v *View) drawClusters(p *painter) {
	well := v.lay.well
	v.eachCell(func(pos game.Pos, c *cell) {
		ghost := v.hovering(pos)
		if len(c.orbs) == 0 && !ghost {
			return
		}
		cx, cy := v.lay.center(pos)
		if c.danger > 0.01 {
			// Two unrelated frequencies per axis read as a nervous tremble.
			seed := float64(pos.Row*7 + pos.Col*13)
			amp := 0.007 * well * c.danger
			cx += amp * (math.Sin(v.clock*41+seed) + math.Sin(v.clock*67+seed*2))
			cy += amp * (math.Sin(v.clock*47+seed*3) + math.Sin(v.clock*59+seed))
		}
		spread, grow := 1.0, 1.0
		if c.swelling {
			t := v.progress()
			t *= t
			spread, grow = 1+0.06*t, 1+0.16*t
		}
		wide, tall := squash(v.clock - c.landed)
		sin, cos := math.Sincos(c.angle)
		place := func(x, y float64) (float64, float64) {
			return cx + (x*cos-y*sin)*well*spread*wide, cy + (x*sin+y*cos)*well*spread*tall
		}

		for _, o := range c.orbs {
			x, y := place(o.x, o.y)
			lift, alpha := drop(v.clock - o.dropped)
			p.shadow(x, y, o.r*well*grow, max(lift, 0), alpha)
		}
		owner := v.board.At(pos).Owner
		for _, o := range c.orbs {
			x, y := place(o.x, o.y)
			lift, alpha := drop(v.clock - o.dropped)
			k := orbKind(owner)
			s := o.r * well * grow * (1 + 0.7*lift) * p.scale / p.spr.size[k]
			if t := (v.clock - o.flipped) / flipTime; t < 1 {
				// The captor's colour swells up through the old one. A
				// crossfade would pass through grey.
				p.sprite(orbKind(owner.Other()), x, y, s*wide, s*tall, 0, white, 1, false)
				s *= 0.4 + 0.6*t
			}
			p.sprite(k, x, y, s*wide, s*tall, 0, white, alpha, false)
		}
		if ghost {
			n := len(c.orbs)
			gx, gy, r := slot(n+1, n)
			x, y := place(gx, gy)
			a := v.hoverFade() * (0.5 + 0.06*math.Sin(v.clock*4))
			p.disc(orbKind(v.high.Player), x, y, r*well, white, a, false)
		}
	})
}

// drop returns the height and opacity of an orb some time after a player let
// go of it. It dips below zero once, which shows as a light bounce.
func drop(age float64) (lift, alpha float64) {
	t := age / placeTime
	if t >= 1 {
		return 0, 1
	}
	const back = 1.9
	u := t - 1
	return -((back+1)*u*u*u + back*u*u), min(t*4, 1)
}

// squash returns the horizontal and vertical stretch of a cluster some time
// after orbs landed in it.
func squash(age float64) (wide, tall float64) {
	if age >= squashTime {
		return 1, 1
	}
	t := age / squashTime
	k := 0.2 * (1 - t) * (1 - t) * math.Sin(t*3*math.Pi)
	return 1 + k*0.8, 1 - k
}

// flightAt returns an orb's position and height at t from 0 to 1 of its flight.
func (v *View) flightAt(f *flight, t float64) (x, y, lift float64) {
	c := v.cell(f.to)
	cx, cy := v.lay.center(f.to)
	sx, sy, _ := slot(f.count, f.slot)
	sin, cos := math.Sincos(c.angle)
	tx, ty := cx+(sx*cos-sy*sin)*v.lay.well, cy+(sx*sin+sy*cos)*v.lay.well
	e := 1 - math.Pow(1-t, 1.4)
	arc := math.Sin(math.Pi * e)
	// Every path bows to its own left, so orbs traded between two exploding
	// cells pass each other instead of colliding.
	dx, dy := tx-f.x, ty-f.y
	return f.x + dx*e + dy*0.13*arc, f.y + dy*e - dx*0.13*arc, arc
}

func (v *View) drawFlights(p *painter) {
	if v.phase != fly {
		return
	}
	t := v.progress()
	by := v.queue[0].Move.Player
	col := theme.PlayerColor(by)
	for i := range v.flights {
		f := &v.flights[i]
		x, y, lift := v.flightAt(f, t)
		p.shadow(x, y, f.r, lift, 1)
		const steps = 7
		for s := steps; s > 0; s-- {
			back := float64(s) / steps
			if t < back*0.4 {
				continue
			}
			bx, by, _ := v.flightAt(f, t-back*0.4)
			p.disc(kDot, bx, by, f.r*(0.9-0.65*back), col, 0.6*(1-back)*(1-t*t), false)
		}
	}
	for i := range v.flights {
		f := &v.flights[i]
		x, y, lift := v.flightAt(f, t)
		_, _, r := slot(f.count, f.slot)
		size := f.r + (r*v.lay.well-f.r)*t
		p.disc(orbKind(by), x, y, size*(1+0.24*lift), white, 1, false)
	}
}

// drawBursts lights up exploding wells and sends a ring outwards. The flash
// stays local and tinted, and fades monotonically.
func (v *View) drawBursts(p *painter) {
	for _, b := range v.bursts {
		hot := theme.Mix(theme.PlayerColor(b.owner), white, 0.3)
		x, y := v.lay.center(b.at)
		t := (v.clock - b.start) / burstTime
		fade := (1 - t) * (1 - t)
		p.disc(kSoft, x, y, v.lay.well*(0.75+0.35*t), hot, 0.7*b.strength*fade*fade, true)
		out := 1 - (1-t)*(1-t)*(1-t)
		p.disc(kShock, x, y, v.lay.well*(0.3+0.72*out), hot, 0.75*b.strength*fade, true)
	}
}

func (v *View) drawParticles(p *painter) {
	const drag = 5.5
	for _, q := range v.particles {
		age := v.clock - q.start
		t := age / q.life
		travel := (1 - math.Exp(-drag*age)) / drag
		col := theme.Mix(theme.Mix(theme.PlayerColor(q.owner), white, 0.5), theme.PlayerColor(q.owner), t*2)
		p.disc(kDot, q.x+q.vx*travel, q.y+q.vy*travel, q.size*(1-0.6*t), col, 1-t*t, false)
	}
}
