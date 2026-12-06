package ui

import (
	"testing"

	"github.com/zhoudm1743/meltemi/internal/driver"
)

func TestTableMeasure(t *testing.T) {
	face := testFace(t)
	table := Table([]string{"Name", "Value"}, [][]string{
		{"alpha", "1"}, {"beta", "2"},
	})
	setTreeFace(table, face)

	got := table.measure(Constraints{Max: size(800, 800)})
	if got.Width < tableNaturalWidth {
		t.Errorf("table natural width = %v, want at least %v", got.Width, tableNaturalWidth)
	}
	wantHeight := tableHeaderHeight + 2*tableRowHeight + 2*inputBorderWidth
	if got.Height != wantHeight {
		t.Errorf("table natural height = %v, want %v", got.Height, wantHeight)
	}

	styled := resolved(map[string]string{"width": "300px", "height": "140px"})
	if got := table.measureStyled(Constraints{}, styled); got != size(300, 140) {
		t.Errorf("styled table size = %v, want 300x140", got)
	}

	// Explicit widths drive the natural width.
	wide := Table([]string{"A", "B"}, nil).Widths(400, 0)
	setTreeFace(wide, face)
	if got := wide.measure(Constraints{}); got.Width < 400 {
		t.Errorf("table with a 400px column measured %v wide", got.Width)
	}
}

func TestTableSelection(t *testing.T) {
	face := testFace(t)
	var selected []int
	table := Table([]string{"A"}, [][]string{{"one"}, {"two"}, {"three"}}).
		Sortable(false).
		OnSelect(func(index int) { selected = append(selected, index) })
	setTreeFace(table, face)
	table.measure(Constraints{})
	table.arrange(rect(0, 0, 300, 200))

	content := table.contentRect()
	rowCenter := func(index int) driver.Point {
		return driver.Point{
			X: content.X + 5,
			Y: content.Y + tableHeaderHeight + float64(index)*tableRowHeight + tableRowHeight/2,
		}
	}

	// Clicking a body row selects it and notifies once.
	table.handleEvent(driver.Event{Kind: driver.EventMouseButton, Button: driver.MouseButtonLeft,
		Action: driver.ActionPress, Position: rowCenter(1)})
	if table.Selected() != 1 || len(selected) != 1 || selected[0] != 1 {
		t.Errorf("click selection = %d callbacks %v, want row 1 once", table.Selected(), selected)
	}
	// Clicking the header does not select.
	table.handleEvent(driver.Event{Kind: driver.EventMouseButton, Button: driver.MouseButtonLeft,
		Action: driver.ActionPress, Position: driver.Point{X: content.X + 2, Y: content.Y + 2}})
	if table.Selected() != 1 {
		t.Errorf("header click changed selection to %d", table.Selected())
	}

	// Keyboard navigation.
	table.setFocused(true)
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyDown, Action: driver.ActionPress})
	if table.Selected() != 2 {
		t.Errorf("Down selected %d, want 2", table.Selected())
	}
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyHome, Action: driver.ActionPress})
	if table.Selected() != 0 {
		t.Errorf("Home selected %d, want 0", table.Selected())
	}

	// SetSelected clamps and fires; identical values stay silent.
	table.SetSelected(99)
	if table.Selected() != 2 {
		t.Errorf("SetSelected(99) = %d, want clamped 2", table.Selected())
	}
	count := len(selected)
	table.SetSelected(2)
	if len(selected) != count {
		t.Errorf("re-selecting fired a callback")
	}
	table.SetSelected(-5)
	if table.Selected() != -1 {
		t.Errorf("SetSelected(-5) = %d, want cleared", table.Selected())
	}

	// SetRows clamps the selection without firing.
	table.SetSelected(2)
	count = len(selected)
	table.SetRows([][]string{{"only"}})
	if table.Selected() != -1 || len(selected) != count {
		t.Errorf("SetRows left selection %d callbacks %d", table.Selected(), len(selected)-count)
	}

	// A disabled table is inert.
	table.SetEnabled(false)
	table.handleEvent(driver.Event{Kind: driver.EventMouseButton, Button: driver.MouseButtonLeft,
		Action: driver.ActionPress, Position: rowCenter(0)})
	if table.Selected() != -1 {
		t.Errorf("disabled table selected %d", table.Selected())
	}
}

