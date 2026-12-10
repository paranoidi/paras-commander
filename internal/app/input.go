package app

import (
	"cmp"
	"strings"
	"time"

	"github.com/paranoidi/paras-commander/internal/quickfilter"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/menu"
)

// InputMode describes the active input context for key routing.
type InputMode int

const (
	InputModeNormal InputMode = iota
	InputModeMessageDialog
	InputModeThemeDialog
	InputModeSortDialog
	InputModeConfigDialog
	InputModePreviewSettingsDialog
	InputModeDebounceCalibrateDialog
	InputModeKeyTestDialog
	InputModeWelcomeDialog
	InputModeGroupSelect
	InputModeFilterDialog
	InputModeMenu
	InputModeFilter
	InputModeFileDialog
	InputModeDialog
	InputModeJobsView
	InputModeCommandsView
	InputModeMessagesView
	InputModeCompareView
	InputModeDedupProgressDialog
	InputModeDedupReturnDialog
	InputModeDedupView
	InputModeUniqueView
	InputModeCopiesView
	InputModeFilePreviewView
	InputModePathPicker
	InputModeHistoryDialog
	InputModePinDialog
	InputModeFindDialog
	InputModeIndexFindDialog
	InputModeJumpDialog
	InputModeIndexTagsDialog
	InputModeIndexTagBrowseDialog
	InputModeColumnsDialog
	InputModeLeaderMenu
	InputModeHelpView
	InputModeHelpKeyPrompt
	InputModeIconLegendDialog
	InputModeHostKeyDialog
	InputModeElevateDialog
	InputModeArchivePasswordDialog
	InputModeSFTPConnectDialog
	InputModeCommandOutputDialog
	InputModeStatusCommandsDialog
)

// viewActiveForInput reports whether vm is the active view and eligible to receive
// view-specific key handling (no blocking dialog keys, no quick-filter UI in front).
func (a *App) viewActiveForInput(vm ui.ViewMode) bool {
	return a.model.ViewMode == vm && !a.model.AuxiliaryViewDialogKeysBlocked() && !a.inQuickFilterUI()
}

func (a *App) inputMode() InputMode {
	switch {
	case a.model.ElevateDialog.Open:
		return InputModeElevateDialog
	case a.model.ArchivePasswordDialog.Open:
		return InputModeArchivePasswordDialog
	case a.model.GroupSelectOverOutput():
		return InputModeGroupSelect
	case a.model.CommandOutputDialog.Open:
		return InputModeCommandOutputDialog
	case a.model.MessageDialog.Open:
		return InputModeMessageDialog
	case a.model.PathPicker.Open:
		return InputModePathPicker
	case a.model.HistoryDialog.Open:
		return InputModeHistoryDialog
	case a.model.PinDialog.Open:
		return InputModePinDialog
	case a.model.SFTPConnectDialog.Open:
		return InputModeSFTPConnectDialog
	case a.model.GroupSelect.Open:
		return InputModeGroupSelect
	case a.model.FilterDialog.Open:
		return InputModeFilterDialog
	case a.model.LeaderMenu.Open:
		return InputModeLeaderMenu
	case a.model.FindDialog.Open:
		return InputModeFindDialog
	case a.model.IndexFindDialog.Open:
		return InputModeIndexFindDialog
	case a.model.JumpDialog.Open:
		return InputModeJumpDialog
	case a.model.IndexTagsDialog.Open:
		return InputModeIndexTagsDialog
	case a.model.IndexTagBrowseDialog.Open:
		return InputModeIndexTagBrowseDialog
	case a.model.ColumnsDialog.Open:
		return InputModeColumnsDialog
	case a.model.HelpView.KeyPrompt:
		return InputModeHelpKeyPrompt
	case a.model.HelpView.Open:
		return InputModeHelpView
	case a.model.IconLegendDialog.Open:
		return InputModeIconLegendDialog
	case a.model.ThemeDialog.Open:
		return InputModeThemeDialog
	case a.model.SortDialog.Open:
		return InputModeSortDialog
	case a.model.StatusCommandsDialog.Open:
		return InputModeStatusCommandsDialog
	case a.model.ConfigDialog.Open:
		return InputModeConfigDialog
	case a.model.PreviewSettingsDialog.Open:
		return InputModePreviewSettingsDialog
	case a.model.DebounceCalibrateDialog.Open:
		return InputModeDebounceCalibrateDialog
	case a.model.KeyTestDialog.Open:
		return InputModeKeyTestDialog
	case a.model.WelcomeDialog.Open: // after the step dialogs it launches, which run on top of it
		return InputModeWelcomeDialog
	case a.model.HostKeyDialog.Open:
		return InputModeHostKeyDialog
	case a.model.FileDialog.Open:
		return InputModeFileDialog
	case a.model.ConflictDialog.Open:
		return InputModeDialog
	case a.model.DedupProgressDialog.Open:
		return InputModeDedupProgressDialog
	case a.model.DedupReturnDialog.Open:
		return InputModeDedupReturnDialog
	case a.viewActiveForInput(ui.ViewCompare):
		return InputModeCompareView
	case a.viewActiveForInput(ui.ViewDedup):
		return InputModeDedupView
	case a.viewActiveForInput(ui.ViewUnique):
		return InputModeUniqueView
	case a.viewActiveForInput(ui.ViewCopies):
		return InputModeCopiesView
	case a.viewActiveForInput(ui.ViewFilePreview):
		return InputModeFilePreviewView
	case a.viewActiveForInput(ui.ViewCommands):
		return InputModeCommandsView
	case a.viewActiveForInput(ui.ViewMessages):
		return InputModeMessagesView
	case a.viewActiveForInput(ui.ViewJobs):
		return InputModeJobsView
	case a.model.TransferDialog.Open, a.model.FlattenDialog.Open, a.model.QuitConfirm.Open, a.model.DedupEmptyDirsConfirm.Open, a.model.DedupKeepConfirm.Open, a.model.UndoConfirm.Open, a.model.OpenFilesConfirm.Open, a.model.DiskUsagePrompt.Open, a.model.FindRelocate.Open, a.model.StashRestoreDialog.Open, a.model.CompareSelection.Open:
		return InputModeDialog
	case a.model.Menu.Open:
		return InputModeMenu
	case a.inQuickFilterUI():
		return InputModeFilter
	default:
		return InputModeNormal
	}
}

// activeFooterKeys returns F-key hints filtered by current app state.
// Dialogs show Esc (close) first, then other keys (e.g. F10 quit). Normal mode shows all.
func (a *App) activeFooterKeys() []menu.FunctionKey {
	// Focused terminal panel receives every key (F5 is the shell's, not Copy) — a
	// populated footer would lie about who handles the F-keys.
	if a.terminalPanelHasKeyFocus() {
		return nil
	}
	if a.model.MessageDialog.Open {
		return footerWithEscClose([]menu.FunctionKey{
			menu.FunctionKeyQuit,
		})
	}
	if a.model.DedupProgressDialog.Open || a.model.DedupReturnDialog.Open {
		return footerWithEscClose([]menu.FunctionKey{
			menu.FunctionKeyQuit,
		})
	}
	if a.model.ThemeDialog.Open {
		rest := []menu.FunctionKey{menu.FunctionKeyQuit}
		rest = append(themeDialogOverlayFooterKeys(a.keys.ThemeDialog, a.model.ThemeDialog), rest...)
		return footerWithEscClose(rest)
	}
	if a.model.LeaderMenu.Open {
		if a.model.LeaderMenu.Kind == ui.LeaderMenuUser {
			return footerWithEscClose(append(
				editConfigFooterKeys(a.keys.UserMenu),
				menu.FunctionKeyQuit,
			))
		}
		if a.model.LeaderMenu.Kind == ui.LeaderMenuCopy {
			return footerWithEscClose([]menu.FunctionKey{
				menu.FunctionKeyQuit,
			})
		}
		if a.model.LeaderMenu.Kind == ui.LeaderMenuPreview {
			return footerWithEscClose([]menu.FunctionKey{
				menu.FunctionKeyLeaderMenuToggleChords,
				menu.FunctionKeyQuit,
			})
		}
		return footerWithEscClose([]menu.FunctionKey{
			menu.FunctionKeyLeaderMenuToggleChords,
			menu.FunctionKeyQuit,
		})
	}
	if a.model.FindDialog.Open {
		rest := []menu.FunctionKey{menu.FunctionKeyQuit}
		rest = append(findDialogOverlayFooterKeys(a.keys.FindDialog), rest...)
		return footerWithEscClose(rest)
	}
	if a.model.IndexFindDialog.Open {
		rest := []menu.FunctionKey{menu.FunctionKeyQuit}
		rest = append(findDialogOverlayFooterKeys(a.keys.FindDialog), rest...)
		return footerWithEscClose(rest)
	}
	if a.model.JumpDialog.Open {
		rest := []menu.FunctionKey{menu.FunctionKeyQuit}
		rest = append(openInPanelFooterKeys(a.keys.JumpDialog), rest...)
		return footerWithEscClose(rest)
	}
	if a.model.HistoryDialog.Open {
		rest := []menu.FunctionKey{menu.FunctionKeyQuit}
		rest = append(historyDialogOverlayFooterKeys(a.keys.HistoryDialog, a.model.HistoryDialog.BothPanels), rest...)
		return footerWithEscClose(rest)
	}
	if a.model.PinDialog.Open {
		rest := []menu.FunctionKey{menu.FunctionKeyQuit}
		rest = append(pinDialogOverlayFooterKeys(a.keys.PinDialog), rest...)
		return footerWithEscClose(rest)
	}
	if a.model.PathPicker.Open || a.model.ColumnsDialog.Open {
		return a.pathPickerColumnsFooterKeys()
	}
	if a.model.CommandOutputDialog.Open {
		return footerWithEscClose([]menu.FunctionKey{
			menu.FunctionKeyQuit,
		})
	}
	if a.keyTestCapturing() {
		return nil // every key is taken raw, the footer's hints would lie
	}
	if a.model.AnyModalOpen() {
		return a.primaryModalFooterKeys()
	}
	if a.model.Menu.Open {
		// Menu open: Esc closes menu / pulldown; F9 and F10 as before.
		return footerWithEscClose([]menu.FunctionKey{
			menu.FunctionKeyMenu,
			menu.FunctionKeyQuit,
		})
	}
	if a.model.IconLegendDialog.Open {
		return footerWithEscClose([]menu.FunctionKey{menu.FunctionKeyQuit})
	}
	if a.model.HelpView.KeyPrompt {
		return nil // every key is the one being looked up
	}
	if a.model.HelpView.Open {
		rest := []menu.FunctionKey{menu.FunctionKeyQuit}
		rest = append(helpDialogOverlayFooterKeys(a.keys.HelpDialog, a.model.HelpView.TextEdit), rest...)
		if a.model.HelpView.KeyFilter != "" {
			esc := menu.FooterEscClose
			esc.Hint = "Clear"
			return append([]menu.FunctionKey{esc}, rest...)
		}
		return footerWithEscClose(rest)
	}
	if keys, ok := a.auxiliaryViewFooterKeys(); ok {
		return keys
	}
	if a.model.ViewMode == ui.ViewBrowser &&
		a.model.ActiveSubFocus == ui.SubFocusSelectedStrip &&
		!a.inQuickFilterUI() {
		keys := a.selectedStripFooterKeys(false)
		if a.model.ViMotionMode {
			return viMotionFooterKeys(keys, a.keys.LeaderKey)
		}
		return keys
	}
	if a.model.ViMotionMode {
		return viMotionFooterKeys(menu.FunctionKeys, a.keys.LeaderKey)
	}
	return menu.FunctionKeys
}

