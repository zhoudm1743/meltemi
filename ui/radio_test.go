package ui

import (
	"strings"
	"testing"

	"github.com/zhoudm1743/meltemi/internal/driver"
	"github.com/zhoudm1743/meltemi/internal/render"
	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
)

func arrangeRadio(t *testing.T, rg *RadioGroupWidget, extra ...Component) (*eventRouter, driver.Point) {
	t.Helper()
	column := Column(append([]Component{rg}, extra...)...)
	setTreeFace(column, testFace(t))
	laid := column.measure(Constraints{})
	column.arrange(rect(0, 0, laid.Width, laid.Height))
	router := newEventRouter(column)
	return router, center(rg.bounds)
}

// radioRowCenter returns the center point of the option row index, computed
// from the same metrics the widget uses.
func radioRowCenter(t *testing.T, rg *RadioGroupWidget, index int) driver.Point {
	t.Helper()
	face := testFace(t)
	setTreeFace(rg, face)
	rowHeight := 0.0
	for i, option := range rg.options {
		text := rasterTextSize(t, option)
		height := max(radioIndicatorSize, text.Height)
		if i == index {
			return driver.Point{X: rg.bounds.X + radioIndicatorSize/2, Y: rg.bounds.Y + rowHeight + height/2}
		}
		rowHeight += height
	}
	t.Fatalf("radio row index %d outside %d options", index, len(rg.options))
	return driver.Point{}
}

func TestRadioGroupValueBindingAndOptions(t *testing.T) {
	// A nil binding is allowed: the group keeps its own value.
	unbound := RadioGroup(nil, "One", "Two")
	if unbound.Value() != "" {
		t.Fatal("a new radio group with a nil binding must start unselected")
	}
	unbound.SetValue("Two")
	if unbound.Value() != "Two" {
		t.Error("SetValue(\"Two\") with a nil binding did not update the group")
	}

	// A non-nil binding seeds the initial value.
	value := "Two"
	rg := RadioGroup(&value, "One", "Two", "Three")
	if rg.Value() != "Two" {
		t.Fatalf("binding with \"Two\" must start selected, got %q", rg.Value())
	}
	if got := rg.ID("pick").Class("field"); got != rg {
		t.Error("ID/Class did not return the radio group itself")
	}

	// An invalid initial binding is safe: no selection, binding untouched.
	invalid := "Nope"
	rgInvalid := RadioGroup(&invalid, "One", "Two")
	if rgInvalid.Value() != "" {
		t.Errorf("invalid binding selected %q, want none", rgInvalid.Value())
	}
	if invalid != "Nope" {
		t.Errorf("constructor rewrote the invalid binding to %q", invalid)
	}

	// Duplicate options are deduplicated with the first occurrence winning.
	dup := "B"
	rgDup := RadioGroup(&dup, "A", "B", "B", "C")
	if len(rgDup.options) != 3 || rgDup.options[1] != "B" {
		t.Fatalf("duplicate options = %v, want first-occurrence dedupe [A B C]", rgDup.options)
	}
	if rgDup.Value() != "B" {
		t.Errorf("binding \"B\" over duplicates = %q, want \"B\"", rgDup.Value())
	}

	// SetValue synchronizes the binding and fires OnChange only on change.
	var changes []string
	rg.OnChange(func(v string) { changes = append(changes, v) })
	rg.SetValue("One")
	if value != "One" || rg.Value() != "One" {
		t.Errorf("SetValue(\"One\"): binding = %q value = %q, want both", value, rg.Value())
	}
	rg.SetValue("One")
	if len(changes) != 1 || changes[0] != "One" {
		t.Errorf("repeated SetValue fired changes %v, want [One]", changes)
	}
	rg.SetValue("Missing")
	if rg.Value() != "One" || value != "One" || len(changes) != 1 {
		t.Errorf("SetValue with an unknown option changed state: value=%q binding=%q changes=%v",
			rg.Value(), value, changes)
	}
	rg.SetValue("")
	if rg.Value() != "" || value != "" {
		t.Errorf("SetValue(\"\") did not clear selection: value=%q binding=%q", rg.Value(), value)
	}
	if len(changes) != 2 || changes[1] != "" {
		t.Errorf("clearing selection fired changes %v, want [One \"\"]", changes)
	}

	// A nil handler makes changes quiet instead of panicking.
	quiet := RadioGroup(nil, "One")
	quiet.SetValue("One")
	quiet.OnChange(nil)
	quiet.SetValue("Missing")
	if quiet.Value() != "One" {
		t.Error("nil OnChange changed the value")
	}
}

