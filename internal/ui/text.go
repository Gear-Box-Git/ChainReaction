package ui

import (
	"image/color"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/Gear-Box-Git/ChainReaction/internal/gfx"
	"github.com/Gear-Box-Git/ChainReaction/internal/theme"
)

// Text sizes in design units.
const (
	sizeSmall = 15.0
	sizeBody  = 17.0
	sizeLabel = 19.0
	sizeHead  = 32.0
	sizeTitle = 44.0
)

// fit shortens s with an ellipsis until it is at most w wide.
func fit(s string, src *text.GoTextFaceSource, size, w float64) string {
	if gfx.TextWidth(s, src, size) <= w {
		return s
	}
	for r := []rune(s); len(r) > 0; {
		r = r[:len(r)-1]
		if t := strings.TrimRight(string(r), " ") + "…"; gfx.TextWidth(t, src, size) <= w {
			return t
		}
	}
	return ""
}

// wrap breaks s into lines at most w wide.
func wrap(s string, src *text.GoTextFaceSource, size, w float64) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(s) {
		next := word
		if line != "" {
			next = line + " " + word
		}
		if line != "" && gfx.TextWidth(next, src, size) > w {
			lines = append(lines, line)
			next = word
		}
		line = next
	}
	return append(lines, line)
}

// paragraph draws wrapped body text whose first line is centred on y, and
// returns the y of the line that would follow it.
func paragraph(c *gfx.Canvas, s string, x, y, w float64, col color.Color) float64 {
	for _, l := range wrap(s, theme.Body, sizeBody, w) {
		c.Text(l, theme.Body, sizeBody, x, y, gfx.Left, col)
		y += 24
	}
	return y
}

func capitalise(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

// sentence turns an error or reason, which by convention starts in lower case
// and has no full stop, into prose.
func sentence(s string) string {
	s = capitalise(s)
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}

// count returns "1 orb" or "3 orbs" for the noun "orb".
func count(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return itoa(n) + " " + noun
}
