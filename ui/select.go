package ui

import (
	"github.com/zhoudm1743/meltemi/internal/driver"
	"github.com/zhoudm1743/meltemi/internal/render"
	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
	"github.com/zhoudm1743/meltemi/internal/text"
)

// Default select metrics from the built-in theme.
const (
	selectArrowWidth = 20.0
	selectArrowGap   = 8.0

	selectPopupMinWidth     = 120.0
	selectPopupPadding      = 4.0
	selectPopupBorderWidth  = 1.0
	selectPopupBorderRadius = 4.0
	selectItemPaddingX      = 8.0
	selectItemPaddingY      = 3.0
	selectItemMinHeight     = 24.0
	selectCheckWidth        = 20.0

	selectArrowText     = "▾"
	selectArrowOpenText = "▴"
	selectCheckText     = "✓"
)

// popupService is the package-internal seam between interactive components
// and the window overlay stack. The Window injects itself into every
// component tree it owns; Select uses it to open and close its option popup
// without importing backend types or reaching into Window state. Keeping the
// seam inside the package means a test can substitute a recording service
// and no parallel popup implementation ever appears.
type popupService interface {
	// showPopup pushes a popup overlay showing root below anchor, sized to
	// its natural size and clamped to the window viewport, gives it the
	// keyboard focus and reports whether it opened. dismiss runs exactly
	// once when the popup closes for any reason — commit, Escape, outside
	// click or window teardown; after dismiss the service returns the
	// keyboard focus to owner while the window is still interactive.
	showPopup(root component, anchor render.Rect, owner component, dismiss func()) bool
	// hidePopup dismisses the popup showing root when it is still on the
	// window overlay stack, running its dismiss callback.
	hidePopup(root component)
}

// popupServiceReceiver is implemented by components that open popup
// overlays. The window injects its popup service into every tree it owns so
// a component created before Show can still reach the overlay stack once it
// is installed.
type popupServiceReceiver interface {
	setPopupService(popupService)
}

func setTreePopupService(root component, service popupService) {
	root.walk(func(c component) {
		if receiver, ok := c.(popupServiceReceiver); ok {
			receiver.setPopupService(service)
		}
	})
}

// SelectWidget is a drop-down list bound to an optional external *string
// that both seeds the initial value and receives every change made through
// the widget. The closed control draws the current value — or the
// placeholder when empty — with a drop arrow; a click, Enter, Space or an
// arrow opens the option popup through the injected popup service, arrows
// navigate the highlight, Enter or Space commits, and Escape or an outside
// click closes without changing the value. Options are plain strings;
// duplicates collapse with the first occurrence winning, and a value that is
// not among the options shows the placeholder instead. The constructor is
// Select, mirroring the Column/ColumnLayout split.
type SelectWidget struct {
	display  textBlock // current value or placeholder
	arrow    textBlock // drop arrow glyph
	blocks   []textBlock
	bounds   render.Rect
	id       string
	class    string
	resolved internalstyle.Resolved

	options     []string
	value       string
	binding     *string
	placeholder string
	enabled     bool

	onChange func(string)

	hover   bool
	pressed bool
	focused bool

	popup          popupService
	popupOpen      bool
	popupComponent component
}

// Select creates an enabled select with the given options, bound to value. A
// nil value creates an unbound select that starts empty. Direct writes
// through the pointer do not notify the component; use SetValue to
// synchronize both explicitly.
func Select(value *string, options ...string) *SelectWidget {
	sel := &SelectWidget{binding: value, enabled: true}
	sel.SetOptions(options...)
	if value != nil && sel.optionIndex(*value) >= 0 {
		sel.value = *value
	}
	sel.display.setText(sel.displayText())
	return sel
}

// ID sets the stylesheet ID selector metadata and returns the select.
func (s *SelectWidget) ID(value string) *SelectWidget {
	s.id = value
	return s
}

// Class sets the stylesheet class selector metadata and returns the select.
func (s *SelectWidget) Class(value string) *SelectWidget {
	s.class = value
	return s
}

// Placeholder sets the text shown while the select has no value and returns
// the select for chaining.
func (s *SelectWidget) Placeholder(value string) *SelectWidget {
	s.placeholder = value
	s.display.setText(s.displayText())
	return s
}

