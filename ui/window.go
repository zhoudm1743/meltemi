package ui

import (
	"fmt"
	"image"
	"log"

	"github.com/zhoudm1743/meltemi/internal/driver"
	"github.com/zhoudm1743/meltemi/internal/render"
)

// CloseAction controls a confirmed close request.
type CloseAction uint8

const (
	// CloseDestroy releases the renderer and destroys the native window.
	CloseDestroy CloseAction = iota
	// CloseHide hides the native window but retains its renderer and state.
	CloseHide
)

// renderer is the per-window slice of the GL renderer used by the frame
// loop. The seam keeps lifecycle and error paths testable without a GPU.
type renderer interface {
	painter
	Begin(render.Color) error
	End() error
	Close()
	Discard()
}

// defaultWindowBackground is the clear color behind a window's content when
// the App does not override it through SetWindowBackground.
var defaultWindowBackground = render.Color{R: 1, G: 1, B: 1, A: 1}

// Window is a chainable native window configuration and its live UI state.
// Configuration methods are intended for use before Show; lifecycle and
// Content updates are marshaled through App.Post.
type Window struct {
	app     *App
	config  driver.Config
	root    component
	content component
	menuBar *menuBarWidget
	menus   []*MenuModel

	closeAction CloseAction
	onClose     func() bool
	onFocus     func(bool)
	onResize    func(int, int)
	onCancel    func()
	visible     bool

	// mainID and mainClass name the window's Main surface for stylesheet
	// selectors; Content carries them onto every new root it composes.
	mainID    string
	mainClass string

	target       render.Target
	renderer     renderer
	router       *eventRouter
	duplicateIDs map[string]bool

	overlays               []*overlay
	messages               []*messageLayer
	overlayDismissedPress  bool
	overlayDismissedButton driver.MouseButton
	overlayTeardown        int
	tooltips               map[*TooltipWidget]struct{}
	// destroyed marks a window whose native resources were released by
	// destroy or finalize; Show recreates them and clears the flag. Queued
	// modal shows settle instead of pushing onto a destroyed window.
	destroyed bool
}

// popupBounds measures root and places it as an anchored popup: at least as
// wide as the anchor so the list covers its control, positioned below the
// anchor and clamped into the window viewport the way menu popups are. It
// reports false when the window has no usable viewport yet.
func (w *Window) popupBounds(root component, anchor render.Rect) (render.Rect, bool) {
	viewport := Size{}
	if w.target != nil {
		size := w.target.Size()
		viewport = Size{Width: float64(size.Width), Height: float64(size.Height)}
	} else if reporter, ok := w.root.(boundsReporter); ok {
		bounds := reporter.arrangedBounds()
		viewport = Size{Width: bounds.Width, Height: bounds.Height}
	}
	if viewport.Width <= 0 || viewport.Height <= 0 {
		return render.Rect{}, false
	}
	if w.app != nil && w.app.face != nil {
		if err := w.app.applyStyleTree(root, w.app.sheet, w.styleViewport()); err != nil {
			w.app.noteErr(err)
			return render.Rect{}, false
		}
	}
	measured := root.measure(Constraints{Max: viewport})
	width := min(max(measured.Width, anchor.Width), viewport.Width)
	height := min(measured.Height, viewport.Height)
	x := min(max(anchor.X, 0), viewport.Width-width)
	y := min(max(anchor.Y+anchor.Height, 0), viewport.Height-height)
	return render.Rect{X: x, Y: y, Width: width, Height: height}, true
}

