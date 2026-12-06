package ui

import (
	"github.com/zhoudm1743/meltemi/internal/driver"
	"github.com/zhoudm1743/meltemi/internal/render"
	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
	"github.com/zhoudm1743/meltemi/internal/text"
)

// Default tab strip metrics from the built-in theme.
const (
	tabStripMinHeight = 28.0
	tabTitlePaddingX  = 12.0
	tabTitlePaddingY  = 6.0
	tabStripLineWidth = 1.0
)

// TabModel describes one tab: the title shown in the strip and the page
// component shown while the tab is active. Construct it with Tab.
type TabModel struct {
	title   string
	content component
}

// Tab creates one tab with the given title and page content. A nil content
// is treated as an empty page, so building a tab list from optional pages
// never panics.
func Tab(title string, content Component) TabModel {
	if content == nil {
		content = Spacer()
	}
	return TabModel{title: title, content: asComponent(content)}
}

// TabsWidget is a strip of tab titles above the active page. Only the active
// page is arranged, drawn, hit-tested and visited by the focus traversal;
// inactive pages keep their component state but stay inert until their tab
// is selected again. The whole widget is one focusable control: clicking a
// title or pressing Left/Right/Home/End while the strip is focused switches
// the active tab. The constructor is Tabs, mirroring the Column/ColumnLayout
// split.
type TabsWidget struct {
	bounds   render.Rect
	id       string
	class    string
	resolved internalstyle.Resolved

	tabs    []TabModel
	titles  []textBlock
	active  int
	binding *int
	enabled bool
	strip   *tabStripWidget

	stripSize Size // natural strip size from the last measure

	face      *text.Face
	clipboard textClipboard

	popup                   popupService
	tooltip                 tooltipService
	contextMenu             contextMenuService
	compositionFocusHandler func(bool)

	onChange func(int)
}

// Tabs creates an enabled tab widget with the given pages, bound to an
// optional external *int that both seeds the initial active tab and receives
// every switch made through the widget. A nil binding starts on the first
// tab. An initial binding outside the tab range clamps into range, like
// SetValue on a slider. Direct writes through the pointer do not notify the
// widget; use SetActive to synchronize both explicitly.
func Tabs(active *int, tabs ...TabModel) *TabsWidget {
	t := &TabsWidget{tabs: append([]TabModel(nil), tabs...), binding: active, enabled: true}
	t.strip = &tabStripWidget{owner: t, hover: -1, pressedTab: -1}
	t.titles = make([]textBlock, len(t.tabs))
	for i, model := range t.tabs {
		t.titles[i] = textBlock{text: model.title}
	}
	if len(t.tabs) > 0 {
		index := 0
		if active != nil {
			index = clampTabIndex(*active, len(t.tabs))
		}
		t.active = index
	}
	return t
}

// clampTabIndex clamps index into [0, count-1]; with no tabs every index
// collapses to 0, the inert empty state.
func clampTabIndex(index, count int) int {
	if count <= 0 {
		return 0
	}
	if index < 0 {
		return 0
	}
	if index >= count {
		return count - 1
	}
	return index
}

// ID sets the stylesheet ID selector metadata and returns the tabs.
func (t *TabsWidget) ID(value string) *TabsWidget {
	t.id = value
	return t
}

// Class sets the stylesheet class selector metadata and returns the tabs.
func (t *TabsWidget) Class(value string) *TabsWidget {
	t.class = value
	return t
}

func (t *TabsWidget) styleMeta() internalstyle.Meta {
	return internalstyle.Meta{
		Type: "Tabs", ID: t.id, Class: t.class,
		Hover: t.strip.hover >= 0, Focus: t.strip.focused, Disabled: !t.enabled,
		Pressed: t.strip.pressed,
	}
}

func (t *TabsWidget) setResolved(resolved internalstyle.Resolved) {
	t.resolved = resolved
}

// Active returns the index of the active tab.
func (t *TabsWidget) Active() int {
	return t.active
}