func (s *SelectWidget) styleMeta() internalstyle.Meta {
	return internalstyle.Meta{
		Type: "Select", ID: s.id, Class: s.class,
		Hover: s.hover, Focus: s.focused, Disabled: !s.enabled,
		Pressed: s.pressed, Checked: s.popupOpen,
	}
}

func (s *SelectWidget) setResolved(resolved internalstyle.Resolved) {
	s.resolved = resolved
}

// Value returns the selected option, or "" when empty.
func (s *SelectWidget) Value() string {
	return s.value
}

// SetValue sets the current option, synchronizes a non-nil binding pointer
// and runs the change handler — but only when the value actually changes. An
// option that is not in the list is ignored, and the empty string clears the
// value, so invalid input is always safe.
func (s *SelectWidget) SetValue(value string) {
	if value != "" && s.optionIndex(value) < 0 {
		return
	}
	if s.value == value {
		return
	}
	s.value = value
	if s.binding != nil {
		*s.binding = value
	}
	s.display.setText(s.displayText())
	if s.onChange != nil {
		s.onChange(value)
	}
}

// Options returns a copy of the current option list.
func (s *SelectWidget) Options() []string {
	return append([]string(nil), s.options...)
}

// SetOptions replaces the option list, keeping the first occurrence of
// duplicates. A value that survives keeps the select unchanged; a value that
// disappears is cleared and the binding is synchronized, all without firing
// OnChange. An open popup closes because its rows and geometry are stale.
func (s *SelectWidget) SetOptions(options ...string) {
	if s.popupOpen {
		s.closePopup()
	}
	s.options = s.options[:0]
	seen := make(map[string]bool, len(options))
	for _, option := range options {
		if seen[option] {
			continue
		}
		seen[option] = true
		s.options = append(s.options, option)
	}
	s.rebuildBlocks()
	if s.value != "" && s.optionIndex(s.value) < 0 {
		s.value = ""
		if s.binding != nil {
			*s.binding = ""
		}
	}
	s.display.setText(s.displayText())
}

// rebuildBlocks realigns the per-option text blocks with the option list,
// preserving the installed face.
func (s *SelectWidget) rebuildBlocks() {
	face := s.face()
	s.blocks = make([]textBlock, len(s.options))
	for i, option := range s.options {
		s.blocks[i] = textBlock{text: option, face: face}
	}
}

// face returns the face shared by the text blocks, or nil before the App
// installs one.
func (s *SelectWidget) face() *text.Face {
	return s.display.face
}

// optionBlock returns the text block of the option at index.
func (s *SelectWidget) optionBlock(index int) *textBlock {
	return &s.blocks[index]
}

func (s *SelectWidget) optionIndex(value string) int {
	for i, option := range s.options {
		if option == value {
			return i
		}
	}
	return -1
}

// displayText reports what the closed control shows: the current value, or
// the placeholder while empty.
func (s *SelectWidget) displayText() string {
	if s.value == "" {
		return s.placeholder
	}
	return s.value
}

// Enabled reports whether the select reacts to input.
func (s *SelectWidget) Enabled() bool {
	return s.enabled
}

// SetEnabled toggles input. Disabling drops the transient hover, pressed and
// focused state and closes an open popup, so a disabled select never keeps a
// popup alive; the event router re-validates its focus on the next key
// event.
func (s *SelectWidget) SetEnabled(enabled bool) {
	if s.enabled == enabled {
		return
	}
	s.enabled = enabled
	if !enabled {
		s.hover = false
		s.pressed = false
		s.focused = false
		if s.popupOpen {
			s.closePopup()
		}
	}
}

// OnChange sets the handler SetValue and the input paths run when the value
// actually changes, and returns the select for chaining. A nil handler makes
// changes quiet.
func (s *SelectWidget) OnChange(fn func(string)) *SelectWidget {
	s.onChange = fn
	return s
}

// setPopupService installs the window popup service; the window injects it
// into every component tree it owns.
func (s *SelectWidget) setPopupService(service popupService) {
	s.popup = service
}

// togglePopup flips the popup open or closed. Opening needs an injected
// popup service and at least one option; without them the toggle is a safe
// no-op.
func (s *SelectWidget) togglePopup() {
	if !s.enabled {
		return
	}
	if s.popupOpen {
		s.closePopup()
		return
	}
	s.openPopup()
}

