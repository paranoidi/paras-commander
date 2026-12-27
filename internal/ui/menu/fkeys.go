package menu

import (
	"strconv"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/keymap"
)

// FunctionKey describes a labeled footer key with an optional hint.
type FunctionKey struct {
	Key             tcell.Key     // tcell.KeyF1 etc.
	Mod             tcell.ModMask // modifiers held with Key (Ctrl for C-up)
	KeyLabel        string        // "F1"
	Hint            string        // primary footer label suffix (e.g. "Mkdir")
	HintShiftPrefix string        // Shift-alternative suffix shown after Hint (e.g. "Ren" in MovRen)
	// ShiftKeyLabel is the binding (keymap.ParseKey form, e.g. "S-F6") of the action
	// HintShiftPrefix names; a footer click on that word replays it. Empty when the suffix is
	// informational only (the compare filter label), so a click on it presses the entry's key.
	ShiftKeyLabel string
	// ActionID is the keymap action bound to this key, used to resolve its vi-motion leader letter
	// and, with [ui].prefer_function_keys off, the key that replaces an F-key KeyLabel.
	ActionID string
	// AltActionID is ActionID's stand-in for entries that must not take a vi-motion letter (the
	// preview's Help and Quit): it only names the action whose other key replaces the F-key label.
	AltActionID string
	// ShiftActionID and ShiftHint name the action behind HintShiftPrefix and its full footer word
	// ("Rename" for the "Ren" of MovRen). With [ui].prefer_function_keys off the pair becomes an
	// entry of its own when its key is not the Shift variant of the main one; an empty ShiftHint
	// drops the word instead (a low-value twin that would only widen the footer).
	ShiftActionID string
	ShiftHint     string
}

// Event is the key press this entry stands for; a footer click replays it. Entries built from a
// keymap binding carry only KeyLabel, which is then parsed as that binding.
func (fk FunctionKey) Event() (*tcell.EventKey, bool) {
	if fk.Key != tcell.KeyNUL {
		return keymap.KeyEvent(fk.Key, fk.Mod), true
	}
	return keymap.EventForKey(fk.KeyLabel)
}

// ShiftEvent is the key press of the Shift-alternative word (ShiftKeyLabel); ok is false when
// the entry has none.
func (fk FunctionKey) ShiftEvent() (*tcell.EventKey, bool) {
	if fk.ShiftKeyLabel == "" {
		return nil, false
	}
	return keymap.EventForKey(fk.ShiftKeyLabel)
}

// footerLowPriority lists the actions whose footer entries, and Shift words, are dropped first
// when the footer does not fit at full width.
var footerLowPriority = map[string]bool{
	keymap.ActionAppShowHelp:       true,
	keymap.ActionFileDuplicate:     true,
	keymap.ActionFileQuickView:     true,
	keymap.ActionAppOpenMenu:       true,
	keymap.ActionFindUnselectAll:   true,
	keymap.ActionFindUnselectGroup: true,
}

// LowPriority reports whether the entry's action is in footerLowPriority.
func (fk FunctionKey) LowPriority() bool {
	id := fk.ActionID
	if id == "" {
		id = fk.AltActionID
	}
	return footerLowPriority[id]
}

// ShiftLowPriority reports whether the action behind the Shift word is in footerLowPriority.
func (fk FunctionKey) ShiftLowPriority() bool { return footerLowPriority[fk.ShiftActionID] }

// FullHint returns the combined footer hint text for width layout.
func (fk FunctionKey) FullHint() string {
	return fk.HintShiftPrefix + fk.Hint
}

// FooterEscClose is prepended to dialog and menu footers where Esc dismisses the overlay.
var FooterEscClose = FunctionKey{Key: tcell.KeyEsc, KeyLabel: "Esc", Hint: "Close"}

// EditConfigHint is the footer hint of the ui.edit-config action (meta.toml, menu.toml or
// config.toml, whichever the open dialog edits).
const EditConfigHint = "Edit config"