// preferAltFooterKeys is the footer with [ui].prefer_function_keys off: every entry still labeled
// with an F-key shows the other key of its action instead (vi-motion letters and dialog-local
// entries carry no F-key or no action and are left alone). A Shift word (HintShiftPrefix) stays
// merged while its key is the Shift variant of the entry's key, otherwise it becomes an entry of
// its own (or is dropped when ShiftHint is empty). A footer click replays the new KeyLabel, so Key and Mod are cleared.
func (a *App) preferAltFooterKeys(keys []menu.FunctionKey) []menu.FunctionKey {
	if keymap.PreferFunctionKeys() {
		return keys
	}
	overlay := a.viewOverlayKeys()
	if a.stripHasFocus() {
		overlay = a.keys.SelectedStrip
	}
	label := func(id string) string {
		lbl := keymap.MenuBindingLabelPreferOverlay(a.keys.Global, overlay, id)
		if keymap.IsFunctionKey(lbl) { // the overlay binds only the F-key: the global binding is the other key
			if g := a.keys.Global.MenuBindingLabel(id); g != "" && !keymap.IsFunctionKey(g) {
				return g
			}
		}
		return lbl
	}
	out := make([]menu.FunctionKey, 0, len(keys)+2)
	for _, fk := range keys {
		id := cmp.Or(fk.ActionID, fk.AltActionID)
		if id == "" || !keymap.IsFunctionKey(fk.KeyLabel) {
			out = append(out, fk)
			continue
		}
		if lbl := label(id); lbl != "" && lbl != fk.KeyLabel {
			fk.KeyLabel, fk.Key, fk.Mod = lbl, tcell.KeyNUL, 0
		}
		if fk.ShiftActionID == "" || fk.HintShiftPrefix == "" {
			out = append(out, fk)
			continue
		}
		twin := label(fk.ShiftActionID)
		switch {
		case twin == "S-"+fk.KeyLabel:
			fk.ShiftKeyLabel = twin
			out = append(out, fk)
		case twin == "" || fk.ShiftHint == "":
			fk.HintShiftPrefix, fk.ShiftKeyLabel = "", ""
			out = append(out, fk)
		default:
			fk.HintShiftPrefix, fk.ShiftKeyLabel = "", ""
			out = append(out, fk, menu.FunctionKey{KeyLabel: twin, Hint: fk.ShiftHint, ActionID: fk.ShiftActionID})
		}
	}
	return out
}

// viMotionFooterKeys swaps each entry's KeyLabel for its vi-motion direct-fire letter (looked up
// by ActionID in letters, when the bound action has one) and drops HintShiftPrefix —
// Shift-alternative hints don't apply once bare letters dispatch actions directly in vi-motion
// mode.
func viMotionFooterKeys(fkeys []menu.FunctionKey, letters map[string]string) []menu.FunctionKey {
	out := make([]menu.FunctionKey, len(fkeys))
	for i, fk := range fkeys {
		fk.HintShiftPrefix, fk.ShiftKeyLabel = "", ""
		if letter, ok := letters[fk.ActionID]; ok {
			fk.KeyLabel = letter
		}
		out[i] = fk
	}
	return out
}

// editConfigFooterKeys is the "Edit config" footer hint of the overlay km, empty when ui.edit-config
// is unbound there. KeyLabel only: a footer click replays the binding, so a rebound chord still works.
func editConfigFooterKeys(km *keymap.Map) []menu.FunctionKey {
	if lbl := km.MenuBindingLabel(keymap.ActionEditConfig); lbl != "" {
		return []menu.FunctionKey{{KeyLabel: lbl, Hint: menu.EditConfigHint}}
	}
	return nil
}

// columnsDialogFooterKeys is the footer of the Columns dialog's current phase. KeyLabel only: a
// footer click replays the binding, so a rebound chord still works.
func (a *App) columnsDialogFooterKeys() []menu.FunctionKey {
	var out []menu.FunctionKey
	add := func(action, hint string) {
		if lbl := a.keys.ColumnsDialog.MenuBindingLabel(action); lbl != "" {
			out = append(out, menu.FunctionKey{KeyLabel: lbl, Hint: hint})
		}
	}
	switch a.model.ColumnsDialog.Phase {
	case dialog.ColumnsPhaseMain:
		add(keymap.ActionColumnsLoadProfile, "Load")
		add(keymap.ActionColumnsSaveProfile, "Save")
		out = append(out, editConfigFooterKeys(a.keys.ColumnsDialog)...)
	case dialog.ColumnsPhaseLoadPicker:
		add(keymap.ActionColumnsDefaultProfile, "Default")
		add(keymap.ActionColumnsDeleteProfile, "Delete")
	case dialog.ColumnsPhaseSavePrompt:
		add(keymap.ActionColumnsSaveProfile, "Overwrite")
	}
	return out
}

// patternDialogFooterKeys is the saved-pattern footer of the open Filter or Select group dialog's
// screen on top. KeyLabel only: a footer click replays the binding, so a rebound chord still works.
func (a *App) patternDialogFooterKeys() []menu.FunctionKey {
	if !a.model.FilterDialog.Open && !a.model.GroupSelect.Open {
		return nil
	}
	var out []menu.FunctionKey
	add := func(action, hint string) {
		if lbl := a.keys.PatternDialog.MenuBindingLabel(action); lbl != "" {
			out = append(out, menu.FunctionKey{KeyLabel: lbl, Hint: hint})
		}
	}
	switch phase := a.dialogCtrl.PatternDialogPhase(); {
	case phase == dialog.PatternPhaseMain:
		add(keymap.ActionPatternLoad, "Load")
		add(keymap.ActionPatternHistory, "History")
		add(keymap.ActionPatternSave, "Save")
	case phase == dialog.PatternPhaseSavePrompt:
		add(keymap.ActionPatternSave, "Overwrite")
	case a.dialogCtrl.PatternDeletePatternEligible():
		add(keymap.ActionPatternDelete, "Delete")
	}
	return out
}

// pathPickerColumnsFooterKeys builds footer hints for the PathPicker / ColumnsDialog overlay branch.
func (a *App) pathPickerColumnsFooterKeys() []menu.FunctionKey {
	rest := []menu.FunctionKey{menu.FunctionKeyQuit}
	if a.model.ColumnsDialog.Open {
		rest = append(a.columnsDialogFooterKeys(), rest...)
	}
	if a.dialogCtrl.BookmarkDialogDeleteFooterEligible() {
		if lbl := a.keys.BookmarkDialog.MenuBindingLabel(keymap.ActionBookmarkDelete); lbl != "" {
			rest = append([]menu.FunctionKey{{Key: tcell.KeyF8, KeyLabel: lbl, Hint: "Delete bookmark"}}, rest...)
		}
	}
	if a.dialogCtrl.BookmarkDialogOpenInPanelFooterEligible() {
		rest = append(openInPanelFooterKeys(a.keys.BookmarkDialog), rest...)
	}
	if a.dialogCtrl.FilePickerFooterEligible() {
		rest = append(append(findViewEditFooterKeys(a.keys.FindDialog), openInPanelFooterKeys(a.keys.FindDialog)...), rest...)
	}
	return footerWithEscClose(rest)
}

