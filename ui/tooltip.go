package ui

import (
	"time"

	"github.com/zhoudm1743/meltemi/internal/driver"
	"github.com/zhoudm1743/meltemi/internal/render"
	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
	"github.com/zhoudm1743/meltemi/internal/text"
)

// Tooltip metrics from the built-in theme.
const (
	// tooltipHoverDelay is the hover time before the popup appears.
	tooltipHoverDelay = 400 * time.Millisecond

	tooltipPaddingX     = 8.0
	tooltipPaddingY     = 4.0
	tooltipBorderWidth  = 1.0
	tooltipBorderRadius = 4.0
)

// tooltipService is the package-internal seam between TooltipWidget and its
// Window. It extends the overlay stack with the two capabilities a tooltip
// needs: delayed callbacks delivered on the UI thread and hover observation.
// The window notifies every registered tooltip of the raw pointer state
// before routing events, so hover tracking never steals or duplicates the
// target's events; the delayed reveal runs on a timer goroutine that only
// posts back to the UI thread and never touches component state itself.
// Popups show through the passive overlay path, so they can never move the
// keyboard focus or capture input.
type tooltipService interface {
	// showTooltip pushes a passive, display-only overlay showing root
	// anchored near anchor; dismiss runs exactly once when the overlay
	// closes for any reason. It reports whether the popup opened.
	showTooltip(root component, anchor render.Rect, dismiss func()) bool
	// hideTooltip dismisses the passive overlay showing root when it is
	// still on the stack, running its dismiss callback.
	hideTooltip(root component)
	// afterTooltipDelay schedules fn to run on the UI thread after d and
	// returns a function that cancels the pending callback.
	afterTooltipDelay(d time.Duration, fn func()) (cancel func())
	// registerTooltip adds the widget to the window hover observation set.
	registerTooltip(t *TooltipWidget)
	// unregisterTooltip removes the widget from the observation set and
	// drops its transient state.
	unregisterTooltip(t *TooltipWidget)
	// tooltipVisible reports whether t currently belongs to visible content:
	// a tree on screen that the window can route to. Observation and a
	// delayed reveal both check it, so a hidden Tabs page or the window
	// behind a dialog never arms from stale bounds.
	tooltipVisible(t *TooltipWidget) bool
}

// tooltipServiceReceiver is implemented by components that use tooltip
// hover observation. The window injects its service into every tree it owns,
// so a tooltip created before Show still works once installed.
type tooltipServiceReceiver interface {
	setTooltipService(tooltipService)
}

func setTreeTooltipService(root component, service tooltipService) {
	root.walk(func(c component) {
		if receiver, ok := c.(tooltipServiceReceiver); ok {
			receiver.setTooltipService(service)
		}
	})
}

var _ tooltipService = (*Window)(nil)

// TooltipWidget annotates a target component with a hover tooltip. It wraps
// the target transparently — measuring, layout, hit testing, focus and every
// event pass straight through to the target tree — while the injected window
// service watches the raw pointer state: hovering the target arms a delayed
// reveal, and leaving, pressing, disabling, hiding or replacing the content
// cancels it. The popup itself is a noninteractive overlay below nothing:
// it never takes focus or pointer events. The constructor is Tooltip,
// mirroring the Column/ColumnLayout split.
type TooltipWidget struct {
	target   component
	bounds   render.Rect
	id       string
	class    string
	resolved internalstyle.Resolved

	text    string
	enabled bool
	face    *text.Face

	hover      bool // the cursor is currently over the target bounds
	shown      bool // the popup overlay is currently open
	timer      func()
	generation int
	popup      *tooltipPopupWidget
	service    tooltipService
}

// Tooltip creates an enabled tooltip with the given text, wrapping target. A
// nil target is treated as an empty spacer, and an empty text never shows a
// popup, so both stay safe.
func Tooltip(target Component, text string) *TooltipWidget {
	if target == nil {
		target = Spacer()
	}
	return &TooltipWidget{target: asComponent(target), text: text, enabled: true}
}

// ID sets the stylesheet ID selector metadata and returns the tooltip.
func (t *TooltipWidget) ID(value string) *TooltipWidget {
	t.id = value
	return t
}

