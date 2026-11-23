package ui

import (
	"math"
	"strings"
	"testing"

	"github.com/zhoudm1743/meltemi/internal/driver"
	"github.com/zhoudm1743/meltemi/internal/render"
	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
)

func arrangeSlider(t *testing.T, s *SliderWidget, extra ...Component) (*eventRouter, driver.Point) {
	t.Helper()
	column := Column(append([]Component{s}, extra...)...)
	setTreeFace(column, testFace(t))
	laid := column.measure(Constraints{})
	column.arrange(rect(0, 0, laid.Width, laid.Height))
	router := newEventRouter(column)
	return router, center(s.bounds)
}

func TestSliderDefaultsBindingAndNormalization(t *testing.T) {
	// Default range 0-100, step 1, enabled, nil binding allowed.
	s := Slider(nil)
	if s.Value() != 0 || !s.Enabled() {
		t.Fatalf("defaults: value = %v enabled = %v, want 0/true", s.Value(), s.Enabled())
	}
	if s.min != 0 || s.max != 100 || s.step != 1 {
		t.Fatalf("default range/step = (%v, %v, %v), want 0/100/1", s.min, s.max, s.step)
	}
	if got := s.ID("volume").Class("field"); got != s {
		t.Error("ID/Class did not return the slider itself")
	}

	// A binding seeds the value.
	value := 40.0
	bound := Slider(&value)
	if bound.Value() != 40 || value != 40 {
		t.Fatalf("binding seed: value = %v binding = %v, want 40/40", bound.Value(), value)
	}

	// Non-finite seeds normalize to a finite in-range value.
	for _, seed := range []float64{math.NaN(), math.Inf(-1), math.Inf(1), 1e300} {
		v := seed
		normalized := Slider(&v)
		got := normalized.Value()
		if math.IsNaN(got) || math.IsInf(got, 0) || got < 0 || got > 100 {
			t.Errorf("seed %v normalized to %v, want finite value in [0, 100]", seed, got)
		}
	}
	// NaN specifically falls to the range minimum.
	nan := math.NaN()
	if got := Slider(&nan).Value(); got != 0 {
		t.Errorf("NaN seed = %v, want 0 (range minimum)", got)
	}
	// Infinities clamp to the nearest end.
	plus := math.Inf(1)
	if got := Slider(&plus).Value(); got != 100 {
		t.Errorf("+Inf seed = %v, want 100", got)
	}
}

func TestSliderSetValueClampAndQuantize(t *testing.T) {
	s := Slider(nil)

	// Clamping into range.
	s.SetValue(-10)
	if s.Value() != 0 {
		t.Errorf("SetValue(-10) = %v, want 0", s.Value())
	}
	s.SetValue(250)
	if s.Value() != 100 {
		t.Errorf("SetValue(250) = %v, want 100", s.Value())
	}

	// Non-finite input normalizes: NaN and -Inf to the minimum, +Inf to the
	// maximum.
	s.SetValue(math.NaN())
	if s.Value() != 0 {
		t.Errorf("SetValue(NaN) = %v, want 0", s.Value())
	}
	s.SetValue(math.Inf(-1))
	if s.Value() != 0 {
		t.Errorf("SetValue(-Inf) = %v, want 0", s.Value())
	}
	s.SetValue(math.Inf(1))
	if s.Value() != 100 {
		t.Errorf("SetValue(+Inf) = %v, want 100", s.Value())
	}

	// Quantization snaps to the nearest step from the range minimum, rounding
	// halves away from zero. All test values are exact binary fractions so the
	// expectations are deterministic.
	s.Range(0, 10).Step(0.25)
	cases := []struct {
		in   float64
		want float64
	}{
		{0, 0}, {1.125, 1.25}, // 4.5 steps rounds up
		{1.0625, 1}, {2.5, 2.5}, {2.375, 2.5}, // 9.5 steps rounds up
		{9.9, 10}, {-3, 0}, {11, 10},
	}
	for _, tc := range cases {
		s.SetValue(tc.in)
		if s.Value() != tc.want {
			t.Errorf("Range(0,10) Step(0.25) SetValue(%v) = %v, want %v", tc.in, s.Value(), tc.want)
		}
	}

	// A decimal step is inexact in binary: the stored value is the grid point
	// closest to 0.3, exactly reproducible — repeating the input is quiet.
	s.Range(0, 1).Step(0.1)
	s.SetValue(0.3)
	first := s.Value()
	s.SetValue(0.3)
	if s.Value() != first {
		t.Errorf("SetValue(0.3) twice = %v then %v, want identical grid values", first, s.Value())
	}
	if math.Abs(first-0.3) > 1e-9 {
		t.Errorf("grid value = %v, want within 1e-9 of 0.3", first)
	}
}

