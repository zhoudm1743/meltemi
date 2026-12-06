package ui

import (
	"sort"
	"strings"
	"unicode"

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
	// tableCellPaddingY is the vertical padding above and below the text
	// lines of one cell.
	tableCellPaddingY = 3.0
	// tableFallbackLineHeight is used when no face has been installed yet.
	tableFallbackLineHeight = 18.0
	// tableDefaultColumnWidth is the natural width of a flexible column.
	tableDefaultColumnWidth = 100.0
	// tableNaturalWidth is the minimum natural width of a table.
	tableNaturalWidth = 200.0
	// tableResizeGrip is the half-width of the draggable header border.
	tableResizeGrip = 4.0
	// tableMinColumnWidth is the narrowest column a drag can produce.
	tableMinColumnWidth = 24.0
)

// TextRun is one styled run inside a rich-text table cell. Color and
// Background are CSS color strings; an empty color inherits the table text
// color. Bold is drawn with a synthetic double pass, Underline with a
// one-pixel rule and Background as a filled run box, so rich cells need no
// extra font files.
type TextRun struct {
	Text       string
	Color      string
	Background string
	Bold       bool
	Underline  bool
}

// TableCell is one cell of a Table: plain text, optional rich-text runs,
// and HTML-style column/row spans. Runs take precedence over Text when
// present. Spans of zero or one mean a normal cell; overlapping spans are
// reduced so the grid always stays rectangular.
type TableCell struct {
	Text    string
	Runs    []TextRun
	ColSpan int
	RowSpan int
}

// Span sets the column and row span and returns the cell for chaining.
func (c TableCell) Span(colSpan, rowSpan int) TableCell {
	c.ColSpan, c.RowSpan = colSpan, rowSpan
	return c
}

// PlainText returns the cell's text with runs concatenated in order.
func (c TableCell) PlainText() string {
	if len(c.Runs) == 0 {
		return c.Text
	}
	var builder strings.Builder
	for _, run := range c.Runs {
		builder.WriteString(run.Text)
	}
	return builder.String()
}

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

// TableWidget is a vertically virtualized cell table with a fixed header,
// single or multi-row selection, click-to-sort headers, HTML-style
// colspan/rowspan, draggable column widths, rich-text runs, in-place cell
// editing, automatic word wrapping, multi-line cells and built-in scrolling.
// Only the rows inside the viewport are drawn and hit-tested. Cell text is
// clipped to its cell, so narrow columns never bleed into their neighbours.
//
// Merged cells disable sorting: reordering rows would break row spans, so
// Sort and SortCompare leave the table untouched while any span is present.
//
// Scrolling and selection are independent: SetSelected and SetSelectedCell
// never move the viewport; RevealSelection, keyboard navigation and the
// explicit ScrollTo/ScrollBy calls do. The header derives a contrasting
// palette from the table background, so dark stylesheets get dark headers.
//
// Sorting keeps the original data separate from the displayed order: the
// OnCellEdit callback and SetRows always speak in original row indices,
// while Selected reports the displayed row index.
type TableWidget struct {
	headers   []string
	rows      [][]TableCell // displayed rows, in sort order
	source    [][]TableCell // original rows, always in insertion order
	sources   []int         // displayed row -> source row
	widths    []float64     // explicit column widths; <=0 columns share the rest
	heights   []float64     // per-displayed-row heights; <=0 uses automatic height
	offsets   []float64     // prefix sums of row heights, len(rows)+1
	selected  int           // active displayed row index, -1 when none
	column    int           // active displayed column (merge origin), -1 when none
	selection map[int]bool  // all selected displayed row indices
	anchor    int           // shift-extend anchor row, -1 when none
	enabled   bool
	focused   bool
	hover     int // hovered body row index, -1 when off every row
	pressed   bool
	bounds    render.Rect
	scrollX   float64
	scrollY   float64
	face      *text.Face
	header    []textBlock
	// grid carries the merged-cell layout of the displayed rows; covered
	// grid slots point at the merge origin. It is rebuilt whenever the text,
	// face or column widths change.
	grid           [][]*tableGridCell
	gridCellsByRow [][]*tableGridCell
	maxRowSpan     int
	autoHeights    []float64
	layoutWidths   []float64
	layoutFace     *text.Face
	layoutDirty    bool
	cellLineHeight float64
	wrapCells      bool

	resizable        bool
	resizing         bool
	resizeColumn     int
	resizeStartX     float64
	resizeStartWidth float64

	sortable   bool
	sortCol    int
	sortDir    SortDirection
	compare    func(a, b string) int
	editable   bool
	editing    bool
	editRow    int
	editCol    int
	editText   string
	editor     *TextAreaWidget
	onCellEdit func(row, column int, value string)

	contextMenu   *MenuModel
	menuService   contextMenuService
	onContextMenu func(row, column int, at Point)

	id                string
	class             string
	resolved          internalstyle.Resolved
	onSelect          func(int)
	onSelectionChange func([]int)
}

// tableRun is one resolved styled run used by layout and drawing.
type tableRun struct {
	text          string
	color         render.Color
	hasColor      bool
	background    render.Color
	hasBackground bool
	bold          bool
	underline     bool
}

