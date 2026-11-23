package ui

import (
	"strings"
	"testing"

	"github.com/zhoudm1743/meltemi/internal/driver"
	"github.com/zhoudm1743/meltemi/internal/render"
	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
)

func arrangeSelect(t *testing.T, sel *SelectWidget, extra ...Component) (*eventRouter, driver.Point) {
	t.Helper()
	column := Column(append([]Component{sel}, extra...)...)
	setTreeFace(column, testFace(t))
	laid := column.measure(Constraints{})
	column.arrange(rect(0, 0, laid.Width, laid.Height))
	router := newEventRouter(column)
	return router, center(sel.bounds)
}

// recordingPopupService is the package-internal popup seam test double: it
// records show/hide calls and runs the dismiss callback on hide, mirroring
// how the window finishes an overlay removal.
type recordingPopupService struct {
	shows   int
	roots   []component
	anchors []render.Rect
	owners  []component
	dismiss func()
	hides   int
	fail    bool
}

func (r *recordingPopupService) showPopup(root component, anchor render.Rect, owner component, dismiss func()) bool {
	if r.fail {
		return false
	}
	r.shows++
	r.roots = append(r.roots, root)
	r.anchors = append(r.anchors, anchor)
	r.owners = append(r.owners, owner)
	r.dismiss = dismiss
	return true
}

func (r *recordingPopupService) hidePopup(root component) {
	r.hides++
	if len(r.roots) != 0 && r.roots[len(r.roots)-1] == root && r.dismiss != nil {
		dismiss := r.dismiss
		r.dismiss = nil
		dismiss()
	}
}

func (r *recordingPopupService) lastRoot(t *testing.T) *selectPopupWidget {
	t.Helper()
	if len(r.roots) == 0 {
		t.Fatal("no popup was shown")
	}
	popup, ok := r.roots[len(r.roots)-1].(*selectPopupWidget)
	if !ok {
		t.Fatalf("popup root %T is not a select popup", r.roots[len(r.roots)-1])
	}
	return popup
}

func TestSelectValueBindingAndOptions(t *testing.T) {
	// A nil binding is allowed: the select keeps its own value.
	unbound := Select(nil, "Red", "Green")
	if unbound.Value() != "" {
		t.Fatal("a new select with a nil binding must start empty")
	}
	unbound.SetValue("Green")
	if unbound.Value() != "Green" {
		t.Error("SetValue(\"Green\") with a nil binding did not update the select")
	}

	// A non-nil binding seeds the initial value when it is a valid option.
	value := "Green"
	sel := Select(&value, "Red", "Green", "Blue")
	if sel.Value() != "Green" {
		t.Fatalf("binding with \"Green\" must start selected, got %q", sel.Value())
	}
	if got := sel.ID("color").Class("field"); got != sel {
		t.Error("ID/Class did not return the select itself")
	}
	if got := sel.Placeholder("Pick one"); got != sel {
		t.Error("Placeholder did not return the select itself")
	}

	// An invalid initial binding is safe: empty value, binding untouched.
	invalid := "Nope"
	rgInvalid := Select(&invalid, "Red", "Green")
	if rgInvalid.Value() != "" {
		t.Errorf("invalid binding selected %q, want none", rgInvalid.Value())
	}
	if invalid != "Nope" {
		t.Errorf("constructor rewrote the invalid binding to %q", invalid)
	}

	// Duplicate options are deduplicated with the first occurrence winning.
	dup := "B"
	selDup := Select(&dup, "A", "B", "B", "C")
	if len(selDup.options) != 3 || selDup.options[1] != "B" {
		t.Fatalf("duplicate options = %v, want first-occurrence dedupe [A B C]", selDup.options)
	}
	if selDup.Value() != "B" {
		t.Errorf("binding \"B\" over duplicates = %q, want \"B\"", selDup.Value())
	}

	// SetValue synchronizes the binding and fires OnChange only on change.
	var changes []string
	sel.OnChange(func(v string) { changes = append(changes, v) })
	sel.SetValue("Red")
	if value != "Red" || sel.Value() != "Red" {
		t.Errorf("SetValue(\"Red\"): binding = %q value = %q, want both", value, sel.Value())
	}
	sel.SetValue("Red")
	if len(changes) != 1 || changes[0] != "Red" {
		t.Errorf("repeated SetValue fired changes %v, want [Red]", changes)
	}
	sel.SetValue("Missing")
	if sel.Value() != "Red" || value != "Red" || len(changes) != 1 {
		t.Errorf("SetValue with an unknown option changed state: value=%q binding=%q changes=%v",
			sel.Value(), value, changes)
	}
	sel.SetValue("")
	if sel.Value() != "" || value != "" {
		t.Errorf("SetValue(\"\") did not clear the value: value=%q binding=%q", sel.Value(), value)
	}
	if len(changes) != 2 || changes[1] != "" {
		t.Errorf("clearing the value fired changes %v, want [Red \"\"]", changes)
	}

	// SetOptions resynchronizes without firing OnChange.
	sel.SetOptions("Green", "Blue")
	if len(changes) != 2 {
		t.Errorf("SetOptions fired OnChange: %v", changes)
	}
	if value != "" || sel.Value() != "" {
		t.Errorf("SetOptions dropped the value: value=%q binding=%q, want both empty", sel.Value(), value)
	}
	sel.SetValue("Blue")
	sel.SetOptions("Red", "Green")
	if sel.Value() != "" || value != "" {
		t.Errorf("SetOptions with new options: value=%q binding=%q, want both empty", sel.Value(), value)
	}
	sel.SetOptions("Red", "Red", "Blue")
	if len(sel.options) != 2 || sel.options[0] != "Red" || sel.options[1] != "Blue" {
		t.Errorf("duplicate options after SetOptions = %v, want [Red Blue]", sel.options)
	}

	// SetEnabled toggles input; a disabled select reports it.
	if !sel.Enabled() {
		t.Fatal("a new select must start enabled")
	}
	sel.SetEnabled(false)
	if sel.Enabled() {
		t.Error("SetEnabled(false) did not disable the select")
	}
	sel.SetEnabled(true)
	if !sel.Enabled() {
		t.Error("SetEnabled(true) did not re-enable the select")
	}

	// A nil handler makes changes quiet instead of panicking.
	quiet := Select(nil, "Red")
	quiet.SetValue("Red")
	quiet.OnChange(nil)
	quiet.SetValue("Missing")
	if quiet.Value() != "Red" {
		t.Error("nil OnChange changed the value")
	}
}