func (s *SelectWidget) openPopup() {
	if s.popupOpen || s.popup == nil || len(s.options) == 0 {
		return
	}
	root := newSelectPopupWidget(s)
	if s.popup.showPopup(root, s.bounds, s, s.popupDismissed) {
		s.popupOpen = true
		s.popupComponent = root
	}
}

// closePopup asks the popup service to dismiss the open popup; the service
// runs popupDismissed, which clears the local state.
func (s *SelectWidget) closePopup() {
	if s.popup == nil || s.popupComponent == nil {
		return
	}
	s.popup.hidePopup(s.popupComponent)
}

// deactivate closes an open popup when the page that owns the select becomes
// invisible, so no dropdown stays on screen or holds the router root for a
// page that cannot be seen. The popup service stays injected, so returning to
// the page restores the popup unchanged.
func (s *SelectWidget) deactivate() {
	if !s.popupOpen {
		return
	}
	if s.popup != nil && s.popupComponent != nil {
		s.popup.hidePopup(s.popupComponent)
		return
	}
	s.popupOpen = false
	s.popupComponent = nil
}

// popupDismissed is the popup close callback the window runs for every close
// reason — commit, Escape, outside click or teardown. It clears the popup
// state so no late event can resurrect the popup, and is idempotent because
// teardown dismissal can race application-initiated closes.
func (s *SelectWidget) popupDismissed() {
	s.popupOpen = false
	s.popupComponent = nil
}

// commitOption selects one option through SetValue, so binding and handler
// stay in sync exactly as for programmatic changes, and closes the popup.
func (s *SelectWidget) commitOption(value string) {
	s.SetValue(value)
	s.closePopup()
}

// measure returns the resolved natural size clamped to the constraints.
func (s *SelectWidget) measure(constraints Constraints) Size {
	return s.measureStyled(constraints, s.resolved)
}

func (s *SelectWidget) arrange(bounds render.Rect) {
	s.bounds = bounds
}

// draw paints the select with its resolved style.
func (s *SelectWidget) draw(ctx *drawContext) {
	s.drawStyled(ctx, s.resolved)
}

// drawWithStyle paints the closed control: the box, the current value or
// placeholder, and the drop arrow, flipped while the popup is open. A
// focused select rings the box in the focus color the way a checkbox rings
// its box, unless a stylesheet border color wins.
func (s *SelectWidget) drawWithStyle(ctx *drawContext, style componentStyle) {
	if s.bounds.Width <= 0 || s.bounds.Height <= 0 {
		return
	}
	box := style
	if s.focused && s.enabled && !box.borderColorStyled {
		box.borderColor = defaultTheme.focusBorder
	}
	drawComponentBox(ctx, s.bounds, box)
	content := styleContentRect(s.bounds, box)
	if content.Width <= 0 || content.Height <= 0 {
		return
	}
	arrowZone := render.Rect{
		X:      content.X + content.Width - selectArrowWidth,
		Y:      content.Y,
		Width:  selectArrowWidth,
		Height: content.Height,
	}
	textZone := intersectRects(render.Rect{
		X:      content.X,
		Y:      content.Y,
		Width:  content.Width - selectArrowWidth - selectArrowGap,
		Height: content.Height,
	}, content)
	if textZone.Width > 0 && textZone.Height > 0 {
		s.display.setText(s.displayText())
		bitmap := s.display.rasterize()
		if bitmap.Width != 0 || bitmap.Height != 0 {
			destination := centeredBitmapRect(textZone, *bitmap)
			destination.X = textZone.X
			textColor := style.text
			if s.value == "" {
				textColor = defaultTheme.inputPlaceholder
			}
			ctx.DrawText(s.display.text, driver.Point{X: destination.X, Y: destination.Y}, textColor, s.display.face)
		}
	}
	if arrowZone.Width > 0 && arrowZone.Height > 0 {
		arrowText := selectArrowText
		if s.popupOpen {
			arrowText = selectArrowOpenText
		}
		s.arrow.setText(arrowText)
		arrow := s.arrow.rasterize()
		if arrow.Width != 0 || arrow.Height != 0 {
			destination := centeredBitmapRect(arrowZone, *arrow)
			ctx.DrawText(s.arrow.text, driver.Point{X: destination.X, Y: destination.Y}, style.text, s.arrow.face)
		}
	}
}

