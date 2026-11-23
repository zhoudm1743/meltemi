package ui

import (
	"math"
	"strings"
	"testing"

	"github.com/zhoudm1743/meltemi/internal/driver"
	"github.com/zhoudm1743/meltemi/internal/render"
	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
)

func TestProgressBarValueNormalization(t *testing.T) {
	// The seed value clamps into 0-100.
	if got := ProgressBar(30).Value(); got != 30 {
		t.Errorf("ProgressBar(30).Value() = %v, want 30", got)
	}
	if got := ProgressBar(-5).Value(); got != 0 {
		t.Errorf("ProgressBar(-5).Value() = %v, want 0", got)
	}
	if got := ProgressBar(120).Value(); got != 100 {
		t.Errorf("ProgressBar(120).Value() = %v, want 100", got)
	}

	// Non-finite values normalize safely: NaN and -Inf to 0, +Inf to 100.
	if got := ProgressBar(math.NaN()).Value(); got != 0 {
		t.Errorf("ProgressBar(NaN).Value() = %v, want 0", got)
	}
	if got := ProgressBar(math.Inf(-1)).Value(); got != 0 {
		t.Errorf("ProgressBar(-Inf).Value() = %v, want 0", got)
	}
	if got := ProgressBar(math.Inf(1)).Value(); got != 100 {
		t.Errorf("ProgressBar(+Inf).Value() = %v, want 100", got)
	}

	// SetValue applies the same normalization.
	p := ProgressBar(0)
	p.SetValue(42.5)
	if got := p.Value(); got != 42.5 {
		t.Errorf("SetValue(42.5) = %v, want 42.5", got)
	}
	p.SetValue(-1)
	if got := p.Value(); got != 0 {
		t.Errorf("SetValue(-1) = %v, want 0", got)
	}
	p.SetValue(1000)
	if got := p.Value(); got != 100 {
		t.Errorf("SetValue(1000) = %v, want 100", got)
	}
	p.SetValue(math.NaN())
	if got := p.Value(); got != 0 {
		t.Errorf("SetValue(NaN) = %v, want 0", got)
	}
	p.SetValue(math.Inf(1))
	if got := p.Value(); got != 100 {
		t.Errorf("SetValue(+Inf) = %v, want 100", got)
	}
}

func TestProgressBarIdentityMeasureAndMeta(t *testing.T) {
	p := ProgressBar(0)
	if got := p.ID("download").Class("panel"); got != p {
		t.Error("ID/Class did not return the progress bar itself")
	}

	// Natural size 200x8, clamped like any other component.
	face := testFace(t)
	bar := ProgressBar(0)
	setTreeFace(bar, face)
	if got, want := bar.measure(Constraints{}), size(progressNaturalWidth, progressNaturalHeight); got != want {
		t.Errorf("measure = %v, want %v", got, want)
	}
	if got := bar.measure(Constraints{Max: size(50, 4)}); got != size(50, 4) {
		t.Errorf("measure clamped = %v, want (50, 4)", got)
	}

	// Stylesheet width/height override the natural size.
	sheet, err := internalstyle.Parse(strings.NewReader("ProgressBar { width: 120px; height: 12px; }"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	bar.setResolved(sheet.Resolve(bar.styleMeta(), unresolvedStyle()))
	if got := bar.measure(Constraints{}); got != size(120, 12) {
		t.Errorf("styled measure = %v, want (120, 12)", got)
	}

	// Style metadata carries the identity; a progress bar is never interactive.
	meta := ProgressBar(0).ID("download").Class("panel").styleMeta()
	if meta.Type != "ProgressBar" || meta.ID != "download" || meta.Class != "panel" {
		t.Errorf("style meta identity = %+v, want ProgressBar download/panel", meta)
	}
	if meta.Hover || meta.Focus || meta.Disabled || meta.Checked || meta.Pressed {
		t.Errorf("progress bar must never carry interactive states: %+v", meta)
	}

	// The CSS type name parses and resolves.
	resolved := sheet.Resolve(ProgressBar(0).styleMeta(), unresolvedStyle())
	if resolved.Values["width"] != "120px" {
		t.Errorf("resolved width = %q, want 120px", resolved.Values["width"])
	}
}

func TestProgressBarNonInteractive(t *testing.T) {
	p := ProgressBar(50)
	if _, ok := any(p).(pointerTarget); ok {
		t.Error("progress bar must not accept pointer events")
	}
	if _, ok := any(p).(focusableComponent); ok {
		t.Error("progress bar must not take focus")
	}
	if _, ok := any(p).(activatableComponent); ok {
		t.Error("progress bar must not activate")
	}
	if handled, _ := p.handleEvent(leftPress(driver.Point{X: 1, Y: 1})); handled {
		t.Error("progress bar consumed a pointer event")
	}
	if handled, _ := p.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyEnter, Action: driver.ActionPress}); handled {
		t.Error("progress bar consumed a key event")
	}
}