func TestSelectOpenCloseWithInjectedService(t *testing.T) {
	value := ""
	sel := Select(&value, "Red", "Green", "Blue")
	fake := &recordingPopupService{}
	sel.setPopupService(fake)
	router, inside := arrangeSelect(t, sel)

	// A click opens the popup through the injected service.
	router.Handle(leftPress(inside))
	router.Handle(leftRelease(inside))
	if !sel.popupOpen || fake.shows != 1 {
		t.Fatalf("click: popupOpen=%v shows=%d, want true/1", sel.popupOpen, fake.shows)
	}
	popup := fake.lastRoot(t)
	if popup.owner != sel {
		t.Errorf("popup owner = %p, want the select %p", popup.owner, sel)
	}
	if fake.anchors[0] != sel.bounds {
		t.Errorf("popup anchor = %+v, want the select bounds %+v", fake.anchors[0], sel.bounds)
	}
	if fake.owners[0] != sel {
		t.Errorf("popup focus owner = %p, want the select %p", fake.owners[0], sel)
	}

	// A second click closes it again through the service.
	router.Handle(leftPress(inside))
	router.Handle(leftRelease(inside))
	if sel.popupOpen || fake.hides != 1 {
		t.Fatalf("second click: popupOpen=%v hides=%d, want false/1", sel.popupOpen, fake.hides)
	}

	// Enter, Space and Down open it while it holds the focus.
	for _, key := range []driver.Key{driver.KeyEnter, driver.KeySpace, driver.KeyDown} {
		if handled, _ := router.Handle(keyEvent(key, 0)); !handled {
			t.Errorf("%v did not open the popup", key)
		}
		if !sel.popupOpen {
			t.Fatalf("%v left the popup closed", key)
		}
		router.Handle(leftPress(inside))
		router.Handle(leftRelease(inside))
		if sel.popupOpen {
			t.Fatalf("click after %v did not close the popup", key)
		}
	}
	if fake.shows != 4 || fake.hides != 4 {
		t.Errorf("popup calls = shows %d hides %d, want 4/4", fake.shows, fake.hides)
	}

	// Disabling while open closes the popup and blocks new input.
	router.Handle(leftPress(inside))
	router.Handle(leftRelease(inside))
	if !sel.popupOpen {
		t.Fatal("setup click did not open the popup")
	}
	sel.SetEnabled(false)
	if sel.popupOpen || fake.hides != 5 {
		t.Errorf("disable while open: popupOpen=%v hides=%d, want false/5", sel.popupOpen, fake.hides)
	}
	router.Handle(leftPress(inside))
	router.Handle(leftRelease(inside))
	router.Handle(keyEvent(driver.KeyEnter, 0))
	if sel.popupOpen || fake.shows != 5 {
		t.Errorf("disabled select opened the popup: popupOpen=%v shows=%d", sel.popupOpen, fake.shows)
	}
	if sel.focused || sel.hover || sel.pressed {
		t.Errorf("disabled select kept transient state: hover=%v pressed=%v focused=%v",
			sel.hover, sel.pressed, sel.focused)
	}
	sel.SetEnabled(true)

	// Empty options never open a popup.
	sel.SetOptions()
	router.Handle(leftPress(inside))
	router.Handle(leftRelease(inside))
	router.Handle(keyEvent(driver.KeyEnter, 0))
	if sel.popupOpen || fake.shows != 5 {
		t.Errorf("empty options opened a popup: popupOpen=%v shows=%d", sel.popupOpen, fake.shows)
	}

	// A failing service leaves the select closed without a panic.
	sel.SetOptions("Red", "Green")
	fake.fail = true
	router.Handle(leftPress(inside))
	router.Handle(leftRelease(inside))
	if sel.popupOpen {
		t.Error("failing service left the popup open")
	}

	// Without an injected service the select is inert but safe.
	lonely := Select(nil, "Red")
	lonelyRouter, lonelyInside := arrangeSelect(t, lonely)
	lonelyRouter.Handle(leftPress(lonelyInside))
	lonelyRouter.Handle(leftRelease(lonelyInside))
	lonelyRouter.Handle(keyEvent(driver.KeyEnter, 0))
	if lonely.popupOpen {
		t.Error("select without a popup service opened a popup")
	}
}

