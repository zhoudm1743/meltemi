package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/zhoudm1743/meltemi/internal/driver"
	"github.com/zhoudm1743/meltemi/internal/render"
	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
)

// fakeTooltipService is the package-internal tooltip seam test double: it
// records passive overlay show/hide calls and captures delayed callbacks so
// tests can fire them manually, mirroring how the window timer posts them
// back to the UI thread.
type fakeTooltipService struct {
	shows        int
	roots        []component
	anchors      []render.Rect
	dismiss      func()
	hides        int
	delayFns     []func()
	stops        int
	registered   int
	unregistered int
	// hidden marks the observed tooltip as outside the routed tree, the
	// state a hidden page or a dialog behind a modal produces.
	hidden bool
}

func (f *fakeTooltipService) showTooltip(root component, anchor render.Rect, dismiss func()) bool {
	f.shows++
	f.roots = append(f.roots, root)
	f.anchors = append(f.anchors, anchor)
	f.dismiss = dismiss
	return true
}

func (f *fakeTooltipService) hideTooltip(root component) {
	f.hides++
	if len(f.roots) != 0 && f.roots[len(f.roots)-1] == root && f.dismiss != nil {
		dismiss := f.dismiss
		f.dismiss = nil
		dismiss()
	}
}

func (f *fakeTooltipService) afterTooltipDelay(d time.Duration, fn func()) (cancel func()) {
	f.delayFns = append(f.delayFns, fn)
	return func() { f.stops++ }
}

func (f *fakeTooltipService) registerTooltip(*TooltipWidget) { f.registered++ }

func (f *fakeTooltipService) unregisterTooltip(*TooltipWidget) { f.unregistered++ }

func (f *fakeTooltipService) tooltipVisible(*TooltipWidget) bool { return !f.hidden }

func arrangeTooltip(t *testing.T, tt *TooltipWidget, extra ...Component) (*eventRouter, driver.Point) {
	t.Helper()
	column := Column(append([]Component{tt}, extra...)...)
	setTreeFace(column, testFace(t))
	laid := column.measure(Constraints{})
	column.arrange(rect(0, 0, laid.Width, laid.Height))
	router := newEventRouter(column)
	return router, center(tt.bounds)
}

func newFakedTooltip(content Component, text string) (*TooltipWidget, *fakeTooltipService) {
	tt := Tooltip(content, text)
	fake := &fakeTooltipService{}
	tt.setTooltipService(fake)
	return tt, fake
}

func TestTooltipHoverDelayShowsPopup(t *testing.T) {
	tt, fake := newFakedTooltip(Button("go"), "hint")
	_, inside := arrangeTooltip(t, tt)

	tt.tooltipCursorAt(inside)
	if tt.hover != true {
		t.Fatal("cursor over the target did not mark the tooltip hovered")
	}
	if len(fake.delayFns) != 1 {
		t.Fatalf("delay callbacks = %d, want 1 scheduled reveal", len(fake.delayFns))
	}
	if tt.shown {
		t.Fatal("tooltip showed before the hover delay elapsed")
	}

	// The timer delivers on the UI thread; the delayed callback shows it.
	fake.delayFns[0]()
	if !tt.shown || fake.shows != 1 {
		t.Fatalf("delayed show: shown=%v shows=%d, want true/1", tt.shown, fake.shows)
	}
	popup, ok := fake.roots[0].(*tooltipPopupWidget)
	if !ok {
		t.Fatalf("popup root %T is not a tooltip popup", fake.roots[0])
	}
	if popup.owner != tt || popup.block.text != "hint" {
		t.Errorf("popup owner/text = %p/%q, want the tooltip and %q", popup.owner, popup.block.text, "hint")
	}
	if fake.anchors[0] != tt.bounds {
		t.Errorf("popup anchor = %+v, want the tooltip bounds %+v", fake.anchors[0], tt.bounds)
	}

	// A duplicate delayed callback must not show a second popup.
	fake.delayFns[0]()
	if fake.shows != 1 {
		t.Errorf("duplicate delayed callback showed %d popups, want 1", fake.shows)
	}

	// Hiding through the service runs the dismiss callback, clearing state.
	fake.hideTooltip(popup)
	if tt.shown || tt.popup != nil {
		t.Errorf("dismiss left tooltip state: shown=%v popup=%v", tt.shown, tt.popup)
	}
}

func TestTooltipHoverTargetsWithoutPointerLeaves(t *testing.T) {
	// A label has no pointer target at all; hover tracking still works
	// because the window observer, not the target tree, reports the cursor.
	tt, fake := newFakedTooltip(Label("static"), "tip")
	_, inside := arrangeTooltip(t, tt)
	tt.tooltipCursorAt(inside)
	if len(fake.delayFns) != 1 {
		t.Fatalf("hover over a label target scheduled %d callbacks, want 1", len(fake.delayFns))
	}
}

func TestTooltipLeaveCancelsPendingAndShown(t *testing.T) {
	tt, fake := newFakedTooltip(Button("go"), "hint")
	_, inside := arrangeTooltip(t, tt)
	outside := driver.Point{X: tt.bounds.X + tt.bounds.Width + 50, Y: tt.bounds.Y}

	// Leaving before the delay fires cancels the pending reveal.
	tt.tooltipCursorAt(inside)
	tt.tooltipCursorAt(outside)
	if tt.hover {
		t.Fatal("leave did not clear the hover state")
	}
	if fake.stops != 1 {
		t.Errorf("timer stops = %d, want 1 for the cancelled pending reveal", fake.stops)
	}
	fake.delayFns[0]()
	if tt.shown || fake.shows != 0 {
		t.Errorf("stale delay callback showed the tooltip: shown=%v shows=%d", tt.shown, fake.shows)
	}

	// Leaving while shown hides the popup.
	tt.tooltipCursorAt(inside)
	fake.delayFns[1]()
	if !tt.shown {
		t.Fatal("setup: tooltip did not show")
	}
	tt.tooltipCursorAt(outside)
	if tt.shown || fake.hides != 1 {
		t.Errorf("leave while shown: shown=%v hides=%d, want false/1", tt.shown, fake.hides)
	}
}

