package ui

import (
	"runtime"

	"github.com/hajimehoshi/ebiten/v2"
)

// tablet is whether the game runs on a touch screen, without a window or, as a
// rule, a keyboard. It is a variable for the sake of the tests.
var tablet = runtime.GOOS == "android"

// System is what a tablet's operating system does for the interface.
type System interface {
	// EditText asks for a text of at most limit characters with the on-screen
	// keyboard. The answer goes to App.Edited.
	EditText(label, value string, limit int)
	// StopEditing withdraws that question.
	StopEditing()
	ReadClipboard() string
	WriteClipboard(text string) bool
	// Share offers text to the other apps, such as a chat program.
	Share(text string)
	// SetOnline says whether an opponent on another machine depends on this one
	// staying awake.
	SetOnline(online bool)
	// Leave goes back to the home screen.
	Leave()
}

// system is the tablet's, or nil on a computer. App sets it once, at the start.
var system System

// Edited delivers the player's answer to System.EditText. It may be called from
// any goroutine.
func (a *App) Edited(text string) { a.edited.Store(&text) }

// Back is the tablet's back button, which does what Escape does. It may be
// called from any goroutine.
func (a *App) Back() { a.back.Store(true) }

// Touch reports what the finger that touched the screen first did, and where in
// pixels. It may be called from any goroutine.
func (a *App) Touch(phase TouchPhase, x, y float64) {
	a.touches.add(touchEvent{phase, x, y})
}

// edit lets the player change f with the on-screen keyboard.
func (a *App) edit(f *field) {
	if system == nil {
		return
	}
	a.editing = f
	a.edited.Store(nil)
	system.EditText(f.label, f.value(), f.limit)
}

func (a *App) stopEditing() {
	if a.editing != nil {
		a.editing = nil
		system.StopEditing()
	}
}

// pollSystem adds what came in through the tablet's own interface.
func (a *App) pollSystem(in *input) {
	if a.back.Swap(false) {
		in.hits = append(in.hits, ebiten.KeyEscape)
	}
	if text := a.edited.Swap(nil); text != nil && a.editing != nil {
		if !a.editing.disabled {
			a.editing.set(*text)
		}
		a.editing = nil
	}
}

// networked is a screen on which another machine may depend on this one.
type networked interface{ online() bool }

// reportOnline tells the system when that begins and ends.
func (a *App) reportOnline() {
	s, ok := a.screen.(networked)
	if online := ok && s.online(); online != a.online {
		a.online = online
		if system != nil {
			system.SetOnline(online)
		}
	}
}

func (s *hostScreen) online() bool   { return s.m != nil }
func (s *joinScreen) online() bool   { return s.result != nil }
func (s *inviteScreen) online() bool { return true }
func (s *guestScreen) online() bool  { return true }
func (p *playScreen) online() bool   { return p.s.networked() && p.s.ended == "" }