// SetActive switches to the given tab, clamping the index into range. The
// binding is synchronized and OnChange runs only when the active tab
// actually changes.
func (t *TabsWidget) SetActive(index int) {
	t.activate(clampTabIndex(index, len(t.tabs)))
}

// activate switches to the given tab when it exists and differs from the
// current one. The new page is committed before the outgoing page releases
// its window-level resources — an open select popup, a shown or pending
// tooltip — so closing those overlays cannot return focus or routing to a
// component the router no longer reaches. The outgoing page then drops its
// transient interaction state, and the incoming page receives the stored
// face, clipboard, popup and tooltip services before the handler runs, so a
// reentrant OnChange observes the fully committed new state.
func (t *TabsWidget) activate(index int) {
	if index < 0 || index >= len(t.tabs) || index == t.active {
		return
	}
	outgoing := t.activePage()
	t.active = index
	if t.binding != nil {
		*t.binding = index
	}
	if outgoing != nil {
		deactivateTree(outgoing)
		clearPageInteraction(outgoing)
	}
	if page := t.activePage(); page != nil {
		if t.face != nil {
			setTreeFace(page, t.face)
		}
		if t.clipboard != nil {
			setTreeClipboard(page, t.clipboard)
		}
		if t.popup != nil {
			setTreePopupService(page, t.popup)
		}
		if t.tooltip != nil {
			setTreeTooltipService(page, t.tooltip)
		}
		if t.contextMenu != nil {
			setTreeContextMenuService(page, t.contextMenu)
		}
		if t.compositionFocusHandler != nil {
			setTreeCompositionFocusHandler(page, t.compositionFocusHandler)
		}
	}
	if t.onChange != nil {
		t.onChange(index)
	}
}

// activePage returns the content of the active tab, or nil for an empty tab
// list.
func (t *TabsWidget) activePage() component {
	if t.active < 0 || t.active >= len(t.tabs) {
		return nil
	}
	return t.tabs[t.active].content
}

// clearPageInteraction drops the focus and hover state of every component in
// one page subtree, so a page that becomes inactive — or belongs to disabled
// tabs — releases the keyboard focus and never keeps drawing its focus ring
// or hover chrome.
func clearPageInteraction(root component) {
	root.walk(func(c component) {
		if f, ok := c.(focusableComponent); ok {
			f.setFocused(false)
		}
		if h, ok := c.(hoverClearer); ok {
			h.clearHover()
		}
	})
}

// pageDeactivator is the package-internal hook of components that own
// window-level resources — an open popup overlay, a hover timer — which must
// be released when the page that owns them becomes invisible. Tabs runs it on
// the outgoing page and on every page it disables.
type pageDeactivator interface {
	deactivate()
}

// deactivateTree releases the window-level resources owned by one page
// subtree without unregistering anything: the injected popup and tooltip
// services stay in place, so returning to the page restores hover observation
// and popup behavior without a second registration.
func deactivateTree(root component) {
	if root == nil {
		return
	}
	root.walk(func(c component) {
		if d, ok := c.(pageDeactivator); ok {
			d.deactivate()
		}
	})
}

// deactivate releases the resources of every page when the whole widget
// disappears inside a page that became inactive, including the pages that a
// walk of the visible tree cannot reach.
func (t *TabsWidget) deactivate() {
	for i := range t.tabs {
		deactivateTree(t.tabs[i].content)
		clearPageInteraction(t.tabs[i].content)
	}
}

// walkDormant visits every page subtree — the active one included — so a
// tree-wide cleanup such as unregisterTreeTooltips releases window resources
// owned by the pages that walk cannot reach.
func (t *TabsWidget) walkDormant(visit func(component)) {
	for i := range t.tabs {
		t.tabs[i].content.walk(visit)
	}
}

// Enabled reports whether the tabs react to input.
func (t *TabsWidget) Enabled() bool {
	return t.enabled
}

