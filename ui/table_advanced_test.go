package ui

import (
	"testing"

	"github.com/zhoudm1743/meltemi/internal/driver"
)

func TestTableSpans(t *testing.T) {
	face := testFace(t)
	table := TableCells([]string{"A", "B", "C"}, [][]TableCell{
		{{Text: "merged", ColSpan: 2}, {Text: "c"}},
		{{Text: "a"}, {Text: "b"}, {Text: "c2"}},
		{{Text: "tall", RowSpan: 2}, {Text: "d"}, {Text: "e"}},
		{{Text: "f"}, {Text: "g"}},
	})
	setTreeFace(table, face)
	table.measure(Constraints{})
	table.arrange(rect(0, 0, 360, 240))

	origin := table.gridCellAt(0, 0)
	if origin == nil || origin.colSpan != 2 || origin.rowSpan != 1 {
		t.Fatalf("colspan origin = %+v", origin)
	}
	if table.gridCellAt(0, 1) != origin {
		t.Error("covered column did not point at the merge origin")
	}
	tall := table.gridCellAt(3, 0)
	if tall == nil || tall.row != 2 || tall.rowSpan != 2 {
		t.Fatalf("rowspan origin = %+v", tall)
	}
	if table.gridCellAt(2, 0) != tall || table.gridCellAt(3, 0) != tall {
		t.Error("rowspan coverage is wrong")
	}
	if widths := table.columnWidths(table.contentRect()); origin.width < widths[0]+widths[1]-0.01 {
		t.Errorf("merged cell width = %v, want %v+%v", origin.width, widths[0], widths[1])
	}
	painter := &stylePainter{}
	table.drawStyled(&drawContext{face: face, painter: painter}, table.resolved)
	counts := map[string]int{}
	for _, op := range painter.ops {
		if op.kind == "text" {
			counts[op.text]++
		}
	}
	if counts["merged"] != 1 || counts["tall"] != 1 {
		t.Errorf("merged cells drew %v", counts)
	}

	// Clicking a covered slot selects the merge origin.
	content := table.contentRect()
	widths := table.columnWidths(content)
	point := driver.Point{
		X: content.X + widths[0] + 5,
		Y: content.Y + tableHeaderHeight + tableRowHeight/2,
	}
	table.handleEvent(driver.Event{Kind: driver.EventMouseButton, Button: driver.MouseButtonLeft,
		Action: driver.ActionPress, Position: point})
	if row, column := table.SelectedCell(); row != 0 || column != 0 {
		t.Errorf("covered-cell click selected %d/%d, want 0/0", row, column)
	}

	// Editing uses the full merged rect.
	table.Editable(true)
	table.setFocused(true)
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyEnter, Action: driver.ActionPress})
	if !table.editing {
		t.Fatal("merged cell did not enter editing")
	}
	cell := table.cellRect(0, 0)
	if cell.Width < widths[0]+widths[1]-0.01 {
		t.Errorf("merged editor rect width = %v", cell.Width)
	}
	table.cancelEditing()

	// A rowspan cell edits and draws across its combined height.
	tallPoint := driver.Point{
		X: content.X + 5,
		Y: content.Y + tableHeaderHeight + table.offsets[3] + (table.offsets[4]-table.offsets[3])/2,
	}
	table.handleEvent(driver.Event{Kind: driver.EventMouseButton, Button: driver.MouseButtonLeft,
		Action: driver.ActionPress, Position: tallPoint})
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyEnter, Action: driver.ActionPress})
	if !table.editing {
		t.Fatal("rowspan cell did not enter editing")
	}
	tallRect := table.cellRect(2, 0)
	if tallRect.Height < table.offsets[4]-table.offsets[2]-0.01 {
		t.Errorf("rowspan editor height = %v, want %v", tallRect.Height, table.offsets[4]-table.offsets[2])
	}
	table.cancelEditing()

	// Accessibility reports the merge spans on the origin cell only.
	node := accessibleTableNode(table)
	if len(node.Children) != 4 || len(node.Children[0].Children) != 2 {
		t.Fatalf("accessible merged grid = %+v", node.Children)
	}
	if cell := node.Children[0].Children[0]; cell.ColumnSpan != 2 || cell.RowSpan != 1 {
		t.Errorf("accessible colspan cell = %+v", cell)
	}

	// Sorting is ignored while spans exist.
	table.Sort(0, SortAscending)
	if column, direction := table.SortState(); column != -1 || direction != SortNone {
		t.Errorf("sort with spans = %d/%v", column, direction)
	}
}

