package main

import (
	"image"
	"image/color"
	"image/draw"
)

// The game ships no art assets; the window, tray and avatar icons are drawn
// here once at startup: a blue shield with a white sword, recognizable at
// tray size.
var (
	iconBlue   = color.NRGBA{R: 0x25, G: 0x63, B: 0xeb, A: 0xff}
	iconDark   = color.NRGBA{R: 0x1e, G: 0x3f, B: 0xae, A: 0xff}
	iconWhite  = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	iconGold   = color.NRGBA{R: 0xf0, G: 0xc6, B: 0x74, A: 0xff}
	iconHandle = color.NRGBA{R: 0x7c, G: 0x4a, B: 0x2d, A: 0xff}
)

// heroIcon renders the icon at size×size pixels.
func heroIcon(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	u := float64(size) / 32.0 // the design grid is 32×32
	px := func(x0, y0, x1, y1 int, c color.NRGBA) {
		rect := image.Rect(
			int(float64(x0)*u), int(float64(y0)*u),
			int(float64(x1)*u+0.5), int(float64(y1)*u+0.5),
		)
		draw.Draw(img, rect, &image.Uniform{c}, image.Point{}, draw.Src)
	}

	// Shield: blue body with a darker lower band.
	px(4, 2, 28, 18, iconBlue)
	px(6, 18, 26, 24, iconBlue)
	px(9, 24, 23, 27, iconDark)
	px(12, 27, 20, 29, iconDark)
	// Sword blade with a center ridge.
	px(15, 5, 17, 19, iconWhite)
	px(14, 6, 15, 18, iconWhite)
	// Crossguard and handle.
	px(11, 19, 21, 21, iconGold)
	px(14, 21, 18, 26, iconHandle)
	px(13, 26, 19, 28, iconGold)
	return img
}
