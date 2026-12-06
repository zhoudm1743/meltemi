package ui

import (
	"testing"

	"github.com/zhoudm1743/meltemi/internal/driver"
)

type recordingMenuService struct {
	menu  *MenuModel
	at    driver.Point
	opens int
}

func (s *recordingMenuService) showContextMenu(menu *MenuModel, at driver.Point) bool {
	s.menu = menu
	s.at = at
	s.opens++
	return true
}

func TestTableRightClickContextMenu(t *testing.T) {
	face := testFace(t)
	menu := Menu("Cell", MenuItem("Copy"), MenuItem("Paste"))
	service := &recordingMenuService{}
	table := Table([]string{"A", "B"}, [][]string{{"one", "1"}, {"two", "2"}}).
		ContextMenu(menu)
	table.setContextMenuService(service)
	setTreeFace(table, face)
	table.measure(Constraints{})
	table.arrange(rect(0, 0, 300, 160))
	content := table.contentRect()
	widths := table.columnWidths(content)
	point := driver.Point{
		X: content.X + widths[0] + 5,
		Y: content.Y + tableHeaderHeight + tableRowHeight + tableRowHeight/2,
	}

	handled, _ := table.handleEvent(driver.Event{
		Kind: driver.EventMouseButton, Button: driver.MouseButtonRight,
		Action: driver.ActionPress, Position: point,
	})
	if !handled {
		t.Error("right click was not handled by a table with a context menu")
	}
	if service.opens != 1 || service.menu != menu || service.at != point {
		t.Errorf("context menu service = %+v", service)
	}
	if row, column := table.SelectedCell(); row != 1 || column != 1 {
		t.Errorf("right click selected %d/%d, want 1/1", row, column)
	}

	// The release is inert and does not open a second menu.
	table.handleEvent(driver.Event{
		Kind: driver.EventMouseButton, Button: driver.MouseButtonRight,
		Action: driver.ActionRelease, Position: point,
	})
	if service.opens != 1 {
		t.Errorf("right release opened %d menus", service.opens)
	}

	// A right click outside the content is ignored.
	if handled, _ := table.handleEvent(driver.Event{
		Kind: driver.EventMouseButton, Button: driver.MouseButtonRight,
		Action: driver.ActionPress, Position: driver.Point{X: 0, Y: 0},
	}); handled {
		t.Error("right click on the border opened a menu")
	}
}

func TestTableRightClickCommitsEditor(t *testing.T) {
	face := testFace(t)
	table := Table([]string{"A"}, [][]string{{"one"}}).Editable(true)
	setTreeFace(table, face)
	table.measure(Constraints{})
	table.arrange(rect(0, 0, 240, 140))
	table.setFocused(true)
	table.SetSelectedCell(0, 0)
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyEnter, Action: driver.ActionPress})
	table.handleEvent(driver.Event{Kind: driver.EventKey, Key: driver.KeyA, Mods: driver.ModCtrl, Action: driver.ActionPress})
	table.handleEvent(driver.Event{Kind: driver.EventRune, Rune: 'x'})

	content := table.contentRect()
	point := driver.Point{X: content.X + 5, Y: content.Y + tableHeaderHeight + tableRowHeight/2}
	table.handleEvent(driver.Event{
		Kind: driver.EventMouseButton, Button: driver.MouseButtonRight,
		Action: driver.ActionPress, Position: point,
	})
	if table.editing {
		t.Error("right click left the cell editor open")
	}
	if got := table.Rows()[0][0]; got != "x" {
		t.Errorf("right click committed %q, want x", got)
	}
}

func TestRouterRoutesRightClickToTable(t *testing.T) {
	face := testFace(t)
	var gotRow, gotColumn = -1, -1
	table := Table([]string{"A"}, [][]string{{"one"}, {"two"}}).
		OnContextMenu(func(row, column int, at Point) {
			gotRow, gotColumn = row, column
		})
	setTreeFace(table, face)
	root := Column(table)
	layoutComponent(root, rect(0, 0, 300, 200))
	router := newEventRouter(root)

	content := table.contentRect()
	point := driver.Point{X: content.X + 5, Y: content.Y + tableHeaderHeight + tableRowHeight/2}
	if handled, _ := router.Handle(driver.Event{
		Kind: driver.EventMouseButton, Button: driver.MouseButtonRight,
		Action: driver.ActionPress, Position: point,
	}); !handled {
		t.Fatal("router dropped the right click")
	}
	if gotRow != 0 || gotColumn != 0 {
		t.Errorf("router delivered context at %d/%d, want 0/0", gotRow, gotColumn)
	}
}

func TestWindowShowContextMenu(t *testing.T) {
	window := &Window{config: driver.DefaultConfig()}
	window.root = Column(Label("content"))
	layoutComponent(window.root, rect(0, 0, 400, 300))
	window.router = newEventRouter(window.root)

	menu := Menu("Cell", MenuItem("Copy"))
	if !window.showContextMenu(menu, driver.Point{X: 390, Y: 290}) {
		t.Fatal("context menu did not open")
	}
	if len(window.overlays) != 1 {
		t.Fatalf("overlays = %d, want 1", len(window.overlays))
	}
	bounds := window.overlays[0].bounds
	if bounds.X < 0 || bounds.Y < 0 || bounds.X+bounds.Width > 400 || bounds.Y+bounds.Height > 300 {
		t.Errorf("context menu bounds %+v escaped the 400x300 viewport", bounds)
	}
	node := accessibleNode(window.overlays[0].root)
	if node.Role != AccessibleRoleMenu || len(node.Children) != 1 || node.Children[0].Name != "Copy" {
		t.Errorf("context menu accessibility = %+v", node)
	}

	window.clearOverlays()
	if window.showContextMenu(Menu("empty"), driver.Point{}) {
		t.Error("empty menu opened")
	}
	if window.showContextMenu(nil, driver.Point{}) {
		t.Error("nil menu opened")
	}
}