func TestTooltipCancellationTriggers(t *testing.T) {
	// Each trigger cancels a pending reveal.
	for _, trigger := range []struct {
		name string
		fire func(*TooltipWidget)
	}{
		{"press", func(tt *TooltipWidget) { tt.tooltipPressBegan() }},
		{"disable", func(tt *TooltipWidget) { tt.SetEnabled(false) }},
		{"hide", func(tt *TooltipWidget) { tt.Hide() }},
		{"content replacement", func(tt *TooltipWidget) { tt.Content("new text") }},
	} {
		t.Run("pending/"+trigger.name, func(t *testing.T) {
			tt, fake := newFakedTooltip(Button("go"), "hint")
			_, inside := arrangeTooltip(t, tt)
			tt.tooltipCursorAt(inside)
			trigger.fire(tt)
			fake.delayFns[0]()
			if tt.shown || fake.shows != 0 {
				t.Errorf("%s did not cancel the pending reveal: shown=%v shows=%d", trigger.name, tt.shown, fake.shows)
			}
		})
	}

	// ... and hides a visible popup.
	for _, trigger := range []struct {
		name string
		fire func(*TooltipWidget)
	}{
		{"press", func(tt *TooltipWidget) { tt.tooltipPressBegan() }},
		{"disable", func(tt *TooltipWidget) { tt.SetEnabled(false) }},
		{"hide", func(tt *TooltipWidget) { tt.Hide() }},
		{"content replacement", func(tt *TooltipWidget) { tt.Content("new text") }},
	} {
		t.Run("shown/"+trigger.name, func(t *testing.T) {
			tt, fake := newFakedTooltip(Button("go"), "hint")
			_, inside := arrangeTooltip(t, tt)
			tt.tooltipCursorAt(inside)
			fake.delayFns[0]()
			if !tt.shown {
				t.Fatal("setup: tooltip did not show")
			}
			trigger.fire(tt)
			if tt.shown || fake.hides != 1 {
				t.Errorf("%s did not hide the popup: shown=%v hides=%d", trigger.name, tt.shown, fake.hides)
			}
		})
	}

	// A disabled tooltip neither arms nor shows.
	tt, fake := newFakedTooltip(Button("go"), "hint")
	_, inside := arrangeTooltip(t, tt)
	tt.SetEnabled(false)
	tt.tooltipCursorAt(inside)
	if len(fake.delayFns) != 0 {
		t.Errorf("disabled tooltip scheduled %d callbacks, want 0", len(fake.delayFns))
	}
	tt.SetEnabled(true)
	tt.tooltipCursorAt(inside)
	if len(fake.delayFns) != 1 {
		t.Errorf("re-enabled tooltip scheduled %d callbacks, want 1", len(fake.delayFns))
	}
}

func TestTooltipGenerationGuards(t *testing.T) {
	tt, fake := newFakedTooltip(Button("go"), "hint")
	_, inside := arrangeTooltip(t, tt)
	outside := driver.Point{X: tt.bounds.X + tt.bounds.Width + 50, Y: tt.bounds.Y}

	// Re-entering before the delay bumps the generation: the stale callback
	// must not resurrect the tooltip.
	tt.tooltipCursorAt(inside)
	tt.tooltipCursorAt(outside)
	tt.tooltipCursorAt(inside)
	if len(fake.delayFns) != 2 {
		t.Fatalf("delay callbacks = %d, want 2 (stale + fresh)", len(fake.delayFns))
	}
	fake.delayFns[0]()
	if tt.shown || fake.shows != 0 {
		t.Errorf("stale generation callback showed the tooltip: shown=%v shows=%d", tt.shown, fake.shows)
	}
	fake.delayFns[1]()
	if !tt.shown || fake.shows != 1 {
		t.Errorf("fresh generation callback did not show: shown=%v shows=%d", tt.shown, fake.shows)
	}

	// A full reset (window teardown) invalidates even a fresh callback.
	tt2, fake2 := newFakedTooltip(Button("go"), "hint")
	_, inside2 := arrangeTooltip(t, tt2)
	tt2.tooltipCursorAt(inside2)
	tt2.tooltipReset()
	fake2.delayFns[0]()
	if tt2.shown || tt2.hover || fake2.shows != 0 {
		t.Errorf("late timer after teardown resurrected the tooltip: shown=%v hover=%v shows=%d",
			tt2.shown, tt2.hover, fake2.shows)
	}
}

func TestTooltipMultipleHovers(t *testing.T) {
	ttA, fakeA := newFakedTooltip(Button("a"), "tip a")
	ttB, fakeB := newFakedTooltip(Button("b"), "tip b")
	column := Column(ttA, ttB)
	setTreeFace(column, testFace(t))
	laid := column.measure(Constraints{})
	column.arrange(rect(0, 0, laid.Width, laid.Height))

	// Hovering the first target arms it; moving straight to the second
	// target cancels the first and arms the second. The window observer
	// notifies every registered tooltip of each position, which the calls
	// below mirror.
	insideA, insideB := center(ttA.bounds), center(ttB.bounds)
	ttA.tooltipCursorAt(insideA)
	ttB.tooltipCursorAt(insideA)
	ttA.tooltipCursorAt(insideB)
	ttB.tooltipCursorAt(insideB)
	if len(fakeA.delayFns) != 1 || len(fakeB.delayFns) != 1 {
		t.Fatalf("delays = a:%d b:%d, want 1/1", len(fakeA.delayFns), len(fakeB.delayFns))
	}
	if ttA.hover || fakeA.stops != 1 {
		t.Errorf("hovering B did not cancel A: a.hover=%v a.stops=%d", ttA.hover, fakeA.stops)
	}
	fakeA.delayFns[0]()
	if ttA.shown || fakeA.shows != 0 {
		t.Errorf("stale A callback showed: shown=%v shows=%d", ttA.shown, fakeA.shows)
	}
	fakeB.delayFns[0]()
	if !ttB.shown || fakeB.shows != 1 {
		t.Errorf("B callback did not show: shown=%v shows=%d", ttB.shown, fakeB.shows)
	}
}

// tooltipRecordingLeaf is a pointer-target leaf that logs every event it
// receives, so tests can prove the tooltip wrapper never steals or
// duplicates target events.
type tooltipRecordingLeaf struct {
	bounds  render.Rect
	events  []driver.Event
	focused bool
}

func (l *tooltipRecordingLeaf) measure(Constraints) Size { return size(10, 10) }
func (l *tooltipRecordingLeaf) arrange(b render.Rect)    { l.bounds = b }
func (l *tooltipRecordingLeaf) draw(*drawContext)        {}
func (l *tooltipRecordingLeaf) handleEvent(e driver.Event) (bool, bool) {
	l.events = append(l.events, e)
	return true, false
}
func (l *tooltipRecordingLeaf) walk(visit func(component))  { visit(l) }
func (l *tooltipRecordingLeaf) isUIComponent()              {}
func (l *tooltipRecordingLeaf) arrangedBounds() render.Rect { return l.bounds }
func (l *tooltipRecordingLeaf) acceptsPointer() bool        { return true }
func (l *tooltipRecordingLeaf) focusable() bool             { return true }
func (l *tooltipRecordingLeaf) isFocused() bool             { return l.focused }
func (l *tooltipRecordingLeaf) setFocused(f bool)           { l.focused = f }