// handleEvent implements the input half of select behavior for events aimed
// at it by the event router: hover follows moves, a left press inside arms
// the control, the matching release inside toggles the popup, and Enter,
// Space and the arrow keys open it while focused. A disabled select is
// fully inert.
func (s *SelectWidget) handleEvent(e driver.Event) (handled, redraw bool) {
	if !s.enabled {
		return false, false
	}
	switch e.Kind {
	case driver.EventMouseMove:
		inside := s.contains(e.Position)
		changed := s.hover != inside
		s.hover = inside
		return true, changed
	case driver.EventMouseButton:
		if e.Button != driver.MouseButtonLeft {
			return false, false
		}
		switch e.Action {
		case driver.ActionPress:
			if !s.contains(e.Position) {
				return false, false
			}
			changed := !s.pressed
			s.pressed = true
			return true, changed
		case driver.ActionRelease:
			if !s.pressed {
				return false, false
			}
			s.pressed = false
			if s.contains(e.Position) {
				s.togglePopup()
			}
			return true, true
		}
	case driver.EventCursorLeave:
		if !s.hover {
			return false, false
		}
		s.hover = false
		return true, true
	case driver.EventKey:
		if !s.focused || (e.Action != driver.ActionPress && e.Action != driver.ActionRepeat) {
			return false, false
		}
		switch e.Key {
		case driver.KeySpace:
			if e.Action != driver.ActionPress {
				return false, false
			}
			s.openPopup()
			return true, true
		case driver.KeyDown, driver.KeyUp:
			s.openPopup()
			return true, true
		}
	}
	return false, false
}

func (s *SelectWidget) walk(visit func(component)) {
	visit(s)
}

func (s *SelectWidget) isUIComponent() {}

// arrangedBounds returns the rect recorded by the last arrange.
func (s *SelectWidget) arrangedBounds() render.Rect { return s.bounds }

func (s *SelectWidget) acceptsPointer() bool { return true }

// contains reports whether p lies inside the arranged bounds.
func (s *SelectWidget) contains(p driver.Point) bool {
	return boundsContain(s.bounds, p)
}

// focusable reports whether the select may take focus: never while disabled.
func (s *SelectWidget) focusable() bool {
	return s.enabled
}

func (s *SelectWidget) isFocused() bool { return s.focused }

func (s *SelectWidget) setFocused(focused bool) {
	s.focused = focused
}

// activate is the keyboard half of select activation, wired to Enter by the
// event router; it toggles the popup the way a click does.
func (s *SelectWidget) activate() {
	if !s.enabled {
		return
	}
	s.togglePopup()
}

// clearHover drops the hover state when the router moves the cursor
// elsewhere; it reports whether hover was set so the caller knows whether a
// repaint is due.
func (s *SelectWidget) clearHover() (wasHovered bool) {
	wasHovered = s.hover
	s.hover = false
	return wasHovered
}

// setFace installs the app-owned face into every text block, dropping their
// cached rasterizations.
func (s *SelectWidget) setFace(face *text.Face) {
	s.display.setFace(face)
	s.arrow.setFace(face)
	for i := range s.blocks {
		s.blocks[i].setFace(face)
	}
}

// selectPopupWidget is the option list the select shows in its overlay. It
// is one focusable leaf: the popup owns the keyboard focus while open, so
// the arrow keys navigate its highlight, Enter and Space commit, and Tab
// cannot leak the focus into the underlying content. The window overlay
// routing handles Escape and outside clicks before events reach the router.
type selectPopupWidget struct {
	owner    *SelectWidget
	check    textBlock // check glyph block
	bounds   render.Rect
	resolved internalstyle.Resolved

	highlight int // highlighted option row, -1 when none
	hover     bool
	pressed   bool
	focused   bool
}

func newSelectPopupWidget(owner *SelectWidget) *selectPopupWidget {
	popup := &selectPopupWidget{owner: owner, highlight: -1}
	if index := owner.optionIndex(owner.value); index >= 0 {
		popup.highlight = index
	} else if len(owner.options) > 0 {
		popup.highlight = 0
	}
	popup.check = textBlock{text: selectCheckText, face: owner.face()}
	return popup
}

