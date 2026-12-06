package ui

import (
	"github.com/zhoudm1743/meltemi/internal/driver"
	"github.com/zhoudm1743/meltemi/internal/render"
	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
	"github.com/zhoudm1743/meltemi/internal/text"
)

const (
	// tableRowHeight is the fixed body row height in logical units.
	tableRowHeight = 28.0
	// tableHeaderHeight is the fixed header row height.
	tableHeaderHeight = 28.0
	// tableCellPaddingX is the horizontal padding inside one cell.
	tableCellPaddingX = 8.0
	// tableDefaultColumnWidth is the natural width of a flexible column.
	tableDefaultColumnWidth = 100.0
	// tableNaturalWidth is the minimum natural width of a table.
	tableNaturalWidth = 200.0
)

// TableWidget is a read-only, vertically virtualized string table with a
// fixed header, optional single-row selection and built-in scrolling. Only
// the rows inside the viewport are drawn and hit-tested. Cell text is
// clipped to its column, so narrow columns never bleed into their
// neighbours.
type TableWidget struct {
	headers  []string
	rows     [][]string
	widths   []float64 // explicit column widths; <=0 columns share the rest
	selected int       // selected row index, -1 when none
	enabled  bool
	focused  bool
	hover    int // hovered body row index, -1 when off every row
	pressed  bool
	bounds   render.Rect
	scrollX  float64
	scrollY  float64
	face     *text.Face
	header   []textBlock
	cells    [][]textBlock

	id       string
	class    string
	resolved internalstyle.Resolved
	onSelect func(int)
}

// Table creates an enabled table with the given header row and string
// rows. Rows shorter than the header are padded with empty cells; extra
// cells beyond the header are ignored. Selection starts empty; clicking a
// row or the arrow keys select through OnSelect.
func Table(headers []string, rows [][]string) *TableWidget {
	table := &TableWidget{enabled: true, selected: -1, hover: -1}
	table.headers = append([]string(nil), headers...)
	table.SetRows(rows)
	return table
}

// ID sets the stylesheet ID selector metadata and returns the table.
func (t *TableWidget) ID(value string) *TableWidget {
	t.id = value
	return t
}

// Class sets the stylesheet class selector metadata and returns the table.
func (t *TableWidget) Class(value string) *TableWidget {
	t.class = value
	return t
}

// Widths sets explicit column widths in logical units. A zero or missing
// entry makes that column share the remaining content width evenly.
func (t *TableWidget) Widths(widths ...float64) *TableWidget {
	t.widths = append([]float64(nil), widths...)
	return t
}

func (t *TableWidget) styleMeta() internalstyle.Meta {
	return internalstyle.Meta{
		Type: "Table", ID: t.id, Class: t.class,
		Hover: t.hover >= 0, Focus: t.focused, Disabled: !t.enabled,
		Pressed: t.pressed,
	}
}

func (t *TableWidget) setResolved(resolved internalstyle.Resolved) {
	t.resolved = resolved
}

// Rows returns a copy of the current data rows.
func (t *TableWidget) Rows() [][]string {
	rows := make([][]string, len(t.rows))
	for i, row := range t.rows {
		rows[i] = append([]string(nil), row...)
	}
	return rows
}

// SetRows replaces the data rows. Cells beyond the header columns are
// dropped, short rows are padded, the selection is clamped into range and
// the scroll offset re-clamps. The change never fires OnSelect.
func (t *TableWidget) SetRows(rows [][]string) {
	columns := len(t.headers)
	t.rows = make([][]string, len(rows))
	t.cells = make([][]textBlock, len(rows))
	for i, row := range rows {
		cells := make([]string, columns)
		copy(cells, row)
		t.rows[i] = cells
		t.cells[i] = t.buildRowBlocks(cells)
	}
	if t.selected >= len(t.rows) {
		t.selected = -1
	}
	if t.hover >= len(t.rows) {
		t.hover = -1
	}
	t.header = t.buildRowBlocks(t.headers)
	t.clampScrollTo(t.contentRect())
}

// buildRowBlocks rasterizes one row of cell texts, preserving the face.
func (t *TableWidget) buildRowBlocks(values []string) []textBlock {
	blocks := make([]textBlock, len(values))
	for i, value := range values {
		blocks[i] = textBlock{text: value, face: t.face}
	}
	return blocks
}

// Selected returns the selected row index, or -1.
func (t *TableWidget) Selected() int {
	return t.selected
}

// SetSelected selects a row index, clamps it into range (negative clears),
// scrolls it into view and runs the selection handler when it changes.
func (t *TableWidget) SetSelected(index int) {
	if index >= len(t.rows) {
		index = len(t.rows) - 1
	}
	if index < 0 {
		index = -1
	}
	if t.selected == index {
		return
	}
	t.selected = index
	t.ensureVisible(index)
	if t.onSelect != nil {
		t.onSelect(index)
	}
}

// OnSelect installs the row selection callback and returns the table.
func (t *TableWidget) OnSelect(fn func(int)) *TableWidget {
	t.onSelect = fn
	return t
}

// Enabled reports whether the table accepts input.
func (t *TableWidget) Enabled() bool {
	return t.enabled
}

