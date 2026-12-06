package ui

import (
	"github.com/zhoudm1743/meltemi/internal/driver"
	"github.com/zhoudm1743/meltemi/internal/render"
	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
)

type overlay struct {
	root    component
	bounds  render.Rect
	dismiss func()
	parent  *overlay
	// passive marks a display-only layer such as a tooltip popup: it draws
	// on top of everything but never activates the event router root, never
	// becomes the routing root and is invisible to the overlay hit tests,
	// so showing or hiding it cannot move the keyboard focus or capture
	// pointer, scroll or key input.
	passive bool
	// fullWindow marks a layer laid out against the whole logical viewport
	// rather than anchored to content — a modal today. Anchored layers must
	// be dismissed when the viewport changes, while full-window layers are
	// re-laid out to cover the new size.
	fullWindow bool
}

func (w *Window) pushOverlay(root component, bounds render.Rect, dismiss func(), parent *overlay) *overlay {
	return w.pushLayer(root, bounds, dismiss, parent, false)
}

// pushPassiveOverlay pushes a display-only overlay layer; see overlay.passive.
func (w *Window) pushPassiveOverlay(root component, bounds render.Rect, dismiss func()) *overlay {
	return w.pushLayer(root, bounds, dismiss, nil, true)
}

func (w *Window) pushLayer(root component, bounds render.Rect, dismiss func(), parent *overlay, passive bool) *overlay {
	if root == nil || w.overlayTeardown > 0 {
		return nil
	}
	if w.app != nil && w.app.face != nil {
		if err := w.app.applyStyleTree(root, w.app.sheet, w.styleViewport()); err != nil {
			w.app.noteErr(err)
			return nil
		}
	}
	layoutComponent(root, bounds)
	layer := &overlay{root: root, bounds: bounds, dismiss: dismiss, parent: parent, passive: passive}
	w.overlays = append(w.overlays, layer)
	setTreeClipboard(root, targetClipboard(w.target))
	setTreePopupService(root, w)
	setTreeTooltipService(root, w)
	setTreeContextMenuService(root, w)
	setTreeCompositionFocusHandler(root, w.setCompositionEnabled)
	if w.router != nil && !passive {
		w.router.activateRoot(root)
	}
	return layer
}

func (w *Window) popOverlay() {
	w.removeOverlays(len(w.overlays) - 1)
}

func (w *Window) clearOverlays() {
	w.overlayDismissedPress = false
	w.removeOverlays(0)
}

func (w *Window) clearOverlaysForTeardown() {
	w.overlayTeardown++
	defer func() { w.overlayTeardown-- }()
	w.clearMessages()
	w.resetTooltips()
	w.clearOverlays()
}

// dismissAnchoredOverlays removes every overlay whose geometry is anchored to
// content rather than to the window viewport — menus, their submenus, select
// popups and tooltip popups — and rewires the parent chain of any surviving
// layer. Anchored geometry cannot be trusted once the viewport changes, so
// resize dismisses these layers exactly the way it always dismissed menus.
func (w *Window) dismissAnchoredOverlays() bool {
	removedSet := make(map[*overlay]bool)
	var removed []*overlay
	survivors := make([]*overlay, 0, len(w.overlays))
	for _, layer := range w.overlays {
		if layer.fullWindow {
			survivors = append(survivors, layer)
			continue
		}
		removedSet[layer] = true
		removed = append(removed, layer)
	}
	if len(removed) == 0 {
		return false
	}
	w.overlays = survivors
	for _, layer := range survivors {
		for layer.parent != nil && removedSet[layer.parent] {
			layer.parent = layer.parent.parent
		}
	}
	w.finishOverlayRemoval(removed)
	return true
}

// resizeOverlays adopts a new logical window viewport. Transient anchored
// layers are dismissed because their geometry and hover observation are
// stale, and tooltip timers are invalidated through resetTooltips so a late
// reveal cannot resurrect a popup at the old place. Full-window layers such
// as modals are re-laid out to cover the new viewport, so their backdrop,
// hit area and centered content all move together.
func (w *Window) resizeOverlays(width, height int) {
	w.resetTooltips()
	w.dismissAnchoredOverlays()
	viewport := render.Rect{Width: float64(width), Height: float64(height)}
	if viewport.Width <= 0 || viewport.Height <= 0 {
		return
	}
	for _, layer := range w.overlays {
		if !layer.fullWindow || layer.bounds == viewport {
			continue
		}
		layer.bounds = viewport
		layoutComponent(layer.root, viewport)
	}
}

