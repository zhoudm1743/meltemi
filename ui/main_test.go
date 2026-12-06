package ui

import (
	"strings"
	"testing"

	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
)

// findMain digs the Main surface out of a window root: the root itself
// without a menu bar, the second child of the menu root with one.
func findMain(t *testing.T, window *Window) *mainWidget {
	t.Helper()
	if main, ok := window.root.(*mainWidget); ok {
		return main
	}
	container, ok := window.root.(childContainer)
	if !ok {
		t.Fatalf("window root %T is neither Main nor a menu container", window.root)
	}
	children := container.childComponents()
	if len(children) != 2 {
		t.Fatalf("menu root has %d children, want bar and Main", len(children))
	}
	main, ok := children[1].(*mainWidget)
	if !ok {
		t.Fatalf("menu root second child = %T, want Main surface", children[1])
	}
	return main
}

func TestMainWrapsWindowContent(t *testing.T) {
	backend := newUITestBackend()
	a, factory := newUITestApp(backend, &uiTestLog{})
	if err := a.LoadStyles(writeStyleSheet(t, "Main { background: #102030; color: #405060; padding: 6px }")); err != nil {
		t.Fatalf("LoadStyles: %v", err)
	}
	label := Label("hi")
	window := a.Window("main").Size(320, 180).Content(label)
	done := runUIAsync(a)
	finished := false
	defer func() {
		if !finished {
			a.Quit()
			if err := waitUIReturn(t, done); err != nil {
				t.Errorf("Run: %v", err)
			}
		}
	}()
	showUI(t, window, backend, factory)
	syncStyleUI(t, a)

	main := findMain(t, window)
	if main.child != label {
		t.Errorf("Main child = %p, want the window content %p", main.child, label)
	}
	if meta := main.styleMeta(); meta.Type != "Main" || meta.ID != "" || meta.Class != "" {
		t.Errorf("Main meta = %+v, want bare Main type", meta)
	}
	// The Main rule resolved onto the surface itself.
	if got := main.resolved.Values["background"]; got != "#102030" {
		t.Errorf("Main background = %q, want #102030 from the stylesheet", got)
	}
	// color and font properties inherit from Main into the content tree.
	if got := label.resolved.Values["color"]; got != "#405060" {
		t.Errorf("label inherited color = %q, want #405060 from Main", got)
	}

	// Arrange gives the surface the full window and insets the content by
	// the styled padding.
	if main.bounds.Width != 320 || main.bounds.Height != 180 {
		t.Fatalf("Main bounds = %+v, want full 320x180 window", main.bounds)
	}
	if label.bounds.X != 6 || label.bounds.Y != 6 || label.bounds.Width != 320-12 || label.bounds.Height != 180-12 {
		t.Errorf("label bounds = %+v, want inset by Main padding 6", label.bounds)
	}

	// The surface paints its background box behind the child.
	background, err := internalstyle.ParseColor("#102030")
	if err != nil {
		t.Fatalf("ParseColor: %v", err)
	}
	painter := &stylePainter{}
	drawResolvedComponent(&drawContext{face: a.face, painter: painter}, main)
	if len(painter.ops) < 2 || (painter.ops[0].kind != "rounded" && painter.ops[0].kind != "rect") || painter.ops[0].color != renderColor(background) {
		t.Errorf("Main paint stream = %+v, want background box first", painter.ops)
	}
	finished = true
}

func TestMainWithMenuBarSitsBesideTheBar(t *testing.T) {
	backend := newUITestBackend()
	a, factory := newUITestApp(backend, &uiTestLog{})
	window := a.Window("menu").Size(320, 180).MenuBar(Menu("File", MenuItem("Open"))).Content(Label("body"))
	done := runUIAsync(a)
	finished := false
	defer func() {
		if !finished {
			a.Quit()
			if err := waitUIReturn(t, done); err != nil {
				t.Errorf("Run: %v", err)
			}
		}
	}()
	showUI(t, window, backend, factory)
	syncStyleUI(t, a)

	main := findMain(t, window)
	if _, ok := window.root.(*ColumnLayout); !ok {
		t.Fatalf("menu root = %T, want Column(MenuBar, Main)", window.root)
	}
	if meta := main.styleMeta(); meta.Type != "Main" {
		t.Errorf("Main meta type = %q, want Main", meta.Type)
	}
	// The bar takes the top strip; Main starts below it and fills the rest.
	if main.bounds.Y <= 0 || main.bounds.Height >= 180 {
		t.Errorf("Main bounds = %+v, want the area below the menu bar", main.bounds)
	}
	finished = true
}

func TestWindowIDAndClassNameTheMainSurface(t *testing.T) {
	backend := newUITestBackend()
	a, factory := newUITestApp(backend, &uiTestLog{})
	if err := a.LoadStyles(writeStyleSheet(t, "#login { background: #112233 }\n.screen { padding: 10px }")); err != nil {
		t.Fatalf("LoadStyles: %v", err)
	}
	label := Label("hi")
	window := a.Window("login").Size(320, 180).ID("login").Class("screen").Content(label)
	done := runUIAsync(a)
	finished := false
	defer func() {
		if !finished {
			a.Quit()
			if err := waitUIReturn(t, done); err != nil {
				t.Errorf("Run: %v", err)
			}
		}
	}()
	showUI(t, window, backend, factory)
	syncStyleUI(t, a)

	main := findMain(t, window)
	if meta := main.styleMeta(); meta.ID != "login" || meta.Class != "screen" {
		t.Errorf("Main meta = %+v, want ID login class screen", meta)
	}
	// ID beats class, so the ID rule's background wins while the class
	// padding still applies — per-property cascade across levels.
	if got := main.resolved.Values["background"]; got != "#112233" {
		t.Errorf("Main background = %q, want #112233", got)
	}
	if got := main.resolved.Values["padding"]; got != "10px" {
		t.Errorf("Main padding = %q, want 10px from .screen", got)
	}
	if label.bounds.X != 10 {
		t.Errorf("label bounds = %+v, want inset by .screen padding 10", label.bounds)
	}
	finished = true
}

func TestMainWithoutContentShowsEmpty(t *testing.T) {
	backend := newUITestBackend()
	a, factory := newUITestApp(backend, &uiTestLog{})
	window := a.Window("empty").Size(320, 180)
	done := runUIAsync(a)
	finished := false
	defer func() {
		if !finished {
			a.Quit()
			if err := waitUIReturn(t, done); err != nil {
				t.Errorf("Run: %v", err)
			}
		}
	}()
	showUI(t, window, backend, factory)
	syncStyleUI(t, a)

	main := findMain(t, window)
	if main.child != nil {
		t.Errorf("empty window Main child = %p, want nil", main.child)
	}
	// Drawing the empty surface paints nothing but must not panic.
	painter := &stylePainter{}
	drawResolvedComponent(&drawContext{face: a.face, painter: painter}, main)
	if len(painter.ops) != 0 {
		t.Errorf("empty Main painted %+v, want nothing", painter.ops)
	}
	finished = true
}

func TestMainParsesAsComponentType(t *testing.T) {
	sheet, err := internalstyle.Parse(strings.NewReader("Main { background: #ffffff }\nMain:hover { background: #eeeeee }"))
	if err != nil {
		t.Fatalf("Parse Main rules: %v", err)
	}
	if got := sheet.Rules[0].Selectors[0].Compounds[0].Simples[0].Name; got != "Main" {
		t.Errorf("selector name = %q, want Main", got)
	}
}
