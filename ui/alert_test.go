package ui

import (
	"testing"
	"time"

	"github.com/zhoudm1743/meltemi/internal/driver"
)

func findDialogButton(t *testing.T, modal *ModalWidget, text string) *ButtonWidget {
	t.Helper()
	var found *ButtonWidget
	modal.walk(func(c component) {
		if button, ok := c.(*ButtonWidget); ok && button.Text() == text && found == nil {
			found = button
		}
	})
	if found == nil {
		t.Fatalf("dialog has no %q button", text)
	}
	return found
}

func runDialogEvent(t *testing.T, a *App, renderer *uiTestRenderer, fn func()) {
	t.Helper()
	if err := a.Post(fn); err != nil {
		t.Fatalf("Post dialog event: %v", err)
	}
	settleUI(t, a, renderer)
}

func clickWidget(t *testing.T, a *App, renderer *uiTestRenderer, target *uiTestTarget, widget boundsReporter) {
	t.Helper()
	runDialogEvent(t, a, renderer, func() {
		bounds := widget.arrangedBounds()
		point := driver.Point{X: bounds.X + bounds.Width/2, Y: bounds.Y + bounds.Height/2}
		target.handler(driver.Event{Kind: driver.EventMouseButton, Button: driver.MouseButtonLeft, Action: driver.ActionPress, Position: point})
		target.handler(driver.Event{Kind: driver.EventMouseButton, Button: driver.MouseButtonLeft, Action: driver.ActionRelease, Position: point})
	})
}

func TestAlertDialog(t *testing.T) {
	backend := newUITestBackend()
	a, factory := newUITestApp(backend, &uiTestLog{})
	window := a.Window("dialogs").Size(420, 260).Content(Label("body"))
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
	target, renderer := showUI(t, window, backend, factory)
	syncStyleUI(t, a)

	alert := Alert("Notice", "Profile saved.")
	if err := window.ShowModal(alert); err != nil {
		t.Fatalf("ShowModal: %v", err)
	}
	settleUI(t, a, renderer)
	if !alert.shown() || len(window.overlays) != 1 {
		t.Fatalf("alert state: shown=%v overlays=%d", alert.shown(), len(window.overlays))
	}
	// The helper content carries the documented CSS classes.
	titleFound, messageFound := false, false
	alert.walk(func(c component) {
		if label, ok := c.(*LabelWidget); ok {
			switch label.class {
			case dialogTitleClass:
				titleFound = label.Text() == "Notice"
			case dialogMsgClass:
				messageFound = label.Text() == "Profile saved."
			}
		}
	})
	if !titleFound || !messageFound {
		t.Errorf("alert classes: title=%v message=%v", titleFound, messageFound)
	}

	okButton := findDialogButton(t, alert, "OK")
	if okButton.class != dialogOKClass {
		t.Errorf("OK button class = %q, want %q", okButton.class, dialogOKClass)
	}
	clickWidget(t, a, renderer, target, okButton)
	settleUI(t, a, renderer)
	if alert.shown() || len(window.overlays) != 0 {
		t.Errorf("alert still open after OK: shown=%v overlays=%d", alert.shown(), len(window.overlays))
	}

	// Escape closes an alert too.
	alert = Alert("Again", "Escape me.")
	if err := window.ShowModal(alert); err != nil {
		t.Fatalf("ShowModal: %v", err)
	}
	settleUI(t, a, renderer)
	runDialogEvent(t, a, renderer, func() {
		target.handler(driver.Event{Kind: driver.EventKey, Key: driver.KeyEscape, Action: driver.ActionPress})
	})
	if alert.shown() {
		t.Error("Escape did not close the alert")
	}
	finished = true
}

func TestConfirmDialogResults(t *testing.T) {
	backend := newUITestBackend()
	a, factory := newUITestApp(backend, &uiTestLog{})
	window := a.Window("dialogs").Size(420, 260).Content(Label("body"))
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
	target, renderer := showUI(t, window, backend, factory)
	syncStyleUI(t, a)

	results := make(chan bool, 4)
	confirm := Confirm("Delete file?", "This cannot be undone.", func(ok bool) { results <- ok })
	if err := window.ShowModal(confirm); err != nil {
		t.Fatalf("ShowModal: %v", err)
	}
	settleUI(t, a, renderer)

	okButton := findDialogButton(t, confirm, "OK")
	clickWidget(t, a, renderer, target, okButton)
	settleUI(t, a, renderer)
	select {
	case got := <-results:
		if !got {
			t.Error("OK reported cancelled")
		}
	case <-time.After(time.Second):
		t.Fatal("OK did not report a result")
	}
	if confirm.shown() {
		t.Error("confirm still open after OK")
	}

	// Cancel reports false.
	confirm = Confirm("Delete file?", "Again?", func(ok bool) { results <- ok })
	if err := window.ShowModal(confirm); err != nil {
		t.Fatalf("ShowModal: %v", err)
	}
	settleUI(t, a, renderer)
	cancelButton := findDialogButton(t, confirm, "Cancel")
	if cancelButton.class != dialogCancelClass {
		t.Errorf("Cancel button class = %q", cancelButton.class)
	}
	clickWidget(t, a, renderer, target, cancelButton)
	settleUI(t, a, renderer)
	select {
	case got := <-results:
		if got {
			t.Error("Cancel reported confirmed")
		}
	case <-time.After(time.Second):
		t.Fatal("Cancel did not report a result")
	}

	// Escape reports false exactly once.
	confirm = Confirm("Continue?", "Escape cancels.", func(ok bool) { results <- ok })
	if err := window.ShowModal(confirm); err != nil {
		t.Fatalf("ShowModal: %v", err)
	}
	settleUI(t, a, renderer)
	runDialogEvent(t, a, renderer, func() {
		target.handler(driver.Event{Kind: driver.EventKey, Key: driver.KeyEscape, Action: driver.ActionPress})
	})
	select {
	case got := <-results:
		if got {
			t.Error("Escape reported confirmed")
		}
	case <-time.After(time.Second):
		t.Fatal("Escape did not report a result")
	}

	// Content replacement tears the modal down and reports false once.
	confirm = Confirm("Teardown", "", func(ok bool) { results <- ok })
	if err := window.ShowModal(confirm); err != nil {
		t.Fatalf("ShowModal: %v", err)
	}
	settleUI(t, a, renderer)
	window.Content(Label("new body"))
	settleUI(t, a, renderer)
	select {
	case got := <-results:
		if got {
			t.Error("teardown reported confirmed")
		}
	case <-time.After(time.Second):
		t.Fatal("teardown did not report a result")
	}
	select {
	case extra := <-results:
		t.Errorf("unexpected extra result %v", extra)
	case <-time.After(50 * time.Millisecond):
	}
	finished = true
}