func TestRadioGroupSetOptions(t *testing.T) {
	value := "Two"
	rg := RadioGroup(&value, "One", "Two", "Three")
	fired := 0
	rg.OnChange(func(string) { fired++ })

	rg.SetOptions("Two", "Four")
	if value != "Two" || rg.Value() != "Two" {
		t.Errorf("SetOptions keeping the value: binding=%q value=%q, want both \"Two\"", value, rg.Value())
	}
	if len(rg.options) != 2 || rg.options[0] != "Two" || rg.options[1] != "Four" {
		t.Errorf("options after SetOptions = %v, want [Two Four]", rg.options)
	}

	rg.SetOptions("Five", "Six")
	if rg.Value() != "" || value != "" {
		t.Errorf("SetOptions dropping the value: value=%q binding=%q, want both empty", rg.Value(), value)
	}

	rg.SetOptions("Five", "Five", "Six")
	if len(rg.options) != 2 || rg.options[0] != "Five" || rg.options[1] != "Six" {
		t.Errorf("duplicate options after SetOptions = %v, want [Five Six]", rg.options)
	}

	rg.SetOptions("Five", "Six", "Seven")
	rg.SetValue("Six")
	if rg.Value() != "Six" || value != "Six" {
		t.Errorf("SetValue after SetOptions: value=%q binding=%q, want both \"Six\"", rg.Value(), value)
	}
	if fired != 1 {
		t.Errorf("OnChange fired %d times, want 1 for the SetValue only", fired)
	}

	rg.SetOptions()
	if rg.Value() != "" || value != "" || len(rg.options) != 0 {
		t.Errorf("empty SetOptions: value=%q binding=%q options=%v, want all empty", rg.Value(), value, rg.options)
	}
	if fired != 1 {
		t.Errorf("OnChange fired %d times, want 1 (SetOptions stays quiet)", fired)
	}
}

