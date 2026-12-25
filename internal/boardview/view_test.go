package boardview

import (
	"math"
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
)

var testArea = gfx.Rect{X: 40, Y: 40, W: 720, H: 720}

const tick = 1.0 / 60

// playout plays random legal moves to the end of a game.
func playout(seed uint64) (boards []game.Board, turns []game.Turn) {
	rng := rand.New(rand.NewPCG(seed, 1))
	s := game.New(game.P1)
	for s.Winner() == game.None {
		m := game.Move{Player: s.Turn(), Pos: game.Pos{Row: rng.IntN(game.Size), Col: rng.IntN(game.Size)}}
		before := s.Board()
		if t, err := s.Play(m); err == nil {
			boards, turns = append(boards, before), append(turns, t)
		}
	}
	return boards, turns
}

// longest returns the turn with the most waves from a batch of random games.
func longest() (game.Board, game.Turn) {
	var board game.Board
	var turn game.Turn
	for seed := range uint64(40) {
		boards, turns := playout(seed)
		for i, t := range turns {
			if len(t.Waves) > len(turn.Waves) {
				board, turn = boards[i], t
			}
		}
	}
	return board, turn
}

func checkOrbs(t *testing.T, v *View, want game.Board) {
	t.Helper()
	if v.board != want {
		t.Fatalf("displayed board differs:\n got %v\nwant %v", v.board, want)
	}
	v.eachCell(func(p game.Pos, c *cell) {
		if len(c.orbs) != want.At(p).Count {
			t.Fatalf("%v shows %d orbs, want %d", p, len(c.orbs), want.At(p).Count)
		}
	})
}

func TestShaderCompiles(t *testing.T) {
	if _, err := ebiten.NewShader(shaderSource); err != nil {
		t.Fatal(err)
	}
}

func TestCellAt(t *testing.T) {
	v := New(testArea)
	for r := range game.Size {
		for c := range game.Size {
			p := game.Pos{Row: r, Col: c}
			x, y := v.lay.center(p)
			edge := v.lay.pitch * 0.49
			for _, d := range [][2]float64{{0, 0}, {edge, edge}, {-edge, -edge}} {
				if got, ok := v.CellAt(x+d[0], y+d[1]); !ok || got != p {
					t.Errorf("CellAt near %v = %v, %v", p, got, ok)
				}
			}
		}
	}
	for _, q := range [][2]float64{{41, 41}, {400, 45}, {45, 400}, {759, 400}, {-500, 90}, {90, 5000}} {
		if p, ok := v.CellAt(q[0], q[1]); ok {
			t.Errorf("CellAt(%v) = %v, want nothing", q, p)
		}
	}
}

func TestLayoutIsSquareAndCentred(t *testing.T) {
	l := newLayout(gfx.Rect{X: 10, Y: 20, W: 900, H: 600})
	if want := (gfx.Rect{X: 160, Y: 20, W: 600, H: 600}); l.tray != want {
		t.Errorf("tray = %v, want %v", l.tray, want)
	}
}

func TestSlotsFitWithoutOverlap(t *testing.T) {
	for n := 1; n <= 12; n++ {
		for i := range n {
			x, y, r := slot(n, i)
			if math.Hypot(x, y)+r > clusterSize+1e-9 {
				t.Errorf("orb %d of %d leaves the well", i, n)
			}
			for j := range i {
				x2, y2, r2 := slot(n, j)
				if math.Hypot(x-x2, y-y2) < r+r2-1e-9 {
					t.Errorf("orbs %d and %d of %d overlap", i, j, n)
				}
			}
		}
	}
}

func TestChainTiming(t *testing.T) {
	total := placeTime
	for i := range 30 {
		d := waveTime(i)
		if i < slowWaves && (d < 0.30 || d > 0.38) {
			t.Errorf("wave %d lasts %.3fs", i, d)
		}
		if i > 0 && d > waveTime(i-1) {
			t.Errorf("wave %d is slower than the one before", i)
		}
		total += d
	}
	if total >= 5 {
		t.Errorf("a 30-wave chain lasts %.2fs", total)
	}
}

func TestWaveBoundaries(t *testing.T) {
	before, turn := longest()
	if len(turn.Waves) < 20 {
		t.Fatalf("longest chain has only %d waves", len(turn.Waves))
	}
	v := New(testArea)
	v.Show(before, nil)
	v.Animate(turn)

	if cues := v.Update(0, Highlight{}); !reflect.DeepEqual(cues, []Cue{{Sound: SoundPlace}}) {
		t.Fatalf("cues on placement = %v", cues)
	}
	checkOrbs(t, v, turn.Placed)
	v.Update(placeTime, Highlight{})
	for i, w := range turn.Waves {
		cues := v.Update(waveTime(i)*chargeShare, Highlight{})
		if want := []Cue{{SoundExplode, i, len(w.Exploding)}}; !reflect.DeepEqual(cues, want) {
			t.Fatalf("wave %d: cues = %v, want %v", i, cues, want)
		}
		orbs := len(v.flights)
		v.eachCell(func(_ game.Pos, c *cell) { orbs += len(c.orbs) })
		if want := w.After.Orbs(game.P1) + w.After.Orbs(game.P2); orbs != want {
			t.Fatalf("wave %d: %d orbs in play, want %d", i, orbs, want)
		}
		v.Update(waveTime(i)*(1-chargeShare), Highlight{})
		checkOrbs(t, v, w.After)
	}
	if v.Busy() {
		t.Error("still busy after the last wave")
	}
}

