package ui

import (
	"github.com/zhoudm1743/meltemi/internal/driver"
	"github.com/zhoudm1743/meltemi/internal/render"
	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
	"github.com/zhoudm1743/meltemi/internal/text"
)

const (
	// listRowHeight is the fixed row height of a list in logical units.
	listRowHeight = 28.0
	// listPaddingX is the default horizontal content padding per side.
	listPaddingX = 10.0
	// listNaturalWidth is the minimum natural width of a list.
	listNaturalWidth = 200.0
)

// ListWidget is a vertically scrolling, virtualized list of string items
// with a single selection. Only the rows inside the viewport are drawn and
// hit-tested, so large option sets cost no more than the visible slice.
// The constructor is List: the Go namespace cannot hold a type and a
// function with the same name, so the type carries the Widget suffix.
type ListWidget struct {
	options  []string
	binding  *string
	value    string
	selected int // selected row index, -1 when nothing is selected
	enabled  bool
	focused  bool
	hover    int // hovered row index, -1 when the pointer is off every row
	pressed  bool

	bounds  render.Rect
	scrollY float64
	face    *text.Face
	blocks  []textBlock

	id       string
	class    string
	resolved internalstyle.Resolved
	onChange func(string)
}

// List creates an enabled list with the given items, bound to value. A nil
// value creates an unbound list that starts with no selection; a bound
// value that matches an item starts selected. Direct writes through the
// pointer do not notify the component; use SetValue to synchronize both
// explicitly.
func List(value *string, items ...string) *ListWidget {
	list := &ListWidget{binding: value, enabled: true, selected: -1, hover: -1}
	list.SetOptions(items...)
	if value != nil {
		if index := list.optionIndex(*value); index >= 0 {
			list.selected = index
			list.value = *value
		}
	}
	return list
}

// ID sets the stylesheet ID selector metadata and returns the list.
func (l *ListWidget) ID(value string) *ListWidget {
	l.id = value
	return l
}

// Class sets the stylesheet class selector metadata and returns the list.
func (l *ListWidget) Class(value string) *ListWidget {
	l.class = value
	return l
}

func (l *ListWidget) styleMeta() internalstyle.Meta {
	return internalstyle.Meta{
		Type: "List", ID: l.id, Class: l.class,
		Hover: l.hover >= 0, Focus: l.focused, Disabled: !l.enabled,
		Pressed: l.pressed,
	}
}

func (l *ListWidget) setResolved(resolved internalstyle.Resolved) {
	l.resolved = resolved
}

// Value returns the selected item, or "" when nothing is selected.
func (l *ListWidget) Value() string {
	return l.value
}

// SetValue selects the item with this text, synchronizes a non-nil binding
// pointer and runs the change handler — but only when the selection
// actually changes. An item that is not in the list is ignored and the
// empty string clears the selection, so invalid input is always safe.
func (l *ListWidget) SetValue(value string) {
	if value != "" && l.optionIndex(value) < 0 {
		return
	}
	if l.selected >= 0 && l.value == value {
		return
	}
	if value == "" {
		l.selected = -1
	} else {
		l.selected = l.optionIndex(value)
	}
	l.value = value
	if l.binding != nil {
		*l.binding = value
	}
	l.ensureVisible(l.selected)
	if l.onChange != nil {
		l.onChange(value)
	}
}

// Options returns a copy of the current item list.
func (l *ListWidget) Options() []string {
	return append([]string(nil), l.options...)
}

// SetOptions replaces the item list, keeping the first occurrence of
// duplicates. A selected value that survives keeps the selection; a value
// that disappears clears the selection and synchronizes the binding, all
// without firing OnChange.
func (l *ListWidget) SetOptions(items ...string) {
	l.options = l.options[:0]
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		if seen[item] {
			continue
		}
		seen[item] = true
		l.options = append(l.options, item)
	}
	l.rebuildBlocks()
	if l.value != "" {
		if index := l.optionIndex(l.value); index >= 0 {
			l.selected = index
		} else {
			l.value = ""
			l.selected = -1
			if l.binding != nil {
				*l.binding = ""
			}
		}
	}
	l.clampScrollTo(l.contentRect())
}

// Enabled reports whether the list accepts input.
func (l *ListWidget) Enabled() bool {
	return l.enabled
}

// SetEnabled toggles the disabled state; a disabled list is inert.
func (l *ListWidget) SetEnabled(enabled bool) {
	if l.enabled == enabled {
		return
	}
	l.enabled = enabled
	if !enabled {
		l.hover = -1
		l.pressed = false
	}
}