func TestTooltipTargetEventsPreserved(t *testing.T) {
	childClicks := 0
	child := Button("child").OnClick(func() { childClicks++ })
	tt := Tooltip(Column(Label("caption"), child), "tip")
	router, inside := arrangeTooltip(t, tt)

	// Hit testing passes straight through the wrapper to the real leaf, so
	// clicks and focus reach the target's children.
	hit := hitTestComponent(router.root, inside)
	if hit != component(child) {
		t.Fatalf("hit = %v, want the wrapped child button", hit)
	}
	router.Handle(leftPress(inside))
	router.Handle(leftRelease(inside))
	if childClicks != 1 || !child.focused {
		t.Errorf("child click/focus = %d/%v, want 1/true", childClicks, child.focused)
	}
	router.Handle(leftPress(inside))
	router.Handle(leftRelease(inside))
	if childClicks != 2 {
		t.Errorf("child clicks = %d, want 2 — the wrapper must not duplicate events", childClicks)
	}

	// A recording leaf proves the observer tracks hover without touching
	// the target tree at all, and that clicks and focus pass through the
	// wrapper to the leaf.
	leaf := &tooltipRecordingLeaf{}
	ttLeaf := Tooltip(leaf, "tip")
	routerLeaf, leafInside := arrangeTooltip(t, ttLeaf)
	if hit := hitTestComponent(routerLeaf.root, leafInside); hit != component(leaf) {
		t.Fatalf("leaf hit = %v, want the wrapped leaf", hit)
	}
	routerLeaf.Handle(leftPress(leafInside))
	routerLeaf.Handle(leftRelease(leafInside))
	if !leaf.focused {
		t.Fatal("press through the wrapper did not focus the leaf")
	}
	routerLeaf.Handle(driver.Event{Kind: driver.EventMouseMove, Position: leafInside})
	if len(leaf.events) != 3 {
		t.Fatalf("leaf saw %d events, want press, release and move", len(leaf.events))
	}
	ttLeaf.tooltipCursorAt(leafInside)
	if len(leaf.events) != 3 {
		t.Errorf("hover tracking touched the target tree: leaf saw %d events", len(leaf.events))
	}
}

func TestTooltipPopupMeasureDrawAndStyle(t *testing.T) {
	face := testFace(t)
	tt := Tooltip(Button("go"), "hello")
	setTreeFace(tt, face)

	popup := &tooltipPopupWidget{owner: tt, block: textBlock{text: "hello", face: face}}
	laid := popup.measure(Constraints{})
	textSize := rasterTextSize(t, "hello")
	wantWidth := textSize.Width + 2*(tooltipPaddingX+tooltipBorderWidth)
	wantHeight := textSize.Height + 2*(tooltipPaddingY+tooltipBorderWidth)
	if laid != size(wantWidth, wantHeight) {
		t.Errorf("popup measure = %v, want %v", laid, size(wantWidth, wantHeight))
	}
	if meta := popup.styleMeta(); meta.Type != "Tooltip" || meta.Class != "popup" {
		t.Errorf("popup style meta = %+v, want Type Tooltip Class popup", meta)
	}

	popup.arrange(rect(0, 0, laid.Width, laid.Height))
	painter := &stylePainter{}
	popup.draw(&drawContext{face: face, painter: painter})
	if len(painter.ops) != 3 {
		t.Fatalf("popup paint ops = %+v, want box, border and text", painter.ops)
	}
	if painter.ops[0].kind != "rounded" || painter.ops[0].rect != rect(0, 0, laid.Width, laid.Height) {
		t.Errorf("popup box op = %+v, want the rounded frame", painter.ops[0])
	}
	if painter.ops[1].kind != "border" {
		t.Errorf("popup border op = %+v", painter.ops[1])
	}
	if text := painter.ops[2]; text.kind != "text" || text.text != "hello" {
		t.Errorf("popup text op = %+v, want the tooltip text", text)
	}

	// A stylesheet width wins over the natural size.
	sheet, err := internalstyle.Parse(strings.NewReader(".popup { width: 150px; }\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	popup.setResolved(sheet.Resolve(popup.styleMeta(), unresolvedStyle()))
	if got := popup.measure(Constraints{}); got.Width != 150 {
		t.Errorf("styled popup width = %v, want 150", got.Width)
	}

	// Zero bounds paint nothing and never panic.
	popup.arrange(rect(0, 0, 0, 0))
	zeroPainter := &stylePainter{}
	popup.draw(&drawContext{face: face, painter: zeroPainter})
	if len(zeroPainter.ops) != 0 {
		t.Errorf("zero-size popup painted %d ops, want 0", len(zeroPainter.ops))
	}

	// The popup is neither focusable nor a pointer target: it can never
	// swallow input from the window that shows it.
	popup.arrange(rect(0, 0, laid.Width, laid.Height))
	if _, ok := any(popup).(focusableComponent); ok {
		t.Error("tooltip popup must not be focusable")
	}
	if hit := hitTestComponent(popup, center(popup.bounds)); hit != nil {
		t.Errorf("tooltip popup hit-tested to %v, want nil for a noninteractive overlay", hit)
	}
}

func TestTooltipStyleAndMetadata(t *testing.T) {
	tt := Tooltip(Button("go"), "hint")
	if got := tt.ID("save-tip").Class("hint"); got != tt {
		t.Error("ID/Class did not return the tooltip itself")
	}
	meta := tt.styleMeta()
	if meta.Type != "Tooltip" || meta.ID != "save-tip" || meta.Class != "hint" {
		t.Errorf("style meta = %+v, want Type Tooltip with identity", meta)
	}
	if meta.Hover || meta.Focus || meta.Disabled || meta.Pressed || meta.Checked {
		t.Errorf("a fresh tooltip must have no states: %+v", meta)
	}
	tt.SetEnabled(false)
	if meta := tt.styleMeta(); !meta.Disabled {
		t.Errorf("disabled state missing from meta: %+v", meta)
	}
	tt.SetEnabled(true)

	// The wrapper measures exactly its target and exposes it to the walks.
	target := Button("go")
	wrapped := Tooltip(target, "hint")
	if got, want := wrapped.measure(Constraints{}), target.measure(Constraints{}); got != want {
		t.Errorf("tooltip wrapper measure = %v, want the target size %v", got, want)
	}
	if children := wrapped.childComponents(); len(children) != 1 || children[0] != component(target) {
		t.Errorf("tooltip children = %v, want the single target", children)
	}
}

// readTooltipState reads the tooltip transient state on the UI thread, so
// the test goroutine never races the timer-driven delayed reveal.
func readTooltipState(t *testing.T, fixture *overlayTestFixture, tt *TooltipWidget) (shown, hover bool) {
	t.Helper()
	fixture.post(t, func() { shown, hover = tt.shown, tt.hover })
	return shown, hover
}

func waitForTooltip(t *testing.T, fixture *overlayTestFixture, tt *TooltipWidget) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if shown, _ := readTooltipState(t, fixture, tt); shown {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("tooltip did not show before the deadline")
}

func TestTooltipWindowIntegration(t *testing.T) {
	clicks := 0
	button := Button("go").OnClick(func() { clicks++ })
	tt := Tooltip(button, "hint")
	fixture := newOverlayTestFixture(t, Column(tt), 220, 120)
	if tt.service == nil {
		t.Fatal("the window did not inject the tooltip service")
	}
	if len(fixture.window.tooltips) != 1 {
		t.Fatalf("registered tooltips = %d, want 1", len(fixture.window.tooltips))
	}
	inside := center(tt.bounds)
	far := driver.Point{X: 219, Y: 119}
	shown := func() bool {
		shown, _ := readTooltipState(t, fixture, tt)
		return shown
	}

	// Hover arms the delayed reveal through the real window timer.
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: inside})
	})
	if _, hover := readTooltipState(t, fixture, tt); !hover {
		t.Fatal("move over the target did not arm the tooltip")
	}
	waitForTooltip(t, fixture, tt)
	if len(fixture.window.overlays) != 1 {
		t.Fatalf("overlays = %d, want 1 tooltip popup", len(fixture.window.overlays))
	}
	layer := fixture.window.overlays[0]
	popup, ok := layer.root.(*tooltipPopupWidget)
	if !ok {
		t.Fatalf("overlay root %T is not a tooltip popup", layer.root)
	}
	if popup.owner != tt {
		t.Errorf("popup owner = %p, want the tooltip %p", popup.owner, tt)
	}
	if layer.bounds.Y < tt.bounds.Y+tt.bounds.Height {
		t.Errorf("popup bounds %+v do not sit below the target %+v", layer.bounds, tt.bounds)
	}

	// Moving away hides the tooltip again.
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: far})
	})
	if shown() || len(fixture.window.overlays) != 0 {
		t.Errorf("leave left the tooltip open: shown=%v overlays=%d", shown(), len(fixture.window.overlays))
	}

	// A press cancels the pending reveal and still reaches the target.
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: inside})
		fixture.target.handler(leftPress(inside))
		fixture.target.handler(leftRelease(inside))
	})
	time.Sleep(600 * time.Millisecond)
	if shown() || len(fixture.window.overlays) != 0 {
		t.Errorf("press did not cancel the pending reveal: shown=%v overlays=%d", shown(), len(fixture.window.overlays))
	}
	if clicks != 1 || !button.focused {
		t.Errorf("press did not reach the target: clicks=%d focused=%v", clicks, button.focused)
	}

	// A press while shown hides the popup before routing, so the press
	// itself still reaches the target underneath — the tooltip never eats
	// the click that dismisses it.
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: inside})
	})
	waitForTooltip(t, fixture, tt)
	fixture.post(t, func() {
		fixture.target.handler(leftPress(inside))
		fixture.target.handler(leftRelease(inside))
	})
	if shown() || len(fixture.window.overlays) != 0 {
		t.Errorf("press while shown left the tooltip open: shown=%v overlays=%d", shown(), len(fixture.window.overlays))
	}
	if clicks != 2 {
		t.Errorf("clicks after the dismissing press = %d, want 2", clicks)
	}
	fixture.post(t, func() {
		fixture.target.handler(leftPress(inside))
		fixture.target.handler(leftRelease(inside))
	})
	if clicks != 3 {
		t.Errorf("clicks after tooltip dismissal = %d, want 3", clicks)
	}

	// Content replacement and explicit Hide cancel a visible popup.
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: inside})
	})
	waitForTooltip(t, fixture, tt)
	fixture.post(t, func() { tt.Content("changed") })
	if shown() || len(fixture.window.overlays) != 0 {
		t.Errorf("Content replacement left the popup open: shown=%v overlays=%d", shown(), len(fixture.window.overlays))
	}
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: inside})
	})
	waitForTooltip(t, fixture, tt)
	fixture.post(t, func() { tt.Hide() })
	if shown() || len(fixture.window.overlays) != 0 {
		t.Errorf("Hide left the popup open: shown=%v overlays=%d", shown(), len(fixture.window.overlays))
	}

	// The cursor leaving the window cancels as well.
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: inside})
	})
	waitForTooltip(t, fixture, tt)
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventCursorLeave})
	})
	if shown() || len(fixture.window.overlays) != 0 {
		t.Errorf("cursor leave left the popup open: shown=%v overlays=%d", shown(), len(fixture.window.overlays))
	}
}