// SetEnabled toggles input for the whole widget. Disabling drops the strip's
// transient state, releases every page's window-level resources and clears
// the focus and hover flags of every page, so an in-flight press cannot
// switch tabs later and no hidden or disabled page keeps drawing focus
// chrome or holding an overlay; the event router re-validates its focus on
// the next key event.
func (t *TabsWidget) SetEnabled(enabled bool) {
	if t.enabled == enabled {
		return
	}
	t.enabled = enabled
	if !enabled {
		t.strip.hover = -1
		t.strip.pressed = false
		t.strip.pressedTab = -1
		t.strip.focused = false
		for i := range t.tabs {
			deactivateTree(t.tabs[i].content)
			clearPageInteraction(t.tabs[i].content)
		}
	}
}

// OnChange sets the handler SetActive and the input paths run when the
// active tab actually changes, and returns the tabs for chaining. A nil
// handler makes switches quiet.
func (t *TabsWidget) OnChange(fn func(int)) *TabsWidget {
	t.onChange = fn
	return t
}

// setFace installs the app-owned face into the title blocks and the active
// page. The per-frame style transaction re-runs this walk, and activate
// replays the stored face to a page that becomes visible, so page content
// never rasterizes against a stale or missing face.
func (t *TabsWidget) setFace(face *text.Face) {
	t.face = face
	for i := range t.titles {
		t.titles[i].setFace(face)
	}
	if page := t.activePage(); page != nil {
		setTreeFace(page, face)
	}
}

// setClipboard stores the window clipboard and forwards it to the active
// page, so input components on a page that activates later still receive it.
func (t *TabsWidget) setClipboard(clipboard textClipboard) {
	t.clipboard = clipboard
	if page := t.activePage(); page != nil {
		setTreeClipboard(page, clipboard)
	}
}

// setPopupService stores the window popup service and forwards it to the
// active page; activate replays it, so a Select on a page that becomes
// visible later can still reach the overlay stack.
func (t *TabsWidget) setPopupService(service popupService) {
	t.popup = service
	if page := t.activePage(); page != nil {
		setTreePopupService(page, service)
	}
}

// setTooltipService stores the window tooltip service and forwards it to
// the active page; activate replays it, so a Tooltip on a page that becomes
// visible later can still reach the hover observation and overlay stack.
func (t *TabsWidget) setTooltipService(service tooltipService) {
	t.tooltip = service
	if page := t.activePage(); page != nil {
		setTreeTooltipService(page, service)
	}
}

// setContextMenuService stores the window context-menu service and forwards
// it to the active page; activate replays it, so a table on a page that
// becomes visible later can still open its menu.
func (t *TabsWidget) setContextMenuService(service contextMenuService) {
	t.contextMenu = service
	if page := t.activePage(); page != nil {
		setTreeContextMenuService(page, service)
	}
}

// setCompositionFocusHandler stores the window IME focus handler and
// forwards it to the active page; activate replays it, so inputs on later
// pages still notify the window when they take or lose focus.
func (t *TabsWidget) setCompositionFocusHandler(handler func(bool)) {
	t.compositionFocusHandler = handler
	if page := t.activePage(); page != nil {
		setTreeCompositionFocusHandler(page, handler)
	}
}

// stripContentSize is the natural size of the title strip: the title texts
// side by side with their horizontal padding on a row at least
// tabStripMinHeight tall. Before a face is installed the titles rasterize
// empty and the strip keeps its minimum height.
func (t *TabsWidget) stripContentSize() Size {
	width := 0.0
	height := 0.0
	for i := range t.titles {
		bitmap := t.titles[i].rasterize()
		width += float64(bitmap.Width) + 2*tabTitlePaddingX
		height = max(height, float64(bitmap.Height)+2*tabTitlePaddingY)
	}
	return Size{Width: width, Height: max(height, tabStripMinHeight)}
}

// stripContentRect is the arranged strip rect the titles draw and hit-test
// in.
func (t *TabsWidget) stripContentRect() render.Rect {
	return t.strip.bounds
}