// OnChange installs the selection callback, which runs with the selected
// item text on user interaction and SetValue. It returns the list.
func (l *ListWidget) OnChange(fn func(string)) *ListWidget {
	l.onChange = fn
	return l
}

// rebuildBlocks realigns the per-item text blocks with the item list,
// preserving the installed face.
func (l *ListWidget) rebuildBlocks() {
	face := l.face
	l.blocks = make([]textBlock, len(l.options))
	for i, item := range l.options {
		l.blocks[i] = textBlock{text: item, face: face}
	}
}

func (l *ListWidget) optionBlock(index int) *textBlock {
	if index < 0 || index >= len(l.blocks) {
		return &textBlock{}
	}
	return &l.blocks[index]
}

func (l *ListWidget) optionIndex(value string) int {
	for i, item := range l.options {
		if item == value {
			return i
		}
	}
	return -1
}

// selectIndex moves the selection to index, synchronizing the binding,
// scrolling the row into view and running the change handler when notify
// is set.
func (l *ListWidget) selectIndex(index int, notify bool) bool {
	if index < 0 || index >= len(l.options) || index == l.selected {
		return false
	}
	l.selected = index
	l.value = l.options[index]
	if l.binding != nil {
		*l.binding = l.value
	}
	l.ensureVisible(index)
	if notify && l.onChange != nil {
		l.onChange(l.value)
	}
	return true
}

func (l *ListWidget) contentRect() render.Rect {
	return styleContentRect(l.bounds, listComponentStyle(l, l.resolved))
}

func (l *ListWidget) rowsHeight() float64 {
	return float64(len(l.options)) * listRowHeight
}

func (l *ListWidget) maxScroll(content render.Rect) float64 {
	return max(0, l.rowsHeight()-content.Height)
}

func (l *ListWidget) clampScrollTo(content render.Rect) {
	if content.Height <= 0 {
		l.scrollY = 0
		return
	}
	l.scrollY = min(max(l.scrollY, 0), l.maxScroll(content))
}

// ensureVisible scrolls the offset until the row is inside the viewport.
func (l *ListWidget) ensureVisible(index int) {
	content := l.contentRect()
	if index < 0 || content.Height <= 0 {
		return
	}
	top := float64(index) * listRowHeight
	bottom := top + listRowHeight
	if top < l.scrollY {
		l.scrollY = top
	}
	if bottom > l.scrollY+content.Height {
		l.scrollY = bottom - content.Height
	}
	l.clampScrollTo(content)
}

// rowAt maps a point to the row index under it, or -1 outside the content.
func (l *ListWidget) rowAt(p driver.Point) int {
	content := l.contentRect()
	if p.X < content.X || p.X >= content.X+content.Width ||
		p.Y < content.Y || p.Y >= content.Y+content.Height {
		return -1
	}
	index := int((p.Y - content.Y + l.scrollY) / listRowHeight)
	if index < 0 || index >= len(l.options) {
		return -1
	}
	return index
}

func (l *ListWidget) measure(constraints Constraints) Size {
	return l.measureStyled(constraints, l.resolved)
}

func (l *ListWidget) arrange(bounds render.Rect) {
	l.bounds = bounds
	l.clampScrollTo(l.contentRect())
}

func (l *ListWidget) draw(ctx *drawContext) {
	l.drawStyled(ctx, l.resolved)
}

// drawWithStyle paints the box, the visible rows and the selection
// highlight, clipped to the content rect so rows never paint into the
// padding ring.
func (l *ListWidget) drawWithStyle(ctx *drawContext, style componentStyle) {
	if l.bounds.Width <= 0 || l.bounds.Height <= 0 {
		return
	}
	box := style
	if l.focused && l.enabled && !box.borderColorStyled {
		box.borderColor = defaultTheme.focusBorder
	}
	drawComponentBox(ctx, l.bounds, box)
	content := styleContentRect(l.bounds, box)
	if content.Width <= 0 || content.Height <= 0 {
		return
	}
	l.clampScrollTo(content)

	ctx.SetClip(content)
	first := max(0, int(l.scrollY/listRowHeight))
	last := min(len(l.options)-1, int((l.scrollY+content.Height)/listRowHeight))
	for index := first; index <= last; index++ {
		row := render.Rect{
			X:      content.X,
			Y:      content.Y + float64(index)*listRowHeight - l.scrollY,
			Width:  content.Width,
			Height: listRowHeight,
		}
		if index == l.selected {
			ctx.DrawRect(row, box.selection)
		}
		block := l.optionBlock(index)
		bitmap := block.rasterize()
		if bitmap.Width == 0 && bitmap.Height == 0 {
			continue
		}
		ctx.DrawText(block.text, driver.Point{
			X: content.X,
			Y: row.Y + (listRowHeight-float64(bitmap.Height))/2,
		}, box.text, block.face)
	}
	ctx.ClearClip()

	if l.focused && l.enabled && !box.borderStyled && box.borderRadius <= 0 {
		for _, strip := range focusStrips(l.bounds, focusBorderWidth) {
			ctx.DrawRect(strip, defaultTheme.focusBorder)
		}
	}
}

