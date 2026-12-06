package ui

import (
	"github.com/zhoudm1743/meltemi/internal/driver"
	"github.com/zhoudm1743/meltemi/internal/render"
	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
	"github.com/zhoudm1743/meltemi/internal/text"
)

const (
	// treeRowHeight is the fixed row height in logical units.
	treeRowHeight = 28.0
	// treeIndent is the horizontal indent per depth level.
	treeIndent = 16.0
	// treeDisclosureWidth is the glyph gutter before every title.
	treeDisclosureWidth = 16.0
	// treeNaturalWidth is the minimum natural width of a tree.
	treeNaturalWidth = 200.0
)

// TreeNode is one node of a Tree. Children are shown when the node is
// expanded; leaves toggle nothing. The node tree is UI-thread confined like
// every other component.
type TreeNode struct {
	Text     string
	Children []*TreeNode

	expanded bool
}

// NewTreeNode creates a node with the given title and children.
func NewTreeNode(text string, children ...*TreeNode) *TreeNode {
	return &TreeNode{Text: text, Children: children}
}

// Add appends children to the node and returns the node for chaining.
func (n *TreeNode) Add(children ...*TreeNode) *TreeNode {
	n.Children = append(n.Children, children...)
	return n
}

// SetExpanded sets the expansion state and returns the node for chaining.
// A widget showing this node must be refreshed (or toggled through it) to
// rebuild its visible rows.
func (n *TreeNode) SetExpanded(expanded bool) *TreeNode {
	n.expanded = expanded
	return n
}

// Expanded reports whether the node shows its children.
func (n *TreeNode) Expanded() bool {
	return n.expanded
}

// SetText replaces the node title and returns the node for chaining.
func (n *TreeNode) SetText(value string) *TreeNode {
	n.Text = value
	return n
}

// HasChildren reports whether the node has children to expand.
func (n *TreeNode) HasChildren() bool {
	return len(n.Children) > 0
}

// treeRow is one visible flattened row.
type treeRow struct {
	node  *TreeNode
	depth int
}

// TreeWidget is a vertically virtualized tree view. The root node is a
// virtual container: only its children are drawn, and a child's children
// appear when the child is expanded. Rows have a fixed height, so only the
// viewport rows are drawn and hit-tested. The "+"/"-" gutter toggles
// expansion; clicking a row selects it.
type TreeWidget struct {
	root     *TreeNode
	flat     []treeRow
	selected *TreeNode
	enabled  bool
	focused  bool
	hover    int // hovered flat row index, -1 when off every row
	pressed  bool

	bounds  render.Rect
	scrollY float64
	face    *text.Face
	blocks  map[*TreeNode]*textBlock

	id       string
	class    string
	resolved internalstyle.Resolved
	onSelect func(*TreeNode)
}

// Tree creates an enabled tree showing the children of root. A nil root
// yields an empty tree.
func Tree(root *TreeNode) *TreeWidget {
	tree := &TreeWidget{enabled: true, hover: -1, blocks: make(map[*TreeNode]*textBlock)}
	tree.SetRoot(root)
	return tree
}

// SetRoot replaces the virtual root and rebuilds the visible rows. The
// current selection is dropped.
func (t *TreeWidget) SetRoot(root *TreeNode) {
	t.root = root
	t.selected = nil
	t.rebuildFlat()
}

// Root returns the virtual root node.
func (t *TreeWidget) Root() *TreeNode {
	return t.root
}

// Refresh rebuilds the visible rows after the node tree changed outside
// the widget (for example TreeNode.SetExpanded or Add).
func (t *TreeWidget) Refresh() {
	t.rebuildFlat()
}

// rebuildFlat flattens the visible nodes depth first: root children in
// order, descending into expanded nodes.
func (t *TreeWidget) rebuildFlat() {
	t.flat = t.flat[:0]
	if t.root != nil {
		t.appendVisible(t.root, 0)
	}
	if t.hover >= len(t.flat) {
		t.hover = -1
	}
	t.clampScrollTo(t.contentRect())
}

func (t *TreeWidget) appendVisible(parent *TreeNode, depth int) {
	for _, child := range parent.Children {
		if child == nil {
			continue
		}
		t.flat = append(t.flat, treeRow{node: child, depth: depth})
		if child.expanded {
			t.appendVisible(child, depth+1)
		}
	}
}

