package ui

import (
	"math"

	"github.com/zhoudm1743/meltemi/internal/driver"
	"github.com/zhoudm1743/meltemi/internal/render"
	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
)

// Default slider metrics from the built-in theme.
const (
	sliderNaturalWidth     = 200.0
	sliderNaturalHeight    = 20.0
	sliderTrackHeight      = 4.0
	sliderThumbSize        = 16.0
	sliderThumbBorderWidth = 1.5
)

// SliderWidget is a horizontal track with a draggable thumb bound to an
// optional external *float64 that both seeds the initial value and receives
// every change made through the widget. The value always stays finite, inside
// the range and on the step grid: Range/Step normalize invalid input, and
// SetValue, pointer input and the keyboard all commit through the same
// clamp-and-quantize path. Arrow keys step by one step, Home and End jump to
// the range ends, and a click or drag anywhere on the track moves the thumb.
// The constructor is Slider, mirroring the Column/ColumnLayout split.
type SliderWidget struct {
	bounds   render.Rect
	id       string
	class    string
	resolved internalstyle.Resolved

	min, max float64
	step     float64
	value    float64
	binding  *float64
	enabled  bool

	onChange func(float64)

	hover   bool
	pressed bool // a left press armed the drag: moves commit until the release
	focused bool
}

// Slider creates an enabled slider on the default range 0-100 with step 1,
// bound to value. A nil value creates an unbound slider starting at the range
// minimum. A non-nil binding is normalized on the way in, so NaN and
// infinities seed a finite in-range value. Direct writes through the pointer
// do not notify the component; use SetValue to synchronize both explicitly.
func Slider(value *float64) *SliderWidget {
	s := &SliderWidget{min: 0, max: 100, step: 1, enabled: true, binding: value}
	if value != nil {
		s.value = s.quantize(*value)
	}
	return s
}

// ID sets the stylesheet ID selector metadata and returns the slider.
func (s *SliderWidget) ID(value string) *SliderWidget {
	s.id = value
	return s
}

// Class sets the stylesheet class selector metadata and returns the slider.
func (s *SliderWidget) Class(value string) *SliderWidget {
	s.class = value
	return s
}

func (s *SliderWidget) styleMeta() internalstyle.Meta {
	return internalstyle.Meta{
		Type: "Slider", ID: s.id, Class: s.class,
		Hover: s.hover, Focus: s.focused, Disabled: !s.enabled,
		Pressed: s.pressed,
	}
}

func (s *SliderWidget) setResolved(resolved internalstyle.Resolved) {
	s.resolved = resolved
}

// Value returns the current slider value. It is always finite, inside the
// range and on the step grid.
func (s *SliderWidget) Value() float64 {
	return s.value
}

// SetValue clamps and quantizes the input and, only when the stored value
// actually changes, synchronizes a non-nil binding pointer and runs the
// change handler. The value and binding are updated before the handler runs,
// so a handler that reenters SetValue sees the already-committed state.
func (s *SliderWidget) SetValue(value float64) {
	quantized := s.quantize(value)
	if s.value == quantized {
		return
	}
	s.value = quantized
	if s.binding != nil {
		*s.binding = quantized
	}
	if s.onChange != nil {
		s.onChange(quantized)
	}
}

// Range replaces the value range, normalizing invalid input: a non-finite end
// falls back to the default (0 for the minimum, 100 for the maximum), a
// reversed range swaps into ascending order, and an equal range collapses the
// slider to that single point. The current value re-clamps and re-quantizes;
// when that moves the value, a non-nil binding is synchronized. OnChange does
// not fire for the adjustment.
func (s *SliderWidget) Range(min, max float64) *SliderWidget {
	if !isFinite(min) {
		min = 0
	}
	if !isFinite(max) {
		max = 100
	}
	if min > max {
		min, max = max, min
	}
	s.min, s.max = min, max
	s.requantizeQuiet()
	return s
}

// Step replaces the quantization step, normalizing a non-finite or
// non-positive step to the default 1. The current value re-quantizes; when
// that moves the value, a non-nil binding is synchronized. OnChange does not
// fire for the adjustment.
func (s *SliderWidget) Step(step float64) *SliderWidget {
	if !isFinite(step) || step <= 0 {
		step = 1
	}
	s.step = step
	s.requantizeQuiet()
	return s
}

// requantizeQuiet re-clamps and re-quantizes the stored value after a
// configuration change (Range or Step) and synchronizes a non-nil binding
// when the value actually moves. It never fires OnChange: a configuration
// change must not look like a user edit, and when the value is unchanged a
// directly-written binding is left alone.
func (s *SliderWidget) requantizeQuiet() {
	quantized := s.quantize(s.value)
	if quantized == s.value {
		return
	}
	s.value = quantized
	if s.binding != nil {
		*s.binding = quantized
	}
}

// Enabled reports whether the slider reacts to input.
func (s *SliderWidget) Enabled() bool {
	return s.enabled
}

