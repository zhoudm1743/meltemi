package ui

import (
	"testing"

	"github.com/zhoudm1743/meltemi/internal/driver"
)

func TestWindowCursorFollowsStylesheet(t *testing.T) {
	backend := newUITestBackend()
	a, factory := newUITestApp(backend, &uiTestLog{})
	if err := a.LoadStyles(writeStyleSheet(t, "Button { cursor: pointer }\nLabel { cursor: text }")); err != nil {
		t.Fatalf("LoadStyles: %v", err)
	}
	button := Button("Go")
	label := Label("hint")
	window := a.Window("cursor").Size(320, 180).Content(Column(button, label).Gap(4))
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
	target, _ := showUI(t, window, backend, factory)
	syncStyleUI(t, a)

	move := func(p driver.Point) {
		t.Helper()
		target.handler(driver.Event{Kind: driver.EventMouseMove, Position: p})
	}
	cursorShape := func() driver.CursorShape {
		t.Helper()
		shape, ok := target.Cursor()
		if !ok {
			t.Fatal("window never received SetCursor")
		}
		return shape
	}

	// Hovering the button takes its pointer shape; the label under the
	// same move-broadcasting router reports the text shape.
	move(driver.Point{X: button.bounds.X + button.bounds.Width/2, Y: button.bounds.Y + button.bounds.Height/2})
	if got := cursorShape(); got != driver.CursorPointer {
		t.Errorf("cursor over Button = %v, want pointer", got)
	}
	move(driver.Point{X: label.bounds.X + label.bounds.Width/2, Y: label.bounds.Y + label.bounds.Height/2})
	if got := cursorShape(); got != driver.CursorText {
		t.Errorf("cursor over Label = %v, want text", got)
	}

	// Leaving the window resets to the platform arrow.
	target.handler(driver.Event{Kind: driver.EventCursorLeave})
	if got := cursorShape(); got != driver.CursorDefault {
		t.Errorf("cursor after leave = %v, want default", got)
	}

	// A point outside every styled declaration (a column gap) falls back
	// to the container's inherited cursor — none, so the arrow.
	move(driver.Point{X: 1, Y: 179})
	if got := cursorShape(); got != driver.CursorDefault {
		t.Errorf("cursor in the column gap = %v, want default", got)
	}
	finished = true
}

func TestWindowCursorInheritsFromSurface(t *testing.T) {
	backend := newUITestBackend()
	a, factory := newUITestApp(backend, &uiTestLog{})
	if err := a.LoadStyles(writeStyleSheet(t, "Main { cursor: crosshair }")); err != nil {
		t.Fatalf("LoadStyles: %v", err)
	}
	label := Label("body")
	window := a.Window("cursor").Size(320, 180).Content(label)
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
	target, _ := showUI(t, window, backend, factory)
	syncStyleUI(t, a)

	// cursor inherits from Main through the tree, so a plain label reports
	// the surface's shape.
	target.handler(driver.Event{Kind: driver.EventMouseMove, Position: driver.Point{
		X: label.bounds.X + 1, Y: label.bounds.Y + 1,
	}})
	shape, ok := target.Cursor()
	if !ok || shape != driver.CursorCrosshair {
		t.Errorf("cursor under an inherited Main shape = %v (set=%v), want crosshair", shape, ok)
	}
	finished = true
}
