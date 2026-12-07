package app

import (
	"path/filepath"

	"github.com/gdamore/tcell/v2"
	comparectrl "github.com/paranoidi/paras-commander/internal/apphandler/compare"
	comparepkg "github.com/paranoidi/paras-commander/internal/compare"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/menu"
)

const compareNothingToRename = "Nothing to rename on this side"

func (a *App) openComparePanels() {
	if ui.IsAuxiliaryView(a.model.ViewMode) {
		return // compareCtrl.Open would refuse; don't ask about the selection first
	}
	a.resolveSelectionBeforeCompare(a.compareCtrl.Open)
}

func (a *App) closeCompareView() {
	a.compareCtrl.Close()
}

func (a *App) pollCompareUpdates(payload comparectrl.WakePayload) bool {
	return a.compareCtrl.PollUpdates(payload)
}

func (a *App) tryDispatchCompare(actionID string) bool {
	switch actionID {
	case keymap.ActionPanelComparePanels:
		if a.model.ViewMode == ui.ViewCompare {
			a.closeCompareView()
		} else {
			a.openComparePanels()
		}
		return true
	case keymap.ActionCompareClose:
		if a.model.ViewMode == ui.ViewCompare {
			a.closeCompareView()
		}
		return true
	case keymap.ActionCompareCycleFilter:
		if a.model.ViewMode == ui.ViewCompare {
			a.compareCtrl.OpenFilterDialog()
		}
		return true
	case keymap.ActionCompareFilterLeftOnly:
		a.setCompareCategories(comparepkg.FilterPrimaryOnly)
		return true
	case keymap.ActionCompareFilterRightOnly:
		a.setCompareCategories(comparepkg.FilterSecondaryOnly)
		return true
	case keymap.ActionCompareFilterModified:
		a.setCompareCategories(comparepkg.FilterContentDiff)
		return true
	case keymap.ActionCompareFilterRelocated:
		a.setCompareCategories(comparepkg.FilterRelocated)
		return true
	case keymap.ActionCompareFilterAll:
		a.setCompareCategories(comparepkg.FilterAll)
		return true
	case keymap.ActionCompareResetFilter:
		if a.model.ViewMode == ui.ViewCompare {
			a.compareCtrl.SetFilter(comparepkg.FilterAll)
			a.model.CompareView.NameFilter, a.model.CompareView.NameFilterLabel = nil, ""
		}
		return true
	case keymap.ActionCompareFilterDialog:
		if a.model.ViewMode == ui.ViewCompare {
			a.dialogCtrl.OpenFilterDialog()
		}
		return true
	case keymap.ActionCompareRefresh:
		if a.model.ViewMode == ui.ViewCompare {
			a.compareCtrl.Refresh()
		}
		return true
	case keymap.ActionCompareMerge:
		if a.model.ViewMode == ui.ViewCompare {
			a.compareCtrl.OpenMergeDialog()
		}
		return true
	case keymap.ActionPanelSwitch:
		if a.model.ViewMode != ui.ViewCompare {
			return false
		}
		a.compareCtrl.ToggleColumnFocus()
		return true
	case keymap.ActionPanelSelectToggle:
		if a.model.ViewMode != ui.ViewCompare {
			return false
		}
		if conflicts := a.compareCtrl.ToggleColumnSelection(); conflicts {
			a.setTransientMessage("Removed conflicting selections", ui.MessageUrgencyWarn)
		}
		a.moveCompareSelection(1)
		return true
	case keymap.ActionPanelSelectRange:
		if a.model.ViewMode != ui.ViewCompare {
			return false
		}
		res, added := a.compareCtrl.SelectColumnRange()
		a.announceRange(res, added)
		if res == primitive.RangeStarted {
			a.moveCompareSelection(1)
		}
		return true
	case keymap.ActionPanelPinToggle:
		if a.model.ViewMode != ui.ViewCompare {
			return false
		}
		a.pinCtrl.ToggleCompareSelection()
		return true
	case keymap.ActionPanelSelectGroup:
		if a.model.ViewMode != ui.ViewCompare {
			return false
		}
		a.compareCtrl.OpenSelectDialog(true)
		return true
	case keymap.ActionPanelUnselectGroup:
		if a.model.ViewMode != ui.ViewCompare {
			return false
		}
		a.compareCtrl.OpenSelectDialog(false)
		return true
	case keymap.ActionPanelInvertSelection:
		if a.model.ViewMode != ui.ViewCompare {
			return false
		}
		a.compareCtrl.InvertColumnSelection()
		return true
	case keymap.ActionPanelClearSelection:
		if a.model.ViewMode != ui.ViewCompare {
			return false
		}
		a.compareCtrl.ClearColumnSelection()
		return true
	case keymap.ActionFileDelete:
		if a.model.ViewMode != ui.ViewCompare {
			return false
		}
		a.openCompareDeleteDialog()
		return true
	case keymap.ActionPanelExternalBrowser:
		if a.model.ViewMode != ui.ViewCompare {
			return false
		}
		a.compareOpenInExternalBrowser()
		return true
	case keymap.ActionCompareToggleEmpty:
		if a.model.ViewMode == ui.ViewCompare {
			a.compareCtrl.ToggleIgnoreEmpty()
		}
		return true
	case keymap.ActionCompareRelocatedName:
		if a.model.ViewMode == ui.ViewCompare {
			a.compareCtrl.ToggleRelocatedName()
		}
		return true
	case keymap.ActionCompareRename:
		if a.model.ViewMode == ui.ViewCompare {
			a.openCompareRenameDialog()
		}
		return true
	case keymap.ActionCompareMassRename:
		if a.model.ViewMode == ui.ViewCompare {
			a.openCompareMassRenameDialog()
		}
		return true
	default:
		return false
	}
}