// SetEnabled toggles input. Disabling drops the transient hover, pressed and
// focused state, so an in-flight drag cannot commit later and a disabled
// slider never keeps drawing its focus ring; the event router re-validates
// its focus on the next key event.
func (s *SliderWidget) SetEnabled(enabled bool) {
	if s.enabled == enabled {
		return
	}
	s.enabled = enabled
	if !enabled {
		s.hover = false
		s.pressed = false
		s.focused = false
	}
}

// OnChange sets the handler SetValue and the input paths run when the value
// actually changes, and returns the slider for chaining. A nil handler makes
// changes quiet.
func (s *SliderWidget) OnChange(fn func(float64)) *SliderWidget {
	s.onChange = fn
	return s
}

// isFinite reports whether v is neither NaN nor an infinity.
func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

// quantize clamps v into the range and snaps it to the nearest step counted
// from the range minimum, rounding halves away from zero. NaN and negative
// infinity fall to the minimum, positive infinity to the maximum. A collapsed
// range (min == max) holds every value at that point. The result is
// deterministic: the same input always produces the same stored float, so
// change detection by equality is exact.
func (s *SliderWidget) quantize(v float64) float64 {
	switch {
	case math.IsNaN(v) || math.IsInf(v, -1):
		v = s.min
	case math.IsInf(v, 1):
		v = s.max
	}
	if v < s.min {
		v = s.min
	}
	if v > s.max {
		v = s.max
	}
	if s.max == s.min {
		return s.min
	}
	q := s.min + math.Round((v-s.min)/s.step)*s.step
	if q < s.min {
		q = s.min
	}
	if q > s.max {
		q = s.max
	}
	return q
}

// fraction reports where the value sits in the range as 0..1. A collapsed
// range parks the thumb at the start.
func (s *SliderWidget) fraction() float64 {
	if s.max <= s.min {
		return 0
	}
	f := (s.value - s.min) / (s.max - s.min)
	if f < 0 {
		return 0
	}
	if f > 1 {
		return 1
	}
	return f
}

// contentRect insets the arranged bounds by padding only: the thumb ring is
// styled by the border values but, as with Checkbox and RadioGroup, they do
// not consume layout space.
func (s *SliderWidget) contentRect(style componentStyle) render.Rect {
	return intersectRects(render.Rect{
		X:      s.bounds.X + style.padding.left,
		Y:      s.bounds.Y + style.padding.top,
		Width:  s.bounds.Width - style.padding.horizontal(),
		Height: s.bounds.Height - style.padding.vertical(),
	}, s.bounds)
}

// thumbCenterX maps the current fraction onto the pixel row, inset by half
// the thumb size so the whole thumb stays inside the content rect at both
// range ends.
func (s *SliderWidget) thumbCenterX(content render.Rect) float64 {
	travel := max(content.Width-sliderThumbSize, 0)
	return content.X + sliderThumbSize/2 + s.fraction()*travel
}

// valueAt maps a pointer x onto the step grid through the same inset travel
// the thumb draws on, clamped to the range ends, so click, drag and keyboard
// all quantize identically. Without travel every position yields the range
// minimum.
func (s *SliderWidget) valueAt(x float64, content render.Rect) float64 {
	travel := content.Width - sliderThumbSize
	if travel <= 0 {
		return s.quantize(s.min)
	}
	f := (x - (content.X + sliderThumbSize/2)) / travel
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	return s.quantize(s.min + f*(s.max-s.min))
}

// measure returns the resolved natural size — 200x20 plus padding — clamped
// to the constraints.
func (s *SliderWidget) measure(constraints Constraints) Size {
	return s.measureStyled(constraints, s.resolved)
}

func (s *SliderWidget) arrange(bounds render.Rect) {
	s.bounds = bounds
}

// draw paints the slider with its resolved style.
func (s *SliderWidget) draw(ctx *drawContext) {
	s.drawStyled(ctx, s.resolved)
}

// drawWithStyle paints the track, the value fill up to the thumb center, the
// thumb and the thumb ring. The fill nub under the thumb at the range minimum
// is covered by the thumb itself. Every rect is intersected with the content
// rect, so degenerate bounds collapse instead of painting outside.
func (s *SliderWidget) drawWithStyle(ctx *drawContext, style componentStyle) {
	content := s.contentRect(style)
	if content.Width <= 0 || content.Height <= 0 {
		return
	}

	trackHeight := min(sliderTrackHeight, content.Height)
	track := intersectRects(render.Rect{
		X:      content.X,
		Y:      content.Y + (content.Height-trackHeight)/2,
		Width:  content.Width,
		Height: trackHeight,
	}, content)
	if track.Width > 0 && track.Height > 0 {
		ctx.DrawRoundedRect(track, s.trackColor(defaultTheme), track.Height/2)
	}

	centerX := s.thumbCenterX(content)
	fill := intersectRects(render.Rect{
		X:      content.X,
		Y:      track.Y,
		Width:  centerX - content.X,
		Height: track.Height,
	}, content)
	if fill.Width > 0 && fill.Height > 0 {
		ctx.DrawRoundedRect(fill, s.fillColor(defaultTheme), track.Height/2)
	}

	thumbSize := min(sliderThumbSize, content.Height)
	thumbRadius := style.borderRadius
	if thumbRadius <= 0 {
		thumbRadius = thumbSize / 2
	}
	thumb := intersectRects(render.Rect{
		X:      centerX - thumbSize/2,
		Y:      content.Y + (content.Height-thumbSize)/2,
		Width:  thumbSize,
		Height: thumbSize,
	}, content)
	if thumb.Width <= 0 || thumb.Height <= 0 {
		return
	}
	ctx.DrawRoundedRect(thumb, style.background, thumbRadius)
	borderColor := style.borderColor
	if s.focused && s.enabled && !style.borderColorStyled {
		borderColor = defaultTheme.focusBorder
	}
	ctx.DrawRoundedBorder(thumb, borderColor, thumbRadius, style.borderWidth)
}