// primaryModalFooterKeys builds footer hints for the primary-modal branch (sort/config/
// group-select/file-dialog/SFTP-connect/path-picker/history/find/meta/user-menu/compare-merge dialogs).
func (a *App) primaryModalFooterKeys() []menu.FunctionKey {
	rest := []menu.FunctionKey{menu.FunctionKeyQuit}
	if a.model.ConfigDialog.Open && !a.model.ConfigDialog.EditStubConfirm && !a.model.ConfigDialog.ResetDefaultsConfirm {
		rest = append(editConfigFooterKeys(a.keys.ConfigDialog), rest...)
		if a.configFileExists() {
			rest = append([]menu.FunctionKey{{Key: tcell.KeyF8, KeyLabel: "F8", Hint: "Reset to defaults"}}, rest...)
		}
	}
	if a.model.PreviewSettingsDialog.Open {
		rest = append([]menu.FunctionKey{{Key: tcell.KeyF5, KeyLabel: "F5", Hint: "Auto detect"}}, rest...)
	}
	if hints := a.patternDialogFooterKeys(); len(hints) > 0 {
		rest = append(hints, rest...)
	}
	if hints := a.dialogCtrl.FlattenDialogOverlayFooterKeys(a.keys.FlattenDialog); len(hints) > 0 {
		rest = append(hints, rest...)
	}
	if hints := a.dialogCtrl.TransferDialogOverlayFooterKeys(a.keys.TransferDialog); len(hints) > 0 {
		rest = append(hints, rest...)
	}
	if hints := a.dialogCtrl.DestinationDialogOverlayFooterKeys(a.keys.TransferDialog); len(hints) > 0 {
		rest = append(hints, rest...)
	}
	if a.dialogCtrl.PathPickerHostFooterEligible() {
		var pathHints []menu.FunctionKey
		if lbl := a.keys.Global.MenuBindingLabel(keymap.ActionBookmarkOpen); lbl != "" {
			pathHints = append(pathHints, menu.FunctionKey{KeyLabel: lbl, Hint: "Bookmarks"})
		}
		if lbl := a.keys.Global.MenuBindingLabel(keymap.ActionPanelHistoryDialog); lbl != "" {
			pathHints = append(pathHints, menu.FunctionKey{KeyLabel: lbl, Hint: "History"})
		}
		if lbl := a.keys.Global.MenuBindingLabel(keymap.ActionPanelPinDialog); lbl != "" {
			pathHints = append(pathHints, menu.FunctionKey{KeyLabel: lbl, Hint: "Pinned"})
		}
		if lbl := a.keys.DialogInput.MenuBindingLabel(keymap.ActionDialogInputPathPickerAll); lbl != "" {
			pathHints = append(pathHints, menu.FunctionKey{KeyLabel: lbl, Hint: "All"})
		}
		if len(pathHints) > 0 {
			rest = append(pathHints, rest...)
		}
	}
	if a.dialogCtrl.MkdirDialogExtractFooterEligible() {
		if lbl := a.keys.MkdirDialog.MenuBindingLabel(keymap.ActionFileMkdirExtractCommonName); lbl != "" {
			rest = append([]menu.FunctionKey{{Key: tcell.KeyF7, KeyLabel: lbl, Hint: "Extract common name"}}, rest...)
		}
	}
	if a.dialogCtrl.DialogInputRestoreFooterEligible() {
		if lbl := a.keys.DialogInput.MenuBindingLabel(keymap.ActionDialogInputRestoreDefault); lbl != "" {
			rest = append([]menu.FunctionKey{{KeyLabel: lbl, Hint: "Default"}}, rest...)
		}
	}
	if a.dialogCtrl.MassRenameEditorFooterEligible() {
		rest = append([]menu.FunctionKey{{Key: tcell.KeyF4, KeyLabel: "F4", Hint: "Editor"}}, rest...)
	}
	if a.dialogCtrl.MassRenameDeletePatternFooterEligible() {
		if lbl := a.keys.MassRenameDialog.MenuBindingLabel(keymap.ActionFileMassRenameDeletePattern); lbl != "" {
			rest = append([]menu.FunctionKey{{Key: tcell.KeyF8, KeyLabel: lbl, Hint: "Delete pattern"}}, rest...)
		}
	}
	if a.dialogCtrl.MassRenameSavePatternFooterEligible() {
		if lbl := a.keys.MassRenameDialog.MenuBindingLabel(keymap.ActionFileMassRenameSavePattern); lbl != "" {
			rest = append([]menu.FunctionKey{{Key: tcell.KeyF5, KeyLabel: lbl, Hint: "Save pattern"}}, rest...)
		}
	}
	if a.dialogCtrl.MassRenameOverwritePatternFooterEligible() {
		if lbl := a.keys.MassRenameDialog.MenuBindingLabel(keymap.ActionFileMassRenameSavePattern); lbl != "" {
			rest = append([]menu.FunctionKey{{Key: tcell.KeyF5, KeyLabel: lbl, Hint: "Overwrite existing"}}, rest...)
		}
	}
	if a.dialogCtrl.MassRenameHistoryFooterEligible() {
		if lbl := a.keys.MassRenameDialog.MenuBindingLabel(keymap.ActionFileMassRenameHistory); lbl != "" {
			rest = append([]menu.FunctionKey{{Key: tcell.KeyF3, KeyLabel: lbl, Hint: "History"}}, rest...)
		}
	}
	if a.dialogCtrl.RunForEachHistoryFooterEligible() {
		if lbl := a.keys.RunForEachDialog.MenuBindingLabel(keymap.ActionFileRunForEachHistory); lbl != "" {
			rest = append([]menu.FunctionKey{{Key: tcell.KeyF3, KeyLabel: lbl, Hint: "History"}}, rest...)
		}
	}
	if a.dialogCtrl.MassRenameLoadPatternFooterEligible() {
		if lbl := a.keys.MassRenameDialog.MenuBindingLabel(keymap.ActionFileMassRenameLoadPattern); lbl != "" {
			rest = append([]menu.FunctionKey{{Key: tcell.KeyF2, KeyLabel: lbl, Hint: "Load pattern"}}, rest...)
		}
	}
	if a.dialogCtrl.RenameDialogFooterEligible() {
		if a.dialogCtrl.RenameEncodingFooterEligible() {
			if lbl := a.keys.RenameDialog.MenuBindingLabel(keymap.ActionFileRenameOpenEncoding); lbl != "" {
				rest = append([]menu.FunctionKey{{Key: tcell.KeyF4, KeyLabel: lbl, Hint: "Encoding"}}, rest...)
			}
		}
		if lbl := a.keys.RenameDialog.MenuBindingLabel(keymap.ActionFileRenameOpenSlugify); lbl != "" {
			rest = append([]menu.FunctionKey{{Key: tcell.KeyF3, KeyLabel: lbl, Hint: "Slugify"}}, rest...)
		}
		if lbl := a.keys.RenameDialog.MenuBindingLabel(keymap.ActionFileRenameOpenSanitize); lbl != "" {
			rest = append([]menu.FunctionKey{{Key: tcell.KeyF2, KeyLabel: lbl, Hint: "Sanitize"}}, rest...)
		}
	}
	return footerWithEscClose(rest)
}

// auxiliaryViewFooter is the footer of a results view: its own hints, F9 Menu and F10 Quit, Esc to
// close and F1 Help after it.
func (a *App) auxiliaryViewFooter(hints []menu.FunctionKey) []menu.FunctionKey {
	hints = append(hints,
		menu.FunctionKeyMenu,
		menu.FunctionKeyQuit,
	)
	out := footerWithEscClose(hints)
	f1 := menu.FunctionKey{Key: tcell.KeyF1, KeyLabel: "F1", Hint: "Help", ActionID: keymap.ActionAppShowHelp}
	out = append(out[:1], append([]menu.FunctionKey{f1}, out[1:]...)...)
	return a.viMotionAuxiliaryFooterKeys(out)
}

// auxiliaryViewFooterKeys builds footer hints for FilePreview/Compare/Dedup/Commands/Messages/Jobs
// views. Returns ok=false when none of those views is active so the caller falls through.
func (a *App) auxiliaryViewFooterKeys() ([]menu.FunctionKey, bool) {
	if a.model.ViewMode == ui.ViewFilePreview && !a.inQuickFilterUI() {
		if a.model.FilePreviewThemePicker.Open {
			return menu.FunctionKeysFilePreviewStylePicker(), true
		}
		out := menu.FunctionKeysFilePreviewView(
			a.previewCtrl.FilePreviewToggleRawHint(),
			a.launchedFileViewer,
		)
		if a.model.ViMotionMode {
			out = viMotionFooterKeys(out, a.keys.PreviewMenuKey)
		}
		return out, true
	}
	if a.model.ViewMode == ui.ViewCompare && a.model.CompareFilterDialog.Open && a.model.CompareFilterDialog.Mode == dialog.CompareFilterModeSelect {
		var rest []menu.FunctionKey
		if lbl := a.keys.CompareSelect.MenuBindingLabel(keymap.ActionCompareSelectSaveDefault); lbl != "" {
			rest = append(rest, menu.FunctionKey{KeyLabel: lbl, Hint: "Save as default"})
		}
		return footerWithEscClose(rest), true
	}
	if a.model.ViewMode == ui.ViewCompare && !a.inQuickFilterUI() {
		return a.auxiliaryViewFooter(compareViewFooterKeys(a.keys.Global, a.keys.Compare, a.model.CompareView.Filter, a.model.CompareView.IgnoreEmpty)), true
	}
	if a.model.ViewMode == ui.ViewDedup && a.model.DedupView.FocusSelected {
		return a.viMotionAuxiliaryFooterKeys(a.selectedStripFooterKeys(true)), true
	}
	if a.model.ViewMode == ui.ViewDedup && !a.inQuickFilterUI() {
		return a.auxiliaryViewFooter(dedupViewFooterKeys(a.keys.Global, a.keys.Dedup, a.model.DedupView.TreeDirs)), true
	}
	if a.model.ViewMode == ui.ViewUnique && !a.inQuickFilterUI() {
		return a.auxiliaryViewFooter(uniqueViewFooterKeys(a.keys.Global, a.keys.Unique)), true
	}
	if a.model.ViewMode == ui.ViewCopies && !a.inQuickFilterUI() {
		return a.auxiliaryViewFooter(copiesViewFooterKeys(a.keys.Global)), true
	}
	if a.model.ViewMode == ui.ViewCommands && !a.inQuickFilterUI() {
		return a.viMotionAuxiliaryFooterKeys(menu.FunctionKeysCommandsView()), true
	}
	if a.model.ViewMode == ui.ViewMessages && !a.inQuickFilterUI() {
		return a.viMotionAuxiliaryFooterKeys(menu.FunctionKeysMessagesView()), true
	}
	if a.model.ViewMode == ui.ViewJobs && !a.inQuickFilterUI() {
		if a.jobsCtrl.DetailFocused() {
			return a.viMotionAuxiliaryFooterKeys(menu.FunctionKeysJobsDetailView), true
		}
		return a.viMotionAuxiliaryFooterKeys(menu.FunctionKeysJobsView(a.jobsCtrl.SelectedJobActions())), true
	}
	return nil, false
}