// titleRects lays the title texts out side by side within content, one rect
// per tab. Every rect is intersected with content, so titles that run past
// the strip edge collapse instead of painting or hitting outside it.
func (t *TabsWidget) titleRects(content render.Rect) []render.Rect {
	rects := make([]render.Rect, len(t.titles))
	x := content.X
	for i := range t.titles {
		width := float64(t.titles[i].rasterize().Width) + 2*tabTitlePaddingX
		rects[i] = intersectRects(render.Rect{
			X:      x,
			Y:      content.Y,
			Width:  width,
			Height: content.Height,
		}, content)
		x += width
	}
	return rects
}

// measure sizes the strip and the active page: the page measures inside the
// padding with the strip height subtracted from a bounded vertical budget,
// and the natural size is the wider of strip and page by the sum of the
// heights, plus padding, clamped to the constraints. Inactive pages are not
// measured at all; they pick up their size when their tab activates.
func (t *TabsWidget) measure(constraints Constraints) Size {
	style := tabsComponentStyle(t, t.resolved)
	padding := style.padding
	inner := constraints
	inner.Min = Size{}
	if inner.Max.Width > 0 {
		inner.Max.Width = max(inner.Max.Width-padding.horizontal(), 0)
	}
	if inner.Max.Height > 0 {
		inner.Max.Height = max(inner.Max.Height-padding.vertical(), 0)
	}
	t.stripSize = clampSize(t.stripContentSize(), inner)
	pageSize := Size{}
	if page := t.activePage(); page != nil {
		pageConstraints := inner
		if pageConstraints.Max.Height > 0 {
			pageConstraints.Max.Height = max(pageConstraints.Max.Height-t.stripSize.Height, 0)
			if pageConstraints.Max.Height == 0 {
				page = nil // bounded space exhausted: the page collapses
			}
		}
		if page != nil {
			pageSize = page.measure(pageConstraints)
		}
	}
	return clampSize(Size{
		Width:  max(t.stripSize.Width, pageSize.Width) + padding.horizontal(),
		Height: t.stripSize.Height + pageSize.Height + padding.vertical(),
	}, constraints)
}

// arrange places the strip in the top band of the content rect and the
// active page in the rest. It must follow a measure with the same
// constraints: the strip height comes from the cached natural size. The
// page rect is intersected with the content rect, so degenerate bounds
// collapse the page instead of letting it draw outside the widget.
func (t *TabsWidget) arrange(bounds render.Rect) {
	style := tabsComponentStyle(t, t.resolved)
	padding := style.padding
	t.bounds = bounds
	content := intersectRects(render.Rect{
		X:      bounds.X + padding.left,
		Y:      bounds.Y + padding.top,
		Width:  bounds.Width - padding.horizontal(),
		Height: bounds.Height - padding.vertical(),
	}, bounds)
	stripHeight := min(max(t.stripSize.Height, 0), content.Height)
	t.strip.arrange(render.Rect{X: content.X, Y: content.Y, Width: content.Width, Height: stripHeight})
	if page := t.activePage(); page != nil {
		page.arrange(intersectRects(render.Rect{
			X:      content.X,
			Y:      content.Y + stripHeight,
			Width:  content.Width,
			Height: content.Height - stripHeight,
		}, content))
	}
}

// draw paints the widget chrome and the visible children; the inactive pages
// are not drawn. Zero-size bounds paint nothing.
func (t *TabsWidget) draw(ctx *drawContext) {
	if t.bounds.Width <= 0 || t.bounds.Height <= 0 {
		return
	}
	style := tabsComponentStyle(t, t.resolved)
	drawComponentBox(ctx, t.bounds, style)
	t.strip.draw(ctx)
	if page := t.activePage(); page != nil {
		drawResolvedComponent(ctx, page)
	}
}

// handleEvent forwards broadcast events — cursor leave is the only pointer
// path that reaches a container — to the visible children, so the strip and
// the active page drop their hover state exactly like children of the box
// layouts do.
func (t *TabsWidget) handleEvent(e driver.Event) (handled, redraw bool) {
	for _, child := range t.childComponents() {
		h, r := child.handleEvent(e)
		handled = handled || h
		redraw = redraw || r
	}
	return handled, redraw
}