// SetEnabled toggles the disabled state; a disabled table is inert.
func (t *TableWidget) SetEnabled(enabled bool) {
	if t.enabled == enabled {
		return
	}
	t.enabled = enabled
	if !enabled {
		t.hover = -1
		t.pressed = false
	}
}

func (t *TableWidget) contentRect() render.Rect {
	return styleContentRect(t.bounds, tableComponentStyle(t, t.resolved))
}

// columnWidths distributes the content width across the columns: explicit
// widths stay, flexible columns share the rest (at least one pixel each).
func (t *TableWidget) columnWidths(content render.Rect) []float64 {
	widths := make([]float64, len(t.headers))
	explicit := 0.0
	flexible := 0
	for i := range widths {
		if i < len(t.widths) && t.widths[i] > 0 {
			widths[i] = t.widths[i]
			explicit += t.widths[i]
		} else {
			flexible++
		}
	}
	if flexible > 0 {
		share := max((content.Width-explicit)/float64(flexible), 1)
		for i := range widths {
			if widths[i] <= 0 {
				widths[i] = share
			}
		}
	}
	return widths
}

func (t *TableWidget) rowsHeight() float64 {
	return float64(len(t.rows)) * tableRowHeight
}

func (t *TableWidget) bodyHeight(content render.Rect) float64 {
	return max(0, content.Height-tableHeaderHeight)
}

func (t *TableWidget) maxScrollX(content render.Rect) float64 {
	total := 0.0
	for _, width := range t.columnWidths(content) {
		total += width
	}
	return max(0, total-content.Width)
}

func (t *TableWidget) maxScrollY(content render.Rect) float64 {
	return max(0, t.rowsHeight()-t.bodyHeight(content))
}

func (t *TableWidget) clampScrollTo(content render.Rect) {
	if content.Width <= 0 || content.Height <= 0 {
		t.scrollX, t.scrollY = 0, 0
		return
	}
	t.scrollX = min(max(t.scrollX, 0), t.maxScrollX(content))
	t.scrollY = min(max(t.scrollY, 0), t.maxScrollY(content))
}

func (t *TableWidget) ensureVisible(index int) {
	content := t.contentRect()
	body := t.bodyHeight(content)
	if index < 0 || body <= 0 {
		return
	}
	top := float64(index) * tableRowHeight
	bottom := top + tableRowHeight
	if top < t.scrollY {
		t.scrollY = top
	}
	if bottom > t.scrollY+body {
		t.scrollY = bottom - body
	}
	t.clampScrollTo(content)
}

// rowAt maps a point to the body row index under it, or -1.
func (t *TableWidget) rowAt(p driver.Point) int {
	content := t.contentRect()
	bodyTop := content.Y + tableHeaderHeight
	if p.X < content.X || p.X >= content.X+content.Width ||
		p.Y < bodyTop || p.Y >= bodyTop+t.bodyHeight(content) {
		return -1
	}
	index := int((p.Y - bodyTop + t.scrollY) / tableRowHeight)
	if index < 0 || index >= len(t.rows) {
		return -1
	}
	return index
}

func (t *TableWidget) measure(constraints Constraints) Size {
	return t.measureStyled(constraints, t.resolved)
}

func (t *TableWidget) arrange(bounds render.Rect) {
	t.bounds = bounds
	t.clampScrollTo(t.contentRect())
}

func (t *TableWidget) draw(ctx *drawContext) {
	t.drawStyled(ctx, t.resolved)
}

// drawWithStyle paints the box, the fixed header and the visible body
// rows. Header and rows share the horizontal scroll offset; rows scroll
// vertically inside the body area only.
func (t *TableWidget) drawWithStyle(ctx *drawContext, style componentStyle) {
	if t.bounds.Width <= 0 || t.bounds.Height <= 0 {
		return
	}
	box := style
	if t.focused && t.enabled && !box.borderColorStyled {
		box.borderColor = defaultTheme.focusBorder
	}
	drawComponentBox(ctx, t.bounds, box)
	content := styleContentRect(t.bounds, box)
	if content.Width <= 0 || content.Height <= 0 {
		return
	}
	t.clampScrollTo(content)
	widths := t.columnWidths(content)

	// Header: fixed vertically, scrolls horizontally with the columns.
	headerRect := render.Rect{X: content.X, Y: content.Y, Width: content.Width, Height: min(tableHeaderHeight, content.Height)}
	ctx.SetClip(headerRect)
	ctx.DrawRect(headerRect, defaultTheme.buttonBackground)
	t.drawCells(ctx, headerRect.Y, t.header, widths, content, box.text)
	ctx.ClearClip()

	ctx.SetClip(content)
	bodyTop := content.Y + tableHeaderHeight
	body := t.bodyHeight(content)
	if body > 0 && len(t.rows) > 0 {
		first := max(0, int(t.scrollY/tableRowHeight))
		last := min(len(t.rows)-1, int((t.scrollY+body)/tableRowHeight))
		for index := first; index <= last; index++ {
			rowY := bodyTop + float64(index)*tableRowHeight - t.scrollY
			if index == t.selected {
				ctx.DrawRect(render.Rect{X: content.X, Y: rowY, Width: content.Width, Height: tableRowHeight}, box.selection)
			}
			t.drawCells(ctx, rowY, t.cells[index], widths, content, box.text)
		}
	}
	ctx.ClearClip()

	if t.focused && t.enabled && !box.borderStyled && box.borderRadius <= 0 {
		for _, strip := range focusStrips(t.bounds, focusBorderWidth) {
			ctx.DrawRect(strip, defaultTheme.focusBorder)
		}
	}
}