func (p *selectPopupWidget) styleMeta() internalstyle.Meta {
	return internalstyle.Meta{
		Type: "Select", Class: "popup",
		Hover: p.hover, Focus: p.focused, Pressed: p.pressed,
	}
}

func (p *selectPopupWidget) setResolved(resolved internalstyle.Resolved) {
	p.resolved = resolved
}

// rowMetrics returns the height of every option row.
func (p *selectPopupWidget) rowMetrics() []float64 {
	owner := p.owner
	heights := make([]float64, len(owner.options))
	for i := range owner.options {
		heights[i] = selectItemHeight(owner.blocks[i].rasterize())
	}
	return heights
}

// rowAt resolves the option row containing p, or -1 when p is outside every
// row. Rows tile the content rect and are additionally clipped to the popup
// bounds, so a viewport-clamped popup never hit-tests rows it cannot show.
func (p *selectPopupWidget) rowAt(point driver.Point) int {
	if len(p.owner.options) == 0 || !boundsContain(p.bounds, point) {
		return -1
	}
	content := styleContentRect(p.bounds, selectPopupComponentStyle(p, p.resolved))
	y := content.Y
	for i, height := range p.rowMetrics() {
		row := render.Rect{X: content.X, Y: y, Width: content.Width, Height: height}
		if boundsContain(row, point) {
			return i
		}
		y += height
	}
	return -1
}

func (p *selectPopupWidget) measure(constraints Constraints) Size {
	style := selectPopupComponentStyle(p, p.resolved)
	owner := p.owner
	contentWidth := selectPopupMinWidth
	contentHeight := 0.0
	for i := range owner.options {
		bitmap := owner.blocks[i].rasterize()
		contentWidth = max(contentWidth, selectCheckWidth+2*selectItemPaddingX+float64(bitmap.Width))
		contentHeight += selectItemHeight(bitmap)
	}
	natural := Size{
		Width:  contentWidth + style.padding.horizontal() + 2*style.borderWidth,
		Height: contentHeight + style.padding.vertical() + 2*style.borderWidth,
	}
	if _, ok := styleDimension(p.resolved.Values, "width"); !ok {
		style.width = natural.Width
	}
	if _, ok := styleDimension(p.resolved.Values, "height"); !ok {
		style.height = natural.Height
	}
	return clampSize(Size{Width: style.width, Height: style.height}, constraints)
}

func (p *selectPopupWidget) arrange(bounds render.Rect) {
	p.bounds = bounds
}

// draw paints the popup frame and one row per option: the highlighted row
// gets a hover fill, the selected row a check mark in the leading check
// column, and every row its option text.
func (p *selectPopupWidget) draw(ctx *drawContext) {
	style := selectPopupComponentStyle(p, p.resolved)
	drawComponentBox(ctx, p.bounds, style)
	content := styleContentRect(p.bounds, style)
	if content.Width <= 0 || content.Height <= 0 {
		return
	}
	owner := p.owner
	y := content.Y
	for i := range owner.options {
		bitmap := owner.blocks[i].rasterize()
		rowHeight := selectItemHeight(bitmap)
		row := intersectRects(render.Rect{X: content.X, Y: y, Width: content.Width, Height: rowHeight}, content)
		y += rowHeight
		if row.Width <= 0 || row.Height <= 0 {
			continue
		}
		if i == p.highlight {
			ctx.DrawRect(row, defaultTheme.buttonBackgroundHover)
		}
		if owner.options[i] == owner.value && owner.value != "" {
			check := p.check.rasterize()
			if check.Width != 0 || check.Height != 0 {
				destination := centeredBitmapRect(render.Rect{X: row.X, Y: row.Y, Width: selectCheckWidth, Height: row.Height}, *check)
				ctx.DrawText(selectCheckText, driver.Point{X: destination.X, Y: destination.Y}, style.text, p.check.face)
			}
		}
		if bitmap.Width == 0 || bitmap.Height == 0 {
			continue
		}
		textZone := intersectRects(render.Rect{
			X:      row.X + selectCheckWidth + selectItemPaddingX,
			Y:      row.Y,
			Width:  row.Width - selectCheckWidth - selectItemPaddingX,
			Height: row.Height,
		}, row)
		if textZone.Width <= 0 || textZone.Height <= 0 {
			continue
		}
		destination := centeredBitmapRect(textZone, *bitmap)
		destination.X = textZone.X
		ctx.DrawText(owner.options[i], driver.Point{X: destination.X, Y: destination.Y}, style.text, owner.blocks[i].face)
	}
}

