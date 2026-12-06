package ui

import (
	"testing"
	"time"

	"github.com/zhoudm1743/meltemi/internal/driver"
)

func TestMessageShowDrawAndStack(t *testing.T) {
	backend := newUITestBackend()
	a, factory := newUITestApp(backend, &uiTestLog{})
	if err := a.LoadStyles(writeStyleSheet(t, "Message { border-radius: 4px }")); err != nil {
		t.Fatalf("LoadStyles: %v", err)
	}
	window := a.Window("messages").Size(320, 180).Content(Label("body"))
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
	_, renderer := showUI(t, window, backend, factory)
	syncStyleUI(t, a)

	first := NewMessage("Saved").Kind(MessageSuccess).Duration(0)
	window.ShowMessage(first)
	settleUI(t, a, renderer)
	if len(window.messages) != 1 {
		t.Fatalf("messages = %d, want 1", len(window.messages))
	}
	if first.bounds.Y != messageMarginY {
		t.Errorf("first message y = %v, want %v", first.bounds.Y, messageMarginY)
	}
	if want := (320 - first.bounds.Width) / 2; first.bounds.X != want {
		t.Errorf("first message x = %v, want centered %v", first.bounds.X, want)
	}
	// The stylesheet rule resolved onto the message.
	if got, ok := first.resolved.Values["border-radius"]; !ok || got != "4px" {
		t.Errorf("message resolved = %v, want the stylesheet radius", first.resolved.Values)
	}

	painter := &stylePainter{}
	first.drawStyled(&drawContext{face: a.face, painter: painter}, first.resolved)
	if len(painter.ops) != 2 {
		t.Fatalf("message paint ops = %+v, want box and text", painter.ops)
	}
	if op := painter.ops[0]; op.radius != 4 || op.color != defaultTheme.messageSuccess {
		t.Errorf("message box = %+v, want success background with the resolved radius", op)
	}
	if op := painter.ops[1]; op.kind != "text" || op.text != "Saved" || op.color != defaultTheme.messageText {
		t.Errorf("message text = %+v", op)
	}

	// A second message stacks below the first.
	second := NewMessage("Warning").Kind(MessageWarning).Duration(0)
	window.ShowMessage(second)
	settleUI(t, a, renderer)
	if len(window.messages) != 2 {
		t.Fatalf("messages = %d, want 2", len(window.messages))
	}
	if want := first.bounds.Y + first.bounds.Height + messageGap; second.bounds.Y != want {
		t.Errorf("second message y = %v, want %v", second.bounds.Y, want)
	}
	finished = true
}

func TestMessageDismissPaths(t *testing.T) {
	backend := newUITestBackend()
	a, factory := newUITestApp(backend, &uiTestLog{})
	window := a.Window("messages").Size(320, 180).Content(Label("body"))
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

	closed := 0
	message := NewMessage("dismiss me").Duration(0).OnClose(func() { closed++ })
	window.ShowMessage(message)
	settleUI(t, a, renderer)
	if len(window.messages) != 1 {
		t.Fatalf("messages = %d, want 1", len(window.messages))
	}

	// Clicking the message dismisses it and never reaches the tree.
	center := driver.Point{
		X: message.bounds.X + message.bounds.Width/2,
		Y: message.bounds.Y + message.bounds.Height/2,
	}
	target.handler(driver.Event{Kind: driver.EventMouseButton, Button: driver.MouseButtonLeft, Action: driver.ActionPress, Position: center})
	settleUI(t, a, renderer)
	if len(window.messages) != 0 || !message.Closed() || closed != 1 {
		t.Errorf("click dismiss left messages=%d closed=%v callbacks=%d", len(window.messages), message.Closed(), closed)
	}

	// Close() posts and runs the callback once; a second Close is a no-op.
	message = NewMessage("manual").Duration(0)
	window.ShowMessage(message)
	settleUI(t, a, renderer)
	message.Close()
	settleUI(t, a, renderer)
	if !message.Closed() || len(window.messages) != 0 {
		t.Errorf("manual close left closed=%v messages=%d", message.Closed(), len(window.messages))
	}
	message.Close()
	settleUI(t, a, renderer)

	// Replacing the content tears live messages down.
	message = NewMessage("stale").Duration(0).OnClose(func() { closed++ })
	window.ShowMessage(message)
	settleUI(t, a, renderer)
	window.Content(Label("new body"))
	settleUI(t, a, renderer)
	if len(window.messages) != 0 || !message.Closed() || closed != 2 {
		t.Errorf("content replacement left messages=%d closed=%v callbacks=%d", len(window.messages), message.Closed(), closed)
	}
	finished = true
}

func TestMessageAutoDismiss(t *testing.T) {
	backend := newUITestBackend()
	a, factory := newUITestApp(backend, &uiTestLog{})
	window := a.Window("messages").Size(320, 180).Content(Label("body"))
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
	_, renderer := showUI(t, window, backend, factory)
	syncStyleUI(t, a)

	dismissed := make(chan struct{}, 1)
	message := NewMessage("brief").Duration(20 * time.Millisecond).OnClose(func() {
		select {
		case dismissed <- struct{}{}:
		default:
		}
	})
	window.ShowMessage(message)
	settleUI(t, a, renderer)

	select {
	case <-dismissed:
	case <-time.After(2 * time.Second):
		t.Fatal("message did not auto-dismiss within the deadline")
	}
	settleUI(t, a, renderer)
	if len(window.messages) != 0 {
		t.Errorf("messages after auto-dismiss = %d, want 0", len(window.messages))
	}

	// A zero duration stays until dismissed and the timer guard never
	// closes a recycled message: showing it again re-arms a fresh state.
	sticky := NewMessage("sticky").Duration(0)
	window.ShowMessage(sticky)
	settleUI(t, a, renderer)
	if len(window.messages) != 1 || sticky.Closed() {
		t.Errorf("sticky message state = %d/%v", len(window.messages), sticky.Closed())
	}
	sticky.Close()
	settleUI(t, a, renderer)
	window.ShowMessage(sticky)
	settleUI(t, a, renderer)
	if sticky.Closed() || len(window.messages) != 1 {
		t.Errorf("reshown message state = %d/%v", len(window.messages), sticky.Closed())
	}
	sticky.Close()
	settleUI(t, a, renderer)
	finished = true
}