func TestTableVirtualizationAndScroll(t *testing.T) {
	face := testFace(t)
	rows := make([][]string, 100)
	for i := range rows {
		rows[i] = []string{"row"}
	}
	table := Table([]string{"A", "B"}, rows)
	setTreeFace(table, face)
	styled := resolved(map[string]string{"width": "240px", "height": "120px"})
	table.measureStyled(Constraints{}, styled)
	table.arrange(rect(0, 0, 240, 120))

	painter := &stylePainter{}
	table.drawStyled(&drawContext{face: face, painter: painter}, styled)

	texts := 0
	clips, clears := 0, 0
	for _, op := range painter.ops {
		switch op.kind {
		case "text":
			texts++
		case "clip":
			clips++
		case "clearClip":
			clears++
		}
	}
	content := table.contentRect()
	visibleRows := int(table.bodyHeight(content)/tableRowHeight) + 1
	// Two header cells plus at most two cells per visible body row.
	if texts == 0 || texts > 2+2*visibleRows {
		t.Errorf("drew %d texts, want header plus %d virtualized rows", texts, visibleRows)
	}
	if clips == 0 {
		t.Errorf("no per-cell clips recorded: %+v", painter.ops)
	}
	if last := painter.ops[len(painter.ops)-1]; last.kind != "clearClip" {
		t.Errorf("table did not restore clips, last op = %+v", last)
	}

	// The wheel scrolls the body and clamps at the end.
	content = table.contentRect()
	maxScroll := 100*tableRowHeight - table.bodyHeight(content)
	if handled, _ := table.consumeScroll(driver.Event{Kind: driver.EventScroll, ScrollY: -1}); !handled {
		t.Fatal("wheel did not scroll the table body")
	}
	table.consumeScroll(driver.Event{Kind: driver.EventScroll, ScrollY: -1000})
	if table.scrollY != maxScroll {
		t.Errorf("scrollY at the end = %v, want %v", table.scrollY, maxScroll)
	}
	if handled, _ := table.consumeScroll(driver.Event{Kind: driver.EventScroll, ScrollY: -1}); handled {
		t.Error("wheel at the clamped edge was consumed")
	}

	// Horizontal scrolling only exists when columns exceed the content.
	defaultScrollX := table.scrollX
	table.consumeScroll(driver.Event{Kind: driver.EventScroll, ScrollX: 1})
	if table.scrollX != defaultScrollX {
		t.Errorf("horizontal scroll moved without overflowing columns: %v", table.scrollX)
	}
	wide := Table([]string{"A", "B"}, rows).Widths(500, 500)
	setTreeFace(wide, face)
	wide.measureStyled(Constraints{}, resolved(map[string]string{"width": "240px", "height": "120px"}))
	wide.arrange(rect(0, 0, 240, 120))
	wide.consumeScroll(driver.Event{Kind: driver.EventScroll, ScrollX: 1})
	if wide.scrollX <= 0 {
		t.Errorf("wide table did not scroll horizontally: %v", wide.scrollX)
	}
}

func TestTableHoverAndRows(t *testing.T) {
	face := testFace(t)
	table := Table([]string{"A", "B"}, [][]string{{"1", "2", "dropped"}})
	setTreeFace(table, face)
	table.measure(Constraints{})
	table.arrange(rect(0, 0, 300, 120))

	rows := table.Rows()
	if len(rows) != 1 || len(rows[0]) != 2 || rows[0][1] != "2" {
		t.Errorf("rows = %v, want cells padded/truncated to the header", rows)
	}
	// Mutating the returned copy does not affect the table.
	rows[0][0] = "mutated"
	if table.Rows()[0][0] != "1" {
		t.Error("Rows returned an aliased slice")
	}

	content := table.contentRect()
	table.handleEvent(driver.Event{Kind: driver.EventMouseMove, Position: driver.Point{
		X: content.X + 5, Y: content.Y + tableHeaderHeight + tableRowHeight/2,
	}})
	if meta := table.styleMeta(); !meta.Hover {
		t.Errorf("hovered table meta = %+v, want Hover", meta)
	}
	if !table.clearHover() {
		t.Error("clearHover reported no change")
	}
}

