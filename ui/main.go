package ui

import (
	"github.com/zhoudm1743/meltemi/internal/driver"
	"github.com/zhoudm1743/meltemi/internal/render"
	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
)

// mainWidget is the window's content surface. Every window wraps its
// content in exactly one Main, giving stylesheets a stable hook for
// window-level appearance — background, default text color and font,
// overall padding — that cascades from here into the whole tree. With a
// menu bar the root is Column(MenuBar, Main); without one Main is the
// root itself. Main always fills the window, so size declarations have no
// effect on it.
type mainWidget struct {
	child component

	id       string
	class    string
	resolved internalstyle.Resolved
	bounds   render.Rect
}

// newMainWidget wraps content as the window's Main surface; a nil content
// measures and draws empty until Window.Content installs the real tree.
func newMainWidget(content component) *mainWidget {
	return &mainWidget{child: content}
}

func (m *mainWidget) styleMeta() internalstyle.Meta {
	return internalstyle.Meta{Type: "Main", ID: m.id, Class: m.class}
}

func (m *mainWidget) setResolved(resolved internalstyle.Resolved) {
	m.resolved = resolved
}

// measure sizes the single child inside the styled padding and adds the
// padding back on every side before clamping; a Main without content
// measures its padding alone.
func (m *mainWidget) measure(constraints Constraints) Size {
	style := mainComponentStyle(m.resolved)
	if m.child == nil {
		return clampSize(Size{Width: style.padding.horizontal(), Height: style.padding.vertical()}, constraints)
	}
	inner := constraints
	inner.Min.Width = max(inner.Min.Width-style.padding.horizontal(), 0)
	inner.Min.Height = max(inner.Min.Height-style.padding.vertical(), 0)
	if inner.Max.Width > 0 {
		inner.Max.Width = max(inner.Max.Width-style.padding.horizontal(), 0)
	}
	if inner.Max.Height > 0 {
		inner.Max.Height = max(inner.Max.Height-style.padding.vertical(), 0)
	}
	size := m.child.measure(inner)
	return clampSize(Size{
		Width:  size.Width + style.padding.horizontal(),
		Height: size.Height + style.padding.vertical(),
	}, constraints)
}

// arrange fills the window bounds, insets the child by the styled padding
// and gives it the remaining rect, intersected with the bounds so
// degenerate sizes collapse instead of extending outside the window.
func (m *mainWidget) arrange(bounds render.Rect) {
	style := mainComponentStyle(m.resolved)
	m.bounds = bounds
	if m.child == nil {
		return
	}
	m.child.arrange(intersectRects(render.Rect{
		X:      bounds.X + style.padding.left,
		Y:      bounds.Y + style.padding.top,
		Width:  bounds.Width - style.padding.horizontal(),
		Height: bounds.Height - style.padding.vertical(),
	}, bounds))
}

// draw paints the surface box behind the child, then the child itself.
func (m *mainWidget) draw(ctx *drawContext) {
	drawComponentBox(ctx, m.bounds, mainComponentStyle(m.resolved))
	if m.child != nil {
		drawResolvedComponent(ctx, m.child)
	}
}

func (m *mainWidget) handleEvent(e driver.Event) (handled, redraw bool) {
	if m.child == nil {
		return false, false
	}
	return m.child.handleEvent(e)
}

func (m *mainWidget) walk(visit func(component)) {
	visit(m)
	if m.child != nil {
		m.child.walk(visit)
	}
}

func (m *mainWidget) childComponents() []component {
	if m.child == nil {
		return nil
	}
	return []component{m.child}
}

func (m *mainWidget) arrangedBounds() render.Rect { return m.bounds }

func (m *mainWidget) isUIComponent() {}

// mainComponentStyle resolves the Main surface. Padding accepts the
// shorthand and the side longhands; the rest of the box (background,
// border, opacity, text defaults) merges like any other component. Main
// fills the window regardless of measured size, so width/height
// declarations are ignored by arrange and only clamp measure.
func mainComponentStyle(resolved internalstyle.Resolved) componentStyle {
	s := defaultComponentStyle()
	s.padding = styledPadding(s.padding, resolved.Values)
	return s.merge(resolved)
}
