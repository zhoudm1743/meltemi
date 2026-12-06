package ui

// dialogButtonGap and dialogPadding tune the helper dialogs.
const (
	dialogPadding     = 20.0
	dialogGap         = 12.0
	dialogButtonGap   = 8.0
	dialogTitleClass  = "dialogTitle"
	dialogMsgClass    = "dialogMessage"
	dialogOKClass     = "dialogOK"
	dialogCancelClass = "dialogCancel"
)

// Alert builds an informational modal with a title, a message and one OK
// button. Show it with Window.ShowModal; the OK button, Escape or window
// teardown closes it. The title, message and button carry the CSS classes
// dialogTitle, dialogMessage and dialogOK so a stylesheet can target them.
func Alert(title, message string) *ModalWidget {
	var modal *ModalWidget
	ok := Button("OK").Class(dialogOKClass).OnClick(func() {
		if modal != nil {
			modal.Close()
		}
	})
	modal = Modal(Column(
		Label(title).Class(dialogTitleClass),
		Label(message).Class(dialogMsgClass),
		Row(Spacer(), ok).Gap(dialogButtonGap),
	).Gap(dialogGap).Padding(dialogPadding))
	return modal
}

// Confirm builds a confirmation modal with a title, a message, an OK and a
// Cancel button. onResult runs exactly once per accepted show: true for OK,
// false for Cancel, Escape or window teardown. Show it with
// Window.ShowModal. The title, message and buttons carry the CSS classes
// dialogTitle, dialogMessage, dialogOK and dialogCancel.
func Confirm(title, message string, onResult func(confirmed bool)) *ModalWidget {
	settled := false
	settle := func(confirmed bool) {
		if settled {
			return
		}
		settled = true
		if onResult != nil {
			onResult(confirmed)
		}
	}
	var modal *ModalWidget
	ok := Button("OK").Class(dialogOKClass).OnClick(func() {
		settle(true)
		if modal != nil {
			modal.Close()
		}
	})
	cancel := Button("Cancel").Class(dialogCancelClass).OnClick(func() {
		settle(false)
		if modal != nil {
			modal.Close()
		}
	})
	modal = Modal(Column(
		Label(title).Class(dialogTitleClass),
		Label(message).Class(dialogMsgClass),
		Row(Spacer(), cancel, ok).Gap(dialogButtonGap),
	).Gap(dialogGap).Padding(dialogPadding)).OnClose(func() {
		// Escape and teardown close the modal without a button press; the
		// guard makes a button-initiated close a no-op here.
		settle(false)
	})
	return modal
}
