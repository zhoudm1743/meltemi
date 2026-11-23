package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/zhoudm1743/meltemi/internal/driver"
	"github.com/zhoudm1743/meltemi/internal/render"
	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
)

// arrangeTabs installs a test face, measures the tabs widget against the given
// viewport, arranges it at the origin and attaches a router — the same
// sequence a window frame performs.
func arrangeTabs(t *testing.T, tabs *TabsWidget, width, height float64) *eventRouter {
	t.Helper()
	setTreeFace(tabs, testFace(t))
	tabs.measure(Constraints{Max: size(width, height)})
	tabs.arrange(rect(0, 0, width, height))
	return newEventRouter(tabs)
}

// tabTitlePoint returns the center of one title rect in the strip, computed
// through the same geometry the draw and hit-test paths use.
func tabTitlePoint(t *testing.T, tabs *TabsWidget, index int) driver.Point {
	t.Helper()
	rects := tabs.titleRects(tabs.stripContentRect())
	if index < 0 || index >= len(rects) {
		t.Fatalf("tab title index %d out of range (have %d titles)", index, len(rects))
	}
	return center(rects[index])
}

func tabKey(key driver.Key) driver.Event {
	return driver.Event{Kind: driver.EventKey, Key: key, Action: driver.ActionPress}
}

func TestTabsDefaultsBindingAndInitialClamp(t *testing.T) {
	// nil binding, default active 0, enabled.
	tabs := Tabs(nil, Tab("One", Label("one")), Tab("Two", Label("two")))
	if tabs.Active() != 0 || !tabs.Enabled() {
		t.Fatalf("defaults: active = %v enabled = %v, want 0/true", tabs.Active(), tabs.Enabled())
	}
	if got := tabs.ID("main").Class("nav"); got != tabs {
		t.Error("ID/Class did not return the tabs widget itself")
	}

	// A binding seeds the active tab.
	seed := 1
	bound := Tabs(&seed, Tab("One", Label("one")), Tab("Two", Label("two")))
	if bound.Active() != 1 {
		t.Errorf("binding seed: active = %v, want 1", bound.Active())
	}

	// Out-of-range seeds clamp into range; an empty tab list is safe.
	for _, tc := range []struct{ seed, count, want int }{
		{5, 2, 1}, {-3, 2, 0}, {0, 0, 0}, {7, 0, 0},
	} {
		value := tc.seed
		var models []TabModel
		for i := 0; i < tc.count; i++ {
			models = append(models, Tab("t", Label("x")))
		}
		widget := Tabs(&value, models...)
		if widget.Active() != tc.want {
			t.Errorf("seed %d with %d tabs: active = %v, want %v", tc.seed, tc.count, widget.Active(), tc.want)
		}
		widget.SetActive(tc.seed) // must not panic on any tab count
		widget.SetEnabled(false)
		widget.SetEnabled(true)
	}

	// Tab with nil content acts as an empty page instead of panicking.
	empty := Tabs(nil, Tab("Empty", nil))
	setTreeFace(empty, testFace(t))
	if got := empty.measure(Constraints{}); got.Height < tabStripMinHeight {
		t.Errorf("nil-content tab measured %v, want at least the strip height", got)
	}
}

func TestTabsSetActiveBindingAndOnChange(t *testing.T) {
	active := 0
	tabs := Tabs(&active, Tab("One", Label("one")), Tab("Two", Label("two")), Tab("Three", Label("three")))

	var changes []int
	var bindingAtCallback []int
	tabs.OnChange(func(i int) {
		changes = append(changes, i)
		bindingAtCallback = append(bindingAtCallback, active)
	})

	// SetActive clamps, synchronizes the binding before the handler and only
	// fires for actual changes: clamping onto a different tab is a change,
	// clamping onto the current tab is quiet.
	tabs.SetActive(1)
	tabs.SetActive(1)
	tabs.SetActive(99) // clamps to 2, a real change
	tabs.SetActive(2)  // clamps to the current tab: quiet
	tabs.SetActive(-4) // clamps to 0, a real change
	if tabs.Active() != 0 {
		t.Errorf("active after clamped SetActive calls = %v, want 0", tabs.Active())
	}
	if active != 0 {
		t.Errorf("binding = %v, want 0", active)
	}
	if len(changes) != 3 || changes[0] != 1 || changes[1] != 2 || changes[2] != 0 {
		t.Errorf("changes = %v, want [1 2 0]", changes)
	}
	if len(bindingAtCallback) != 3 || bindingAtCallback[0] != 1 || bindingAtCallback[1] != 2 || bindingAtCallback[2] != 0 {
		t.Errorf("binding at callback = %v, want [1 2 0] (binding updated first)", bindingAtCallback)
	}

	// Reentrancy: a handler switching tabs applies the nested change and
	// terminates; the nested call sees the already-committed state.
	calls := 0
	reentrant := Tabs(nil, Tab("One", Label("one")), Tab("Two", Label("two")))
	reentrant.OnChange(func(int) {
		calls++
		if calls == 1 {
			reentrant.SetActive(0)
		}
	})
	reentrant.SetActive(1)
	if calls != 2 || reentrant.Active() != 0 {
		t.Errorf("reentrant OnChange: calls = %d active = %v, want 2/0", calls, reentrant.Active())
	}

	// A nil handler makes changes quiet instead of panicking.
	quiet := Tabs(nil, Tab("One", Label("one")), Tab("Two", Label("two")))
	quiet.OnChange(nil)
	quiet.SetActive(1)
	if quiet.Active() != 1 {
		t.Errorf("nil handler broke SetActive: active = %v, want 1", quiet.Active())
	}
}