func TestSliderOnChangeSemantics(t *testing.T) {
	value := 0.0
	s := Slider(&value)
	var changes []float64
	var bindingAtCallback []float64
	s.OnChange(func(v float64) {
		changes = append(changes, v)
		bindingAtCallback = append(bindingAtCallback, value)
	})

	s.SetValue(10)
	s.SetValue(10) // no actual change: quiet
	s.SetValue(10)
	if len(changes) != 1 || changes[0] != 10 {
		t.Fatalf("changes after repeated SetValue(10) = %v, want [10]", changes)
	}
	if len(bindingAtCallback) != 1 || bindingAtCallback[0] != 10 {
		t.Errorf("binding at callback = %v, want [10] (binding updated before the handler)", bindingAtCallback)
	}
	if value != 10 {
		t.Errorf("binding = %v, want 10", value)
	}

	// Reentrancy: a handler that calls SetValue applies the nested value once
	// and terminates; the nested call sees the already-updated state.
	calls := 0
	nested := Slider(nil)
	nested.OnChange(func(v float64) {
		calls++
		if calls == 1 {
			nested.SetValue(80)
		}
	})
	nested.SetValue(10)
	if calls != 2 || nested.Value() != 80 {
		t.Errorf("reentrant OnChange: calls = %d value = %v, want 2/80", calls, nested.Value())
	}

	// A nil handler makes changes quiet instead of panicking.
	quiet := Slider(nil)
	quiet.OnChange(nil)
	quiet.SetValue(42)
	if quiet.Value() != 42 {
		t.Errorf("nil handler broke SetValue: value = %v, want 42", quiet.Value())
	}
}

func TestSliderRangeAndStepNormalization(t *testing.T) {
	// Non-finite range ends fall back to the defaults 0 and 100.
	s := Slider(nil)
	s.Range(math.NaN(), 50)
	if s.min != 0 || s.max != 50 {
		t.Errorf("Range(NaN, 50) = (%v, %v), want (0, 50)", s.min, s.max)
	}
	s.Range(20, math.NaN())
	if s.min != 20 || s.max != 100 {
		t.Errorf("Range(20, NaN) = (%v, %v), want (20, 100)", s.min, s.max)
	}
	s.Range(math.Inf(-1), math.Inf(1))
	if s.min != 0 || s.max != 100 {
		t.Errorf("Range(-Inf, +Inf) = (%v, %v), want (0, 100)", s.min, s.max)
	}

	// A reversed range swaps into ascending order and re-clamps the value.
	s = Slider(nil)
	s.SetValue(40)
	s.Range(50, 10)
	if s.min != 10 || s.max != 50 {
		t.Fatalf("Range(50, 10) = (%v, %v), want swapped (10, 50)", s.min, s.max)
	}
	if s.Value() != 40 {
		t.Errorf("value inside the swapped range = %v, want 40", s.Value())
	}
	s.Range(45, 60)
	if s.Value() != 45 {
		t.Errorf("value below the new range = %v, want clamped 45", s.Value())
	}

	// An equal range collapses to a single point the value snaps to.
	s = Slider(nil)
	s.Range(7, 7)
	if s.min != 7 || s.max != 7 || s.Value() != 7 {
		t.Errorf("Range(7, 7): min = %v max = %v value = %v, want 7/7/7", s.min, s.max, s.Value())
	}
	s.SetValue(50)
	if s.Value() != 7 {
		t.Errorf("SetValue(50) on a collapsed range = %v, want 7", s.Value())
	}

	// Invalid steps normalize to the default step 1; the value re-quantizes.
	s = Slider(nil)
	s.SetValue(37)
	for _, step := range []float64{0, -3, math.NaN(), math.Inf(1)} {
		s.Step(step)
		if s.step != 1 {
			t.Errorf("Step(%v) kept step %v, want normalized 1", step, s.step)
		}
	}
	if s.Value() != 37 {
		t.Errorf("value after invalid steps = %v, want 37", s.Value())
	}
	s.Step(0.5)
	if s.step != 0.5 || s.Value() != 37 {
		t.Errorf("Step(0.5): step = %v value = %v, want 0.5/37", s.step, s.Value())
	}
	s.SetValue(3)
	s.Step(2.5)
	if s.Value() != 2.5 {
		t.Errorf("value re-quantized after Step(2.5) = %v, want 2.5", s.Value())
	}

	// Re-ranging re-quantizes the value and does not fire OnChange.
	s = Slider(nil)
	s.Step(4)
	s.SetValue(10)
	var changes int
	s.OnChange(func(float64) { changes++ })
	s.Range(0, 12)
	if s.Value() != 12 || changes != 0 {
		t.Errorf("Range re-clamp: value = %v changes = %d, want 12/0", s.Value(), changes)
	}
}

