package ui

import (
	"strconv"

	"github.com/zhoudm1743/meltemi/internal/render"
)

// AccessibleRole names the semantic role of one node in an accessibility
// snapshot. The strings follow the WAI-ARIA role vocabulary so a future
// platform bridge (UIA, AT-SPI, NSAccessibility) can map them directly.
type AccessibleRole = string

const (
	AccessibleRoleWindow      AccessibleRole = "window"
	AccessibleRoleGroup       AccessibleRole = "group"
	AccessibleRoleScrollPane  AccessibleRole = "scrollpane"
	AccessibleRoleLabel       AccessibleRole = "label"
	AccessibleRoleButton      AccessibleRole = "button"
	AccessibleRoleCheckbox    AccessibleRole = "checkbox"
	AccessibleRoleRadioGroup  AccessibleRole = "radiogroup"
	AccessibleRoleRadio       AccessibleRole = "radio"
	AccessibleRoleCombobox    AccessibleRole = "combobox"
	AccessibleRoleListbox     AccessibleRole = "listbox"
	AccessibleRoleOption      AccessibleRole = "option"
	AccessibleRoleGrid        AccessibleRole = "grid"
	AccessibleRoleRow         AccessibleRole = "row"
	AccessibleRoleGridCell    AccessibleRole = "gridcell"
	AccessibleRoleTree        AccessibleRole = "tree"
	AccessibleRoleTreeItem    AccessibleRole = "treeitem"
	AccessibleRoleSlider      AccessibleRole = "slider"
	AccessibleRoleProgressBar AccessibleRole = "progressbar"
	AccessibleRoleTabList     AccessibleRole = "tablist"
	AccessibleRoleTab         AccessibleRole = "tab"
	AccessibleRoleDialog      AccessibleRole = "dialog"
	AccessibleRoleTextBox     AccessibleRole = "textbox"
	AccessibleRoleMenuBar     AccessibleRole = "menubar"
	AccessibleRoleMenu        AccessibleRole = "menu"
	AccessibleRoleMenuItem    AccessibleRole = "menuitem"
	AccessibleRoleTooltip     AccessibleRole = "tooltip"
	AccessibleRoleImage       AccessibleRole = "image"
	AccessibleRoleAlert       AccessibleRole = "alert"
)

// AccessibleNode is an immutable, in-process snapshot of one component's
// accessibility state. AccessibilityTree builds these on the UI thread;
// platform assistive-technology bridges are not wired up yet, so the
// snapshot is intended for tests, tooling and future backends.
type AccessibleNode struct {
	Role     AccessibleRole
	Name     string
	Value    string
	Bounds   Rect
	Focused  bool
	Disabled bool
	Checked  bool
	Expanded bool
	Selected bool
	// ColumnSpan and RowSpan report table-cell merges; ordinary nodes use
	// zero or one.
	ColumnSpan int
	RowSpan    int
	Children   []AccessibleNode
}

// AccessibilityTree returns the accessibility snapshot of the window's
// root surface, every open overlay and every visible message, in paint
// order. It is safe to call from the UI thread at any time; unarranged
// components report zero bounds.
func (w *Window) AccessibilityTree() AccessibleNode {
	node := AccessibleNode{Role: AccessibleRoleWindow, Name: w.config.Title}
	if w.root != nil {
		node.Bounds = publicBounds(w.root)
		node.Children = append(node.Children, accessibleNode(w.root))
	}
	for _, layer := range w.overlays {
		if layer == nil || layer.root == nil {
			continue
		}
		node.Children = append(node.Children, accessibleNode(layer.root))
	}
	for _, layer := range w.messages {
		if layer == nil || layer.widget == nil {
			continue
		}
		node.Children = append(node.Children, accessibleNode(layer.widget))
	}
	return node
}

// publicBounds converts the internal rect into the public, window-relative
// rectangle carried by an accessibility snapshot.
func publicBounds(c component) Rect {
	var bounds render.Rect
	if reporter, ok := c.(boundsReporter); ok {
		bounds = reporter.arrangedBounds()
	}
	return Rect{X: bounds.X, Y: bounds.Y, Width: bounds.Width, Height: bounds.Height}
}