// setCompareCategories replaces the category checkboxes with f, leaving the name filter alone.
func (a *App) setCompareCategories(f comparepkg.Filter) {
	if a.model.ViewMode == ui.ViewCompare {
		a.compareCtrl.SetFilter(f)
	}
}

// compareOpenInExternalBrowser reveals the focused column's file directory, or that side's
// panel directory when the row has no entry there.
func (a *App) compareOpenInExternalBrowser() {
	if path, _, ok := a.compareCtrl.SelectedColumnTarget(); ok {
		a.openDirInExternalBrowser(pathloc.Dir(path))
		return
	}
	a.openPanelPathInExternalBrowser(a.model.CompareView.FocusedPanelID())
}

// openCompareDeleteDialog deletes the focused column's panel selection (set with Space) or,
// without one, the file under the cursor on that side.
func (a *App) openCompareDeleteDialog() {
	panelID := a.model.CompareView.FocusedPanelID()
	if len(a.panelByID(panelID).SelectedPaths) > 0 {
		a.dialogCtrl.RunWithResolvedSelection(panelID, "Delete", func() { a.dialogCtrl.OpenDeleteDialog(panelID) })
		return
	}
	path, _, ok := a.compareCtrl.SelectedColumnTarget()
	if !ok {
		a.setTransientMessage("Nothing to delete on this side", ui.MessageUrgencyInfo)
		return
	}
	a.dialogCtrl.OpenDeleteDialogForPath(path, filepath.Base(path))
}

// openCompareRenameDialog renames the file under the cursor in the focused column.
func (a *App) openCompareRenameDialog() {
	path, _, ok := a.compareCtrl.SelectedColumnTarget()
	if !ok {
		a.setTransientMessage(compareNothingToRename, ui.MessageUrgencyInfo)
		return
	}
	a.dialogCtrl.OpenRenameDialogForPath(path)
}

// openCompareMassRenameDialog mass-renames the focused column's panel selection or, without one,
// the file under the cursor on that side.
func (a *App) openCompareMassRenameDialog() {
	panelID := a.model.CompareView.FocusedPanelID()
	p := a.panelByID(panelID)
	if len(p.SelectedPaths) > 0 {
		a.dialogCtrl.RunWithResolvedSelection(panelID, "Mass rename", func() { a.dialogCtrl.OpenMassRenameDialog(p) })
		return
	}
	path, _, ok := a.compareCtrl.SelectedColumnTarget()
	if !ok {
		a.setTransientMessage(compareNothingToRename, ui.MessageUrgencyInfo)
		return
	}
	a.dialogCtrl.OpenMassRenameDialogForPath(path)
}

// compareVisibleRows returns the merged twin-panel list row count used for Compare-list
// paging and scroll-into-view math (must match drawCompareView's PanelListRows).
func (a *App) compareVisibleRows() int {
	width, height := a.screen.Size()
	layout := a.layoutForTerminalSize(width, height)
	rect := ui.MergeTwinPanelRects(layout.Primary, layout.Secondary, a.model.SplitOrientation)
	return ui.PanelListRows(rect)
}

// moveCompareSelection moves the Compare-list cursor by delta rows (clamped), scrolling into
// view. Shared by the raw arrow-key handling below and by help-dialog activation.
func (a *App) moveCompareSelection(delta int) {
	rows := a.compareCtrl.FilteredRows()
	st := &a.model.CompareView
	sel := max(0, st.Selected+delta)
	if len(rows) > 0 && sel > len(rows)-1 {
		sel = len(rows) - 1
	}
	st.Selected = sel
	a.compareCtrl.EnsureSelectionVisible(a.compareVisibleRows())
}

// selectCompareEdge moves the Compare-list cursor to the first (toEnd=false) or last
// (toEnd=true) row.
func (a *App) selectCompareEdge(toEnd bool) {
	rows := a.compareCtrl.FilteredRows()
	st := &a.model.CompareView
	if toEnd {
		if len(rows) > 0 {
			st.Selected = len(rows) - 1
		}
	} else {
		st.Selected = 0
	}
	a.compareCtrl.EnsureSelectionVisible(a.compareVisibleRows())
}