func (w *Window) removeOverlays(first int) {
	if first < 0 || first >= len(w.overlays) {
		return
	}
	removed := append([]*overlay(nil), w.overlays[first:]...)
	w.overlays = w.overlays[:first]
	w.finishOverlayRemoval(removed)
}

func (w *Window) removeOverlayDescendants(ancestor *overlay) bool {
	ancestorIndex := -1
	for i, layer := range w.overlays {
		if layer == ancestor {
			ancestorIndex = i
			break
		}
	}
	if ancestorIndex < 0 {
		return false
	}
	var removed []*overlay
	survivors := make([]*overlay, 0, len(w.overlays))
	for i, layer := range w.overlays {
		if i > ancestorIndex && overlayIsDescendant(layer, ancestor) {
			removed = append(removed, layer)
			continue
		}
		survivors = append(survivors, layer)
	}
	if len(removed) == 0 {
		return false
	}
	w.overlays = survivors
	w.finishOverlayRemoval(removed)
	return true
}

func overlayIsDescendant(layer, ancestor *overlay) bool {
	for parent := layer.parent; parent != nil; parent = parent.parent {
		if parent == ancestor {
			return true
		}
	}
	return false
}

func (w *Window) finishOverlayRemoval(removed []*overlay) {
	if w.router != nil {
		activeRemoved := false
		for _, layer := range removed {
			if layer.root == w.router.root {
				activeRemoved = true
				break
			}
		}
		if activeRemoved {
			w.router.activateRoot(w.activeRoot())
		}
	}
	for i := len(removed) - 1; i >= 0; i-- {
		detachTreeComposition(removed[i].root)
		setTreeClipboard(removed[i].root, nil)
		w.unregisterTreeTooltips(removed[i].root)
	}
	for i := len(removed) - 1; i >= 0; i-- {
		if removed[i].dismiss != nil {
			removed[i].dismiss()
		}
	}
}

func (w *Window) activeRoot() component {
	for i := len(w.overlays) - 1; i >= 0; i-- {
		if !w.overlays[i].passive {
			return w.overlays[i].root
		}
	}
	return w.root
}

// hasActiveOverlay reports whether any overlay takes input. With only
// passive layers open, event routing must behave exactly as if no overlay
// existed.
func (w *Window) hasActiveOverlay() bool {
	for _, layer := range w.overlays {
		if !layer.passive {
			return true
		}
	}
	return false
}

// topActiveOverlay returns the topmost input-taking overlay, skipping
// passive display-only layers. Mouse routing must anchor on it: a passive
// tooltip sitting above a select popup or menu chain must not suppress the
// active layers' normal behavior underneath.
func (w *Window) topActiveOverlay() *overlay {
	for i := len(w.overlays) - 1; i >= 0; i-- {
		if !w.overlays[i].passive {
			return w.overlays[i]
		}
	}
	return nil
}

func (w *Window) prepareStyles(transaction *styleTransaction, sheet *internalstyle.Sheet) error {
	viewport := w.styleViewport()
	if err := transaction.prepare(w.root, sheet, viewport); err != nil {
		return err
	}
	for _, layer := range w.overlays {
		if err := transaction.prepare(layer.root, sheet, viewport); err != nil {
			return err
		}
	}
	for _, layer := range w.messages {
		if err := transaction.prepare(layer.widget, sheet, viewport); err != nil {
			return err
		}
	}
	return nil
}

// styleViewport is the size @media queries evaluate against: the live
// native window when shown, the configured logical size otherwise.
func (w *Window) styleViewport() internalstyle.Viewport {
	if w.target != nil {
		size := w.target.Size()
		return internalstyle.Viewport{Width: float64(size.Width), Height: float64(size.Height)}
	}
	return internalstyle.Viewport{Width: float64(w.config.Size.Width), Height: float64(w.config.Size.Height)}
}

