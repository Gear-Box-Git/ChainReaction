package ui

import (
	"math/rand/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/boardview"
	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
	"github.com/Gear-Box-Git/ChainReaction/internal/theme"
)

// demo plays an endless, unhurried game against itself beside the menus.
type demo struct {
	view  *boardview.View
	state *game.State
	wait  float64 // seconds until the next move
}

const (
	demoPause   = 1.1 // between moves
	demoHold    = 4.0 // on a finished board
	demoOpening = 34  // moves played in advance, so that the board is never bare
)

func newDemo() *demo {
	d := &demo{view: boardview.New(gfx.Rect{X: 720, Y: -56, W: 912, H: 912})}
	d.restart()
	return d
}

func (d *demo) restart() {
	d.state = game.New(game.P1)
	var last *game.Move
	for range demoOpening {
		if d.state.Winner() != game.None {
			break
		}
		m := d.pick()
		if _, err := d.state.Play(m); err == nil {
			last = &m
		}
	}
	d.view.Show(d.state.Board(), last)
	d.wait = demoPause
}

// pick chooses a legal move at random, with a taste for cells that are about
// to explode.
func (d *demo) pick() game.Move {
	b, p := d.state.Board(), d.state.Turn()
	var best game.Pos
	var top float64
	for r := range game.Size {
		for c := range game.Size {
			at := game.Pos{Row: r, Col: c}
			if b.At(at).Owner == p.Other() {
				continue
			}
			score := rand.Float64()
			if b.At(at).Count == game.Capacity(at)-1 {
				score += 0.15
			}
			if score > top {
				best, top = at, score
			}
		}
	}
	return game.Move{Player: p, Pos: best}
}

func (d *demo) update(dt float64) {
	d.view.Update(dt, boardview.Highlight{})
	if d.view.Busy() {
		return
	}
	if d.wait -= dt; d.wait > 0 {
		return
	}
	if d.state.Winner() != game.None {
		d.restart()
		return
	}
	t, err := d.state.Play(d.pick())
	if err != nil {
		d.restart()
		return
	}
	d.view.Animate(t)
	d.wait = demoPause
	if t.Winner != game.None {
		d.wait = demoHold
	}
}

func (d *demo) draw(c *gfx.Canvas) {
	d.view.Draw(c)
	// Hold the board back so that it stays behind the menu.
	c.FillRect(gfx.Rect{X: 660, Y: -400, W: 2400, H: 1600}, 0, theme.Alpha(theme.Background, 0.35))
}