// Class sets the stylesheet class selector metadata and returns the tooltip.
func (t *TooltipWidget) Class(value string) *TooltipWidget {
	t.class = value
	return t
}

func (t *TooltipWidget) styleMeta() internalstyle.Meta {
	return internalstyle.Meta{
		Type: "Tooltip", ID: t.id, Class: t.class, Disabled: !t.enabled,
	}
}

func (t *TooltipWidget) setResolved(resolved internalstyle.Resolved) {
	t.resolved = resolved
}

// Text returns the current tooltip text.
func (t *TooltipWidget) Text() string { return t.text }

// Content replaces the tooltip text and cancels any pending or visible
// popup, so stale text can never stay on screen.
func (t *TooltipWidget) Content(text string) *TooltipWidget {
	t.text = text
	t.leave()
	return t
}

// Enabled reports whether the tooltip reacts to hover.
func (t *TooltipWidget) Enabled() bool { return t.enabled }

// SetEnabled toggles the tooltip. Disabling cancels a pending reveal and
// hides a visible popup; the wrapped target keeps its own enabled state and
// stays interactive.
func (t *TooltipWidget) SetEnabled(enabled bool) {
	if t.enabled == enabled {
		return
	}
	t.enabled = enabled
	if !enabled {
		t.leave()
	}
}

// Hide cancels a pending reveal and hides a visible popup. The tooltip shows
// again only after the cursor leaves the target and hovers it once more.
func (t *TooltipWidget) Hide() { t.leave() }

// deactivate cancels a pending reveal and hides a visible popup when the page
// that owns the tooltip becomes invisible. It deliberately keeps the widget
// registered with the injected service, so returning to the page restores
// hover observation and the delayed reveal without a re-registration.
func (t *TooltipWidget) deactivate() { t.leave() }

// setTooltipService installs the window tooltip service. Switching windows
// unregisters from the old one first, so a widget never stays in a dead
// window's observation set.
func (t *TooltipWidget) setTooltipService(service tooltipService) {
	if t.service == service {
		return
	}
	if t.service != nil {
		t.service.unregisterTooltip(t)
	}
	t.service = service
	if service != nil {
		service.registerTooltip(t)
	}
}

// tooltipCursorAt reports one observed cursor position. Entering the target
// arms the delayed reveal; leaving cancels it and hides a visible popup. It
// reports whether the visible state changed, so the window can schedule a
// redraw.
func (t *TooltipWidget) tooltipCursorAt(p driver.Point) bool {
	inside := t.targetInteractive() && boundsContain(t.bounds, p)
	if inside == t.hover {
		return false
	}
	if inside {
		t.hover = true
		t.arm()
		return false
	}
	t.hover = false
	return t.cancel()
}

// tooltipPressBegan cancels the tooltip on any button press, whether or not
// the press is over the target: an interaction anywhere makes a popup
// premature. It reports whether the visible state changed.
func (t *TooltipWidget) tooltipPressBegan() bool {
	if !t.hover && !t.shown && t.timer == nil {
		return false
	}
	t.hover = false
	return t.cancel()
}

// tooltipCursorGone cancels the tooltip when the cursor leaves the window.
func (t *TooltipWidget) tooltipCursorGone() bool {
	if !t.hover && !t.shown && t.timer == nil {
		return false
	}
	t.hover = false
	return t.cancel()
}

// leave is the shared full cancel: the cursor is no longer over the target,
// so pending and visible popups go away and a reshow needs a fresh hover.
func (t *TooltipWidget) leave() {
	if !t.hover && !t.shown && t.timer == nil {
		return
	}
	t.hover = false
	t.cancel()
}

// targetInteractive reports whether hovering the target may reveal a popup:
// the tooltip is enabled, has text and the wrapped target is not disabled.
// The target's disabled state comes from its own style metadata, so every
// built-in component reports uniformly.
func (t *TooltipWidget) targetInteractive() bool {
	if !t.enabled || t.text == "" {
		return false
	}
	if receiver, ok := t.target.(resolvedStyleReceiver); ok && receiver.styleMeta().Disabled {
		return false
	}
	return true
}

// arm schedules the delayed reveal, capturing the current generation so a
// late timer can never resurrect a cancelled tooltip.
func (t *TooltipWidget) arm() {
	if t.shown || t.timer != nil || t.service == nil {
		return
	}
	t.generation++
	generation := t.generation
	t.timer = t.service.afterTooltipDelay(tooltipHoverDelay, func() {
		t.delayedShow(generation)
	})
}