func (o *overlay) draw(ctx *drawContext) {
	ctx.SetClip(o.bounds)
	defer ctx.ClearClip()
	drawResolvedComponent(ctx, o.root)
}

func (w *Window) overlayAt(point driver.Point) int {
	for i := len(w.overlays) - 1; i >= 0; i-- {
		if w.overlays[i].passive {
			continue
		}
		if boundsContain(w.overlays[i].bounds, point) {
			return i
		}
	}
	return -1
}

// routeOverlayMouseMove routes a move over the overlay stack. Hovering a lower
// layer while a descendant popup is open pops that chain back to the hovered
// layer — the submenu backtracking menus rely on. A full-window layer is a
// dialog, so a popup chained to it stays open while the pointer moves over the
// dialog; only a press dismisses it there.
func (w *Window) routeOverlayMouseMove(event driver.Event) (handled, redraw bool) {
	changed := false
	if w.router.press == nil {
		if index := w.overlayAt(event.Position); index >= 0 {
			selected := w.overlays[index]
			active := w.topActiveOverlay()
			if selected != active && !selected.fullWindow && overlayIsDescendant(active, selected) {
				changed = w.removeOverlayDescendants(selected)
			}
			if w.topActiveOverlay() == selected {
				handled, redraw = w.router.Handle(event)
				return handled, changed || redraw
			}
		}
	}
	handled, redraw = w.router.Handle(event)
	return handled, changed || redraw
}

func (w *Window) routeOverlayEvent(event driver.Event) (handled, redraw, routed bool) {
	if w.overlayDismissedPress && (event.Kind == driver.EventMouseButton || event.Kind == driver.EventMouseMove) {
		if event.Kind == driver.EventMouseButton && event.Button == w.overlayDismissedButton && event.Action == driver.ActionRelease {
			w.overlayDismissedPress = false
		}
		return true, false, true
	}
	if len(w.overlays) == 0 {
		return false, false, false
	}
	if handled, redraw, routed := w.routeMenuTitlePress(event); routed {
		return handled, redraw, true
	}
	if event.Kind == driver.EventKey && event.Key == driver.KeyEscape {
		if event.Action == driver.ActionPress {
			w.popOverlay()
			return true, true, true
		}
		return true, false, true
	}
	if !w.hasActiveOverlay() {
		// Only passive (display-only) layers such as a tooltip are open:
		// they never capture input, so the event falls through to the
		// underlying router and its focused component unchanged.
		return false, false, false
	}
	if event.Kind == driver.EventScroll {
		index := w.overlayAt(event.Position)
		if index < 0 {
			return true, false, true
		}
		for _, consumer := range scrollConsumersAt(w.overlays[index].root, event.Position) {
			if consumed, changed := consumer.consumeScroll(event); consumed {
				return true, changed, true
			}
		}
		return true, false, true
	}
	if event.Kind == driver.EventMouseButton && event.Action == driver.ActionPress {
		index := w.overlayAt(event.Position)
		if index < 0 {
			w.clearOverlays()
			w.overlayDismissedPress = true
			w.overlayDismissedButton = event.Button
			return true, true, true
		}
		if event.Button == driver.MouseButtonLeft {
			selected := w.overlays[index]
			changed := w.removeOverlayDescendants(selected)
			if w.topActiveOverlay() != selected {
				return true, changed, true
			}
			if changed && selected.fullWindow {
				// A popup chained to a dialog was dismissed by this press.
				// Consume the press/release pair like a click outside every
				// overlay, so the dismissing click cannot also activate the
				// dialog content beneath the popup.
				w.overlayDismissedPress = true
				w.overlayDismissedButton = event.Button
				return true, changed, true
			}
			_, targetRedraw := w.router.Handle(event)
			return true, changed || targetRedraw, true
		}
	}
	if event.Kind == driver.EventMouseMove {
		_, redraw := w.routeOverlayMouseMove(event)
		return true, redraw, true
	}
	if event.Kind == driver.EventMouseButton || event.Kind == driver.EventCursorLeave {
		_, redraw := w.router.Handle(event)
		return true, redraw, true
	}
	handled, redraw = w.router.Handle(event)
	return handled, redraw, true
}