func TestSelectPopupKeyboardAndPointer(t *testing.T) {
	face := testFace(t)
	value := "Red"
	sel := Select(&value, "Red", "Green", "Blue")
	setTreeFace(sel, face)
	var changes []string
	sel.OnChange(func(v string) { changes = append(changes, v) })

	newArrangedPopup := func() *selectPopupWidget {
		t.Helper()
		popup := newSelectPopupWidget(sel)
		laid := popup.measure(Constraints{})
		popup.arrange(rect(0, 0, laid.Width, laid.Height))
		return popup
	}

	// The highlight starts on the selected option and wraps on arrows.
	popup := newArrangedPopup()
	if popup.highlight != 0 {
		t.Fatalf("initial highlight = %d, want 0 (the selected option)", popup.highlight)
	}
	router := newEventRouter(popup)
	router.Handle(keyEvent(driver.KeyTab, 0))
	if !popup.focused {
		t.Fatal("Tab did not focus the popup")
	}
	step := func(key driver.Key) int {
		t.Helper()
		router.Handle(keyEvent(key, 0))
		return popup.highlight
	}
	if got := step(driver.KeyDown); got != 1 {
		t.Errorf("Down = %d, want 1", got)
	}
	if got := step(driver.KeyDown); got != 2 {
		t.Errorf("Down = %d, want 2", got)
	}
	if got := step(driver.KeyDown); got != 0 {
		t.Errorf("Down at the end = %d, want wrap to 0", got)
	}
	if got := step(driver.KeyUp); got != 2 {
		t.Errorf("Up at the start = %d, want wrap to 2", got)
	}
	if got := step(driver.KeyHome); got != 0 {
		t.Errorf("Home = %d, want 0", got)
	}
	if got := step(driver.KeyEnd); got != 2 {
		t.Errorf("End = %d, want 2", got)
	}

	// Enter commits the highlighted option and requests the close.
	router.Handle(keyEvent(driver.KeyEnter, 0))
	if value != "Blue" || sel.Value() != "Blue" {
		t.Errorf("Enter commit: binding=%q value=%q, want both \"Blue\"", value, sel.Value())
	}
	if len(changes) != 1 || changes[0] != "Blue" {
		t.Errorf("changes after Enter = %v, want [Blue]", changes)
	}

	// Committing the current value again is quiet but still requests close.
	router.Handle(keyEvent(driver.KeySpace, 0))
	if len(changes) != 1 {
		t.Errorf("Space on the current value fired changes %v, want none", changes)
	}

	// Escape is not a popup key: the window routes it to overlay dismissal.
	if handled, _ := router.Handle(driver.Event{Kind: driver.EventKey, Key: driver.KeyEscape, Action: driver.ActionPress}); handled {
		t.Error("popup consumed Escape, which the window must route")
	}

	// Pointer: hover highlights, press arms, release on the same row commits.
	greenRow := func() driver.Point {
		return rowCenterPoint(t, popup, 1)
	}
	router.Handle(driver.Event{Kind: driver.EventMouseMove, Position: greenRow()})
	if popup.highlight != 1 || !popup.hover {
		t.Fatalf("hover: highlight=%d hover=%v, want 1/true", popup.highlight, popup.hover)
	}
	router.Handle(leftPress(greenRow()))
	if !popup.pressed {
		t.Fatal("press on a row did not arm the popup")
	}
	router.Handle(leftRelease(greenRow()))
	if value != "Green" || len(changes) != 2 || changes[1] != "Green" {
		t.Errorf("click commit: value=%q changes=%v, want \"Green\" and [Blue Green]", value, changes)
	}

	// A release on a different row than the press cancels the click.
	router.Handle(leftPress(rowCenterPoint(t, popup, 0)))
	router.Handle(leftRelease(rowCenterPoint(t, popup, 1)))
	if value != "Green" || len(changes) != 2 {
		t.Errorf("mismatched release changed state: value=%q changes=%v", value, changes)
	}

	// A press on empty popup space (outside every row) is ignored.
	outside := driver.Point{X: popup.bounds.X + popup.bounds.Width/2, Y: popup.bounds.Y + popup.bounds.Height + 10}
	router.Handle(leftPress(outside))
	if popup.pressed {
		t.Error("press outside the rows armed the popup")
	}
}

// rowCenterPoint returns the center of the popup row index using the popup's
// own row metrics.
func rowCenterPoint(t *testing.T, popup *selectPopupWidget, index int) driver.Point {
	t.Helper()
	content := styleContentRect(popup.bounds, selectPopupComponentStyle(popup, popup.resolved))
	y := content.Y
	for i := range popup.owner.options {
		rowHeight := selectItemHeight(popup.owner.optionBlock(i).rasterize())
		if i == index {
			return driver.Point{X: content.X + selectCheckWidth + 20, Y: y + rowHeight/2}
		}
		y += rowHeight
	}
	t.Fatalf("popup row index %d outside %d options", index, len(popup.owner.options))
	return driver.Point{}
}