// TestSliderRangeStepBindingSync pins the review fix: Range and Step move the
// stored value through re-quantization, and every widget change must reach
// the external binding — quietly, without firing OnChange for a
// configuration change.
func TestSliderRangeStepBindingSync(t *testing.T) {
	// A Range re-clamp that moves the value synchronizes the binding quietly.
	v := 40.0
	s := Slider(&v)
	var changes []float64
	s.OnChange(func(x float64) { changes = append(changes, x) })
	s.Range(45, 60)
	if s.Value() != 45 || v != 45 {
		t.Errorf("Range re-clamp: widget = %v binding = %v, want 45/45", s.Value(), v)
	}
	if len(changes) != 0 {
		t.Errorf("Range fired OnChange for a configuration change: %v", changes)
	}

	// A Range that re-quantizes onto a coarser grid syncs the binding too:
	// Step(4) snaps 10 to 12, then the range caps it at 8.
	v2 := 10.0
	s2 := Slider(&v2).Step(4)
	s2.Range(0, 8)
	if s2.Value() != 8 || v2 != 8 {
		t.Errorf("Range re-quantize: widget = %v binding = %v, want 8/8", s2.Value(), v2)
	}

	// A Range that leaves the value unchanged is fully quiet and does not
	// clobber a binding the application wrote directly.
	v = 99 // direct write: the widget still holds 45
	s.Range(0, 100)
	if s.Value() != 45 {
		t.Errorf("Range(0, 100) moved the value: %v, want 45", s.Value())
	}
	if v != 99 {
		t.Errorf("unchanged Range rewrote a directly-written binding: %v, want 99", v)
	}
	if len(changes) != 0 {
		t.Errorf("unchanged Range fired OnChange: %v", changes)
	}

	// Step re-quantization moves the value: binding follows, no callback.
	v3 := 3.0
	s3 := Slider(&v3)
	var changes3 []float64
	s3.OnChange(func(x float64) { changes3 = append(changes3, x) })
	s3.Step(2.5) // 3 snaps to 2.5 (1.2 steps rounds to 1)
	if s3.Value() != 2.5 || v3 != 2.5 {
		t.Errorf("Step re-quantize: widget = %v binding = %v, want 2.5/2.5", s3.Value(), v3)
	}
	if len(changes3) != 0 {
		t.Errorf("Step fired OnChange for a configuration change: %v", changes3)
	}

	// A Step that leaves the value on the grid is fully quiet and leaves a
	// directly-written binding alone.
	v3 = 77       // direct write: the widget still holds 2.5
	s3.Step(1.25) // 2.5 is exactly 2 steps of 1.25
	if s3.Value() != 2.5 || v3 != 77 {
		t.Errorf("unchanged Step: widget = %v binding = %v, want 2.5/77", s3.Value(), v3)
	}
	if len(changes3) != 0 {
		t.Errorf("unchanged Step fired OnChange: %v", changes3)
	}

	// Unbound sliders re-quantize without panicking.
	unbound := Slider(nil).Step(4)
	unbound.Range(45, 60)
	if unbound.Value() != 45 {
		t.Errorf("unbound Range re-clamp: widget = %v, want 45", unbound.Value())
	}

	// Configuration changes stay quiet even when a handler is installed and
	// the value moves: SetValue/OnChange reentrancy is untouched.
	v4 := 40.0
	s4 := Slider(&v4)
	s4.OnChange(func(x float64) {
		if x != v4 {
			t.Errorf("OnChange saw binding %v before update, want %v", v4, x)
		}
	})
	s4.Range(45, 60) // quiet binding sync, no callback
	s4.SetValue(50)  // normal path still fires with binding updated first
	if v4 != 50 {
		t.Errorf("SetValue after Range: binding = %v, want 50", v4)
	}
}