// viMotionAuxiliaryFooterKeys applies viMotionFooterKeys to one of the 5 secondary views'
// footer hints (Compare/Dedup/Commands/Messages/Jobs) when vi-motion mode is on, mirroring how
// activeFooterKeys already does this for the browser's own menu.FunctionKeys.
func (a *App) viMotionAuxiliaryFooterKeys(keys []menu.FunctionKey) []menu.FunctionKey {
	if !a.model.ViMotionMode {
		return keys
	}
	return viMotionFooterKeys(keys, a.keys.LeaderKey)
}

func footerWithEscClose(rest []menu.FunctionKey) []menu.FunctionKey {
	out := make([]menu.FunctionKey, 0, len(rest)+1)
	out = append(out, menu.FooterEscClose)
	out = append(out, rest...)
	return out
}

// findDialogOverlayFooterKeys is the footer of Find and its twin Find in index: the marking keys
// and Open.
func findDialogOverlayFooterKeys(keys *keymap.Map) []menu.FunctionKey {
	if keys == nil {
		return nil
	}
	return append(findDialogMarkingFooterKeys(keys), openInPanelFooterKeys(keys)...)
}

// openInPanelFooterKeys is the one source of the "Open ◄" / "Open ►" footer hints shown by the
// overlays that bind ActionOpenInPrimary / ActionOpenInSecondary (find, pin, bookmarks, history).
func openInPanelFooterKeys(keys *keymap.Map) []menu.FunctionKey {
	if keys == nil {
		return nil
	}
	var out []menu.FunctionKey
	if lbl := keys.MenuBindingLabel(keymap.ActionOpenInPrimary); lbl != "" {
		out = append(out, menu.FunctionKey{KeyLabel: lbl, Hint: "Open ◄"})
	}
	if lbl := keys.MenuBindingLabel(keymap.ActionOpenInSecondary); lbl != "" {
		out = append(out, menu.FunctionKey{KeyLabel: lbl, Hint: "Open ►"})
	}
	return out
}

// findViewEditFooterKeys is the one source of the find.view / find.edit footer hints (Find, Find in
// index and the file-list picker).
func findViewEditFooterKeys(keys *keymap.Map) []menu.FunctionKey {
	var out []menu.FunctionKey
	if lbl := keys.MenuBindingLabel(keymap.ActionFindView); lbl != "" {
		out = append(out, menu.FunctionKey{KeyLabel: lbl, Hint: "View"})
	}
	if lbl := keys.MenuBindingLabel(keymap.ActionFindEdit); lbl != "" {
		out = append(out, menu.FunctionKey{KeyLabel: lbl, Hint: "Edit"})
	}
	return out
}

func findDialogMarkingFooterKeys(keys *keymap.Map) []menu.FunctionKey {
	var out []menu.FunctionKey
	if lbl := keys.MenuBindingLabel(keymap.ActionFindSelectParentDirs); lbl != "" {
		out = append(out, menu.FunctionKey{KeyLabel: lbl, Hint: "Parent dirs"})
	}
	out = append(out, findViewEditFooterKeys(keys)...)
	out = appendSelectFooterKey(out, keys, keymap.ActionFindSelectAll, keymap.ActionFindUnselectAll, "Select all")
	return appendSelectFooterKey(out, keys, keymap.ActionFindSelectGroup, keymap.ActionFindUnselectGroup, "Select group")
}

// appendSelectFooterKey appends the footer entry of a select action with its unselect twin as
// the Shift-alternative "Unselect" word.
func appendSelectFooterKey(out []menu.FunctionKey, keys *keymap.Map, selectID, unselectID, hint string) []menu.FunctionKey {
	return appendShiftTwinFooterKey(out, keys, selectID, unselectID, hint, "Unselect", "Un"+strings.ToLower(hint[:1])+hint[1:])
}

// appendShiftTwinFooterKey appends the footer entry of action mainID with twinID as its
// Shift-alternative shiftWord, or one entry each (twinHint naming twinID) when the two bindings
// are not a key and its Shift variant.
func appendShiftTwinFooterKey(out []menu.FunctionKey, keys *keymap.Map, mainID, twinID, hint, shiftWord, twinHint string) []menu.FunctionKey {
	mainKey := keys.MenuBindingLabel(mainID)
	twinKey := keys.MenuBindingLabel(twinID)
	mainEntry := menu.FunctionKey{KeyLabel: mainKey, Hint: hint, ActionID: mainID}
	twinEntry := menu.FunctionKey{KeyLabel: twinKey, Hint: twinHint, ActionID: twinID}
	switch {
	case mainKey != "" && twinKey == "S-"+mainKey:
		mainEntry.HintShiftPrefix, mainEntry.ShiftKeyLabel = shiftWord, twinKey
		return append(out, mainEntry)
	case mainKey != "" && twinKey != "":
		return append(out, mainEntry, twinEntry)
	case mainKey != "":
		return append(out, mainEntry)
	case twinKey != "":
		return append(out, twinEntry)
	}
	return out
}

// themeDialogOverlayFooterKeys is the theme picker's footer: its auto reload toggle and the
// preview page cycler, each with its state.
func themeDialogOverlayFooterKeys(keys *keymap.Map, st dialog.ThemeDialogState) []menu.FunctionKey {
	if keys == nil {
		return nil
	}
	onOff := func(on bool) string {
		if on {
			return " on"
		}
		return " off"
	}
	var out []menu.FunctionKey
	if lbl := keys.MenuBindingLabel(keymap.ActionThemeToggleAutoReload); lbl != "" {
		out = append(out, menu.FunctionKey{KeyLabel: lbl, Hint: "Reload" + onOff(st.AutoReload)})
	}
	return appendShiftTwinFooterKey(out, keys, keymap.ActionThemeNextPreview, keymap.ActionThemePrevPreview, "Next", "Back", "Prev")
}

func pinDialogOverlayFooterKeys(keys *keymap.Map) []menu.FunctionKey {
	if keys == nil {
		return nil
	}
	var out []menu.FunctionKey
	if lbl := keys.MenuBindingLabel(keymap.ActionPinView); lbl != "" {
		out = append(out, menu.FunctionKey{KeyLabel: lbl, Hint: "View"})
	}
	out = append(out, openInPanelFooterKeys(keys)...)
	return appendShiftTwinFooterKey(out, keys, keymap.ActionPinRemove, keymap.ActionPinRemoveAll, "Remove", "All", "Remove all")
}

// clearAllNavCoalesces drops every held-nav debounce (panel sync, previews, name hint, dedup).
func (a *App) clearAllNavCoalesces() {
	a.clearPanelSyncFollowNavCoalesce()
	a.previewCtrl.ClearNavCoalesces()
	a.clearCursorNameHintNavCoalesce()
	a.dedupCtrl.ReleaseNavHold()
}

func (a *App) prepareGlobalQuitShortcutCleanup() {
	a.clearAllNavCoalesces()
	if a.inQuickFilterUI() {
		a.cancelActiveQuickFilter()
	}
}

