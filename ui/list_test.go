package ui

import (
	"fmt"
	"testing"

	"github.com/zhoudm1743/meltemi/internal/driver"
)

func clickList(t *testing.T, list *ListWidget, p driver.Point) (handled, redraw bool) {
	t.Helper()
	handled, redraw = list.handleEvent(driver.Event{
		Kind: driver.EventMouseButton, Button: driver.MouseButtonLeft,
		Action: driver.ActionPress, Position: p,
	})
	releaseHandled, releaseRedraw := list.handleEvent(driver.Event{
		Kind: driver.EventMouseButton, Button: driver.MouseButtonLeft,
		Action: driver.ActionRelease, Position: p,
	})
	return handled || releaseHandled, redraw || releaseRedraw
}

func TestListMeasureAndArrange(t *testing.T) {
	face := testFace(t)
	list := List(nil, "one", "two", "three")
	setTreeFace(list, face)

	got := list.measure(Constraints{Max: size(400, 400)})
	if got.Width < listNaturalWidth {
		t.Errorf("list natural width = %v, want at least %v", got.Width, listNaturalWidth)
	}
	wantHeight := 3*listRowHeight + 2*inputBorderWidth
	if got.Height != wantHeight {
		t.Errorf("list natural height = %v, want %v", got.Height, wantHeight)
	}

	// Explicit CSS width/height win over the natural size.
	styled := resolved(map[string]string{"width": "260px", "height": "90px"})
	if got := list.measureStyled(Constraints{}, styled); got != size(260, 90) {
		t.Errorf("styled list size = %v, want 260x90", got)
	}

	// Short lists keep one row of height instead of collapsing.
	empty := List(nil)
	setTreeFace(empty, face)
	if got := empty.measure(Constraints{}); got.Height != listRowHeight+2*inputBorderWidth {
		t.Errorf("empty list height = %v, want one row plus border", got.Height)
	}
}

func TestListSelection(t *testing.T) {
	face := testFace(t)
	value := ""
	var changes []string
	list := List(&value, "a", "b", "c").OnChange(func(v string) { changes = append(changes, v) })
	setTreeFace(list, face)
	list.measure(Constraints{})
	list.arrange(rect(0, 0, 200, 120))

	content := list.contentRect()
	rowCenter := func(index int) driver.Point {
		return driver.Point{
			X: content.X + 5,
			Y: content.Y + float64(index)*listRowHeight + listRowHeight/2,
		}
	}

	if handled, _ := clickList(t, list, rowCenter(1)); !handled {
		t.Fatal("click on a row was not handled")
	}
	if got := list.Value(); got != "b" {
		t.Errorf("value after click = %q, want b", got)
	}
	if value != "b" {
		t.Errorf("binding after click = %q, want b", value)
	}
	if len(changes) != 1 || changes[0] != "b" {
		t.Errorf("changes = %v, want [b]", changes)
	}
	// Re-selecting the same row fires nothing.
	clickList(t, list, rowCenter(1))
	if len(changes) != 1 {
		t.Errorf("re-selection fired %v, want no callback", changes)
	}

	// Keyboard navigation moves the selection and keeps the binding in sync.
	list.setFocused(true)
	list.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyDown, Action: driver.ActionPress})
	if got := list.Value(); got != "c" {
		t.Errorf("value after Down = %q, want c", got)
	}
	list.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyHome, Action: driver.ActionPress})
	if got := list.Value(); got != "a" {
		t.Errorf("value after Home = %q, want a", got)
	}
	list.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyEnd, Action: driver.ActionPress})
	if got := list.Value(); got != "c" {
		t.Errorf("value after End = %q, want c", got)
	}
	if len(changes) != 4 {
		t.Errorf("changes after navigation = %v, want four entries", changes)
	}

	// A disabled list ignores input.
	list.SetEnabled(false)
	clickList(t, list, rowCenter(0))
	list.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyHome, Action: driver.ActionPress})
	if got := list.Value(); got != "c" || len(changes) != 4 {
		t.Errorf("disabled list changed to %q with changes %v", got, changes)
	}
	list.SetEnabled(true)

	// SetValue validates against the item list and fires the handler.
	list.SetValue("missing")
	if got := list.Value(); got != "c" {
		t.Errorf("invalid SetValue changed value to %q", got)
	}
	list.SetValue("a")
	if got := list.Value(); got != "a" || value != "a" {
		t.Errorf("SetValue(a) left value %q binding %q", got, value)
	}
	list.SetValue("")
	if list.Value() != "" || value != "" {
		t.Errorf("clearing left value %q binding %q", list.Value(), value)
	}
}