func TestSliderKeyboard(t *testing.T) {
	value := 50.0
	s := Slider(&value)
	router, inside := arrangeSlider(t, s)
	var changes []float64
	s.OnChange(func(v float64) { changes = append(changes, v) })

	press := func(key driver.Key, action driver.Action) (bool, bool) {
		return router.Handle(driver.Event{Kind: driver.EventKey, Key: key, Action: action})
	}

	// Focus the slider with a click, then walk it with the keyboard.
	router.Handle(leftPress(inside))
	router.Handle(leftRelease(inside))
	if !s.focused {
		t.Fatal("click did not focus the slider")
	}

	if handled, redraw := press(driver.KeyRight, driver.ActionPress); !handled || !redraw {
		t.Errorf("Right = (%v, %v), want (true, true)", handled, redraw)
	}
	if value != 51 {
		t.Errorf("Right: value = %v, want 51", value)
	}
	press(driver.KeyRight, driver.ActionRepeat)
	if value != 52 {
		t.Errorf("Right repeat: value = %v, want 52", value)
	}
	press(driver.KeyLeft, driver.ActionPress)
	if value != 51 {
		t.Errorf("Left: value = %v, want 51", value)
	}
	press(driver.KeyDown, driver.ActionPress)
	if value != 50 {
		t.Errorf("Down: value = %v, want 50", value)
	}
	press(driver.KeyUp, driver.ActionPress)
	if value != 51 {
		t.Errorf("Up: value = %v, want 51", value)
	}

	// Key release actions do not move the slider.
	press(driver.KeyRight, driver.ActionRelease)
	if value != 51 {
		t.Errorf("key release moved the slider: value = %v, want 51", value)
	}

	// Home and End jump to the range ends.
	press(driver.KeyHome, driver.ActionPress)
	if value != 0 {
		t.Errorf("Home: value = %v, want 0", value)
	}
	press(driver.KeyEnd, driver.ActionPress)
	if value != 100 {
		t.Errorf("End: value = %v, want 100", value)
	}

	// At a boundary the value cannot change: handled, but quiet and no redraw
	// for the stuck value.
	handled, redraw := press(driver.KeyRight, driver.ActionPress)
	if !handled || redraw {
		t.Errorf("Right at maximum = (%v, %v), want (true, false)", handled, redraw)
	}
	if value != 100 {
		t.Errorf("Right at maximum moved the value: %v", value)
	}
	press(driver.KeyLeft, driver.ActionPress)
	press(driver.KeyHome, driver.ActionPress)
	handled, redraw = press(driver.KeyLeft, driver.ActionPress)
	if !handled || redraw {
		t.Errorf("Left at minimum = (%v, %v), want (true, false)", handled, redraw)
	}
	if value != 0 {
		t.Errorf("Left at minimum moved the value: %v", value)
	}
	if len(changes) != 9 {
		t.Errorf("changes = %v, want 9 callbacks (boundary keys quiet)", changes)
	}

	// Without focus the keys reach nothing.
	other := 50.0
	s2 := Slider(&other)
	router2, _ := arrangeSlider(t, s2)
	if handled, _ := router2.Handle(driver.Event{Kind: driver.EventKey, Key: driver.KeyRight, Action: driver.ActionPress}); handled {
		t.Error("unfocused slider consumed Right")
	}
	if other != 50 {
		t.Errorf("unfocused slider moved: %v", other)
	}

	// Custom range and step quantize keyboard moves the same way as SetValue.
	// Tab focuses without committing a click position.
	custom := 0.0
	s3 := Slider(&custom).Range(0, 1).Step(0.25)
	router3, _ := arrangeSlider(t, s3)
	if handled, _ := router3.Handle(driver.Event{Kind: driver.EventKey, Key: driver.KeyTab, Action: driver.ActionPress}); !handled {
		t.Fatal("Tab was not handled")
	}
	router3.Handle(driver.Event{Kind: driver.EventKey, Key: driver.KeyRight, Action: driver.ActionPress})
	if custom != 0.25 {
		t.Errorf("custom step Right: value = %v, want 0.25", custom)
	}
	router3.Handle(driver.Event{Kind: driver.EventKey, Key: driver.KeyEnd, Action: driver.ActionPress})
	if custom != 1 {
		t.Errorf("custom End: value = %v, want 1", custom)
	}
}