func TestTooltipKeepsInputFocus(t *testing.T) {
	input := Input(nil)
	tt := Tooltip(Button("go"), "hint")
	fixture := newOverlayTestFixture(t, Column(input, tt), 260, 140)
	inside := center(tt.bounds)
	far := driver.Point{X: 259, Y: 139}

	// Focus the input and type into it.
	fixture.post(t, func() { fixture.target.handler(keyEvent(driver.KeyTab, 0)) })
	fixture.post(t, func() { fixture.target.handler(driver.Event{Kind: driver.EventRune, Rune: 'a'}) })
	if got := input.Value(); got != "a" {
		t.Fatalf("setup typing = %q, want %q", got, "a")
	}

	// While the tooltip is visible the input keeps the focus and runes.
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: inside})
	})
	waitForTooltip(t, fixture, tt)
	fixture.post(t, func() { fixture.target.handler(driver.Event{Kind: driver.EventRune, Rune: 'b'}) })
	if got := input.Value(); got != "ab" {
		t.Errorf("input value with tooltip visible = %q, want %q", got, "ab")
	}
	if fixture.window.router.focus != component(input) || !input.focused {
		t.Errorf("focus with tooltip visible = %v (input focused %v), want the input",
			fixture.window.router.focus, input.focused)
	}

	// Hiding the tooltip must not touch the focus either.
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: far})
	})
	fixture.post(t, func() { fixture.target.handler(driver.Event{Kind: driver.EventRune, Rune: 'c'}) })
	if got := input.Value(); got != "abc" {
		t.Errorf("input value after tooltip hide = %q, want %q", got, "abc")
	}
	if fixture.window.router.focus != component(input) || !input.focused {
		t.Errorf("focus after tooltip hide = %v, want the input", fixture.window.router.focus)
	}
}

