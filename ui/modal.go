package ui

import (
	"errors"
	"sync/atomic"

	"github.com/zhoudm1743/meltemi/internal/driver"
	"github.com/zhoudm1743/meltemi/internal/render"
	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
)

// modalContentMargin is the minimum free space the modal keeps around its
// centered content, so the backdrop always frames the dialog.
const modalContentMargin = 24.0

// Modal lifecycle states, guarded by ModalWidget.state so ShowModal and
// Close are safe from any goroutine while every UI-thread field stays
// UI-thread confined.
const (
	modalIdle         int32 = iota // never shown, or fully closed
	modalPending                   // ShowModal accepted, the queued show has not run
	modalShown                     // the overlay is open
	modalClosePending              // Close arrived while pending: cancel the queued show
	modalClosing                   // Close accepted: the queued hide has not run
)

// Test seam stages for modalShowTestHook: the UI thread calls the hook at
// the two windows where a concurrent Close can interleave with a queued
// show — before the viewport check (the failure window) and after the
// overlay push (the publication window).
const (
	modalHookBeforeViewport int32 = 1
	modalHookAfterPush      int32 = 2
)

// modalShowTestHook is a deterministic interleave seam for tests; it runs on
// the UI thread inside showModal. It is never set in production.
var modalShowTestHook func(m *ModalWidget, stage int32)

// ModalWidget is a modal dialog shown as a full-window overlay: a dim
// backdrop covers the whole window, the content is centered on top of it and
// every event is routed to the modal layer, so the underlying tree can
// neither be clicked nor typed into. Escape or an explicit Close dismisses
// the topmost modal; window teardown dismisses all of them, and a logical
// window resize re-anchors the overlay to the new viewport. The constructor
// is Modal, mirroring the Column/ColumnLayout split.
type ModalWidget struct {
	content  component
	bounds   render.Rect
	id       string
	class    string
	resolved internalstyle.Resolved

	contentSize Size
	contentRect render.Rect

	state         atomic.Int32
	window        atomic.Pointer[Window]
	layer         *overlay
	previousFocus component
	onClose       func()
}

// Modal creates a modal overlay holding content. A nil content is treated as
// an empty spacer, so building a modal from optional content never panics.
func Modal(content Component) *ModalWidget {
	if content == nil {
		content = Spacer()
	}
	return &ModalWidget{content: asComponent(content)}
}

// ID sets the stylesheet ID selector metadata and returns the modal.
func (m *ModalWidget) ID(value string) *ModalWidget {
	m.id = value
	return m
}

// Class sets the stylesheet class selector metadata and returns the modal.
func (m *ModalWidget) Class(value string) *ModalWidget {
	m.class = value
	return m
}

func (m *ModalWidget) styleMeta() internalstyle.Meta {
	return internalstyle.Meta{Type: "Modal", ID: m.id, Class: m.class}
}

func (m *ModalWidget) setResolved(resolved internalstyle.Resolved) {
	m.resolved = resolved
}

// OnClose installs the handler that runs exactly once per accepted ShowModal
// when the modal goes away — explicit Close, Escape, window teardown, or a
// Close that cancelled the show before it ran. A nil handler makes the modal
// quiet. The handler runs on the UI thread and may safely call Close again
// or show another modal.
func (m *ModalWidget) OnClose(fn func()) *ModalWidget {
	m.onClose = fn
	return m
}

// shown reports whether the modal overlay is currently open. It is safe to
// call from any goroutine.
func (m *ModalWidget) shown() bool {
	return m.state.Load() == modalShown
}

// ShowModal queues showing the modal on the UI thread: the modal becomes a
// full-window overlay above everything already open, the keyboard focus
// moves into its content and the previously focused component gets the focus
// back when the modal closes. It reports argument errors synchronously and
// queueing errors through the return value; a failure to actually open (for
// example a zero-size window) is reported through App.Run like every other
// window operation error. Showing the same modal twice at any moment — even
// from several goroutines — is an error for every caller but one.
func (w *Window) ShowModal(m *ModalWidget) error {
	if w == nil || m == nil {
		return errors.New("ui: show modal: nil modal or window")
	}
	if !m.state.CompareAndSwap(modalIdle, modalPending) {
		return errors.New("ui: show modal: modal is already shown")
	}
	if err := w.app.postResult(func() error { return w.showModal(m) }); err != nil {
		m.state.Store(modalIdle)
		return err
	}
	return nil
}