// tableLine is one wrapped line of a cell, made of styled runs.
type tableLine struct {
	runs  []tableRun
	width float64
}

// tableGridCell is one merge origin in the displayed grid.
type tableGridCell struct {
	row, column      int
	colSpan, rowSpan int
	cell             TableCell
	lines            []tableLine
	width            float64
}

// Table creates an enabled table with the given header row and string
// rows. Rows shorter than the header are padded with empty cells; extra
// cells beyond the header are ignored. Selection starts empty; clicking a
// row or the arrow keys select through OnSelect. Headers are sortable by
// default; Editable enables Enter-to-edit cell editing.
func Table(headers []string, rows [][]string) *TableWidget {
	return TableCells(headers, textTableCells(rows))
}

// TableCells creates a table from cells that may carry rich-text runs and
// column/row spans. Sorting stays available while no cell spans more than
// one column or row; overlapping spans are reduced to fit the grid.
func TableCells(headers []string, rows [][]TableCell) *TableWidget {
	table := newTableWidget(headers)
	table.SetCells(rows)
	return table
}

func newTableWidget(headers []string) *TableWidget {
	table := &TableWidget{
		enabled: true, selected: -1, column: -1, anchor: -1, hover: -1,
		sortable: true, sortCol: -1, sortDir: SortNone,
		editRow: -1, editCol: -1, wrapCells: true, resizable: true,
		selection: make(map[int]bool),
	}
	table.headers = append([]string(nil), headers...)
	return table
}

func textTableCells(rows [][]string) [][]TableCell {
	cells := make([][]TableCell, len(rows))
	for i, row := range rows {
		cells[i] = make([]TableCell, len(row))
		for j, value := range row {
			cells[i][j] = TableCell{Text: value}
		}
	}
	return cells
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
	t.layoutWidths = nil
	t.invalidateLayout()
	t.reflow()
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

// WrapCells controls automatic word wrapping inside cell columns. It is on
// by default, like an HTML table cell; explicit "\n" line breaks are always
// honored. Turning wrapping off keeps one line per paragraph and lets the
// existing per-cell clipping hide overflow.
func (t *TableWidget) WrapCells(wrap bool) *TableWidget {
	if t.wrapCells == wrap {
		return t
	}
	t.wrapCells = wrap
	t.invalidateLayout()
	t.reflow()
	return t
}

// ColumnsResizable controls whether dragging a header border resizes the
// column. It is on by default.
func (t *TableWidget) ColumnsResizable(resizable bool) *TableWidget {
	t.resizable = resizable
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
	// Reordering rows would break row/column spans, so sorting is ignored
	// while any merged cell exists.
	if t.hasSpans() {
		return t
	}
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
		t.selected, t.anchor = -1, -1
		t.column = -1
		t.selection = make(map[int]bool)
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
	if t.hasSpans() {
		return t
	}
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
	// font-size and line-height change the wrapped line geometry.
	t.invalidateLayout()
}

// Rows returns the displayed rows as plain text, in the current sort order.
// Rich runs are flattened with PlainText.
func (t *TableWidget) Rows() [][]string {
	rows := make([][]string, len(t.rows))
	for i, row := range t.rows {
		rows[i] = make([]string, len(row))
		for j, cell := range row {
			rows[i][j] = cell.PlainText()
		}
	}
	return rows
}

// Cells returns a deep copy of the displayed cells, in the current sort
// order.
func (t *TableWidget) Cells() [][]TableCell {
	rows := make([][]TableCell, len(t.rows))
	for i, row := range t.rows {
		rows[i] = make([]TableCell, len(row))
		for j, cell := range row {
			rows[i][j] = cloneTableCell(cell)
		}
	}
	return rows
}

// SetRows replaces the data rows with plain-text cells, dropping rich runs
// and spans. Cells beyond the header columns are dropped, short rows are
// padded, the selection is clamped into range and the scroll offset
// re-clamps. The change never fires OnSelect or OnCellEdit.
func (t *TableWidget) SetRows(rows [][]string) {
	t.SetCells(textTableCells(rows))
}

// SetCells replaces the data rows with rich cells. Cells beyond the header
// columns are dropped, short rows are padded, spans are normalized during
// layout and the selection is clamped. Rich spans disable sorting because
// reordering rows would break the merge geometry; an active sort is cleared.
func (t *TableWidget) SetCells(rows [][]TableCell) {
	t.cancelEditing()
	columns := len(t.headers)
	t.source = make([][]TableCell, len(rows))
	for i, row := range rows {
		cells := make([]TableCell, columns)
		for j := 0; j < len(row) && j < columns; j++ {
			cells[j] = cloneTableCell(row[j])
		}
		t.source[i] = cells
	}
	t.header = t.buildRowBlocks(t.headers)
	if t.hasSpans() {
		t.sortCol, t.sortDir = -1, SortNone
	}
	t.rebuildRows()
	t.clampSelection()
	if t.column >= columns {
		t.column = -1
	}
	if t.hover >= len(t.rows) {
		t.hover = -1
	}
	t.clampScrollTo(t.contentRect())
}

// hasSpans reports whether any source cell spans more than one row or
// column.
func (t *TableWidget) hasSpans() bool {
	for _, row := range t.source {
		for _, cell := range row {
			if cell.ColSpan > 1 || cell.RowSpan > 1 {
				return true
			}
		}
	}
	return false
}

func cloneTableCell(cell TableCell) TableCell {
	if len(cell.Runs) > 0 {
		cell.Runs = append([]TextRun(nil), cell.Runs...)
	}
	return cell
}

// rebuildRows materializes the displayed rows from the source data and the
// active sort, then rebuilds the merged grid, wrapped lines and height
// offsets.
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
			a := t.source[t.sources[i]][t.sortCol].PlainText()
			b := t.source[t.sources[j]][t.sortCol].PlainText()
			order := compare(a, b)
			if descending {
				order = -order
			}
			return order < 0
		})
	}
	t.rows = make([][]TableCell, count)
	for display, source := range t.sources {
		t.rows[display] = make([]TableCell, len(t.source[source]))
		for column := range t.source[source] {
			t.rows[display][column] = cloneTableCell(t.source[source][column])
		}
	}
	t.invalidateLayout()
	t.reflow()
}