// showPopup implements popupService. It pushes the popup overlay above the
// current topmost input layer and chains it to that layer — the root for a
// top-level select, the modal layer for a select inside a dialog, mirroring
// how submenus chain to their menu — so an outside press removes the popup
// through the descendant chain and closing the modal tears its popups down
// too. It focuses the popup so
// the arrow keys work immediately, and arranges for dismiss to run on any
// close — commit, Escape, outside click or teardown — followed by returning
// the keyboard focus to owner while the window is still interactive. During
// overlay teardown pushOverlay refuses, so a late popup can never open and
// dismiss never runs twice.
func (w *Window) showPopup(root component, anchor render.Rect, owner component, dismiss func()) bool {
	if root == nil {
		return false
	}
	bounds, ok := w.popupBounds(root, anchor)
	if !ok {
		return false
	}
	closed := false
	layer := w.pushOverlay(root, bounds, func() {
		if closed {
			return
		}
		closed = true
		if dismiss != nil {
			dismiss()
		}
		w.focusPopupOwner(owner)
	}, w.topActiveOverlay())
	if layer == nil {
		return false
	}
	if f, ok := root.(focusableComponent); ok && f.focusable() && w.router != nil {
		w.router.setFocus(f)
	}
	return true
}

// focusPopupOwner returns the keyboard focus to the component that owned the
// popup, unless the window is being torn down, the owner can no longer hold
// focus, or the owner has left the tree the router dispatches to — for
// example because its page was hidden while the popup closed. Focus must
// never land on a component that no longer receives events.
func (w *Window) focusPopupOwner(owner component) {
	if owner == nil || w.overlayTeardown > 0 || w.router == nil {
		return
	}
	if !w.routedTreeContains(owner) {
		return
	}
	f, ok := owner.(focusableComponent)
	if !ok || !f.focusable() {
		return
	}
	w.router.setFocus(f)
}

// routedTreeContains reports whether c is part of the tree the router
// currently dispatches events to.
func (w *Window) routedTreeContains(c component) bool {
	if w.router == nil || w.router.root == nil {
		return false
	}
	found := false
	w.router.root.walk(func(candidate component) {
		if candidate == c {
			found = true
		}
	})
	return found
}

// hidePopup implements popupService by dismissing the overlay showing root
// when it is still on the stack; the overlay removal runs the dismiss
// callback showPopup installed.
func (w *Window) hidePopup(root component) {
	if root == nil {
		return
	}
	for i, layer := range w.overlays {
		if layer.root == root {
			w.removeOverlays(i)
			return
		}
	}
}

// showTooltip implements tooltipService. It pushes the popup as a passive,
// display-only overlay: the popup draws above everything but never
// activates the event router root, so showing and hiding it cannot clear or
// steal the keyboard focus. dismiss runs exactly once on every close path.
func (w *Window) showTooltip(root component, anchor render.Rect, dismiss func()) bool {
	if root == nil {
		return false
	}
	bounds, ok := w.popupBounds(root, anchor)
	if !ok {
		return false
	}
	closed := false
	layer := w.pushPassiveOverlay(root, bounds, func() {
		if closed {
			return
		}
		closed = true
		if dismiss != nil {
			dismiss()
		}
	})
	return layer != nil
}

// hideTooltip implements tooltipService by dismissing the passive overlay
// showing root. A passive layer is removed alone — spliced out of the stack
// without touching the independent layers above it — unlike an active popup,
// whose removal also dismisses its descendant chain.
func (w *Window) hideTooltip(root component) {
	if root == nil {
		return
	}
	for i, layer := range w.overlays {
		if layer.root != root {
			continue
		}
		if !layer.passive {
			w.removeOverlays(i)
			return
		}
		w.overlays = append(w.overlays[:i], w.overlays[i+1:]...)
		w.finishOverlayRemoval([]*overlay{layer})
		return
	}
}

func (w *Window) reportDuplicateIDs() {
	if w.root == nil {
		return
	}
	if w.duplicateIDs == nil {
		w.duplicateIDs = make(map[string]bool)
	}
	seen := make(map[string]bool)
	w.root.walk(func(c component) {
		receiver, ok := c.(resolvedStyleReceiver)
		if !ok {
			return
		}
		id := receiver.styleMeta().ID
		if id == "" {
			return
		}
		if seen[id] && !w.duplicateIDs[id] {
			log.Printf("ui: duplicate component ID %q", id)
			w.duplicateIDs[id] = true
		}
		seen[id] = true
	})
}

// Size sets the logical native window size in pixels.
func (w *Window) Size(width, height int) *Window {
	if w == nil {
		return nil
	}
	w.config.Size = driver.Size{Width: width, Height: height}
	return w
}

