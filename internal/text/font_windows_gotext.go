//go:build windows && !meltemi_text_cgo

package text

import (
	"bytes"
	"sync"

	"github.com/go-text/typesetting/font"
)

// The pure-Go engine parses each Windows font collection once and shares both
// coverage checks and shaping faces. Before this cache, coverage used
// x/image's collection parser and every text face parsed the same TTC again;
// a CJK UI could retain several copies of Microsoft YaHei's tables.
var (
	winFaceMu         sync.Mutex
	winGoTextFaces    = map[string][]*font.Face{}
	winGoTextRefFaces = map[FontRef]*font.Face{}
)

func init() {
	cachedSystemFace = cachedWindowsSystemFace
	windowsCoveringFace = windowsGoTextCoveringFaceIndex
}

func cachedWindowsSystemFace(ref FontRef) *font.Face {
	if ref.Path == "" {
		return nil
	}
	winFaceMu.Lock()
	defer winFaceMu.Unlock()
	if face, ok := winGoTextRefFaces[ref]; ok {
		return face
	}
	faces := windowsGoTextCollection(ref.Path)
	if ref.FaceIndex < 0 || ref.FaceIndex >= len(faces) {
		return nil
	}
	face := faces[ref.FaceIndex]
	winGoTextRefFaces[ref] = face
	return face
}

func windowsGoTextCoveringFaceIndex(path string, r rune) int {
	winFaceMu.Lock()
	defer winFaceMu.Unlock()
	faces := windowsGoTextCollection(path)
	for index, face := range faces {
		if _, ok := face.NominalGlyph(r); ok {
			return index
		}
	}
	return -1
}

// windowsGoTextCollection parses one file at most once for the process. The
// caller must hold winFaceMu.
func windowsGoTextCollection(path string) []*font.Face {
	if faces, ok := winGoTextFaces[path]; ok {
		return faces
	}
	data, err := windowsReadFontFile(path)
	if err != nil {
		winGoTextFaces[path] = nil
		return nil
	}
	var faces []*font.Face
	if face, err := font.ParseTTF(bytes.NewReader(data)); err == nil {
		faces = []*font.Face{face}
	} else if parsed, err := font.ParseTTC(bytes.NewReader(data)); err == nil {
		faces = parsed
	}
	winGoTextFaces[path] = faces
	return faces
}
