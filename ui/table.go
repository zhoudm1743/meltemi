package ui

import (
	"sort"
	"strings"

	"github.com/zhoudm1743/meltemi/internal/driver"
	"github.com/zhoudm1743/meltemi/internal/render"
	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
	"github.com/zhoudm1743/meltemi/internal/text"
)

const (
	// tableRowHeight is the default body row height in logical units.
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

// SortDirection is the sort order applied to a table column.
type SortDirection uint8

const (
	// SortNone shows the rows in their original insertion order.
	SortNone SortDirection = iota
	// SortAscending orders the column from smallest to largest.
	SortAscending
	// SortDescending orders the column from largest to smallest.
	SortDescending
)

// TableWidget is a vertically virtualized string table with a fixed header,
// optional single-row selection, click-to-sort headers, in-place cell editing
// and built-in scrolling. Only the rows inside the viewport are drawn and
// hit-tested. Cell text is clipped to its column, so narrow columns never
// bleed into their neighbours.
//
// Sorting keeps the original data separate from the displayed order: the
// OnCellEdit callback and SetRows always speak in original row indices,
// while Selected reports the displayed row index.
type TableWidget struct {
	headers  []string
	rows     [][]string // displayed rows, in sort order
	source   [][]string // original rows, always in insertion order
	sources  []int      // displayed row -> source row
	widths   []float64  // explicit column widths; <=0 columns share the rest
	heights  []float64  // per-displayed-row heights; <=0 uses tableRowHeight
	offsets  []float64  // prefix sums of row heights, len(rows)+1
	selected int        // selected displayed row index, -1 when none
	column   int        // selected displayed column index, -1 when none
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

	sortable   bool
	sortCol    int
	sortDir    SortDirection
	compare    func(a, b string) int
	editable   bool
	editing    bool
	editRow    int
	editCol    int
	editText   string
	editor     *InputWidget
	onCellEdit func(row, column int, value string)

	contextMenu   *MenuModel
	menuService   contextMenuService
	onContextMenu func(row, column int, at Point)

	id       string
	class    string
	resolved internalstyle.Resolved
	onSelect func(int)
}

// Table creates an enabled table with the given header row and string
// rows. Rows shorter than the header are padded with empty cells; extra
// cells beyond the header are ignored. Selection starts empty; clicking a
// row or the arrow keys select through OnSelect. Headers are sortable by
// default; Editable enables Enter-to-edit cell editing.
func Table(headers []string, rows [][]string) *TableWidget {
	table := &TableWidget{
		enabled: true, selected: -1, column: -1, hover: -1,
		sortable: true, sortCol: -1, sortDir: SortNone,
		editRow: -1, editCol: -1,
	}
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

// RowHeights sets explicit body row heights in logical units. A zero or
// missing entry keeps the default tableRowHeight. Heights apply to displayed
// rows, so a sorted table keeps its heights attached to positions rather
// than to the original records.
func (t *TableWidget) RowHeights(heights ...float64) *TableWidget {
	t.heights = append([]float64(nil), heights...)
	t.rebuildOffsets()
	t.clampScrollTo(t.contentRect())
	return t
}

// Sortable controls whether clicking a header sorts the table. It is on by
// default.
func (t *TableWidget) Sortable(sortable bool) *TableWidget {
	t.sortable = sortable
	return t
}

// Editable enables in-place cell editing. With editing on, Enter on a
// focused cell opens an inline editor: Enter commits, Escape cancels and
// losing focus or clicking elsewhere commits.
func (t *TableWidget) Editable(editable bool) *TableWidget {
	t.editable = editable
	if !editable {
		t.cancelEditing()
	}
	return t
}

// OnCellEdit installs the commit callback, which receives the original
// (pre-sort) row index, the column index and the new value. It runs only
// when the value actually changed.
func (t *TableWidget) OnCellEdit(fn func(row, column int, value string)) *TableWidget {
	t.onCellEdit = fn
	return t
}

// ContextMenu installs a menu opened at the pointer on a right-click. The
// clicked row and column are selected before the menu opens, so item
// callbacks can read SelectedCell to act on the right target. Right-clicking
// the header keeps the row selection and reports row -1 to OnContextMenu.
func (t *TableWidget) ContextMenu(menu *MenuModel) *TableWidget {
	t.contextMenu = menu
	return t
}

// OnContextMenu installs a callback that runs on a right-click with the row
// and column under the pointer (-1 for the header or empty space) and the
// window-relative point. When installed it takes precedence over
// ContextMenu, so the callback can build a dynamic menu and show it with
// Window.ShowContextMenu.
func (t *TableWidget) OnContextMenu(fn func(row, column int, at Point)) *TableWidget {
	t.onContextMenu = fn
	return t
}

// setContextMenuService installs the window service used by ContextMenu.
func (t *TableWidget) setContextMenuService(service contextMenuService) {
	t.menuService = service
}

// Sort orders the table by a column. Direction SortNone restores insertion
// order. An out-of-range column clears the sort. Sorting drops the current
// selection and hover state and keeps the scroll offset clamped.
func (t *TableWidget) Sort(column int, direction SortDirection) *TableWidget {
	// Commit first: the editor writes by displayed row index, which the
	// sort is about to rearrange.
	t.commitEditing()
	if column < 0 || column >= len(t.headers) || direction == SortNone {
		t.sortCol, t.sortDir = -1, SortNone
	} else {
		t.sortCol, t.sortDir = column, direction
	}
	t.rebuildRows()
	if t.sortDir != SortNone {
		t.selected = -1
		t.column = -1
	}
	t.hover = -1
	t.pressed = false
	t.clampScrollTo(t.contentRect())
	return t
}

// SortState returns the sorted column (-1 when unsorted) and direction.
func (t *TableWidget) SortState() (int, SortDirection) {
	return t.sortCol, t.sortDir
}

// SortCompare overrides the default cell comparison (case-insensitive
// lexicographic order) and re-applies the active sort.
func (t *TableWidget) SortCompare(compare func(a, b string) int) *TableWidget {
	t.compare = compare
	if t.sortCol >= 0 && t.sortDir != SortNone {
		t.rebuildRows()
		t.clampScrollTo(t.contentRect())
	}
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

// Rows returns a copy of the displayed data rows, in the current sort order.
func (t *TableWidget) Rows() [][]string {
	rows := make([][]string, len(t.rows))
	for i, row := range t.rows {
		rows[i] = append([]string(nil), row...)
	}
	return rows
}

// SetRows replaces the data rows. Cells beyond the header columns are
// dropped, short rows are padded, the selection is clamped into range and
// the scroll offset re-clamps. An active sort is re-applied. The change
// never fires OnSelect or OnCellEdit.
func (t *TableWidget) SetRows(rows [][]string) {
	t.cancelEditing()
	columns := len(t.headers)
	t.source = make([][]string, len(rows))
	for i, row := range rows {
		cells := make([]string, columns)
		copy(cells, row)
		t.source[i] = cells
	}
	t.header = t.buildRowBlocks(t.headers)
	t.rebuildRows()
	if t.selected >= len(t.rows) {
		t.selected = -1
	}
	if t.column >= columns {
		t.column = -1
	}
	if t.hover >= len(t.rows) {
		t.hover = -1
	}
	t.clampScrollTo(t.contentRect())
}

// rebuildRows materializes the displayed rows from the source data and the
// active sort, then rebuilds every cached text block and height offset.
func (t *TableWidget) rebuildRows() {
	count := len(t.source)
	t.sources = make([]int, count)
	for i := range t.sources {
		t.sources[i] = i
	}
	if t.sortCol >= 0 && t.sortCol < len(t.headers) && t.sortDir != SortNone {
		compare := t.compare
		if compare == nil {
			compare = compareTableCells
		}
		descending := t.sortDir == SortDescending
		sort.SliceStable(t.sources, func(i, j int) bool {
			a := t.source[t.sources[i]][t.sortCol]
			b := t.source[t.sources[j]][t.sortCol]
			order := compare(a, b)
			if descending {
				order = -order
			}
			return order < 0
		})
	}
	t.rows = make([][]string, count)
	t.cells = make([][]textBlock, count)
	for display, source := range t.sources {
		t.rows[display] = append([]string(nil), t.source[source]...)
		t.cells[display] = t.buildRowBlocks(t.rows[display])
	}
	t.rebuildOffsets()
}

func compareTableCells(a, b string) int {
	return strings.Compare(strings.ToLower(a), strings.ToLower(b))
}

// rebuildOffsets recomputes the row height prefix sums used by layout,
// hit-testing and drawing.
func (t *TableWidget) rebuildOffsets() {
	t.offsets = make([]float64, len(t.rows)+1)
	for i := range t.rows {
		t.offsets[i+1] = t.offsets[i] + t.rowHeightAt(i)
	}
}

// rowHeightAt returns the displayed row's height, defaulting to
// tableRowHeight for rows without an explicit value.
func (t *TableWidget) rowHeightAt(index int) float64 {
	if index >= 0 && index < len(t.heights) && t.heights[index] > 0 {
		return t.heights[index]
	}
	return tableRowHeight
}

// buildRowBlocks rasterizes one row of cell texts, preserving the face.
func (t *TableWidget) buildRowBlocks(values []string) []textBlock {
	blocks := make([]textBlock, len(values))
	for i, value := range values {
		blocks[i] = textBlock{text: value, face: t.face}
	}
	return blocks
}

// Selected returns the selected displayed row index, or -1.
func (t *TableWidget) Selected() int {
	return t.selected
}

// SetSelected selects a displayed row index, clamps it into range (negative
// clears), scrolls it into view and runs the selection handler when it
// changes.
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

// SelectedCell returns the selected displayed row and column, either of
// which is -1 when nothing is selected.
func (t *TableWidget) SelectedCell() (row, column int) {
	return t.selected, t.column
}

// SetSelectedCell selects a displayed row and column, clamping both into
// range. A negative row clears the selection.
func (t *TableWidget) SetSelectedCell(row, column int) {
	if row >= len(t.rows) {
		row = len(t.rows) - 1
	}
	if row < 0 {
		t.SetSelected(-1)
		t.column = -1
		return
	}
	if column < 0 || column >= len(t.headers) {
		column = -1
	}
	t.column = column
	t.SetSelected(row)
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
		t.cancelEditing()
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

// rowsHeight returns the total height of every displayed row.
func (t *TableWidget) rowsHeight() float64 {
	if len(t.offsets) == len(t.rows)+1 {
		return t.offsets[len(t.offsets)-1]
	}
	total := 0.0
	for i := range t.rows {
		total += t.rowHeightAt(i)
	}
	return total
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
	if index < 0 || index >= len(t.rows) || body <= 0 {
		return
	}
	top := t.offsets[index]
	bottom := t.offsets[index+1]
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
	y := p.Y - bodyTop + t.scrollY
	if y < 0 || y >= t.rowsHeight() {
		return -1
	}
	index := sort.Search(len(t.rows), func(i int) bool { return t.offsets[i+1] > y })
	if index < 0 || index >= len(t.rows) {
		return -1
	}
	return index
}

// columnAt maps a point to the column index under it, accounting for the
// horizontal scroll, or -1 outside the columns.
func (t *TableWidget) columnAt(p driver.Point) int {
	content := t.contentRect()
	if p.X < content.X || p.X >= content.X+content.Width {
		return -1
	}
	x := p.X - content.X + t.scrollX
	for column, width := range t.columnWidths(content) {
		if x < width {
			return column
		}
		x -= width
	}
	return -1
}

// headerAt reports whether p lies inside the fixed header strip.
func (t *TableWidget) headerAt(p driver.Point) bool {
	content := t.contentRect()
	height := min(tableHeaderHeight, content.Height)
	return p.X >= content.X && p.X < content.X+content.Width &&
		p.Y >= content.Y && p.Y < content.Y+height
}

// cellRect returns the arranged rect of one displayed cell with the current
// scroll offsets applied.
func (t *TableWidget) cellRect(row, column int) render.Rect {
	content := t.contentRect()
	if row < 0 || row >= len(t.rows) || column < 0 || column >= len(t.headers) {
		return render.Rect{}
	}
	widths := t.columnWidths(content)
	x := content.X - t.scrollX
	for i := 0; i < column && i < len(widths); i++ {
		x += widths[i]
	}
	return render.Rect{
		X:      x,
		Y:      content.Y + tableHeaderHeight + t.offsets[row] - t.scrollY,
		Width:  widths[column],
		Height: t.rowHeightAt(row),
	}
}

// startEditing opens the inline editor on the selected cell. It reports
// whether editing actually started.
func (t *TableWidget) startEditing() bool {
	if !t.editable || len(t.headers) == 0 || len(t.rows) == 0 {
		return false
	}
	if t.selected < 0 || t.selected >= len(t.rows) {
		return false
	}
	column := t.column
	if column < 0 || column >= len(t.headers) {
		column = 0
	}
	t.editing = true
	t.editRow = t.selected
	t.editCol = column
	t.editText = t.rows[t.selected][column]
	t.editor = Input(&t.editText)
	t.editor.setFace(t.face)
	t.editor.setFocused(true)
	t.editor.arrange(t.cellRect(t.editRow, t.editCol))
	return true
}

// cancelEditing closes the editor discarding its contents. It reports
// whether an edit session was open.
func (t *TableWidget) cancelEditing() bool {
	if !t.editing {
		return false
	}
	t.closeEditor()
	return true
}

func (t *TableWidget) closeEditor() {
	t.editing = false
	t.editRow, t.editCol = -1, -1
	if t.editor != nil {
		t.editor.setFocused(false)
		t.editor = nil
	}
}

// commitEditing writes the editor value back into the source data and
// closes the editor. It reports whether an edit session was open. The
// callback fires only when the value changed; an active sort is re-applied
// and the selection follows the edited source row.
func (t *TableWidget) commitEditing() bool {
	if !t.editing {
		return false
	}
	row, column := t.editRow, t.editCol
	value := t.editText
	if t.editor != nil {
		value = t.editor.Value()
	}
	t.closeEditor()
	if row < 0 || row >= len(t.sources) || column < 0 || column >= len(t.headers) {
		return true
	}
	source := t.sources[row]
	if source < 0 || source >= len(t.source) || t.source[source][column] == value {
		return true
	}
	t.source[source][column] = value
	if t.sortCol >= 0 && t.sortDir != SortNone {
		selectedSource := -1
		if t.selected >= 0 && t.selected < len(t.sources) {
			selectedSource = t.sources[t.selected]
		}
		t.rebuildRows()
		if selectedSource >= 0 {
			t.selected = -1
			for display, origin := range t.sources {
				if origin == selectedSource {
					t.selected = display
					break
				}
			}
		}
		t.hover = -1
		t.clampScrollTo(t.contentRect())
	} else if row < len(t.rows) && row < len(t.cells) {
		t.rows[row][column] = value
		if column < len(t.cells[row]) {
			t.cells[row][column] = textBlock{text: value, face: t.face}
		}
	}
	if t.onCellEdit != nil {
		t.onCellEdit(source, column, value)
	}
	return true
}

func (t *TableWidget) measure(constraints Constraints) Size {
	return t.measureStyled(constraints, t.resolved)
}

func (t *TableWidget) arrange(bounds render.Rect) {
	t.bounds = bounds
	t.clampScrollTo(t.contentRect())
	if t.editor != nil {
		t.editor.arrange(t.cellRect(t.editRow, t.editCol))
	}
}

func (t *TableWidget) draw(ctx *drawContext) {
	t.drawStyled(ctx, t.resolved)
}

// drawWithStyle paints the box, the fixed header and the visible body
// rows. Header and rows share the horizontal scroll offset; rows scroll
// vertically inside the body area only. An open cell editor paints clipped
// to its cell on top of everything.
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
	t.drawHeaderCells(ctx, headerRect, widths, content, box.text)
	ctx.ClearClip()

	ctx.SetClip(content)
	bodyTop := content.Y + tableHeaderHeight
	body := t.bodyHeight(content)
	if body > 0 && len(t.rows) > 0 {
		first := t.firstVisibleRow()
		for index := first; index < len(t.rows); index++ {
			rowY := bodyTop + t.offsets[index] - t.scrollY
			if rowY >= bodyTop+body {
				break
			}
			height := t.rowHeightAt(index)
			if index == t.selected {
				ctx.DrawRect(render.Rect{X: content.X, Y: rowY, Width: content.Width, Height: height}, box.selection)
			}
			t.drawCells(ctx, rowY, height, t.cells[index], widths, content, box.text)
		}
	}
	ctx.ClearClip()

	if t.focused && t.enabled && !box.borderStyled && box.borderRadius <= 0 {
		for _, strip := range focusStrips(t.bounds, focusBorderWidth) {
			ctx.DrawRect(strip, defaultTheme.focusBorder)
		}
	}

	if t.editing && t.editor != nil {
		cell := intersectRects(t.cellRect(t.editRow, t.editCol), content)
		if cell.Width > 0 && cell.Height > 0 {
			t.editor.arrange(cell)
			ctx.SetClip(cell)
			t.editor.drawStyled(ctx, unresolvedStyle())
			ctx.ClearClip()
		}
	}
}

// firstVisibleRow returns the first displayed row intersecting the body
// viewport.
func (t *TableWidget) firstVisibleRow() int {
	if t.scrollY <= 0 {
		return 0
	}
	index := sort.Search(len(t.rows), func(i int) bool { return t.offsets[i+1] > t.scrollY })
	if index >= len(t.rows) {
		return len(t.rows)
	}
	return index
}

// drawHeaderCells paints the header row and the sort indicator of the
// active column.
func (t *TableWidget) drawHeaderCells(ctx *drawContext, headerRect render.Rect, widths []float64, content render.Rect, color render.Color) {
	t.drawCells(ctx, headerRect.Y, headerRect.Height, t.header, widths, content, color)
	if t.sortCol < 0 || t.sortCol >= len(widths) || t.sortDir == SortNone {
		return
	}
	glyph := "^"
	if t.sortDir == SortDescending {
		glyph = "v"
	}
	block := textBlock{text: glyph, face: t.face}
	bitmap := block.rasterize()
	if bitmap.Width == 0 && bitmap.Height == 0 {
		return
	}
	x := content.X - t.scrollX
	for i := 0; i < t.sortCol && i < len(widths); i++ {
		x += widths[i]
	}
	cell := render.Rect{X: x, Y: headerRect.Y, Width: widths[t.sortCol], Height: headerRect.Height}
	ctx.SetClip(intersectRects(cell, content))
	ctx.DrawText(glyph, driver.Point{
		X: cell.X + cell.Width - tableCellPaddingX - float64(bitmap.Width),
		Y: cell.Y + (cell.Height-float64(bitmap.Height))/2,
	}, color, block.face)
	ctx.ClearClip()
}

// drawCells paints one row of cells at rowY with the horizontal scroll
// applied. Each cell is clipped to its own column so text never bleeds
// into the neighbour.
func (t *TableWidget) drawCells(ctx *drawContext, rowY, rowHeight float64, blocks []textBlock, widths []float64, content render.Rect, color render.Color) {
	x := content.X - t.scrollX
	for column, block := range blocks {
		if column >= len(widths) {
			break
		}
		width := widths[column]
		cell := render.Rect{X: x, Y: rowY, Width: width, Height: rowHeight}
		bitmap := block.rasterize()
		if bitmap.Width != 0 || bitmap.Height != 0 {
			ctx.SetClip(intersectRects(cell, content))
			ctx.DrawText(block.text, driver.Point{
				X: cell.X + tableCellPaddingX,
				Y: rowY + (rowHeight-float64(bitmap.Height))/2,
			}, color, block.face)
			ctx.ClearClip()
		}
		x += width
	}
}

// handleEvent implements hover tracking, row/cell selection, header
// sorting, inline editing and keyboard navigation. A disabled table is
// fully inert.
func (t *TableWidget) handleEvent(e driver.Event) (handled, redraw bool) {
	if !t.enabled {
		return false, false
	}
	if t.editing {
		if handled, redraw := t.handleEditingEvent(e); handled || redraw {
			return handled, redraw
		}
	}
	switch e.Kind {
	case driver.EventMouseMove:
		row := t.rowAt(e.Position)
		changed := row != t.hover
		t.hover = row
		return true, changed
	case driver.EventMouseButton:
		if e.Button == driver.MouseButtonRight {
			if e.Action != driver.ActionPress {
				return false, false
			}
			return t.handleContextMenu(e.Position)
		}
		if e.Button != driver.MouseButtonLeft {
			return false, false
		}
		switch e.Action {
		case driver.ActionPress:
			if t.headerAt(e.Position) {
				if !t.sortable {
					return false, false
				}
				column := t.columnAt(e.Position)
				if column < 0 {
					return false, false
				}
				t.toggleSort(column)
				return true, true
			}
			row := t.rowAt(e.Position)
			if row < 0 {
				return false, false
			}
			t.pressed = true
			t.column = t.columnAt(e.Position)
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
		if e.Key == driver.KeyEnter && e.Action == driver.ActionPress {
			if t.editable {
				if t.selected < 0 && len(t.rows) > 0 {
					t.SetSelected(0)
				}
				if t.startEditing() {
					return true, true
				}
			}
			return false, false
		}
		return t.handleKey(e.Key)
	}
	return false, false
}

// handleContextMenu selects the clicked cell and opens the table's context
// menu. A right-click on the header reports row -1 and leaves the row
// selection untouched. It reports whether a callback or menu consumed it.
func (t *TableWidget) handleContextMenu(p driver.Point) (handled, redraw bool) {
	content := t.contentRect()
	if p.X < content.X || p.X >= content.X+content.Width ||
		p.Y < content.Y || p.Y >= content.Y+content.Height {
		return false, false
	}
	row := t.rowAt(p)
	column := t.columnAt(p)
	if row >= 0 {
		t.column = column
		t.SetSelected(row)
		redraw = true
	}
	if t.onContextMenu != nil {
		t.onContextMenu(row, column, Point{X: p.X, Y: p.Y})
		handled = true
	} else if t.contextMenu != nil && t.menuService != nil {
		if t.menuService.showContextMenu(t.contextMenu, p) {
			handled = true
		}
	}
	return handled, redraw || handled
}

// handleEditingEvent forwards input to the inline editor. Presses outside
// the editor commit the pending value and then continue with normal table
// handling.
func (t *TableWidget) handleEditingEvent(e driver.Event) (handled, redraw bool) {
	if t.editor == nil {
		t.closeEditor()
		return false, false
	}
	switch e.Kind {
	case driver.EventKey:
		if e.Action == driver.ActionPress || e.Action == driver.ActionRepeat {
			switch e.Key {
			case driver.KeyEnter:
				t.commitEditing()
				return true, true
			case driver.KeyEscape:
				t.cancelEditing()
				return true, true
			}
		}
		handled, redraw := t.editor.handleEvent(e)
		if !handled {
			// Row navigation belongs to the table only when no editor is
			// open; while editing, Up/Down must not silently move the
			// selection away from the cell being edited.
			switch e.Key {
			case driver.KeyUp, driver.KeyDown, driver.KeyPageUp, driver.KeyPageDown:
				return true, false
			}
		}
		return handled, redraw
	case driver.EventRune:
		return t.editor.handleEvent(e)
	case driver.EventMouseMove:
		if boundsContain(t.editor.arrangedBounds(), e.Position) || t.editor.dragging {
			return t.editor.handleEvent(e)
		}
		return false, false
	case driver.EventMouseButton:
		if e.Button != driver.MouseButtonLeft {
			if e.Button == driver.MouseButtonRight && e.Action == driver.ActionPress {
				// A context click commits the pending value first; the
				// normal path then opens the menu on the clicked cell.
				t.commitEditing()
			}
			return false, false
		}
		if boundsContain(t.editor.arrangedBounds(), e.Position) || t.editor.dragging {
			return t.editor.handleEvent(e)
		}
		if e.Action == driver.ActionPress {
			t.commitEditing()
		}
	}
	return false, false
}

// toggleSort advances the header column through ascending, descending and
// back to ascending.
func (t *TableWidget) toggleSort(column int) {
	direction := SortAscending
	if t.sortCol == column {
		switch t.sortDir {
		case SortAscending:
			direction = SortDescending
		case SortDescending:
			direction = SortAscending
		}
	}
	t.Sort(column, direction)
}

func (t *TableWidget) handleKey(key driver.Key) (handled, redraw bool) {
	if len(t.rows) == 0 {
		return false, false
	}
	current := t.selected
	if current < 0 {
		current = 0
	}
	page := 1
	if content := t.contentRect(); content.Height > 0 {
		if body := t.bodyHeight(content); body > 0 {
			total := 0.0
			page = 0
			for index := current; index < len(t.rows); index++ {
				height := t.rowHeightAt(index)
				if page > 0 && total+height > body {
					break
				}
				total += height
				page++
			}
			page = max(1, page-1)
		}
	}
	target := current
	columns := len(t.headers)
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
	case driver.KeyLeft:
		if columns == 0 {
			return false, false
		}
		if t.column < 0 {
			t.column = 0
		} else {
			t.column = max(0, t.column-1)
		}
		return true, true
	case driver.KeyRight:
		if columns == 0 {
			return false, false
		}
		if t.column < 0 {
			t.column = 0
		} else {
			t.column = min(columns-1, t.column+1)
		}
		return true, true
	default:
		return false, false
	}
	t.SetSelected(target)
	if t.column < 0 && columns > 0 {
		t.column = 0
	}
	return true, true
}

// consumeScroll scrolls the wheel over both axes; when neither axis can
// move the event stays unhandled for an enclosing scroll. Scrolling commits
// an open edit so the editor never floats over a moved row.
func (t *TableWidget) consumeScroll(e driver.Event) (handled, redraw bool) {
	if !t.enabled {
		return false, false
	}
	if t.editing {
		t.commitEditing()
		redraw = true
	}
	content := t.contentRect()
	nextX := min(max(t.scrollX+e.ScrollX*scrollWheelStep, 0), t.maxScrollX(content))
	nextY := min(max(t.scrollY-e.ScrollY*scrollWheelStep, 0), t.maxScrollY(content))
	if nextX == t.scrollX && nextY == t.scrollY {
		return redraw, redraw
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
	if !focused {
		// Moving focus away commits an open edit before the router forgets
		// this table.
		t.commitEditing()
	}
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
	if t.editor != nil {
		t.editor.setFace(face)
	}
}