func TestRadioGroupKeyboardNavigation(t *testing.T) {
	value := "A"
	rg := RadioGroup(&value, "A", "B", "C")
	router, inside := arrangeRadio(t, rg)
	// Press inside to take the focus, release outside so no option arms.
	outside := driver.Point{X: rg.bounds.X - 30, Y: rg.bounds.Y - 30}
	router.Handle(leftPress(inside))
	router.Handle(leftRelease(outside))
	if !rg.focused {
		t.Fatal("press did not focus the radio group")
	}
	if value != "A" {
		t.Fatalf("setup changed the selection to %q", value)
	}

	step := func(key driver.Key) string {
		t.Helper()
		router.Handle(keyEvent(key, 0))
		return rg.Value()
	}
	if got := step(driver.KeyDown); got != "B" {
		t.Errorf("Down = %q, want \"B\"", got)
	}
	if got := step(driver.KeyRight); got != "C" {
		t.Errorf("Right = %q, want \"C\"", got)
	}
	if got := step(driver.KeyDown); got != "A" {
		t.Errorf("Down at the end = %q, want wrap to \"A\"", got)
	}
	if got := step(driver.KeyUp); got != "C" {
		t.Errorf("Up at the start = %q, want wrap to \"C\"", got)
	}
	if got := step(driver.KeyLeft); got != "B" {
		t.Errorf("Left = %q, want \"B\"", got)
	}
	if got := step(driver.KeyHome); got != "A" {
		t.Errorf("Home = %q, want \"A\"", got)
	}
	if got := step(driver.KeyEnd); got != "C" {
		t.Errorf("End = %q, want \"C\"", got)
	}

	// Auto-repeat moves, key release does not.
	router.Handle(driver.Event{Kind: driver.EventKey, Key: driver.KeyDown, Action: driver.ActionRelease})
	if rg.Value() != "C" {
		t.Errorf("key release moved the selection to %q", rg.Value())
	}
	router.Handle(driver.Event{Kind: driver.EventKey, Key: driver.KeyUp, Action: driver.ActionRepeat})
	if rg.Value() != "B" {
		t.Errorf("auto-repeat Up = %q, want \"B\"", rg.Value())
	}

	// With no selection, Down picks the first option and Up the last.
	fresh := RadioGroup(nil, "A", "B")
	router2, inside2 := arrangeRadio(t, fresh)
	release2 := driver.Point{X: fresh.bounds.X - 30, Y: fresh.bounds.Y - 30}
	router2.Handle(leftPress(inside2))
	router2.Handle(leftRelease(release2))
	router2.Handle(keyEvent(driver.KeyUp, 0))
	if fresh.Value() != "B" {
		t.Errorf("Up with no selection = %q, want \"B\"", fresh.Value())
	}
	if fresh.Value() != "B" || len(fresh.Options()) != 2 {
		t.Errorf("fresh group state: value=%q options=%v", fresh.Value(), fresh.Options())
	}
	router2.Handle(keyEvent(driver.KeyHome, 0))
	if fresh.Value() != "A" {
		t.Errorf("Home = %q, want \"A\"", fresh.Value())
	}

	// Space and Enter are not radio keys: they stay unhandled.
	if handled, _ := router.Handle(keyEvent(driver.KeySpace, 0)); handled {
		t.Error("Space was consumed by the radio group")
	}
	if handled, _ := router.Handle(keyEvent(driver.KeyEnter, 0)); handled {
		t.Error("Enter was consumed by the radio group")
	}
	if rg.Value() != "B" {
		t.Errorf("Space/Enter changed the selection to %q", rg.Value())
	}

	// Tab moves the focus on; arrows no longer reach the group.
	other := ""
	rgB := RadioGroup(&other, "X")
	btn := Button("Next")
	router3, inside3 := arrangeRadio(t, rgB, btn)
	release3 := driver.Point{X: rgB.bounds.X - 30, Y: rgB.bounds.Y - 30}
	router3.Handle(leftPress(inside3))
	router3.Handle(leftRelease(release3))
	if !rgB.focused {
		t.Fatal("setup press did not focus the radio group")
	}
	router3.Handle(keyEvent(driver.KeyTab, 0))
	if rgB.focused || !btn.focused {
		t.Fatalf("focus after Tab = (%v, %v), want (false, true)", rgB.focused, btn.focused)
	}
	router3.Handle(keyEvent(driver.KeyDown, 0))
	if other != "" {
		t.Errorf("arrow reached the unfocused radio group and selected %q", other)
	}
}