// FunctionKeyQuit and FunctionKeyMenu are the F10 Quit and F9 Menu entries of every footer that
// lists them outside the browser table.
var (
	FunctionKeyQuit = FunctionKey{Key: tcell.KeyF10, KeyLabel: "F10", Hint: "Quit", ActionID: keymap.ActionAppQuit}
	FunctionKeyMenu = FunctionKey{Key: tcell.KeyF9, KeyLabel: "F9", Hint: "Menu", ActionID: keymap.ActionAppOpenMenu}
)

// FunctionKeyLeaderMenuToggleChords toggles direct keybind hints in the Esc function menu.
var FunctionKeyLeaderMenuToggleChords = FunctionKey{Key: tcell.KeyF3, KeyLabel: "F3", Hint: "Toggle chords"}

// FunctionKeys is the single source of truth for all F-keys shown in the footer
// and used to route quick-filter function-key presses to menu items.
var FunctionKeys = []FunctionKey{
	{Key: tcell.KeyF1, KeyLabel: "F1", Hint: "Help", ActionID: keymap.ActionAppShowHelp},
	{Key: tcell.KeyF2, KeyLabel: "F2", HintShiftPrefix: "Edit", ShiftKeyLabel: "S-F2", ShiftActionID: keymap.ActionAppUserMenuEdit, Hint: "UserCmd", ActionID: keymap.ActionAppUserMenu},
	{Key: tcell.KeyF3, KeyLabel: "F3", HintShiftPrefix: "Quick", ShiftKeyLabel: "S-F3", ShiftActionID: keymap.ActionFileQuickView, ShiftHint: "Quick view", Hint: "View", ActionID: keymap.ActionFileView},
	{Key: tcell.KeyF4, KeyLabel: "F4", Hint: "Edit", ActionID: keymap.ActionFileEdit},
	{Key: tcell.KeyF5, KeyLabel: "F5", HintShiftPrefix: "Duplicate", ShiftKeyLabel: "S-F5", ShiftActionID: keymap.ActionFileDuplicate, ShiftHint: "Duplicate", Hint: "Copy", ActionID: keymap.ActionCopy},
	{Key: tcell.KeyF6, KeyLabel: "F6", HintShiftPrefix: "Ren", ShiftKeyLabel: "S-F6", ShiftActionID: keymap.ActionFileRename, ShiftHint: "Rename", Hint: "Mov", ActionID: keymap.ActionMove},
	{Key: tcell.KeyF7, KeyLabel: "F7", HintShiftPrefix: "Open", ShiftKeyLabel: "S-F7", ShiftActionID: keymap.ActionFileMkdirOpenInOther, Hint: "Mkdir", ActionID: keymap.ActionFileMkdir},
	{Key: tcell.KeyF8, KeyLabel: "F8", Hint: "Delete", ActionID: keymap.ActionFileDelete},
	FunctionKeyMenu,
	{Key: tcell.KeyF10, KeyLabel: "F10", HintShiftPrefix: "Now", ShiftKeyLabel: "S-F10", ShiftActionID: keymap.ActionAppQuitImmediate, Hint: "Quit", ActionID: keymap.ActionAppQuit},
}

