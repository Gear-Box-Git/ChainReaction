// Package bridge connects the game to the Android app around it. ebitenmobile
// turns it into the Java library that android/app is built on.
package bridge

import (
	"net/netip"
	"strings"

	"github.com/hajimehoshi/ebiten/v2/mobile"

	"github.com/Gear-Box-Git/ChainReaction/internal/netplay"
	"github.com/Gear-Box-Git/ChainReaction/internal/sound"
	"github.com/Gear-Box-Git/ChainReaction/internal/ui"
)

// Device is implemented in Java. The game calls it from its own thread.
// ui.System describes the methods the two have in common.
type Device interface {
	EditText(label, value string, limit int)
	StopEditing()
	ReadClipboard() string
	WriteClipboard(text string) bool
	Share(text string)
	SetOnline(online bool)
	Leave()
	// Addresses lists the addresses of the network interfaces that are up,
	// separated by blanks.
	Addresses() string
}

var (
	app    *ui.App
	player *sound.Player
)

// Start creates the game. It must be called once per process, before the view
// that shows it is created. dir is where the settings are kept.
func Start(d Device, dir string) {
	netplay.ListAddresses = func() []netip.Addr {
		var out []netip.Addr
		for _, s := range strings.Fields(d.Addresses()) {
			if ip, err := netip.ParseAddr(s); err == nil {
				out = append(out, ip)
			}
		}
		return out
	}
	player = sound.New()
	app = ui.New(ui.Options{Sound: player, System: d, SettingsDir: dir})
	mobile.SetGame(app)
}

// What a finger can do, for Touch.
const (
	TouchDown   = int(ui.TouchDown)
	TouchMove   = int(ui.TouchMove)
	TouchUp     = int(ui.TouchUp)
	TouchCancel = int(ui.TouchCancel)
)

// Touch passes on what the first finger on the screen does.
func Touch(phase int, x, y float64) { app.Touch(ui.TouchPhase(phase), x, y) }

// Edited answers Device.EditText.
func Edited(text string) { app.Edited(text) }

// Back passes on the back button.
func Back() { app.Back() }

// Suspend silences the game while it is out of sight.
func Suspend() { player.Suspend() }

// Resume undoes Suspend.
func Resume() { player.Resume() }