// drawCells paints one row of cells at rowY with the horizontal scroll
// applied. Each cell is clipped to its own column so text never bleeds
// into the neighbour.
func (t *TableWidget) drawCells(ctx *drawContext, rowY float64, blocks []textBlock, widths []float64, content render.Rect, color render.Color) {
	x := content.X - t.scrollX
	for column, block := range blocks {
		width := widths[column]
		cell := render.Rect{X: x, Y: rowY, Width: width, Height: tableRowHeight}
		bitmap := block.rasterize()
		if bitmap.Width != 0 || bitmap.Height != 0 {
			ctx.SetClip(intersectRects(cell, content))
			ctx.DrawText(block.text, driver.Point{
				X: cell.X + tableCellPaddingX,
				Y: rowY + (tableRowHeight-float64(bitmap.Height))/2,
			}, color, block.face)
			ctx.ClearClip()
		}
		x += width
	}
}

// handleEvent implements hover tracking, row selection and keyboard
// navigation. A disabled table is fully inert.
func (t *TableWidget) handleEvent(e driver.Event) (handled, redraw bool) {
	if !t.enabled {
		return false, false
	}
	switch e.Kind {
	case driver.EventMouseMove:
		row := t.rowAt(e.Position)
		changed := row != t.hover
		t.hover = row
		return true, changed
	case driver.EventMouseButton:
		if e.Button != driver.MouseButtonLeft {
			return false, false
		}
		switch e.Action {
		case driver.ActionPress:
			row := t.rowAt(e.Position)
			if row < 0 {
				return false, false
			}
			t.pressed = true
			t.SetSelected(row)
			return true, true
		case driver.ActionRelease:
			if !t.pressed {
				return false, false
			}
			t.pressed = false
			return true, true
		}
		return false, false
	case driver.EventKey:
		if !t.focused {
			return false, false
		}
		if e.Action != driver.ActionPress && e.Action != driver.ActionRepeat {
			return false, false
		}
		return t.handleKey(e.Key)
	}
	return false, false
}

func (t *TableWidget) handleKey(key driver.Key) (handled, redraw bool) {
	if len(t.rows) == 0 {
		return false, false
	}
	page := 1
	if content := t.contentRect(); content.Height > 0 {
		page = max(1, int(t.bodyHeight(content)/tableRowHeight)-1)
	}
	current := t.selected
	if current < 0 {
		current = 0
	}
	target := current
	switch key {
	case driver.KeyUp:
		target = max(0, current-1)
	case driver.KeyDown:
		target = min(len(t.rows)-1, current+1)
	case driver.KeyHome:
		target = 0
	case driver.KeyEnd:
		target = len(t.rows) - 1
	case driver.KeyPageUp:
		target = max(0, current-page)
	case driver.KeyPageDown:
		target = min(len(t.rows)-1, current+page)
	default:
		return false, false
	}
	t.SetSelected(target)
	return true, true
}

// consumeScroll scrolls the wheel over both axes; when neither axis can
// move the event stays unhandled for an enclosing scroll.
func (t *TableWidget) consumeScroll(e driver.Event) (handled, redraw bool) {
	if !t.enabled {
		return false, false
	}
	content := t.contentRect()
	nextX := min(max(t.scrollX+e.ScrollX*scrollWheelStep, 0), t.maxScrollX(content))
	nextY := min(max(t.scrollY-e.ScrollY*scrollWheelStep, 0), t.maxScrollY(content))
	if nextX == t.scrollX && nextY == t.scrollY {
		return false, false
	}
	t.scrollX, t.scrollY = nextX, nextY
	return true, true
}

func (t *TableWidget) walk(visit func(component)) {
	visit(t)
}

func (t *TableWidget) isUIComponent() {}

func (t *TableWidget) arrangedBounds() render.Rect { return t.bounds }

func (t *TableWidget) acceptsPointer() bool { return t.enabled }

func (t *TableWidget) focusable() bool { return t.enabled }

func (t *TableWidget) isFocused() bool { return t.focused }

func (t *TableWidget) setFocused(focused bool) {
	t.focused = focused
	if !focused {
		t.pressed = false
	}
}

func (t *TableWidget) clearHover() (wasHovered bool) {
	if t.hover < 0 {
		return false
	}
	t.hover = -1
	return true
}

func (t *TableWidget) setFace(face *text.Face) {
	if t.face == face {
		return
	}
	t.face = face
	t.header = t.buildRowBlocks(t.headers)
	for i := range t.rows {
		t.cells[i] = t.buildRowBlocks(t.rows[i])
	}
}