func TestTabsPointerNavigation(t *testing.T) {
	var changes []int
	tabs := Tabs(nil,
		Tab("One", Label("one")),
		Tab("Two", Label("two")),
		Tab("Three", Label("three")),
	)
	tabs.OnChange(func(i int) { changes = append(changes, i) })
	router := arrangeTabs(t, tabs, 400, 300)

	// Clicking the second title activates it, takes focus and repaints.
	handled, redraw := router.Handle(leftPress(tabTitlePoint(t, tabs, 1)))
	if !handled || !redraw {
		t.Errorf("title press = (%v, %v), want (true, true)", handled, redraw)
	}
	handled, redraw = router.Handle(leftRelease(tabTitlePoint(t, tabs, 1)))
	if !handled || !redraw {
		t.Errorf("title release = (%v, %v), want (true, true)", handled, redraw)
	}
	if tabs.Active() != 1 {
		t.Errorf("active after click = %v, want 1", tabs.Active())
	}
	if router.focus != tabs.strip {
		t.Errorf("focus after title click = %v, want the tab strip", router.focus)
	}

	// Clicking the active title again is quiet: no second callback.
	router.Handle(leftPress(tabTitlePoint(t, tabs, 1)))
	router.Handle(leftRelease(tabTitlePoint(t, tabs, 1)))
	if len(changes) != 1 {
		t.Errorf("changes = %v, want [1] (clicking the active title stays quiet)", changes)
	}

	// Clicking empty strip space past the last title switches nothing.
	point := tabTitlePoint(t, tabs, 2)
	pastLast := driver.Point{X: tabs.strip.bounds.X + tabs.strip.bounds.Width - 1, Y: point.Y}
	router.Handle(leftPress(pastLast))
	router.Handle(leftRelease(pastLast))
	if tabs.Active() != 1 {
		t.Errorf("active after empty-strip click = %v, want 1", tabs.Active())
	}

	// Clicking the page area below the strip does not switch tabs.
	pagePoint := driver.Point{X: tabs.bounds.X + 4, Y: tabs.strip.bounds.Y + tabs.strip.bounds.Height + 4}
	router.Handle(leftPress(pagePoint))
	router.Handle(leftRelease(pagePoint))
	if tabs.Active() != 1 {
		t.Errorf("active after page-area click = %v, want 1", tabs.Active())
	}
	if len(changes) != 1 {
		t.Errorf("changes = %v, want [1]", changes)
	}
}

func TestTabsKeyboardNavigation(t *testing.T) {
	tabs := Tabs(nil,
		Tab("One", Label("one")),
		Tab("Two", Label("two")),
		Tab("Three", Label("three")),
	)
	router := arrangeTabs(t, tabs, 400, 300)

	// Keys reach nothing while the strip is unfocused.
	if handled, _ := router.Handle(tabKey(driver.KeyRight)); handled {
		t.Error("unfocused strip consumed Right")
	}

	// Focus the strip with a click on the active title, then walk it.
	router.Handle(leftPress(tabTitlePoint(t, tabs, 0)))
	router.Handle(leftRelease(tabTitlePoint(t, tabs, 0)))
	if router.focus != tabs.strip {
		t.Fatal("click did not focus the tab strip")
	}

	if handled, redraw := router.Handle(tabKey(driver.KeyRight)); !handled || !redraw {
		t.Errorf("Right = (%v, %v), want (true, true)", handled, redraw)
	}
	if tabs.Active() != 1 {
		t.Errorf("Right: active = %v, want 1", tabs.Active())
	}
	router.Handle(tabKey(driver.KeyRight))
	if tabs.Active() != 2 {
		t.Errorf("Right: active = %v, want 2", tabs.Active())
	}
	// Arrow keys wrap at both ends.
	router.Handle(tabKey(driver.KeyRight))
	if tabs.Active() != 0 {
		t.Errorf("Right at last tab = %v, want wrap to 0", tabs.Active())
	}
	router.Handle(tabKey(driver.KeyLeft))
	if tabs.Active() != 2 {
		t.Errorf("Left at first tab = %v, want wrap to 2", tabs.Active())
	}
	router.Handle(tabKey(driver.KeyHome))
	if tabs.Active() != 0 {
		t.Errorf("Home: active = %v, want 0", tabs.Active())
	}
	router.Handle(tabKey(driver.KeyEnd))
	if tabs.Active() != 2 {
		t.Errorf("End: active = %v, want 2", tabs.Active())
	}

	// Key releases and unmapped keys are ignored.
	if handled, _ := router.Handle(driver.Event{Kind: driver.EventKey, Key: driver.KeyEnd, Action: driver.ActionRelease}); handled {
		t.Error("key release was consumed")
	}
	if handled, _ := router.Handle(tabKey(driver.KeyEnter)); handled {
		t.Error("Enter on the strip must not be consumed by tab navigation")
	}
	if tabs.Active() != 2 {
		t.Errorf("active after release/unmapped keys = %v, want 2", tabs.Active())
	}
}

