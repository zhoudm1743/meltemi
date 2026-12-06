//go:build windows && !meltemi_text_cgo

package text

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/gofont/goregular"
)

func writeTestFont(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "goregular.ttf")
	if err := os.WriteFile(path, goregular.TTF, 0o644); err != nil {
		t.Fatalf("write font: %v", err)
	}
	return path
}

func TestWindowsFontBytesShared(t *testing.T) {
	path := writeTestFont(t)
	first, err := windowsReadFontFile(path)
	if err != nil {
		t.Fatalf("first read: %v", err)
	}
	second, err := windowsReadFontFile(path)
	if err != nil {
		t.Fatalf("second read: %v", err)
	}
	if len(first) == 0 || len(second) == 0 || &first[0] != &second[0] {
		t.Error("windowsReadFontFile returned a second copy instead of the cached bytes")
	}
}

func TestWindowsGoTextFaceCached(t *testing.T) {
	path := writeTestFont(t)
	ref := FontRef{Path: path}
	first := cachedWindowsSystemFace(ref)
	if first == nil {
		t.Fatal("cachedWindowsSystemFace returned nil")
	}
	second := cachedWindowsSystemFace(ref)
	if first != second {
		t.Error("cachedWindowsSystemFace parsed the same font twice")
	}
	if cachedSystemFace == nil {
		t.Error("the pure-Go engine did not install the shared face cache")
	}
}

func TestWindowsFallbackFaceSharedAcrossSizes(t *testing.T) {
	ref, err := lookupSystemFont('中')
	if err != nil || ref.Path == "" {
		t.Skip("no system CJK font installed")
	}
	small, err := NewFace(goregular.TTF, 14)
	if err != nil {
		t.Fatalf("NewFace(14): %v", err)
	}
	defer small.Close()
	large, err := NewFace(goregular.TTF, 24)
	if err != nil {
		t.Fatalf("NewFace(24): %v", err)
	}
	defer large.Close()
	if _, err := small.Layout("中"); err != nil {
		t.Fatalf("small Layout: %v", err)
	}
	if _, err := large.Layout("中"); err != nil {
		t.Fatalf("large Layout: %v", err)
	}
	smallShaper, ok := small.hb.(*goTextShaper)
	if !ok {
		t.Fatalf("small shaper = %T, want *goTextShaper", small.hb)
	}
	largeShaper, ok := large.hb.(*goTextShaper)
	if !ok {
		t.Fatalf("large shaper = %T, want *goTextShaper", large.hb)
	}
	smallFace := smallShaper.fallbacks[ref]
	largeFace := largeShaper.fallbacks[ref]
	if smallFace == nil || largeFace == nil {
		t.Fatalf("fallback faces = %p/%p", smallFace, largeFace)
	}
	if smallFace != largeFace {
		t.Error("two text sizes parsed the same CJK fallback face separately")
	}
	if cached := cachedWindowsSystemFace(ref); cached != smallFace {
		t.Error("fallback face is not the process-wide cached face")
	}
}

func TestWindowsGoTextCoverage(t *testing.T) {
	path := writeTestFont(t)
	if index := windowsGoTextCoveringFaceIndex(path, 'A'); index != 0 {
		t.Errorf("go-text coverage for A = %d, want 0", index)
	}
	if index := windowsGoTextCoveringFaceIndex(path, '中'); index != -1 {
		t.Errorf("go-text coverage for 中 = %d, want -1", index)
	}
}
