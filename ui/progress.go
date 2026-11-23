package ui

import (
	"math"

	"github.com/zhoudm1743/meltemi/internal/driver"
	"github.com/zhoudm1743/meltemi/internal/render"
	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
)

// Default progress bar metrics from the built-in theme.
const (
	progressNaturalWidth  = 200.0
	progressNaturalHeight = 8.0
)

// ProgressBarWidget is a non-interactive horizontal bar showing a completion
// fraction between 0 and 100: a track and a value fill, with no thumb and no
// input of any kind. The value always stays finite and inside 0-100; NaN and
// negative infinity normalize to 0, positive infinity to 100. The constructor
// is ProgressBar.
type ProgressBarWidget struct {
	bounds   render.Rect
	id       string
	class    string
	resolved internalstyle.Resolved

	value float64
}

// ProgressBar creates a progress bar showing the given value, normalized into
// 0-100 on the way in.
func ProgressBar(value float64) *ProgressBarWidget {
	return &ProgressBarWidget{value: normalizeProgress(value)}
}

// normalizeProgress clamps a progress value into 0-100: NaN and negative
// infinity fall to 0, positive infinity clamps to 100.
func normalizeProgress(value float64) float64 {
	switch {
	case math.IsNaN(value):
		return 0
	case value < 0:
		return 0
	case value > 100:
		return 100
	default:
		return value
	}
}

// ID sets the stylesheet ID selector metadata and returns the progress bar.
func (p *ProgressBarWidget) ID(value string) *ProgressBarWidget {
	p.id = value
	return p
}

// Class sets the stylesheet class selector metadata and returns the progress
// bar.
func (p *ProgressBarWidget) Class(value string) *ProgressBarWidget {
	p.class = value
	return p
}

func (p *ProgressBarWidget) styleMeta() internalstyle.Meta {
	return internalstyle.Meta{Type: "ProgressBar", ID: p.id, Class: p.class}
}

func (p *ProgressBarWidget) setResolved(resolved internalstyle.Resolved) {
	p.resolved = resolved
}

// Value returns the current progress, always finite and inside 0-100.
func (p *ProgressBarWidget) Value() float64 {
	return p.value
}

// SetValue replaces the progress with the same normalization the constructor
// applies.
func (p *ProgressBarWidget) SetValue(value float64) {
	p.value = normalizeProgress(value)
}

// measure returns the resolved natural size — 200x8 plus padding — clamped to
// the constraints.
func (p *ProgressBarWidget) measure(constraints Constraints) Size {
	return p.measureStyled(constraints, p.resolved)
}

func (p *ProgressBarWidget) arrange(bounds render.Rect) {
	p.bounds = bounds
}

// draw paints the progress bar with its resolved style.
func (p *ProgressBarWidget) draw(ctx *drawContext) {
	p.drawStyled(ctx, p.resolved)
}

// drawWithStyle paints the full-width track, the value fill on top of it and
// an optional frame. The default radius is half the bar height, a pill; a
// stylesheet border-radius overrides it for the track, the fill and the
// frame alike. Degenerate bounds collapse instead of painting outside.
func (p *ProgressBarWidget) drawWithStyle(ctx *drawContext, style componentStyle) {
	content := intersectRects(render.Rect{
		X:      p.bounds.X + style.padding.left,
		Y:      p.bounds.Y + style.padding.top,
		Width:  p.bounds.Width - style.padding.horizontal(),
		Height: p.bounds.Height - style.padding.vertical(),
	}, p.bounds)
	if content.Width <= 0 || content.Height <= 0 {
		return
	}
	radius := style.borderRadius
	if radius <= 0 {
		radius = content.Height / 2
	}
	ctx.DrawRoundedRect(content, defaultTheme.sliderTrack, radius)
	if fill := intersectRects(render.Rect{
		X:      content.X,
		Y:      content.Y,
		Width:  content.Width * p.value / 100,
		Height: content.Height,
	}, content); fill.Width > 0 && fill.Height > 0 {
		ctx.DrawRoundedRect(fill, style.background, radius)
	}
	if style.borderWidth > 0 {
		ctx.DrawRoundedBorder(content, style.borderColor, radius, style.borderWidth)
	}
}

// handleEvent consumes nothing: a progress bar never interacts.
func (p *ProgressBarWidget) handleEvent(driver.Event) (handled, redraw bool) {
	return false, false
}

func (p *ProgressBarWidget) walk(visit func(component)) {
	visit(p)
}

func (p *ProgressBarWidget) isUIComponent() {}