func TestTabsInactivePageHitAndFocusIsolation(t *testing.T) {
	input := Input(nil).ID("name")
	tabs := Tabs(nil,
		Tab("One", Column(input, Button("Go").OnClick(func() {}))),
		Tab("Two", Label("two")),
	)
	router := arrangeTabs(t, tabs, 400, 300)

	// Focus the input on page one and type into it.
	inputPoint := center(input.arrangedBounds())
	router.Handle(leftPress(inputPoint))
	router.Handle(leftRelease(inputPoint))
	if router.focus != input {
		t.Fatal("click did not focus the input")
	}
	for _, r := range "hi" {
		router.Handle(driver.Event{Kind: driver.EventRune, Rune: r})
	}
	if input.Value() != "hi" {
		t.Fatalf("input value = %q, want %q", input.Value(), "hi")
	}

	// Switch to page two: the hidden input keeps its state but drops focus.
	router.Handle(leftPress(tabTitlePoint(t, tabs, 1)))
	router.Handle(leftRelease(tabTitlePoint(t, tabs, 1)))
	if tabs.Active() != 1 {
		t.Fatal("click did not switch to page two")
	}
	if input.Value() != "hi" {
		t.Errorf("inactive page lost state: value = %q, want %q", input.Value(), "hi")
	}
	if input.isFocused() {
		t.Error("inactive page kept the keyboard focus flag")
	}

	// The inactive page neither hit-tests nor receives keys.
	if hit := router.hitTest(inputPoint); hit != nil {
		t.Errorf("hit test over the inactive page returned %v, want nil", hit)
	}
	router.Handle(driver.Event{Kind: driver.EventRune, Rune: 'x'})
	if input.Value() != "hi" {
		t.Errorf("hidden input received keys: value = %q, want %q", input.Value(), "hi")
	}

	// Tab traversal skips the hidden page entirely: the strip is the only
	// focusable component and wraps onto itself.
	router.Handle(tabKey(driver.KeyTab))
	if router.focus != tabs.strip {
		t.Errorf("focus after Tab = %v, want the strip (hidden page skipped)", router.focus)
	}
	if handled, _ := router.Handle(tabKey(driver.KeyRight)); !handled {
		t.Error("strip did not handle Right")
	}

	// Switching back restores drawing, hit testing and interaction with the
	// state preserved.
	router.Handle(leftPress(tabTitlePoint(t, tabs, 0)))
	router.Handle(leftRelease(tabTitlePoint(t, tabs, 0)))
	if hit := router.hitTest(inputPoint); hit != input {
		t.Errorf("hit test over the reactivated page = %v, want the input", hit)
	}
	router.Handle(leftPress(inputPoint))
	router.Handle(leftRelease(inputPoint))
	if router.focus != input {
		t.Errorf("focus after re-click = %v, want the input", router.focus)
	}
	router.Handle(driver.Event{Kind: driver.EventRune, Rune: '!'})
	if input.Value() != "hi!" {
		t.Errorf("input after reactivation = %q, want %q", input.Value(), "hi!")
	}
}

func TestTabsFocusedPageBecomingInactive(t *testing.T) {
	input := Input(nil)
	other := Button("Other")
	tabs := Tabs(nil,
		Tab("One", Column(input, Button("Go"))),
		Tab("Two", Column(other)),
	)
	router := arrangeTabs(t, tabs, 400, 300)

	// Focus the input on page one, then switch away programmatically — no
	// router focus change is involved, so the tabs must release the focus
	// themselves.
	inputPoint := center(input.arrangedBounds())
	router.Handle(leftPress(inputPoint))
	router.Handle(leftRelease(inputPoint))
	tabs.SetActive(1)
	if input.isFocused() {
		t.Error("switching away from the focused page kept its focus flag")
	}

	// The stale router focus must not deliver keys to the hidden input.
	router.Handle(driver.Event{Kind: driver.EventRune, Rune: 'x'})
	if input.Value() != "" {
		t.Errorf("hidden input received a rune: %q", input.Value())
	}

	// Tab re-validates and lands on a visible focusable: the strip or the
	// visible page's button, never the hidden input.
	router.Handle(tabKey(driver.KeyTab))
	switch router.focus {
	case tabs.strip, other:
	default:
		t.Errorf("focus after Tab = %v, want the strip or the visible page button", router.focus)
	}
}

