package keymap

import "strings"

// DefaultDialogInputOverlayKeys holds built-in chords shared by every dialog
// ([dialog.input]): OK / Cancel (resolved once in App.handleKey) and the editing
// chords that act on a focused FileDialogField (e.g. restore the suggested default
// placeholder). They are intentionally scoped so the same chord can be reused
// globally for an unrelated action when no dialog is open.
func DefaultDialogInputOverlayKeys() map[string][]string {
	return map[string][]string{
		ActionDialogOK:                      {"M-o", "M-Enter", "C-Enter"},
		ActionDialogCancel:                  {"Esc", "M-c"},
		ActionDialogInputRestoreDefault:     {"C-r", "C-d"},
		ActionDialogInputPathPickerAll:      {"*", "|"},
		ActionDialogInputUnixFilenameRubout: {"C-w"},
		ActionDialogInputKillWordBackward:   {"M-backspace"},
		ActionDialogInputKillWordForward:    {"M-d"},
		ActionDialogInputKillLine:           {"C-l"},
		ActionDialogInputKillLineBackward:   {"C-u"},
		ActionDialogInputKillLineForward:    {"C-k"},
		ActionDialogInputYank:               {"C-y"},
		ActionDialogInputBackwardWord:       {"M-b"},
		ActionDialogInputForwardWord:        {"M-f"},
		ActionDialogInputLineStart:          {"C-a"},
		ActionDialogInputLineEnd:            {"C-e"},
		ActionDialogInputUpcaseWord:         {"M-u"},
		ActionDialogInputDowncaseWord:       {"M-l"},
		ActionDialogInputCapitalizeWord:     {"M-t"},
	}
}

// AllowedInDialogInputOverlay reports whether actionID may appear under
// [dialog.input]. Only ui.input.* identifiers are accepted so the
// overlay stays scoped to dialog-input editing actions.
func AllowedInDialogInputOverlay(actionID string) bool {
	if _, ok := KnownActions[actionID]; !ok {
		return false
	}
	return strings.HasPrefix(actionID, "ui.input.")
}