func TestSliderPointer(t *testing.T) {
	value := 0.0
	s := Slider(&value)
	router, _ := arrangeSlider(t, s)
	var changes []float64
	s.OnChange(func(v float64) { changes = append(changes, v) })

	// Geometry: bounds (0,0,200,20); the thumb travels inset by half its size,
	// so fraction = (x - 8) / 184 on the default 0-100 range.
	at := func(fraction float64) driver.Point {
		return driver.Point{X: s.bounds.X + 8 + fraction*184, Y: s.bounds.Y + 10}
	}

	// A move without a press only tracks hover.
	router.Handle(driver.Event{Kind: driver.EventMouseMove, Position: at(0.5)})
	if value != 0 {
		t.Errorf("hover move changed the value: %v", value)
	}
	if !s.hover {
		t.Error("move inside did not set hover")
	}

	// Click at the middle commits 50 and takes focus.
	handled, redraw := router.Handle(leftPress(at(0.5)))
	if !handled || !redraw {
		t.Errorf("press = (%v, %v), want (true, true)", handled, redraw)
	}
	if value != 50 || !s.focused {
		t.Errorf("click: value = %v focused = %v, want 50/true", value, s.focused)
	}
	if !s.pressed {
		t.Fatal("press did not arm the drag")
	}

	// Dragging commits quantized values; moves within the same step cell are
	// handled but redraw nothing.
	handled, redraw = router.Handle(driver.Event{Kind: driver.EventMouseMove, Position: driver.Point{X: s.bounds.X + 146, Y: s.bounds.Y + 10}})
	if !handled || !redraw {
		t.Errorf("drag move = (%v, %v), want (true, true)", handled, redraw)
	}
	if value != 75 {
		t.Errorf("drag to 75%%: value = %v, want 75", value)
	}
	handled, redraw = router.Handle(driver.Event{Kind: driver.EventMouseMove, Position: driver.Point{X: s.bounds.X + 146.5, Y: s.bounds.Y + 10}})
	if !handled || redraw {
		t.Errorf("same-cell drag move = (%v, %v), want (true, false)", handled, redraw)
	}
	if value != 75 {
		t.Errorf("same-cell drag moved the value: %v", value)
	}

	// The pointer is captured: a move far outside the bounds clamps to the
	// range instead of being lost.
	router.Handle(driver.Event{Kind: driver.EventMouseMove, Position: driver.Point{X: s.bounds.X + 5000, Y: s.bounds.Y - 5000}})
	if value != 100 {
		t.Errorf("drag outside: value = %v, want clamped 100", value)
	}
	router.Handle(driver.Event{Kind: driver.EventMouseMove, Position: driver.Point{X: s.bounds.X - 5000, Y: s.bounds.Y + 10}})
	if value != 0 {
		t.Errorf("drag outside left: value = %v, want clamped 0", value)
	}

	// Releasing outside ends the drag but keeps the committed value.
	handled, redraw = router.Handle(leftRelease(driver.Point{X: s.bounds.X + 5000, Y: s.bounds.Y + 10}))
	if !handled || !redraw {
		t.Errorf("release = (%v, %v), want (true, true)", handled, redraw)
	}
	if s.pressed {
		t.Error("release left the drag armed")
	}
	router.Handle(driver.Event{Kind: driver.EventMouseMove, Position: at(0.5)})
	if value != 0 {
		t.Errorf("move after release changed the value: %v", value)
	}

	// A release with no armed drag reaches nothing.
	if handled, _ := router.Handle(leftRelease(at(0.5))); handled {
		t.Error("stray release was consumed")
	}

	want := []float64{50, 75, 100, 0}
	if len(changes) != len(want) {
		t.Fatalf("changes = %v, want %v", changes, want)
	}
	for i := range want {
		if changes[i] != want[i] {
			t.Fatalf("changes = %v, want %v", changes, want)
		}
	}

	// Quantized click: with step 25 a click at 62% snaps to 50, and a click at
	// 88% snaps to 100 (round half away from zero on the step grid).
	s.Step(25)
	router.Handle(leftPress(at(0.62)))
	if value != 50 {
		t.Errorf("quantized click: value = %v, want 50", value)
	}
	router.Handle(leftRelease(at(0.62)))
	router.Handle(leftPress(at(0.88)))
	if value != 100 {
		t.Errorf("quantized click: value = %v, want 100", value)
	}
	router.Handle(leftRelease(at(0.88)))
}