func TestTableSorting(t *testing.T) {
	face := testFace(t)
	table := Table([]string{"Name", "Score"}, [][]string{
		{"beta", "2"}, {"Alpha", "3"}, {"gamma", "1"},
	})
	setTreeFace(table, face)
	table.measure(Constraints{})
	table.arrange(rect(0, 0, 320, 200))

	// Case-insensitive ascending sort.
	table.Sort(0, SortAscending)
	if got := table.Rows(); got[0][0] != "Alpha" || got[1][0] != "beta" || got[2][0] != "gamma" {
		t.Errorf("ascending sort = %v", got)
	}
	if column, direction := table.SortState(); column != 0 || direction != SortAscending {
		t.Errorf("sort state = %d/%v", column, direction)
	}

	// Sorting drops the selection.
	table.SetSelected(1)
	table.Sort(0, SortDescending)
	if table.Selected() != -1 {
		t.Errorf("sort kept selection %d", table.Selected())
	}
	if got := table.Rows(); got[0][0] != "gamma" || got[2][0] != "Alpha" {
		t.Errorf("descending sort = %v", got)
	}

	// Clicking the header toggles the direction of the same column.
	content := table.contentRect()
	table.handleEvent(driver.Event{Kind: driver.EventMouseButton, Button: driver.MouseButtonLeft,
		Action: driver.ActionPress, Position: driver.Point{X: content.X + 5, Y: content.Y + 5}})
	if _, direction := table.SortState(); direction != SortAscending {
		t.Errorf("header click direction = %v, want ascending", direction)
	}

	// The active column draws an ASCII direction indicator.
	painter := &stylePainter{}
	table.drawStyled(&drawContext{face: face, painter: painter}, table.resolved)
	found := false
	for _, op := range painter.ops {
		if op.kind == "text" && op.text == "^" {
			found = true
		}
	}
	if !found {
		t.Error("ascending header drew no ^ indicator")
	}

	// SortNone restores insertion order.
	table.Sort(0, SortNone)
	if got := table.Rows(); got[0][0] != "beta" || got[1][0] != "Alpha" {
		t.Errorf("unsorted rows = %v", got)
	}

	// A custom comparator drives the next sort.
	table.SortCompare(func(a, b string) int {
		if a < b {
			return 1
		}
		if a > b {
			return -1
		}
		return 0
	})
	table.Sort(0, SortAscending)
	if got := table.Rows(); got[0][0] != "gamma" || got[2][0] != "Alpha" {
		t.Errorf("custom compare sort = %v", got)
	}

	// Disabling sortability makes header clicks inert.
	inert := Table([]string{"A"}, [][]string{{"b"}, {"a"}}).Sortable(false)
	setTreeFace(inert, face)
	inert.measure(Constraints{})
	inert.arrange(rect(0, 0, 200, 120))
	inertContent := inert.contentRect()
	inert.handleEvent(driver.Event{Kind: driver.EventMouseButton, Button: driver.MouseButtonLeft,
		Action: driver.ActionPress, Position: driver.Point{X: inertContent.X + 5, Y: inertContent.Y + 5}})
	if column, _ := inert.SortState(); column != -1 {
		t.Errorf("header click sorted a non-sortable table")
	}
}

func TestTableRowHeights(t *testing.T) {
	face := testFace(t)
	table := Table([]string{"A"}, [][]string{{"zero"}, {"one"}, {"two"}}).
		RowHeights(40, 0, 60)
	setTreeFace(table, face)

	wantHeight := tableHeaderHeight + 40 + tableRowHeight + 60 + 2*inputBorderWidth
	if got := table.measure(Constraints{}); got.Height != wantHeight {
		t.Errorf("variable row height measure = %v, want %v", got.Height, wantHeight)
	}
	table.arrange(rect(0, 0, 240, 200))
	content := table.contentRect()

	rowCenter := func(y float64) driver.Point {
		return driver.Point{X: content.X + 5, Y: content.Y + tableHeaderHeight + y}
	}
	if got := table.rowAt(rowCenter(20)); got != 0 {
		t.Errorf("rowAt inside 40px row = %d, want 0", got)
	}
	if got := table.rowAt(rowCenter(50)); got != 1 {
		t.Errorf("rowAt inside default row = %d, want 1", got)
	}
	if got := table.rowAt(rowCenter(40 + tableRowHeight + 10)); got != 2 {
		t.Errorf("rowAt inside 60px row = %d, want 2", got)
	}
	if got := table.rowAt(rowCenter(40 + tableRowHeight + 60 + 1)); got != -1 {
		t.Errorf("rowAt below the last row = %d, want -1", got)
	}

	// Selection highlights use the variable height.
	table.SetSelected(0)
	painter := &stylePainter{}
	table.drawStyled(&drawContext{face: face, painter: painter}, table.resolved)
	found := false
	for _, op := range painter.ops {
		if op.kind == "rect" && op.rect.Height == 40 && op.rect.Width == content.Width {
			found = true
		}
	}
	if !found {
		t.Error("selection did not use the 40px row height")
	}
}