func TestTableRichTextRuns(t *testing.T) {
	face := testFace(t)
	table := TableCells([]string{"A"}, [][]TableCell{{{
		Runs: []TextRun{
			{Text: "bold", Bold: true, Background: "#00ff00"},
			{Text: " red", Color: "#ff0000", Underline: true},
		},
	}}})
	setTreeFace(table, face)
	table.measure(Constraints{})
	table.arrange(rect(0, 0, 300, 120))

	painter := &stylePainter{}
	table.drawStyled(&drawContext{face: face, painter: painter}, table.resolved)
	boldCount, redRun, underline, highlight := 0, false, false, false
	for _, op := range painter.ops {
		switch op.kind {
		case "text":
			switch op.text {
			case "bold":
				boldCount++
			case " red":
				redRun = nearColor(op.color, 1, 0, 0)
			}
		case "rect":
			if nearColor(op.color, 1, 0, 0) && op.rect.Height == 1 {
				underline = true
			}
			if nearColor(op.color, 0, 1, 0) {
				highlight = true
			}
		}
	}
	if boldCount < 2 {
		t.Errorf("bold run drew %d times, want a synthetic double pass", boldCount)
	}
	if !redRun {
		t.Error("rich run color was not applied")
	}
	if !underline {
		t.Error("rich run underline was not painted")
	}
	if !highlight {
		t.Error("rich run background was not painted")
	}

	// Editing replaces the cell with plain text.
	table.Editable(true)
	table.setFocused(true)
	table.SetSelectedCell(0, 0)
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyEnter, Action: driver.ActionPress})
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyA, Mods: driver.ModCtrl, Action: driver.ActionPress})
	table.handleEvent(driver.Event{Kind: driver.EventRune, Rune: 'x'})
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyEnter, Action: driver.ActionPress})
	if got := table.Cells()[0][0]; got.Text != "x" || len(got.Runs) != 0 {
		t.Errorf("edited rich cell = %+v", got)
	}
}