func TestSelectStyleAndDrawing(t *testing.T) {
	face := testFace(t)

	// Natural size covers the longest option or the placeholder, plus the
	// arrow zone, and never shrinks below the input natural width.
	sel := Select(nil, "Red", "Green").Placeholder("Pick one")
	setTreeFace(sel, face)
	green := rasterTextSize(t, "Green")
	wantWidth := max(inputNaturalWidth, green.Width+2*inputPaddingX+selectArrowWidth+selectArrowGap)
	if got := sel.measure(Constraints{}); got != size(wantWidth, inputHeight) {
		t.Errorf("measure = %v, want %v", got, size(wantWidth, inputHeight))
	}
	long := Select(nil, "A").Placeholder("Choose a longer placeholder")
	setTreeFace(long, face)
	placeholder := rasterTextSize(t, "Choose a longer placeholder")
	longWidth := max(inputNaturalWidth, placeholder.Width+2*inputPaddingX+selectArrowWidth+selectArrowGap)
	if got := long.measure(Constraints{}); got != size(longWidth, inputHeight) {
		t.Errorf("placeholder-driven measure = %v, want %v", got, size(longWidth, inputHeight))
	}

	// Style metadata carries identity and state for CSS.
	meta := sel.styleMeta()
	if meta.Type != "Select" || meta.ID != "" || meta.Class != "" {
		t.Errorf("style meta identity = %+v, want a plain Select", meta)
	}
	if meta.Hover || meta.Focus || meta.Disabled || meta.Pressed || meta.Checked {
		t.Errorf("fresh select must have no states: %+v", meta)
	}
	sel.ID("color").Class("field")
	sel.hover, sel.focused, sel.pressed = true, true, true
	meta = sel.styleMeta()
	if meta.ID != "color" || meta.Class != "field" || !meta.Hover || !meta.Focus || !meta.Pressed {
		t.Errorf("style meta = %+v, want identity with hover/focus/pressed", meta)
	}
	sel.SetEnabled(false)
	if meta := sel.styleMeta(); !meta.Disabled {
		t.Errorf("disabled state missing from meta: %+v", meta)
	}
	sel.SetEnabled(true)

	// Exact paint stream with a value: box fill, border, value, arrow.
	bounds := rect(0, 0, wantWidth, inputHeight)
	sel.SetValue("Green")
	sel.arrange(bounds)
	painter := &stylePainter{}
	sel.drawStyled(&drawContext{face: face, painter: painter}, unresolvedStyle())
	textY := bounds.Y + (bounds.Height-green.Height)/2
	arrowSize := rasterTextSize(t, selectArrowText)
	arrowZone := render.Rect{
		X:      bounds.X + inputPaddingX + (bounds.Width - 2*inputPaddingX) - selectArrowWidth,
		Y:      bounds.Y + inputBorderWidth,
		Width:  selectArrowWidth,
		Height: bounds.Height - 2*inputBorderWidth,
	}
	arrowAt := driver.Point{
		X: arrowZone.X + (selectArrowWidth-arrowSize.Width)/2,
		Y: arrowZone.Y + (arrowZone.Height-arrowSize.Height)/2,
	}
	wantOps := []stylePaintOp{
		{kind: "rect", rect: bounds, color: defaultTheme.inputBackground},
		{kind: "border", rect: bounds, width: inputBorderWidth, color: defaultTheme.inputBorder},
		{kind: "text", at: driver.Point{X: bounds.X + inputPaddingX, Y: textY}, text: "Green", color: defaultTheme.buttonText, face: face},
		{kind: "text", at: arrowAt, text: selectArrowText, color: defaultTheme.buttonText, face: face},
	}
	if !equalPaintOps(painter.ops, wantOps) {
		t.Errorf("paint ops = %+v, want %+v", painter.ops, wantOps)
	}

	// Without a value the placeholder draws in the placeholder color.
	empty := Select(nil, "Red").Placeholder("Pick one")
	setTreeFace(empty, face)
	empty.arrange(bounds)
	emptyPainter := &stylePainter{}
	empty.drawStyled(&drawContext{face: face, painter: emptyPainter}, unresolvedStyle())
	text := emptyPainter.ops[2]
	pick := rasterTextSize(t, "Pick one")
	if text.kind != "text" || text.text != "Pick one" || text.color != defaultTheme.inputPlaceholder ||
		text.at != (driver.Point{X: bounds.X + inputPaddingX, Y: bounds.Y + (bounds.Height-pick.Height)/2}) {
		t.Errorf("placeholder op = %+v, want placeholder text and color", text)
	}

	// The open select flips its arrow.
	sel.popupOpen = true
	openPainter := &stylePainter{}
	sel.drawStyled(&drawContext{face: face, painter: openPainter}, unresolvedStyle())
	last := openPainter.ops[len(openPainter.ops)-1]
	if last.kind != "text" || last.text != selectArrowOpenText {
		t.Errorf("open arrow op = %+v, want %q", last, selectArrowOpenText)
	}
	sel.popupOpen = false

	// A focused select rings the box in the focus color.
	focused := Select(nil, "Red")
	setTreeFace(focused, face)
	focused.arrange(bounds)
	focused.focused = true
	focusedPainter := &stylePainter{}
	focused.drawStyled(&drawContext{face: face, painter: focusedPainter}, unresolvedStyle())
	if op := focusedPainter.ops[1]; op.kind != "border" || op.color != defaultTheme.focusBorder {
		t.Errorf("focused border op = %+v, want focus color", op)
	}

	// A stylesheet width/height wins over the natural size.
	sheet, err := internalstyle.Parse(strings.NewReader(
		"Select { width: 130px; height: 42px; }\nSelect:hover { background: #405060; }\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	styled := Select(nil, "Red")
	setTreeFace(styled, face)
	resolved := sheet.Resolve(styled.styleMeta(), unresolvedStyle())
	styled.setResolved(resolved)
	if got := styled.measure(Constraints{}); got != size(130, 42) {
		t.Errorf("styled measure = %v, want (130, 42)", got)
	}

	// The hover state rule resolves at the state level and replaces the base
	// declarations, so the box fill follows it while the size falls back to
	// the natural one — the same priority semantics every component has.
	hovered := Select(nil, "Red")
	setTreeFace(hovered, face)
	hovered.hover = true
	hoverResolved := sheet.Resolve(hovered.styleMeta(), unresolvedStyle())
	hovered.setResolved(hoverResolved)
	if got, want := hovered.measure(Constraints{}), (Size{Width: inputNaturalWidth, Height: inputHeight}); got != want {
		t.Errorf("hover measure = %v, want the natural size %v", got, want)
	}
	hovered.arrange(rect(0, 0, 130, 42))
	hoveredPainter := &stylePainter{}
	hovered.drawStyled(&drawContext{face: face, painter: hoveredPainter}, hoverResolved)
	hoverFill := render.Color{R: 0x40 / 255.0, G: 0x50 / 255.0, B: 0x60 / 255.0, A: 1}
	if op := hoveredPainter.ops[0]; op.kind != "rect" || op.color != hoverFill {
		t.Errorf("hover fill op = %+v, want %v", op, hoverFill)
	}

	// Disabled palette: grayed box and label.
	disabled := Select(nil, "Red")
	setTreeFace(disabled, face)
	disabled.arrange(bounds)
	disabled.SetEnabled(false)
	disabledPainter := &stylePainter{}
	disabled.drawStyled(&drawContext{face: face, painter: disabledPainter}, unresolvedStyle())
	if op := disabledPainter.ops[0]; op.kind != "rect" || op.color != defaultTheme.inputDisabledBackground {
		t.Errorf("disabled fill op = %+v, want disabled box fill", op)
	}
	label := disabledPainter.ops[2]
	if label.kind != "text" || label.color != defaultTheme.buttonTextDisabled {
		t.Errorf("disabled label op = %+v, want disabled text color", label)
	}

	// Zero-size bounds paint nothing and never panic.
	collapsed := Select(nil, "Red")
	setTreeFace(collapsed, face)
	collapsed.arrange(rect(0, 0, 0, 0))
	collapsedPainter := &stylePainter{}
	collapsed.draw(&drawContext{face: face, painter: collapsedPainter})
	if len(collapsedPainter.ops) != 0 {
		t.Errorf("zero-size select painted %d ops, want 0", len(collapsedPainter.ops))
	}
}

func TestSelectPopupDrawing(t *testing.T) {
	face := testFace(t)
	value := "Green"
	sel := Select(&value, "Red", "Green", "Blue")
	setTreeFace(sel, face)

	popup := newSelectPopupWidget(sel)
	popup.setResolved(unresolvedStyle())
	laid := popup.measure(Constraints{})
	popup.arrange(rect(0, 0, laid.Width, laid.Height))

	// The selected row carries the check and the highlighted row a hover fill.
	popup.highlight = 1
	painter := &stylePainter{}
	popup.draw(&drawContext{face: face, painter: painter})

	green := rasterTextSize(t, "Green")
	rowHeight := max(selectItemMinHeight, green.Height+2*selectItemPaddingY)
	contentX := selectPopupPadding
	contentY := selectPopupPadding
	contentWidth := laid.Width - 2*selectPopupPadding
	row := func(index int) render.Rect {
		return render.Rect{X: contentX, Y: contentY + float64(index)*rowHeight, Width: contentWidth, Height: rowHeight}
	}
	textAt := func(index int, option string) driver.Point {
		size := rasterTextSize(t, option)
		return driver.Point{X: contentX + selectCheckWidth + selectItemPaddingX,
			Y: contentY + float64(index)*rowHeight + (rowHeight-size.Height)/2}
	}
	checkAt := func(index int) driver.Point {
		check := rasterTextSize(t, selectCheckText)
		return driver.Point{X: contentX + (selectCheckWidth-check.Width)/2,
			Y: contentY + float64(index)*rowHeight + (rowHeight-check.Height)/2}
	}
	wantOps := []stylePaintOp{
		{kind: "rounded", rect: rect(0, 0, laid.Width, laid.Height), radius: selectPopupBorderRadius, color: color(1, 1, 1)},
		{kind: "border", rect: rect(0, 0, laid.Width, laid.Height), radius: selectPopupBorderRadius, width: selectPopupBorderWidth, color: defaultTheme.inputBorder},
		{kind: "text", at: textAt(0, "Red"), text: "Red", color: defaultTheme.buttonText, face: face},
		{kind: "rect", rect: row(1), color: defaultTheme.buttonBackgroundHover},
		{kind: "text", at: checkAt(1), text: selectCheckText, color: defaultTheme.buttonText, face: face},
		{kind: "text", at: textAt(1, "Green"), text: "Green", color: defaultTheme.buttonText, face: face},
		{kind: "text", at: textAt(2, "Blue"), text: "Blue", color: defaultTheme.buttonText, face: face},
	}
	if !equalPaintOps(painter.ops, wantOps) {
		t.Errorf("popup paint ops = %+v, want %+v", painter.ops, wantOps)
	}

	// Popup geometry: at least the minimum width, plus padding and border.
	maxText := max(rasterTextSize(t, "Red").Width, max(rasterTextSize(t, "Green").Width, rasterTextSize(t, "Blue").Width))
	wantWidth := max(selectPopupMinWidth, selectCheckWidth+2*selectItemPaddingX+maxText) + 2*(selectPopupPadding+selectPopupBorderWidth)
	wantHeight := 3*rowHeight + 2*(selectPopupPadding+selectPopupBorderWidth)
	if laid != size(wantWidth, wantHeight) {
		t.Errorf("popup measure = %v, want %v", laid, size(wantWidth, wantHeight))
	}

	// Rows past the arranged bounds do not receive pointer hits.
	popup.arrange(rect(0, 0, laid.Width, rowHeight+2*(selectPopupPadding+selectPopupBorderWidth)))
	if got := popup.rowAt(driver.Point{X: contentX + 1, Y: contentY + rowHeight*2}); got >= 0 {
		t.Errorf("rowAt on a clamped-away row = %d, want -1", got)
	}
}

func TestSelectPopupOverlayLifecycle(t *testing.T) {
	value := ""
	var changes []string
	sel := Select(&value, "Red", "Green", "Blue").OnChange(func(v string) { changes = append(changes, v) })
	clicks := 0
	root := Button("root").OnClick(func() { clicks++ })
	fixture := newOverlayTestFixture(t, Column(sel, root), 300, 200)
	if sel.popup == nil {
		t.Fatal("the window did not inject the popup service into the content tree")
	}

	textHeight := float64(rasterTextSize(t, "Green").Height)
	rowHeight := max(selectItemMinHeight, textHeight+2*selectItemPaddingY)
	wantPopupHeight := 3*rowHeight + 2*(selectPopupPadding+selectPopupBorderWidth)
	selBounds := sel.bounds

	// A click opens a popup below the select, as wide as the control.
	fixture.post(t, func() {
		point := center(sel.bounds)
		fixture.target.handler(leftPress(point))
		fixture.target.handler(leftRelease(point))
	})
	if !sel.popupOpen {
		t.Fatal("click did not open the popup")
	}
	if len(fixture.window.overlays) != 1 {
		t.Fatalf("overlays = %d, want 1", len(fixture.window.overlays))
	}
	layer := fixture.window.overlays[0]
	popup, ok := layer.root.(*selectPopupWidget)
	if !ok {
		t.Fatalf("popup root %T is not a select popup", layer.root)
	}
	wantBounds := rect(selBounds.X, selBounds.Y+selBounds.Height, selBounds.Width, wantPopupHeight)
	if layer.bounds != wantBounds {
		t.Errorf("popup bounds = %+v, want %+v", layer.bounds, wantBounds)
	}

	// The popup takes the keyboard focus.
	if fixture.window.router.focus != popup || !popup.focused || sel.focused {
		t.Errorf("focus after open = %v (popup focused %v, select focused %v), want the popup",
			fixture.window.router.focus, popup.focused, sel.focused)
	}

	// Arrows navigate the highlight without changing the value.
	fixture.post(t, func() { fixture.target.handler(keyEvent(driver.KeyDown, 0)) })
	if popup.highlight != 1 {
		t.Fatalf("highlight after Down = %d, want 1", popup.highlight)
	}
	if value != "" || len(changes) != 0 {
		t.Errorf("navigation changed the value: value=%q changes=%v", value, changes)
	}

	// Enter commits, closes the popup and returns focus to the select.
	fixture.post(t, func() { fixture.target.handler(keyEvent(driver.KeyEnter, 0)) })
	if value != "Green" || sel.Value() != "Green" {
		t.Errorf("commit: binding=%q value=%q, want both \"Green\"", value, sel.Value())
	}
	if len(changes) != 1 || changes[0] != "Green" {
		t.Errorf("changes = %v, want [Green]", changes)
	}
	if len(fixture.window.overlays) != 0 || sel.popupOpen {
		t.Errorf("commit left the popup open: overlays=%d popupOpen=%v", len(fixture.window.overlays), sel.popupOpen)
	}
	if fixture.window.router.focus != sel || !sel.focused {
		t.Errorf("focus after commit = %v, want the select", fixture.window.router.focus)
	}

	// Escape closes without a value change and does not cancel the window.
	cancels := 0
	fixture.window.OnCancel(func() { cancels++ })
	fixture.post(t, func() {
		point := center(sel.bounds)
		fixture.target.handler(leftPress(point))
		fixture.target.handler(leftRelease(point))
	})
	if !sel.popupOpen {
		t.Fatal("reopen click failed")
	}
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventKey, Key: driver.KeyEscape, Action: driver.ActionPress})
	})
	if len(fixture.window.overlays) != 0 || sel.popupOpen {
		t.Errorf("Escape left the popup open: overlays=%d popupOpen=%v", len(fixture.window.overlays), sel.popupOpen)
	}
	if value != "Green" || len(changes) != 1 {
		t.Errorf("Escape changed the value: value=%q changes=%v", value, changes)
	}
	if fixture.window.router.focus != sel {
		t.Errorf("focus after Escape = %v, want the select", fixture.window.router.focus)
	}
	if cancels != 0 {
		t.Errorf("Escape reached the window cancel handler: %d", cancels)
	}

	// With the popup closed, Escape falls through to the window cancel.
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventKey, Key: driver.KeyEscape, Action: driver.ActionPress})
	})
	if cancels != 1 {
		t.Errorf("window cancels after popup close = %d, want 1", cancels)
	}

	// An outside click closes without a value change and never penetrates.
	fixture.post(t, func() {
		point := center(sel.bounds)
		fixture.target.handler(leftPress(point))
		fixture.target.handler(leftRelease(point))
	})
	fixture.post(t, func() {
		outside := driver.Point{X: 290, Y: 190}
		fixture.target.handler(leftPress(outside))
		fixture.target.handler(leftRelease(outside))
	})
	if len(fixture.window.overlays) != 0 || sel.popupOpen {
		t.Errorf("outside click left the popup open: overlays=%d popupOpen=%v", len(fixture.window.overlays), sel.popupOpen)
	}
	if value != "Green" || len(changes) != 1 {
		t.Errorf("outside click changed the value: value=%q changes=%v", value, changes)
	}
	if root.pressed || clicks != 0 {
		t.Errorf("outside click penetrated: root pressed=%v clicks=%d", root.pressed, clicks)
	}
	if fixture.window.router.focus != sel {
		t.Errorf("focus after outside click = %v, want the select", fixture.window.router.focus)
	}
}