func TestSliderDisabled(t *testing.T) {
	value := 50.0
	s := Slider(&value)
	router, inside := arrangeSlider(t, s)
	var changes []float64
	s.OnChange(func(v float64) { changes = append(changes, v) })

	s.SetEnabled(false)
	if s.Enabled() {
		t.Fatal("SetEnabled(false) did not disable the slider")
	}
	router.Handle(driver.Event{Kind: driver.EventMouseMove, Position: inside})
	if handled, _ := router.Handle(leftPress(inside)); handled {
		t.Error("disabled slider consumed the press")
	}
	router.Handle(leftRelease(inside))
	router.Handle(driver.Event{Kind: driver.EventKey, Key: driver.KeyRight, Action: driver.ActionPress})
	router.Handle(driver.Event{Kind: driver.EventKey, Key: driver.KeyHome, Action: driver.ActionPress})
	if value != 50 || len(changes) != 0 {
		t.Errorf("disabled slider reacted: value = %v changes = %v", value, changes)
	}
	if s.hover || s.focused || router.focus != nil {
		t.Errorf("disabled state leaked: hover = %v focused = %v router focus = %v", s.hover, s.focused, router.focus)
	}

	// Disabling mid-drag disarms it: the release is inert.
	s.SetEnabled(true)
	router.Handle(leftPress(inside))
	if !s.pressed {
		t.Fatal("press did not arm the drag")
	}
	s.SetEnabled(false)
	router.Handle(leftRelease(inside))
	if s.pressed {
		t.Error("disable mid-drag left the drag armed")
	}
	if value != 50 || len(changes) != 0 {
		t.Errorf("release after disable changed the value: %v changes %v", value, changes)
	}

	// Re-enabled and focused, then disabled: the stale focus must not move it.
	s.SetEnabled(true)
	router.Handle(leftPress(inside))
	router.Handle(leftRelease(inside))
	if !s.focused {
		t.Fatal("click did not focus the slider")
	}
	s.SetEnabled(false)
	if s.focused {
		t.Error("disabling a focused slider kept the focus flag")
	}
	router.Handle(driver.Event{Kind: driver.EventKey, Key: driver.KeyRight, Action: driver.ActionPress})
	if value != 50 {
		t.Errorf("stale focus moved the disabled slider: %v", value)
	}
}

