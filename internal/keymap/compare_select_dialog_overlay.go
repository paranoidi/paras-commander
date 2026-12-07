package keymap

// DefaultCompareSelectDialogOverlayKeys holds chords that apply only while the Compare view's
// Select dialog is open.
func DefaultCompareSelectDialogOverlayKeys() map[string][]string {
	return map[string][]string{
		ActionCompareSelectSaveDefault: {"F5"},
	}
}

// AllowedInCompareSelectDialogOverlay reports whether actionID may appear under
// [dialog.compare_select].
func AllowedInCompareSelectDialogOverlay(actionID string) bool {
	_, ok := DefaultCompareSelectDialogOverlayKeys()[actionID]
	return ok
}