// walk visits the tabs widget and then the visible children in order — the
// strip first, then the active page. Inactive pages stay out of the walk, so
// the Tab focus traversal and the composition cleanup never reach a hidden
// page; the focusableComponent check in the router does the rest.
func (t *TabsWidget) walk(visit func(component)) {
	visit(t)
	for _, child := range t.childComponents() {
		child.walk(visit)
	}
}

// childComponents exposes the visible children — the strip and the active
// page — to the package-internal style resolution and hit-test traversals.
// A disabled widget exposes nothing, making the whole tab area inert, while
// the pages keep their state for when the widget is enabled again.
func (t *TabsWidget) childComponents() []component {
	if !t.enabled {
		return nil
	}
	children := []component{t.strip}
	if page := t.activePage(); page != nil {
		children = append(children, page)
	}
	return children
}

// arrangedBounds returns the rect recorded by the last arrange.
func (t *TabsWidget) arrangedBounds() render.Rect { return t.bounds }

func (t *TabsWidget) isUIComponent() {}

// tabStripWidget is the internal title bar of a TabsWidget: one focusable,
// pointer-accepting leaf that draws the titles, hit-tests them and turns
// clicks and Left/Right/Home/End into tab switches on the owner. It is not
// styled on its own; it derives its palette from the owner's resolved style.
type tabStripWidget struct {
	owner  *TabsWidget
	bounds render.Rect

	hover      int // title under the cursor, -1 when none
	pressed    bool
	pressedTab int // title that armed the current press, -1 when none
	focused    bool
}

// draw paints the strip background, the separator line under the titles, the
// per-title fills — active, pressed, then hover — and the title texts.
// Degenerate bounds paint nothing.
func (s *tabStripWidget) draw(ctx *drawContext) {
	owner := s.owner
	if s.bounds.Width <= 0 || s.bounds.Height <= 0 {
		return
	}
	style := tabsComponentStyle(owner, owner.resolved)
	ctx.DrawRect(s.bounds, defaultTheme.tabStripBackground)
	line := intersectRects(render.Rect{
		X:      s.bounds.X,
		Y:      s.bounds.Y + s.bounds.Height - tabStripLineWidth,
		Width:  s.bounds.Width,
		Height: tabStripLineWidth,
	}, s.bounds)
	ctx.DrawRect(line, defaultTheme.tabTitleSeparator)
	rects := owner.titleRects(owner.stripContentRect())
	for i := range rects {
		if rects[i].Width <= 0 || rects[i].Height <= 0 {
			continue
		}
		switch {
		case i == owner.active:
			ctx.DrawRect(rects[i], defaultTheme.tabTitleActiveBackground)
		case s.pressed && s.pressedTab == i:
			ctx.DrawRect(rects[i], defaultTheme.buttonBackgroundActive)
		case s.hover == i:
			ctx.DrawRect(rects[i], defaultTheme.buttonBackgroundHover)
		}
	}
	for i := range rects {
		bitmap := owner.titles[i].rasterize()
		if bitmap.Width == 0 || bitmap.Height == 0 {
			continue
		}
		destination := centeredBitmapRect(rects[i], *bitmap)
		ctx.DrawText(owner.titles[i].text, driver.Point{X: destination.X, Y: destination.Y}, style.text, owner.titles[i].face)
	}
	// The focus ring follows the strip bounds exactly like the button focus
	// ring; a disabled strip never draws one.
	if s.focused && owner.enabled {
		for _, strip := range focusStrips(s.bounds, focusBorderWidth) {
			ctx.DrawRect(strip, defaultTheme.focusBorder)
		}
	}
}

// titleAt resolves the title containing p, or -1 when p is outside every
// title rect. Zero-size rects contain nothing.
func (s *tabStripWidget) titleAt(p driver.Point) int {
	if !s.contains(p) {
		return -1
	}
	rects := s.owner.titleRects(s.owner.stripContentRect())
	for i := range rects {
		if boundsContain(rects[i], p) {
			return i
		}
	}
	return -1
}