// handleEvent implements hover tracking, click selection and keyboard
// navigation. A disabled list is fully inert.
func (l *ListWidget) handleEvent(e driver.Event) (handled, redraw bool) {
	if !l.enabled {
		return false, false
	}
	switch e.Kind {
	case driver.EventMouseMove:
		hover := l.rowAt(e.Position)
		changed := hover != l.hover
		l.hover = hover
		return true, changed
	case driver.EventMouseButton:
		if e.Button != driver.MouseButtonLeft {
			return false, false
		}
		switch e.Action {
		case driver.ActionPress:
			row := l.rowAt(e.Position)
			if row < 0 {
				return false, false
			}
			l.pressed = true
			l.selectIndex(row, true)
			return true, true
		case driver.ActionRelease:
			if !l.pressed {
				return false, false
			}
			l.pressed = false
			return true, true
		}
		return false, false
	case driver.EventKey:
		if !l.focused {
			return false, false
		}
		if e.Action != driver.ActionPress && e.Action != driver.ActionRepeat {
			return false, false
		}
		return l.handleKey(e.Key)
	}
	return false, false
}

// handleKey moves the selection with the arrow, Home/End and PageUp/PageDown
// keys. Moving past the viewport scrolls the row into view.
func (l *ListWidget) handleKey(key driver.Key) (handled, redraw bool) {
	if len(l.options) == 0 {
		return false, false
	}
	page := 1
	if content := l.contentRect(); content.Height > 0 {
		page = max(1, int(content.Height/listRowHeight)-1)
	}
	current := l.selected
	if current < 0 {
		current = 0
	}
	target := current
	switch key {
	case driver.KeyUp:
		target = max(0, current-1)
	case driver.KeyDown:
		target = min(len(l.options)-1, current+1)
	case driver.KeyHome:
		target = 0
	case driver.KeyEnd:
		target = len(l.options) - 1
	case driver.KeyPageUp:
		target = max(0, current-page)
	case driver.KeyPageDown:
		target = min(len(l.options)-1, current+page)
	default:
		return false, false
	}
	if l.selected < 0 {
		// The first navigation on an unselected list commits the first
		// row instead of moving relative to nothing.
		return true, l.selectIndex(target, true)
	}
	return true, l.selectIndex(target, true)
}

// consumeScroll scrolls through the wheel event; at the clamped edge the
// event stays unhandled so an enclosing scroll can take it.
func (l *ListWidget) consumeScroll(e driver.Event) (handled, redraw bool) {
	if !l.enabled {
		return false, false
	}
	content := l.contentRect()
	next := min(max(l.scrollY-e.ScrollY*scrollWheelStep, 0), l.maxScroll(content))
	if next == l.scrollY {
		return false, false
	}
	l.scrollY = next
	return true, true
}

func (l *ListWidget) walk(visit func(component)) {
	visit(l)
}

func (l *ListWidget) isUIComponent() {}

func (l *ListWidget) arrangedBounds() render.Rect { return l.bounds }

func (l *ListWidget) acceptsPointer() bool { return l.enabled }

func (l *ListWidget) focusable() bool { return l.enabled }

func (l *ListWidget) isFocused() bool { return l.focused }

func (l *ListWidget) setFocused(focused bool) {
	l.focused = focused
	if !focused {
		l.pressed = false
	}
}

// clearHover drops the hovered row when the router retargets the pointer.
func (l *ListWidget) clearHover() (wasHovered bool) {
	if l.hover < 0 {
		return false
	}
	l.hover = -1
	return true
}

func (l *ListWidget) setFace(face *text.Face) {
	if l.face == face {
		return
	}
	l.face = face
	l.rebuildBlocks()
}
