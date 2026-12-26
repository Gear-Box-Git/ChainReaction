package ui

import (
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
)

// input is one tick's worth of input in design units. Screens never poll the
// devices themselves, so they can be driven by hand in tests and muted while a
// dialog covers them.
type input struct {
	dt             float64 // seconds since the last tick
	x, y           float64
	moved          bool
	click          bool // the button went down this tick
	down           bool
	release        bool
	touch          bool // the button is really a finger
	wheel          float64
	shift, control bool
	hits           []ebiten.Key // went down this tick
	repeats        []ebiten.Key // went down, or held long enough to repeat
	letters        string       // the hits as printed on the user's own keyboard
	chars          []rune       // typed text
}

// nowhere is a pointer position outside every widget.
const nowhere = -1e6

// silent is what a screen sees while something else has the player's attention.
func (in *input) silent() *input { return &input{dt: in.dt, x: nowhere, y: nowhere, touch: in.touch} }

func (in *input) hit(keys ...ebiten.Key) bool {
	return slices.ContainsFunc(keys, func(k ebiten.Key) bool { return slices.Contains(in.hits, k) })
}

func (in *input) repeat(k ebiten.Key) bool { return slices.Contains(in.repeats, k) }

// letter reports a press of the key labelled l, whatever the keyboard layout.
func (in *input) letter(l string) bool { return strings.Contains(in.letters, l) }

func (in *input) over(r gfx.Rect) bool { return r.Contains(in.x, in.y) }

// Key repeat, close to common desktop defaults.
const (
	repeatDelay = 400 * time.Millisecond
	repeatEvery = 35 * time.Millisecond
)

// poll reads the devices, updating in from the previous tick.
func (in *input) poll(c *gfx.Canvas, t *touches) {
	tps := float64(ebiten.TPS())
	in.dt = 1 / tps
	if tablet {
		in.pollTouch(c, t)
	} else {
		in.pollMouse(c)
	}
	_, in.wheel = ebiten.Wheel()
	in.shift = ebiten.IsKeyPressed(ebiten.KeyShift)
	in.control = ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)
	in.hits = inpututil.AppendJustPressedKeys(in.hits[:0])
	in.chars = ebiten.AppendInputChars(in.chars[:0])

	in.repeats = inpututil.AppendPressedKeys(in.repeats[:0])
	delay := int(repeatDelay.Seconds() * tps)
	every := max(1, int(repeatEvery.Seconds()*tps))
	in.repeats = slices.DeleteFunc(in.repeats, func(k ebiten.Key) bool {
		d := inpututil.KeyPressDuration(k)
		return d < delay || (d-delay)%every != 0
	})
	// Taken from hits because a key tapped within one tick is never "pressed".
	in.repeats = append(in.repeats, in.hits...)

	in.letters = ""
	for _, k := range in.hits {
		name := ebiten.KeyName(k)
		if name == "" {
			name = k.String()
		}
		if len(name) == 1 {
			in.letters += strings.ToLower(name)
		}
	}
}

func (in *input) pollMouse(c *gfx.Canvas) {
	in.moved = false
	px, py := ebiten.CursorPosition()
	in.point(c.ToDesign(float64(px), float64(py)))
	in.click = inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)
	in.release = inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft)
	in.down = ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
}

// touches holds what a finger did until the next tick. Ebitengine only knows
// where fingers are during a tick, so it misses quick taps on a slow tablet, and
// it never learns that the system took a finger over for a gesture of its own.
type touches struct {
	mu     sync.Mutex
	events []touchEvent
}

type touchEvent struct {
	phase TouchPhase
	x, y  float64 // in pixels
}

// TouchPhase says what a finger did.
type TouchPhase int

const (
	TouchDown TouchPhase = iota
	TouchMove
	TouchUp
	TouchCancel // it was not meant for the game after all
)

func (t *touches) add(e touchEvent) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.events = append(t.events, e)
}

// pollTouch makes the finger the pointer. Between touches the pointer is
// nowhere, so that nothing stays lit.
func (in *input) pollTouch(c *gfx.Canvas, t *touches) {
	t.mu.Lock()
	defer t.mu.Unlock()
	in.touch = true
	in.moved, in.click, in.release = false, false, false
	if !in.down {
		in.point(nowhere, nowhere)
	}
	for len(t.events) > 0 {
		e := t.events[0]
		if in.click && e.phase != TouchMove {
			return // a tick of its own, however short the tap
		}
		t.events = t.events[1:]
		switch e.phase {
		case TouchDown:
			in.click, in.down = true, true
			in.point(c.ToDesign(e.x, e.y))
		case TouchMove:
			if in.down {
				in.point(c.ToDesign(e.x, e.y))
			}
		case TouchUp:
			// It counts where the finger was last seen.
			in.release, in.down = in.down, false
			return
		case TouchCancel:
			in.down = false
			in.point(nowhere, nowhere)
			return
		}
	}
}

func (in *input) point(x, y float64) {
	in.moved = in.moved || x != in.x || y != in.y
	in.x, in.y = x, y
}
