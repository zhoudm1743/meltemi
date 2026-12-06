package text

import (
	"testing"

	"golang.org/x/image/font/gofont/goregular"
)

// inkArea sums the alpha coverage so a synthetic weight shows up as more ink.
func inkArea(bitmap Bitmap) int {
	total := 0
	for _, alpha := range bitmap.Alpha {
		total += int(alpha)
	}
	return total
}

func TestSyntheticBoldDilatesMask(t *testing.T) {
	plain, err := NewFace(goregular.TTF, 20)
	if err != nil {
		t.Fatalf("NewFace: %v", err)
	}
	defer plain.Close()
	bold, err := NewFace(goregular.TTF, 20)
	if err != nil {
		t.Fatalf("NewFace: %v", err)
	}
	defer bold.Close()
	bold.SetSyntheticBold(true)

	normalBitmap, err := plain.Rasterize("Aw")
	if err != nil {
		t.Fatalf("Rasterize: %v", err)
	}
	boldBitmap, err := bold.Rasterize("Aw")
	if err != nil {
		t.Fatalf("Rasterize: %v", err)
	}
	if boldBitmap.Width != normalBitmap.Width+2 || boldBitmap.Height != normalBitmap.Height+2 {
		t.Errorf("bold mask = %dx%d, want %dx%d", boldBitmap.Width, boldBitmap.Height, normalBitmap.Width+2, normalBitmap.Height+2)
	}
	if inkArea(boldBitmap) <= inkArea(normalBitmap) {
		t.Errorf("bold ink = %d, want more than normal %d", inkArea(boldBitmap), inkArea(normalBitmap))
	}
	// Scaling keeps the logical geometry consistent with the dilated mask.
	scaled, err := bold.RasterizeScaled("Aw", 2, 2)
	if err != nil {
		t.Fatalf("RasterizeScaled: %v", err)
	}
	if scaled.Width <= 0 {
		t.Fatalf("scaled bold mask is empty")
	}
	if got, want := scaled.LogicalWidth, float64(scaled.Width)/2; got != want {
		t.Errorf("scaled logical width = %v, want %v", got, want)
	}
}

func TestSyntheticItalicSlantsMask(t *testing.T) {
	plain, err := NewFace(goregular.TTF, 20)
	if err != nil {
		t.Fatalf("NewFace: %v", err)
	}
	defer plain.Close()
	italic, err := NewFace(goregular.TTF, 20)
	if err != nil {
		t.Fatalf("NewFace: %v", err)
	}
	defer italic.Close()
	italic.SetSyntheticItalic(true)

	normalBitmap, err := plain.Rasterize("H")
	if err != nil {
		t.Fatalf("Rasterize: %v", err)
	}
	slanted, err := italic.Rasterize("H")
	if err != nil {
		t.Fatalf("Rasterize: %v", err)
	}
	if slanted.Height != normalBitmap.Height {
		t.Errorf("italic height = %d, want unchanged %d", slanted.Height, normalBitmap.Height)
	}
	if slanted.Width <= normalBitmap.Width {
		t.Errorf("italic width = %d, want wider than normal %d", slanted.Width, normalBitmap.Width)
	}
	if inkArea(slanted) != inkArea(normalBitmap) {
		t.Errorf("italic ink = %d, want shear to preserve coverage %d", inkArea(slanted), inkArea(normalBitmap))
	}
	// The shear leans the top rows right: the top row's first ink column
	// sits further right than the bottom row's.
	firstInkColumn := func(y int) int {
		for x := 0; x < slanted.Width; x++ {
			if slanted.Alpha[y*slanted.Stride+x] > 0 {
				return x
			}
		}
		return -1
	}
	if top, bottom := firstInkColumn(0), firstInkColumn(slanted.Height-1); top >= 0 && bottom >= 0 && top < bottom {
		t.Errorf("italic top ink column %d < bottom %d: mask sheared the wrong way", top, bottom)
	}

	// Layout path applies the same transform, so editable text measures
	// with the slanted mask.
	layout, err := italic.Layout("H")
	if err != nil {
		t.Fatalf("Layout: %v", err)
	}
	if layout.Bitmap.Width != slanted.Width {
		t.Errorf("layout bitmap width = %d, want %d", layout.Bitmap.Width, slanted.Width)
	}
}
