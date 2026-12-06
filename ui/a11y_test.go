package ui

import (
	"testing"

	"github.com/zhoudm1743/meltemi/internal/driver"
)

func TestAccessibilityTree(t *testing.T) {
	face := testFace(t)
	var name, secret string = "alice", "hunter2"
	remember := true
	table := Table([]string{"Name", "Score"}, [][]string{{"beta", "2"}, {"Alpha", "3"}})
	table.SetSelectedCell(0, 1)
	root := Column(
		Label("Name"),
		Input(&name).Placeholder("Your name"),
		Password(&secret).Placeholder("Password"),
		Checkbox("Remember me", &remember),
		Button("Sign in"),
		table,
	)
	setTreeFace(root, face)
	layoutComponent(root, rect(0, 0, 480, 400))

	window := &Window{config: driver.DefaultConfig()}
	window.config.Title = "Demo"
	window.root = root
	tree := window.AccessibilityTree()
	if tree.Role != AccessibleRoleWindow || tree.Name != "Demo" {
		t.Fatalf("window node = %+v", tree)
	}
	if len(tree.Children) != 1 {
		t.Fatalf("window children = %d, want 1", len(tree.Children))
	}

	nodes := flattenAccessible(tree)
	byRole := func(role AccessibleRole, name string) *AccessibleNode {
		for i := range nodes {
			if nodes[i].Role == role && (name == "" || nodes[i].Name == name) {
				return &nodes[i]
			}
		}
		return nil
	}

	label := byRole(AccessibleRoleLabel, "Name")
	if label == nil || label.Bounds.Width <= 0 {
		t.Errorf("label node = %+v", label)
	}
	input := byRole(AccessibleRoleTextBox, "Your name")
	if input == nil || input.Value != "alice" {
		t.Errorf("input node = %+v", input)
	}
	password := byRole(AccessibleRoleTextBox, "Password")
	if password == nil {
		t.Fatal("password node missing")
	}
	if password.Value != "" {
		t.Errorf("password value leaked in the accessibility tree: %q", password.Value)
	}
	checkbox := byRole(AccessibleRoleCheckbox, "Remember me")
	if checkbox == nil || !checkbox.Checked {
		t.Errorf("checkbox node = %+v", checkbox)
	}
	button := byRole(AccessibleRoleButton, "Sign in")
	if button == nil || button.Disabled {
		t.Errorf("button node = %+v", button)
	}

	grid := byRole(AccessibleRoleGrid, "")
	if grid == nil || len(grid.Children) != 2 {
		t.Fatalf("grid node = %+v", grid)
	}
	if !grid.Children[0].Selected {
		t.Error("selected table row was not marked")
	}
	if len(grid.Children[0].Children) != 2 ||
		grid.Children[0].Children[1].Name != "2" ||
		!grid.Children[0].Children[1].Selected {
		t.Errorf("selected cell node = %+v", grid.Children[0].Children)
	}

	// Messages appear as alerts in the snapshot.
	window.messages = []*messageLayer{{widget: NewMessage("Saved")}}
	tree = window.AccessibilityTree()
	alert := (*AccessibleNode)(nil)
	for i := range tree.Children {
		if tree.Children[i].Role == AccessibleRoleAlert {
			alert = &tree.Children[i]
		}
	}
	if alert == nil || alert.Name != "Saved" {
		t.Errorf("message alert node = %+v", alert)
	}
}

func flattenAccessible(node AccessibleNode) []AccessibleNode {
	nodes := []AccessibleNode{node}
	for _, child := range node.Children {
		nodes = append(nodes, flattenAccessible(child)...)
	}
	return nodes
}

func TestRouterSpaceActivatesButton(t *testing.T) {
	clicked := false
	button := Button("Go").OnClick(func() { clicked = true })
	root := Column(button)
	layoutComponent(root, rect(0, 0, 200, 120))
	router := newEventRouter(root)
	router.setFocus(button)

	handled, redraw := router.Handle(driver.Event{
		Kind: driver.EventKey, Key: driver.KeySpace, Action: driver.ActionPress,
	})
	if !handled || !redraw || !clicked {
		t.Errorf("Space on button = (%v, %v) clicked %v", handled, redraw, clicked)
	}
}

func TestRouterEnterReachesTableEditor(t *testing.T) {
	face := testFace(t)
	table := Table([]string{"A"}, [][]string{{"one"}}).Editable(true)
	setTreeFace(table, face)
	table.measure(Constraints{})
	table.arrange(rect(0, 0, 200, 120))
	table.SetSelected(0)
	root := Column(table)
	layoutComponent(root, rect(0, 0, 200, 120))
	// layoutComponent re-arranges the table; select after arranging.
	table.SetSelected(0)

	router := newEventRouter(root)
	router.setFocus(table)
	handled, _ := router.Handle(driver.Event{
		Kind: driver.EventKey, Key: driver.KeyEnter, Action: driver.ActionPress,
	})
	if !handled {
		t.Fatal("router consumed Enter without reaching the table")
	}
	if !table.editing {
		t.Error("Enter through the router did not open the cell editor")
	}
}