func TestTabsDisabled(t *testing.T) {
	clicks := 0
	input := Input(nil)
	goButton := Button("Go").OnClick(func() { clicks++ })
	tabs := Tabs(nil,
		Tab("One", Column(goButton, input)),
		Tab("Two", Label("two")),
	)
	router := arrangeTabs(t, tabs, 400, 300)
	inputPoint := center(input.arrangedBounds())

	// Interact while enabled: the button works.
	router.Handle(leftPress(center(goButton.arrangedBounds())))
	router.Handle(leftRelease(center(goButton.arrangedBounds())))
	if clicks != 1 {
		t.Fatalf("enabled button clicks = %d, want 1", clicks)
	}

	tabs.SetEnabled(false)
	if tabs.Enabled() {
		t.Fatal("SetEnabled(false) did not disable the tabs")
	}
	if meta := tabs.styleMeta(); !meta.Disabled {
		t.Errorf("disabled state missing from meta: %+v", meta)
	}

	// The strip ignores mouse and keyboard.
	router.Handle(leftPress(tabTitlePoint(t, tabs, 1)))
	router.Handle(leftRelease(tabTitlePoint(t, tabs, 1)))
	if tabs.Active() != 0 {
		t.Errorf("disabled tabs switched: active = %v, want 0", tabs.Active())
	}
	if handled, _ := router.Handle(tabKey(driver.KeyRight)); handled {
		t.Error("disabled strip consumed Right")
	}

	// The visible page is inert too: no hit test, no focus, no keys.
	if hit := router.hitTest(inputPoint); hit != nil {
		t.Errorf("disabled tabs hit test returned %v, want nil", hit)
	}
	router.Handle(leftPress(inputPoint))
	router.Handle(leftRelease(inputPoint))
	if clicks != 1 {
		t.Errorf("disabled page button clicked: clicks = %d, want 1", clicks)
	}
	if router.focus != nil {
		t.Errorf("disabled tabs took focus: %v", router.focus)
	}

	// Re-enabling restores input.
	tabs.SetEnabled(true)
	router.Handle(leftPress(tabTitlePoint(t, tabs, 1)))
	router.Handle(leftRelease(tabTitlePoint(t, tabs, 1)))
	if tabs.Active() != 1 {
		t.Errorf("active after re-enable click = %v, want 1", tabs.Active())
	}
}

func TestTabsStyleMetaAndStylesheet(t *testing.T) {
	tabs := Tabs(nil, Tab("One", Label("one"))).ID("main").Class("nav")
	meta := tabs.styleMeta()
	if meta.Type != "Tabs" || meta.ID != "main" || meta.Class != "nav" {
		t.Errorf("style meta identity = %+v, want Tabs main/nav", meta)
	}
	if meta.Hover || meta.Focus || meta.Disabled || meta.Checked || meta.Pressed {
		t.Errorf("fresh tabs must have no states: %+v", meta)
	}
	tabs.strip.hover, tabs.strip.focused = 0, true
	meta = tabs.styleMeta()
	if !meta.Hover || !meta.Focus {
		t.Errorf("active states missing from meta: %+v", meta)
	}

	// The CSS type name parses and resolves against the meta.
	sheet, err := internalstyle.Parse(strings.NewReader(
		"Tabs { padding: 6px; background: #405060; color: #102030; }"))
	if err != nil {
		t.Fatalf("Parse Tabs rule: %v", err)
	}
	resolved := sheet.Resolve(tabs.styleMeta(), unresolvedStyle())
	if resolved.Values["background"] != "#405060" || resolved.Values["padding"] != "6px" {
		t.Errorf("resolved values = %v, want background #405060 and padding 6px", resolved.Values)
	}

	// Padding grows the measured size and the stylesheet background paints the
	// widget bounds.
	face := testFace(t)
	styled := Tabs(nil, Tab("One", Label("one")))
	setTreeFace(styled, face)
	plain := styled.measure(Constraints{})
	styled.setResolved(sheet.Resolve(styled.styleMeta(), unresolvedStyle()))
	grown := styled.measure(Constraints{})
	if grown.Width != plain.Width+12 || grown.Height != plain.Height+12 {
		t.Errorf("padding measure = %v, want %v + 12 on both axes", grown, plain)
	}
	styled.arrange(rect(0, 0, grown.Width, grown.Height))
	painter := &stylePainter{}
	styled.draw(&drawContext{face: face, painter: painter})
	styledBackground := render.Color{R: 0x40 / 255.0, G: 0x50 / 255.0, B: 0x60 / 255.0, A: 1}
	if len(painter.ops) == 0 || painter.ops[0].kind != "rect" || painter.ops[0].color != styledBackground {
		t.Errorf("first op = %s, want the stylesheet background rect", firstOp(painter.ops))
	}
}

