package sound

import (
	"encoding/binary"
	"fmt"
	"math"
	"testing"
	"time"
)

func all(fx effects) map[string][]byte {
	m := map[string][]byte{
		"place 1": fx.place[0], "place 2": fx.place[1],
		"win": fx.win, "click": fx.click, "reject": fx.reject, "tick": fx.tick,
	}
	for w := range fx.explode {
		for b := range fx.explode[w] {
			m[fmt.Sprintf("explode %d/%d", w, b)] = fx.explode[w][b]
		}
	}
	return m
}

func TestEffectBuffers(t *testing.T) {
	const frame = channels * 4
	for name, pcm := range all(newEffects()) {
		if len(pcm)%frame != 0 {
			t.Errorf("%s: %d bytes is not a whole number of frames", name, len(pcm))
		}
		if s := float64(len(pcm)) / frame / sampleRate; s < 0.05 || s > 1.6 {
			t.Errorf("%s lasts %.2fs", name, s)
		}
		peak, previous, jump := 0.0, 0.0, 0.0
		for i := 0; i < len(pcm); i += frame {
			v := float64(math.Float32frombits(binary.LittleEndian.Uint32(pcm[i:])))
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Fatalf("%s: sample %d is %v", name, i/frame, v)
			}
			peak = max(peak, math.Abs(v))
			jump = max(jump, math.Abs(v-previous))
			previous = v
			if i == 0 && math.Abs(v) > 1e-4 {
				t.Errorf("%s starts at %v", name, v)
			}
		}
		if math.Abs(previous) > 1e-4 {
			t.Errorf("%s ends at %v", name, previous)
		}
		if peak < 0.03 || peak > maxPeak+1e-6 {
			t.Errorf("%s peaks at %.3f", name, peak)
		}
		if jump > peak/2 {
			t.Errorf("%s jumps by %.3f between samples", name, jump)
		}
	}
}

func TestMixCannotClip(t *testing.T) {
	if maxVoices*maxPeak > 1 {
		t.Errorf("%d voices at %.2f can exceed full scale", maxVoices, maxPeak)
	}
}

func TestPitchClimbs(t *testing.T) {
	for step := 1; step < explodeSteps; step++ {
		if note(step) <= note(step-1) {
			t.Errorf("step %d is not above step %d", step, step-1)
		}
	}
}

// useAll calls every method, including with arguments out of range.
func useAll(p *Player) {
	for _, n := range []int{-1, 0, 1, 2, 3, 1000} {
		p.Place(n)
		p.Explode(n, n)
	}
	p.Win()
	p.Click()
	p.Reject()
	p.Tick()
}

func TestPlayerNeverFails(t *testing.T) {
	useAll(&Player{})

	p := New() // may or may not find a device
	useAll(p)
	if p.ready != nil {
		select {
		case <-p.ready:
		case <-time.After(10 * time.Second):
			t.Log("the audio device did not answer")
		}
	}
	useAll(p)
	if len(p.voices) > maxVoices {
		t.Errorf("%d voices are playing", len(p.voices))
	}

	p.SetMuted(true)
	if !p.Muted() {
		t.Error("Muted is false after SetMuted(true)")
	}
	useAll(p)
	p.SetMuted(false)
	if p.Muted() {
		t.Error("Muted is true after SetMuted(false)")
	}

	useAll(New()) // Oto refuses a second context
}

func BenchmarkNewEffects(b *testing.B) {
	for b.Loop() {
		newEffects()
	}
}