// delayedShow runs on the UI thread through App.Post when the hover delay
// elapses. The generation guard drops every stale callback — after a leave,
// a cancel, a teardown reset or a re-arm — so a late timer never shows or
// revives a popup.
func (t *TooltipWidget) delayedShow(generation int) {
	t.timer = nil
	if generation != t.generation || !t.hover || !t.targetInteractive() || t.shown || t.service == nil {
		return
	}
	if !t.service.tooltipVisible(t) {
		// The page or dialog that owns the tooltip left the visible content
		// after the timer was posted. Drop the hover so a return needs a
		// fresh pointer move instead of showing at stale bounds.
		t.hover = false
		return
	}
	popup := &tooltipPopupWidget{owner: t, block: textBlock{text: t.text, face: t.face}}
	if t.service.showTooltip(popup, t.bounds, t.popupDismissed) {
		t.shown = true
		t.popup = popup
	}
}

// popupDismissed is the overlay dismiss callback the window runs exactly
// once when the popup closes for any reason — leave, press, disable, hide,
// content replacement or window teardown.
func (t *TooltipWidget) popupDismissed() {
	t.shown = false
	t.popup = nil
}

// cancel drops a pending reveal and hides a visible popup; it reports whether
// the visible state changed.
func (t *TooltipWidget) cancel() bool {
	t.generation++
	if t.timer != nil {
		t.timer()
		t.timer = nil
	}
	if !t.shown {
		return false
	}
	if t.service != nil && t.popup != nil {
		t.service.hideTooltip(t.popup)
	}
	return true
}

// tooltipReset drops every transient interaction state without touching the
// overlay stack; the window runs it during mandatory teardown and
// unregistration, and the generation bump invalidates any in-flight timer.
func (t *TooltipWidget) tooltipReset() {
	t.generation++
	if t.timer != nil {
		t.timer()
		t.timer = nil
	}
	t.hover = false
	t.shown = false
}

// measure passes straight through to the target.
func (t *TooltipWidget) measure(constraints Constraints) Size {
	return t.target.measure(constraints)
}

// arrange records the bounds and gives the target the same rect, so the
// tooltip tracks exactly the area the target occupies.
func (t *TooltipWidget) arrange(bounds render.Rect) {
	t.bounds = bounds
	t.target.arrange(bounds)
}

// drawStyled draws only the target; the wrapper adds no chrome of its own.
func (t *TooltipWidget) drawStyled(ctx *drawContext, resolved internalstyle.Resolved) {
	drawResolvedComponent(ctx, t.target)
}

// draw paints with the last resolved style, matching the styled components.
func (t *TooltipWidget) draw(ctx *drawContext) { t.drawStyled(ctx, t.resolved) }

// handleEvent forwards broadcast events — the cursor leaving the window is
// the one pointer path that reaches a container — into the target tree.
func (t *TooltipWidget) handleEvent(e driver.Event) (handled, redraw bool) {
	return t.target.handleEvent(e)
}

// walk visits the tooltip and then the target, so style resolution, the
// focus traversal and every tree-wide injection reach the wrapped tree.
func (t *TooltipWidget) walk(visit func(component)) {
	visit(t)
	t.target.walk(visit)
}

// childComponents exposes the target to the package-internal style
// resolution and hit-test traversals, keeping the wrapper transparent.
func (t *TooltipWidget) childComponents() []component {
	return []component{t.target}
}

// arrangedBounds returns the rect recorded by the last arrange.
func (t *TooltipWidget) arrangedBounds() render.Rect { return t.bounds }

func (t *TooltipWidget) isUIComponent() {}

// setFace stores the app-owned face for the popup text block and forwards it
// into the target tree.
func (t *TooltipWidget) setFace(face *text.Face) {
	t.face = face
	setTreeFace(t.target, face)
}

// afterTooltipDelay implements tooltipService. The timer goroutine never
// touches component state: it only posts the callback to the UI thread,
// where the posted wrapper also schedules the frame that shows the popup.
func (w *Window) afterTooltipDelay(d time.Duration, fn func()) (cancel func()) {
	timer := time.AfterFunc(d, func() {
		_ = w.app.post(fn)
	})
	return func() { timer.Stop() }
}

