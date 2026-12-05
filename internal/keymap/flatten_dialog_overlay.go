package keymap

// DefaultFlattenDialogOverlayKeys holds chords that apply only while the flatten
// dialog destination row is focused.
func DefaultFlattenDialogOverlayKeys() map[string][]string {
	return withOpenInPanelKeys(map[string][]string{})
}

// AllowedInFlattenDialogOverlay reports whether actionID may appear under
// [dialog.flatten].
func AllowedInFlattenDialogOverlay(actionID string) bool {
	_, ok := DefaultFlattenDialogOverlayKeys()[actionID]
	return ok
}