func TestTabsDrawActivePageOnly(t *testing.T) {
	face := testFace(t)
	tabs := Tabs(nil,
		Tab("One", Label("hello")),
		Tab("Two", Label("hidden")),
	)
	setTreeFace(tabs, face)
	measured := tabs.measure(Constraints{})
	tabs.arrange(rect(0, 0, measured.Width, measured.Height))

	painter := &stylePainter{}
	tabs.draw(&drawContext{face: face, painter: painter})

	// The strip background and both titles paint; the active page paints; the
	// inactive page does not.
	var texts []string
	for _, op := range painter.ops {
		if op.kind == "text" {
			texts = append(texts, op.text)
		}
	}
	if len(texts) != 3 || texts[0] != "One" || texts[1] != "Two" || texts[2] != "hello" {
		t.Errorf("drawn texts = %v, want [One Two hello] (inactive page not drawn)", texts)
	}
	strip := tabs.strip.bounds
	foundStripBackground := false
	for _, op := range painter.ops {
		if op.kind == "rect" && op.rect == strip && op.color == defaultTheme.tabStripBackground {
			foundStripBackground = true
		}
	}
	if !foundStripBackground {
		t.Error("strip background rect missing")
	}

	// After switching, the other page draws and the first one stops.
	tabs.SetActive(1)
	tabs.measure(Constraints{})
	tabs.arrange(rect(0, 0, measured.Width, measured.Height))
	painter = &stylePainter{}
	tabs.draw(&drawContext{face: face, painter: painter})
	texts = nil
	for _, op := range painter.ops {
		if op.kind == "text" {
			texts = append(texts, op.text)
		}
	}
	if len(texts) != 3 || texts[2] != "hidden" {
		t.Errorf("drawn texts after switch = %v, want [One Two hidden]", texts)
	}

	// Zero-size bounds paint nothing and never panic.
	collapsed := Tabs(nil, Tab("One", Label("one")))
	setTreeFace(collapsed, face)
	collapsed.arrange(rect(0, 0, 0, 0))
	painter = &stylePainter{}
	collapsed.draw(&drawContext{face: face, painter: painter})
	if len(painter.ops) != 0 {
		t.Errorf("zero-size tabs painted %d ops, want 0: %+v", len(painter.ops), painter.ops)
	}
}

func TestTabsMeasureArrangeAndNestedLayouts(t *testing.T) {
	face := testFace(t)

	// Natural size: the strip plus the active page, the widest of the two on
	// the horizontal axis.
	tabs := Tabs(nil,
		Tab("One", Label("hello")),
		Tab("Two", Column(Label("a"), Button("wider-button")).Gap(4)),
	)
	setTreeFace(tabs, face)
	measured := tabs.measure(Constraints{})
	title := tabs.titles[0].rasterize()
	stripHeight := max(tabStripMinHeight, float64(title.Height)+2*tabTitlePaddingY)
	if measured.Height != stripHeight+float64(title.Height) {
		t.Errorf("natural height = %v, want strip %v + label height", measured.Height, stripHeight)
	}
	if measured.Width < 2*tabTitlePaddingX+float64(title.Width) {
		t.Errorf("natural width = %v, want at least the strip titles", measured.Width)
	}

	// The measured size clamps to the constraints like any other component.
	if got := tabs.measure(Constraints{Max: size(50, 40)}); got != size(50, 40) {
		t.Errorf("clamped measure = %v, want (50, 40)", got)
	}

	// Arrangement: the strip takes the top band, the active page fills the
	// rest. The inactive page is never arranged; after the switch it fills
	// the page band below the strip.
	tabs.measure(Constraints{Max: size(400, 300)})
	tabs.arrange(rect(0, 0, 400, 300))
	if tabs.strip.bounds != rect(0, 0, 400, stripHeight) {
		t.Errorf("strip bounds = %v, want (0,0,400,%v)", tabs.strip.bounds, stripHeight)
	}
	pageTwo := tabs.tabs[1].content.(*ColumnLayout)
	if pageTwo.arrangedBounds() != (render.Rect{}) {
		t.Errorf("inactive page arranged to %v, want zero bounds", pageTwo.arrangedBounds())
	}
	tabs.SetActive(1)
	tabs.measure(Constraints{Max: size(400, 300)})
	tabs.arrange(rect(0, 0, 400, 300))
	wantPage := rect(0, stripHeight, 400, 300-stripHeight)
	if got := pageTwo.arrangedBounds(); got != wantPage {
		t.Errorf("active page bounds = %v, want %v", got, wantPage)
	}
	button := pageTwo.children[1]
	buttonBounds := button.(boundsReporter).arrangedBounds()
	if buttonBounds.Y < stripHeight {
		t.Errorf("nested button arranged at y %v, want below the strip %v", buttonBounds.Y, stripHeight)
	}

	// The nested button only receives pointer input while its page is active.
	clicks := 0
	nested := Button("Nested").OnClick(func() { clicks++ })
	nestedTabs := Tabs(nil,
		Tab("One", Column(Label("page-one"))),
		Tab("Two", Column(nested)),
	)
	nestedRouter := arrangeTabs(t, nestedTabs, 300, 200)
	nestedPoint := driver.Point{X: 150, Y: nestedTabs.strip.bounds.Height + 20}
	nestedRouter.Handle(leftPress(nestedPoint))
	nestedRouter.Handle(leftRelease(nestedPoint))
	if clicks != 0 {
		t.Errorf("inactive nested button clicked: clicks = %d, want 0", clicks)
	}
	nestedRouter.Handle(leftPress(tabTitlePoint(t, nestedTabs, 1)))
	nestedRouter.Handle(leftRelease(tabTitlePoint(t, nestedTabs, 1)))
	nestedTabs.measure(Constraints{Max: size(300, 200)})
	nestedTabs.arrange(rect(0, 0, 300, 200))
	if got := nested.arrangedBounds(); got.Y < nestedTabs.strip.bounds.Height {
		t.Errorf("nested button bounds = %v, want below the strip", got)
	}
	nestedRouter.Handle(leftPress(nestedPoint))
	nestedRouter.Handle(leftRelease(nestedPoint))
	if clicks != 1 {
		t.Errorf("active nested button clicks = %d, want 1", clicks)
	}
}