func TestTooltipDoesNotStealButtonFocus(t *testing.T) {
	clicks := 0
	button := Button("go").OnClick(func() { clicks++ })
	tt := Tooltip(button, "hint")
	fixture := newOverlayTestFixture(t, Column(tt), 220, 120)
	inside := center(tt.bounds)

	// A real click focuses the button.
	fixture.post(t, func() {
		fixture.target.handler(leftPress(inside))
		fixture.target.handler(leftRelease(inside))
	})
	if fixture.window.router.focus != component(button) || !button.focused {
		t.Fatalf("setup click focus = %v, want the button", fixture.window.router.focus)
	}

	// The tooltip shows without touching the focus, and Enter keeps
	// activating the button while the tooltip is visible.
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: inside})
	})
	waitForTooltip(t, fixture, tt)
	if fixture.window.router.focus != component(button) || !button.focused {
		t.Fatalf("tooltip show stole the focus: %v (button focused %v)", fixture.window.router.focus, button.focused)
	}
	fixture.post(t, func() { fixture.target.handler(keyEvent(driver.KeyEnter, 0)) })
	if clicks != 2 {
		t.Errorf("Enter with tooltip visible: clicks = %d, want 2", clicks)
	}
	if len(fixture.window.overlays) != 1 {
		t.Errorf("Enter with tooltip visible: overlays = %d, want the tooltip still open", len(fixture.window.overlays))
	}

	// Escape dismisses the tooltip instead of reaching the window, and the
	// button still holds the focus afterwards.
	cancels := 0
	fixture.window.OnCancel(func() { cancels++ })
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventKey, Key: driver.KeyEscape, Action: driver.ActionPress})
	})
	if len(fixture.window.overlays) != 0 {
		t.Errorf("Escape left %d overlays, want the tooltip dismissed", len(fixture.window.overlays))
	}
	if cancels != 0 {
		t.Errorf("Escape reached the window cancel with only a tooltip open: %d", cancels)
	}
	if fixture.window.router.focus != component(button) || !button.focused {
		t.Errorf("focus after tooltip Escape = %v, want the button", fixture.window.router.focus)
	}
	fixture.post(t, func() { fixture.target.handler(keyEvent(driver.KeyEnter, 0)) })
	if clicks != 3 {
		t.Errorf("clicks after tooltip dismiss = %d, want 3", clicks)
	}
}

func TestTooltipIsPassiveOverModal(t *testing.T) {
	modalInput := Input(nil)
	tt := Tooltip(Button("mb"), "tip")
	m := Modal(Column(modalInput, tt))
	fixture := newOverlayTestFixture(t, Button("root"), 300, 200)
	fixture.post(t, func() {
		if err := fixture.window.ShowModal(m); err != nil {
			t.Errorf("ShowModal: %v", err)
		}
	})
	if fixture.window.router.focus != component(modalInput) || !modalInput.focused {
		t.Fatalf("setup focus = %v, want the modal input", fixture.window.router.focus)
	}

	// A tooltip inside the modal content shows, but the modal input keeps
	// the focus and keeps receiving runes.
	inside := center(tt.bounds)
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: inside})
	})
	waitForTooltip(t, fixture, tt)
	fixture.post(t, func() { fixture.target.handler(driver.Event{Kind: driver.EventRune, Rune: 'x'}) })
	if got := modalInput.Value(); got != "x" {
		t.Errorf("modal input with tooltip visible = %q, want %q", got, "x")
	}
	if fixture.window.router.focus != component(modalInput) || !modalInput.focused {
		t.Errorf("tooltip show moved the modal focus to %v", fixture.window.router.focus)
	}
	if !m.shown() || len(fixture.window.overlays) != 2 {
		t.Fatalf("stack with tooltip over modal: modal.shown=%v overlays=%d, want true/2", m.shown(), len(fixture.window.overlays))
	}

	// Escape dismisses the tooltip first; the modal stays open and focused.
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventKey, Key: driver.KeyEscape, Action: driver.ActionPress})
	})
	if len(fixture.window.overlays) != 1 || fixture.window.overlays[0].root != component(m) {
		t.Fatalf("Escape dismissed the wrong layer: overlays = %v, want the modal only", fixture.window.overlays)
	}
	if !m.shown() {
		t.Error("Escape closed the modal underneath the tooltip")
	}
	fixture.post(t, func() { fixture.target.handler(driver.Event{Kind: driver.EventRune, Rune: 'y'}) })
	if got := modalInput.Value(); got != "xy" {
		t.Errorf("modal input after tooltip Escape = %q, want %q", got, "xy")
	}

	// The next Escape reaches the modal itself.
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventKey, Key: driver.KeyEscape, Action: driver.ActionPress})
	})
	if m.shown() || len(fixture.window.overlays) != 0 {
		t.Errorf("modal close state: shown=%v overlays=%d, want false/0", m.shown(), len(fixture.window.overlays))
	}
}

func TestTooltipDisabledTarget(t *testing.T) {
	button := Button("go")
	tt, fake := newFakedTooltip(button, "hint")
	_, inside := arrangeTooltip(t, tt)

	// A disabled target suppresses the tooltip through the target's own
	// style metadata.
	button.SetEnabled(false)
	tt.tooltipCursorAt(inside)
	if len(fake.delayFns) != 0 {
		t.Errorf("disabled target scheduled %d reveals, want 0", len(fake.delayFns))
	}
	if tt.hover {
		t.Error("disabled target marked the tooltip hovered")
	}

	// Re-enabling the target arms the reveal again.
	button.SetEnabled(true)
	tt.tooltipCursorAt(inside)
	if len(fake.delayFns) != 1 {
		t.Errorf("re-enabled target scheduled %d reveals, want 1", len(fake.delayFns))
	}
	fake.delayFns[0]()
	if !tt.shown {
		t.Error("re-enabled target did not show the tooltip")
	}

	// Disabling the target while the popup is open is left to the normal
	// leave/press cancellation paths; the hover suppression itself is what
	// this test pins.
}

func TestTooltipBelowModalRemovesOnlyTooltip(t *testing.T) {
	rootClicks := 0
	root := Button("root").OnClick(func() { rootClicks++ })
	mbClicks := 0
	mb := Button("mb").OnClick(func() { mbClicks++ })
	tt := Tooltip(Button("tb"), "tip")
	fixture := newOverlayTestFixture(t, Column(tt, root), 300, 200)

	// The tooltip opens on the underlying content, then a modal stacks
	// above it: [tooltip, modal].
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: center(tt.bounds)})
	})
	waitForTooltip(t, fixture, tt)
	fixture.post(t, func() {
		if err := fixture.window.ShowModal(Modal(Column(mb))); err != nil {
			t.Errorf("ShowModal: %v", err)
		}
	})
	if len(fixture.window.overlays) != 2 {
		t.Fatalf("setup overlays = %d, want [tooltip, modal]", len(fixture.window.overlays))
	}

	// A press cancels the tooltip: only the passive layer may go — the
	// modal must survive intact and receive the press.
	fixture.post(t, func() {
		point := center(mb.bounds)
		fixture.target.handler(leftPress(point))
		fixture.target.handler(leftRelease(point))
	})
	if shown, _ := readTooltipState(t, fixture, tt); shown || len(fixture.window.overlays) != 1 {
		t.Fatalf("tooltip removal took the modal too: shown=%v overlays=%d", shown, len(fixture.window.overlays))
	}
	if mbClicks != 1 {
		t.Errorf("modal button clicks = %d, want 1", mbClicks)
	}
	if rootClicks != 0 {
		t.Errorf("press penetrated to the underlying root: clicks = %d", rootClicks)
	}
}