func TestTableEditing(t *testing.T) {
	face := testFace(t)
	type edit struct {
		row, column int
		value       string
	}
	var edits []edit
	table := Table([]string{"Name", "Score"}, [][]string{
		{"beta", "2"}, {"Alpha", "3"},
	}).Editable(true).OnCellEdit(func(row, column int, value string) {
		edits = append(edits, edit{row, column, value})
	})
	setTreeFace(table, face)
	table.measure(Constraints{})
	table.arrange(rect(0, 0, 400, 200))
	table.setFocused(true)
	content := table.contentRect()
	widths := table.columnWidths(content)
	cellPoint := func(row, column int) driver.Point {
		x := content.X + 5
		for i := 0; i < column; i++ {
			x += widths[i]
		}
		return driver.Point{X: x, Y: content.Y + tableHeaderHeight + float64(row)*tableRowHeight + tableRowHeight/2}
	}

	// Clicking a cell selects it and Enter opens the editor.
	table.handleEvent(driver.Event{Kind: driver.EventMouseButton, Button: driver.MouseButtonLeft,
		Action: driver.ActionPress, Position: cellPoint(0, 1)})
	if row, column := table.SelectedCell(); row != 0 || column != 1 {
		t.Fatalf("selected cell = %d/%d, want 0/1", row, column)
	}
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyEnter, Action: driver.ActionPress})
	if !table.editing {
		t.Fatal("Enter did not open the cell editor")
	}
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyA, Mods: driver.ModCtrl, Action: driver.ActionPress})
	table.handleEvent(driver.Event{Kind: driver.EventRune, Rune: '9'})
	if !table.editing {
		t.Error("typing closed the editor")
	}
	// Row navigation is suspended while the editor is open.
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyDown, Action: driver.ActionPress})
	if row, _ := table.SelectedCell(); row != 0 || !table.editing {
		t.Errorf("Down while editing moved the selection to %d", row)
	}
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyEnter, Action: driver.ActionPress})
	if table.editing {
		t.Error("Enter did not commit the editor")
	}
	if got := table.Rows()[0][1]; got != "9" {
		t.Errorf("committed value = %q, want 9", got)
	}
	if len(edits) != 1 || edits[0] != (edit{0, 1, "9"}) {
		t.Errorf("edit callback = %v", edits)
	}

	// Escape discards the edit.
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyEnter, Action: driver.ActionPress})
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyA, Mods: driver.ModCtrl, Action: driver.ActionPress})
	table.handleEvent(driver.Event{Kind: driver.EventRune, Rune: 'x'})
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyEscape, Action: driver.ActionPress})
	if table.editing {
		t.Error("Escape did not close the editor")
	}
	if got := table.Rows()[0][1]; got != "9" {
		t.Errorf("Escape changed the value to %q", got)
	}
	if len(edits) != 1 {
		t.Errorf("Escape fired the edit callback: %v", edits)
	}

	// Losing focus commits the pending value.
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyEnter, Action: driver.ActionPress})
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyA, Mods: driver.ModCtrl, Action: driver.ActionPress})
	table.handleEvent(driver.Event{Kind: driver.EventRune, Rune: 'z'})
	table.setFocused(false)
	if table.editing {
		t.Error("blur did not close the editor")
	}
	if got := table.Rows()[0][1]; got != "z" {
		t.Errorf("blur commit = %q, want z", got)
	}

	// Clicking another cell commits the open editor first.
	table.setFocused(true)
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyEnter, Action: driver.ActionPress})
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyA, Mods: driver.ModCtrl, Action: driver.ActionPress})
	table.handleEvent(driver.Event{Kind: driver.EventRune, Rune: 'w'})
	table.handleEvent(driver.Event{Kind: driver.EventMouseButton, Button: driver.MouseButtonLeft,
		Action: driver.ActionPress, Position: cellPoint(1, 0)})
	if table.editing {
		t.Error("clicking away did not commit the editor")
	}
	if got := table.Rows()[0][1]; got != "w" {
		t.Errorf("click-away commit = %q, want w", got)
	}
	if row, _ := table.SelectedCell(); row != 1 {
		t.Errorf("click-away selection = %d, want 1", row)
	}

	// A non-editable table leaves Enter unhandled.
	inert := Table([]string{"A"}, [][]string{{"one"}})
	setTreeFace(inert, face)
	inert.measure(Constraints{})
	inert.arrange(rect(0, 0, 200, 120))
	inert.setFocused(true)
	inert.SetSelected(0)
	if handled, _ := inert.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyEnter, Action: driver.ActionPress}); handled {
		t.Error("Enter opened an editor on a read-only table")
	}
}