// Selected returns the selected node, or nil.
func (t *TreeWidget) Selected() *TreeNode {
	return t.selected
}

// SetSelected selects a node, expanding its ancestors so it becomes
// visible, scrolling it into view and running the handler when the
// selection changes. A nil node clears the selection; a node outside the
// tree is ignored.
func (t *TreeWidget) SetSelected(node *TreeNode) {
	if node != nil {
		path, ok := findTreePath(t.root, node)
		if !ok {
			return
		}
		// Expand every ancestor so the node is on screen; the node itself
		// keeps its own expansion state.
		for _, ancestor := range path[:len(path)-1] {
			ancestor.expanded = true
		}
		t.rebuildFlat()
	}
	if t.selected == node {
		return
	}
	t.selected = node
	if index := t.rowIndexOf(node); index >= 0 {
		t.ensureVisible(index)
	}
	if t.onSelect != nil {
		t.onSelect(node)
	}
}

// findTreePath returns the chain from the virtual root (excluded) through
// node, or false when node is not part of the tree.
func findTreePath(root, node *TreeNode) ([]*TreeNode, bool) {
	if root == nil || node == nil {
		return nil, false
	}
	for _, child := range root.Children {
		if child == nil {
			continue
		}
		if child == node {
			return []*TreeNode{node}, true
		}
		if path, ok := findTreePath(child, node); ok {
			return append([]*TreeNode{child}, path...), true
		}
	}
	return nil, false
}

// OnSelect installs the node selection callback and returns the tree.
func (t *TreeWidget) OnSelect(fn func(*TreeNode)) *TreeWidget {
	t.onSelect = fn
	return t
}

// Enabled reports whether the tree accepts input.
func (t *TreeWidget) Enabled() bool {
	return t.enabled
}

// SetEnabled toggles the disabled state; a disabled tree is inert.
func (t *TreeWidget) SetEnabled(enabled bool) {
	if t.enabled == enabled {
		return
	}
	t.enabled = enabled
	if !enabled {
		t.hover = -1
		t.pressed = false
	}
}

func (t *TreeWidget) contentRect() render.Rect {
	return styleContentRect(t.bounds, treeComponentStyle(t, t.resolved))
}

func (t *TreeWidget) rowIndexOf(node *TreeNode) int {
	for i, row := range t.flat {
		if row.node == node {
			return i
		}
	}
	return -1
}

func (t *TreeWidget) maxScroll(content render.Rect) float64 {
	return max(0, float64(len(t.flat))*treeRowHeight-content.Height)
}

func (t *TreeWidget) clampScrollTo(content render.Rect) {
	if content.Height <= 0 {
		t.scrollY = 0
		return
	}
	t.scrollY = min(max(t.scrollY, 0), t.maxScroll(content))
}

func (t *TreeWidget) ensureVisible(index int) {
	content := t.contentRect()
	if index < 0 || content.Height <= 0 {
		return
	}
	top := float64(index) * treeRowHeight
	bottom := top + treeRowHeight
	if top < t.scrollY {
		t.scrollY = top
	}
	if bottom > t.scrollY+content.Height {
		t.scrollY = bottom - content.Height
	}
	t.clampScrollTo(content)
}

// rowAt maps a point to the flat row index under it, or -1.
func (t *TreeWidget) rowAt(p driver.Point) int {
	content := t.contentRect()
	if p.X < content.X || p.X >= content.X+content.Width ||
		p.Y < content.Y || p.Y >= content.Y+content.Height {
		return -1
	}
	index := int((p.Y - content.Y + t.scrollY) / treeRowHeight)
	if index < 0 || index >= len(t.flat) {
		return -1
	}
	return index
}

// toggleAt reports whether the point lands on the disclosure gutter of a
// row with children, and returns its flat index.
func (t *TreeWidget) disclosureAt(p driver.Point) (int, bool) {
	index := t.rowAt(p)
	if index < 0 {
		return -1, false
	}
	row := t.flat[index]
	if !row.node.HasChildren() {
		return -1, false
	}
	content := t.contentRect()
	gutterX := content.X + float64(row.depth)*treeIndent
	if p.X >= gutterX && p.X < gutterX+treeDisclosureWidth {
		return index, true
	}
	return -1, false
}