func TestRadioGroupPointerSelection(t *testing.T) {
	value := ""
	var changes []string
	rg := RadioGroup(&value, "One", "Two", "Three")
	rg.OnChange(func(v string) { changes = append(changes, v) })
	router, _ := arrangeRadio(t, rg)

	// Hover follows the option rows.
	router.Handle(driver.Event{Kind: driver.EventMouseMove, Position: radioRowCenter(t, rg, 1)})
	if rg.hover != 1 {
		t.Fatalf("hover after move over row 1 = %d, want 1", rg.hover)
	}

	// A press and release inside one row selects it.
	two := radioRowCenter(t, rg, 1)
	router.Handle(leftPress(two))
	if !rg.pressed || rg.pressedRow != 1 {
		t.Fatalf("press inside row 1: pressed=%v pressedRow=%d", rg.pressed, rg.pressedRow)
	}
	router.Handle(leftRelease(two))
	if value != "Two" || rg.Value() != "Two" {
		t.Fatalf("click on row 1: binding=%q value=%q, want both \"Two\"", value, rg.Value())
	}
	if len(changes) != 1 || changes[0] != "Two" {
		t.Errorf("changes after click = %v, want [Two]", changes)
	}

	// Clicking the already-selected row is quiet.
	router.Handle(leftPress(two))
	router.Handle(leftRelease(two))
	if len(changes) != 1 {
		t.Errorf("re-clicking the selection fired changes %v, want none", changes)
	}

	// A release on a different row than the press cancels the click.
	one := radioRowCenter(t, rg, 0)
	router.Handle(leftPress(one))
	router.Handle(leftRelease(two))
	if value != "Two" || len(changes) != 1 {
		t.Errorf("mismatched release changed state: value=%q changes=%v", value, changes)
	}

	// A release outside the group cancels the press.
	router.Handle(leftPress(one))
	outside := driver.Point{X: rg.bounds.X - 30, Y: rg.bounds.Y - 30}
	router.Handle(leftRelease(outside))
	if value != "Two" || len(changes) != 1 {
		t.Errorf("outside release changed state: value=%q changes=%v", value, changes)
	}
	if rg.pressed {
		t.Error("outside release left the radio group armed")
	}

	// Disabled: pointer input is fully inert.
	rg.SetEnabled(false)
	if rg.Enabled() {
		t.Fatal("SetEnabled(false) did not disable the radio group")
	}
	router.Handle(driver.Event{Kind: driver.EventMouseMove, Position: two})
	router.Handle(leftPress(two))
	router.Handle(leftRelease(two))
	if value != "Two" || len(changes) != 1 {
		t.Errorf("disabled group reacted: value=%q changes=%v", value, changes)
	}
	if rg.hover >= 0 || rg.pressed || rg.focused {
		t.Errorf("disabled state leaked: hover=%d pressed=%v focused=%v",
			rg.hover, rg.pressed, rg.focused)
	}
	// The router clears its focus reference on the next key event.
	if handled, _ := router.Handle(keyEvent(driver.KeyDown, 0)); handled {
		t.Error("disabled radio group consumed a key")
	}
	if router.focus != nil {
		t.Errorf("router kept the disabled group focused: %v", router.focus)
	}

	// Disabling mid-press disarms it: the later release is inert.
	rg.SetEnabled(true)
	router.Handle(leftPress(two))
	rg.SetEnabled(false)
	router.Handle(leftRelease(two))
	if len(changes) != 1 || value != "Two" {
		t.Errorf("release after disable changed state: value=%q changes=%v", value, changes)
	}
}

func TestRadioGroupOnChangeReentrancy(t *testing.T) {
	// A handler that re-sets the same value must not loop or refire.
	value := "A"
	rg := RadioGroup(&value, "A", "B", "C")
	var changes []string
	rg.OnChange(func(v string) {
		changes = append(changes, v)
		rg.SetValue(v)
	})
	rg.SetValue("B")
	if len(changes) != 1 || changes[0] != "B" {
		t.Errorf("self-reentrant changes = %v, want [B]", changes)
	}

	// A handler that selects another option fires once per real change.
	value2 := "A"
	rg2 := RadioGroup(&value2, "A", "B", "C")
	var changes2 []string
	rg2.OnChange(func(v string) {
		changes2 = append(changes2, v)
		if v == "B" {
			rg2.SetValue("C")
		}
	})
	rg2.SetValue("B")
	if value2 != "C" || rg2.Value() != "C" {
		t.Errorf("reentrant switch: binding=%q value=%q, want both \"C\"", value2, rg2.Value())
	}
	if len(changes2) != 2 || changes2[0] != "B" || changes2[1] != "C" {
		t.Errorf("reentrant switch changes = %v, want [B C]", changes2)
	}
}

