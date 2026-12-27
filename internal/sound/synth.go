package sound

import (
	"encoding/binary"
	"math"
	"math/cmplx"
)

const (
	sampleRate = 48000
	channels   = 2

	// maxPeak is the loudest sample any effect may contain.
	maxPeak = 0.16

	// attack and release fade the ends of every effect, which would click if
	// they started or stopped abruptly. Both are in seconds.
	attack  = 0.003
	release = 0.04
)

// explodeSteps is the number of waves over which a chain climbs in pitch.
const explodeSteps = 12

// bodyLevels is the number of weights an explosion comes in.
const bodyLevels = 3

// effects holds every sound as 32-bit float little-endian stereo.
type effects struct {
	place   [2][]byte
	explode [explodeSteps][bodyLevels][]byte
	win     []byte
	click   []byte
	reject  []byte
	tick    []byte
}

func newEffects() effects {
	var fx effects
	for i := range fx.place {
		fx.place[i] = encode(placeSound(i))
	}
	for wave := range fx.explode {
		for body := range fx.explode[wave] {
			fx.explode[wave][body] = encode(explodeSound(wave, body))
		}
	}
	fx.win = encode(winSound())
	fx.click = encode(clickSound())
	fx.reject = encode(rejectSound())
	fx.tick = encode(tickSound())
	return fx
}

// bodyLevel maps the number of cells in a wave to a weight.
func bodyLevel(size int) int {
	switch {
	case size <= 1:
		return 0
	case size <= 3:
		return 1
	}
	return 2
}

// note returns the frequency of a step of the D major pentatonic scale, where
// step 0 is D4. Any two of its notes sound well together, so overlapping
// effects stay in tune.
func note(step int) float64 {
	scale := [...]float64{0, 2, 4, 7, 9}
	semitones := scale[step%len(scale)] + 12*float64(step/len(scale))
	return 293.66 * math.Pow(2, semitones/12)
}

func placeSound(player int) []float64 {
	s := silence(0.22)
	addGlass(s, 0, note(8-2*player), 1, 0.045)
	return finish(s, 0.11)
}

func explodeSound(wave, body int) []float64 {
	weight := float64(body) / (bodyLevels - 1)
	s := silence(0.42)
	addThump(s, 1+0.5*weight, 0.06+0.03*weight)
	addTone(s, 0, note(wave), 0.35, 0.09)
	// A few quick grains above the note make the sparkle.
	for i, step := range [...]int{5, 7, 10} {
		addGlass(s, 0.012+0.028*float64(i), note(wave+step), 0.16/float64(i+1), 0.05)
	}
	return finish(s, 0.12+0.02*float64(body))
}

func winSound() []float64 {
	s := silence(1.5)
	for i, step := range [...]int{0, 2, 3, 5, 7} {
		at := 0.09 * float64(i)
		addTone(s, at, note(step), 0.6, 0.28)
		addGlass(s, at, note(step+5), 0.25, 0.2)
	}
	return finish(s, maxPeak)
}

func clickSound() []float64 {
	s := silence(0.07)
	addTone(s, 0, note(10), 1, 0.012)
	return finish(s, 0.06)
}

func rejectSound() []float64 {
	s := silence(0.24)
	addTone(s, 0, note(0)/2, 1, 0.04)
	addTone(s, 0.085, note(0)/2*math.Pow(2, -3.0/12), 1, 0.05)
	return finish(s, 0.12)
}

func tickSound() []float64 {
	s := silence(0.12)
	addTone(s, 0, note(7), 1, 0.03)
	return finish(s, 0.11)
}

func silence(seconds float64) []float64 {
	return make([]float64, int(seconds*sampleRate))
}

// addTone mixes in a soft, rounded note that starts at the given second and
// falls to 1/e of its level every decay seconds.
func addTone(s []float64, at, freq, gain, decay float64) {
	addPartial(s, at, freq, gain, decay)
	addPartial(s, at, 2*freq, gain*0.18, decay*0.6)
}

// addGlass mixes in a note with the stretched overtones of struck glass.
func addGlass(s []float64, at, freq, gain, decay float64) {
	addPartial(s, at, freq, gain, decay)
	addPartial(s, at, 2.76*freq, gain*0.3, decay*0.45)
	addPartial(s, at, 5.4*freq, gain*0.1, decay*0.2)
}

func addPartial(s []float64, at, freq, gain, decay float64) {
	if freq > 0.4*sampleRate {
		return
	}
	// z spirals inwards, and its imaginary part is the decaying sine. This is
	// many times faster than calling Exp and Sin for every sample.
	z := complex(gain, 0)
	turn := cmplx.Rect(math.Exp(-1/(decay*sampleRate)), 2*math.Pi*freq/sampleRate)
	for i, start := 0, int(at*sampleRate); start+i < len(s); i++ {
		s[start+i] += fade(float64(i)/(attack*sampleRate)) * imag(z)
		z *= turn
	}
}

// addThump mixes in a low sine whose pitch drops quickly, like a soft drum.
func addThump(s []float64, gain, decay float64) {
	const high, low, drop = 190.0, 75.0, 0.03
	phase := 0.0
	for i := range s {
		t := float64(i) / sampleRate
		phase += 2 * math.Pi * (low + (high-low)*math.Exp(-t/drop)) / sampleRate
		s[i] += gain * fade(t/attack) * math.Exp(-t/decay) * math.Sin(phase)
	}
}

// fade rises smoothly from 0 to 1 as x goes from 0 to 1.
func fade(x float64) float64 {
	if x >= 1 {
		return 1
	}
	return 0.5 - 0.5*math.Cos(math.Pi*max(x, 0))
}

// finish fades out the end of s and scales it so that its loudest sample is peak.
func finish(s []float64, peak float64) []float64 {
	loudest := 0.0
	for i := range s {
		s[i] *= fade(float64(len(s)-1-i) / (release * sampleRate))
		loudest = max(loudest, math.Abs(s[i]))
	}
	for i := range s {
		s[i] *= peak / loudest
	}
	return s
}

func encode(s []float64) []byte {
	b := make([]byte, 0, len(s)*channels*4)
	for _, v := range s {
		for range channels {
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(float32(v)))
		}
	}
	return b
}