func (t *TreeWidget) toggleExpanded(index int) {
	if index < 0 || index >= len(t.flat) {
		return
	}
	node := t.flat[index].node
	if !node.HasChildren() {
		return
	}
	node.expanded = !node.expanded
	t.rebuildFlat()
}

func (t *TreeWidget) block(node *TreeNode) *textBlock {
	if block, ok := t.blocks[node]; ok {
		block.setText(node.Text)
		return block
	}
	block := &textBlock{text: node.Text, face: t.face}
	t.blocks[node] = block
	return block
}

func (t *TreeWidget) measure(constraints Constraints) Size {
	return t.measureStyled(constraints, t.resolved)
}

func (t *TreeWidget) arrange(bounds render.Rect) {
	t.bounds = bounds
	t.clampScrollTo(t.contentRect())
}

func (t *TreeWidget) draw(ctx *drawContext) {
	t.drawStyled(ctx, t.resolved)
}

// drawWithStyle paints the box, the visible rows with their indentation,
// the disclosure gutter and the selection highlight, clipped to the
// content rect.
func (t *TreeWidget) drawWithStyle(ctx *drawContext, style componentStyle) {
	if t.bounds.Width <= 0 || t.bounds.Height <= 0 {
		return
	}
	box := style
	if t.focused && t.enabled && !box.borderColorStyled {
		box.borderColor = defaultTheme.focusBorder
	}
	drawComponentBox(ctx, t.bounds, box)
	content := styleContentRect(t.bounds, box)
	if content.Width <= 0 || content.Height <= 0 {
		return
	}
	t.clampScrollTo(content)

	ctx.SetClip(content)
	first := max(0, int(t.scrollY/treeRowHeight))
	last := min(len(t.flat)-1, int((t.scrollY+content.Height)/treeRowHeight))
	for index := first; index <= last; index++ {
		row := t.flat[index]
		rowY := content.Y + float64(index)*treeRowHeight - t.scrollY
		rowRect := render.Rect{X: content.X, Y: rowY, Width: content.Width, Height: treeRowHeight}
		if row.node == t.selected {
			ctx.DrawRect(rowRect, box.selection)
		}
		gutterX := content.X + float64(row.depth)*treeIndent
		if row.node.HasChildren() {
			symbol := "+"
			if row.node.expanded {
				symbol = "-"
			}
			disclosure := textBlock{text: symbol, face: t.face}
			bitmap := disclosure.rasterize()
			if bitmap.Width != 0 || bitmap.Height != 0 {
				ctx.DrawText(symbol, driver.Point{
					X: gutterX + (treeDisclosureWidth-float64(bitmap.Width))/2,
					Y: rowY + (treeRowHeight-float64(bitmap.Height))/2,
				}, box.text, disclosure.face)
			}
		}
		block := t.block(row.node)
		if bitmap := block.rasterize(); bitmap.Width != 0 || bitmap.Height != 0 {
			ctx.DrawText(block.text, driver.Point{
				X: gutterX + treeDisclosureWidth,
				Y: rowY + (treeRowHeight-float64(bitmap.Height))/2,
			}, box.text, block.face)
		}
	}
	ctx.ClearClip()

	if t.focused && t.enabled && !box.borderStyled && box.borderRadius <= 0 {
		for _, strip := range focusStrips(t.bounds, focusBorderWidth) {
			ctx.DrawRect(strip, defaultTheme.focusBorder)
		}
	}
}

// handleEvent implements hover tracking, disclosure toggling, click
// selection and keyboard navigation. A disabled tree is fully inert.
func (t *TreeWidget) handleEvent(e driver.Event) (handled, redraw bool) {
	if !t.enabled {
		return false, false
	}
	switch e.Kind {
	case driver.EventMouseMove:
		row := t.rowAt(e.Position)
		changed := row != t.hover
		t.hover = row
		return true, changed
	case driver.EventMouseButton:
		if e.Button != driver.MouseButtonLeft {
			return false, false
		}
		switch e.Action {
		case driver.ActionPress:
			if index, ok := t.disclosureAt(e.Position); ok {
				t.pressed = true
				t.toggleExpanded(index)
				return true, true
			}
			index := t.rowAt(e.Position)
			if index < 0 {
				return false, false
			}
			t.pressed = true
			t.SetSelected(t.flat[index].node)
			return true, true
		case driver.ActionRelease:
			if !t.pressed {
				return false, false
			}
			t.pressed = false
			return true, true
		}
		return false, false
	case driver.EventKey:
		if !t.focused {
			return false, false
		}
		if e.Action != driver.ActionPress && e.Action != driver.ActionRepeat {
			return false, false
		}
		return t.handleKey(e.Key)
	}
	return false, false
}

