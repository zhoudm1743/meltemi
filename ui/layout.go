package ui

import (
	"strings"

	"github.com/zhoudm1743/meltemi/internal/render"
	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
)

// Size is the width and height of a component in logical units.
type Size struct {
	Width  float64
	Height float64
}

// Point is a window-relative position in logical units, with the origin at
// the top-left of the window.
type Point struct {
	X float64
	Y float64
}

// Rect is a window-relative rectangle in logical units with the origin at
// the top-left of the window.
type Rect struct {
	X      float64
	Y      float64
	Width  float64
	Height float64
}

// Constraints bound the size a component may measure into. A zero Max
// dimension leaves that direction unbounded. Min is always satisfied, so
// a conflicting Min wins over Max.
type Constraints struct {
	Min, Max Size
}

// clampSize constrains a measured size to the limits. Max is applied
// first with zero meaning unbounded; Min is applied last so a minimum is
// never undercut.
func clampSize(size Size, c Constraints) Size {
	if c.Max.Width > 0 {
		size.Width = min(size.Width, c.Max.Width)
	}
	if c.Max.Height > 0 {
		size.Height = min(size.Height, c.Max.Height)
	}
	size.Width = max(size.Width, c.Min.Width)
	size.Height = max(size.Height, c.Min.Height)
	return size
}

// deflate narrows constraints by a uniform padding on every side, used to
// measure the children inside a padded container. Zero Max stays
// unbounded; it cannot express a bounded space of zero, so callers that
// need that distinction enforce it on measured results via contentSpace.
func deflate(c Constraints, padding float64) Constraints {
	c.Min.Width = max(c.Min.Width-2*padding, 0)
	c.Min.Height = max(c.Min.Height-2*padding, 0)
	if c.Max.Width > 0 {
		c.Max.Width = max(c.Max.Width-2*padding, 0)
	}
	if c.Max.Height > 0 {
		c.Max.Height = max(c.Max.Height-2*padding, 0)
	}
	return c
}

// contentSpace is the space left inside a container's padding for its
// children. A finite parent Max stays bounded even when the padding
// consumes it entirely, so "bounded with no room" never degrades into
// the unbounded zero Max of the public Constraints.
type contentSpace struct {
	width, height               float64
	boundedWidth, boundedHeight bool
}

// measureSpace derives the children's content space from the parent
// constraints and a uniform padding.
func measureSpace(c Constraints, padding float64) contentSpace {
	var s contentSpace
	if c.Max.Width > 0 {
		s.boundedWidth = true
		s.width = c.Max.Width - 2*padding
	}
	if c.Max.Height > 0 {
		s.boundedHeight = true
		s.height = c.Max.Height - 2*padding
	}
	return s
}

// isSpacerComponent reports whether c is a Spacer widget. Row and Column
// use it to split their leftover main-axis space among their direct
// Spacer children.
func isSpacerComponent(c component) bool {
	_, ok := c.(*SpacerWidget)
	return ok
}

// marginWidth is one margin side: a fixed length or auto, which absorbs
// free space during the container's arrange pass.
type marginWidth struct {
	size float64
	auto bool
}

// margins is the per-side margin box of a component. Auto sides carry no
// fixed size; the container that arranges the component resolves them
// against the free space of its content box.
type margins struct {
	top, right, bottom, left marginWidth
}

// horizontal and vertical are the fixed margin sizes of each axis; auto
// sides contribute nothing until the arrange pass resolves them.
func (m margins) horizontal() float64 { return m.left.size + m.right.size }
func (m margins) vertical() float64   { return m.top.size + m.bottom.size }

// splitH divides free cross space between the horizontal auto sides: both
// auto take half each, one auto side takes all, and with no auto side the
// space stays untouched. Negative free space yields zero — auto margins
// absorb space but never shrink a component.
func (m margins) splitH(free float64) (left, right float64) {
	if free <= 0 {
		return 0, 0
	}
	switch {
	case m.left.auto && m.right.auto:
		return free / 2, free / 2
	case m.left.auto:
		return free, 0
	case m.right.auto:
		return 0, free
	}
	return 0, 0
}

