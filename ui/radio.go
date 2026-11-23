package ui

import (
	"github.com/zhoudm1743/meltemi/internal/driver"
	"github.com/zhoudm1743/meltemi/internal/render"
	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
	"github.com/zhoudm1743/meltemi/internal/text"
)

// Default radio group metrics from the built-in theme.
const (
	radioIndicatorSize = 18.0
	radioTextGap       = 8.0
	radioBorderWidth   = 1.5
	radioDotInset      = 5.0
)

// RadioGroupWidget is a vertical group of radio options bound to an optional
// external *string that both seeds the initial selection and receives every
// change made through the widget. The whole group is one focusable control:
// arrow keys cycle the selection (wrapping at both ends), Home and End jump
// to the first and last option, and a click selects the option under the
// cursor. Options are plain strings; duplicates collapse with the first
// occurrence winning, and a value that is not among the options selects
// nothing. The constructor is RadioGroup, mirroring the Column/ColumnLayout
// split.
type RadioGroupWidget struct {
	bounds   render.Rect
	id       string
	class    string
	resolved internalstyle.Resolved

	options []string
	blocks  []textBlock
	value   string
	binding *string
	enabled bool

	onChange func(string)

	hover      int // option row under the cursor, -1 when none
	pressed    bool
	pressedRow int // row that armed the current press, -1 when none
	focused    bool
}

// RadioGroup creates an enabled radio group with the given options, bound to
// value. A nil value creates an unbound group that starts unselected. Direct
// writes through the pointer do not notify the component; use SetValue to
// synchronize both explicitly.
func RadioGroup(value *string, options ...string) *RadioGroupWidget {
	rg := &RadioGroupWidget{binding: value, enabled: true, hover: -1, pressedRow: -1}
	rg.SetOptions(options...)
	if value != nil && rg.optionIndex(*value) >= 0 {
		rg.value = *value
	}
	return rg
}

// ID sets the stylesheet ID selector metadata and returns the radio group.
func (r *RadioGroupWidget) ID(value string) *RadioGroupWidget {
	r.id = value
	return r
}

// Class sets the stylesheet class selector metadata and returns the radio
// group.
func (r *RadioGroupWidget) Class(value string) *RadioGroupWidget {
	r.class = value
	return r
}

func (r *RadioGroupWidget) styleMeta() internalstyle.Meta {
	return internalstyle.Meta{
		Type: "RadioGroup", ID: r.id, Class: r.class,
		Hover: r.hover >= 0, Focus: r.focused, Disabled: !r.enabled,
		Checked: r.value != "", Pressed: r.pressed,
	}
}

func (r *RadioGroupWidget) setResolved(resolved internalstyle.Resolved) {
	r.resolved = resolved
}

// Value returns the selected option, or "" when nothing is selected.
func (r *RadioGroupWidget) Value() string {
	return r.value
}

// SetValue selects the given option, synchronizes a non-nil binding pointer
// and runs the change handler — but only when the value actually changes.
// An option that is not in the list is ignored, and the empty string clears
// the selection, so invalid input is always safe.
func (r *RadioGroupWidget) SetValue(value string) {
	if value != "" && r.optionIndex(value) < 0 {
		return
	}
	if r.value == value {
		return
	}
	r.value = value
	if r.binding != nil {
		*r.binding = value
	}
	if r.onChange != nil {
		r.onChange(value)
	}
}

// Options returns a copy of the current option list.
func (r *RadioGroupWidget) Options() []string {
	return append([]string(nil), r.options...)
}

// SetOptions replaces the option list, keeping the first occurrence of
// duplicates. A selection that survives keeps the group unchanged; a
// selection that disappears is cleared and the binding is synchronized, all
// without firing OnChange.
func (r *RadioGroupWidget) SetOptions(options ...string) {
	r.options = r.options[:0]
	seen := make(map[string]bool, len(options))
	for _, option := range options {
		if seen[option] {
			continue
		}
		seen[option] = true
		r.options = append(r.options, option)
	}
	r.rebuildBlocks()
	if r.value != "" && r.optionIndex(r.value) < 0 {
		r.value = ""
		if r.binding != nil {
			*r.binding = ""
		}
	}
	r.hover = -1
	r.pressed = false
	r.pressedRow = -1
}

// rebuildBlocks realigns the per-option text blocks with the option list,
// preserving the installed face.
func (r *RadioGroupWidget) rebuildBlocks() {
	face := r.face()
	blocks := make([]textBlock, len(r.options))
	for i, option := range r.options {
		blocks[i] = textBlock{text: option, face: face}
	}
	r.blocks = blocks
}

// face returns the face shared by the option blocks, or nil before the App
// installs one.
func (r *RadioGroupWidget) face() *text.Face {
	if len(r.blocks) == 0 {
		return nil
	}
	return r.blocks[0].face
}

// Enabled reports whether the radio group reacts to input.
func (r *RadioGroupWidget) Enabled() bool {
	return r.enabled
}

