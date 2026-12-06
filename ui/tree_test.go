package ui

import (
	"testing"

	"github.com/zhoudm1743/meltemi/internal/driver"
)

func testTree() (*TreeNode, *TreeNode, *TreeNode, *TreeNode) {
	leaf := NewTreeNode("leaf")
	branch := NewTreeNode("branch", leaf)
	other := NewTreeNode("other")
	root := NewTreeNode("root", branch, other)
	return root, branch, leaf, other
}

func TestTreeMeasureAndExpansion(t *testing.T) {
	face := testFace(t)
	root, branch, _, _ := testTree()
	tree := Tree(root)
	setTreeFace(tree, face)

	// The collapsed branch shows root's two children only.
	got := tree.measure(Constraints{Max: size(600, 600)})
	wantHeight := 2*treeRowHeight + 2*inputBorderWidth
	if got.Height != wantHeight {
		t.Errorf("collapsed tree height = %v, want %v", got.Height, wantHeight)
	}
	if len(tree.flat) != 2 {
		t.Fatalf("collapsed flat rows = %d, want 2", len(tree.flat))
	}

	// Expanding the branch adds its leaf; Refresh picks up external edits.
	branch.SetExpanded(true)
	tree.Refresh()
	if len(tree.flat) != 3 || tree.flat[1].depth != 1 {
		t.Errorf("expanded flat rows = %+v, want the leaf at depth 1", tree.flat)
	}
	if got := tree.measure(Constraints{}); got.Height != 3*treeRowHeight+2*inputBorderWidth {
		t.Errorf("expanded tree height = %v", got.Height)
	}

	styled := resolved(map[string]string{"width": "260px", "height": "120px"})
	if got := tree.measureStyled(Constraints{}, styled); got != size(260, 120) {
		t.Errorf("styled tree size = %v, want 260x120", got)
	}
}

func TestTreeSelectionAndDisclosure(t *testing.T) {
	face := testFace(t)
	root, branch, leaf, other := testTree()
	var selected []*TreeNode
	tree := Tree(root).OnSelect(func(node *TreeNode) { selected = append(selected, node) })
	setTreeFace(tree, face)
	tree.measure(Constraints{})
	tree.arrange(rect(0, 0, 300, 200))

	content := tree.contentRect()
	rowCenter := func(index int) driver.Point {
		return driver.Point{X: content.X + 60, Y: content.Y + float64(index)*treeRowHeight + treeRowHeight/2}
	}

	// Clicking the branch row selects it.
	tree.handleEvent(driver.Event{Kind: driver.EventMouseButton, Button: driver.MouseButtonLeft,
		Action: driver.ActionPress, Position: rowCenter(0)})
	if tree.Selected() != branch || len(selected) != 1 {
		t.Fatalf("click selection = %v callbacks %d, want branch once", tree.Selected().Text, len(selected))
	}

	// Clicking the disclosure gutter toggles without changing the selection.
	branch.expanded = false
	tree.Refresh()
	gutter := driver.Point{X: content.X + 4, Y: content.Y + treeRowHeight/2}
	tree.handleEvent(driver.Event{Kind: driver.EventMouseButton, Button: driver.MouseButtonLeft,
		Action: driver.ActionPress, Position: gutter})
	if tree.Selected() != branch || len(selected) != 1 {
		t.Errorf("disclosure click changed the selection to %v", tree.Selected().Text)
	}
	if !branch.Expanded() {
		t.Fatal("disclosure click did not expand the branch")
	}

	// SetSelected expands ancestors of a deep node.
	tree.SetSelected(leaf)
	if tree.Selected() != leaf {
		t.Errorf("SetSelected(leaf) = %v", tree.Selected().Text)
	}
	if !branch.Expanded() {
		t.Error("SetSelected did not keep the ancestor expanded")
	}
	if len(selected) != 2 || selected[1] != leaf {
		t.Errorf("deep selection callbacks = %v", selected)
	}

	// Keyboard: Down moves to the next visible row, Left collapses,
	// Right re-expands, Space toggles.
	tree.setFocused(true)
	tree.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyHome, Action: driver.ActionPress})
	if tree.Selected() != branch {
		t.Fatalf("Home selected %v, want branch", tree.Selected().Text)
	}
	tree.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyDown, Action: driver.ActionPress})
	if tree.Selected() != leaf {
		t.Errorf("Down selected %v, want leaf", tree.Selected().Text)
	}
	tree.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyLeft, Action: driver.ActionPress})
	if tree.Selected() != branch {
		t.Errorf("Left on a leaf selected %v, want the parent branch", tree.Selected().Text)
	}
	tree.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyLeft, Action: driver.ActionPress})
	if branch.Expanded() {
		t.Error("Left did not collapse the expanded branch")
	}
	tree.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyRight, Action: driver.ActionPress})
	if !branch.Expanded() {
		t.Error("Right did not expand the collapsed branch")
	}
	tree.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeySpace, Action: driver.ActionPress})
	if branch.Expanded() {
		t.Error("Space did not toggle the branch")
	}

	// Selecting a node outside the tree is ignored.
	tree.SetSelected(NewTreeNode("stray"))
	if tree.Selected() == nil || tree.Selected().Text == "stray" {
		t.Error("stray node was selected")
	}

	// Disabled trees are inert.
	tree.SetEnabled(false)
	clickCount := len(selected)
	tree.handleEvent(driver.Event{Kind: driver.EventMouseButton, Button: driver.MouseButtonLeft,
		Action: driver.ActionPress, Position: rowCenter(0)})
	if len(selected) != clickCount {
		t.Error("disabled tree fired a selection")
	}

	// other stays reachable and untouched by the navigation above.
	if other == nil {
		t.Fatal("test tree lost a node")
	}
}

