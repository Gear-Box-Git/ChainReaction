// Package sound synthesises the game's effects at start-up and plays them.
//
// It drives Oto, the library beneath ebiten/v2/audio, directly. An
// ebiten/v2/audio context hands every device error to ebiten.RunGame, which
// then ends the game: no sound card, or one that fails halfway through a
// match, would close the window. Here such an error only means silence.
package sound

import (
	"bytes"
	"time"

	"github.com/ebitengine/oto/v3"
)

const (
	// maxVoices bounds how many effects sound at once. Together with maxPeak it
	// guarantees that the mix cannot clip.
	maxVoices = 6
	// The last voice is kept for Win, so a long chain cannot swallow it.
	reservedVoices = 1
)

// Player plays the effects. Its methods must be called from one goroutine, such
// as the game loop. The zero value is a valid, silent Player.
type Player struct {
	ctx    *oto.Context // nil once it has failed
	device *oto.Context // the same, but never changed
	ready  <-chan struct{}
	fx     effects
	voices []*oto.Player
	muted  bool
}

// New prepares the effects and opens the audio device in the background. It
// never fails: without a working device the Player is silent. Only the first
// Player in a process can make sound.
func New() *Player {
	ctx, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate:      sampleRate,
		ChannelCount:    channels,
		Format:          oto.FormatFloat32LE,
		BufferSize:      40 * time.Millisecond,
		ApplicationName: "Chain Reaction",
	})
	if err != nil {
		return &Player{}
	}
	return &Player{ctx: ctx, device: ctx, ready: ready, fx: newEffects()}
}

// Place plays the tick of player 1 or 2 putting down an orb.
func (p *Player) Place(player int) {
	p.play(p.fx.place[index(player-1, len(p.fx.place))], maxVoices-reservedVoices)
}

// Explode plays one wave of a chain. The pitch climbs with wave, counted from 0,
// and size is the number of cells exploding in it.
func (p *Player) Explode(wave, size int) {
	byBody := &p.fx.explode[index(wave, explodeSteps)]
	p.play(byBody[bodyLevel(size)], maxVoices-reservedVoices)
}

// Win plays the closing arpeggio.
func (p *Player) Win() { p.play(p.fx.win, maxVoices) }

// Click plays the sound of a button.
func (p *Player) Click() { p.play(p.fx.click, maxVoices-reservedVoices) }

// Reject plays the sound of a move that is not allowed.
func (p *Player) Reject() { p.play(p.fx.reject, maxVoices-reservedVoices) }

// Tick plays one of the last seconds of a countdown.
func (p *Player) Tick() { p.play(p.fx.tick, maxVoices-reservedVoices) }

// SetMuted turns the sound off or on. Muting also silences what is playing.
func (p *Player) SetMuted(muted bool) {
	p.muted = muted
	if muted {
		for _, v := range p.voices {
			v.SetVolume(0)
		}
	}
}

// Muted reports whether the sound is off.
func (p *Player) Muted() bool { return p.muted }

// Suspend lets go of the audio device while the game is out of sight, and
// Resume takes it back. Unlike the other methods they may be called from any
// goroutine.
func (p *Player) Suspend() {
	if p.device != nil {
		p.device.Suspend()
	}
}

// Resume undoes Suspend.
func (p *Player) Resume() {
	if p.device != nil {
		p.device.Resume()
	}
}

// play starts pcm unless limit voices are already sounding.
func (p *Player) play(pcm []byte, limit int) {
	if p.muted || !p.available() {
		return
	}
	playing := p.voices[:0]
	for _, v := range p.voices {
		if v.IsPlaying() {
			playing = append(playing, v)
		}
	}
	clear(p.voices[len(playing):])
	p.voices = playing
	if len(p.voices) >= limit {
		return
	}
	// Oto stops a player that becomes unreachable, so voices holds on to it.
	v := p.ctx.NewPlayer(bytes.NewReader(pcm))
	v.Play()
	p.voices = append(p.voices, v)
}

// available reports whether the device has opened and still works.
func (p *Player) available() bool {
	if p.ctx == nil {
		return false
	}
	select {
	case <-p.ready:
	default:
		return false
	}
	if p.ctx.Err() != nil {
		p.ctx, p.voices = nil, nil // Oto cannot recover from an error
		return false
	}
	return true
}

func index(i, n int) int { return min(max(i, 0), n-1) }
