package ui

import (
	"time"

	"github.com/zhoudm1743/meltemi/internal/driver"
	"github.com/zhoudm1743/meltemi/internal/render"
)

// messageLayer is one live notification: the widget plus its auto-dismiss
// timer. Bounds are recomputed whenever the message stack or window size
// changes.
type messageLayer struct {
	widget *MessageWidget
	timer  *time.Timer
}

// ShowMessage queues a transient notification on the UI thread. Messages
// stack from the top center of the window, auto-dismiss after their
// duration, and can be dismissed early by clicking them or calling
// MessageWidget.Close. The window keeps the message until Content changes
// or the window hides, closes or is destroyed.
func (w *Window) ShowMessage(message *MessageWidget) *Window {
	if w == nil || message == nil {
		return w
	}
	w.app.noteErr(w.app.postResult(func() error {
		return w.showMessage(message)
	}))
	return w
}

func (w *Window) showMessage(message *MessageWidget) error {
	if w.app.stopping {
		return nil
	}
	if w.app.face != nil {
		if err := w.app.applyStyleTree(message, w.app.sheet, w.styleViewport()); err != nil {
			return err
		}
	} else {
		message.setResolved(unresolvedStyle())
	}
	message.closed = false
	message.window = w
	message.generation++
	generation := message.generation
	layer := &messageLayer{widget: message}
	w.messages = append(w.messages, layer)
	w.layoutMessages()
	if message.duration > 0 {
		layer.timer = time.AfterFunc(message.duration, func() {
			w.app.noteErr(w.app.postResult(func() error {
				if message.generation != generation {
					return nil
				}
				w.closeMessage(message)
				return nil
			}))
		})
	}
	return nil
}

// closeMessage removes the message from the stack, stops its timer and runs
// the close callback exactly once. The caller is responsible for the
// repaint; postResult does it for posted paths.
func (w *Window) closeMessage(message *MessageWidget) {
	for index, layer := range w.messages {
		if layer.widget != message {
			continue
		}
		if layer.timer != nil {
			layer.timer.Stop()
			layer.timer = nil
		}
		w.messages = append(w.messages[:index], w.messages[index+1:]...)
		message.closed = true
		message.window = nil
		w.layoutMessages()
		if message.onClose != nil {
			message.onClose()
		}
		return
	}
}

// clearMessages drops every live message, stopping its timer and running
// the close callback, for window teardown paths (content replacement,
// hide, close and finalization).
func (w *Window) clearMessages() {
	if len(w.messages) == 0 {
		return
	}
	layers := w.messages
	w.messages = nil
	for _, layer := range layers {
		if layer.timer != nil {
			layer.timer.Stop()
			layer.timer = nil
		}
		layer.widget.closed = true
		layer.widget.window = nil
		if layer.widget.onClose != nil {
			layer.widget.onClose()
		}
	}
}

// layoutMessages positions the stack from the top center: every message is
// measured under the current stylesheet and centered horizontally, with a
// small gap between neighbours.
func (w *Window) layoutMessages() {
	if len(w.messages) == 0 {
		return
	}
	viewport := w.styleViewport()
	width := viewport.Width
	if width <= 0 {
		width = 800
	}
	maxWidth := max(width-2*messageMarginX, 1)
	y := messageMarginY
	for _, layer := range w.messages {
		measured := layer.widget.measure(Constraints{Max: Size{Width: maxWidth, Height: viewport.Height}})
		layer.widget.bounds = render.Rect{
			X:      (width - measured.Width) / 2,
			Y:      y,
			Width:  measured.Width,
			Height: measured.Height,
		}
		y += measured.Height + messageGap
	}
}

// dismissMessageAt closes the topmost message containing p and reports
// whether one was dismissed; a click on a message never reaches the
// component tree.
func (w *Window) dismissMessageAt(p driver.Point) bool {
	for index := len(w.messages) - 1; index >= 0; index-- {
		if boundsContain(w.messages[index].widget.bounds, p) {
			w.closeMessage(w.messages[index].widget)
			return true
		}
	}
	return false
}

// drawMessages lays out and paints every live message above the overlays.
func (w *Window) layoutAndDrawMessages(ctx *drawContext) {
	for _, layer := range w.messages {
		layoutComponent(layer.widget, layer.widget.bounds)
	}
	for _, layer := range w.messages {
		drawResolvedComponent(ctx, layer.widget)
	}
}