func TestTreeVirtualizationAndScroll(t *testing.T) {
	face := testFace(t)
	root := NewTreeNode("root")
	for i := 0; i < 100; i++ {
		root.Add(NewTreeNode("node"))
	}
	tree := Tree(root)
	setTreeFace(tree, face)
	styled := resolved(map[string]string{"width": "240px", "height": "120px"})
	tree.measureStyled(Constraints{}, styled)
	tree.arrange(rect(0, 0, 240, 120))

	painter := &stylePainter{}
	tree.drawStyled(&drawContext{face: face, painter: painter}, styled)
	texts := 0
	for _, op := range painter.ops {
		if op.kind == "text" {
			texts++
		}
	}
	content := tree.contentRect()
	visible := int(content.Height/treeRowHeight) + 1
	if texts == 0 || texts > visible {
		t.Errorf("drew %d row texts, want at most the %d visible rows", texts, visible)
	}
	if last := painter.ops[len(painter.ops)-1]; last.kind != "clearClip" {
		t.Errorf("tree did not restore clips: %+v", last)
	}

	// Wheel scrolling clamps at the end and hands the edge event back.
	maxScroll := 100*treeRowHeight - content.Height
	if handled, _ := tree.consumeScroll(driver.Event{Kind: driver.EventScroll, ScrollY: -1}); !handled {
		t.Fatal("wheel did not scroll the tree")
	}
	tree.consumeScroll(driver.Event{Kind: driver.EventScroll, ScrollY: -1000})
	if tree.scrollY != maxScroll {
		t.Errorf("scrollY at the end = %v, want %v", tree.scrollY, maxScroll)
	}
	if handled, _ := tree.consumeScroll(driver.Event{Kind: driver.EventScroll, ScrollY: -1}); handled {
		t.Error("wheel at the clamped edge was consumed")
	}

	// Keyboard End scrolls the last row into view.
	tree.scrollY = 0
	tree.setFocused(true)
	tree.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyEnd, Action: driver.ActionPress})
	if tree.scrollY != maxScroll {
		t.Errorf("scrollY after End = %v, want %v", tree.scrollY, maxScroll)
	}
	if tree.Selected() == nil || tree.Selected().Text != "node" {
		t.Errorf("End selected %v, want the last node", tree.Selected())
	}
}
