// Command chainreaction runs the game.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	_ "image/png"
	"os"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/Gear-Box-Git/ChainReaction/build"
	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
	"github.com/Gear-Box-Git/ChainReaction/internal/sound"
	"github.com/Gear-Box-Git/ChainReaction/internal/ui"
)

func main() {
	var o ui.Options
	flag.BoolVar(&o.Host, "host", false, "host a LAN game straight away")
	flag.StringVar(&o.Join, "join", "", "join the LAN game at this `address` straight away")
	flag.StringVar(&o.Name, "name", "", "your `name` in LAN games")
	flag.IntVar(&o.Port, "port", 0, "`port` to host on")
	flag.Parse()
	o.Sound = sound.New()

	ebiten.SetWindowTitle("Chain Reaction")
	// Windows shows the exe's own icon in Explorer but not on the window.
	if icon, _, err := image.Decode(bytes.NewReader(build.Icon)); err == nil {
		ebiten.SetWindowIcon([]image.Image{icon})
	}
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowSizeLimits(960, 600, -1, -1)
	ebiten.SetWindowSize(windowSize())

	app := ui.New(o)
	err := ebiten.RunGame(app)
	app.Close()
	if err != nil {
		reportFailure(fmt.Sprintf("Chain Reaction could not run on this computer.\n\n%v\n\nUpdating the graphics driver often helps.", err))
		os.Exit(1)
	}
}

// windowSize returns the design size, or less on a monitor too small for it.
func windowSize() (w, h int) {
	mw, mh := ebiten.Monitor().Size()
	s := min(1, float64(mw)*0.9/gfx.Width, float64(mh)*0.85/gfx.Height)
	return int(gfx.Width * s), int(gfx.Height * s)
}