// showModal pushes the modal as a full-window overlay. The overlay stack
// owns the dismiss callback, so it runs exactly once for Escape, explicit
// Close and teardown alike.
func (w *Window) showModal(m *ModalWidget) error {
	if w.app.stopping || w.destroyed {
		// The show can never complete; a pending Close still honors OnClose.
		m.settleShowFailure()
		return nil
	}
	if m.state.CompareAndSwap(modalClosePending, modalIdle) {
		// Close won the race before the queued show ran: cancel the show,
		// but keep the exactly-once OnClose contract.
		m.fireOnClose()
		return nil
	}
	if modalShowTestHook != nil {
		modalShowTestHook(m, modalHookBeforeViewport)
	}
	viewport, ok := w.modalViewport()
	if !ok {
		m.settleShowFailure()
		return errors.New("ui: show modal: window has no usable viewport")
	}
	var previous component
	if w.router != nil {
		previous = w.router.focus
	}
	layer := w.pushOverlay(m, render.Rect{Width: viewport.Width, Height: viewport.Height}, m.dismissed, nil)
	if layer == nil {
		m.settleShowFailure()
		return errors.New("ui: show modal: window is being torn down")
	}
	// A modal is laid out against the whole viewport, so a window resize
	// re-lays it out instead of dismissing it.
	layer.fullWindow = true
	m.window.Store(w)
	m.layer = layer
	m.previousFocus = previous
	if modalShowTestHook != nil {
		modalShowTestHook(m, modalHookAfterPush)
	}
	if m.state.CompareAndSwap(modalPending, modalShown) {
		w.focusModalContent(m)
		return nil
	}
	// A Close arrived during publication: undo the push. The overlay removal
	// runs dismissed, which settles the close and fires OnClose exactly once.
	m.state.CompareAndSwap(modalClosePending, modalClosing)
	w.hidePopup(m)
	return nil
}

// settleShowFailure restores the idle state when a queued show cannot
// complete. A Close that arrived while the show was pending still fires
// OnClose exactly once; a plain failure leaves the modal quietly closed.
func (m *ModalWidget) settleShowFailure() {
	if m.state.CompareAndSwap(modalClosePending, modalIdle) {
		m.fireOnClose()
		return
	}
	m.state.CompareAndSwap(modalPending, modalIdle)
}

// modalViewport resolves the rect the modal covers: the live native size,
// the arranged root bounds of a not-yet-shown window, or the configured
// logical size. It reports false when none of them is usable.
func (w *Window) modalViewport() (Size, bool) {
	if w.target != nil {
		size := w.target.Size()
		if size.Width > 0 && size.Height > 0 {
			return Size{Width: float64(size.Width), Height: float64(size.Height)}, true
		}
	}
	if reporter, ok := w.root.(boundsReporter); ok {
		bounds := reporter.arrangedBounds()
		if bounds.Width > 0 && bounds.Height > 0 {
			return Size{Width: bounds.Width, Height: bounds.Height}, true
		}
	}
	if w.config.Size.Width > 0 && w.config.Size.Height > 0 {
		return Size{Width: float64(w.config.Size.Width), Height: float64(w.config.Size.Height)}, true
	}
	return Size{}, false
}

// focusModalContent moves the keyboard focus to the first focusable
// component of the modal content, so keystrokes reach the dialog instead of
// whatever held the focus underneath.
func (w *Window) focusModalContent(m *ModalWidget) {
	if w.router == nil {
		return
	}
	var first focusableComponent
	m.content.walk(func(c component) {
		if first != nil {
			return
		}
		if f, ok := c.(focusableComponent); ok && f.focusable() {
			first = f
		}
	})
	if first != nil {
		w.router.setFocus(first)
	}
}

// Close queues dismissing the modal. It is idempotent and safe to call from
// any goroutine, including immediately after ShowModal before the queued
// show runs: that cancels the show, nothing opens, and OnClose still fires
// exactly once. Calls after the first are no-ops.
func (m *ModalWidget) Close() {
	if m == nil {
		return
	}
	for {
		switch m.state.Load() {
		case modalIdle:
			return
		case modalPending:
			if m.state.CompareAndSwap(modalPending, modalClosePending) {
				return
			}
		case modalShown:
			if m.state.CompareAndSwap(modalShown, modalClosing) {
				window := m.window.Load()
				if window == nil {
					m.state.Store(modalIdle)
					return
				}
				window.app.noteErr(window.app.postResult(func() error {
					window.hideModal(m)
					return nil
				}))
				return
			}
		default: // modalClosePending, modalClosing: a close is already in flight
			return
		}
	}
}

