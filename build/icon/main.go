// Command icon draws the application icon: an orange and a blue orb on graphite.
// Android gets the same tile, and a version without edges to cut its own shape from.
//
// Run it from the repository root with
//
//	go run ./build/icon
package main

import (
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"

	"github.com/Gear-Box-Git/ChainReaction/internal/theme"
)

const (
	size    = 256
	samples = 4 // per axis and pixel, for smooth edges

	resources = "android/app/src/main/res/"
	layerSize = 432  // of Android's edgeless version
	layerZoom = 0.62 // keeps the orbs inside every shape a launcher may cut out
)

// orb is a glossy ball. Coordinates and lengths are fractions of the icon's width.
type orb struct {
	x, y, r float64
	color   color.NRGBA
}

// The orange orb comes last because it lies in front.
var orbs = []orb{
	{0.655, 0.345, 0.255, theme.Blue},
	{0.375, 0.625, 0.295, theme.Orange},
}

var (
	white = color.NRGBA{255, 255, 255, 255}
	black = color.NRGBA{0, 0, 0, 255}
)

func main() {
	tile := draw(size, 1, onTile)
	save("build/icon.png", tile)
	save(resources+"mipmap-xxxhdpi/icon.png", tile)
	save(resources+"drawable-nodpi/icon_layer.png", draw(layerSize, layerZoom, func(x, y float64) bool { return true }))
}

func save(name string, img image.Image) {
	f, err := os.Create(name)
	if err != nil {
		log.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}

// draw renders the part of the picture that inside reports, shrunk by zoom
// towards its centre.
func draw(size int, zoom float64, inside func(x, y float64) bool) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for py := range size {
		for px := range size {
			img.SetNRGBA(px, py, pixel(px, py, size, zoom, inside))
		}
	}
	return img
}

// pixel averages the samples that fall inside. Their share is the opacity.
func pixel(px, py, size int, zoom float64, inside func(x, y float64) bool) color.NRGBA {
	var r, g, b, n float64
	for sy := range samples {
		for sx := range samples {
			x := ((float64(px)+(float64(sx)+0.5)/samples)/float64(size)-0.5)/zoom + 0.5
			y := ((float64(py)+(float64(sy)+0.5)/samples)/float64(size)-0.5)/zoom + 0.5
			if !inside(x, y) {
				continue
			}
			c := shade(x, y)
			r += float64(c.R)
			g += float64(c.G)
			b += float64(c.B)
			n++
		}
	}
	if n == 0 {
		return color.NRGBA{}
	}
	mean := func(sum float64) uint8 { return uint8(sum/n + 0.5) }
	return color.NRGBA{mean(r), mean(g), mean(b), uint8(255*n/(samples*samples) + 0.5)}
}

// onTile reports whether a point lies on the rounded square.
func onTile(x, y float64) bool {
	const margin, radius = 0.015, 0.21
	const straight = 0.5 - margin - radius
	dx := max(math.Abs(x-0.5)-straight, 0)
	dy := max(math.Abs(y-0.5)-straight, 0)
	return math.Hypot(dx, dy) <= radius
}

func shade(x, y float64) color.NRGBA {
	c := theme.Mix(theme.Raised, theme.Background, y)
	for _, o := range orbs {
		d := math.Hypot(x-o.x, y-o.y) / o.r
		if d <= 1 {
			c = o.shade(x, y)
			continue
		}
		// A dark halo sets each orb off from what is behind it.
		c = theme.Mix(c, black, 0.55*math.Pow(max(1-(d-1)/0.22, 0), 2))
	}
	return c
}

// shade lights the orb from the upper left.
func (o orb) shade(x, y float64) color.NRGBA {
	u, v := (x-o.x)/o.r, (y-o.y)/o.r
	w := math.Sqrt(max(1-u*u-v*v, 0))
	light := max(-0.45*u-0.6*v+0.66*w, 0)

	c := theme.Mix(theme.Mix(o.color, black, 0.55), o.color, light*1.5)
	c = theme.Mix(c, white, 0.35*math.Pow(light, 5))
	// The gloss is a soft spot near the light.
	gloss := 1 - math.Hypot((u+0.36)/0.34, (v+0.46)/0.24)
	return theme.Mix(c, white, 0.85*min(max(gloss*2.2, 0), 1))
}