// invalidateLayout marks the merged grid, wrapped lines and automatic row
// heights stale. The next reflow rebuilds them from the current text.
func (t *TableWidget) invalidateLayout() {
	t.layoutDirty = true
	t.grid = nil
	t.gridCellsByRow = nil
	t.autoHeights = nil
}

// naturalColumnWidths is the column layout used before a real content width
// is known: explicit widths stay, flexible columns take the default width.
func (t *TableWidget) naturalColumnWidths() []float64 {
	widths := make([]float64, len(t.headers))
	for i := range widths {
		if i < len(t.widths) && t.widths[i] > 0 {
			widths[i] = t.widths[i]
		} else {
			widths[i] = tableDefaultColumnWidth
		}
	}
	return widths
}

// reflow lays the cells out at the most recent column widths (or the natural
// widths before the first arrange) and refreshes every row height offset.
func (t *TableWidget) reflow() {
	widths := t.layoutWidths
	if len(widths) == 0 {
		widths = t.naturalColumnWidths()
	}
	t.layoutCells(widths)
	t.rebuildOffsets()
}

// layoutCells builds the merged-cell grid, wraps every cell to its effective
// (possibly spanned) width and computes the automatic row heights. It reports
// whether anything changed; identical widths and an unchanged face reuse the
// cached grid.
func (t *TableWidget) layoutCells(widths []float64) bool {
	if !t.layoutDirty && t.layoutFace == t.face && equalWidths(t.layoutWidths, widths) {
		return false
	}
	t.layoutDirty = false
	t.layoutFace = t.face
	t.layoutWidths = append(t.layoutWidths[:0], widths...)
	t.cellLineHeight = t.lineHeight()
	rows, columns := len(t.rows), len(t.headers)
	t.grid = make([][]*tableGridCell, rows)
	t.gridCellsByRow = make([][]*tableGridCell, rows)
	t.maxRowSpan = 1
	for row := 0; row < rows; row++ {
		t.grid[row] = make([]*tableGridCell, columns)
	}
	measurements := make(map[string]float64)
	for row := 0; row < rows; row++ {
		for column := 0; column < columns; column++ {
			if t.grid[row][column] != nil {
				continue
			}
			cell := t.rows[row][column]
			colSpan := max(cell.ColSpan, 1)
			rowSpan := max(cell.RowSpan, 1)
			colSpan = min(colSpan, columns-column)
			rowSpan = min(rowSpan, rows-row)
			if t.spanOverlaps(row, column, colSpan, rowSpan) {
				colSpan, rowSpan = 1, 1
			}
			cell.ColSpan, cell.RowSpan = colSpan, rowSpan
			width := 0.0
			for c := column; c < column+colSpan && c < len(widths); c++ {
				width += widths[c]
			}
			gridCell := &tableGridCell{
				row: row, column: column, colSpan: colSpan, rowSpan: rowSpan,
				cell:  cell,
				width: width,
			}
			gridCell.lines = wrapTableCellRuns(cell, max(width-2*tableCellPaddingX, 1), t.face, t.wrapCells, measurements)
			for r := row; r < row+rowSpan; r++ {
				for c := column; c < column+colSpan; c++ {
					t.grid[r][c] = gridCell
				}
			}
			t.gridCellsByRow[row] = append(t.gridCellsByRow[row], gridCell)
			t.maxRowSpan = max(t.maxRowSpan, rowSpan)
		}
	}

	// Start from the height each row needs for its single-row cells.
	t.autoHeights = make([]float64, rows)
	for row := range t.gridCellsByRow {
		for _, gridCell := range t.gridCellsByRow[row] {
			needed := max(tableRowHeight, float64(len(gridCell.lines))*t.cellLineHeight+2*tableCellPaddingY)
			if gridCell.rowSpan == 1 {
				t.autoHeights[row] = max(t.autoHeights[row], needed)
			}
		}
	}
	for row := range t.autoHeights {
		t.autoHeights[row] = max(tableRowHeight, t.autoHeights[row])
	}
	// Row-spanning cells may need more room than their rows currently
	// provide; distribute the deficit across the spanned rows. Two passes
	// settle the common nested-span case.
	for pass := 0; pass < 2; pass++ {
		for row := range t.gridCellsByRow {
			for _, gridCell := range t.gridCellsByRow[row] {
				if gridCell.rowSpan <= 1 {
					continue
				}
				needed := float64(len(gridCell.lines))*t.cellLineHeight + 2*tableCellPaddingY
				total := 0.0
				for r := gridCell.row; r < gridCell.row+gridCell.rowSpan && r < rows; r++ {
					total += t.autoHeights[r]
				}
				if needed > total {
					extra := (needed - total) / float64(gridCell.rowSpan)
					for r := gridCell.row; r < gridCell.row+gridCell.rowSpan && r < rows; r++ {
						t.autoHeights[r] += extra
					}
				}
			}
		}
	}
	return true
}

