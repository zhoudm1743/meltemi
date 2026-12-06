package ui

import (
	"time"

	"github.com/zhoudm1743/meltemi/internal/driver"
	"github.com/zhoudm1743/meltemi/internal/render"
	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
	"github.com/zhoudm1743/meltemi/internal/text"
)

const (
	// messageMarginX is the minimum horizontal clearance to the window edge.
	messageMarginX = 16.0
	// messageMarginY is the top clearance of the first message.
	messageMarginY = 16.0
	// messageGap separates stacked messages.
	messageGap = 8.0
	// messagePaddingX and messagePaddingY are the default text insets.
	messagePaddingX = 14.0
	messagePaddingY = 8.0
	// messageRadius is the default corner radius.
	messageRadius = 6.0
	// messageDefaultDuration is the auto-dismiss delay.
	messageDefaultDuration = 3 * time.Second
)

// MessageKind selects the severity palette of a message.
type MessageKind uint8

const (
	// MessageInfo is the neutral notification.
	MessageInfo MessageKind = iota
	// MessageSuccess confirms a completed operation.
	MessageSuccess
	// MessageWarning flags a recoverable problem.
	MessageWarning
	// MessageError reports a failure.
	MessageError
)

// MessageWidget is a transient notification shown in a window's overlay
// area, stacked from the top center. It auto-dismisses after Duration and
// can be dismissed early by clicking it or calling Close. Messages are not
// part of the component tree: build one with NewMessage, show it with
// Window.ShowMessage. The stylesheet type selector is Message.
type MessageWidget struct {
	textBlock

	kind     MessageKind
	duration time.Duration
	onClose  func()

	// window and generation are bound by ShowMessage; the generation
	// guards the auto-dismiss timer so a recycled message cannot be
	// closed twice or by a stale timer.
	window     *Window
	generation int
	closed     bool

	resolved internalstyle.Resolved
	bounds   render.Rect
}

// NewMessage creates an info message with the default three-second
// duration. Chain Kind, Duration and OnClose before showing it.
func NewMessage(text string) *MessageWidget {
	return &MessageWidget{textBlock: textBlock{text: text}, duration: messageDefaultDuration}
}

// Kind selects the severity palette and returns the message.
func (m *MessageWidget) Kind(kind MessageKind) *MessageWidget {
	m.kind = kind
	return m
}

// Duration sets the auto-dismiss delay; zero or negative keeps the message
// shown until it is clicked or closed. It returns the message.
func (m *MessageWidget) Duration(duration time.Duration) *MessageWidget {
	m.duration = duration
	return m
}

// OnClose installs the callback that runs once when the message leaves the
// screen for any reason. It returns the message.
func (m *MessageWidget) OnClose(fn func()) *MessageWidget {
	m.onClose = fn
	return m
}

// Text returns the message text.
func (m *MessageWidget) Text() string { return m.text }

// SetText replaces the message text; the next frame re-measures it. It must
// run on the UI thread, like every component mutation.
func (m *MessageWidget) SetText(value string) {
	m.setText(value)
}

// Closed reports whether the message has been dismissed.
func (m *MessageWidget) Closed() bool { return m.closed }

// Close dismisses the message early. It is safe from any goroutine and a
// no-op once the message is gone.
func (m *MessageWidget) Close() {
	if m == nil || m.closed {
		return
	}
	window := m.window
	if window == nil {
		return
	}
	window.app.noteErr(window.app.postResult(func() error {
		window.closeMessage(m)
		return nil
	}))
}

func (m *MessageWidget) styleMeta() internalstyle.Meta {
	return internalstyle.Meta{Type: "Message"}
}

func (m *MessageWidget) setResolved(resolved internalstyle.Resolved) {
	m.resolved = resolved
}

func (m *MessageWidget) measure(constraints Constraints) Size {
	return m.measureStyled(constraints, m.resolved)
}

func (m *MessageWidget) arrange(bounds render.Rect) {
	m.bounds = bounds
}

func (m *MessageWidget) draw(ctx *drawContext) {
	m.drawStyled(ctx, m.resolved)
}

// handleEvent consumes nothing: the window dismisses a clicked message
// before event routing, so the widget itself is passive.
func (m *MessageWidget) handleEvent(driver.Event) (bool, bool) { return false, false }

func (m *MessageWidget) walk(visit func(component)) { visit(m) }

func (m *MessageWidget) isUIComponent() {}

func (m *MessageWidget) arrangedBounds() render.Rect { return m.bounds }

// setFace installs the app-owned face through the text block.
func (m *MessageWidget) setFace(face *text.Face) { m.textBlock.setFace(face) }

// messageComponentStyle resolves the message box: the severity palette (a
// stylesheet background/color overrides it), the default insets and a
// corner radius, with the natural size driven by the text.
func messageComponentStyle(message *MessageWidget, resolved internalstyle.Resolved) componentStyle {
	s := defaultComponentStyle()
	switch message.kind {
	case MessageSuccess:
		s.background = defaultTheme.messageSuccess
	case MessageWarning:
		s.background = defaultTheme.messageWarning
	case MessageError:
		s.background = defaultTheme.messageError
	default:
		s.background = defaultTheme.messageInfo
	}
	s.text = defaultTheme.messageText
	s.padding = edgePadding{top: messagePaddingY, right: messagePaddingX, bottom: messagePaddingY, left: messagePaddingX}
	s.borderRadius = messageRadius
	bitmap := message.rasterize()
	s.width = float64(bitmap.Width) + s.padding.horizontal()
	s.height = float64(bitmap.Height) + s.padding.vertical()
	s = s.merge(resolved)
	if _, ok := styleDimension(resolved.Values, "width"); !ok {
		s.width = float64(bitmap.Width) + s.padding.horizontal()
	}
	if _, ok := styleDimension(resolved.Values, "height"); !ok {
		s.height = float64(bitmap.Height) + s.padding.vertical()
	}
	return s
}

func (m *MessageWidget) measureStyled(constraints Constraints, resolved internalstyle.Resolved) Size {
	s := messageComponentStyle(m, resolved)
	return clampSize(s.clampedSize(), constraints)
}

// drawStyled paints the rounded notification box with its centered text.
func (m *MessageWidget) drawStyled(ctx *drawContext, resolved internalstyle.Resolved) {
	style := messageComponentStyle(m, resolved)
	drawComponentBox(ctx, m.bounds, style)
	bitmap := m.rasterize()
	if bitmap.Width == 0 && bitmap.Height == 0 {
		return
	}
	content := styleContentRect(m.bounds, style)
	at := driver.Point{
		X: textX(content, float64(bitmap.Width), style.textAlign),
		Y: content.Y + (content.Height-float64(bitmap.Height))/2,
	}
	ctx.DrawText(m.text, at, style.text, m.face)
}