// Title sets the title used when the native window is created.
func (w *Window) Title(title string) *Window {
	if w == nil {
		return nil
	}
	w.config.Title = title
	return w
}

// SetTitle queues a native title update on the UI thread. It also updates the
// configuration retained by this Window.
func (w *Window) SetTitle(title string) {
	if w == nil {
		return
	}
	w.app.noteErr(w.app.postResult(func() error {
		w.config.Title = title
		if target, ok := w.target.(driver.TitleWindow); ok {
			target.SetTitle(title)
		}
		return nil
	}))
}

// MinSize sets the minimum logical native window size in pixels. Non-positive
// dimensions leave the corresponding native constraint unspecified.
func (w *Window) MinSize(width, height int) *Window {
	if w == nil {
		return nil
	}
	w.config.MinSize = driver.Size{Width: width, Height: height}
	return w
}

// Icon selects the native window icon. The backend copies its pixels when the
// native window is created, so the caller retains ownership of icon.
func (w *Window) Icon(icon image.Image) *Window {
	if w == nil {
		return nil
	}
	w.config.Icon = icon
	return w
}

// OnFocus installs a callback for native focus changes.
func (w *Window) OnFocus(fn func(bool)) *Window {
	if w == nil {
		return nil
	}
	w.onFocus = fn
	return w
}

// OnResize installs a callback for logical native window size changes.
func (w *Window) OnResize(fn func(width, height int)) *Window {
	if w == nil {
		return nil
	}
	w.onResize = fn
	return w
}

// OnCancel installs a callback for an unconsumed Escape press. It never closes
// the window implicitly.
func (w *Window) OnCancel(fn func()) *Window {
	if w == nil {
		return nil
	}
	w.onCancel = fn
	return w
}

// Frameless selects a window without native decorations.
func (w *Window) Frameless(frameless bool) *Window {
	if w == nil {
		return nil
	}
	w.config.Frameless = frameless
	return w
}

func targetClipboard(target driver.Window) textClipboard {
	if target == nil {
		return nil
	}
	clipboard, _ := target.(driver.Clipboard)
	return clipboard
}

func (w *Window) configureComposition() {
	if w.router != nil {
		w.router.compositionWindow, _ = w.target.(driver.CompositionWindow)
	}
	setTreeCompositionFocusHandler(w.root, w.setCompositionEnabled)
	for _, layer := range w.overlays {
		setTreeCompositionFocusHandler(layer.root, w.setCompositionEnabled)
	}
}

func (w *Window) setCompositionEnabled(enabled bool) {
	if w.target == nil {
		return
	}
	if target, ok := w.target.(interface{ SetCompositionEnabled(bool) }); ok {
		target.SetCompositionEnabled(enabled)
	}
}

func (w *Window) cancelComposition() {
	if w.router != nil {
		w.router.composing = false
		w.router.clearComposition()
	}
	w.setCompositionEnabled(false)
}

func (w *Window) updateCompositionSpot() {
	if w.router == nil || w.target == nil {
		return
	}
	target, ok := w.router.focus.(compositionTarget)
	if !ok {
		return
	}
	x, y, ok := target.compositionSpot()
	if !ok {
		return
	}
	if native, ok := w.target.(driver.CompositionWindow); ok {
		native.SetSpot(x, y)
	}
}

// Content queues a component-tree replacement on the UI thread, preserving any
// installed menu bar. A live window receives a fresh event router and is redrawn
// after open overlays and old interaction state are torn down. A styling failure
// preserves the previous tree and router.
func (w *Window) Content(content Component) *Window {
	if w == nil {
		return nil
	}
	w.app.noteErr(w.app.postResult(func() error {
		return w.replaceRoot(asComponent(content), w.menus)
	}))
	return w
}