// handleEvent implements the strip input behavior for events aimed at it by
// the event router: hover follows the titles, a left press on a title arms
// it, the release activates the tab only when it lands on the same title —
// a release on another title, outside the strip or the router's synthetic
// teardown release cancels — and Left/Right/Home/End walk the tabs while
// the strip is focused. A disabled widget is fully inert because the router
// can no longer hit-test into it; the guard stays for direct delivery.
func (s *tabStripWidget) handleEvent(e driver.Event) (handled, redraw bool) {
	if !s.owner.enabled {
		return false, false
	}
	switch e.Kind {
	case driver.EventMouseMove:
		title := s.titleAt(e.Position)
		changed := s.hover != title
		s.hover = title
		return true, changed
	case driver.EventMouseButton:
		if e.Button != driver.MouseButtonLeft {
			return false, false
		}
		switch e.Action {
		case driver.ActionPress:
			title := s.titleAt(e.Position)
			if title < 0 {
				return false, false
			}
			changed := !s.pressed || s.pressedTab != title
			s.pressed = true
			s.pressedTab = title
			return true, changed
		case driver.ActionRelease:
			if !s.pressed {
				return false, false
			}
			pressedTab := s.pressedTab
			s.pressed = false
			s.pressedTab = -1
			// The release activates only on the armed title itself; a
			// release on another title or outside the strip — including the
			// synthetic outside release the router sends on teardown —
			// cancels instead of switching.
			if title := s.titleAt(e.Position); title >= 0 && title == pressedTab {
				s.owner.activate(title)
			}
			return true, true
		}
	case driver.EventCursorLeave:
		if s.hover < 0 {
			return false, false
		}
		s.hover = -1
		return true, true
	case driver.EventKey:
		if !s.focused || (e.Action != driver.ActionPress && e.Action != driver.ActionRepeat) {
			return false, false
		}
		return s.handleKey(e.Key)
	}
	return false, false
}

// handleKey switches tabs with Left and Right, wrapping at both ends, and
// jumps with Home and End. A key that lands on the current tab is still
// handled but redraws nothing.
func (s *tabStripWidget) handleKey(key driver.Key) (handled, redraw bool) {
	count := len(s.owner.tabs)
	if count == 0 {
		return false, false
	}
	commit := func(next int) (bool, bool) {
		changed := next != s.owner.active
		s.owner.activate(next)
		return true, changed
	}
	switch key {
	case driver.KeyLeft:
		next := s.owner.active - 1
		if next < 0 {
			next = count - 1
		}
		return commit(next)
	case driver.KeyRight:
		return commit((s.owner.active + 1) % count)
	case driver.KeyHome:
		return commit(0)
	case driver.KeyEnd:
		return commit(count - 1)
	}
	return false, false
}

func (s *tabStripWidget) measure(constraints Constraints) Size {
	return clampSize(s.owner.stripContentSize(), constraints)
}

func (s *tabStripWidget) arrange(bounds render.Rect) { s.bounds = bounds }

func (s *tabStripWidget) walk(visit func(component)) { visit(s) }

func (s *tabStripWidget) isUIComponent() {}

// arrangedBounds returns the rect recorded by the last arrange.
func (s *tabStripWidget) arrangedBounds() render.Rect { return s.bounds }

func (s *tabStripWidget) acceptsPointer() bool { return true }

// contains reports whether p lies inside the arranged strip bounds.
func (s *tabStripWidget) contains(p driver.Point) bool {
	return boundsContain(s.bounds, p)
}

// focusable reports whether the strip may take focus: never while the tabs
// are disabled.
func (s *tabStripWidget) focusable() bool {
	return s.owner.enabled
}

func (s *tabStripWidget) isFocused() bool { return s.focused }

func (s *tabStripWidget) setFocused(focused bool) { s.focused = focused }

// clearHover drops the hover state when the router moves the cursor
// elsewhere; it reports whether hover was set so the caller knows whether a
// repaint is due.
func (s *tabStripWidget) clearHover() (wasHovered bool) {
	wasHovered = s.hover >= 0
	s.hover = -1
	return wasHovered
}
