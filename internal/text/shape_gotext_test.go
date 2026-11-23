//go:build !meltemi_text_cgo

package text

import (
	"bytes"
	"image"
	"math"
	"testing"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"golang.org/x/image/font/gofont/goregular"
)

// TestGoTextOutlineRectUsesOnlyEffectivePoints pins the pure-Go engine's
// ink-rect contract: go-text outline segments carry up to three argument
// slots and only the leading ones are meaningful — the remaining slots stay
// at the zero value. The recorded ink rect must bound the effective outline;
// counting the unused (0,0) slots drags every glyph's rect down to the
// baseline, which makes zero-advance combining marks overlap their base's
// ink (see TestDrawingGeometryInvariants). The outline below floats entirely
// above the font-unit origin, so its rect must not reach y=0.
func TestGoTextOutlineRectUsesOnlyEffectivePoints(t *testing.T) {
	parsed, err := font.ParseTTF(bytes.NewReader(goregular.TTF))
	if err != nil {
		t.Fatalf("font.ParseTTF(goregular): %v", err)
	}

	const physical = 20.0
	const xRatio = 1.0
	scaleY := physical / float64(parsed.Upem())
	scaleX := scaleY * xRatio

	segments := []ot.Segment{
		// Unused trailing slots stay zero, exactly as go-text produces them.
		{Op: ot.SegmentOpMoveTo, Args: [3]ot.SegmentPoint{{X: -100, Y: 800}}},
		{Op: ot.SegmentOpLineTo, Args: [3]ot.SegmentPoint{{X: 100, Y: 800}}},
		{Op: ot.SegmentOpLineTo, Args: [3]ot.SegmentPoint{{X: 0, Y: 1000}}},
		{Op: ot.SegmentOpQuadTo, Args: [3]ot.SegmentPoint{{X: -50, Y: 1200}, {X: -100, Y: 1000}}},
	}
	g := &goTextGlyph{
		face:       parsed,
		outline:    font.GlyphOutline{Segments: segments},
		hasOutline: true,
	}
	rect, ok := goTextOutlineRect(g, physical, xRatio)
	if !ok {
		t.Fatal("goTextOutlineRect: ok = false, want true")
	}
	want := image.Rect(
		int(math.Floor(-100*scaleX)),
		int(math.Floor(-1200*scaleY)),
		int(math.Ceil(100*scaleX)),
		int(math.Ceil(-800*scaleY)),
	)
	if rect != want {
		t.Errorf("goTextOutlineRect = %v, want %v (unused zero arg slots must not contribute)", rect, want)
	}
}