func firstOp(ops []stylePaintOp) string {
	if len(ops) == 0 {
		return "<none>"
	}
	return fmt.Sprintf("%+v", ops[0])
}

func TestTabsPopupServiceReachesLaterPages(t *testing.T) {
	later := Select(nil, "alpha", "beta")
	tabs := Tabs(nil,
		Tab("One", Label("one")),
		Tab("Two", later),
	)
	router := arrangeTabs(t, tabs, 400, 300)
	fake := &recordingPopupService{}
	setTreePopupService(tabs, fake)

	// Switch to page two and lay it out, then open the select with a click.
	router.Handle(leftPress(tabTitlePoint(t, tabs, 1)))
	router.Handle(leftRelease(tabTitlePoint(t, tabs, 1)))
	tabs.measure(Constraints{Max: size(400, 300)})
	tabs.arrange(rect(0, 0, 400, 300))
	selectPoint := center(later.arrangedBounds())
	router.Handle(leftPress(selectPoint))
	router.Handle(leftRelease(selectPoint))
	if fake.shows != 1 || !later.popupOpen {
		t.Errorf("select on a later page: popup shows = %d open = %v, want 1/true", fake.shows, later.popupOpen)
	}

	// The service also reaches a TextArea/Input composition focus handler on a
	// later page, so the window can enable the IME when that input focuses.
	laterInput := Input(nil)
	handlerTabs := Tabs(nil,
		Tab("One", Label("one")),
		Tab("Two", laterInput),
	)
	handlerRouter := arrangeTabs(t, handlerTabs, 400, 300)
	var focusEvents []bool
	setTreeCompositionFocusHandler(handlerTabs, func(focused bool) { focusEvents = append(focusEvents, focused) })
	handlerRouter.Handle(leftPress(tabTitlePoint(t, handlerTabs, 1)))
	handlerRouter.Handle(leftRelease(tabTitlePoint(t, handlerTabs, 1)))
	handlerTabs.measure(Constraints{Max: size(400, 300)})
	handlerTabs.arrange(rect(0, 0, 400, 300))
	inputPoint := center(laterInput.arrangedBounds())
	handlerRouter.Handle(leftPress(inputPoint))
	handlerRouter.Handle(leftRelease(inputPoint))
	if len(focusEvents) != 1 || !focusEvents[0] {
		t.Errorf("composition focus handler on a later page = %v, want [true]", focusEvents)
	}
}

func TestTabsReleaseOnlyOnPressedTitle(t *testing.T) {
	var changes []int
	tabs := Tabs(nil,
		Tab("One", Label("one")),
		Tab("Two", Label("two")),
		Tab("Three", Label("three")),
	)
	tabs.OnChange(func(i int) { changes = append(changes, i) })
	router := arrangeTabs(t, tabs, 400, 300)

	// A release on a different title cancels instead of switching.
	router.Handle(leftPress(tabTitlePoint(t, tabs, 1)))
	router.Handle(leftRelease(tabTitlePoint(t, tabs, 2)))
	if tabs.Active() != 0 || len(changes) != 0 {
		t.Errorf("mismatched release: active = %v changes = %v, want 0/[]", tabs.Active(), changes)
	}
	if tabs.strip.pressed {
		t.Error("mismatched release left the press armed")
	}

	// A release outside the strip entirely cancels too.
	router.Handle(leftPress(tabTitlePoint(t, tabs, 1)))
	outside := driver.Point{X: tabs.bounds.X + tabs.bounds.Width - 1, Y: tabs.bounds.Height - 1}
	router.Handle(leftRelease(outside))
	if tabs.Active() != 0 || len(changes) != 0 {
		t.Errorf("outside release: active = %v changes = %v, want 0/[]", tabs.Active(), changes)
	}

	// A synthetic release — what the router sends when the root is replaced —
	// lands outside the pressed title and must not activate it.
	router.Handle(leftPress(tabTitlePoint(t, tabs, 2)))
	replacement := Column(Label("replacement"))
	replacement.measure(Constraints{})
	replacement.arrange(rect(0, 0, 100, 100))
	router.activateRoot(replacement)
	if tabs.Active() != 0 || len(changes) != 0 {
		t.Errorf("teardown release: active = %v changes = %v, want 0/[]", tabs.Active(), changes)
	}
	if tabs.strip.pressed || tabs.strip.pressedTab >= 0 {
		t.Error("teardown release left the press armed")
	}

	// A matching release on the armed title still switches.
	router.activateRoot(tabs)
	tabs.measure(Constraints{Max: size(400, 300)})
	tabs.arrange(rect(0, 0, 400, 300))
	router.Handle(leftPress(tabTitlePoint(t, tabs, 1)))
	router.Handle(leftRelease(tabTitlePoint(t, tabs, 1)))
	if tabs.Active() != 1 || len(changes) != 1 || changes[0] != 1 {
		t.Errorf("matching release: active = %v changes = %v, want 1/[1]", tabs.Active(), changes)
	}
}