// splitV is splitH on the vertical axis.
func (m margins) splitV(free float64) (top, bottom float64) {
	if free <= 0 {
		return 0, 0
	}
	switch {
	case m.top.auto && m.bottom.auto:
		return free / 2, free / 2
	case m.top.auto:
		return free, 0
	case m.bottom.auto:
		return 0, free
	}
	return 0, 0
}

// expandMargin expands the 1-4 value margin shorthand the way CSS does.
func expandMargin(values []internalstyle.MarginWidth) margins {
	a := marginWidthOf(values[0])
	if len(values) == 1 {
		return margins{a, a, a, a}
	}
	b := marginWidthOf(values[1])
	if len(values) == 2 {
		return margins{a, b, a, b}
	}
	c := marginWidthOf(values[2])
	if len(values) == 3 {
		return margins{a, b, c, b}
	}
	return margins{a, b, c, marginWidthOf(values[3])}
}

// marginWidthOf converts a parsed stylesheet margin side to the layout
// package's margin side.
func marginWidthOf(side internalstyle.MarginWidth) marginWidth {
	return marginWidth{size: side.Value, auto: side.Auto}
}

// marginSideOf parses one already validated margin longhand; a value that
// fails to parse falls back to zero instead of failing the layout pass.
func marginSideOf(raw string) marginWidth {
	side, err := internalstyle.ParseMarginWidth(raw)
	if err != nil {
		return marginWidth{}
	}
	return marginWidth{size: side.Value, auto: side.Auto}
}

// marginOf resolves the margin shorthand plus the four side longhands of a
// component's stylesheet values into its margin box. The shorthand resets
// all four sides; a longhand overrides just its side. Auto sides absorb
// free space in the arranging container (Column/Row); containers without
// a distribution pass (Stack, Scroll) treat auto as zero.
func marginOf(values map[string]string) margins {
	var m margins
	if raw := values["margin"]; raw != "" {
		if sides, err := internalstyle.ParseMargin(raw); err == nil {
			m = expandMargin(sides)
		}
	}
	if raw := values["margin-top"]; raw != "" {
		m.top = marginSideOf(raw)
	}
	if raw := values["margin-right"]; raw != "" {
		m.right = marginSideOf(raw)
	}
	if raw := values["margin-bottom"]; raw != "" {
		m.bottom = marginSideOf(raw)
	}
	if raw := values["margin-left"]; raw != "" {
		m.left = marginSideOf(raw)
	}
	return m
}

// alignItemsOf reads a container's cross-axis alignment; the empty string
// means stretch, the default that fills the cross axis.
func alignItemsOf(values map[string]string) string {
	return strings.ToLower(values["align-items"])
}

// alignSelfOf reads a child's cross-axis alignment override; the empty
// string defers to the container's align-items.
func alignSelfOf(values map[string]string) string {
	return strings.ToLower(values["align-self"])
}

// justifyContentOf reads a container's main-axis distribution; the empty
// string means start, the default that stacks from the beginning.
func justifyContentOf(values map[string]string) string {
	return strings.ToLower(values["justify-content"])
}

// intersectRects returns the intersection of a and b. When the rects do
// not overlap, the result degenerates to a zero-size rect at the top-left
// of a clamped into b, so even an empty intersection stays inside b.
func intersectRects(a, b render.Rect) render.Rect {
	x := max(a.X, b.X)
	y := max(a.Y, b.Y)
	right := min(a.X+a.Width, b.X+b.Width)
	bottom := min(a.Y+a.Height, b.Y+b.Height)
	if right < x || bottom < y {
		return render.Rect{
			X:      min(max(a.X, b.X), b.X+b.Width),
			Y:      min(max(a.Y, b.Y), b.Y+b.Height),
			Width:  0,
			Height: 0,
		}
	}
	return render.Rect{X: x, Y: y, Width: right - x, Height: bottom - y}
}