func TestSelectPopupFocusAndEventContainment(t *testing.T) {
	input := Input(nil)
	value := ""
	sel := Select(&value, "Red", "Green")
	fixture := newOverlayTestFixture(t, Column(input, sel), 300, 200)

	// Tab from the input into the select, then Enter opens the popup.
	fixture.post(t, func() { fixture.target.handler(keyEvent(driver.KeyTab, 0)) })
	if fixture.window.router.focus != input {
		t.Fatal("setup Tab did not focus the input")
	}
	fixture.post(t, func() { fixture.target.handler(keyEvent(driver.KeyTab, 0)) })
	if fixture.window.router.focus != sel {
		t.Fatal("second Tab did not focus the select")
	}
	fixture.post(t, func() { fixture.target.handler(keyEvent(driver.KeyEnter, 0)) })
	if !sel.popupOpen || len(fixture.window.overlays) != 1 {
		t.Fatalf("Enter did not open the popup: popupOpen=%v overlays=%d", sel.popupOpen, len(fixture.window.overlays))
	}
	popup := fixture.window.overlays[0].root.(*selectPopupWidget)

	// Tab keeps the focus inside the popup instead of leaking downward.
	fixture.post(t, func() { fixture.target.handler(keyEvent(driver.KeyTab, 0)) })
	if fixture.window.router.focus != popup || !popup.focused {
		t.Errorf("Tab inside popup moved focus to %v, want the popup", fixture.window.router.focus)
	}
	if input.focused {
		t.Error("the underlying input kept or regained focus")
	}

	// Text entry does not reach the underlying input while the popup is open.
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventRune, Rune: 'x'})
	})
	if got := input.Value(); got != "" {
		t.Errorf("rune reached the input while the popup was open: %q", got)
	}

	// Escape closes the popup and returns focus to the select.
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventKey, Key: driver.KeyEscape, Action: driver.ActionPress})
	})
	if len(fixture.window.overlays) != 0 || input.Value() != "" {
		t.Errorf("popup close state: overlays=%d input=%q, want 0 and empty", len(fixture.window.overlays), input.Value())
	}
	if fixture.window.router.focus != sel || input.focused {
		t.Errorf("focus after Escape = %v (input focused %v), want the select", fixture.window.router.focus, input.focused)
	}
}