func TestTabsStripFocusRing(t *testing.T) {
	face := testFace(t)
	tabs := Tabs(nil, Tab("One", Label("one")))
	setTreeFace(tabs, face)
	measured := tabs.measure(Constraints{})
	tabs.arrange(rect(0, 0, measured.Width, measured.Height))

	focusOps := func(focused, enabled bool) []stylePaintOp {
		tabs.strip.focused = focused
		tabs.SetEnabled(enabled)
		painter := &stylePainter{}
		tabs.strip.draw(&drawContext{face: face, painter: painter})
		var ops []stylePaintOp
		for _, op := range painter.ops {
			if op.color == defaultTheme.focusBorder {
				ops = append(ops, op)
			}
		}
		return ops
	}

	if ops := focusOps(false, true); len(ops) != 0 {
		t.Errorf("unfocused strip drew %d focus ops, want 0: %+v", len(ops), ops)
	}
	ops := focusOps(true, true)
	want := focusStrips(tabs.strip.bounds, focusBorderWidth)
	if len(ops) != len(want) {
		t.Fatalf("focused strip drew %d focus ops, want %d: %+v", len(ops), len(want), ops)
	}
	for i := range want {
		if ops[i].kind != "rect" || ops[i].rect != want[i] {
			t.Errorf("focus op %d = %+v, want rect at %v", i, ops[i], want[i])
		}
	}
	if ops := focusOps(true, false); len(ops) != 0 {
		t.Errorf("disabled strip drew %d focus ops, want 0: %+v", len(ops), ops)
	}
}

func TestTabsSwitchClearsComposition(t *testing.T) {
	input := Input(nil)
	tabs := Tabs(nil,
		Tab("One", Column(input)),
		Tab("Two", Label("two")),
	)
	router := arrangeTabs(t, tabs, 400, 300)

	// Focus the input and start a composition, the state the IME events set.
	inputPoint := center(input.arrangedBounds())
	router.Handle(leftPress(inputPoint))
	router.Handle(leftRelease(inputPoint))
	input.setComposition("ni", 1, true)
	if _, _, _, _, active := input.composedDisplay(); !active {
		t.Fatal("setup: composition not active")
	}

	// A programmatic switch mid-composition clears the outgoing page's
	// preedit: the hidden input must not keep drawing or resurrecting it.
	tabs.SetActive(1)
	if input.composition.active {
		t.Error("hidden input kept an active preedit after the switch")
	}

	// Reactivating and refocusing the input must not resurrect the old
	// preedit, and a late composition update while hidden must not stick.
	router.Handle(driver.Event{Kind: driver.EventCompositionUpdate})
	tabs.SetActive(0)
	tabs.measure(Constraints{Max: size(400, 300)})
	tabs.arrange(rect(0, 0, 400, 300))
	router.Handle(leftPress(inputPoint))
	router.Handle(leftRelease(inputPoint))
	if input.composition.active {
		t.Error("refocused input resurrected the old preedit")
	}
	if _, _, _, _, active := input.composedDisplay(); active {
		t.Error("composed display still splices a preedit after reactivation")
	}
}

