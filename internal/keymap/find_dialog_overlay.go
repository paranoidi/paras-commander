package keymap

// DefaultFindDialogOverlayKeys holds chords that apply only while the find dialog is open.
// Every F-key has a second chord for prefer_function_keys = false. These chords win over the query's
// readline keys, so they avoid those ([dialog.input], e.g. C-a, C-u and M-u).
func DefaultFindDialogOverlayKeys() map[string][]string {
	return withOpenInPanelKeys(map[string][]string{
		ActionFindView:             {"F3", "C-v", "C-M-v"},
		ActionFindEdit:             {"F4", "M-e"},
		ActionFindUnselectAll:      {"S-F5", "C-M-s"},
		ActionFindSelectAll:        {"F5", "C-s"},
		ActionFindSelectGroup:      {"F6", "C-g"},
		ActionFindUnselectGroup:    {"S-F6", "C-M-g"},
		ActionFindSelectParentDirs: {"F2", "C-p"},
		ActionFindToggleAdvanced:   {"M-a"},
		ActionFindCycleMatchMode:   {"M-m"},
		ActionFindResetAdvanced:    {"M-r"},
	})
}

// AllowedInFindDialogOverlay reports whether actionID may appear under
// [dialog.find].
func AllowedInFindDialogOverlay(actionID string) bool {
	_, ok := DefaultFindDialogOverlayKeys()[actionID]
	return ok
}