func TestTooltipAboveModalRemovesOnlyTooltip(t *testing.T) {
	mbClicks := 0
	mb := Button("mb").OnClick(func() { mbClicks++ })
	tt := Tooltip(mb, "tip")
	m := Modal(Column(tt))
	fixture := newOverlayTestFixture(t, Button("root"), 300, 200)
	fixture.post(t, func() {
		if err := fixture.window.ShowModal(m); err != nil {
			t.Errorf("ShowModal: %v", err)
		}
	})
	inside := center(tt.bounds)

	// The tooltip opens above the modal: [modal, tooltip].
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: inside})
	})
	waitForTooltip(t, fixture, tt)
	if len(fixture.window.overlays) != 2 || !m.shown() {
		t.Fatalf("setup: overlays = %d modal.shown = %v, want 2/true", len(fixture.window.overlays), m.shown())
	}

	// Leaving cancels only the tooltip; the modal stays open and focused.
	far := driver.Point{X: 299, Y: 199}
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: far})
	})
	if shown, _ := readTooltipState(t, fixture, tt); shown || len(fixture.window.overlays) != 1 || !m.shown() {
		t.Errorf("leave damaged the stack: shown=%v overlays=%d modal.shown=%v", shown, len(fixture.window.overlays), m.shown())
	}

	// A press on the modal content while a tooltip is showing reaches the
	// modal underneath instead of being swallowed.
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: inside})
	})
	waitForTooltip(t, fixture, tt)
	fixture.post(t, func() {
		fixture.target.handler(leftPress(inside))
		fixture.target.handler(leftRelease(inside))
	})
	if mbClicks != 1 {
		t.Errorf("modal button clicks with tooltip showing = %d, want 1", mbClicks)
	}
	if shown, _ := readTooltipState(t, fixture, tt); shown || len(fixture.window.overlays) != 1 || !m.shown() {
		t.Errorf("press damaged the stack: shown=%v overlays=%d modal.shown=%v", shown, len(fixture.window.overlays), m.shown())
	}
}

func TestTooltipWorksAfterModalReopen(t *testing.T) {
	mb := Button("mb")
	tt := Tooltip(mb, "tip")
	m := Modal(Column(tt))
	fixture := newOverlayTestFixture(t, Button("root"), 300, 200)

	// First open: hover shows the tooltip.
	fixture.post(t, func() {
		if err := fixture.window.ShowModal(m); err != nil {
			t.Errorf("ShowModal: %v", err)
		}
	})
	if len(fixture.window.tooltips) != 1 {
		t.Fatalf("registered tooltips = %d, want 1", len(fixture.window.tooltips))
	}
	inside := center(tt.bounds)
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: inside})
	})
	waitForTooltip(t, fixture, tt)

	// Closing the modal unregisters the tooltip that lived in the modal
	// content tree.
	fixture.post(t, func() { m.Close() })
	if len(fixture.window.tooltips) != 0 {
		t.Fatalf("registered tooltips after close = %d, want 0", len(fixture.window.tooltips))
	}

	// Reopening the same modal re-registers the tooltip and it works again.
	fixture.post(t, func() {
		if err := fixture.window.ShowModal(m); err != nil {
			t.Errorf("re-ShowModal: %v", err)
		}
	})
	if len(fixture.window.tooltips) != 1 {
		t.Fatalf("registered tooltips after reopen = %d, want 1", len(fixture.window.tooltips))
	}
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: inside})
	})
	waitForTooltip(t, fixture, tt)
	if len(fixture.window.overlays) != 2 {
		t.Errorf("overlays after reopen hover = %d, want [modal, tooltip]", len(fixture.window.overlays))
	}
}

func TestTooltipDoesNotSuppressActiveLayerRouting(t *testing.T) {
	rootClicks := 0
	root := Button("root").OnClick(func() { rootClicks++ })
	fixture := newOverlayTestFixture(t, root, 240, 180)
	a := Button("a")
	b := Button("b")
	var layerA *overlay
	var dismissals []string
	fixture.post(t, func() {
		layerA = fixture.window.pushOverlay(a, rect(10, 10, 100, 60), func() {
			dismissals = append(dismissals, "a")
		}, nil)
		fixture.window.pushOverlay(b, rect(30, 30, 100, 60), func() {
			dismissals = append(dismissals, "b")
		}, layerA)
		// A passive tooltip above the whole active chain.
		fixture.window.pushPassiveOverlay(Button("tip"), rect(150, 120, 60, 30), func() {
			dismissals = append(dismissals, "tip")
		})
		// Hovering the exposed part of the parent layer must trim its
		// active descendant even though a passive layer sits on top.
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: driver.Point{X: 15, Y: 15}})
	})
	if len(fixture.window.overlays) != 2 {
		t.Fatalf("overlays after parent hover = %d, want [a, tip]", len(fixture.window.overlays))
	}
	if len(dismissals) != 1 || dismissals[0] != "b" {
		t.Errorf("dismissals = %v, want [b] — the active descendant must trim", dismissals)
	}
	if !a.hover {
		t.Error("move onto the parent layer did not deliver hover to it")
	}

	// Pressing the parent now routes into it: the tooltip must not swallow
	// or redirect the press.
	fixture.post(t, func() {
		fixture.target.handler(leftPress(driver.Point{X: 15, Y: 15}))
		fixture.target.handler(leftRelease(driver.Point{X: 15, Y: 15}))
	})
	if a.pressed {
		t.Error("release left the parent button armed")
	}
	if len(fixture.window.overlays) != 2 || len(dismissals) != 1 {
		t.Errorf("press changed the stack: overlays=%d dismissals=%v", len(fixture.window.overlays), dismissals)
	}
	if rootClicks != 0 {
		t.Errorf("press penetrated to the root: clicks = %d", rootClicks)
	}
}

func TestTooltipAfterTooltipDelayPostsToUI(t *testing.T) {
	fixture := newOverlayTestFixture(t, Button("root"), 200, 120)

	delivered := make(chan struct{}, 1)
	fixture.post(t, func() {
		fixture.window.afterTooltipDelay(10*time.Millisecond, func() { delivered <- struct{}{} })
	})
	select {
	case <-delivered:
	case <-time.After(2 * time.Second):
		t.Fatal("delayed callback was never delivered")
	}

	stopped := make(chan struct{}, 1)
	fixture.post(t, func() {
		cancel := fixture.window.afterTooltipDelay(10*time.Millisecond, func() { stopped <- struct{}{} })
		cancel()
	})
	select {
	case <-stopped:
		t.Fatal("cancelled delayed callback still fired")
	case <-time.After(200 * time.Millisecond):
	}
}