// handleGlobalKeyIntercepts handles the pre-dispatch global key intercepts that apply
// regardless of input mode: terminal-panel focus, F10/Shift-F10 quit, quit-immediate,
// nav-coalesce clearing, disk-usage clear, jobs-answer-blocker, and global show-help.
// handled reports whether handleKey should return (quit, rendered) immediately.
func (a *App) handleGlobalKeyIntercepts(event *tcell.EventKey, resolvedAction string) (handled, quit, rendered bool) {
	// Focused terminal panel owns every key before the global intercepts below —
	// F10 must reach htop, F1 must reach the shell, only [terminal] chords are ours.
	if a.terminalPanelHasKeyFocus() {
		return true, false, a.handleTerminalPanelKey(event)
	}
	// Global F10 quit - works from any mode, any dialog, any menu.
	// Shift+F10 defaults to app.quit-immediate and must not fall through to plain F10.
	if event.Key() == tcell.KeyF10 {
		if event.Modifiers()&tcell.ModShift != 0 {
			if id, ok := a.keys.Global.Lookup(event); ok && id == keymap.ActionAppQuitImmediate {
				a.prepareGlobalQuitShortcutCleanup()
				return true, a.handleQuitImmediate(), false
			}
		} else {
			a.prepareGlobalQuitShortcutCleanup()
			if a.model.QuitConfirm.Open {
				a.model.QuitConfirm = dialog.QuitConfirmState{}
				a.stopWorker()
				return true, true, false
			}
			return true, a.handleQuit(), false
		}
	}

	if id, ok := a.keys.Global.Lookup(event); ok && id == keymap.ActionAppQuitImmediate {
		a.prepareGlobalQuitShortcutCleanup()
		return true, a.handleQuitImmediate(), false
	}

	if !a.panelSyncFollowHeldListNav(resolvedAction, event) {
		a.clearPanelSyncFollowNavCoalesce()
		a.previewCtrl.ClearQuickViewNavCoalesce()
		a.clearCursorNameHintNavCoalesce()
	}
	if !a.previewCtrl.CarouselPreviewHeldListNav(resolvedAction, event) {
		a.previewCtrl.ClearCarouselPreviewNavCoalesce()
	}
	if !a.model.ModalDialogOpen() {
		if resolvedAction == keymap.ActionPanelDiskUsageClear {
			a.clearAllDiskUsageData()
			a.render()
			return true, false, true
		}
	}

	if resolvedAction == keymap.ActionJobsAnswerBlocker {
		if rendered := a.jobsCtrl.HandleAnswerBlockerKey(); rendered {
			a.render()
			return true, false, true
		}
		return true, false, false
	}

	// The one dispatch point of help.legend: from the open help dialog or the open legend, whatever
	// key it is bound to. Opening the legend closes help, so the legend itself must be admitted here.
	// Runs before app.show-help, so a chord bound to both toggles the legend.
	if (a.model.HelpView.Open || a.model.IconLegendDialog.Open) && a.keys.HelpDialog != nil {
		if id, ok := a.keys.HelpDialog.Lookup(event); ok && id == keymap.ActionHelpLegend {
			if a.model.IconLegendDialog.Open {
				a.closeIconLegendDialog()
			} else {
				a.openIconLegendDialog()
			}
			a.render()
			return true, false, true
		}
	}

	// Global show-help (F1 by default). Toggles: closes if already open,
	// otherwise closes menu or quick filter first and opens.
	if resolvedAction == keymap.ActionAppShowHelp {
		if a.model.IconLegendDialog.Open { // no text field here, so a rune alias closes it too
			a.closeIconLegendDialog()
			a.render()
			return true, false, true
		}
		if a.model.HelpView.Open {
			a.closeHelpDialog()
			a.render()
			return true, false, true
		}
		// Do not open help from other modal dialogs. A rune alias (e.g. "?") must fall
		// through uninterrupted so dialog text fields still receive it as literal input;
		// F1 has no text meaning so it can still be safely consumed here.
		if a.model.ModalDialogOpen() {
			if event.Key() == tcell.KeyRune {
				return false, false, false
			}
			return true, false, false
		}
		if a.model.Menu.Open {
			a.closeMenu()
		}
		if a.inQuickFilterUI() {
			a.cancelActiveQuickFilter()
		}
		a.openHelpDialog()
		a.render()
		return true, false, true
	}

	return false, false, false
}

// inputModeKeyHandlers maps InputMode values whose key handling is exactly "run the
// mode's key handler, then render" to that handler (returning quit). Extracting these
// collapses roughly two dozen near-identical switch cases that used to live in
// handleKey into one map lookup, keeping handleKey's cyclomatic complexity under the
// gocyclo threshold. Modes with extra logic around the handler call (InputModeFindDialog's
// partial-repaint check, InputModeLeaderMenu's per-menu close checks, InputModeFileDialog's
// overlay repaint, InputModeFilter's fall-through) stay in handleKey's switch below.
var inputModeKeyHandlers = map[InputMode]func(*App, *tcell.EventKey) bool{
	InputModeCommandOutputDialog: func(a *App, ev *tcell.EventKey) bool {
		a.commandsCtrl.HandleOutputDialogKey(ev)
		return false
	},
	InputModeMessageDialog: func(a *App, ev *tcell.EventKey) bool {
		a.handleMessageDialogKey(ev)
		return false
	},
	InputModePathPicker: func(a *App, ev *tcell.EventKey) bool {
		a.dialogCtrl.HandlePathPickerKey(ev)
		return false
	},
	InputModeHistoryDialog: func(a *App, ev *tcell.EventKey) bool {
		a.handleHistoryDialogKey(ev)
		return false
	},
	InputModeIndexFindDialog: func(a *App, ev *tcell.EventKey) bool {
		a.fileindexCtrl.HandleFindKey(ev)
		return false
	},
	InputModeJumpDialog: func(a *App, ev *tcell.EventKey) bool {
		a.jumpCtrl.HandleKey(ev)
		return false
	},
	InputModeIndexTagsDialog: func(a *App, ev *tcell.EventKey) bool {
		a.fileindexCtrl.HandleTagKey(ev)
		return false
	},
	InputModeIndexTagBrowseDialog: func(a *App, ev *tcell.EventKey) bool {
		a.fileindexCtrl.HandleBrowseTagsKey(ev)
		return false
	},
	InputModePinDialog: func(a *App, ev *tcell.EventKey) bool {
		a.pinCtrl.HandleDialogKey(ev)
		return false
	},
	InputModeSFTPConnectDialog: func(a *App, ev *tcell.EventKey) bool {
		a.handleSFTPConnectDialogKey(ev)
		return false
	},
	InputModeColumnsDialog: func(a *App, ev *tcell.EventKey) bool {
		a.metaCtrl.HandleDialogKey(ev)
		return false
	},
	InputModeIconLegendDialog: func(a *App, ev *tcell.EventKey) bool {
		a.handleIconLegendKey(ev)
		return false
	},
	InputModeHelpView: func(a *App, ev *tcell.EventKey) bool {
		return a.handleHelpDialogKey(ev)
	},
	InputModeThemeDialog: func(a *App, ev *tcell.EventKey) bool {
		a.handleThemeDialogKey(ev)
		return false
	},
	InputModeStatusCommandsDialog: func(a *App, ev *tcell.EventKey) bool {
		a.handleStatusCommandsDialogKey(ev)
		return false
	},
	InputModeSortDialog: func(a *App, ev *tcell.EventKey) bool {
		a.handleSortDialogKey(ev)
		return false
	},
	InputModeConfigDialog: func(a *App, ev *tcell.EventKey) bool {
		a.handleConfigDialogKey(ev)
		return false
	},
	InputModePreviewSettingsDialog: func(a *App, ev *tcell.EventKey) bool {
		a.handlePreviewSettingsDialogKey(ev)
		return false
	},
	InputModeDebounceCalibrateDialog: func(a *App, ev *tcell.EventKey) bool {
		a.handleDebounceCalibrateDialogKey(ev)
		return false
	},
	InputModeKeyTestDialog: func(a *App, ev *tcell.EventKey) bool {
		a.handleKeyTestDialogKey(ev)
		return false
	},
	InputModeWelcomeDialog: func(a *App, ev *tcell.EventKey) bool {
		a.handleWelcomeDialogKey(ev)
		return false
	},
	InputModeGroupSelect: func(a *App, ev *tcell.EventKey) bool {
		a.handleGroupSelectKey(ev)
		return false
	},
	InputModeFilterDialog: func(a *App, ev *tcell.EventKey) bool {
		return a.dialogCtrl.HandleFilterDialogKey(ev)
	},
	InputModeElevateDialog: func(a *App, ev *tcell.EventKey) bool {
		a.handleElevateDialogKey(ev)
		return false
	},
	InputModeArchivePasswordDialog: func(a *App, ev *tcell.EventKey) bool {
		a.handleArchivePasswordDialogKey(ev)
		return false
	},
	InputModeHostKeyDialog: func(a *App, ev *tcell.EventKey) bool {
		a.handleHostKeyDialogKey(ev)
		return false
	},
	InputModeJobsView: func(a *App, ev *tcell.EventKey) bool {
		return a.jobsCtrl.HandleJobsViewKey(ev)
	},
	InputModeCommandsView: func(a *App, ev *tcell.EventKey) bool {
		return a.handleCommandsViewKey(ev)
	},
	InputModeCompareView: func(a *App, ev *tcell.EventKey) bool {
		return a.handleCompareViewKey(ev)
	},
	InputModeDedupProgressDialog: func(a *App, ev *tcell.EventKey) bool {
		a.dedupCtrl.HandleProgressDialogKey(ev)
		return false
	},
	InputModeDedupReturnDialog: func(a *App, ev *tcell.EventKey) bool {
		a.dedupCtrl.HandleReturnDialogKey(ev)
		return false
	},
	InputModeDedupView: func(a *App, ev *tcell.EventKey) bool {
		return a.handleDedupViewKey(ev)
	},
	InputModeUniqueView: func(a *App, ev *tcell.EventKey) bool {
		return a.handleUniqueViewKey(ev)
	},
	InputModeCopiesView: func(a *App, ev *tcell.EventKey) bool {
		return a.handleCopiesViewKey(ev)
	},
	InputModeMessagesView: func(a *App, ev *tcell.EventKey) bool {
		return a.handleMessagesViewKey(ev)
	},
	InputModeFilePreviewView: func(a *App, ev *tcell.EventKey) bool {
		return a.previewCtrl.HandleFilePreviewViewKey(ev)
	},
	InputModeDialog: func(a *App, ev *tcell.EventKey) bool {
		return a.handleDialogKey(ev)
	},
	InputModeMenu: func(a *App, ev *tcell.EventKey) bool {
		return a.handleMenuKey(ev)
	},
}

