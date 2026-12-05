package keymap

// DefaultTransferDialogOverlayKeys holds chords that apply only while the copy/move
// (transfer) dialog or archive-extract dialog destination row is focused.
func DefaultTransferDialogOverlayKeys() map[string][]string {
	return withOpenInPanelKeys(map[string][]string{})
}

// AllowedInTransferDialogOverlay reports whether actionID may appear under
// [dialog.transfer].
func AllowedInTransferDialogOverlay(actionID string) bool {
	_, ok := DefaultTransferDialogOverlayKeys()[actionID]
	return ok
}