func TestTooltipWindowTeardown(t *testing.T) {
	tests := []struct {
		name       string
		operate    func(*overlayTestFixture) error
		wantRouter bool
		wantError  bool
	}{
		{name: "Content", operate: func(f *overlayTestFixture) error {
			f.window.Content(Label("replacement"))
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
			tt := Tooltip(Button("go"), "hint")
			fixture := newOverlayTestFixture(t, Column(tt), 220, 120)
			inside := center(tt.bounds)
			fixture.post(t, func() {
				fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: inside})
			})
			waitForTooltip(t, fixture, tt)
			if len(fixture.window.overlays) != 1 {
				t.Fatalf("setup did not show the tooltip: overlays=%d", len(fixture.window.overlays))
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
			if shown, hover := readTooltipState(t, fixture, tt); shown || hover {
				t.Errorf("%s left tooltip state: shown=%v hover=%v", test.name, shown, hover)
			}
			if (fixture.window.router != nil) != test.wantRouter {
				t.Errorf("%s router presence = %v, want %v", test.name, fixture.window.router != nil, test.wantRouter)
			}

			// Late hover and timer activity must not resurrect the tooltip.
			time.Sleep(600 * time.Millisecond)
			fixture.post(t, func() {
				fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: inside})
			})
			if shown, _ := readTooltipState(t, fixture, tt); shown || len(fixture.window.overlays) != 0 {
				t.Errorf("late hover resurrected the tooltip: shown=%v overlays=%d", shown, len(fixture.window.overlays))
			}
		})
	}

	t.Run("Content replacement re-injects the service", func(t *testing.T) {
		old := Tooltip(Button("old"), "old tip")
		fixture := newOverlayTestFixture(t, Column(old), 220, 120)
		fresh := Tooltip(Button("fresh"), "fresh tip")
		fixture.post(t, func() { fixture.window.Content(Column(fresh)) })
		if fresh.service == nil {
			t.Fatal("Content did not inject the tooltip service into the new tree")
		}
		if len(fixture.window.tooltips) != 1 {
			t.Fatalf("registered tooltips = %d, want 1 (the old tree was unregistered)", len(fixture.window.tooltips))
		}
		fixture.post(t, func() {
			fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: center(fresh.bounds)})
		})
		waitForTooltip(t, fixture, fresh)
	})
}

func TestTooltipLogicalResizeCancelsStalePopup(t *testing.T) {
	tt := Tooltip(Button("go"), "hint")
	fixture := newOverlayTestFixture(t, Column(tt), 240, 160)
	var inside driver.Point
	fixture.post(t, func() { inside = center(tt.bounds) })
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: inside})
	})
	waitForTooltip(t, fixture, tt)
	if len(fixture.window.overlays) != 1 {
		t.Fatalf("overlays after tooltip = %d, want 1", len(fixture.window.overlays))
	}

	size := driver.Size{Width: 360, Height: 240}
	fixture.post(t, func() {
		fixture.target.setLogicalSize(size)
		fixture.target.handler(driver.Event{Kind: driver.EventResize, Window: fixture.target, Size: size})
	})
	if len(fixture.window.overlays) != 0 {
		t.Fatalf("resize left %d stale tooltip overlays", len(fixture.window.overlays))
	}
	shown, hover := readTooltipState(t, fixture, tt)
	var pending bool
	fixture.post(t, func() { pending = tt.timer != nil })
	if shown || hover || pending {
		t.Errorf("resize left tooltip transient state: shown=%v hover=%v pendingTimer=%v", shown, hover, pending)
	}
	time.Sleep(600 * time.Millisecond)
	if len(fixture.window.overlays) != 0 {
		t.Fatalf("a stale timer resurrected the popup after resize")
	}

	// Hovering the (rearranged) target still works and anchors correctly.
	fixture.post(t, func() { inside = center(tt.bounds) })
	far := driver.Point{X: 359, Y: 239}
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: far})
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: inside})
	})
	waitForTooltip(t, fixture, tt)
	if len(fixture.window.overlays) != 1 {
		t.Fatalf("tooltip did not show again after resize: overlays=%d", len(fixture.window.overlays))
	}
	if bounds := fixture.window.overlays[0].bounds; bounds.X < 0 || bounds.Y < 0 ||
		bounds.X+bounds.Width > 360 || bounds.Y+bounds.Height > 240 {
		t.Errorf("popup bounds %+v escape the resized viewport", bounds)
	}
}

func TestTooltipInactiveTabPageBoundsDoNotArmOrShow(t *testing.T) {
	pageTip := Tooltip(Button("a"), "page tip")
	tabs := Tabs(nil,
		Tab("A", Column(pageTip)),
		Tab("B", Column(Button("b"))),
	)
	fixture := newOverlayTestFixture(t, tabs, 420, 320)

	// Page A is active: hovering its tooltip proves the setup.
	var stale driver.Point
	fixture.post(t, func() { stale = center(pageTip.bounds) })
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: stale})
	})
	waitForTooltip(t, fixture, pageTip)
	if len(fixture.window.overlays) != 1 {
		t.Fatalf("setup overlays = %d, want the tooltip popup", len(fixture.window.overlays))
	}

	// Switching pages releases the visible popup but deliberately keeps the
	// registration, so the hidden page's bounds stay observed.
	fixture.post(t, func() {
		tabs.SetActive(1)
		if err := fixture.window.redraw(); err != nil {
			t.Errorf("redraw after tab switch: %v", err)
		}
	})
	if len(fixture.window.overlays) != 0 {
		t.Fatalf("tab switch left %d overlays", len(fixture.window.overlays))
	}
	if len(fixture.window.tooltips) != 1 || pageTip.service == nil {
		t.Fatalf("tab switch unregistered the tooltip: registered=%d service=%v",
			len(fixture.window.tooltips), pageTip.service)
	}

	// Moving over the hidden page's old bounds must not arm or show anything.
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: stale})
	})
	if shown, hover := readTooltipState(t, fixture, pageTip); shown || hover {
		t.Fatalf("inactive page tooltip armed from stale bounds: shown=%v hover=%v", shown, hover)
	}
	time.Sleep(600 * time.Millisecond)
	if len(fixture.window.overlays) != 0 {
		t.Fatalf("stale page bounds showed %d overlays", len(fixture.window.overlays))
	}
	if shown, hover := readTooltipState(t, fixture, pageTip); shown || hover {
		t.Fatalf("stale page bounds left tooltip state: shown=%v hover=%v", shown, hover)
	}

	// Returning to the page restores hover observation.
	fixture.post(t, func() {
		tabs.SetActive(0)
		if err := fixture.window.redraw(); err != nil {
			t.Errorf("redraw after returning: %v", err)
		}
	})
	var far, inside driver.Point
	fixture.post(t, func() {
		far = driver.Point{X: 419, Y: 319}
		inside = center(pageTip.bounds)
	})
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: far})
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: inside})
	})
	waitForTooltip(t, fixture, pageTip)
	if len(fixture.window.overlays) != 1 {
		t.Errorf("returning to the page did not restore the tooltip: overlays=%d", len(fixture.window.overlays))
	}
}