func (a *App) handleKey(event *tcell.EventKey) (quit bool, rendered bool) {
	a.mouse.keyed = true // hides every hover until the pointer reports again (mouseState.hovers)
	a.clearPanelTitleHover()
	if a.cancelPanelDrag() {
		a.render() // the key may not paint, and the span must go
	}
	if a.inputMode() == InputModeHelpKeyPrompt { // ahead of every intercept: F10 or Esc is just the key asked about
		a.filterHelpByKey(event)
		a.render()
		return false, true
	}
	if a.keyTestCapturing() { // likewise: probing and Explain are about the raw key, so nothing may act on it first
		a.handleKeyTestRawKey(event)
		a.render()
		return false, true
	}
	a.deferDiskIdleSortOnUserActivity()
	a.deferMetaIdleSortOnUserActivity()
	resolvedAction := a.actionFromKeyEvent(event)
	if handled, iquit, irendered := a.handleGlobalKeyIntercepts(event, resolvedAction); handled {
		return iquit, irendered
	}
	if a.dispatchDialogButton(event) {
		return false, true
	}

	mode := a.inputMode()
	if (mode == InputModeDedupView || mode == InputModeUniqueView || mode == InputModeCopiesView) && a.model.EmbeddedPanelFocused() {
		// The view's embedded panel takes the browser's key path; the view's own actions still
		// reach the view first (actionFromKeyEvent, tryDispatchTreeViews).
		mode = InputModeNormal
	}
	if handler, ok := inputModeKeyHandlers[mode]; ok {
		quit := handler(a, event)
		if !quit && mode == InputModeJobsView && a.jobsCtrl.ScrollKey(event) && a.shouldDeferNavPaint() {
			a.deferNavPaint(noRowPanel)
			return false, true
		}
		a.render()
		return quit, true
	}

	switch mode {
	case InputModeFindDialog:
		if resolvedAction == keymap.ActionAppLeaderMenu {
			a.openFindLeaderMenu()
			a.render()
			return false, true
		}
		wasOpen := a.model.FindDialog.Open
		gsWasOpen := a.model.GroupSelect.Open
		primaryPath := a.model.Primary.PathString()
		secondaryPath := a.model.Secondary.PathString()
		a.findCtrl.HandleDialogKey(event)
		panelsChanged := a.model.Primary.PathString() != primaryPath || a.model.Secondary.PathString() != secondaryPath
		if !wasOpen || !a.model.FindDialog.Open || (!gsWasOpen && a.model.GroupSelect.Open) || panelsChanged {
			a.render()
		} else if !a.paintFindDialogOverlay() {
			a.render()
		}
		return false, true
	case InputModeLeaderMenu:
		if st := a.model.LeaderMenu; st.Open && resolvedAction != "" && resolvedAction == leaderMenuToggleAction[st.Kind] {
			a.closeLeaderMenu()
			a.render()
			return false, true
		}
		quit := a.handleLeaderMenuKey(event)
		if !quit {
			a.render()
		}
		return quit, true
	case InputModeFileDialog:
		quit := a.dialogCtrl.HandleFileDialogKey(event)
		// Overlay-repaint only the dialog when it stayed open and no sub-modal opened (a path
		// picker flips inputMode away); paintFileDialogOverlay itself declines when the dialog's
		// area changed. Anything else needs a full render.
		if !a.model.FileDialog.Open || a.inputMode() != InputModeFileDialog || !a.paintFileDialogOverlay() {
			a.render()
		}
		return quit, true
	case InputModeFilter:
		if fQuit, fRendered, handled := a.handleFilterLeaderKey(event, resolvedAction); handled {
			return fQuit, fRendered
		}
		// If neither function key nor filter key, fall through to action dispatch.
	default: // InputModeNormal
		if a.model.ViewMode == ui.ViewBrowser && a.model.ActiveSubFocus == ui.SubFocusSelectedStrip {
			if a.handleSelectedStripKey(event) {
				a.render()
				return false, true
			}
		}
		// vi-motion mode: hjkl act like the arrow-key nav actions, and every leader-menu
		// letter fires its action directly without opening the ":" menu first.
		viMotionNav := false
		if a.model.ViMotionMode && keymap.IsPlainPrintableRune(event) {
			switch tcellshim.EventRune(event) {
			case 'h':
				resolvedAction = keymap.ActionNavParent
				viMotionNav = true
			case 'j':
				resolvedAction = keymap.ActionNavDown
				viMotionNav = true
			case 'k':
				resolvedAction = keymap.ActionNavUp
				viMotionNav = true
			case 'l':
				resolvedAction = keymap.ActionNavOpenCurrent
				viMotionNav = true
			default:
				actionID, ok := a.keys.ActionForLeaderKey(tcellshim.EventRune(event))
				if a.stripFilterFocused() {
					actionID, ok = a.keys.ActionForLeaderKeyInView(tcellshim.EventRune(event), keymap.HelpSelectedStrip)
				}
				if ok {
					quit := a.dispatchActionLikeKeyboardShortcut(actionID)
					a.render()
					return quit, true
				}
			}
		}
		// Plain printable keys start the quick filter. Skipped when vi-motion mode just
		// remapped this rune to a nav action above (h/j/k/l), matching a real arrow-key
		// press, which shouldStartFilter would never intercept either.
		if !viMotionNav && a.shouldStartFilter(event) {
			a.handleFilterKey(event)
			a.render()
			return false, true
		}
	}
	// Action dispatch path for normal mode and unhandled filter keys.
	nextAction := resolvedAction
	if nextAction == "" {
		// Alt+letter opens the corresponding pulldown menu directly.
		if event.Key() == tcell.KeyRune && keymap.AltLetterModifiers(event.Modifiers()) {
			if a.model.ViewMode == ui.ViewBrowser && a.model.ActiveSubFocus == ui.SubFocusSelectedStrip {
				return false, false
			}
			if a.openMenuByShortcut(tcellshim.EventRune(event)) {
				a.render()
				return false, true
			}
		}
		return false, false
	}
	if isNavParentBackspaceEvent(event, nextAction) && a.navParentBackspaceGuarded.Load() {
		a.armNavParentBackspaceGuard() // keep guard alive while key is still held
		return false, false
	}
	quit, rendered = a.finishResolvedKeyboardAction(nextAction)
	if rendered {
		if a.browserListNavPartialRenderEligibleFor(nextAction) {
			if listNavAction(nextAction) && a.shouldDeferNavPaint() {
				a.deferNavPaint(a.model.ActivePanel)
				return quit, rendered
			}
			a.renderBrowserListNavUpdate(a.model.ActivePanel, listNavAction(nextAction))
		} else {
			a.render()
		}
	}
	return quit, rendered
}

// browserListNavPartialRenderEligibleFor reports whether actionID's render can repaint only the
// active panel (cursor-only list nav or a folder change), per browserListNavPartialRenderEligible.
func (a *App) browserListNavPartialRenderEligibleFor(actionID string) bool {
	if !listNavAction(actionID) && !browserFolderChangeNavAction(actionID) {
		return false
	}
	return a.browserListNavPartialRenderEligible()
}

// handleFilterLeaderKey handles the InputModeFilter case in handleKey. handled=false means
// neither a bound action nor a filter key matched, so the caller falls through to normal
// action dispatch.
func (a *App) handleFilterLeaderKey(event *tcell.EventKey, resolvedAction string) (quit, rendered, handled bool) {
	// Bound actions (same keymap as normal browser mode, F-keys included so modifiers
	// like Shift+F6 keep their own binding) dismiss the filter unless the key is
	// filter-local (typing, match cycling, Insert, etc.).
	if resolvedAction != "" && !a.quickFilterRetainsKey(event, resolvedAction) {
		a.cancelActiveQuickFilter()
		fqQuit, fqRendered := a.finishResolvedKeyboardAction(resolvedAction)
		if fqRendered {
			a.render()
		}
		return fqQuit, fqRendered, true
	}
	// Filter keys (printable, navigation, etc.) update the filter.
	if a.shouldHandleFilterKey(event) {
		a.handleFilterKey(event)
		a.render()
		return false, true, true
	}
	return false, false, false
}

// quickFilterRetainsKey reports keys that stay on the quick-filter input path even when
// the same chord is bound to a panel action (match cycling, Insert, query editing).
func (a *App) quickFilterRetainsKey(event *tcell.EventKey, resolvedAction string) bool {
	if resolvedAction == keymap.ActionPanelCloseTab {
		return true // closing a tab is ignored while typing a filter, which tab-N would cancel
	}
	switch event.Key() {
	case tcell.KeyUp, tcell.KeyDown, tcell.KeyInsert, tcell.KeyHome, tcell.KeyEnd:
		return true
	case tcell.KeyEsc:
		// Esc always means "cancel the quick filter" here, even if a user binds it globally:
		// handleFilterLeaderKey's "bound actions dismiss the filter and dispatch normally"
		// path would otherwise also run that action as a side effect of cancelling.
		return true
	}
	if keymap.IsPlainPrintableRune(event) {
		// Space is always filter text while typing, even though it's bound to
		// panel.toggle-tree — otherwise a space in the query would expand/collapse
		// the selected row and drop out of the filter.
		if tcellshim.EventRune(event) == ' ' {
			return true
		}
		return resolvedAction == ""
	}
	f := a.activeQuickFilter()
	switch event.Key() {
	case tcell.KeyBackspace:
		if event.Modifiers()&tcell.ModCtrl != 0 {
			return f.Editing || f.Active
		}
		return f.Editing || f.Query != ""
	case tcell.KeyEnter:
		return f.Editing && strings.TrimSpace(f.Query) == ""
	default:
		return false
	}
}