func TestSliderMeasureStyleMetaAndDraw(t *testing.T) {
	face := testFace(t)

	// Natural size: 200x20 clamped like any other component.
	s := Slider(nil)
	setTreeFace(s, face)
	if got, want := s.measure(Constraints{}), size(sliderNaturalWidth, sliderNaturalHeight); got != want {
		t.Errorf("measure = %v, want %v", got, want)
	}
	if got := s.measure(Constraints{Max: size(50, 10)}); got != size(50, 10) {
		t.Errorf("measure clamped = %v, want (50, 10)", got)
	}

	// Stylesheet width/height override the natural size through resolved.
	sheet, err := internalstyle.Parse(strings.NewReader("Slider { width: 300px; height: 30px; }"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	sized := Slider(nil)
	sized.setResolved(sheet.Resolve(sized.styleMeta(), unresolvedStyle()))
	if got := sized.measure(Constraints{}); got != size(300, 30) {
		t.Errorf("styled measure = %v, want (300, 30)", got)
	}

	// Style metadata carries identity and the full interactive state.
	metaSlider := Slider(nil).ID("volume").Class("field")
	meta := metaSlider.styleMeta()
	if meta.Type != "Slider" || meta.ID != "volume" || meta.Class != "field" {
		t.Errorf("style meta identity = %+v, want Slider volume/field", meta)
	}
	if meta.Hover || meta.Focus || meta.Disabled || meta.Checked || meta.Pressed {
		t.Errorf("fresh slider must have no states: %+v", meta)
	}
	metaSlider.hover, metaSlider.focused, metaSlider.pressed = true, true, true
	meta = metaSlider.styleMeta()
	if !meta.Hover || !meta.Focus || !meta.Pressed {
		t.Errorf("active states missing from meta: %+v", meta)
	}
	metaSlider.SetEnabled(false)
	if meta := metaSlider.styleMeta(); !meta.Disabled {
		t.Errorf("disabled state missing from meta: %+v", meta)
	}

	// The CSS type name parses and resolves.
	typeSheet, err := internalstyle.Parse(strings.NewReader("Slider { background: #405060; }"))
	if err != nil {
		t.Fatalf("Parse Slider rule: %v", err)
	}
	resolved := typeSheet.Resolve(Slider(nil).styleMeta(), unresolvedStyle())
	if resolved.Values["background"] != "#405060" {
		t.Errorf("resolved background = %q, want #405060", resolved.Values["background"])
	}

	// Drawing: track, fill up to the thumb center, thumb, thumb ring. With
	// bounds (0,0,200,20) the track sits at y=8 height 4, and the thumb
	// travels inset by half its size (travel = 184 from x=8).
	bounds := rect(0, 0, 200, 20)
	draw := func(value float64, states func(*SliderWidget)) []stylePaintOp {
		t.Helper()
		d := Slider(nil)
		setTreeFace(d, face)
		d.arrange(bounds)
		d.SetValue(value)
		if states != nil {
			states(d)
		}
		painter := &stylePainter{}
		d.drawStyled(&drawContext{face: face, painter: painter}, unresolvedStyle())
		return painter.ops
	}

	ops := draw(50, nil)
	thumbFill := defaultTheme.checkboxBackground
	want := []stylePaintOp{
		{kind: "rounded", rect: rect(0, 8, 200, 4), radius: 2, color: defaultTheme.sliderTrack},
		{kind: "rounded", rect: rect(0, 8, 100, 4), radius: 2, color: defaultTheme.sliderFill},
		{kind: "rounded", rect: rect(92, 2, 16, 16), radius: 8, color: thumbFill},
		{kind: "border", rect: rect(92, 2, 16, 16), radius: 8, width: sliderThumbBorderWidth, color: defaultTheme.checkboxBorder},
	}
	if !equalPaintOps(ops, want) {
		t.Errorf("value 50 ops = %+v, want %+v", ops, want)
	}

	// Range ends: at the minimum the fill collapses under the thumb; at the
	// maximum the fill reaches the thumb center and the thumb sits at the far
	// end of its travel.
	if ops := draw(0, nil); !equalPaintOps(ops, wantOps(t,
		rect(0, 8, 200, 4), 2, defaultTheme.sliderTrack,
		rect(0, 8, 8, 4), defaultTheme.sliderFill,
		rect(0, 2, 16, 16))) {
		t.Errorf("value 0 ops = %+v", ops)
	}
	if ops := draw(100, nil); !equalPaintOps(ops, wantOps(t,
		rect(0, 8, 200, 4), 2, defaultTheme.sliderTrack,
		rect(0, 8, 192, 4), defaultTheme.sliderFill,
		rect(184, 2, 16, 16))) {
		t.Errorf("value 100 ops = %+v", ops)
	}

	// Focused slider rings the thumb in the focus color; a disabled one takes
	// the disabled palette.
	focused := draw(50, func(d *SliderWidget) { d.focused = true })
	if got := focused[3]; got.kind != "border" || got.color != defaultTheme.focusBorder {
		t.Errorf("focused thumb ring = %+v, want focus-colored border", got)
	}
	disabled := draw(50, func(d *SliderWidget) { d.SetEnabled(false) })
	if disabled[0].color != defaultTheme.sliderTrackDisabled ||
		disabled[1].color != defaultTheme.sliderFillDisabled ||
		disabled[2].color != defaultTheme.checkboxBackgroundDisabled {
		t.Errorf("disabled ops = %+v, want disabled track/fill/thumb palette", disabled)
	}

	// The stylesheet background fills the thumb; a border shorthand styles
	// the ring.
	styledSheet, err := internalstyle.Parse(strings.NewReader(
		"Slider { background: #405060; border: 2px solid #102030; }"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	d := Slider(nil)
	setTreeFace(d, face)
	d.arrange(bounds)
	d.SetValue(50)
	styledResolved := styledSheet.Resolve(d.styleMeta(), unresolvedStyle())
	painter := &stylePainter{}
	d.drawStyled(&drawContext{face: face, painter: painter}, styledResolved)
	styledFill := render.Color{R: 0x40 / 255.0, G: 0x50 / 255.0, B: 0x60 / 255.0, A: 1}
	styledBorder := render.Color{R: 0x10 / 255.0, G: 0x20 / 255.0, B: 0x30 / 255.0, A: 1}
	if got := painter.ops[2]; got.kind != "rounded" || got.color != styledFill {
		t.Errorf("styled thumb fill = %+v, want %v", got, styledFill)
	}
	if got := painter.ops[3]; got.kind != "border" || got.color != styledBorder || got.width != 2 {
		t.Errorf("styled thumb ring = %+v, want %v width 2", got, styledBorder)
	}

	// Zero-size bounds paint nothing and never panic.
	collapsed := Slider(nil)
	setTreeFace(collapsed, face)
	collapsed.arrange(rect(0, 0, 0, 0))
	collapsed.SetValue(50)
	painter = &stylePainter{}
	collapsed.draw(&drawContext{face: face, painter: painter})
	if len(painter.ops) != 0 {
		t.Errorf("zero-size slider painted %d ops, want 0: %+v", len(painter.ops), painter.ops)
	}

	// A collapsed equal range paints the thumb parked at the start.
	degenerate := Slider(nil).Range(7, 7)
	setTreeFace(degenerate, face)
	degenerate.arrange(bounds)
	painter = &stylePainter{}
	degenerate.drawStyled(&drawContext{face: face, painter: painter}, unresolvedStyle())
	if len(painter.ops) != 4 || painter.ops[1].rect != rect(0, 8, 8, 4) {
		t.Errorf("degenerate range ops = %+v, want parked-thumb stream", painter.ops)
	}
}

// wantOps builds the standard four-op slider stream from a track rect, the
// track radius, the fill rect and the thumb rect; the theme colors and the
// thumb ring constants stay fixed so tests read the geometry at a glance.
func wantOps(t *testing.T, track render.Rect, trackRadius float64, trackColor render.Color, fill render.Rect, fillColor render.Color, thumb render.Rect) []stylePaintOp {
	t.Helper()
	return []stylePaintOp{
		{kind: "rounded", rect: track, radius: trackRadius, color: trackColor},
		{kind: "rounded", rect: fill, radius: trackRadius, color: fillColor},
		{kind: "rounded", rect: thumb, radius: 8, color: defaultTheme.checkboxBackground},
		{kind: "border", rect: thumb, radius: 8, width: sliderThumbBorderWidth, color: defaultTheme.checkboxBorder},
	}
}