func TestTooltipHiddenTabPageInsideModalReleasesRegistration(t *testing.T) {
	activeTip := Tooltip(Button("active"), "active tip")
	hiddenTip := Tooltip(Button("hidden"), "hidden tip")
	tabs := Tabs(nil,
		Tab("A", Column(activeTip)),
		Tab("B", Column(hiddenTip)),
	)
	m := Modal(Column(tabs))
	fixture := newOverlayTestFixture(t, Button("root"), 420, 320)

	show := func() {
		var err error
		fixture.post(t, func() { err = fixture.window.ShowModal(m) })
		if err != nil {
			t.Fatalf("ShowModal: %v", err)
		}
	}
	show()
	if !m.shown() || len(fixture.window.tooltips) != 1 {
		t.Fatalf("first open: shown=%v registered=%d, want true/1", m.shown(), len(fixture.window.tooltips))
	}

	// Visit the hidden page, then return: its tooltip stays registered while
	// the page is dormant.
	var hiddenPoint driver.Point
	fixture.post(t, func() {
		tabs.SetActive(1)
		if err := fixture.window.redraw(); err != nil {
			t.Errorf("redraw page B: %v", err)
		}
		hiddenPoint = center(hiddenTip.bounds)
	})
	fixture.post(t, func() {
		tabs.SetActive(0)
		if err := fixture.window.redraw(); err != nil {
			t.Errorf("redraw page A: %v", err)
		}
	})
	if len(fixture.window.tooltips) != 2 {
		t.Fatalf("registered tooltips while dormant = %d, want 2", len(fixture.window.tooltips))
	}

	// The dormant page's stale bounds must not arm it through the modal.
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: hiddenPoint})
	})
	if shown, hover := readTooltipState(t, fixture, hiddenTip); shown || hover {
		t.Fatalf("dormant page tooltip armed: shown=%v hover=%v", shown, hover)
	}

	// Closing the modal releases every tooltip of its content tree, including
	// the ones on pages the visible walk cannot reach.
	fixture.post(t, func() { m.Close() })
	if len(fixture.window.overlays) != 0 {
		t.Fatalf("close left %d overlays", len(fixture.window.overlays))
	}
	if len(fixture.window.tooltips) != 0 {
		t.Fatalf("modal close leaked %d tooltip registrations", len(fixture.window.tooltips))
	}

	// Reopening registers only the visible page's tooltip, and it works.
	show()
	if len(fixture.window.tooltips) != 1 {
		t.Fatalf("registered tooltips after reopen = %d, want 1", len(fixture.window.tooltips))
	}
	var activePoint driver.Point
	fixture.post(t, func() { activePoint = center(activeTip.bounds) })
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: activePoint})
	})
	waitForTooltip(t, fixture, activeTip)

	// The previously dormant page still works once it becomes visible.
	fixture.post(t, func() {
		tabs.SetActive(1)
		if err := fixture.window.redraw(); err != nil {
			t.Errorf("redraw page B after reopen: %v", err)
		}
		hiddenPoint = center(hiddenTip.bounds)
	})
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: hiddenPoint})
	})
	waitForTooltip(t, fixture, hiddenTip)
}

func TestTooltipBehindModalDoesNotArmOrShow(t *testing.T) {
	baseTip := Tooltip(Button("base"), "base tip")
	modalTip := Tooltip(Button("modal"), "modal tip")
	m := Modal(Column(modalTip))
	fixture := newOverlayTestFixture(t, Column(baseTip), 420, 320)

	var basePoint driver.Point
	fixture.post(t, func() { basePoint = center(baseTip.bounds) })
	fixture.post(t, func() {
		if err := fixture.window.ShowModal(m); err != nil {
			t.Errorf("ShowModal: %v", err)
		}
	})
	if !m.shown() {
		t.Fatal("setup: the modal did not open")
	}
	if len(fixture.window.tooltips) != 2 {
		t.Fatalf("registered tooltips = %d, want the base and the modal tooltip", len(fixture.window.tooltips))
	}

	// The window behind the modal is no longer routed: moving over its bounds
	// must neither arm nor show a tooltip above the dialog.
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: basePoint})
	})
	if shown, hover := readTooltipState(t, fixture, baseTip); shown || hover {
		t.Fatalf("base tooltip armed over the modal: shown=%v hover=%v", shown, hover)
	}
	time.Sleep(600 * time.Millisecond)
	if len(fixture.window.overlays) != 1 {
		t.Fatalf("base tooltip appeared above the modal: overlays=%d", len(fixture.window.overlays))
	}

	// The modal's own tooltip still works.
	var modalPoint driver.Point
	fixture.post(t, func() { modalPoint = center(modalTip.bounds) })
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventMouseMove, Position: modalPoint})
	})
	waitForTooltip(t, fixture, modalTip)
	if len(fixture.window.overlays) != 2 {
		t.Errorf("modal tooltip overlays = %d, want [modal, tooltip]", len(fixture.window.overlays))
	}
	if shown, hover := readTooltipState(t, fixture, baseTip); shown || hover {
		t.Errorf("base tooltip state with the modal tooltip shown: shown=%v hover=%v", shown, hover)
	}
}

func TestTooltipDelayedShowRevalidatesRouteVisibility(t *testing.T) {
	tt, fake := newFakedTooltip(Button("go"), "hint")
	_, inside := arrangeTooltip(t, tt)

	// A timer posted while the tooltip was visible must be dropped when the
	// route changed before it fired — a dialog opened or the page switched.
	tt.tooltipCursorAt(inside)
	if len(fake.delayFns) != 1 {
		t.Fatalf("delay callbacks = %d, want 1", len(fake.delayFns))
	}
	fake.hidden = true
	fake.delayFns[0]()
	if tt.shown || fake.shows != 0 {
		t.Fatalf("stale reveal showed the tooltip: shown=%v shows=%d", tt.shown, fake.shows)
	}
	if tt.hover {
		t.Fatal("a reveal dropped for a hidden route kept the hover state")
	}

	// Once the route is visible again a fresh hover still shows.
	fake.hidden = false
	outside := driver.Point{X: tt.bounds.X + tt.bounds.Width + 50, Y: tt.bounds.Y}
	tt.tooltipCursorAt(outside)
	tt.tooltipCursorAt(inside)
	if len(fake.delayFns) != 2 {
		t.Fatalf("delay callbacks = %d, want 2", len(fake.delayFns))
	}
	fake.delayFns[1]()
	if !tt.shown || fake.shows != 1 {
		t.Errorf("fresh reveal after the route returned: shown=%v shows=%d", tt.shown, fake.shows)
	}
}
