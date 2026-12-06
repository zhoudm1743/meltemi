package ui

import (
	"github.com/zhoudm1743/meltemi/internal/driver"
)

// contextMenuService is the package-internal seam between components that
// own a context menu and the window overlay stack. Like popupService it is
// injected into every tree the window owns, so a table created before Show
// can still open its menu.
type contextMenuService interface {
	// showContextMenu opens menu at a window-relative point, clamped into
	// the viewport, and reports whether it opened.
	showContextMenu(menu *MenuModel, at driver.Point) bool
}

// contextMenuServiceReceiver is implemented by components that open a
// context menu. The window injects its service into the whole tree.
type contextMenuServiceReceiver interface {
	setContextMenuService(contextMenuService)
}

func setTreeContextMenuService(root component, service contextMenuService) {
	if root == nil {
		return
	}
	root.walk(func(c component) {
		if receiver, ok := c.(contextMenuServiceReceiver); ok {
			receiver.setContextMenuService(service)
		}
	})
}

// showContextMenu implements contextMenuService. The menu is placed at the
// requested point, clamped so it always stays inside the window, and chained
// to the topmost open layer so an outside press or Escape dismisses it the
// same way as every other menu.
func (w *Window) showContextMenu(menu *MenuModel, at driver.Point) bool {
	if menu == nil || len(menu.Items) == 0 {
		return false
	}
	popup := newMenuPopupWidget(w, menu.Items)
	bounds, ok := w.menuPopupBounds(popup, at)
	if !ok {
		return false
	}
	layer := w.pushOverlay(popup, bounds, nil, w.topActiveOverlay())
	if layer == nil {
		return false
	}
	installMenuLayer(popup, layer)
	return true
}

// ShowContextMenu opens a context menu at a window-relative point. It queues
// the open on the UI thread and is safe to call from an event callback, for
// example a table's OnContextMenu handler. The window owns the returned
// pointer only for chaining; the menu is dismissed by the usual outside
// click, Escape or overlay teardown.
func (w *Window) ShowContextMenu(menu *MenuModel, at Point) *Window {
	if w == nil || menu == nil {
		return w
	}
	position := driver.Point{X: at.X, Y: at.Y}
	w.app.noteErr(w.app.postResult(func() error {
		w.showContextMenu(menu, position)
		return nil
	}))
	return w
}