// finishResolvedKeyboardAction runs copy/move/quit or dispatch for a resolved keybinding.
// The second return is whether the caller should render; quit does not render (matches prior handleKey behavior).
func (a *App) finishResolvedKeyboardAction(nextAction string) (quit bool, rendered bool) {
	switch nextAction {
	case keymap.ActionCopy:
		a.dialogCtrl.ActivateCopyAction()
		return false, true
	case keymap.ActionMove:
		a.dialogCtrl.ActivateMoveAction()
		return false, true
	case keymap.ActionAppQuit:
		return a.handleQuit(), false
	case keymap.ActionAppQuitImmediate:
		return a.handleQuitImmediate(), false
	default:
		if quit := a.dispatch(nextAction); quit {
			return true, false
		}
		return false, true
	}
}

// shouldStartFilter reports whether a plain printable rune should start the quick filter.
func (a *App) shouldStartFilter(event *tcell.EventKey) bool {
	if !keymap.IsPlainPrintableRune(event) {
		return false
	}
	if _, ok := a.keys.Global.Lookup(event); ok {
		// Printable keys bound in the keymap run their action instead of opening quick filter (e.g. '-' unselect group).
		return false
	}
	return a.fileListFocused() &&
		(a.model.ViewMode != ui.ViewBrowser || a.model.ActiveSubFocus != ui.SubFocusInactivePreview) &&
		!a.model.QuickFilterStartBlocked()
}

func (a *App) shouldHandleFilterKey(event *tcell.EventKey) bool {
	return filterRetainsKey(a.activeQuickFilter(), event, a.keys.Global)
}

// filterRetainsKey reports whether an open quick filter f consumes event itself.
func filterRetainsKey(f quickfilter.Filter, event *tcell.EventKey, global *keymap.Map) bool {
	if keymap.IsPlainPrintableRune(event) {
		if tcellshim.EventRune(event) == ' ' {
			return true
		}
		if id, ok := global.Lookup(event); ok {
			return id == keymap.ActionAppLeaderMenu
		}
		return true
	}
	switch event.Key() {
	case tcell.KeyEsc, tcell.KeyCtrlL:
		return f.Editing || f.Active
	case tcell.KeyUp, tcell.KeyDown, tcell.KeyInsert, tcell.KeyHome, tcell.KeyEnd:
		return f.Editing || f.Active
	case tcell.KeyBackspace:
		if event.Modifiers()&tcell.ModCtrl != 0 {
			return f.Editing || f.Active
		}
		return f.Editing || f.Query != ""
	case tcell.KeyEnter:
		if f.Editing && strings.TrimSpace(f.Query) == "" {
			return true
		}
		return f.Active && strings.TrimSpace(f.Query) != ""
	default:
		return false
	}
}

func (a *App) stripFilterFocused() bool {
	return a.model.ViewMode == ui.ViewBrowser && a.model.ActiveSubFocus == ui.SubFocusSelectedStrip
}

func (a *App) activeQuickFilter() quickfilter.Filter {
	if a.stripFilterFocused() {
		return a.focusedPanel().Strip.Filter
	}
	return a.focusedPanel().Filter
}

func (a *App) cancelActiveQuickFilter() {
	if a.stripFilterFocused() {
		a.focusedPanel().CancelStripFilter(a.selectedStripViewportRows(a.focusedPanelID()))
		return
	}
	a.focusedPanel().CancelFilter(a.focusedViewportRows())
}

// dispatchActionLikeKeyboardShortcut runs the same effects as the bound key in normal browser mode.
// Returns true when the app should exit immediately from handleQuit.
func (a *App) dispatchActionLikeKeyboardShortcut(actionID string) bool {
	switch actionID {
	case keymap.ActionPanelDiskUsageClear:
		a.clearAllDiskUsageData()
		return false
	case keymap.ActionCopy:
		a.dialogCtrl.ActivateCopyAction()
		return false
	case keymap.ActionMove:
		a.dialogCtrl.ActivateMoveAction()
		return false
	case keymap.ActionAppQuit:
		return a.handleQuit()
	case keymap.ActionAppQuitImmediate:
		return a.handleQuitImmediate()
	case keymap.ActionAppShowHelp:
		if !a.model.HelpView.Open && !a.model.ModalDialogOpen() {
			if a.model.Menu.Open {
				a.closeMenu()
			}
			if a.inQuickFilterUI() {
				a.cancelActiveQuickFilter()
			}
			a.openHelpDialog()
		}
		return false
	default:
		return a.dispatch(actionID)
	}
}

func (a *App) doListNav(move func()) {
	a.previewCtrl.EnsureCarouselChildCacheBeforeListNav()
	a.previewCtrl.BeginCarouselPreviewNavCoalesce()
	move()
	a.armPanelSyncFollowNavCoalesceAfterListNav()
	a.previewCtrl.ArmQuickViewNavCoalesceAfterListNav()
	a.previewCtrl.ArmCarouselPreviewNavCoalesceAfterListNav()
	a.armCursorNameHintNavCoalesceAfterListNav()
}

// toggleViMotion flips vi-motion mode; a no-op when [ui] vi_motion is off.
func (a *App) toggleViMotion() {
	if a.config.UI.ViMotion {
		a.model.ViMotionMode = !a.model.ViMotionMode
	}
}

func (a *App) dispatch(actionID string) bool {
	if a.previewCtrl.TryDispatchFilePreviewFocus(actionID) {
		return false
	}
	if a.previewCtrl.TryDispatchQuickViewPreviewScroll(actionID) {
		return false
	}
	if a.tryDispatchSelectedStrip(actionID) {
		return false
	}
	if a.tryDispatchTreeViews(actionID) {
		return false
	}
	if a.jobsCtrl.TryDispatch(actionID) {
		return false
	}
	if a.fileindexCtrl.Dispatch(actionID) {
		return false
	}
	if a.tryDispatchMessages(actionID) {
		return false
	}
	if a.commandsCtrl.TryDispatch(actionID) {
		return false
	}
	if a.tryDispatchCompare(actionID) {
		return false
	}
	if handled, quit := a.tryDispatchNavigation(actionID); handled {
		return quit
	}
	if a.tryDispatchSelectionActions(actionID) {
		return false
	}
	if a.tryDispatchPanelLayout(actionID) {
		return false
	}
	if a.dialogCtrl.TryDispatchFileOps(actionID) {
		return false
	}
	if a.previewCtrl.TryDispatchFileView(actionID) {
		return false
	}
	viewportRows := a.focusedViewportRows()
	activePanel := a.focusedPanel()
	switch actionID {
	case keymap.ActionAppOpenMenu:
		a.openMenu()
	case keymap.ActionPanelFindDuplicates:
		a.openFindDuplicates()
	case keymap.ActionDedupOpen:
		a.showKeptDuplicates()
	case keymap.ActionPanelFilterDialog:
		a.dialogCtrl.OpenFilterDialog()
	case keymap.ActionAppDropToShell:
		a.dropToShell()
	case keymap.ActionAppShellInsertPaths:
		a.shellInsertPaths()
	case keymap.ActionTerminalTogglePanel:
		a.toggleTerminalPanelVisible()
	case keymap.ActionTerminalFocus:
		a.toggleTerminalPanelFocus()
	case keymap.ActionPanelRefresh:
		a.reloadActive("Panel refreshed")
	case keymap.ActionPanelExternalBrowser:
		a.openPanelPathInExternalBrowser(a.focusedPanelID())
	case keymap.ActionPanelDiskUsageScan:
		if a.model.ViewMode == ui.ViewBrowser { // disk usage is a browser-pair feature
			a.requestDiskUsageScanForPanel(a.model.ActivePanel)
		}
	case keymap.ActionPanelDirSize:
		a.scanCursorDirSize()
	case keymap.ActionPanelSwitch:
		if a.model.QuickViewEnabled {
			a.switchPanel()
		} else if a.previewCtrl.FilePreviewOpen() {
			a.previewCtrl.CycleSubFocusForTabWithPreview()
		} else {
			a.switchPanel()
		}
	case keymap.ActionPanelFocusSelected:
		a.toggleSelectedStripFocus()
	case keymap.ActionPanelOpenSelectedRoot:
		a.navigateToSelectedRoot()
	case keymap.ActionPanelSelectParentDirs:
		a.selectParentDirs()
	case keymap.ActionPanelColumns:
		a.metaCtrl.OpenDialog(a.model.ActivePanel)
	case keymap.ActionPanelMetaEdit:
		a.metaCtrl.EditMetaFile()
	case keymap.ActionPanelFilterOpen:
		if a.stripFilterFocused() {
			a.focusedPanel().OpenStripFilter(a.selectedStripViewportRows(a.focusedPanelID()))
		} else {
			activePanel.OpenFilter(viewportRows)
		}
		a.clearTransientMessage()
	case keymap.ActionBookmarkOpen:
		a.dialogCtrl.OpenBookmarkDialog()
	case keymap.ActionNavNavigateTo:
		if a.fileListFocused() {
			a.dialogCtrl.OpenNavigateToDialog()
		}
	case keymap.ActionBookmarkAdd:
		a.dialogCtrl.OpenAddBookmarkDialog()
	case keymap.ActionRemoteSFTPLink:
		a.openSFTPConnectDialog()
	case keymap.ActionPanelToggleSync:
		a.toggleSyncFollow()
	case keymap.ActionPanelHistoryDialog:
		// Keyboard/menu shortcut targets whichever panel is active (left vs right).
		a.openHistoryDialog(a.focusedPanelID())
	case keymap.ActionPanelPinDialog:
		a.pinCtrl.OpenDialog()
	case keymap.ActionPanelGitFilterMenu:
		a.toggleGitFilterMenu()
	case keymap.ActionPanelFolderColorMenu:
		a.openFolderColorMenu(a.focusedPanelID())
	case keymap.ActionPanelFindDialog:
		a.openFindDialog(a.focusedPanelID())
	case keymap.ActionPanelJumpDialog:
		a.openJumpDialog(a.focusedPanelID())
	case keymap.ActionAppUserMenu:
		a.toggleUserMenu()
	case keymap.ActionAppLeaderMenu:
		a.toggleBuiltinLeaderMenu()
	case keymap.ActionAppCopyMenu:
		a.toggleCopyMenu()
	case keymap.ActionClipboardCopyFileURL,
		keymap.ActionClipboardCopyDirURL,
		keymap.ActionClipboardCopyFilename,
		keymap.ActionClipboardCopyFilenameWithoutExt,
		keymap.ActionClipboardCopyFileContents,
		keymap.ActionClipboardCopyGitFilePath,
		keymap.ActionClipboardCopyGitDirPath:
		a.copyToClipboard(actionID)
	case keymap.ActionClipboardGitMenu:
		a.openCopyGitMenu()
	case keymap.ActionAppUserMenuEdit:
		a.editUserMenu()
	case keymap.ActionUIOpenTheme, keymap.ActionUIOpenConfig, keymap.ActionPreviewSettingsDialog,
		keymap.ActionUIWelcome, keymap.ActionUICalibrateDebounce, keymap.ActionUITestKeyboard, keymap.ActionUIReloadConfig:
		a.runOptionsAction(actionID)
	case keymap.ActionUIStatusCommands:
		a.openStatusCommandsDialog()
	case keymap.ActionPanelViMotionToggle:
		a.toggleViMotion()
	case keymap.ActionMenuFileChattr:
		a.setUnsupportedMessage("Chattr")
	case keymap.ActionDevShowInfo:
		a.setTransientMessage("Example info message", ui.MessageUrgencyInfo)
	case keymap.ActionDevShowWarn:
		a.setTransientMessage("Example warn message", ui.MessageUrgencyWarn)
	case keymap.ActionDevShowError:
		a.setTransientMessage("Example error message", ui.MessageUrgencyError)
	case keymap.ActionDevShowSuccess:
		a.setTransientMessage("Example success message", ui.MessageUrgencySuccess)
	case keymap.ActionDevShowLongInfo:
		a.setTransientMessage(devLongMessage("info"), ui.MessageUrgencyInfo)
	case keymap.ActionDevShowLongWarn:
		a.setTransientMessage(devLongMessage("warn"), ui.MessageUrgencyWarn)
	case keymap.ActionDevShowLongError:
		a.setTransientMessage(devLongMessage("error"), ui.MessageUrgencyError)
	case keymap.ActionDevShowLongSuccess:
		a.setTransientMessage(devLongMessage("success"), ui.MessageUrgencySuccess)
	case keymap.ActionDevDemoDeleteBar:
		a.devDeleteBarDemoStart = time.Now()
	case keymap.ActionDevDemoMoveBar:
		a.devMoveBarDemoStart = time.Now()
	}
	return false
}