func TestTableMultiSelection(t *testing.T) {
	face := testFace(t)
	table := Table([]string{"A"}, [][]string{
		{"0"}, {"1"}, {"2"}, {"3"}, {"4"}, {"5"}, {"6"}, {"7"}, {"8"}, {"9"},
	})
	setTreeFace(table, face)
	table.measure(Constraints{})
	table.arrange(rect(0, 0, 240, 400))
	var changed [][]int
	table.OnSelectionChange(func(rows []int) { changed = append(changed, rows) })

	table.SetSelectedRows([]int{5, 1, 3, 3, 99})
	if got := table.SelectedRows(); len(got) != 3 || got[0] != 1 || got[1] != 3 || got[2] != 5 {
		t.Errorf("selected rows = %v", got)
	}
	if table.Selected() != 5 {
		t.Errorf("active row = %d, want 5", table.Selected())
	}
	if len(changed) != 1 {
		t.Errorf("selection callback ran %d times", len(changed))
	}

	table.SetSelected(2)
	if got := table.SelectedRows(); len(got) != 1 || got[0] != 2 {
		t.Errorf("single selection = %v", got)
	}
	table.ToggleSelected(4)
	if got := table.SelectedRows(); len(got) != 2 || got[0] != 2 || got[1] != 4 {
		t.Errorf("toggle selection = %v", got)
	}
	table.ToggleSelected(2)
	if got := table.SelectedRows(); len(got) != 1 || got[0] != 4 {
		t.Errorf("toggle-off selection = %v", got)
	}

	// Shift+click and Ctrl+click through the mouse path.
	content := table.contentRect()
	rowPoint := func(row int) driver.Point {
		return driver.Point{
			X: content.X + 5,
			Y: content.Y + tableHeaderHeight + float64(row)*tableRowHeight + tableRowHeight/2,
		}
	}
	table.SetSelected(1)
	table.handleEvent(driver.Event{Kind: driver.EventMouseButton, Button: driver.MouseButtonLeft,
		Action: driver.ActionPress, Position: rowPoint(4)})
	if got := table.SelectedRows(); len(got) != 1 || got[0] != 4 {
		t.Errorf("plain click rows = %v", got)
	}
	table.handleEvent(driver.Event{Kind: driver.EventMouseButton, Button: driver.MouseButtonLeft,
		Action: driver.ActionPress, Position: rowPoint(7), Mods: driver.ModShift})
	if got := table.SelectedRows(); len(got) != 4 || got[0] != 4 || got[3] != 7 {
		t.Errorf("shift click rows = %v", got)
	}
	table.handleEvent(driver.Event{Kind: driver.EventMouseButton, Button: driver.MouseButtonLeft,
		Action: driver.ActionPress, Position: rowPoint(9), Mods: driver.ModCtrl})
	if got := table.SelectedRows(); len(got) != 5 || got[4] != 9 {
		t.Errorf("ctrl click rows = %v", got)
	}

	// Keyboard: Shift extends, Space toggles the active row, Ctrl+A selects
	// every row.
	table.SetSelected(0)
	table.setFocused(true)
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyDown, Mods: driver.ModShift, Action: driver.ActionPress})
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyDown, Mods: driver.ModShift, Action: driver.ActionPress})
	if got := table.SelectedRows(); len(got) != 3 || got[0] != 0 || got[2] != 2 {
		t.Errorf("shift+down rows = %v", got)
	}
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeySpace, Action: driver.ActionPress})
	if got := table.SelectedRows(); len(got) != 2 {
		t.Errorf("space toggle rows = %v", got)
	}
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyA, Mods: driver.ModCtrl, Action: driver.ActionPress})
	if got := table.SelectedRows(); len(got) != 10 {
		t.Errorf("ctrl+A rows = %d", len(got))
	}
}

func TestTableColumnResize(t *testing.T) {
	face := testFace(t)
	table := Table([]string{"A", "B"}, [][]string{
		{"alpha beta gamma delta", "two"},
	})
	setTreeFace(table, face)
	table.measure(Constraints{})
	table.arrange(rect(0, 0, 300, 160))
	content := table.contentRect()
	widths := table.columnWidths(content)
	border := driver.Point{
		X: content.X + widths[0],
		Y: content.Y + tableHeaderHeight/2,
	}

	if shape, ok := table.cursorAt(border); !ok || shape != driver.CursorResizeHorizontal {
		t.Errorf("border cursor = %v/%v", shape, ok)
	}
	table.handleEvent(driver.Event{Kind: driver.EventMouseButton, Button: driver.MouseButtonLeft,
		Action: driver.ActionPress, Position: border})
	if !table.resizing {
		t.Fatal("header border press did not start a resize")
	}
	if column, direction := table.SortState(); column != -1 || direction != SortNone {
		t.Errorf("resize press also sorted: %d/%v", column, direction)
	}
	table.handleEvent(driver.Event{Kind: driver.EventMouseMove, Position: driver.Point{X: border.X + 60, Y: border.Y}})
	table.handleEvent(driver.Event{Kind: driver.EventMouseButton, Button: driver.MouseButtonLeft,
		Action: driver.ActionRelease, Position: driver.Point{X: border.X + 60, Y: border.Y}})
	if table.resizing {
		t.Error("release did not end the resize")
	}
	newWidths := table.columnWidths(table.contentRect())
	if newWidths[0] < widths[0]+50 {
		t.Errorf("resized column = %v, want about %v", newWidths[0], widths[0]+60)
	}
	newBorder := driver.Point{X: content.X + newWidths[0], Y: border.Y}
	if shape, ok := table.cursorAt(newBorder); !ok || shape != driver.CursorResizeHorizontal {
		t.Errorf("moved border cursor = %v/%v", shape, ok)
	}

	table.ColumnsResizable(false)
	if _, ok := table.cursorAt(driver.Point{X: content.X + newWidths[0], Y: border.Y}); ok {
		t.Error("disabled resizing still reported a resize cursor")
	}
}