// SetEnabled toggles input. Disabling drops the transient hover, pressed and
// focused state, so an in-flight press cannot select later and a disabled
// group never keeps drawing its focus ring; the event router re-validates
// its focus on the next key event.
func (r *RadioGroupWidget) SetEnabled(enabled bool) {
	if r.enabled == enabled {
		return
	}
	r.enabled = enabled
	if !enabled {
		r.hover = -1
		r.pressed = false
		r.pressedRow = -1
		r.focused = false
	}
}

// OnChange sets the handler SetValue and the input paths run when the
// selection actually changes, and returns the radio group for chaining. A
// nil handler makes changes quiet.
func (r *RadioGroupWidget) OnChange(fn func(string)) *RadioGroupWidget {
	r.onChange = fn
	return r
}

func (r *RadioGroupWidget) optionIndex(value string) int {
	for i, option := range r.options {
		if option == value {
			return i
		}
	}
	return -1
}

// rowHeights returns the height of every option row: the larger of the
// indicator and the rasterized option text.
func (r *RadioGroupWidget) rowHeights() []float64 {
	heights := make([]float64, len(r.blocks))
	for i := range r.blocks {
		heights[i] = max(radioIndicatorSize, float64(r.blocks[i].rasterize().Height))
	}
	return heights
}

// contentRect insets the arranged bounds by padding only: the ring border
// styles the indicator, not a frame around the group.
func (r *RadioGroupWidget) contentRect(style componentStyle) render.Rect {
	return intersectRects(render.Rect{
		X:      r.bounds.X + style.padding.left,
		Y:      r.bounds.Y + style.padding.top,
		Width:  r.bounds.Width - style.padding.horizontal(),
		Height: r.bounds.Height - style.padding.vertical(),
	}, r.bounds)
}

// rowAt resolves the option row containing p, or -1 when p is outside every
// row. Rows tile the content rect top to bottom; a group with no face
// measures its text as empty but keeps its indicator-sized rows.
func (r *RadioGroupWidget) rowAt(p driver.Point) int {
	if len(r.blocks) == 0 || !boundsContain(r.bounds, p) {
		return -1
	}
	content := r.contentRect(radioGroupComponentStyle(r, r.resolved))
	y := content.Y
	for i, height := range r.rowHeights() {
		if p.X >= content.X && p.X < content.X+content.Width && p.Y >= y && p.Y < y+height {
			return i
		}
		y += height
	}
	return -1
}

// measure returns the resolved natural size — indicator, gap and the widest
// option per row, stacked — clamped to the constraints.
func (r *RadioGroupWidget) measure(constraints Constraints) Size {
	return r.measureStyled(constraints, r.resolved)
}

func (r *RadioGroupWidget) arrange(bounds render.Rect) {
	r.bounds = bounds
}

// draw paints the radio group with its resolved style.
func (r *RadioGroupWidget) draw(ctx *drawContext) {
	r.drawStyled(ctx, r.resolved)
}

// drawWithStyle paints one indicator ring and label per option row. The ring
// fill is the stylesheet background (the theme's accent by default when the
// option is selected), the dot marks the selection and needs no font
// support, and a focused group rings the selected indicator in the focus
// color exactly like a checkbox does. Degenerate bounds collapse every row
// to nothing instead of painting outside itself.
func (r *RadioGroupWidget) drawWithStyle(ctx *drawContext, style componentStyle) {
	if len(r.blocks) == 0 {
		return
	}
	content := r.contentRect(style)
	y := content.Y
	for i := range r.blocks {
		rowHeight := max(radioIndicatorSize, float64(r.blocks[i].rasterize().Height))
		row := render.Rect{X: content.X, Y: y, Width: content.Width, Height: rowHeight}
		y += rowHeight
		indicator := intersectRects(render.Rect{
			X:      row.X,
			Y:      row.Y + (row.Height-radioIndicatorSize)/2,
			Width:  radioIndicatorSize,
			Height: radioIndicatorSize,
		}, row)
		if indicator.Width <= 0 || indicator.Height <= 0 {
			continue
		}
		ctx.DrawRoundedRect(indicator, style.background, radioIndicatorSize/2)
		if r.options[i] == r.value && r.value != "" {
			dot := render.Rect{
				X:      indicator.X + radioDotInset,
				Y:      indicator.Y + radioDotInset,
				Width:  radioIndicatorSize - 2*radioDotInset,
				Height: radioIndicatorSize - 2*radioDotInset,
			}
			if dot.Width > 0 && dot.Height > 0 {
				dotColor := r.dotColor(defaultTheme)
				if style.backgroundStyled {
					dotColor = style.background
				}
				ctx.DrawRoundedRect(dot, dotColor, dot.Width/2)
			}
		}
		ringColor := style.borderColor
		if r.focused && r.enabled && !style.borderColorStyled {
			ringColor = defaultTheme.focusBorder
		}
		ctx.DrawRoundedBorder(indicator, ringColor, radioIndicatorSize/2, style.borderWidth)
		bitmap := r.blocks[i].rasterize()
		if bitmap.Width == 0 || bitmap.Height == 0 {
			continue
		}
		label := intersectRects(render.Rect{
			X:      row.X + radioIndicatorSize + radioTextGap,
			Y:      row.Y,
			Width:  row.Width - radioIndicatorSize - radioTextGap,
			Height: row.Height,
		}, row)
		if label.Width <= 0 || label.Height <= 0 {
			continue
		}
		destination := centeredBitmapRect(label, *bitmap)
		ctx.DrawText(r.options[i], driver.Point{X: destination.X, Y: destination.Y}, style.text, r.blocks[i].face)
	}
}

