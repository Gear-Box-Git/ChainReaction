// Package theme holds the game's palette and embedded typefaces.
package theme

import (
	"bytes"
	_ "embed"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/game"
)

func rgb(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
}

// The surfaces are a warm graphite so that the only saturated things on screen
// are the orbs. Orange and blue stay distinct under the common kinds of colour
// blindness, and P2's orbs also carry a ring.
var (
	Background = rgb(0x16171A)
	Panel      = rgb(0x1F2125)
	Raised     = rgb(0x2A2D32)
	Line       = rgb(0x3A3E45)
	Text       = rgb(0xF2EFE9)
	Muted      = rgb(0xA3A5A8)
	Danger     = rgb(0xE5564B)
	Orange     = rgb(0xFF8A2B)
	Blue       = rgb(0x3FA9FF)
)

// PlayerColor returns the colour of p's orbs, and Muted for None.
func PlayerColor(p game.Player) color.NRGBA {
	switch p {
	case game.P1:
		return Orange
	case game.P2:
		return Blue
	}
	return Muted
}

// Alpha returns c with its opacity multiplied by a, which is clamped to 0..1.
func Alpha(c color.NRGBA, a float64) color.NRGBA {
	a = min(max(a, 0), 1)
	c.A = uint8(float64(c.A)*a + 0.5)
	return c
}

// Mix blends from a to b as t goes from 0 to 1.
func Mix(a, b color.NRGBA, t float64) color.NRGBA {
	t = min(max(t, 0), 1)
	f := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5) }
	return color.NRGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), f(a.A, b.A)}
}

//go:embed fonts/ChakraPetch-Bold.ttf
var displayBold []byte

//go:embed fonts/ChakraPetch-SemiBold.ttf
var display []byte

//go:embed fonts/Barlow-Medium.ttf
var body []byte

//go:embed fonts/Barlow-SemiBold.ttf
var bodyBold []byte

// Typefaces: Display for headings, names, scores and coordinates; Body for
// everything that is read as a sentence.
var (
	DisplayBold = mustFont(displayBold)
	Display     = mustFont(display)
	Body        = mustFont(body)
	BodyBold    = mustFont(bodyBold)
)

func mustFont(b []byte) *text.GoTextFaceSource {
	s, err := text.NewGoTextFaceSource(bytes.NewReader(b))
	if err != nil {
		panic(err) // the fonts are compiled in, so this cannot depend on the user's machine
	}
	return s
}