func (w *Window) replaceRoot(content component, menus []*MenuModel) error {
	root, bar := composeMenuRoot(w, content, menus)
	if w.app.face != nil {
		if err := w.app.applyStyleTree(root, w.app.sheet, w.styleViewport()); err != nil {
			return err
		}
	}
	w.cancelComposition()
	w.clearOverlaysForTeardown()
	w.unregisterTreeTooltips(w.root)
	detachTreeComposition(w.root)
	w.root = root
	w.content = content
	w.menuBar = bar
	w.menus = append([]*MenuModel(nil), menus...)
	w.reportDuplicateIDs()
	setTreeClipboard(root, targetClipboard(w.target))
	setTreePopupService(root, w)
	setTreeTooltipService(root, w)
	setTreeContextMenuService(root, w)
	if w.target != nil {
		w.router = newEventRouter(root)
		w.router.setMenuRoots(w.menus...)
	}
	w.configureComposition()
	return nil
}

// ID names the window's Main surface for stylesheet ID selectors and
// returns the window. It may be set before or after Show; the next Content
// (or menu bar) composition carries it onto the root.
func (w *Window) ID(value string) *Window {
	if w == nil {
		return nil
	}
	w.mainID = value
	if main, ok := w.root.(*mainWidget); ok {
		main.id = value
	}
	return w
}

// Class names the window's Main surface for stylesheet class selectors and
// returns the window. Like ID it applies to the live root immediately and
// to every root Content composes afterwards.
func (w *Window) Class(value string) *Window {
	if w == nil {
		return nil
	}
	w.mainClass = value
	if main, ok := w.root.(*mainWidget); ok {
		main.class = value
	}
	return w
}

// CloseAction sets whether a confirmed close destroys or only hides the
// window.
func (w *Window) CloseAction(action CloseAction) *Window {
	if w == nil {
		return nil
	}
	w.closeAction = action
	return w
}

// OnClose installs a close-request veto callback. Returning false leaves the
// native window, renderer and component state untouched.
func (w *Window) OnClose(fn func() bool) *Window {
	if w == nil {
		return nil
	}
	w.onClose = fn
	return w
}

// Show queues native creation when necessary, installs an independent
// renderer and event router, and draws the first frame. Any initialization or
// first-frame error stops Run and unwinds established resources.
func (w *Window) Show() {
	if w == nil {
		return
	}
	w.app.noteErr(w.app.postResult(func() error {
		if w.app.stopping {
			return nil
		}
		if err := w.show(); err != nil {
			err = fmt.Errorf("ui: show window: %w", err)
			w.app.fail(err)
			return err
		}
		return nil
	}))
}

// Hide queues a native hide without releasing the renderer. Hiding the last
// visible window applies the configured last-window policy.
func (w *Window) Hide() {
	if w == nil {
		return
	}
	w.app.noteErr(w.app.postResult(func() error {
		w.hide()
		return nil
	}))
}

func (w *Window) hide() {
	w.cancelComposition()
	w.clearOverlaysForTeardown()
	if w.target == nil || !w.visible {
		return
	}
	w.target.Hide()
	w.visible = false
	if w.app.visibleWindowCount() == 0 {
		w.app.applyLastWindowPolicy()
	}
}

// Close queues a close request on the UI thread and returns only the Post
// error. The actual close result is retained for App.Run. A MakeCurrent
// failure skips the following redraw and preserves the native window and
// renderer, but the confirmed close still cancels composition and overlays.
func (w *Window) Close() error {
	if w == nil {
		return nil
	}
	return w.app.postResult(w.requestClose)
}