// hideModal dismisses the modal overlay while it is on the stack. If the
// teardown already removed the overlay, dismissed already ran and this is a
// no-op.
func (w *Window) hideModal(m *ModalWidget) {
	if m == nil || m.state.Load() != modalClosing {
		return
	}
	w.hidePopup(m)
}

// dismissed is the overlay dismiss callback the window runs exactly once for
// every close path. It clears the live state before running the user handler
// so a reentrant Close or ShowModal observes the fully committed new state.
func (m *ModalWidget) dismissed() {
	m.layer = nil
	closed := false
	for _, from := range []int32{modalShown, modalClosing} {
		if m.state.CompareAndSwap(from, modalIdle) {
			closed = true
			break
		}
	}
	if closed {
		m.fireOnClose()
	}
	if window := m.window.Load(); window != nil {
		window.focusPopupOwner(m.previousFocus)
	}
}

// fireOnClose runs the close handler; it only ever runs on the UI thread and
// at most once per accepted ShowModal, no matter which path closed it.
func (m *ModalWidget) fireOnClose() {
	if m.onClose != nil {
		m.onClose()
	}
}

// measure sizes the modal to fill the overlay bounds it is laid out with and
// measures the content inside a margin, so an oversized dialog clamps into
// the window instead of escaping it.
func (m *ModalWidget) measure(constraints Constraints) Size {
	inner := constraints
	inner.Min = Size{}
	if inner.Max.Width > 0 {
		inner.Max.Width = max(inner.Max.Width-2*modalContentMargin, 0)
	}
	if inner.Max.Height > 0 {
		inner.Max.Height = max(inner.Max.Height-2*modalContentMargin, 0)
	}
	m.contentSize = m.content.measure(inner)
	return clampSize(Size{Width: constraints.Max.Width, Height: constraints.Max.Height}, constraints)
}

// arrange records the full overlay rect and centers the content inside it.
func (m *ModalWidget) arrange(bounds render.Rect) {
	m.bounds = bounds
	width := min(m.contentSize.Width, bounds.Width)
	height := min(m.contentSize.Height, bounds.Height)
	m.contentRect = render.Rect{
		X:      bounds.X + (bounds.Width-width)/2,
		Y:      bounds.Y + (bounds.Height-height)/2,
		Width:  width,
		Height: height,
	}
	m.content.arrange(m.contentRect)
}

// drawStyled paints the dim backdrop over the whole overlay and the content
// on top of it. Zero-size bounds paint nothing.
func (m *ModalWidget) drawStyled(ctx *drawContext, resolved internalstyle.Resolved) {
	if m.bounds.Width <= 0 || m.bounds.Height <= 0 {
		return
	}
	ctx.DrawRect(m.bounds, defaultTheme.modalBackdrop)
	if m.contentRect.Width > 0 && m.contentRect.Height > 0 {
		drawResolvedComponent(ctx, m.content)
	}
}

// draw paints with the last resolved style, matching the styled components.
func (m *ModalWidget) draw(ctx *drawContext) { m.drawStyled(ctx, m.resolved) }

// handleEvent forwards broadcast events — the cursor leaving the window is
// the one pointer path that reaches a container — into the modal content, so
// inner leaves drop their hover state exactly like box layout children.
func (m *ModalWidget) handleEvent(e driver.Event) (handled, redraw bool) {
	return m.content.handleEvent(e)
}

// walk visits the modal and its content, so style resolution, the focus
// traversal and the interaction cleanup all reach the dialog tree.
func (m *ModalWidget) walk(visit func(component)) {
	visit(m)
	m.content.walk(visit)
}

// childComponents exposes the content to the package-internal style
// resolution and hit-test traversals: clicks inside the content reach its
// real leaves, while clicks on the backdrop around it hit nothing.
func (m *ModalWidget) childComponents() []component {
	return []component{m.content}
}

// arrangedBounds returns the rect recorded by the last arrange.
func (m *ModalWidget) arrangedBounds() render.Rect { return m.bounds }

func (m *ModalWidget) isUIComponent() {}