func TestProgressBarDraw(t *testing.T) {
	face := testFace(t)
	bounds := rect(0, 0, 200, 8)

	draw := func(value float64, css string, states func(*ProgressBarWidget)) []stylePaintOp {
		t.Helper()
		bar := ProgressBar(value)
		setTreeFace(bar, face)
		bar.arrange(bounds)
		if states != nil {
			states(bar)
		}
		resolved := unresolvedStyle()
		if css != "" {
			sheet, err := internalstyle.Parse(strings.NewReader(css))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			resolved = sheet.Resolve(bar.styleMeta(), unresolvedStyle())
		}
		painter := &stylePainter{}
		bar.drawStyled(&drawContext{face: face, painter: painter}, resolved)
		return painter.ops
	}

	// A 30% bar paints a full-width track and a fill up to 60 logical units;
	// the default radius is half the height, a pill.
	ops := draw(30, "", nil)
	want := []stylePaintOp{
		{kind: "rounded", rect: rect(0, 0, 200, 8), radius: 4, color: defaultTheme.sliderTrack},
		{kind: "rounded", rect: rect(0, 0, 60, 8), radius: 4, color: defaultTheme.sliderFill},
	}
	if !equalPaintOps(ops, want) {
		t.Errorf("value 30 ops = %+v, want %+v", ops, want)
	}

	// 25% and 100% pin the fill geometry at the ends.
	if ops := draw(25, "", nil); !equalPaintOps(ops, []stylePaintOp{
		{kind: "rounded", rect: rect(0, 0, 200, 8), radius: 4, color: defaultTheme.sliderTrack},
		{kind: "rounded", rect: rect(0, 0, 50, 8), radius: 4, color: defaultTheme.sliderFill},
	}) {
		t.Errorf("value 25 ops = %+v", ops)
	}
	if ops := draw(100, "", nil); !equalPaintOps(ops, []stylePaintOp{
		{kind: "rounded", rect: rect(0, 0, 200, 8), radius: 4, color: defaultTheme.sliderTrack},
		{kind: "rounded", rect: rect(0, 0, 200, 8), radius: 4, color: defaultTheme.sliderFill},
	}) {
		t.Errorf("value 100 ops = %+v", ops)
	}

	// A zero value paints the track only: an empty fill draws nothing.
	if ops := draw(0, "", nil); !equalPaintOps(ops, []stylePaintOp{
		{kind: "rounded", rect: rect(0, 0, 200, 8), radius: 4, color: defaultTheme.sliderTrack},
	}) {
		t.Errorf("value 0 ops = %+v, want track only", ops)
	}

	// The stylesheet background fills the value bar; a border draws a frame
	// around the whole bar.
	styledFill := render.Color{R: 0x40 / 255.0, G: 0x50 / 255.0, B: 0x60 / 255.0, A: 1}
	styledBorder := render.Color{R: 0x10 / 255.0, G: 0x20 / 255.0, B: 0x30 / 255.0, A: 1}
	ops = draw(50, "ProgressBar { background: #405060; border: 2px solid #102030; }", nil)
	want = []stylePaintOp{
		{kind: "rounded", rect: rect(0, 0, 200, 8), radius: 4, color: defaultTheme.sliderTrack},
		{kind: "rounded", rect: rect(0, 0, 100, 8), radius: 4, color: styledFill},
		{kind: "border", rect: rect(0, 0, 200, 8), radius: 4, width: 2, color: styledBorder},
	}
	if !equalPaintOps(ops, want) {
		t.Errorf("styled ops = %+v, want %+v", ops, want)
	}

	// Padding insets the bar.
	padded := draw(50, "ProgressBar { padding: 2px; }", nil)
	if len(padded) != 2 || padded[0].rect != rect(2, 2, 196, 4) || padded[1].rect != rect(2, 2, 98, 4) {
		t.Errorf("padded ops = %+v, want bar inset to (2,2,196,4) with half fill", padded)
	}

	// Zero-size bounds paint nothing and never panic.
	collapsed := ProgressBar(50)
	setTreeFace(collapsed, face)
	collapsed.arrange(rect(0, 0, 0, 0))
	painter := &stylePainter{}
	collapsed.draw(&drawContext{face: face, painter: painter})
	if len(painter.ops) != 0 {
		t.Errorf("zero-size progress bar painted %d ops, want 0: %+v", len(painter.ops), painter.ops)
	}
}