// spanOverlaps reports whether a proposed merge rectangle would cover a cell
// that already belongs to another merge.
func (t *TableWidget) spanOverlaps(row, column, colSpan, rowSpan int) bool {
	for r := row; r < row+rowSpan && r < len(t.grid); r++ {
		for c := column; c < column+colSpan && c < len(t.grid[r]); c++ {
			if t.grid[r][c] != nil {
				return true
			}
		}
	}
	return false
}

func equalWidths(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// lineHeight returns the distance between cell text lines: an explicit CSS
// line-height wins, otherwise the face's reference line box.
func (t *TableWidget) lineHeight() float64 {
	if height := styledLineHeight(t.resolved.Values); height > 0 {
		return height
	}
	if t.face != nil {
		if reference, err := t.face.Rasterize(" "); err == nil && reference.Height > 0 {
			return float64(reference.Height)
		}
	}
	return tableFallbackLineHeight
}

// cellTableRuns resolves a cell into styled runs. Plain text cells become a
// single unstyled run; rich runs keep their color, bold and underline flags.
func cellTableRuns(cell TableCell) []tableRun {
	if len(cell.Runs) == 0 {
		return []tableRun{{text: cell.Text}}
	}
	runs := make([]tableRun, 0, len(cell.Runs))
	for _, run := range cell.Runs {
		resolved := tableRun{text: run.Text, bold: run.Bold, underline: run.Underline}
		if run.Color != "" {
			if parsed, err := internalstyle.ParseColor(run.Color); err == nil {
				resolved.color = renderColor(parsed)
				resolved.hasColor = true
			}
		}
		if run.Background != "" {
			if parsed, err := internalstyle.ParseColor(run.Background); err == nil {
				resolved.background = renderColor(parsed)
				resolved.hasBackground = true
			}
		}
		if resolved.text != "" {
			runs = append(runs, resolved)
		}
	}
	return runs
}

// wrapTableCellRuns splits a cell into wrapped, styled lines. Explicit "\n"
// always starts a new line; with wrap enabled, paragraphs also wrap at word
// boundaries (and between CJK characters) inside the available width.
func wrapTableCellRuns(cell TableCell, available float64, face *text.Face, wrap bool, measurements map[string]float64) []tableLine {
	runs := cellTableRuns(cell)
	measure := func(value string) float64 {
		if width, ok := measurements[value]; ok {
			return width
		}
		width := 0.0
		if face != nil && value != "" {
			block := textBlock{text: value, face: face}
			if bitmap := block.rasterize(); bitmap.Width > 0 {
				width = float64(bitmap.Width)
			}
		}
		measurements[value] = width
		return width
	}
	var lines []tableLine
	current := tableLine{}
	appendRun := func(run tableRun, width float64) {
		if run.text == "" {
			return
		}
		if last := len(current.runs) - 1; last >= 0 && sameTableRunStyle(current.runs[last], run) {
			current.runs[last].text += run.text
		} else {
			current.runs = append(current.runs, run)
		}
		current.width += width
	}
	flush := func() {
		lines = append(lines, current)
		current = tableLine{}
	}
	if !wrap {
		for _, run := range runs {
			parts := strings.Split(run.text, "\n")
			for i, part := range parts {
				if i > 0 {
					flush()
				}
				partRun := run
				partRun.text = part
				appendRun(partRun, measure(part))
			}
		}
		flush()
		return lines
	}
	spaceWidth := measure(" ")
	for _, token := range tokenizeTableRuns(runs) {
		switch token.text {
		case "\n":
			flush()
			continue
		case " ":
			if len(current.runs) > 0 {
				appendRun(token, spaceWidth)
			}
			continue
		}
		width := measure(token.text)
		if len(current.runs) > 0 && current.width+width > available {
			flush()
		}
		if width > available {
			runes := []rune(token.text)
			boundaries := graphemeBoundaries(runes)
			for i := 0; i+1 < len(boundaries); i++ {
				cluster := string(runes[boundaries[i]:boundaries[i+1]])
				clusterWidth := measure(cluster)
				if len(current.runs) > 0 && current.width+clusterWidth > available {
					flush()
				}
				clusterRun := token
				clusterRun.text = cluster
				appendRun(clusterRun, clusterWidth)
			}
			continue
		}
		appendRun(token, width)
	}
	flush()
	return lines
}

// tokenizeTableRuns splits styled runs into wrap tokens: spaces, newlines,
// individual CJK runes and whole Latin words. Style changes break a word,
// which keeps each token single-styled.
func tokenizeTableRuns(runs []tableRun) []tableRun {
	var tokens []tableRun
	for _, run := range runs {
		var word strings.Builder
		flush := func() {
			if word.Len() == 0 {
				return
			}
			token := run
			token.text = word.String()
			tokens = append(tokens, token)
			word.Reset()
		}
		for _, r := range run.text {
			switch {
			case r == '\n':
				flush()
				token := run
				token.text = "\n"
				tokens = append(tokens, token)
			case unicode.IsSpace(r):
				flush()
				token := run
				token.text = " "
				tokens = append(tokens, token)
			case isCJK(r):
				flush()
				token := run
				token.text = string(r)
				tokens = append(tokens, token)
			default:
				word.WriteRune(r)
			}
		}
		flush()
	}
	return tokens
}

func sameTableRunStyle(a, b tableRun) bool {
	return a.hasColor == b.hasColor && a.color == b.color &&
		a.hasBackground == b.hasBackground && a.background == b.background &&
		a.bold == b.bold && a.underline == b.underline
}

func isCJK(r rune) bool {
	return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r)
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

// rowHeightAt returns the displayed row's height: an explicit RowHeights
// value wins, otherwise the automatic height from the wrapped cell lines.
func (t *TableWidget) rowHeightAt(index int) float64 {
	if index >= 0 && index < len(t.heights) && t.heights[index] > 0 {
		return t.heights[index]
	}
	if index >= 0 && index < len(t.autoHeights) && t.autoHeights[index] > 0 {
		return t.autoHeights[index]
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

// Selected returns the active displayed row index, or -1.
func (t *TableWidget) Selected() int {
	return t.selected
}

// SelectedRows returns all selected displayed row indices in ascending
// order.
func (t *TableWidget) SelectedRows() []int {
	rows := make([]int, 0, len(t.selection))
	for row := range t.selection {
		if row >= 0 && row < len(t.rows) {
			rows = append(rows, row)
		}
	}
	sort.Ints(rows)
	return rows
}

// SetSelected replaces the whole selection with one displayed row. A
// negative index clears it. Selection and scrolling are independent: the
// viewport does not move. Call RevealSelection (or the keyboard navigation,
// which reveals automatically) when the selected row should be scrolled into
// view.
func (t *TableWidget) SetSelected(index int) {
	if index >= len(t.rows) {
		index = len(t.rows) - 1
	}
	if index < 0 {
		index = -1
	}
	if t.selected == index && len(t.selection) <= 1 && (index < 0 || t.selection[index]) {
		return
	}
	t.selection = make(map[int]bool)
	t.selected = index
	t.anchor = index
	if index >= 0 {
		t.selection[index] = true
	}
	t.notifySelection()
}

// SetSelectedRows replaces the selection with the given displayed rows.
// Invalid indices are dropped, duplicates collapsed and the highest valid
// row becomes active. An empty slice clears the selection.
func (t *TableWidget) SetSelectedRows(rows []int) {
	next := make(map[int]bool)
	for _, row := range rows {
		if row >= 0 && row < len(t.rows) {
			next[row] = true
		}
	}
	if len(next) == 0 {
		t.selected, t.anchor = -1, -1
	} else {
		t.selected = len(t.rows) - 1
		for t.selected >= 0 && !next[t.selected] {
			t.selected--
		}
		t.anchor = t.selected
	}
	t.selection = next
	t.notifySelection()
}

// ToggleSelected adds or removes one displayed row from the selection. The
// row becomes active when added; toggling the active row off moves the
// active row to the highest remaining selection.
func (t *TableWidget) ToggleSelected(index int) {
	if index < 0 || index >= len(t.rows) {
		return
	}
	if t.selection == nil {
		t.selection = make(map[int]bool)
	}
	if t.selection[index] {
		delete(t.selection, index)
	} else {
		t.selection[index] = true
		t.selected = index
	}
	if t.selection[index] {
		t.anchor = index
	} else if t.selected == index {
		t.selected = -1
		for t.selected = len(t.rows) - 1; t.selected >= 0; t.selected-- {
			if t.selection[t.selected] {
				break
			}
		}
	}
	t.notifySelection()
}

// OnSelectionChange installs a callback that receives the full selected row
// set after any change. OnSelect still fires for the active row.
func (t *TableWidget) OnSelectionChange(fn func([]int)) *TableWidget {
	t.onSelectionChange = fn
	return t
}

// rowSelected reports whether the displayed row is in the selection set.
func (t *TableWidget) rowSelected(index int) bool {
	return t.selection[index]
}

func (t *TableWidget) notifySelection() {
	if t.onSelect != nil {
		t.onSelect(t.selected)
	}
	if t.onSelectionChange != nil {
		t.onSelectionChange(t.SelectedRows())
	}
}

// clampSelection drops selected rows that no longer exist and repairs the
// active row after a row replacement.
func (t *TableWidget) clampSelection() {
	if t.selection == nil {
		t.selection = make(map[int]bool)
	}
	for row := range t.selection {
		if row < 0 || row >= len(t.rows) {
			delete(t.selection, row)
		}
	}
	if t.selected >= len(t.rows) {
		t.selected = -1
	}
	if t.selected >= 0 && !t.selection[t.selected] {
		t.selection[t.selected] = true
	}
	if len(t.selection) == 0 {
		t.selected = -1
	}
	if t.anchor < 0 || t.anchor >= len(t.rows) {
		t.anchor = t.selected
	}
}

// selectRange replaces the selection with the contiguous rows between the
// anchor and target, keeping target active.
func (t *TableWidget) selectRange(target int) {
	if target < 0 || target >= len(t.rows) {
		return
	}
	anchor := t.anchor
	if anchor < 0 || anchor >= len(t.rows) {
		anchor = target
	}
	t.anchor = anchor
	low, high := min(anchor, target), max(anchor, target)
	t.selection = make(map[int]bool, high-low+1)
	for row := low; row <= high; row++ {
		t.selection[row] = true
	}
	t.selected = target
	if t.onSelect != nil {
		t.onSelect(target)
	}
	if t.onSelectionChange != nil {
		t.onSelectionChange(t.SelectedRows())
	}
}

// RevealSelection scrolls the selected row into the viewport. It does
// nothing when no row is selected.
func (t *TableWidget) RevealSelection() {
	t.ensureVisible(t.selected)
}

// ScrollTo moves the table's scroll offset, clamped to the content bounds.
// It never changes the selection.
func (t *TableWidget) ScrollTo(x, y float64) {
	t.scrollX, t.scrollY = x, y
	t.clampScrollTo(t.contentRect())
}

// ScrollBy moves the scroll offset by the given deltas, clamped to the
// content bounds. It never changes the selection.
func (t *TableWidget) ScrollBy(dx, dy float64) {
	t.ScrollTo(t.scrollX+dx, t.scrollY+dy)
}

// ScrollPosition returns the current horizontal and vertical offsets.
func (t *TableWidget) ScrollPosition() (x, y float64) {
	return t.scrollX, t.scrollY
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
	if gridCell := t.gridCellAt(row, column); gridCell != nil {
		row, column = gridCell.row, gridCell.column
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
		t.resizing = false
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

// ensureColumnVisible scrolls the selected column into the horizontal
// viewport without touching vertical scroll or selection.
func (t *TableWidget) ensureColumnVisible(column int) {
	content := t.contentRect()
	widths := t.columnWidths(content)
	if column < 0 || column >= len(widths) || content.Width <= 0 {
		return
	}
	left := 0.0
	for i := 0; i < column; i++ {
		left += widths[i]
	}
	right := left + widths[column]
	if left < t.scrollX {
		t.scrollX = left
	}
	if right > t.scrollX+content.Width {
		t.scrollX = right - content.Width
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
	return p.X >= content.X && p.X <= content.X+content.Width &&
		p.Y >= content.Y && p.Y < content.Y+height
}

// gridCellAt resolves a grid position to its merge origin, or nil outside
// the grid.
func (t *TableWidget) gridCellAt(row, column int) *tableGridCell {
	if row < 0 || row >= len(t.grid) || column < 0 || column >= len(t.grid[row]) {
		return nil
	}
	return t.grid[row][column]
}

// resizeBorderAt returns the column whose right border is under p in the
// header, or -1 when the pointer is not on a resizable border.
func (t *TableWidget) resizeBorderAt(p driver.Point) int {
	if !t.headerAt(p) {
		return -1
	}
	content := t.contentRect()
	x := content.X - t.scrollX
	for column, width := range t.columnWidths(content) {
		right := x + width
		if p.X >= right-tableResizeGrip && p.X <= right+tableResizeGrip {
			return column
		}
		x = right
	}
	return -1
}

// cursorAt reports a horizontal resize cursor over a header border.
func (t *TableWidget) cursorAt(p driver.Point) (driver.CursorShape, bool) {
	if !t.enabled || !t.resizable {
		return driver.CursorDefault, false
	}
	if t.resizeBorderAt(p) >= 0 || t.resizing {
		return driver.CursorResizeHorizontal, true
	}
	return driver.CursorDefault, false
}

// cellRect returns the arranged rect of one displayed cell with the current
// scroll offsets applied. A merged cell returns its full spanned rect.
func (t *TableWidget) cellRect(row, column int) render.Rect {
	content := t.contentRect()
	if row < 0 || row >= len(t.rows) || column < 0 || column >= len(t.headers) {
		return render.Rect{}
	}
	colSpan, rowSpan := 1, 1
	if gridCell := t.gridCellAt(row, column); gridCell != nil {
		row, column = gridCell.row, gridCell.column
		colSpan, rowSpan = gridCell.colSpan, gridCell.rowSpan
	}
	widths := t.columnWidths(content)
	x := content.X - t.scrollX
	for i := 0; i < column && i < len(widths); i++ {
		x += widths[i]
	}
	width := 0.0
	for i := column; i < column+colSpan && i < len(widths); i++ {
		width += widths[i]
	}
	height := 0.0
	for i := row; i < row+rowSpan && i+1 < len(t.offsets); i++ {
		height += t.offsets[i+1] - t.offsets[i]
	}
	return render.Rect{
		X:      x,
		Y:      content.Y + tableHeaderHeight + t.offsets[row] - t.scrollY,
		Width:  width,
		Height: height,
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
	row := t.selected
	if gridCell := t.gridCellAt(row, column); gridCell != nil {
		row, column = gridCell.row, gridCell.column
	}
	t.editing = true
	t.editRow = row
	t.editCol = column
	t.editText = t.rows[row][column].PlainText()
	t.editor = TextArea(&t.editText)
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
	if source < 0 || source >= len(t.source) || t.source[source][column].PlainText() == value {
		return true
	}
	// Editing replaces the cell with plain text; keep its span geometry.
	cell := &t.source[source][column]
	cell.Text = value
	cell.Runs = nil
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
	} else if row < len(t.rows) && column < len(t.rows[row]) {
		t.rows[row][column].Text = value
		t.rows[row][column].Runs = nil
		t.invalidateLayout()
		t.reflow()
		t.clampScrollTo(t.contentRect())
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
	content := t.contentRect()
	if content.Width > 0 && content.Height > 0 {
		// Wrapping depends on the real column widths, so laying the cells
		// out after arrange is what makes row heights match the rendered
		// lines.
		t.layoutCells(t.columnWidths(content))
		t.rebuildOffsets()
	}
	t.clampScrollTo(content)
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
	widths := t.columnWidths(content)
	if t.layoutCells(widths) {
		t.rebuildOffsets()
	}
	t.clampScrollTo(content)

	// Header: fixed vertically, scrolls horizontally with the columns. Its
	// palette is separately styleable (header-background/header-color) so a
	// dark table can keep a dark header instead of the light theme default.
	headerRect := render.Rect{X: content.X, Y: content.Y, Width: content.Width, Height: min(tableHeaderHeight, content.Height)}
	ctx.SetClip(headerRect)
	ctx.DrawRect(headerRect, box.headerBackground)
	t.drawHeaderCells(ctx, headerRect, widths, content, box.headerText)
	ctx.ClearClip()

	ctx.SetClip(content)
	bodyTop := content.Y + tableHeaderHeight
	body := t.bodyHeight(content)
	if body > 0 && len(t.rows) > 0 {
		first := t.firstVisibleRow()
		last := first
		for last < len(t.rows) && t.offsets[last] < t.scrollY+body {
			last++
		}
		for index := first; index < last; index++ {
			if !t.rowSelected(index) {
				continue
			}
			ctx.DrawRect(render.Rect{
				X: content.X, Y: bodyTop + t.offsets[index] - t.scrollY,
				Width: content.Width, Height: t.rowHeightAt(index),
			}, box.selection)
		}
		// A row-spanning cell can start above the viewport; begin drawing
		// far enough back to keep its visible part on screen.
		start := max(0, first-t.maxRowSpan+1)
		for index := start; index < last; index++ {
			for _, gridCell := range t.gridCellsByRow[index] {
				t.drawGridCell(ctx, gridCell, widths, content, bodyTop, box)
			}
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

// drawCells paints the single-line header cells at rowY. Each cell is clipped
// to its own column so text never bleeds into the neighbour.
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

// drawGridCell paints one merged cell: its full spanned rect, its wrapped
// styled lines vertically centered, and its rich runs in order.
func (t *TableWidget) drawGridCell(ctx *drawContext, gridCell *tableGridCell, widths []float64, content render.Rect, bodyTop float64, style componentStyle) {
	if gridCell == nil {
		return
	}
	x := content.X - t.scrollX
	for column := 0; column < gridCell.column && column < len(widths); column++ {
		x += widths[column]
	}
	width := 0.0
	for column := gridCell.column; column < gridCell.column+gridCell.colSpan && column < len(widths); column++ {
		width += widths[column]
	}
	y := bodyTop + t.offsets[gridCell.row] - t.scrollY
	height := t.offsets[gridCell.row+gridCell.rowSpan] - t.offsets[gridCell.row]
	cell := render.Rect{X: x, Y: y, Width: width, Height: height}
	if cell.Width <= 0 || cell.Height <= 0 || !rectsIntersect(cell, content) {
		return
	}
	lineHeight := t.cellLineHeight
	if lineHeight <= 0 {
		lineHeight = tableFallbackLineHeight
	}
	top := y + (height-float64(len(gridCell.lines))*lineHeight)/2
	ctx.SetClip(intersectRects(cell, content))
	for line, wrapped := range gridCell.lines {
		t.drawTableLine(ctx, wrapped, cell.X+tableCellPaddingX, top+float64(line)*lineHeight, lineHeight, style.text)
	}
	ctx.ClearClip()
}

// drawTableLine paints one line of styled runs, advancing the pen by each
// run's measured width. Bold is synthesized with a second pass offset by one
// pixel; underline draws a rule below the run.
func (t *TableWidget) drawTableLine(ctx *drawContext, line tableLine, x, y, lineHeight float64, fallback render.Color) {
	cursor := x
	for _, run := range line.runs {
		if run.text == "" {
			continue
		}
		color := fallback
		if run.hasColor {
			color = run.color
		}
		width := measureTableText(t.face, run.text)
		if run.hasBackground {
			ctx.DrawRect(render.Rect{X: cursor, Y: y, Width: width, Height: lineHeight}, run.background)
		}
		ctx.DrawText(run.text, driver.Point{X: cursor, Y: y}, color, t.face)
		if run.bold {
			ctx.DrawText(run.text, driver.Point{X: cursor + 1, Y: y}, color, t.face)
		}
		if run.underline {
			ctx.DrawRect(render.Rect{X: cursor, Y: y + lineHeight - 2, Width: width, Height: 1}, color)
		}
		cursor += width
	}
}

func measureTableText(face *text.Face, value string) float64 {
	if face == nil || value == "" {
		return 0
	}
	block := textBlock{text: value, face: face}
	if bitmap := block.rasterize(); bitmap.Width > 0 {
		return float64(bitmap.Width)
	}
	return 0
}

func rectsIntersect(a, b render.Rect) bool {
	return a.X < b.X+b.Width && a.X+a.Width > b.X &&
		a.Y < b.Y+b.Height && a.Y+a.Height > b.Y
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
		if t.resizing {
			return t.dragResize(e.Position)
		}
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
				if column := t.resizeBorderAt(e.Position); column >= 0 && t.resizable {
					t.beginResize(column, e.Position)
					return true, true
				}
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
			column := t.columnAt(e.Position)
			if gridCell := t.gridCellAt(row, column); gridCell != nil {
				row, column = gridCell.row, gridCell.column
			}
			t.pressed = true
			t.column = column
			switch {
			case e.Mods&driver.ModShift != 0:
				t.selectRange(row)
			case e.Mods&driver.ModCtrl != 0:
				t.ToggleSelected(row)
			default:
				t.SetSelected(row)
			}
			return true, true
		case driver.ActionRelease:
			if t.resizing {
				t.resizing = false
				return true, true
			}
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
		return t.handleKey(e.Key, e.Mods)
	}
	return false, false
}

// beginResize freezes the current column widths and starts dragging the
// right border of one column.
func (t *TableWidget) beginResize(column int, at driver.Point) {
	widths := t.columnWidths(t.contentRect())
	if column < 0 || column >= len(widths) {
		return
	}
	t.widths = append([]float64(nil), widths...)
	t.resizing = true
	t.resizeColumn = column
	t.resizeStartX = at.X
	t.resizeStartWidth = widths[column]
	t.pressed = false
}

// dragResize applies the horizontal drag to the active column, reflows the
// cells and keeps the scroll offset valid.
func (t *TableWidget) dragResize(at driver.Point) (handled, redraw bool) {
	if !t.resizing || t.resizeColumn < 0 || t.resizeColumn >= len(t.headers) {
		t.resizing = false
		return false, false
	}
	width := max(tableMinColumnWidth, t.resizeStartWidth+at.X-t.resizeStartX)
	if t.resizeColumn >= len(t.widths) {
		return false, false
	}
	t.widths[t.resizeColumn] = width
	content := t.contentRect()
	if content.Width > 0 && content.Height > 0 {
		t.layoutCells(t.columnWidths(content))
		t.rebuildOffsets()
	}
	t.clampScrollTo(content)
	if t.editor != nil {
		t.editor.arrange(t.cellRect(t.editRow, t.editCol))
	}
	return true, true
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
	if gridCell := t.gridCellAt(row, column); gridCell != nil {
		row, column = gridCell.row, gridCell.column
	}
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
				// Shift+Enter inserts a newline in a multi-line cell;
				// plain Enter commits.
				if e.Mods&driver.ModShift != 0 && e.Action == driver.ActionPress {
					t.editor.activate()
					return true, true
				}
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
			case driver.KeyUp, driver.KeyDown, driver.KeyPageUp, driver.KeyPageDown, driver.KeySpace:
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

func (t *TableWidget) handleKey(key driver.Key, mods driver.Modifiers) (handled, redraw bool) {
	if len(t.rows) == 0 {
		return false, false
	}
	if key == driver.KeyA && mods&driver.ModCtrl != 0 {
		all := make([]int, len(t.rows))
		for i := range all {
			all[i] = i
		}
		t.SetSelectedRows(all)
		return true, true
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
		t.ensureColumnVisible(t.column)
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
		t.ensureColumnVisible(t.column)
		return true, true
	case driver.KeySpace:
		t.ToggleSelected(current)
		return true, true
	default:
		return false, false
	}
	if mods&driver.ModShift != 0 {
		t.selectRange(target)
	} else {
		t.SetSelected(target)
		t.anchor = target
	}
	if t.column < 0 && columns > 0 {
		t.column = 0
	}
	t.ensureVisible(target)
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
	t.invalidateLayout()
	t.reflow()
	if t.editor != nil {
		t.editor.setFace(face)
	}
}
