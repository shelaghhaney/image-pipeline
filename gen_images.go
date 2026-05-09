// Command gen_images creates four synthetic PNG images for use as pipeline input.
// Run once before executing the pipeline:
//
//	go run scripts/gen_images.go
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
)

func main() {
	if err := os.MkdirAll("images/input", 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "creating images/input: %v\n", err)
		os.Exit(1)
	}

	images := []struct {
		name string
		fn   func() image.Image
	}{
		{"landscape.png", makeLandscape},
		{"portrait.png", makePortrait},
		{"square.png", makeSquare},
		{"widescreen.png", makeWidescreen},
	}

	for _, img := range images {
		path := "images/input/" + img.name
		if err := savePNG(path, img.fn()); err != nil {
			fmt.Fprintf(os.Stderr, "saving %s: %v\n", path, err)
			os.Exit(1)
		}
		fmt.Printf("Generated %s\n", path)
	}
}

// makeLandscape creates a 1200×800 gradient image (landscape aspect ratio).
func makeLandscape() image.Image {
	w, h := 1200, 800
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r := uint8(float64(x) / float64(w) * 255)
			g := uint8(float64(y) / float64(h) * 200)
			img.Set(x, y, color.RGBA{r, g, 100, 255})
		}
	}
	drawCircle(img, w/2, h/2, 200, color.RGBA{255, 255, 255, 120})
	return img
}

// makePortrait creates a 800×1200 gradient image (portrait aspect ratio).
func makePortrait() image.Image {
	w, h := 800, 1200
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			b := uint8(float64(y) / float64(h) * 255)
			g := uint8(float64(x) / float64(w) * 180)
			img.Set(x, y, color.RGBA{60, g, b, 255})
		}
	}
	drawCircle(img, w/2, h/3, 150, color.RGBA{255, 200, 0, 160})
	return img
}

// makeSquare creates a 1000×1000 checkerboard (square aspect ratio).
func makeSquare() image.Image {
	w, h := 1000, 1000
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	tileSize := 100
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			tx := x / tileSize
			ty := y / tileSize
			if (tx+ty)%2 == 0 {
				img.Set(x, y, color.RGBA{30, 30, 180, 255})
			} else {
				img.Set(x, y, color.RGBA{230, 230, 230, 255})
			}
		}
	}
	return img
}

// makeWidescreen creates a 1920×1080 sunset-style gradient (16:9 ratio).
func makeWidescreen() image.Image {
	w, h := 1920, 1080
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		t := float64(y) / float64(h)
		r := uint8(lerp(255, 50, t))
		g := uint8(lerp(120, 20, t))
		b := uint8(lerp(50, 100, t))
		row := color.RGBA{r, g, b, 255}
		draw.Draw(img, image.Rect(0, y, w, y+1), &image.Uniform{row}, image.Point{}, draw.Src)
	}
	// Draw a simple sun.
	drawCircle(img, w/2, h/3, 120, color.RGBA{255, 220, 50, 220})
	return img
}

// lerp linearly interpolates from a to b by fraction t ∈ [0,1].
func lerp(a, b float64, t float64) float64 {
	return a + (b-a)*t
}

// drawCircle draws a filled semi-transparent circle onto img.
func drawCircle(img *image.RGBA, cx, cy, radius int, c color.RGBA) {
	r2 := float64(radius * radius)
	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			if float64(dx*dx+dy*dy) <= r2 {
				x, y := cx+dx, cy+dy
				if x >= 0 && x < img.Bounds().Dx() && y >= 0 && y < img.Bounds().Dy() {
					// Alpha-blend with the existing pixel.
					existing := img.RGBAAt(x, y)
					alpha := float64(c.A) / 255
					img.Set(x, y, color.RGBA{
						R: uint8(float64(c.R)*alpha + float64(existing.R)*(1-alpha)),
						G: uint8(float64(c.G)*alpha + float64(existing.G)*(1-alpha)),
						B: uint8(float64(c.B)*alpha + float64(existing.B)*(1-alpha)),
						A: 255,
					})
				}
			}
		}
	}
}

// Ensure math is imported (used by lerp indirectly in callers).
var _ = math.Pi

// savePNG encodes img to a PNG file at path.
func savePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}