// registerTooltip adds the widget to the hover observation set.
func (w *Window) registerTooltip(t *TooltipWidget) {
	if w.tooltips == nil {
		w.tooltips = make(map[*TooltipWidget]struct{})
	}
	w.tooltips[t] = struct{}{}
}

// unregisterTooltip removes the widget from the hover observation set,
// drops its transient state and releases the service reference, so a later
// injection — for example when the modal holding the tooltip reopens —
// registers it again instead of no-oping on the stale reference.
func (w *Window) unregisterTooltip(t *TooltipWidget) {
	if w.tooltips != nil {
		delete(w.tooltips, t)
	}
	t.tooltipReset()
	t.service = nil
}

// tooltipVisible implements tooltipService. Only visible content may arm: the
// base tree while no full-window layer covers it, plus every overlay layer at
// or above the topmost full-window layer. A hidden Tabs page is unreachable
// from every one of those trees, and a modal hides the window beneath it.
func (w *Window) tooltipVisible(t *TooltipWidget) bool {
	if t == nil {
		return false
	}
	_, ok := w.visibleTooltips()[t]
	return ok
}

// visibleTooltips returns the observed tooltips that belong to visible
// content. The routed root alone is too narrow: an anchored menu or select
// popup is the routed root while the page it floats over stays on screen, so
// the check uses the layer stack — everything at or above the topmost
// full-window layer is visible, plus the base tree when no such layer exists.
func (w *Window) visibleTooltips() map[*TooltipWidget]struct{} {
	visible := make(map[*TooltipWidget]struct{}, len(w.tooltips))
	if w.router == nil || w.router.root == nil {
		return visible
	}
	topFull := -1
	for i := len(w.overlays) - 1; i >= 0; i-- {
		if w.overlays[i].fullWindow {
			topFull = i
			break
		}
	}
	collect := func(root component) {
		if root == nil {
			return
		}
		root.walk(func(c component) {
			if t, ok := c.(*TooltipWidget); ok {
				if _, observed := w.tooltips[t]; observed {
					visible[t] = struct{}{}
				}
			}
		})
	}
	if topFull < 0 {
		collect(w.root)
		for _, layer := range w.overlays {
			collect(layer.root)
		}
		return visible
	}
	for i := topFull; i < len(w.overlays); i++ {
		collect(w.overlays[i].root)
	}
	return visible
}

// unregisterTreeTooltips drops every tooltip of one subtree from the
// observation set; window content replacement and overlay removal use it so
// stale widgets never see cursor events. Dormant subtrees are included: a
// hidden Tabs page inside a closing dialog must not keep a registration the
// visible walk cannot reach.
func (w *Window) unregisterTreeTooltips(root component) {
	if root == nil || len(w.tooltips) == 0 {
		return
	}
	walkEveryComponent(root, func(c component) {
		if t, ok := c.(*TooltipWidget); ok {
			w.unregisterTooltip(t)
		}
	})
}

// resetTooltips drops the transient state of every observed tooltip. It runs
// during mandatory teardown before the overlays are cleared: the popup
// overlay removal finishes the dismiss, and the generation bump invalidates
// any reveal timer still in flight.
func (w *Window) resetTooltips() {
	for t := range w.tooltips {
		t.tooltipReset()
	}
}

// observeTooltipPointer feeds the raw pointer state to every observed
// tooltip whose owner is visible on screen, before the event is routed.
// Running ahead of routing is what lets a tooltip hide when the cursor leaves
// its target even while the popup overlay itself owns the routed events.
// Tooltips outside the visible content — a hidden Tabs page, the window
// behind a dialog — are cancelled instead of fed the position, so stale
// bounds can never arm a popup. It reports whether any tooltip's visible
// state changed, so the window can redraw.
func (w *Window) observeTooltipPointer(event driver.Event) bool {
	if len(w.tooltips) == 0 {
		return false
	}
	switch event.Kind {
	case driver.EventMouseMove, driver.EventCursorLeave:
	case driver.EventMouseButton:
		if event.Action != driver.ActionPress {
			return false
		}
	default:
		return false
	}
	visible := w.visibleTooltips()
	changed := false
	for t := range w.tooltips {
		if _, shown := visible[t]; !shown {
			if t.tooltipCursorGone() {
				changed = true
			}
			continue
		}
		switch event.Kind {
		case driver.EventMouseMove:
			if t.tooltipCursorAt(event.Position) {
				changed = true
			}
		case driver.EventMouseButton:
			if t.tooltipPressBegan() {
				changed = true
			}
		case driver.EventCursorLeave:
			if t.tooltipCursorGone() {
				changed = true
			}
		}
	}
	return changed
}