// dotColor selects the selection dot color by state: disabled first, then
// the accent.
func (r *RadioGroupWidget) dotColor(theme *theme) render.Color {
	if !r.enabled {
		return theme.buttonTextDisabled
	}
	return theme.checkboxChecked
}

// handleEvent implements the input half of radio group behavior for events
// aimed at it by the event router: hover follows the option rows, a left
// press inside arms that row, the matching release on the same row selects
// it, and arrow keys cycle the selection while focused. A disabled group is
// fully inert.
func (r *RadioGroupWidget) handleEvent(e driver.Event) (handled, redraw bool) {
	if !r.enabled {
		return false, false
	}
	switch e.Kind {
	case driver.EventMouseMove:
		row := r.rowAt(e.Position)
		changed := r.hover != row
		r.hover = row
		return true, changed
	case driver.EventMouseButton:
		if e.Button != driver.MouseButtonLeft {
			return false, false
		}
		switch e.Action {
		case driver.ActionPress:
			row := r.rowAt(e.Position)
			if row < 0 {
				return false, false
			}
			changed := !r.pressed || r.pressedRow != row
			r.pressed = true
			r.pressedRow = row
			return true, changed
		case driver.ActionRelease:
			if !r.pressed {
				return false, false
			}
			row := r.rowAt(e.Position)
			pressedRow := r.pressedRow
			r.pressed = false
			r.pressedRow = -1
			if row >= 0 && row == pressedRow {
				r.SetValue(r.options[row])
			}
			return true, true
		}
	case driver.EventCursorLeave:
		if r.hover < 0 {
			return false, false
		}
		r.hover = -1
		return true, true
	case driver.EventKey:
		if !r.focused || (e.Action != driver.ActionPress && e.Action != driver.ActionRepeat) {
			return false, false
		}
		return r.handleKey(e.Key)
	}
	return false, false
}

// handleKey cycles the selection with the arrow keys, wrapping at both ends,
// and jumps with Home and End. With no selection, Down and Right pick the
// first option while Up and Left pick the last.
func (r *RadioGroupWidget) handleKey(key driver.Key) (handled, redraw bool) {
	count := len(r.options)
	if count == 0 {
		return false, false
	}
	index := r.optionIndex(r.value)
	commit := func(next int) (bool, bool) {
		if next < 0 {
			next = count - 1
		} else if next >= count {
			next = 0
		}
		r.SetValue(r.options[next])
		return true, true
	}
	switch key {
	case driver.KeyDown, driver.KeyRight:
		if index < 0 {
			return commit(0)
		}
		return commit(index + 1)
	case driver.KeyUp, driver.KeyLeft:
		if index < 0 {
			return commit(count - 1)
		}
		return commit(index - 1)
	case driver.KeyHome:
		return commit(0)
	case driver.KeyEnd:
		return commit(count - 1)
	}
	return false, false
}

func (r *RadioGroupWidget) walk(visit func(component)) {
	visit(r)
}

func (r *RadioGroupWidget) isUIComponent() {}

// arrangedBounds returns the rect recorded by the last arrange.
func (r *RadioGroupWidget) arrangedBounds() render.Rect { return r.bounds }

func (r *RadioGroupWidget) acceptsPointer() bool { return true }

// contains reports whether p lies inside the arranged bounds.
func (r *RadioGroupWidget) contains(p driver.Point) bool {
	return boundsContain(r.bounds, p)
}

// focusable reports whether the radio group may take focus: never while
// disabled.
func (r *RadioGroupWidget) focusable() bool {
	return r.enabled
}

func (r *RadioGroupWidget) isFocused() bool { return r.focused }

func (r *RadioGroupWidget) setFocused(focused bool) {
	r.focused = focused
}

// clearHover drops the hover state when the router moves the cursor
// elsewhere; it reports whether hover was set so the caller knows whether a
// repaint is due.
func (r *RadioGroupWidget) clearHover() (wasHovered bool) {
	wasHovered = r.hover >= 0
	r.hover = -1
	return wasHovered
}

// setFace installs the app-owned face into every option block, dropping
// their cached rasterizations.
func (r *RadioGroupWidget) setFace(face *text.Face) {
	for i := range r.blocks {
		r.blocks[i].setFace(face)
	}
}