// handleEvent implements the popup input: hover highlights the row under
// the cursor, a left press arms, the matching release on the same row
// commits, and the arrow keys, Home and End move the highlight while Enter
// and Space commit it. Escape is intentionally not handled here: the window
// overlay routing consumes it to dismiss the popup.
func (p *selectPopupWidget) handleEvent(e driver.Event) (handled, redraw bool) {
	switch e.Kind {
	case driver.EventMouseMove:
		row := p.rowAt(e.Position)
		changed := row >= 0 && row != p.highlight
		if row >= 0 {
			p.highlight = row
		}
		hover := row >= 0
		changed = changed || p.hover != hover
		p.hover = hover
		return true, changed
	case driver.EventMouseButton:
		if e.Button != driver.MouseButtonLeft {
			return false, false
		}
		switch e.Action {
		case driver.ActionPress:
			row := p.rowAt(e.Position)
			if row < 0 {
				return false, false
			}
			changed := !p.pressed
			p.pressed = true
			return true, changed
		case driver.ActionRelease:
			if !p.pressed {
				return false, false
			}
			row := p.rowAt(e.Position)
			p.pressed = false
			if row >= 0 {
				p.owner.commitOption(p.owner.options[row])
			}
			return true, true
		}
	case driver.EventCursorLeave:
		if !p.hover {
			return false, false
		}
		p.hover = false
		return true, true
	case driver.EventKey:
		if !p.focused || (e.Action != driver.ActionPress && e.Action != driver.ActionRepeat) {
			return false, false
		}
		switch e.Key {
		case driver.KeyEnter:
			if e.Action != driver.ActionPress {
				return false, false
			}
			p.commitHighlight()
			return true, true
		case driver.KeySpace:
			if e.Action != driver.ActionPress {
				return false, false
			}
			p.commitHighlight()
			return true, true
		case driver.KeyDown, driver.KeyUp, driver.KeyHome, driver.KeyEnd:
			p.moveHighlight(e.Key)
			return true, true
		}
	}
	return false, false
}

// moveHighlight navigates the highlight with the arrow keys, wrapping at
// both ends, and jumps with Home and End.
func (p *selectPopupWidget) moveHighlight(key driver.Key) {
	count := len(p.owner.options)
	if count == 0 {
		return
	}
	switch key {
	case driver.KeyHome:
		p.highlight = 0
	case driver.KeyEnd:
		p.highlight = count - 1
	case driver.KeyDown:
		p.highlight++
		if p.highlight >= count {
			p.highlight = 0
		}
	case driver.KeyUp:
		p.highlight--
		if p.highlight < 0 {
			p.highlight = count - 1
		}
	}
	if p.highlight < 0 {
		p.highlight = 0
	}
}

// commitHighlight selects the highlighted option and closes the popup.
func (p *selectPopupWidget) commitHighlight() {
	if p.highlight < 0 || p.highlight >= len(p.owner.options) {
		return
	}
	p.owner.commitOption(p.owner.options[p.highlight])
}

// activate is wired to Enter by the event router and commits the highlight,
// the same key the focused popup handles directly.
func (p *selectPopupWidget) activate() {
	p.commitHighlight()
}

func (p *selectPopupWidget) walk(visit func(component)) {
	visit(p)
}

func (p *selectPopupWidget) isUIComponent() {}

// arrangedBounds returns the rect recorded by the last arrange.
func (p *selectPopupWidget) arrangedBounds() render.Rect { return p.bounds }

func (p *selectPopupWidget) acceptsPointer() bool { return true }

func (p *selectPopupWidget) focusable() bool { return true }

func (p *selectPopupWidget) isFocused() bool { return p.focused }

func (p *selectPopupWidget) setFocused(focused bool) {
	p.focused = focused
}

// setFace installs a new face into the popup-owned check block. The option
// blocks are shared with the owner select, whose own tree walk updates them.
func (p *selectPopupWidget) setFace(face *text.Face) {
	p.check.setFace(face)
}

func (p *selectPopupWidget) clearHover() (wasHovered bool) {
	wasHovered = p.hover
	p.hover = false
	return wasHovered
}