// tooltipPopupWidget is the noninteractive overlay a tooltip shows after the
// hover delay: a small framed box with the text, anchored below the target.
// It is neither focusable nor a pointer target, so it can never take input
// away from the window that shows it; the window hover observer dismisses it
// when the cursor leaves the target.
type tooltipPopupWidget struct {
	owner    *TooltipWidget
	block    textBlock
	bounds   render.Rect
	resolved internalstyle.Resolved
}

func (p *tooltipPopupWidget) styleMeta() internalstyle.Meta {
	return internalstyle.Meta{Type: "Tooltip", Class: "popup"}
}

func (p *tooltipPopupWidget) setResolved(resolved internalstyle.Resolved) {
	p.resolved = resolved
}

// measure returns the text size plus the frame, like the select popup; an
// explicit stylesheet width or height wins over the natural size.
func (p *tooltipPopupWidget) measure(constraints Constraints) Size {
	style := tooltipPopupComponentStyle(p, p.resolved)
	return clampSize(Size{Width: style.width, Height: style.height}, constraints)
}

func (p *tooltipPopupWidget) arrange(bounds render.Rect) { p.bounds = bounds }

// draw paints the frame and the centered text. Zero-size bounds paint
// nothing, and an empty text paints the frame only.
func (p *tooltipPopupWidget) draw(ctx *drawContext) {
	if p.bounds.Width <= 0 || p.bounds.Height <= 0 {
		return
	}
	style := tooltipPopupComponentStyle(p, p.resolved)
	drawComponentBox(ctx, p.bounds, style)
	content := styleContentRect(p.bounds, style)
	if content.Width <= 0 || content.Height <= 0 {
		return
	}
	bitmap := p.block.rasterize()
	if bitmap.Width == 0 || bitmap.Height == 0 {
		return
	}
	destination := centeredBitmapRect(content, *bitmap)
	ctx.DrawText(p.block.text, driver.Point{X: destination.X, Y: destination.Y}, style.text, p.block.face)
}

// handleEvent reports no input: the popup is a display-only overlay.
func (p *tooltipPopupWidget) handleEvent(driver.Event) (handled, redraw bool) {
	return false, false
}

func (p *tooltipPopupWidget) walk(visit func(component)) { visit(p) }

func (p *tooltipPopupWidget) isUIComponent() {}

// arrangedBounds returns the rect recorded by the last arrange.
func (p *tooltipPopupWidget) arrangedBounds() render.Rect { return p.bounds }

// setFace installs the app-owned face into the text block.
func (p *tooltipPopupWidget) setFace(face *text.Face) { p.block.setFace(face) }

// tooltipPopupComponentStyle resolves the popup frame: a white rounded box
// with a thin border and the theme text color, matching the select popup.
func tooltipPopupComponentStyle(popup *tooltipPopupWidget, resolved internalstyle.Resolved) componentStyle {
	s := defaultComponentStyle()
	s.background = color(1, 1, 1)
	s.text = defaultTheme.buttonText
	s.borderColor = defaultTheme.inputBorder
	s.borderWidth = tooltipBorderWidth
	s.borderRadius = tooltipBorderRadius
	s.padding = edgePadding{top: tooltipPaddingY, right: tooltipPaddingX, bottom: tooltipPaddingY, left: tooltipPaddingX}
	s = s.merge(resolved)
	bitmap := popup.block.rasterize()
	if _, ok := styleDimension(resolved.Values, "width"); !ok {
		s.width = float64(bitmap.Width) + s.padding.horizontal() + 2*s.borderWidth
	}
	if _, ok := styleDimension(resolved.Values, "height"); !ok {
		s.height = float64(bitmap.Height) + s.padding.vertical() + 2*s.borderWidth
	}
	return s
}