// accessibleNode converts one component subtree into accessibility nodes.
// Leaf semantics come first; anything else that owns children becomes a
// neutral group so the tree stays complete.
func accessibleNode(c component) AccessibleNode {
	if c == nil {
		return AccessibleNode{}
	}
	var node AccessibleNode
	switch widget := c.(type) {
	case *mainWidget:
		node = AccessibleNode{Role: AccessibleRoleGroup}
	case *ColumnLayout:
		node = AccessibleNode{Role: AccessibleRoleGroup}
	case *RowLayout:
		node = AccessibleNode{Role: AccessibleRoleGroup}
	case *StackLayout:
		node = AccessibleNode{Role: AccessibleRoleGroup}
	case *ScrollLayout:
		node = AccessibleNode{Role: AccessibleRoleScrollPane}
	case *SpacerWidget:
		node = AccessibleNode{Role: AccessibleRoleGroup}
	case *LabelWidget:
		node = AccessibleNode{Role: AccessibleRoleLabel, Name: widget.text}
	case *ButtonWidget:
		node = AccessibleNode{
			Role: AccessibleRoleButton, Name: widget.text,
			Disabled: !widget.enabled,
		}
	case *CheckboxWidget:
		node = AccessibleNode{
			Role: AccessibleRoleCheckbox, Name: widget.text,
			Checked: widget.value, Disabled: !widget.enabled,
		}
	case *RadioGroupWidget:
		node = AccessibleNode{
			Role: AccessibleRoleRadioGroup, Name: widget.value,
			Disabled: !widget.enabled,
		}
		for _, option := range widget.options {
			node.Children = append(node.Children, AccessibleNode{
				Role: AccessibleRoleRadio, Name: option,
				Checked: option == widget.value, Selected: option == widget.value,
				Disabled: !widget.enabled,
			})
		}
	case *SelectWidget:
		node = AccessibleNode{
			Role: AccessibleRoleCombobox, Value: widget.value,
			Expanded: widget.popupOpen, Disabled: !widget.enabled,
		}
		if widget.value == "" {
			node.Name = widget.placeholder
		}
		for _, option := range widget.options {
			node.Children = append(node.Children, AccessibleNode{
				Role: AccessibleRoleOption, Name: option,
				Selected: option == widget.value, Disabled: !widget.enabled,
			})
		}
	case *ListWidget:
		node = AccessibleNode{
			Role: AccessibleRoleListbox, Value: widget.value,
			Disabled: !widget.enabled,
		}
		for index, option := range widget.options {
			node.Children = append(node.Children, AccessibleNode{
				Role: AccessibleRoleOption, Name: option,
				Selected: index == widget.selected, Disabled: !widget.enabled,
			})
		}
	case *TableWidget:
		node = accessibleTableNode(widget)
	case *TreeWidget:
		node = accessibleTree(widget)
	case *SliderWidget:
		node = AccessibleNode{
			Role: AccessibleRoleSlider, Value: strconv.FormatFloat(widget.value, 'f', -1, 64),
			Disabled: !widget.enabled,
		}
	case *ProgressBarWidget:
		node = AccessibleNode{
			Role: AccessibleRoleProgressBar, Value: strconv.FormatFloat(widget.value, 'f', -1, 64),
		}
	case *TabsWidget:
		node = AccessibleNode{Role: AccessibleRoleTabList, Disabled: !widget.enabled}
		for index, tab := range widget.tabs {
			node.Children = append(node.Children, AccessibleNode{
				Role: AccessibleRoleTab, Name: tab.title,
				Selected: index == widget.active, Disabled: !widget.enabled,
			})
		}
		if page := widget.activePage(); page != nil {
			node.Children = append(node.Children, accessibleNode(page))
		}
	case *ModalWidget:
		node = AccessibleNode{Role: AccessibleRoleDialog}
		node.Children = append(node.Children, accessibleNode(widget.content))
	case *TooltipWidget:
		node = AccessibleNode{Role: AccessibleRoleTooltip, Name: widget.text}
		node.Children = append(node.Children, accessibleNode(widget.target))
	case *ImageWidget:
		node = AccessibleNode{Role: AccessibleRoleImage}
	case *InputWidget:
		node = AccessibleNode{Role: AccessibleRoleTextBox, Name: widget.placeholder, Disabled: !widget.enabled}
		if !widget.password {
			node.Value = widget.Value()
		}
	case *TextAreaWidget:
		node = AccessibleNode{Role: AccessibleRoleTextBox, Name: widget.placeholder, Disabled: !widget.enabled}
		node.Value = widget.Value()
	case *MessageWidget:
		node = AccessibleNode{Role: AccessibleRoleAlert, Name: widget.text}
	case *menuBarWidget:
		if widget.popup {
			node = AccessibleNode{Role: AccessibleRoleMenu}
		} else {
			node = AccessibleNode{Role: AccessibleRoleMenuBar}
		}
	case *menuItemWidget:
		node = AccessibleNode{Role: AccessibleRoleMenuItem, Name: widget.Text()}
		if widget.model != nil {
			node.Disabled = !widget.model.enabled
			node.Checked = widget.model.checked
			node.Expanded = widget.open
		}
	case *tabStripWidget:
		node = AccessibleNode{Role: AccessibleRoleTabList}
	case *selectPopupWidget:
		node = AccessibleNode{Role: AccessibleRoleListbox}
	}
	if node.Role == "" {
		if _, ok := c.(childContainer); ok {
			node.Role = AccessibleRoleGroup
		} else {
			node.Role = AccessibleRoleGroup
		}
	}
	node.Bounds = publicBounds(c)
	if focus, ok := c.(focusableComponent); ok {
		node.Focused = focus.isFocused()
	}
	switch widget := c.(type) {
	case *InputWidget:
		node.Focused = widget.focused
	case *TextAreaWidget:
		node.Focused = widget.focused
	case *ButtonWidget:
		node.Focused = widget.focused
	case *CheckboxWidget:
		node.Focused = widget.focused
	case *RadioGroupWidget:
		node.Focused = widget.focused
	case *SelectWidget:
		node.Focused = widget.focused
	case *ListWidget:
		node.Focused = widget.focused
	case *TableWidget:
		node.Focused = widget.focused
	case *TreeWidget:
		node.Focused = widget.focused
	case *SliderWidget:
		node.Focused = widget.focused
	case *TabsWidget:
		node.Focused = widget.strip != nil && widget.strip.focused
	case *menuItemWidget:
		node.Focused = widget.focused
	}
	// Tabs, modal, tooltip and leaf components already produced the full
	// child list above; every other container recurses here.
	switch c.(type) {
	case *TabsWidget, *ModalWidget, *TooltipWidget, *LabelWidget, *ButtonWidget,
		*CheckboxWidget, *RadioGroupWidget, *SelectWidget, *ListWidget,
		*TableWidget, *TreeWidget, *SliderWidget, *ProgressBarWidget,
		*ImageWidget, *InputWidget, *TextAreaWidget, *MessageWidget,
		*menuItemWidget, *tabStripWidget, *selectPopupWidget,
		*SpacerWidget:
		return node
	}
	if container, ok := c.(childContainer); ok {
		for _, child := range container.childComponents() {
			node.Children = append(node.Children, accessibleNode(child))
		}
	}
	return node
}