func TestSelectPopupWindowTeardown(t *testing.T) {
	tests := []struct {
		name       string
		operate    func(*overlayTestFixture) error
		wantRouter bool
		wantError  bool
	}{
		{name: "Content", operate: func(f *overlayTestFixture) error {
			f.window.Content(Column(Select(nil, "A", "B")))
			return nil
		}, wantRouter: true},
		{name: "Hide", operate: func(f *overlayTestFixture) error {
			f.window.Hide()
			return nil
		}, wantRouter: true},
		{name: "CloseHide", operate: func(f *overlayTestFixture) error {
			f.window.CloseAction(CloseHide)
			return f.window.Close()
		}, wantRouter: true},
		{name: "CloseDestroy", operate: func(f *overlayTestFixture) error {
			return f.window.Close()
		}},
		{name: "destroy", operate: func(f *overlayTestFixture) error {
			return f.window.destroy(false)
		}},
		{name: "destroy MakeCurrent failure", operate: func(f *overlayTestFixture) error {
			f.target.makeErr = errOverlayTestMakeCurrent
			defer func() { f.target.makeErr = nil }()
			return f.window.destroy(false)
		}, wantRouter: true, wantError: true},
		{name: "finalize", operate: func(f *overlayTestFixture) error {
			return f.window.finalize()
		}},
		{name: "finalize MakeCurrent failure", operate: func(f *overlayTestFixture) error {
			f.target.makeErr = errOverlayTestMakeCurrent
			return f.window.finalize()
		}, wantError: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value := "Red"
			sel := Select(&value, "Red", "Green")
			fixture := newOverlayTestFixture(t, Column(sel), 220, 120)
			fixture.post(t, func() {
				point := center(sel.bounds)
				fixture.target.handler(leftPress(point))
				fixture.target.handler(leftRelease(point))
			})
			if !sel.popupOpen || len(fixture.window.overlays) != 1 {
				t.Fatalf("setup did not open the popup: popupOpen=%v overlays=%d", sel.popupOpen, len(fixture.window.overlays))
			}

			var operationErr error
			if test.wantError {
				fixture.core(t, func() { operationErr = test.operate(fixture) })
			} else {
				fixture.post(t, func() { operationErr = test.operate(fixture) })
			}
			if (operationErr != nil) != test.wantError {
				t.Errorf("lifecycle operation error = %v, wantError=%v", operationErr, test.wantError)
			}
			if len(fixture.window.overlays) != 0 {
				t.Errorf("%s left %d overlays", test.name, len(fixture.window.overlays))
			}
			if sel.popupOpen || sel.popupComponent != nil {
				t.Errorf("%s left popup state: open=%v component=%v", test.name, sel.popupOpen, sel.popupComponent)
			}
			if value != "Red" {
				t.Errorf("%s changed the value to %q", test.name, value)
			}
			if (fixture.window.router != nil) != test.wantRouter {
				t.Errorf("%s router presence = %v, want %v", test.name, fixture.window.router != nil, test.wantRouter)
			}
			if router := fixture.window.router; router != nil {
				if router.focus != nil || router.press != nil || router.hover != nil || router.composing {
					t.Errorf("%s left router interaction: focus=%v press=%v hover=%v composing=%v",
						test.name, router.focus, router.press, router.hover, router.composing)
				}
			}

			// A late Enter must not resurrect the popup.
			fixture.post(t, func() {
				fixture.target.handler(keyEvent(driver.KeyEnter, 0))
			})
			if len(fixture.window.overlays) != 0 || sel.popupOpen {
				t.Errorf("late Enter resurrected the popup: overlays=%d popupOpen=%v", len(fixture.window.overlays), sel.popupOpen)
			}
			if value != "Red" {
				t.Errorf("late Enter changed the value to %q", value)
			}
		})
	}

	t.Run("Content replacement re-injects the service", func(t *testing.T) {
		value := ""
		fresh := Select(&value, "A", "B")
		fixture := newOverlayTestFixture(t, Button("root"), 220, 120)
		fixture.post(t, func() { fixture.window.Content(Column(fresh)) })
		if fresh.popup == nil {
			t.Fatal("Content did not inject the popup service into the new tree")
		}
		fixture.post(t, func() {
			point := center(fresh.bounds)
			fixture.target.handler(leftPress(point))
			fixture.target.handler(leftRelease(point))
		})
		if !fresh.popupOpen || len(fixture.window.overlays) != 1 {
			t.Fatalf("select on the replacement content did not open: popupOpen=%v overlays=%d",
				fresh.popupOpen, len(fixture.window.overlays))
		}
	})

	t.Run("cramped viewport clamps the popup", func(t *testing.T) {
		value := ""
		sel := Select(&value, "Red", "Green", "Blue")
		fixture := newOverlayTestFixture(t, Column(sel), 120, 92)
		fixture.post(t, func() {
			point := center(sel.bounds)
			fixture.target.handler(leftPress(point))
			fixture.target.handler(leftRelease(point))
		})
		if len(fixture.window.overlays) != 1 {
			t.Fatalf("overlays = %d, want 1", len(fixture.window.overlays))
		}
		bounds := fixture.window.overlays[0].bounds
		if bounds.X < 0 || bounds.Y < 0 || bounds.Width <= 0 || bounds.Height <= 0 ||
			bounds.X+bounds.Width > 120 || bounds.Y+bounds.Height > 92 {
			t.Errorf("popup bounds %+v escape the 120x92 viewport", bounds)
		}
		if bounds.Width < sel.bounds.Width {
			t.Errorf("popup width %v below the select width %v", bounds.Width, sel.bounds.Width)
		}
	})
}