func (a *App) handleCompareViewKey(event *tcell.EventKey) bool {
	if a.model.CompareFilterDialog.Open {
		if id, ok := a.keys.CompareSelect.Lookup(event); ok && id == keymap.ActionCompareSelectSaveDefault &&
			a.model.CompareFilterDialog.Mode == dialog.CompareFilterModeSelect {
			a.saveCompareSelectDefault()
			return false
		}
		a.compareCtrl.HandleFilterDialogKey(event)
		return false
	}
	if a.model.CompareMergeDialog.Open {
		a.compareCtrl.HandleMergeDialogKey(event)
		return false
	}
	if a.model.ViMotionMode {
		event = keymap.RemapViMotionKey(event)
	}
	if event.Key() == tcell.KeyEsc {
		a.closeCompareView()
		return false
	}
	if event.Modifiers() == tcell.ModNone { // Alt+arrows are history keys, which Compare does not have
		switch event.Key() {
		case tcell.KeyLeft:
			a.compareCtrl.MoveColumnFocus(-1)
			return false
		case tcell.KeyRight:
			a.compareCtrl.MoveColumnFocus(1)
			return false
		}
	}

	nextAction := a.actionFromKeyEvent(event)
	if result, handled := a.dispatchAuxiliaryViewCommonKeys(event, nextAction); handled {
		return result
	}
	if nextAction != "" && a.tryDispatchCompare(nextAction) {
		return false
	}
	if nextAction != "" && a.tryDispatchAuxiliaryScreens(nextAction) {
		return false
	}
	if nextAction == keymap.ActionPanelExternalBrowser {
		a.dispatch(nextAction)
		return false
	}

	visible := a.compareVisibleRows()
	switch event.Key() {
	case tcell.KeyUp:
		a.moveCompareSelection(-1)
	case tcell.KeyDown:
		a.moveCompareSelection(1)
	case tcell.KeyPgUp:
		a.moveCompareSelection(-visible)
	case tcell.KeyPgDn:
		a.moveCompareSelection(visible)
	case tcell.KeyHome:
		a.selectCompareEdge(false)
	case tcell.KeyEnd:
		a.selectCompareEdge(true)
	case tcell.KeyEnter:
		a.compareCtrl.DiscardReturn()
		a.compareCtrl.NavigateFromSelection(visible)
		a.closeCompareView()
	}
	return false
}

func compareViewFooterKeys(global, keys *keymap.Map, filter comparepkg.Filter, ignoreEmpty bool) []menu.FunctionKey {
	if keys == nil {
		return nil
	}
	var out []menu.FunctionKey
	if lbl := keys.MenuBindingLabel(keymap.ActionCompareCycleFilter); lbl != "" {
		filterLabel := comparepkg.FilterLabel(filter)
		out = append(out, menu.FunctionKey{
			KeyLabel:        lbl,
			Hint:            "Category",
			HintShiftPrefix: filterLabel,
			ActionID:        keymap.ActionCompareCycleFilter,
		})
	}
	if lbl := keys.MenuBindingLabel(keymap.ActionCompareToggleEmpty); lbl != "" {
		hint := "Ignore empty"
		if ignoreEmpty {
			hint = "Show empty"
		}
		out = append(out, menu.FunctionKey{KeyLabel: lbl, Hint: hint, ActionID: keymap.ActionCompareToggleEmpty})
	}
	out = append(out, menu.FunctionKey{Key: tcell.KeyF5, KeyLabel: "F5", Hint: "Merge", ActionID: keymap.ActionCompareMerge})
	out = appendShiftTwinFooterKey(out, keys, keymap.ActionCompareRename, keymap.ActionCompareMassRename, "Rename", "Mass", "Mass rename")
	if global != nil {
		if lbl := global.MenuBindingLabel(keymap.ActionFileDelete); lbl != "" {
			out = append(out, menu.FunctionKey{Key: tcell.KeyF8, KeyLabel: lbl, Hint: "Delete", ActionID: keymap.ActionFileDelete})
		}
	}
	return out
}

// saveCompareSelectDefault persists the open Select dialog's checked kinds as
// [compare].select_default, which the next Select dialog opens with.
func (a *App) saveCompareSelectDefault() {
	d := a.model.CompareFilterDialog
	names := comparepkg.SelectKindNames(d.Filter, d.FocusSecondary)
	if !a.paths.CanPersist() {
		a.setTransientMessage("config.toml location is unknown; cannot save", ui.MessageUrgencyWarn)
		return
	}
	if err := a.persistPartial(map[string]interface{}{"compare": map[string]interface{}{"select_default": names}}); err != nil {
		a.setErrorMessage("Saving select default failed", err)
		return
	}
	a.config.Compare.SelectDefault = names
	a.compareCtrl.SetConfig(a.config)
	a.setTransientMessage("Saved select kinds as default", ui.MessageUrgencyInfo)
}