// accessibleTableNode expands a table into rows and cells. Row nodes carry
// the source data order-independent displayed index; the selected row is
// marked, and the selected cell is marked too.
func accessibleTableNode(table *TableWidget) AccessibleNode {
	node := AccessibleNode{Role: AccessibleRoleGrid, Disabled: !table.enabled}
	if table.sortCol >= 0 && table.sortCol < len(table.headers) {
		node.Value = table.headers[table.sortCol]
		if table.sortDir == SortDescending {
			node.Value += " descending"
		} else if table.sortDir == SortAscending {
			node.Value += " ascending"
		}
	}
	for row := range table.rows {
		rowNode := AccessibleNode{
			Role: AccessibleRoleRow, Selected: table.rowSelected(row),
			Disabled: !table.enabled,
		}
		for column := range table.rows[row] {
			gridCell := table.gridCellAt(row, column)
			if gridCell == nil {
				rowNode.Children = append(rowNode.Children, AccessibleNode{
					Role: AccessibleRoleGridCell, Name: table.rows[row][column].PlainText(),
					Selected: row == table.selected && column == table.column,
					Disabled: !table.enabled,
				})
				continue
			}
			if gridCell.row != row || gridCell.column != column {
				continue
			}
			rowNode.Children = append(rowNode.Children, AccessibleNode{
				Role: AccessibleRoleGridCell, Name: gridCell.cell.PlainText(),
				Selected:   gridCell.row == table.selected && gridCell.column == table.column,
				Disabled:   !table.enabled,
				ColumnSpan: gridCell.colSpan, RowSpan: gridCell.rowSpan,
			})
		}
		node.Children = append(node.Children, rowNode)
	}
	return node
}

// accessibleTree expands the currently visible tree rows.
func accessibleTree(tree *TreeWidget) AccessibleNode {
	node := AccessibleNode{Role: AccessibleRoleTree, Disabled: !tree.enabled}
	if tree.selected != nil {
		node.Value = tree.selected.Text
	}
	for _, row := range tree.flat {
		node.Children = append(node.Children, AccessibleNode{
			Role: AccessibleRoleTreeItem, Name: row.node.Text,
			Expanded: row.node.Expanded(), Selected: row.node == tree.selected,
			Disabled: !tree.enabled,
		})
	}
	return node
}