func TestSelectPopupInsideModalDismissesOnBackdropClick(t *testing.T) {
	value := ""
	sel := Select(&value, "Red", "Green", "Blue")
	underClicks := 0
	under := Button("under").OnClick(func() { underClicks++ })
	closes := 0
	m := Modal(Column(sel)).OnClose(func() { closes++ })
	fixture := newOverlayTestFixture(t, Column(under), 400, 300)

	fixture.post(t, func() {
		if err := fixture.window.ShowModal(m); err != nil {
			t.Fatalf("ShowModal: %v", err)
		}
	})
	fixture.post(t, func() {
		point := center(sel.bounds)
		fixture.target.handler(leftPress(point))
		fixture.target.handler(leftRelease(point))
	})
	if !sel.popupOpen || len(fixture.window.overlays) != 2 {
		t.Fatalf("popup inside modal: open=%v overlays=%d, want true/2", sel.popupOpen, len(fixture.window.overlays))
	}
	if parent := fixture.window.overlays[1].parent; parent != fixture.window.overlays[0] {
		t.Fatalf("select popup parent = %v, want the modal layer %v", parent, fixture.window.overlays[0])
	}

	// A backdrop press inside the modal, over the underlying root button,
	// closes the popup without dismissing the modal or clicking through.
	backdrop := driver.Point{X: 2, Y: 2}
	fixture.post(t, func() {
		fixture.target.handler(leftPress(backdrop))
		fixture.target.handler(leftRelease(backdrop))
	})
	if sel.popupOpen || len(fixture.window.overlays) != 1 {
		t.Errorf("backdrop click left the popup open: open=%v overlays=%d", sel.popupOpen, len(fixture.window.overlays))
	}
	if !m.shown() || closes != 0 {
		t.Errorf("backdrop click dismissed the modal: shown=%v closes=%d", m.shown(), closes)
	}
	if underClicks != 0 || under.pressed {
		t.Errorf("backdrop click reached the underlying root: clicks=%d pressed=%v", underClicks, under.pressed)
	}
	if value != "" {
		t.Errorf("backdrop click changed the value to %q", value)
	}

	// With the popup closed, another backdrop press still leaves the modal
	// open and never leaks into the root beneath it.
	fixture.post(t, func() {
		fixture.target.handler(leftPress(backdrop))
		fixture.target.handler(leftRelease(backdrop))
	})
	if !m.shown() || len(fixture.window.overlays) != 1 || underClicks != 0 {
		t.Errorf("second backdrop click: shown=%v overlays=%d underClicks=%d",
			m.shown(), len(fixture.window.overlays), underClicks)
	}

	// Hovering the backdrop does not dismiss the popup: only a press does,
	// exactly like a select popup outside a modal.
	fixture.post(t, func() {
		point := center(sel.bounds)
		fixture.target.handler(leftPress(point))
		fixture.target.handler(leftRelease(point))
	})
	if !sel.popupOpen {
		t.Fatal("reopen before hover check failed")
	}
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: backdrop})
	})
	if !sel.popupOpen || len(fixture.window.overlays) != 2 {
		t.Errorf("hover over the backdrop dismissed the popup: open=%v overlays=%d",
			sel.popupOpen, len(fixture.window.overlays))
	}

	// Clicking the open select itself closes it without reopening on release.
	fixture.post(t, func() {
		point := center(sel.bounds)
		fixture.target.handler(leftPress(point))
		fixture.target.handler(leftRelease(point))
	})
	if sel.popupOpen || len(fixture.window.overlays) != 1 || !m.shown() {
		t.Errorf("toggle-close inside modal: open=%v overlays=%d shown=%v",
			sel.popupOpen, len(fixture.window.overlays), m.shown())
	}

	// The select keeps working inside the modal: reopen, navigate and commit.
	fixture.post(t, func() {
		point := center(sel.bounds)
		fixture.target.handler(leftPress(point))
		fixture.target.handler(leftRelease(point))
	})
	if !sel.popupOpen {
		t.Fatal("reopen inside the modal failed")
	}
	fixture.post(t, func() { fixture.target.handler(keyEvent(driver.KeyDown, 0)) })
	fixture.post(t, func() { fixture.target.handler(keyEvent(driver.KeyEnter, 0)) })
	if value != "Green" || len(fixture.window.overlays) != 1 || !m.shown() {
		t.Errorf("commit inside modal: value=%q overlays=%d shown=%v", value, len(fixture.window.overlays), m.shown())
	}
}