func (w *Window) show() error {
	if w.target != nil {
		w.destroyed = false
		w.target.Show()
		w.visible = true
		w.setCompositionEnabled(true)
		return w.redraw()
	}

	native, err := w.app.core.NewWindow(w.config)
	if err != nil {
		return err
	}
	target, ok := native.(render.Target)
	if !ok {
		_ = w.app.core.CloseWindow(native)
		return fmt.Errorf("ui: native window %T is not a render target", native)
	}
	if w.app.face == nil {
		face, faceErr := w.app.newFace()
		if faceErr != nil {
			_ = w.app.core.CloseWindow(native)
			return faceErr
		}
		w.app.face = face
		w.app.markFaceCreated()
	}
	if err := w.app.applyWindowStyles(w, w.app.sheet); err != nil {
		_ = w.app.core.CloseWindow(native)
		if w.app.windowCount() == 0 {
			if cleanupErr := w.app.releaseFace(); cleanupErr != nil {
				return fmt.Errorf("apply styles: %w (face cleanup: %v)", err, cleanupErr)
			}
		}
		return err
	}
	clipboard := targetClipboard(native)
	setTreeClipboard(w.root, clipboard)
	for _, layer := range w.overlays {
		setTreeClipboard(layer.root, clipboard)
	}

	r, err := w.app.newRenderer(target)
	if err != nil {
		_ = w.app.core.CloseWindow(native)
		if w.app.windowCount() == 0 {
			if cleanupErr := w.app.releaseFace(); cleanupErr != nil {
				return fmt.Errorf("create renderer: %w (face cleanup: %v)", err, cleanupErr)
			}
		}
		return err
	}
	w.target = target
	w.renderer = r
	w.router = newEventRouter(w.activeRoot())
	w.router.setMenuRoots(w.menus...)
	w.configureComposition()
	w.app.addWindow(w)
	w.destroyed = false
	native.SetHandler(w.handleEvent)
	target.Show()
	w.visible = true
	if err := w.redraw(); err != nil {
		return fmt.Errorf("first frame: %w", err)
	}
	return nil
}

func (w *Window) requestClose() error {
	if w.onClose != nil && !w.onClose() {
		return nil
	}
	if w.closeAction == CloseHide {
		w.hide()
		return nil
	}
	return w.destroy(true)
}

// destroy binds this window's own context before touching any GL objects. If
// binding fails, nothing is closed, removed or destroyed: the current context
// may belong to another window with identically numbered GL objects. Composition
// and overlays are still cancelled because the close was already confirmed.
func (w *Window) destroy(applyLastWindowPolicy bool) error {
	w.cancelComposition()
	w.clearOverlaysForTeardown()
	w.destroyed = true
	if w.target == nil || w.renderer == nil {
		return nil
	}
	target := w.target
	wasVisible := w.visible
	if err := target.MakeCurrent(); err != nil {
		return fmt.Errorf("ui: make window context current: %w", err)
	}
	w.renderer.Close()

	w.target = nil
	w.renderer = nil
	w.router = nil
	w.visible = false
	w.app.removeWindow(w)
	if err := w.app.core.CloseWindow(target); err != nil {
		return err
	}

	var first error
	if w.app.windowCount() == 0 {
		first = w.app.releaseFace()
	}
	if applyLastWindowPolicy && wasVisible && w.app.visibleWindowCount() == 0 {
		w.app.applyLastWindowPolicy()
	}
	return first
}

