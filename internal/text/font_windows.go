//go:build windows

package text

import (
	"os"
	"sync"

	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
)

func init() {
	systemFontPath = windowsSystemFont
	// Reuse the bytes already loaded for coverage checks instead of reading
	// the same multi-megabyte TTC/OTF again through the resolver.
	readFontFile = windowsReadFontFile
}

// windowsReadFontFile returns the cached bytes for path, reading and caching
// them on first use. Coverage discovery and shaping therefore share one copy
// of a system font file instead of retaining one per font face.
func windowsReadFontFile(path string) ([]byte, error) {
	winFontMu.Lock()
	defer winFontMu.Unlock()
	if data, ok := winFontBytes[path]; ok && data != nil {
		return data, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	winFontBytes[path] = data
	return data, nil
}

// windowsFontCandidates is a short, ordered list of fonts shipped with
// Windows. The first file whose cmap covers a rune wins. This is the legacy
// engine's stand-in for fontconfig: it only resolves a path.
var windowsFontCandidates = []string{
	`C:\Windows\Fonts\msyh.ttc`,
	`C:\Windows\Fonts\msyhbd.ttc`,
	`C:\Windows\Fonts\simsun.ttc`,
	`C:\Windows\Fonts\msjh.ttc`,
	`C:\Windows\Fonts\segoeui.ttf`,
	`C:\Windows\Fonts\arial.ttf`,
	`C:\Windows\Fonts\seguiemj.ttf`,
}

var (
	winFontMu     sync.Mutex
	winFontByRune = map[rune]FontRef{}
	winFontBytes  = map[string][]byte{}
	winFontColl   = map[string]*opentype.Collection{}
	winFontBuf    sfnt.Buffer
)

// windowsCoveringFace resolves coverage for one candidate file. The default
// uses the x/image collection (the cgo/legacy engine); the pure-Go engine
// installs a go-text implementation that shares the parsed faces with
// shaping instead of parsing the same TTC twice.
var windowsCoveringFace = windowsCollectionCoveringFaceIndex

// windowsSystemFont returns the first candidate font that covers r, including
// the collection member index so the complex-text engine opens the same face
// that coverage discovery matched. A zero FontRef means no candidate covers r.
func windowsSystemFont(r rune) (FontRef, error) {
	winFontMu.Lock()
	if ref, ok := winFontByRune[r]; ok {
		winFontMu.Unlock()
		return ref, nil
	}
	winFontMu.Unlock()
	var found FontRef
	for _, path := range windowsFontCandidates {
		if index := windowsCoveringFace(path, r); index >= 0 {
			found = FontRef{Path: path, FaceIndex: index}
			break
		}
	}
	winFontMu.Lock()
	winFontByRune[r] = found
	winFontMu.Unlock()
	return found, nil
}

// windowsCollectionCoveringFaceIndex returns the index of the collection
// member that covers r using golang.org/x/image parsing. It is the fallback
// for builds that do not install the shared go-text cache.
func windowsCollectionCoveringFaceIndex(path string, r rune) int {
	winFontMu.Lock()
	defer winFontMu.Unlock()
	collection, err := windowsCollection(path)
	if err != nil || collection == nil {
		return -1
	}
	for i := 0; i < collection.NumFonts(); i++ {
		face, err := collection.Font(i)
		if err != nil || face == nil {
			continue
		}
		index, err := face.GlyphIndex(&winFontBuf, r)
		if err == nil && index != 0 {
			return i
		}
	}
	return -1
}

func windowsCollection(path string) (*opentype.Collection, error) {
	if collection, ok := winFontColl[path]; ok {
		return collection, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		winFontColl[path] = nil
		return nil, err
	}
	collection, err := opentype.ParseCollection(data)
	if err != nil {
		winFontColl[path] = nil
		return nil, err
	}
	winFontBytes[path] = data
	winFontColl[path] = collection
	return collection, nil
}

func fontCoveringRune(path string, data []byte, r rune) (*opentype.Font, error) {
	winFontMu.Lock()
	defer winFontMu.Unlock()
	if _, ok := winFontBytes[path]; !ok {
		winFontBytes[path] = data
	}
	collection, ok := winFontColl[path]
	if !ok || collection == nil {
		parsed, err := opentype.ParseCollection(winFontBytes[path])
		if err != nil {
			return nil, err
		}
		winFontColl[path] = parsed
		collection = parsed
	}
	for i := 0; i < collection.NumFonts(); i++ {
		face, err := collection.Font(i)
		if err != nil || face == nil {
			continue
		}
		index, err := face.GlyphIndex(&winFontBuf, r)
		if err == nil && index != 0 {
			return face, nil
		}
	}
	return nil, nil
}