// FunctionKeysJobs is the footer legend while the jobs view is active.
var FunctionKeysJobs = []FunctionKey{
	FooterEscClose,
	{Key: tcell.KeyF1, KeyLabel: "F1", Hint: "Help", ActionID: keymap.ActionAppShowHelp},
	{Key: tcell.KeyF3, KeyLabel: "F3", Hint: "Filter", ActionID: keymap.ActionJobsResultFilter},
	{Key: tcell.KeyCtrlC, KeyLabel: "C-c", Hint: "Cancel", ActionID: keymap.ActionJobsCancel},
	{Key: tcell.KeyCtrlS, KeyLabel: "C-s", Hint: "Soft stop", ActionID: keymap.ActionJobsSoftStop},
	{Key: tcell.KeyCtrlP, KeyLabel: "C-p", Hint: "Pause", ActionID: keymap.ActionJobsPause},
	{Key: tcell.KeyCtrlR, KeyLabel: "C-r", Hint: "Resume", ActionID: keymap.ActionJobsResume},
	{Key: tcell.KeyUp, Mod: tcell.ModCtrl, KeyLabel: "C-up", Hint: "Move up", ActionID: keymap.ActionJobsQueueUp},
	{Key: tcell.KeyDown, Mod: tcell.ModCtrl, KeyLabel: "C-down", Hint: "Move down", ActionID: keymap.ActionJobsQueueDown},
	{Key: tcell.KeyCtrlZ, KeyLabel: "C-z", Hint: "Undo", ActionID: keymap.ActionJobsUndo},
	{Key: tcell.KeyF4, KeyLabel: "F4", Hint: "Results", ActionID: keymap.ActionJobsShowResults},
	{Key: tcell.KeyF8, KeyLabel: "F8", Hint: "Clear", ActionID: keymap.ActionJobsClearFinished},
	FunctionKeyMenu,
	FunctionKeyQuit,
}

// FunctionKeysJobsDetailView is the footer legend while the jobs Details panel has focus.
// + and - are in-widget keys (not actions), so a footer click replays them from KeyLabel.
var FunctionKeysJobsDetailView = []FunctionKey{
	FooterEscClose,
	{Key: tcell.KeyF1, KeyLabel: "F1", Hint: "Help", ActionID: keymap.ActionAppShowHelp},
	{KeyLabel: "+", Hint: "Tick faster"},
	{KeyLabel: "-", Hint: "Tick slower"},
	FunctionKeyMenu,
	FunctionKeyQuit,
}

// JobActions says which state-dependent jobs-view actions apply to the selected job (and, for
// Clear, to the list). Handler.SelectedJobActions computes it; FunctionKeysJobsView hides every
// FunctionKeysJobs entry whose action it rules out, and the jobs `:` leader menu dims them.
type JobActions struct {
	Cancel   bool // not finished and not already canceling
	SoftStop bool // running or waiting on a decision, soft-stoppable type, not yet requested
	Pause    bool // queued, pausable type
	Resume   bool // paused
	Retry    bool // failed or canceled, retryable type (shown on the Resume key as "Retry")
	MoveUp   bool // in the queue FIFO with a job ahead of it
	MoveDown bool // in the queue FIFO with a job behind it
	Undo     bool // finished with an undo journal that can still be reversed
	Results  bool // the job has results to show
	Clear    bool // the list holds a finished job
}

// Allows reports whether a lists the action; actions it does not track are always allowed.
func (a JobActions) Allows(actionID string) bool {
	switch actionID {
	case keymap.ActionJobsCancel:
		return a.Cancel
	case keymap.ActionJobsSoftStop:
		return a.SoftStop
	case keymap.ActionJobsPause:
		return a.Pause
	case keymap.ActionJobsResume:
		return a.Resume || a.Retry
	case keymap.ActionJobsQueueUp:
		return a.MoveUp
	case keymap.ActionJobsQueueDown:
		return a.MoveDown
	case keymap.ActionJobsUndo:
		return a.Undo
	case keymap.ActionJobsShowResults:
		return a.Results
	case keymap.ActionJobsClearFinished:
		return a.Clear
	}
	return true
}

// FunctionKeysJobsView returns hints for the jobs screen footer: FunctionKeysJobs minus the
// actions avail rules out, with the Resume key relabeled "Retry" on a retryable job.
func FunctionKeysJobsView(avail JobActions) []FunctionKey {
	out := make([]FunctionKey, 0, len(FunctionKeysJobs))
	for _, fk := range FunctionKeysJobs {
		if !avail.Allows(fk.ActionID) {
			continue
		}
		if fk.ActionID == keymap.ActionJobsResume && avail.Retry {
			fk.Hint = "Retry"
		}
		out = append(out, fk)
	}
	return out
}