// finalize releases one window during application shutdown. A failed context
// binding skips renderer.Close and discards only its Go-side text and image caches, but
// does not leave a public handle pretending to be alive after the internal run
// loop destroys its native window. Removing the window from the core here also
// prevents a second Destroy at Run exit.
func (w *Window) finalize() error {
	w.cancelComposition()
	w.clearOverlaysForTeardown()
	w.destroyed = true
	target := w.target
	r := w.renderer
	var first error
	if target != nil {
		if err := target.MakeCurrent(); err != nil {
			first = fmt.Errorf("ui: make window context current: %w", err)
			if r != nil {
				r.Discard()
			}
		} else if r != nil {
			r.Close()
		}
	}

	w.target = nil
	w.renderer = nil
	w.router = nil
	w.visible = false
	w.app.removeWindow(w)
	if target != nil {
		if err := w.app.core.CloseWindow(target); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func (w *Window) redraw() error {
	if w.target == nil || w.renderer == nil || w.root == nil {
		return nil
	}
	w.reconcileMenuOverlays()
	if err := w.app.applyWindowStyles(w, w.app.sheet); err != nil {
		return err
	}
	size := w.target.Size()
	layoutComponent(w.root, render.Rect{Width: float64(size.Width), Height: float64(size.Height)})
	for _, layer := range w.overlays {
		layoutComponent(layer.root, layer.bounds)
	}

	if err := w.renderer.Begin(w.app.windowBackground); err != nil {
		return err
	}
	ctx := &drawContext{face: w.app.face, painter: w.renderer, opacity: 1}
	drawResolvedComponent(ctx, w.root)
	for _, layer := range w.overlays {
		layer.draw(ctx)
	}
	w.layoutAndDrawMessages(ctx)
	first := ctx.Err()
	if err := w.renderer.End(); err != nil && first == nil {
		first = err
	}
	if first == nil {
		w.updateCompositionSpot()
	}
	return first
}

// updateCursor resolves the pointer shape under p. An open overlay layer
// wins over the base tree exactly like event routing: the topmost
// non-passive layer containing the point answers, otherwise the root.
func (w *Window) updateCursor(p driver.Point) {
	var shape driver.CursorShape
	found := false
	for i := len(w.overlays) - 1; i >= 0 && !found; i-- {
		layer := w.overlays[i]
		if layer.passive || !boundsContain(layer.bounds, p) {
			continue
		}
		shape = cursorAt(layer.root, p)
		found = true
	}
	if !found && w.root != nil {
		shape = cursorAt(w.root, p)
	}
	w.setCursor(shape)
}

// setCursor applies a pointer shape when the backend supports it; windows
// without the CursorWindow extension simply keep their native cursor.
func (w *Window) setCursor(shape driver.CursorShape) {
	if w.target == nil {
		return
	}
	if cursorWindow, ok := w.target.(driver.CursorWindow); ok {
		cursorWindow.SetCursor(shape)
	}
}

func (w *Window) handleEvent(event driver.Event) {
	if w.app.stopping || w.target == nil || !w.visible {
		return
	}
	invalidated := w.reconcileMenuOverlays()
	switch event.Kind {
	case driver.EventCloseRequested:
		w.app.noteErr(w.requestClose())
	case driver.EventFocus:
		if w.onFocus != nil {
			w.onFocus(event.Focused)
			invalidated = true
		}
		if invalidated {
			if err := w.redraw(); err != nil {
				w.app.fail(fmt.Errorf("ui: redraw: %w", err))
			}
		}
	case driver.EventResize:
		w.resizeOverlays(event.Size.Width, event.Size.Height)
		w.layoutMessages()
		if w.onResize != nil {
			w.onResize(event.Size.Width, event.Size.Height)
		}
		if err := w.redraw(); err != nil {
			w.app.fail(fmt.Errorf("ui: redraw: %w", err))
		}
	case driver.EventFramebufferResize, driver.EventPaint:
		if err := w.redraw(); err != nil {
			w.app.fail(fmt.Errorf("ui: redraw: %w", err))
		}
	default:
		if w.router == nil {
			return
		}
		// A click on a live message dismisses it before the component tree
		// sees the press, so the notification never blocks the UI beneath.
		if event.Kind == driver.EventMouseButton && event.Button == driver.MouseButtonLeft && event.Action == driver.ActionPress {
			if w.dismissMessageAt(event.Position) {
				if err := w.redraw(); err != nil {
					w.app.fail(fmt.Errorf("ui: redraw: %w", err))
				}
				return
			}
		}
		// Pointer events refresh the native pointer shape from the deepest
		// component's stylesheet cursor declaration; leaving the window
		// resets it to the platform arrow.
		switch event.Kind {
		case driver.EventMouseMove, driver.EventMouseButton:
			w.updateCursor(event.Position)
		case driver.EventCursorLeave:
			w.setCursor(driver.CursorDefault)
		}
		tooltipRedraw := w.observeTooltipPointer(event)
		handled, redraw, routed := w.routeOverlayEvent(event)
		if !routed {
			handled, redraw = w.router.Handle(event)
		}
		if !handled && event.Kind == driver.EventKey && event.Key == driver.KeyEscape && event.Action == driver.ActionPress && w.onCancel != nil {
			w.onCancel()
			redraw = true
		}
		if redraw || tooltipRedraw || invalidated {
			// A routed event can mutate state shared with other windows
			// (bindings, models owned by the app), so every live window
			// repaints — the same contract App.Post gives posted tasks —
			// not just the window that received the event.
			w.app.redrawAll()
		}
	}
}