func TestListVirtualization(t *testing.T) {
	face := testFace(t)
	items := make([]string, 0, 100)
	for i := 0; i < 100; i++ {
		items = append(items, "item")
	}
	value := "item"
	list := List(&value, items...)
	setTreeFace(list, face)
	list.measureStyled(Constraints{}, resolved(map[string]string{"width": "200px", "height": "120px"}))
	list.arrange(rect(0, 0, 200, 120))

	painter := &stylePainter{}
	list.drawStyled(&drawContext{face: face, painter: painter}, resolved(map[string]string{"width": "200px", "height": "120px"}))

	texts := 0
	selectionFills := 0
	sawClip, sawClear := false, false
	for _, op := range painter.ops {
		switch op.kind {
		case "text":
			texts++
		case "rect":
			if op.color == defaultTheme.inputSelection {
				selectionFills++
			}
		case "clip":
			sawClip = true
		case "clearClip":
			sawClear = true
		}
	}
	content := styleContentRect(list.bounds, listComponentStyle(list, resolved(map[string]string{"width": "200px", "height": "120px"})))
	visible := int(content.Height/listRowHeight) + 1
	if texts == 0 || texts > visible+1 {
		t.Errorf("drew %d row texts, want only the %d visible rows virtualized", texts, visible)
	}
	if !sawClip || !sawClear {
		t.Errorf("list did not clip its rows: clip=%v clear=%v ops=%+v", sawClip, sawClear, painter.ops)
	}

	// Scrolling to the end draws the last rows, not the first.
	list.consumeScroll(driver.Event{Kind: driver.EventScroll, ScrollY: -1000})
	painter = &stylePainter{}
	list.drawStyled(&drawContext{face: face, painter: painter}, resolved(map[string]string{"width": "200px", "height": "120px"}))
	lastText := ""
	for _, op := range painter.ops {
		if op.kind == "text" {
			lastText = op.text
		}
	}
	if lastText != "item" {
		t.Errorf("virtualized rows after scroll = %q, want a visible row text", lastText)
	}
}

func TestListScrollAndWheel(t *testing.T) {
	face := testFace(t)
	items := make([]string, 50)
	for i := range items {
		items[i] = fmt.Sprintf("item-%d", i)
	}
	list := List(nil, items...)
	setTreeFace(list, face)
	list.measureStyled(Constraints{}, resolved(map[string]string{"height": "120px"}))
	list.arrange(rect(0, 0, 200, 120))

	content := list.contentRect()
	maxScroll := 50*listRowHeight - content.Height
	if maxScroll <= 0 {
		t.Fatalf("test list has no scroll range: content height %v", content.Height)
	}

	if handled, _ := list.consumeScroll(driver.Event{Kind: driver.EventScroll, ScrollY: -1}); !handled {
		t.Fatal("wheel did not scroll")
	}
	if list.scrollY != scrollWheelStep {
		t.Errorf("scrollY after one wheel line = %v, want %v", list.scrollY, scrollWheelStep)
	}
	list.consumeScroll(driver.Event{Kind: driver.EventScroll, ScrollY: -1000})
	if list.scrollY != maxScroll {
		t.Errorf("scrollY at the bottom = %v, want %v", list.scrollY, maxScroll)
	}
	// At the edge the event stays unhandled so an enclosing scroll can take it.
	if handled, _ := list.consumeScroll(driver.Event{Kind: driver.EventScroll, ScrollY: -1}); handled {
		t.Error("wheel at the clamped edge was consumed")
	}

	// Keyboard movement scrolls the selected row into view.
	list.scrollY = 0
	list.setFocused(true)
	list.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyEnd, Action: driver.ActionPress})
	if list.scrollY != maxScroll {
		t.Errorf("scrollY after End = %v, want the selection scrolled to %v", list.scrollY, maxScroll)
	}
}

func TestListOptionsAndHover(t *testing.T) {
	face := testFace(t)
	value := "b"
	changes := 0
	list := List(&value, "a", "b", "b", "c").OnChange(func(string) { changes++ })
	setTreeFace(list, face)
	list.measure(Constraints{})
	list.arrange(rect(0, 0, 200, 120))

	if got := len(list.Options()); got != 3 {
		t.Errorf("deduplicated options = %d, want 3", got)
	}
	// Dropping the selected item clears the selection silently.
	list.SetOptions("a", "c")
	if list.Value() != "" || value != "" {
		t.Errorf("dropped selection left value %q binding %q", list.Value(), value)
	}
	if changes != 0 {
		t.Errorf("SetOptions fired %d change callbacks, want 0", changes)
	}
	// Keeping the selected item preserves it.
	list.SetValue("a")
	changes = 0
	list.SetOptions("a", "c")
	if list.Value() != "a" || value != "a" {
		t.Errorf("surviving selection = %q binding %q, want a", list.Value(), value)
	}

	// Hover follows the pointer and reports through the style meta.
	content := list.contentRect()
	list.handleEvent(driver.Event{Kind: driver.EventMouseMove, Position: driver.Point{
		X: content.X + 5, Y: content.Y + listRowHeight/2,
	}})
	if meta := list.styleMeta(); !meta.Hover {
		t.Errorf("hovered list meta = %+v, want Hover", meta)
	}
	if !list.clearHover() {
		t.Error("clearHover reported no change while hovered")
	}
	if meta := list.styleMeta(); meta.Hover {
		t.Errorf("cleared list meta = %+v, want no hover", meta)
	}
}

func TestListStyleBox(t *testing.T) {
	face := testFace(t)
	list := List(nil, "row")
	setTreeFace(list, face)
	list.measure(Constraints{})
	list.arrange(rect(0, 0, 200, 60))

	painter := &stylePainter{}
	list.drawStyled(&drawContext{face: face, painter: painter}, resolved(map[string]string{
		"background": "#ffffff", "border": "1px solid #000000",
	}))
	kinds := []string{}
	for _, op := range painter.ops {
		kinds = append(kinds, op.kind)
	}
	want := []string{"rect", "border", "clip", "text", "clearClip"}
	if len(kinds) != len(want) {
		t.Fatalf("list paint ops = %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Errorf("list paint op %d = %q, want %q (all: %v)", i, kinds[i], want[i], kinds)
		}
	}
	if got := painter.ops[3].color; got != defaultTheme.buttonText {
		t.Errorf("row text color = %+v, want the default dark text", got)
	}
}