// FunctionKeysCommandsView is the footer legend while the Commands screen is active.
var FunctionKeysCommands = []FunctionKey{
	FooterEscClose,
	{Key: tcell.KeyF1, KeyLabel: "F1", Hint: "Help", ActionID: keymap.ActionAppShowHelp},
	{Key: tcell.KeyF8, KeyLabel: "F8", HintShiftPrefix: "Kill", ShiftKeyLabel: "S-F8", ShiftActionID: keymap.ActionCommandsKill, ShiftHint: "Kill", Hint: "Term", ActionID: keymap.ActionCommandsTerminate},
	FunctionKeyMenu,
	FunctionKeyQuit,
}

// FunctionKeysCommandsView returns hints for the Commands screen footer.
func FunctionKeysCommandsView() []FunctionKey { return FunctionKeysCommands }

// FunctionKeysMessagesView is the footer legend while the Messages screen is active.
var FunctionKeysMessages = []FunctionKey{
	FooterEscClose,
	{Key: tcell.KeyF1, KeyLabel: "F1", Hint: "Help", ActionID: keymap.ActionAppShowHelp},
	{Key: tcell.KeyF8, KeyLabel: "F8", Hint: "Clear", ActionID: keymap.ActionMessagesClear},
	FunctionKeyMenu,
	FunctionKeyQuit,
}

// FunctionKeysMessagesView returns hints for the Messages screen footer.
func FunctionKeysMessagesView() []FunctionKey { return FunctionKeysMessages }

// FunctionKeysFilePreviewStylePicker is the footer legend while the F3 style picker is open.
func FunctionKeysFilePreviewStylePicker() []FunctionKey {
	return []FunctionKey{
		FooterEscClose,
		{Key: tcell.KeyEnter, KeyLabel: "Enter", Hint: "Save"},
		FunctionKeyQuit,
	}
}

// FunctionKeysFilePreviewView is the footer legend while the full-screen preview is active.
// Esc is the primary exit key; Left also closes the view. toggleRawHint labels the F6 entry
// with what preview.toggle-raw would switch to; empty omits the entry rather than advertising
// an action that does nothing. launchedAsFileViewer is true when the app was started directly via `pc <file>`, where Esc
// quits the app just like F10 -- the separate "Esc Close" entry is omitted since it would
// duplicate F10 Quit rather than describe a distinct action. F3 is reserved for
// toggling direct-key chord hints in the `:` leader menu (menu.FunctionKeyLeaderMenuToggleChords),
// matching the file-list view, so it is not listed here. F1 Help, / Search, and F10 Quit carry no
// ActionID so their labels survive vi-motion mode: / is the standard search key, and
// q in the preview is bound to preview.close via the leader-menu overlay, so labelling Quit
// with a vi-motion letter would show a letter that doesn't actually quit.
func FunctionKeysFilePreviewView(toggleRawHint string, launchedAsFileViewer bool) []FunctionKey {
	out := []FunctionKey{}
	if !launchedAsFileViewer {
		out = append(out, FooterEscClose)
	}
	out = append(out,
		FunctionKey{Key: tcell.KeyF1, KeyLabel: "F1", Hint: "Help", AltActionID: keymap.ActionAppShowHelp},
		FunctionKey{Key: tcell.KeyRune, KeyLabel: "/", Hint: "Search"},
		FunctionKey{Key: tcell.KeyF4, KeyLabel: "F4", Hint: "Edit", ActionID: keymap.ActionFileEdit},
		FunctionKey{Key: tcell.KeyF5, KeyLabel: "F5", Hint: "Reload", ActionID: keymap.ActionPreviewReload},
	)
	if toggleRawHint != "" {
		out = append(out, FunctionKey{Key: tcell.KeyF6, KeyLabel: "F6", Hint: toggleRawHint, ActionID: keymap.ActionPreviewToggleRaw})
	}
	return append(out,
		FunctionKey{Key: tcell.KeyF8, KeyLabel: "F8", Hint: "Delete this", ActionID: keymap.ActionFileDelete},
		FunctionKey{Key: tcell.KeyF9, KeyLabel: "F9", Hint: "Style", ActionID: keymap.ActionPreviewThemePicker},
		FunctionKey{Key: tcell.KeyF10, KeyLabel: "F10", Hint: "Quit", AltActionID: keymap.ActionAppQuit},
	)
}