// An orb must not jump when it turns from a flying one into a resting one.
func TestLandingIsSeamless(t *testing.T) {
	before, turn := longest()
	v := New(testArea)
	v.Show(before, nil)
	v.Animate(turn)
	v.Update(placeTime, Highlight{})
	v.Update(waveTime(0)*chargeShare, Highlight{})
	v.Update(v.left-1e-6, Highlight{})
	flights := append([]flight(nil), v.flights...)
	if len(flights) == 0 {
		t.Fatal("nothing in flight")
	}
	var ends [][2]float64
	for i := range flights {
		x, y, _ := v.flightAt(&flights[i], 1)
		ends = append(ends, [2]float64{x, y})
	}
	v.Update(1e-6, Highlight{})
	for i, f := range flights {
		c := v.cell(f.to)
		o := c.orbs[f.slot]
		cx, cy := v.lay.center(f.to)
		sin, cos := math.Sincos(c.angle)
		x, y := cx+(o.x*cos-o.y*sin)*v.lay.well, cy+(o.x*sin+o.y*cos)*v.lay.well
		if math.Hypot(x-ends[i][0], y-ends[i][1]) > 0.01 {
			t.Errorf("orb landing in %v jumps", f.to)
		}
	}
}

func TestQueuePlaysInOrder(t *testing.T) {
	boards, turns := playout(3)
	v := New(testArea)
	v.Show(boards[0], nil)
	want := 0
	for _, turn := range turns {
		v.Animate(turn)
		want += 1 + len(turn.Waves)
	}
	got, limit := 0, 0
	for v.Busy() {
		got += len(v.Update(tick, Highlight{}))
		if limit++; limit > 60*600 {
			t.Fatal("the animation never ends")
		}
	}
	final := turns[len(turns)-1]
	checkOrbs(t, v, final.Final())
	if got != want {
		t.Errorf("%d cues, want %d", got, want)
	}
	if v.last == nil || *v.last != final.Move {
		t.Errorf("last move = %v, want %v", v.last, final.Move)
	}

	// One huge step has to get to the same place, with nothing lost.
	v.Show(boards[0], nil)
	for _, turn := range turns {
		v.Animate(turn)
	}
	if n := len(v.Update(1e4, Highlight{})); n != want || v.Busy() {
		t.Errorf("one big step: %d cues, want %d; busy = %v", n, want, v.Busy())
	}
	checkOrbs(t, v, final.Final())
}

func TestSkipAndShow(t *testing.T) {
	before, turn := longest()
	for _, elapsed := range []float64{0, 0.05, 0.2, 0.4, 1.3} {
		v := New(testArea)
		v.Show(before, nil)
		v.Animate(turn)
		v.Update(elapsed, Highlight{})
		v.Skip()
		if v.Busy() {
			t.Fatal("busy after Skip")
		}
		checkOrbs(t, v, turn.Final())
		if v.last == nil || *v.last != turn.Move {
			t.Errorf("last move after Skip = %v", v.last)
		}

		v.Show(before, nil)
		v.Animate(turn)
		v.Update(elapsed, Highlight{})
		v.Show(before, nil)
		if v.Busy() || len(v.Update(1, Highlight{})) != 0 || v.last != nil {
			t.Error("Show did not cancel the animation")
		}
		checkOrbs(t, v, before)
	}
}

func TestHighlight(t *testing.T) {
	before, turn := longest()
	v := New(testArea)
	v.Show(before, nil)
	pos := game.Pos{Row: 2, Col: 3}
	h := Highlight{Player: game.P1, Hover: &pos, Legal: true}
	v.Update(tick, h)
	pos = game.Pos{Row: 5, Col: 5} // the caller may reuse its variable
	if !v.hovering(game.Pos{Row: 2, Col: 3}) {
		t.Error("hover not shown")
	}
	checkOrbs(t, v, before)
	v.Animate(turn)
	v.Update(tick, h)
	if v.high.Hover != nil {
		t.Error("hover shown during an animation")
	}
	v.Skip()
	v.Update(tick, Highlight{Hover: &pos, Legal: true})
	if v.high.Hover != nil {
		t.Error("hover shown while nobody is to move")
	}
}