func (a *App) handleFilterKey(event *tcell.EventKey) {
	if a.stripFilterFocused() {
		a.handleStripFilterKey(event)
		return
	}
	activePanel := a.focusedPanel()
	viewportRows := a.focusedViewportRows()
	switch event.Key() {
	case tcell.KeyEsc:
		activePanel.CancelFilter(viewportRows)
	case tcell.KeyUp:
		activePanel.CycleFilterMatch(-1, viewportRows)
	case tcell.KeyDown:
		activePanel.CycleFilterMatch(1, viewportRows)
	case tcell.KeyHome:
		activePanel.MoveFilterCursorHome()
	case tcell.KeyEnd:
		activePanel.MoveFilterCursorEnd()
	case tcell.KeyEnter:
		if activePanel.Filter.Query != "" {
			activePanel.CancelFilter(viewportRows)
			if _, err := activePanel.Enter(viewportRows); err != nil {
				a.setErrorMessage("Enter failed", err)
			}
		} else {
			activePanel.AcceptFilter(viewportRows)
		}
	case tcell.KeyInsert:
		activePanel.CancelFilter(viewportRows)
		activePanel.ToggleSelectionAndAdvance(viewportRows)
	case tcell.KeyBackspace:
		if event.Modifiers()&tcell.ModCtrl != 0 {
			activePanel.ClearFilter(viewportRows)
		} else {
			activePanel.BackspaceFilter(viewportRows)
			// If backspace just deactivated the filter (Editing→false, Query empty),
			// arm the guard so the next key-repeat backspace does not trigger nav.parent.
			if !activePanel.Filter.Editing && activePanel.Filter.Query == "" {
				a.armNavParentBackspaceGuard()
			}
		}
	case tcell.KeyCtrlL:
		activePanel.ClearFilter(viewportRows)
	case tcell.KeyRune:
		if keymap.IsPlainPrintableRune(event) {
			activePanel.AppendFilterRune(tcellshim.EventRune(event), viewportRows)
		}
	}
}

func (a *App) handleStripFilterKey(event *tcell.EventKey) {
	p := a.focusedPanel()
	vr := a.selectedStripViewportRows(a.model.ActivePanel)
	switch event.Key() {
	case tcell.KeyEsc:
		p.CancelStripFilter(vr)
	case tcell.KeyUp:
		p.CycleStripFilterMatch(-1, vr)
	case tcell.KeyDown:
		p.CycleStripFilterMatch(1, vr)
	case tcell.KeyEnter:
		if p.Strip.Filter.Query != "" {
			p.CancelStripFilter(vr)
			a.navigateFromSelectedStrip()
		} else {
			p.AcceptStripFilter(vr)
		}
	case tcell.KeyInsert:
		p.ToggleOrRemoveStripSelection()
		if p.SelectedStripCount() == 0 {
			p.CancelStripFilter(0)
			a.model.ActiveSubFocus = ui.SubFocusFileList
			return
		}
		p.CycleStripFilterMatch(1, vr)
	case tcell.KeyBackspace:
		if event.Modifiers()&tcell.ModCtrl != 0 {
			p.ClearStripFilter(vr)
		} else {
			p.BackspaceStripFilter(vr)
		}
	case tcell.KeyCtrlL:
		p.ClearStripFilter(vr)
	case tcell.KeyRune:
		if keymap.IsPlainPrintableRune(event) {
			p.AppendStripFilterRune(tcellshim.EventRune(event), vr)
		}
	}
}

func (a *App) inQuickFilterUI() bool {
	f := a.activeQuickFilter()
	return f.Active || f.Editing
}

func (a *App) handleSelectedStripKey(event *tcell.EventKey) bool {
	if a.model.ViMotionMode && !a.inQuickFilterUI() {
		if remapped, ok := viMotionSelectedStripKey(event); ok {
			if remapped == nil {
				return true
			}
			event = remapped
		}
	}
	p := a.focusedPanel()
	vr := a.selectedStripViewportRows(a.model.ActivePanel)
	switch event.Key() {
	case tcell.KeyUp:
		p.MoveSelectedStrip(-1, vr)
		return true
	case tcell.KeyDown:
		p.MoveSelectedStrip(1, vr)
		return true
	case tcell.KeyPgUp:
		step := vr
		if step < 1 {
			step = 1
		}
		p.MoveSelectedStrip(-step, vr)
		return true
	case tcell.KeyPgDn:
		step := vr
		if step < 1 {
			step = 1
		}
		p.MoveSelectedStrip(step, vr)
		return true
	case tcell.KeyHome:
		p.SelectedStripTop(vr)
		return true
	case tcell.KeyEnd:
		p.SelectedStripBottom(vr)
		return true
	case tcell.KeyEnter:
		a.navigateFromSelectedStrip()
		return true
	case tcell.KeyInsert, tcell.KeyDelete:
		p.ToggleOrRemoveStripSelection()
		if p.SelectedStripCount() == 0 {
			p.CancelStripFilter(0)
			a.model.ActiveSubFocus = ui.SubFocusFileList
		}
		return true
	default:
		return false
	}
}

// viMotionSelectedStripKey maps vi-motion hjkl to strip-local navigation keys. ok=false leaves
// the event unchanged (fall through to filter text or outer vi-motion leader dispatch).
// remapped=nil means the key was consumed with no action (e.g. h has no strip equivalent).
func viMotionSelectedStripKey(event *tcell.EventKey) (remapped *tcell.EventKey, ok bool) {
	if !keymap.IsPlainPrintableRune(event) {
		return nil, false
	}
	switch tcellshim.EventRune(event) {
	case 'j':
		return tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), true
	case 'k':
		return tcell.NewEventKey(tcell.KeyUp, "", tcell.ModNone), true
	case 'l':
		return tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone), true
	case 'h':
		return nil, true
	default:
		return nil, false
	}
}

// devLongMessage is a dev-menu test toast long enough to clip on the banner and wrap in the
// Messages log.
func devLongMessage(kind string) string {
	return "Example long " + kind + " message: the quick brown fox jumps over the lazy dog while " +
		"the lantern flickers above the harbor, the copper kettle whistles in the kitchen, and the " +
		"marching band rehearses the same three bars until every window on the street is open."
}