func TestTabsSwitchDeactivatesOutgoingPageResources(t *testing.T) {
	value := "Red"
	input := Input(nil)
	sel := Select(&value, "Red", "Green")
	target := Button("tip")
	tt := Tooltip(target, "hint")
	tabs := Tabs(nil,
		Tab("A", Column(input, sel, tt)),
		Tab("B", Column(Button("other"))),
	)
	fixture := newOverlayTestFixture(t, tabs, 420, 320)

	// Focus the page input through the strip and give it state.
	fixture.post(t, func() { fixture.target.handler(keyEvent(driver.KeyTab, 0)) })
	fixture.post(t, func() { fixture.target.handler(keyEvent(driver.KeyTab, 0)) })
	if fixture.window.router.focus != input {
		t.Fatalf("setup Tab focus = %v, want the page input", fixture.window.router.focus)
	}
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventRune, Rune: 'h'})
		fixture.target.handler(driver.Event{Kind: driver.EventRune, Rune: 'i'})
	})

	// Show the page tooltip through the real hover timer.
	var inside driver.Point
	fixture.post(t, func() { inside = center(tt.bounds) })
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: inside})
	})
	waitForTooltip(t, fixture, tt)
	if len(fixture.window.overlays) != 1 {
		t.Fatalf("overlays after tooltip = %d, want 1", len(fixture.window.overlays))
	}

	// Focus the select and open its popup: both page-owned overlays are live.
	fixture.post(t, func() { fixture.target.handler(keyEvent(driver.KeyTab, 0)) })
	if fixture.window.router.focus != sel {
		t.Fatalf("second Tab focus = %v, want the select", fixture.window.router.focus)
	}
	fixture.post(t, func() { fixture.target.handler(keyEvent(driver.KeyEnter, 0)) })
	if !sel.popupOpen || len(fixture.window.overlays) != 2 {
		t.Fatalf("select popup: open=%v overlays=%d, want true/2", sel.popupOpen, len(fixture.window.overlays))
	}

	// Switching away must release the page-owned popup, tooltip and focus.
	fixture.post(t, func() { tabs.SetActive(1) })
	if len(fixture.window.overlays) != 0 {
		t.Errorf("inactive page left %d overlays", len(fixture.window.overlays))
	}
	if sel.popupOpen || sel.popupComponent != nil {
		t.Errorf("inactive page kept the select popup: open=%v component=%v", sel.popupOpen, sel.popupComponent)
	}
	if tt.shown || tt.hover || tt.timer != nil {
		t.Errorf("inactive page kept the tooltip: shown=%v hover=%v pendingTimer=%v", tt.shown, tt.hover, tt.timer != nil)
	}
	if input.isFocused() || sel.isFocused() {
		t.Error("inactive page kept a focus flag")
	}
	if fixture.window.router.focus != nil {
		t.Errorf("inactive page kept router focus %v", fixture.window.router.focus)
	}
	if input.Value() != "hi" || sel.Value() != "Red" {
		t.Errorf("inactive page lost state: input=%q select=%q", input.Value(), sel.Value())
	}
	if len(fixture.window.tooltips) != 1 || tt.service == nil {
		t.Errorf("switching away permanently unregistered the tooltip: registered=%d service=%v",
			len(fixture.window.tooltips), tt.service)
	}

	// No stale timer may resurrect the popup at its old geometry.
	time.Sleep(600 * time.Millisecond)
	if len(fixture.window.overlays) != 0 {
		t.Fatalf("a stale timer resurrected %d overlays", len(fixture.window.overlays))
	}

	// Returning restores hover observation and the popup service.
	fixture.post(t, func() { tabs.SetActive(0) })
	var far driver.Point
	fixture.post(t, func() {
		far = driver.Point{X: 419, Y: 319}
		inside = center(tt.bounds)
	})
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: far})
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: inside})
	})
	waitForTooltip(t, fixture, tt)
	if len(fixture.window.overlays) != 1 {
		t.Errorf("tooltip did not come back after reactivation: overlays=%d", len(fixture.window.overlays))
	}

	fixture.post(t, func() {
		point := center(sel.bounds)
		fixture.target.handler(leftPress(point))
		fixture.target.handler(leftRelease(point))
	})
	if !sel.popupOpen {
		t.Fatal("select popup did not reopen after reactivation")
	}
	fixture.post(t, func() { fixture.target.handler(keyEvent(driver.KeyDown, 0)) })
	fixture.post(t, func() { fixture.target.handler(keyEvent(driver.KeyEnter, 0)) })
	if value != "Green" || sel.Value() != "Green" {
		t.Errorf("select after reactivation = %q/%q, want Green", value, sel.Value())
	}
	if input.Value() != "hi" {
		t.Errorf("input state after reactivation = %q, want %q", input.Value(), "hi")
	}
}

func TestTabsDisableReleasesActivePageResources(t *testing.T) {
	value := "Red"
	sel := Select(&value, "Red", "Green")
	tt := Tooltip(Button("tip"), "hint")
	tabs := Tabs(nil, Tab("A", Column(sel, tt)), Tab("B", Label("b")))
	fixture := newOverlayTestFixture(t, tabs, 360, 240)

	fixture.post(t, func() {
		point := center(sel.bounds)
		fixture.target.handler(leftPress(point))
		fixture.target.handler(leftRelease(point))
	})
	var inside driver.Point
	fixture.post(t, func() { inside = center(tt.bounds) })
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: inside})
	})
	waitForTooltip(t, fixture, tt)
	if !sel.popupOpen || len(fixture.window.overlays) != 2 {
		t.Fatalf("setup: open=%v overlays=%d, want true/2", sel.popupOpen, len(fixture.window.overlays))
	}

	fixture.post(t, func() { tabs.SetEnabled(false) })
	if len(fixture.window.overlays) != 0 {
		t.Errorf("disabled tabs left %d overlays", len(fixture.window.overlays))
	}
	if sel.popupOpen || tt.shown || tt.hover {
		t.Errorf("disabled tabs kept page resources: popup=%v tooltip=%v/%v", sel.popupOpen, tt.shown, tt.hover)
	}
	if len(fixture.window.tooltips) != 1 || tt.service == nil {
		t.Errorf("disabling unregistered the tooltip: registered=%d service=%v",
			len(fixture.window.tooltips), tt.service)
	}
	if sel.Value() != "Red" {
		t.Errorf("disabling changed the value to %q", sel.Value())
	}

	// Re-enabling restores the page: the select opens again.
	fixture.post(t, func() { tabs.SetEnabled(true) })
	fixture.post(t, func() {
		point := center(sel.bounds)
		fixture.target.handler(leftPress(point))
		fixture.target.handler(leftRelease(point))
	})
	if !sel.popupOpen {
		t.Error("select did not reopen after re-enabling the tabs")
	}
}
