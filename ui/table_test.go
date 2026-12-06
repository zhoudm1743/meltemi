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