// handleKey navigates the visible rows: Up/Down/Home/End/PageUp/PageDown
// move the selection, Right expands or enters, Left collapses or returns
// to the parent, and Space/Enter toggle the selection.
func (t *TreeWidget) handleKey(key driver.Key) (handled, redraw bool) {
	if len(t.flat) == 0 {
		return false, false
	}
	page := 1
	if content := t.contentRect(); content.Height > 0 {
		page = max(1, int(content.Height/treeRowHeight)-1)
	}
	current := t.rowIndexOf(t.selected)
	if current < 0 {
		current = 0
	}
	switch key {
	case driver.KeyUp:
		t.SetSelected(t.flat[max(0, current-1)].node)
		return true, true
	case driver.KeyDown:
		t.SetSelected(t.flat[min(len(t.flat)-1, current+1)].node)
		return true, true
	case driver.KeyHome:
		t.SetSelected(t.flat[0].node)
		return true, true
	case driver.KeyEnd:
		t.SetSelected(t.flat[len(t.flat)-1].node)
		return true, true
	case driver.KeyPageUp:
		t.SetSelected(t.flat[max(0, current-page)].node)
		return true, true
	case driver.KeyPageDown:
		t.SetSelected(t.flat[min(len(t.flat)-1, current+page)].node)
		return true, true
	case driver.KeyRight:
		if t.selected == nil {
			t.SetSelected(t.flat[current].node)
			return true, true
		}
		if t.selected.HasChildren() && !t.selected.expanded {
			t.selected.expanded = true
			t.rebuildFlat()
			return true, true
		}
		if t.selected.expanded {
			if index := t.rowIndexOf(t.selected); index >= 0 && index+1 < len(t.flat) {
				t.SetSelected(t.flat[index+1].node)
				return true, true
			}
		}
		return true, false
	case driver.KeyLeft:
		if t.selected == nil {
			return false, false
		}
		if t.selected.expanded && t.selected.HasChildren() {
			t.selected.expanded = false
			t.rebuildFlat()
			return true, true
		}
		if path, ok := findTreePath(t.root, t.selected); ok && len(path) > 1 {
			t.SetSelected(path[len(path)-2])
			return true, true
		}
		return true, false
	case driver.KeySpace, driver.KeyEnter:
		if t.selected == nil || !t.selected.HasChildren() {
			return false, false
		}
		t.selected.expanded = !t.selected.expanded
		t.rebuildFlat()
		return true, true
	}
	return false, false
}

// consumeScroll scrolls the tree; at the clamped edge the event stays
// unhandled so an enclosing scroll can take it.
func (t *TreeWidget) consumeScroll(e driver.Event) (handled, redraw bool) {
	if !t.enabled {
		return false, false
	}
	content := t.contentRect()
	next := min(max(t.scrollY-e.ScrollY*scrollWheelStep, 0), t.maxScroll(content))
	if next == t.scrollY {
		return false, false
	}
	t.scrollY = next
	return true, true
}

func (t *TreeWidget) walk(visit func(component)) {
	visit(t)
}

func (t *TreeWidget) isUIComponent() {}

func (t *TreeWidget) arrangedBounds() render.Rect { return t.bounds }

func (t *TreeWidget) acceptsPointer() bool { return t.enabled }

func (t *TreeWidget) focusable() bool { return t.enabled }

func (t *TreeWidget) isFocused() bool { return t.focused }

func (t *TreeWidget) setFocused(focused bool) {
	t.focused = focused
	if !focused {
		t.pressed = false
	}
}

func (t *TreeWidget) clearHover() (wasHovered bool) {
	if t.hover < 0 {
		return false
	}
	t.hover = -1
	return true
}

func (t *TreeWidget) setFace(face *text.Face) {
	if t.face == face {
		return
	}
	t.face = face
	t.blocks = make(map[*TreeNode]*textBlock)
}