// trackColor selects the theme track fill by state: disabled first.
func (s *SliderWidget) trackColor(theme *theme) render.Color {
	if !s.enabled {
		return theme.sliderTrackDisabled
	}
	return theme.sliderTrack
}

// fillColor selects the theme value fill by state: disabled first, then the
// accent.
func (s *SliderWidget) fillColor(theme *theme) render.Color {
	if !s.enabled {
		return theme.sliderFillDisabled
	}
	return theme.sliderFill
}

// handleEvent implements the input half of slider behavior for events aimed
// at it by the event router: hover follows moves, a left press inside arms
// the drag and commits the pressed position, moves while armed drag the
// thumb — clamped, so a captured pointer outside the bounds still lands on
// the range ends — and the matching release ends the drag. Arrow keys step,
// Home and End jump. A disabled slider is fully inert.
func (s *SliderWidget) handleEvent(e driver.Event) (handled, redraw bool) {
	if !s.enabled {
		return false, false
	}
	switch e.Kind {
	case driver.EventMouseMove:
		inside := s.contains(e.Position)
		changed := s.hover != inside
		s.hover = inside
		if s.pressed {
			style := sliderComponentStyle(s, s.resolved)
			if quantized := s.valueAt(e.Position.X, s.contentRect(style)); quantized != s.value {
				s.SetValue(quantized)
				changed = true
			}
		}
		return true, changed
	case driver.EventMouseButton:
		if e.Button != driver.MouseButtonLeft {
			return false, false
		}
		switch e.Action {
		case driver.ActionPress:
			if !s.contains(e.Position) {
				return false, false
			}
			changed := !s.pressed
			s.pressed = true
			style := sliderComponentStyle(s, s.resolved)
			if quantized := s.valueAt(e.Position.X, s.contentRect(style)); quantized != s.value {
				s.SetValue(quantized)
				changed = true
			}
			return true, changed
		case driver.ActionRelease:
			if !s.pressed {
				return false, false
			}
			s.pressed = false
			return true, true
		}
	case driver.EventCursorLeave:
		if !s.hover {
			return false, false
		}
		s.hover = false
		return true, true
	case driver.EventKey:
		if !s.focused || (e.Action != driver.ActionPress && e.Action != driver.ActionRepeat) {
			return false, false
		}
		return s.handleKey(e.Key)
	}
	return false, false
}

// handleKey steps the value by one step with Left and Down (down) and Right
// and Up (up), and jumps to the range ends with Home and End, committing
// through SetValue so binding and handler fire exactly as for pointer input.
// A key that cannot move the value is still handled, but redraws nothing.
func (s *SliderWidget) handleKey(key driver.Key) (handled, redraw bool) {
	var next float64
	switch key {
	case driver.KeyLeft, driver.KeyDown:
		next = s.value - s.step
	case driver.KeyRight, driver.KeyUp:
		next = s.value + s.step
	case driver.KeyHome:
		next = s.min
	case driver.KeyEnd:
		next = s.max
	default:
		return false, false
	}
	quantized := s.quantize(next)
	if quantized == s.value {
		return true, false
	}
	s.SetValue(quantized)
	return true, true
}

func (s *SliderWidget) walk(visit func(component)) {
	visit(s)
}

func (s *SliderWidget) isUIComponent() {}

// arrangedBounds returns the rect recorded by the last arrange.
func (s *SliderWidget) arrangedBounds() render.Rect { return s.bounds }

func (s *SliderWidget) acceptsPointer() bool { return true }

// contains reports whether p lies inside the arranged bounds. Zero-size
// bounds contain nothing, so a collapsed slider never receives input.
func (s *SliderWidget) contains(p driver.Point) bool {
	return boundsContain(s.bounds, p)
}

// focusable reports whether the slider may take focus: never while disabled.
func (s *SliderWidget) focusable() bool {
	return s.enabled
}

func (s *SliderWidget) isFocused() bool { return s.focused }

func (s *SliderWidget) setFocused(focused bool) {
	s.focused = focused
}

// clearHover drops the hover state when the router moves the cursor
// elsewhere; it reports whether hover was set so the caller knows whether a
// repaint is due.
func (s *SliderWidget) clearHover() (wasHovered bool) {
	wasHovered = s.hover
	s.hover = false
	return wasHovered
}