func TestRadioGroupStyleAndDrawing(t *testing.T) {
	face := testFace(t)

	// Natural size: indicator, gap and the widest option per row.
	rg := RadioGroup(nil, "One", "Two")
	setTreeFace(rg, face)
	one := rasterTextSize(t, "One")
	two := rasterTextSize(t, "Two")
	rowHeight := max(radioIndicatorSize, one.Height)
	wantSize := size(radioIndicatorSize+radioTextGap+max(one.Width, two.Width), 2*rowHeight)
	if got := rg.measure(Constraints{}); got != wantSize {
		t.Errorf("measure = %v, want %v", got, wantSize)
	}
	if got := RadioGroup(nil).measure(Constraints{}); got != (Size{}) {
		t.Errorf("empty radio group measure = %v, want zero", got)
	}

	// Style metadata carries identity and state for CSS.
	value := ""
	styled := RadioGroup(&value, "One", "Two").ID("pick").Class("field")
	meta := styled.styleMeta()
	if meta.Type != "RadioGroup" || meta.ID != "pick" || meta.Class != "field" {
		t.Errorf("style meta identity = %+v, want RadioGroup pick/field", meta)
	}
	if meta.Checked || meta.Hover || meta.Focus || meta.Disabled || meta.Pressed {
		t.Errorf("fresh radio group must have no states: %+v", meta)
	}
	styled.SetValue("Two")
	styled.hover, styled.focused, styled.pressed = 1, true, true
	meta = styled.styleMeta()
	if !meta.Checked || !meta.Hover || !meta.Focus || !meta.Pressed {
		t.Errorf("active states missing from meta: %+v", meta)
	}
	styled.SetEnabled(false)
	if meta := styled.styleMeta(); !meta.Disabled {
		t.Errorf("disabled state missing from meta: %+v", meta)
	}

	// Exact paint stream: ring fill, selected dot, ring border, label.
	bounds := rect(0, 0, wantSize.Width, wantSize.Height)
	ring := func(row int) render.Rect {
		return render.Rect{X: bounds.X, Y: bounds.Y + float64(row)*rowHeight + (rowHeight-radioIndicatorSize)/2,
			Width: radioIndicatorSize, Height: radioIndicatorSize}
	}
	textAt := func(row int, text Size) driver.Point {
		return driver.Point{X: bounds.X + radioIndicatorSize + radioTextGap,
			Y: bounds.Y + float64(row)*rowHeight + (rowHeight-text.Height)/2}
	}
	draw := func() []stylePaintOp {
		drawn := RadioGroup(nil, "One", "Two")
		setTreeFace(drawn, face)
		drawn.arrange(bounds)
		drawn.SetValue("One")
		painter := &stylePainter{}
		drawn.drawStyled(&drawContext{face: face, painter: painter}, unresolvedStyle())
		return painter.ops
	}
	dot := ring(0)
	dot.X += radioDotInset
	dot.Y += radioDotInset
	dot.Width = radioIndicatorSize - 2*radioDotInset
	dot.Height = radioIndicatorSize - 2*radioDotInset
	wantOps := []stylePaintOp{
		{kind: "rounded", rect: ring(0), radius: radioIndicatorSize / 2, color: defaultTheme.checkboxBackground},
		{kind: "rounded", rect: dot, radius: dot.Width / 2, color: defaultTheme.checkboxChecked},
		{kind: "border", rect: ring(0), radius: radioIndicatorSize / 2, width: radioBorderWidth, color: defaultTheme.checkboxBorder},
		{kind: "text", at: textAt(0, one), text: "One", color: defaultTheme.buttonText, face: face},
		{kind: "rounded", rect: ring(1), radius: radioIndicatorSize / 2, color: defaultTheme.checkboxBackground},
		{kind: "border", rect: ring(1), radius: radioIndicatorSize / 2, width: radioBorderWidth, color: defaultTheme.checkboxBorder},
		{kind: "text", at: textAt(1, two), text: "Two", color: defaultTheme.buttonText, face: face},
	}
	if ops := draw(); !equalPaintOps(ops, wantOps) {
		t.Errorf("paint ops = %+v, want %+v", ops, wantOps)
	}

	// The checked state drives the dot fill through the stylesheet.
	sheet, err := internalstyle.Parse(strings.NewReader(
		"RadioGroup { color: #102030; }\nRadioGroup:checked { background: #405060; }\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	styledDrawn := RadioGroup(nil, "One")
	setTreeFace(styledDrawn, face)
	styledDrawn.arrange(rect(0, 0, one.Width+radioIndicatorSize+radioTextGap, rowHeight))
	styledDrawn.SetValue("One")
	resolved := sheet.Resolve(styledDrawn.styleMeta(), unresolvedStyle())
	painter := &stylePainter{}
	styledDrawn.drawStyled(&drawContext{face: face, painter: painter}, resolved)
	if len(painter.ops) != 4 {
		t.Fatalf("styled ops = %+v, want fill, dot, border and label", painter.ops)
	}
	checkedFill := render.Color{R: 0x40 / 255.0, G: 0x50 / 255.0, B: 0x60 / 255.0, A: 1}
	if op := painter.ops[1]; op.kind != "rounded" || op.color != checkedFill {
		t.Errorf("styled dot op = %+v, want checked fill %v", op, checkedFill)
	}
	if op := painter.ops[2]; op.kind != "border" || op.color != defaultTheme.checkboxBorder {
		t.Errorf("styled ring op = %+v, want theme ring color", op)
	}
	// The base rule's color applies while unchecked: the label picks it up at
	// type priority.
	baseDrawn := RadioGroup(nil, "One")
	setTreeFace(baseDrawn, face)
	baseDrawn.arrange(rect(0, 0, one.Width+radioIndicatorSize+radioTextGap, rowHeight))
	baseResolved := sheet.Resolve(baseDrawn.styleMeta(), unresolvedStyle())
	basePainter := &stylePainter{}
	baseDrawn.drawStyled(&drawContext{face: face, painter: basePainter}, baseResolved)
	last := basePainter.ops[len(basePainter.ops)-1]
	textColor := render.Color{R: 0x10 / 255.0, G: 0x20 / 255.0, B: 0x30 / 255.0, A: 1}
	if last.kind != "text" || last.color != textColor {
		t.Errorf("base rule label op = %+v, want styled text color %v", last, textColor)
	}

	// Focused ring uses the focus color; a styled ring color wins. The group
	// has no selection here, so the ring is the second op after the fill.
	focused := RadioGroup(nil, "One")
	setTreeFace(focused, face)
	focused.arrange(rect(0, 0, one.Width+radioIndicatorSize+radioTextGap, rowHeight))
	focused.focused = true
	focusedPainter := &stylePainter{}
	focused.drawStyled(&drawContext{face: face, painter: focusedPainter}, unresolvedStyle())
	if op := focusedPainter.ops[1]; op.kind != "border" || op.color != defaultTheme.focusBorder {
		t.Errorf("focused ring op = %+v, want focus color", op)
	}

	// Disabled palette: grayed fill, dot and label.
	disabled := RadioGroup(nil, "One")
	setTreeFace(disabled, face)
	disabled.arrange(rect(0, 0, one.Width+radioIndicatorSize+radioTextGap, rowHeight))
	disabled.SetValue("One")
	disabled.SetEnabled(false)
	disabledPainter := &stylePainter{}
	disabled.drawStyled(&drawContext{face: face, painter: disabledPainter}, unresolvedStyle())
	if op := disabledPainter.ops[0]; op.kind != "rounded" || op.color != defaultTheme.checkboxBackgroundDisabled {
		t.Errorf("disabled fill op = %+v, want disabled fill", op)
	}
	if op := disabledPainter.ops[1]; op.kind != "rounded" || op.color != defaultTheme.buttonTextDisabled {
		t.Errorf("disabled dot op = %+v, want disabled dot color", op)
	}
	last = disabledPainter.ops[len(disabledPainter.ops)-1]
	if last.kind != "text" || last.color != defaultTheme.buttonTextDisabled {
		t.Errorf("disabled label op = %+v, want disabled text color", last)
	}

	// Zero-size bounds paint nothing and never panic.
	collapsed := RadioGroup(nil, "One")
	setTreeFace(collapsed, face)
	collapsed.arrange(rect(0, 0, 0, 0))
	collapsedPainter := &stylePainter{}
	collapsed.draw(&drawContext{face: face, painter: collapsedPainter})
	if len(collapsedPainter.ops) != 0 {
		t.Errorf("zero-size radio group painted %d ops, want 0", len(collapsedPainter.ops))
	}
}
