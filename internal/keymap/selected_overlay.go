package keymap

// DefaultSelectedStripOverlayKeys holds built-in chords for the Selected strip ([selected]),
// consulted before [main] while a strip (the file panel's or the find-duplicates one) has focus.
func DefaultSelectedStripOverlayKeys() map[string][]string {
	return withOpenInPanelKeys(map[string][]string{
		ActionPanelSelectedToggleTree: {"M-t"},       // shadows global panel.cycle-column-profile in-strip
		ActionPanelOpenSelectedRoot:   {"F7"},        // shadows global file.mkdir in-strip (no meaning there)
		ActionPanelSelectParentDirs:   {"F2", "C-p"}, // shadows app.user-menu and file.duplicate in-strip; C-p matches leader p
	})
}

// AllowedInSelectedStripOverlay reports whether actionID may appear under [selected].
func AllowedInSelectedStripOverlay(actionID string) bool {
	_, ok := DefaultSelectedStripOverlayKeys()[actionID]
	return ok
}