// FunctionKeysSelectedStripView returns hints for the footer while the selected strip has keyboard focus.
// F3 View and F4 Edit use the same handlers as the file list, targeting the highlighted strip row.
// F2 selects the unique parent directories of the whole selection (panel.select-parent-dirs) and F7
// goes to the selection's common root (panel.open-selected-root): [selected] binds them there in
// place of the user menu and Mkdir. The
// find-duplicates strip (dedup) has F3 only: marked files are not a selection to widen nor edited in place.
// The tree toggle names the mode it switches to: "Tree" from the flat list, "Flat" while tree is set.
func FunctionKeysSelectedStripView(clearSelectionLabel, treeLabel string, tree, dedup bool) []FunctionKey {
	out := []FunctionKey{{Key: tcell.KeyF1, KeyLabel: "F1", Hint: "Help", ActionID: keymap.ActionAppShowHelp}}
	if !dedup {
		out = append(out, FunctionKey{Key: tcell.KeyF2, KeyLabel: "F2", Hint: "Parent dirs", ActionID: keymap.ActionPanelSelectParentDirs})
	}
	out = append(out, FunctionKey{Key: tcell.KeyF3, KeyLabel: "F3", Hint: "View", ActionID: keymap.ActionFileView})
	if !dedup {
		out = append(out,
			FunctionKey{Key: tcell.KeyF4, KeyLabel: "F4", Hint: "Edit", ActionID: keymap.ActionFileEdit},
			FunctionKey{Key: tcell.KeyF7, KeyLabel: "F7", Hint: "Go to root", ActionID: keymap.ActionPanelOpenSelectedRoot},
		)
	}
	if clearSelectionLabel != "" {
		out = append(out, FunctionKey{KeyLabel: clearSelectionLabel, Hint: "Unselect all", ActionID: keymap.ActionPanelClearSelection})
	}
	if treeLabel != "" {
		hint := "Tree"
		if tree {
			hint = "Flat"
		}
		out = append(out, FunctionKey{KeyLabel: treeLabel, Hint: hint, ActionID: keymap.ActionPanelSelectedToggleTree})
	}
	out = append(out, FunctionKey{Key: tcell.KeyF10, KeyLabel: "F10", Hint: "Quit", ActionID: keymap.ActionAppQuit})
	return out
}

var fKeyNum = map[tcell.Key]int{
	tcell.KeyF1: 1, tcell.KeyF2: 2, tcell.KeyF3: 3, tcell.KeyF4: 4,
	tcell.KeyF5: 5, tcell.KeyF6: 6, tcell.KeyF7: 7, tcell.KeyF8: 8,
	tcell.KeyF9: 9, tcell.KeyF10: 10, tcell.KeyF11: 11, tcell.KeyF12: 12,
}

// FKeyNum returns the numeric F-key index (1..12) for a known F-key.
func FKeyNum(k tcell.Key) (int, bool) {
	n, ok := fKeyNum[k]
	return n, ok
}

// KeyLabel returns the F-key label for a numeric key, e.g. 5 → "F5".
func KeyLabel(n int) string {
	return "F" + strconv.Itoa(n)
}
