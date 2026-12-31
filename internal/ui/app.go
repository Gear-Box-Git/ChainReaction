// Package ui contains the game's screens and the application that runs them.
package ui

import (
	"strconv"
	"sync/atomic"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
	"github.com/Gear-Box-Git/ChainReaction/internal/match"
	"github.com/Gear-Box-Git/ChainReaction/internal/netplay"
	"github.com/Gear-Box-Git/ChainReaction/internal/theme"
)

// Sound is the part of sound.Player the interface uses.
type Sound interface {
	Place(player int)
	Explode(wave, size int)
	Win()
	Click()
	Reject()
	Tick()
	SetMuted(bool)
	Muted() bool
}

// Options configures the application.
type Options struct {
	Sound Sound
	Name  string // overrides the remembered network name
	Port  int    // port to host on; 0 means netplay.DefaultPort
	Host  bool   // start by hosting a game
	Join  string // start by joining the game at this address

	// For tablets only.
	System      System
	SettingsDir string // where to keep the settings
}

// screen is one full page of the interface.
type screen interface {
	update(a *App, in *input)
	draw(c *gfx.Canvas)
	// close releases what the screen holds. It is called once, on leaving it.
	close()
}

// App is the whole application as an ebiten.Game.
type App struct {
	sound    Sound
	settings *settings
	port     int

	screen screen
	demo   *demo       // plays beside every screen but the game itself
	match  match.Match // the last one played, or nil
	in     input
	canvas *gfx.Canvas // the last frame's, which maps the pointer to design units
	cursor ebiten.CursorShapeType
	fade   float64 // 1 right after a change of screen, then falling to 0
	quit   bool

	// For tablets only.
	editing *field // waits for an answer to System.EditText
	edited  atomic.Pointer[string]
	back    atomic.Bool
	touches touches
	online  bool // what System was last told
}

// New returns the application showing its first screen.
func New(o Options) *App {
	system = o.System
	a := &App{sound: o.Sound, settings: loadSettings(settingsPath(o.SettingsDir)), port: o.Port, demo: newDemo()}
	if a.port == 0 {
		a.port = netplay.DefaultPort
	}
	if o.Name != "" {
		a.settings.Name = o.Name
	}
	a.sound.SetMuted(a.settings.Muted)
	switch {
	case o.Host:
		s := newHostScreen(a)
		a.show(s)
		s.start(a)
	case o.Join != "":
		a.settings.Address = o.Join
		s := newJoinScreen(a)
		a.show(s)
		s.start(a)
	default:
		a.show(newTitleScreen(a))
	}
	return a
}

// Close leaves the current screen, and with it any running match. Call it once
// the window has closed. It gives the opponent a moment to hear about it.
func (a *App) Close() {
	a.screen.close()
	if m, ok := a.match.(interface{ Done() <-chan struct{} }); ok {
		select {
		case <-m.Done():
		case <-time.After(time.Second):
		}
	}
}

func (a *App) show(s screen) {
	if a.screen != nil {
		a.screen.close()
		a.stopEditing()
	}
	a.screen = s
	a.fade = 1
}

func (a *App) showTitle() { a.show(newTitleScreen(a)) }

func (a *App) play(m match.Match, events []match.Event) {
	a.match = m
	a.show(newPlayScreen(a, m, events))
}

// playTimed is play with a number of seconds for each turn, or 0 for no limit.
func (a *App) playTimed(m match.Match, seconds int) {
	a.play(m, nil)
	a.screen.(*playScreen).s.setLimit(seconds)
}

// showsDemo reports whether the current screen leaves room for the demo.
func (a *App) showsDemo() bool {
	switch a.screen.(type) {
	case *playScreen, *helpScreen:
		return false
	}
	return true
}

func (a *App) toggleSound() {
	a.settings.Muted = !a.settings.Muted
	a.sound.SetMuted(a.settings.Muted)
	a.settings.save()
}

// newSoundButton returns a button that toggles the sound. Its label is kept up
// to date by syncSoundButton, because M toggles the sound as well.
func (a *App) newSoundButton(r gfx.Rect) *button {
	b := &button{rect: r, kind: quiet, action: a.toggleSound}
	a.syncSoundButton(b)
	return b
}

func (a *App) syncSoundButton(b *button) {
	b.label = "Sound on"
	if a.settings.Muted {
		b.label = "Sound off"
	}
}

// Update implements ebiten.Game.
func (a *App) Update() error {
	if a.canvas == nil {
		return nil // nothing has been drawn that could be pointed at
	}
	a.in.poll(a.canvas, &a.touches)
	a.pollSystem(&a.in)
	a.tick(&a.in)
	ebiten.SetCursorShape(a.cursor)
	if a.quit {
		return ebiten.Termination
	}
	return nil
}

func (a *App) tick(in *input) {
	if in.hit(ebiten.KeyF11) {
		ebiten.SetFullscreen(!ebiten.IsFullscreen())
	}
	a.cursor = ebiten.CursorShapeDefault
	a.fade = max(0, a.fade-in.dt/0.15)
	if a.showsDemo() {
		a.demo.update(in.dt)
	}
	a.screen.update(a, in)
	a.reportOnline()
}

// Draw implements ebiten.Game.
func (a *App) Draw(dst *ebiten.Image) {
	dst.Fill(theme.Background)
	a.canvas = gfx.NewCanvas(dst)
	if a.showsDemo() {
		a.demo.draw(a.canvas)
	}
	a.screen.draw(a.canvas)
	if a.fade > 0 {
		veil(dst, a.fade)
	}
}

// veil covers the whole window, letterbox included.
func veil(dst *ebiten.Image, opacity float64) {
	w, h := float64(dst.Bounds().Dx()), float64(dst.Bounds().Dy())
	whole := &gfx.Canvas{Dst: dst, Scale: 1}
	whole.FillRect(gfx.Rect{W: w, H: h}, 0, theme.Alpha(theme.Background, opacity))
}

// LayoutF implements ebiten.LayoutFer. The screen has as many pixels as the
// window really covers, so nothing is ever scaled up.
func (a *App) LayoutF(w, h float64) (float64, float64) {
	s := ebiten.Monitor().DeviceScaleFactor()
	return max(1, w*s), max(1, h*s)
}

// Layout implements ebiten.Game; Ebitengine uses LayoutF instead.
func (a *App) Layout(w, h int) (int, int) { return w, h }

func itoa(n int) string { return strconv.Itoa(n) }