func TestSelectPopupDismissedOnLogicalResize(t *testing.T) {
	value := "Red"
	sel := Select(&value, "Red", "Green", "Blue")
	fixture := newOverlayTestFixture(t, Column(sel), 300, 200)
	fixture.post(t, func() {
		point := center(sel.bounds)
		fixture.target.handler(leftPress(point))
		fixture.target.handler(leftRelease(point))
	})
	if !sel.popupOpen || len(fixture.window.overlays) != 1 {
		t.Fatalf("setup popup: open=%v overlays=%d, want true/1", sel.popupOpen, len(fixture.window.overlays))
	}
	size := driver.Size{Width: 360, Height: 260}
	fixture.post(t, func() {
		fixture.target.setLogicalSize(size)
		fixture.target.handler(driver.Event{Kind: driver.EventResize, Window: fixture.target, Size: size})
	})
	if sel.popupOpen || sel.popupComponent != nil || len(fixture.window.overlays) != 0 {
		t.Errorf("resize left the popup: open=%v component=%v overlays=%d",
			sel.popupOpen, sel.popupComponent, len(fixture.window.overlays))
	}
	if fixture.window.router.root != fixture.window.root {
		t.Errorf("resize left routing on the popup root %v", fixture.window.router.root)
	}
	if fixture.window.router.focus != component(sel) || !sel.focused {
		t.Errorf("resize focus = %v (select focused %v), want the select", fixture.window.router.focus, sel.focused)
	}
	if value != "Red" || sel.Value() != "Red" {
		t.Errorf("resize changed the value: binding=%q value=%q", value, sel.Value())
	}

	// The select reopens against the new viewport geometry.
	fixture.post(t, func() {
		point := center(sel.bounds)
		fixture.target.handler(leftPress(point))
		fixture.target.handler(leftRelease(point))
	})
	if !sel.popupOpen || len(fixture.window.overlays) != 1 {
		t.Fatalf("reopen after resize: open=%v overlays=%d", sel.popupOpen, len(fixture.window.overlays))
	}
	bounds := fixture.window.overlays[0].bounds
	if bounds.X < 0 || bounds.Y < 0 || bounds.Width <= 0 || bounds.Height <= 0 ||
		bounds.X+bounds.Width > 360 || bounds.Y+bounds.Height > 260 {
		t.Errorf("popup bounds %+v escape the 360x260 viewport", bounds)
	}
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventKey, Key: driver.KeyEscape, Action: driver.ActionPress})
	})
	if sel.popupOpen || len(fixture.window.overlays) != 0 {
		t.Errorf("Escape after resize reopen: open=%v overlays=%d", sel.popupOpen, len(fixture.window.overlays))
	}
}
