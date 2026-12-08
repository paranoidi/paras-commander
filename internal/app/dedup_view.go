package app

import (
	"github.com/gdamore/tcell/v2"
	dedupctrl "github.com/paranoidi/paras-commander/internal/apphandler/dedup"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
	"github.com/paranoidi/paras-commander/internal/ui/menu"
)

// dedupHost adapts *App to the dedup handler's Host interface.
type dedupHost struct {
	appShellHost
}

func (h dedupHost) NavigatePanelToPath(panelID int, path string, selectName string) error {
	return h.app.navigatePanelToDirectory(panelID, path, selectName)
}

func (h dedupHost) EnqueueDeleteJob(paths []string, removeEmptyDirs bool, emptyDirStops []pathloc.Path) {
	// Dedup has its own empty-dirs confirm (apphandler/dialog's ExecuteDelete opens it via
	// Deps.Dedup for the dedup-view branch); never double-prompt with the generic
	// dangling-dirs cleanup. Dedup paths may be fileindex:// ones: those are deleted from disk
	// and index, unlike a delete on a fileindex:// panel.
	h.app.jobsCtrl.EnqueueDedupDeleteJob(paths, removeEmptyDirs, emptyDirStops)
}

func (h dedupHost) AddTaskJob(task *jobs.Task, sources []pathloc.Path) {
	h.app.jobsCtrl.AddTaskJob(task, sources)
}

func (h dedupHost) Config() config.Config { return h.app.config }

func (h dedupHost) DedupMenuDefinitions() []menu.Definition { return h.app.dedupMenuDefinitions() }

func (h dedupHost) BrowserMenuDefinitions() []menu.Definition { return h.app.browserMenuDefinitions() }

func (a *App) openFindDuplicates() { a.dedupCtrl.Open() }

const dedupPotentialDeleteNote = "Some marked files are potential duplicates: only their size and sample were compared."

// openDedupDeleteDialog opens the standard delete confirmation for the marked
// duplicate files, reusing the browser dialog (list + impact summary + Yes/No).
func (a *App) openDedupDeleteDialog() {
	st := a.model.DedupView
	var entries []dialog.DeleteListEntry
	// Marked files come from the handler (group-based), not the visible rows, so
	// copies hidden inside collapsed tree nodes are listed too.
	for _, f := range a.dedupCtrl.MarkedFiles() {
		entries = append(entries, dialog.DeleteListEntry{
			Name: f.Rel,
			Path: f.Abs.String(),
			Type: localfs.EntryFile,
		})
	}
	if len(entries) == 0 {
		return
	}
	fd := dialog.FileDialogState{
		Open:          true,
		DialogType:    dialog.FileDialogDelete,
		DeleteSummary: ui.FormatDeleteImpactSummary(int64(st.MarkedCount), st.MarkedReclaimBytes, false, a.styles.IconWorking()),
		DeleteEntries: entries,
		Focus:         dlg.Cancel, // No is the safe default
	}
	if a.dedupCtrl.MarkedHasPotential() {
		fd.Note = dedupPotentialDeleteNote
	}
	fd.DeleteLayoutMinWidth = dialog.ComputeDeleteDialogLayoutMinWidth(fd, ui.DialogListIconLeadingWidth(a.model.UseNerdfontIcons))
	a.model.FileDialog = fd
}

// dedupEmptyDirsConfirmView is the empty-dirs confirmation's widget spec, the one the renderer draws.
func (a *App) dedupEmptyDirsConfirmView() dlg.Spec {
	return dialog.DedupEmptyDirsConfirmView(a.model.DedupEmptyDirsConfirm, ui.DialogListIconLeadingWidth(a.model.UseNerdfontIcons))
}

func (a *App) handleDedupEmptyDirsConfirmKey(event *tcell.EventKey) bool {
	st := &a.model.DedupEmptyDirsConfirm
	if ev, ok := dlg.HandleKey(a.dedupEmptyDirsConfirmView(), &st.Focus, event); ok {
		a.applyDedupEmptyDirsConfirmEvent(ev)
	}
	return false
}

// applyDedupEmptyDirsConfirmEvent acts on a widget event of the empty-dirs confirmation.
func (a *App) applyDedupEmptyDirsConfirmEvent(ev dlg.Event) {
	if ev.ID != "" {
		a.answerDedupEmptyDirsConfirm(ev.ID)
	}
}

// answerDedupEmptyDirsConfirm closes the confirmation and, unless the answer is Cancel, queues the
// delete of the marked files, removing the directories it empties when the answer is Yes. An empty
// id is the default button, Yes. Every way of answering (buttons, mnemonics, the central OK chord)
// comes through here.
func (a *App) answerDedupEmptyDirsConfirm(id dlg.ID) {
	a.model.DedupEmptyDirsConfirm = dialog.DedupEmptyDirsConfirmState{}
	finish := a.dedupCtrl.DeleteMarked
	if a.model.ViewMode == ui.ViewUnique {
		finish = a.uniqueCtrl.FinishDelete
	}
	switch id {
	case "", dialog.DedupEmptyDirsYes:
		finish(true)
	case dialog.DedupEmptyDirsNo:
		finish(false)
	default:
		a.uniqueCtrl.CancelDelete()
	}
}

// dedupKeepConfirmView is the Keep Directory confirmation's widget spec, the one the renderer draws.
func (a *App) dedupKeepConfirmView() dlg.Spec {
	return dialog.DedupKeepConfirmView(a.model.DedupKeepConfirm)
}

func (a *App) handleDedupKeepConfirmKey(event *tcell.EventKey) bool {
	st := &a.model.DedupKeepConfirm
	if ev, ok := dlg.HandleKey(a.dedupKeepConfirmView(), &st.Focus, event); ok {
		a.applyDedupKeepConfirmEvent(ev)
	}
	return false
}

// applyDedupKeepConfirmEvent acts on a widget event of the Keep Directory confirmation.
func (a *App) applyDedupKeepConfirmEvent(ev dlg.Event) {
	if ev.ID != "" {
		a.answerDedupKeepConfirm(ev.ID)
	}
}

// answerDedupKeepConfirm closes the confirmation and applies the pending directory keep: Keep
// this replaces the keeps elsewhere, Keep previous leaves those groups alone, anything else
// (Cancel) drops it. Every way of answering (buttons, mnemonics, the central OK chord) comes
// through here.
func (a *App) answerDedupKeepConfirm(id dlg.ID) {
	a.model.DedupKeepConfirm = dialog.DedupKeepConfirmState{}
	switch id {
	case dialog.DedupKeepThis:
		a.dedupCtrl.ResolveDirKeep(true)
	case dialog.DedupKeepPrevious:
		a.dedupCtrl.ResolveDirKeep(false)
	default:
		a.dedupCtrl.CancelDirKeep()
	}
}

// closeDedupView leaves the view but keeps its results for ActionDedupOpen.
func (a *App) closeDedupView() {
	a.dedupCtrl.Leave()
	if lbl := a.keys.Global.MenuBindingLabel(keymap.ActionDedupOpen); lbl != "" {
		a.setTransientMessage("Duplicates kept \u2014 "+lbl+" returns", ui.MessageUrgencyInfo)
	}
}

// showKeptDuplicates brings the kept results back (ActionDedupOpen).
func (a *App) showKeptDuplicates() {
	if !a.dedupCtrl.HasResults() {
		a.setTransientMessage("No duplicates results \u2014 run Find duplicates first", ui.MessageUrgencyInfo)
		return
	}
	a.dedupCtrl.VerifyAndShowKept()
}

func (a *App) pollDedupUpdates(payload dedupctrl.WakePayload) bool {
	return a.dedupCtrl.PollUpdates(payload)
}

// tryDispatchDedup handles dedup-view actions from keys or the F9 menu.
func (a *App) tryDispatchDedup(actionID string) bool {
	if a.model.ViewMode != ui.ViewDedup {
		return false
	}
	switch actionID {
	case keymap.ActionDedupClose:
		a.closeDedupView()
		return true
	case keymap.ActionPanelRefresh:
		a.dedupCtrl.Refresh()
		return true
	case keymap.ActionPanelToggleSplitOrientation:
		a.togglePaneSplitOrientation()
		a.dedupCtrl.EnsureSelectionVisible(a.dedupVisibleRows())
		return true
	case keymap.ActionDedupToggleSort:
		a.dedupCtrl.ToggleSortOrder()
		return true
	case keymap.ActionDedupToggleEmpty:
		a.dedupCtrl.ToggleIgnoreEmpty()
		return true
	case keymap.ActionDedupFilterDialog:
		a.dialogCtrl.OpenFilterDialog()
		return true
	case keymap.ActionPanelExternalBrowser:
		a.dedupOpenInExternalBrowser()
		return true
	case keymap.ActionDedupToggleNode:
		if a.dedupOpenSelectedFile() {
			return true
		}
		a.dedupCtrl.DescendFromSelection()
		a.dedupCtrl.EnsureSelectionVisible(a.dedupVisibleRows())
		return true
	case keymap.ActionDedupCollapse:
		a.dedupCtrl.CollapseOrParent()
		a.dedupCtrl.EnsureSelectionVisible(a.dedupVisibleRows())
		return true
	case keymap.ActionDedupToggleTree:
		a.dedupCtrl.ToggleTreeMode()
		a.dedupCtrl.EnsureSelectionVisible(a.dedupVisibleRows())
		return true
	case keymap.ActionDedupCollapseAll:
		a.dedupCtrl.CollapseAll()
		a.dedupCtrl.EnsureSelectionVisible(a.dedupVisibleRows())
		return true
	case keymap.ActionPanelTreeCollapseAll:
		a.dedupCtrl.CollapseLevel()
		a.dedupCtrl.EnsureSelectionVisible(a.dedupVisibleRows())
		return true
	case keymap.ActionPanelTreeExpandAllShallow:
		a.dedupCtrl.ExpandLevel()
		a.dedupCtrl.EnsureSelectionVisible(a.dedupVisibleRows())
		return true
	case keymap.ActionDedupExpandAll:
		a.dedupCtrl.ExpandAll()
		a.dedupCtrl.EnsureSelectionVisible(a.dedupVisibleRows())
		return true
	case keymap.ActionDedupExpandCopies, keymap.ActionDedupCollapseCopies:
		a.dedupCtrl.SetCopiesCollapsed(actionID == keymap.ActionDedupCollapseCopies)
		a.dedupCtrl.EnsureSelectionVisible(a.dedupVisibleRows())
		return true
	case keymap.ActionDedupPrevDir:
		a.dedupCtrl.MoveToAdjacentDir(-1)
		a.dedupCtrl.EnsureSelectionVisible(a.dedupVisibleRows())
		return true
	case keymap.ActionDedupNextDir:
		a.dedupCtrl.MoveToAdjacentDir(1)
		a.dedupCtrl.EnsureSelectionVisible(a.dedupVisibleRows())
		return true
	case keymap.ActionDedupPrevPane:
		a.dedupCtrl.SwitchPanePrev()
		return true
	case keymap.ActionDedupMarkKeep:
		a.dedupCtrl.KeepSelection()
		a.dedupCtrl.EnsureSelectionVisible(a.dedupVisibleRows())
		return true
	case keymap.ActionOpenInPrimary, keymap.ActionOpenInSecondary:
		if path, isDir, ok := a.dedupCtrl.PaneTarget(a.model.DedupView.FocusCopies); ok {
			a.dedupCtrl.OpenInPanel(a.openInPanelID(actionID), path, isDir)
		}
		return true
	case keymap.ActionDedupCompare:
		if p, s, ok := a.dedupCtrl.CompareDirsFromSelection(); ok {
			a.resolveSelectionBeforeCompare(func() {
				a.compareCtrl.OpenPaths(p, s, func() { a.dedupCtrl.ReopenPreservingState() })
			})
		}
		return true
	case keymap.ActionDedupHashPotential:
		a.dedupCtrl.HashPotential()
		return true
	case keymap.ActionPanelSelectGroup:
		a.openGroupSelect("select", "dedup")
		return true
	case keymap.ActionPanelUnselectGroup:
		a.openGroupSelect("unselect", "dedup")
		return true
	case keymap.ActionPanelClearSelection:
		a.dedupCtrl.ClearMarks()
		return true
	case keymap.ActionFileView:
		a.dedupViewFile(a.dedupCtrl.PaneOpenableFile(a.model.DedupView.FocusCopies))
		return true
	case keymap.ActionPanelFocusSelected:
		if !a.dedupCtrl.ToggleStripFocus() {
			a.setTransientMessage("No marked files", ui.MessageUrgencyWarn)
		}
		return true
	case keymap.ActionPanelSelectRange:
		res, added := a.dedupCtrl.SelectRange()
		a.announceRange(res, added)
		a.dedupCtrl.EnsureSelectionVisible(a.dedupVisibleRows())
		return true
	case keymap.ActionFileDelete:
		if len(a.dedupCtrl.MarkedPaths()) > 0 {
			a.openDedupDeleteDialog()
		} else {
			msg := "Mark files to keep first"
			if lbl := a.keys.Dedup.MenuBindingLabel(keymap.ActionDedupMarkKeep); lbl != "" {
				msg = "Mark files to keep with " + lbl + " first"
			}
			a.setTransientMessage(msg, ui.MessageUrgencyInfo)
		}
		return true
	default:
		return false
	}
}

// dedupOpenSelectedFile opens the focused tree/copies row with the default opener when it is a
// file; reports false for directory and group rows so their own behaviour applies.
func (a *App) dedupOpenSelectedFile() bool {
	path, ok := a.dedupCtrl.PaneOpenableFile(a.model.DedupView.FocusCopies)
	if !ok {
		return false
	}
	a.openFileExternally(path)
	return true
}

// dedupViewFile opens path in the fullscreen file viewer, which returns to the results view.
func (a *App) dedupViewFile(path string, ok bool) {
	if !ok {
		a.setTransientMessage("View: not a file", ui.MessageUrgencyWarn)
	} else if err := a.previewCtrl.OpenFullscreenFilePreviewAt(path, false); err != nil {
		a.setErrorMessage("View", err)
	}
}

// dedupOpenInExternalBrowser reveals the focused row's directory (a file's containing directory).
func (a *App) dedupOpenInExternalBrowser() {
	path, isDir, ok := a.dedupCtrl.PaneTarget(a.model.DedupView.FocusCopies)
	if !ok {
		return
	}
	if !isDir {
		path = pathloc.Dir(path)
	}
	a.openDirInExternalBrowser(path)
}

// openInPanelID maps ui.open-primary / ui.open-secondary to the panel drawn in that visual slot.
func (a *App) openInPanelID(actionID string) int {
	if actionID == keymap.ActionOpenInSecondary {
		return a.model.SecondSlotPanel()
	}
	return a.model.FirstSlotPanel()
}

func dedupViewFooterKeys(global, dedup *keymap.Map, treeDirs bool) []menu.FunctionKey {
	var out []menu.FunctionKey
	if global != nil {
		if lbl := global.MenuBindingLabel(keymap.ActionFileView); lbl != "" {
			out = append(out, menu.FunctionKey{KeyLabel: lbl, Hint: "View", ActionID: keymap.ActionFileView})
		}
	}
	if dedup != nil {
		if lbl := dedup.MenuBindingLabel(keymap.ActionDedupToggleTree); lbl != "" {
			out = append(out, menu.FunctionKey{KeyLabel: lbl, Hint: "Dirs/Groups", ActionID: keymap.ActionDedupToggleTree})
		}
		if !treeDirs {
			if lbl := dedup.MenuBindingLabel(keymap.ActionDedupToggleSort); lbl != "" {
				out = append(out, menu.FunctionKey{KeyLabel: lbl, Hint: "Sort", ActionID: keymap.ActionDedupToggleSort})
			}
		}
	}
	if global != nil {
		if lbl := global.MenuBindingLabel(keymap.ActionPanelClearSelection); lbl != "" {
			out = append(out, menu.FunctionKey{KeyLabel: lbl, Hint: "Unselect all", ActionID: keymap.ActionPanelClearSelection})
		}
	}
	if dedup != nil {
		if lbl := dedup.MenuBindingLabel(keymap.ActionDedupMarkKeep); lbl != "" {
			out = append(out, menu.FunctionKey{KeyLabel: lbl, Hint: "Keep", ActionID: keymap.ActionDedupMarkKeep})
		}
		if lbl := dedup.MenuBindingLabel(keymap.ActionOpenInPrimary); lbl != "" {
			out = append(out, menu.FunctionKey{KeyLabel: lbl, Hint: "Open ◄", ActionID: keymap.ActionOpenInPrimary})
		}
		if lbl := dedup.MenuBindingLabel(keymap.ActionOpenInSecondary); lbl != "" {
			out = append(out, menu.FunctionKey{KeyLabel: lbl, Hint: "Open ►", ActionID: keymap.ActionOpenInSecondary})
		}
	}
	if global != nil {
		if lbl := global.MenuBindingLabel(keymap.ActionFileDelete); lbl != "" {
			out = append(out, menu.FunctionKey{Key: tcell.KeyF8, KeyLabel: lbl, Hint: "Delete", ActionID: keymap.ActionFileDelete})
		}
	}
	return out
}

// dedupVisibleRows is the number of file rows one tree pane can show (title
// border, header line, and bottom border consume three rows of chrome — same as
// jobs/commands) in the focused pane: the Selected strip, Copies, or the results tree
// (the primary rect minus the strip).
func (a *App) dedupVisibleRows() int {
	width, height := a.screen.Size()
	layout := a.layoutForTerminalSize(width, height)
	tree, strip := ui.DedupMainRects(layout.Primary, &a.model)
	if a.model.DedupView.FocusSelected {
		return ui.SelectedStripListRows(strip)
	}
	if a.model.DedupView.FocusCopies {
		copies, _ := ui.DedupSecondaryRects(layout.Secondary)
		return ui.PanelListRows(copies)
	}
	return ui.PanelListRows(tree)
}

func (a *App) handleDedupViewKey(event *tcell.EventKey) bool {
	// An open type-to-jump filter sees the key before the vi remap so h/j/k/l type into it.
	if f := a.dedupCtrl.FocusedFilter(); !a.model.DedupView.FocusPanel && f.UIActive() {
		if !filterRetainsKey(f, event, a.keys.Global) {
			a.dedupCtrl.CancelFilter()
		} else if a.handleListFilterKey(a.dedupCtrl, event) {
			a.dedupCtrl.EnsureSelectionVisible(a.dedupVisibleRows())
			return false
		}
	}
	if a.model.ViMotionMode {
		event = keymap.RemapViMotionKey(event)
	}
	nextAction := a.actionFromKeyEvent(event)
	if result, handled := a.dispatchAuxiliaryViewCommonKeys(event, nextAction); handled {
		return result
	}

	if nextAction != "" && a.tryDispatchAuxiliaryScreens(nextAction) {
		return false
	}
	if a.model.DedupView.FocusSelected {
		return a.handleDedupStripKey(nextAction, event)
	}
	if listNavAction(nextAction) || nextAction == keymap.ActionDedupPrevDir || nextAction == keymap.ActionDedupNextDir {
		a.dedupCtrl.ArmNavHold()
	} else {
		a.dedupCtrl.ReleaseNavHold()
	}
	visible := a.dedupVisibleRows()
	if nextAction == "" && keymap.IsPlainPrintableRune(event) {
		a.handleListFilterKey(a.dedupCtrl, event)
		a.dedupCtrl.EnsureSelectionVisible(visible)
		return false
	}

	if nextAction != "" && a.tryDispatchDedup(nextAction) {
		return false
	}

	switch nextAction {
	case keymap.ActionPanelSelectToggle:
		a.dedupCtrl.SelectToggleAndAdvance()
		a.dedupCtrl.EnsureSelectionVisible(visible)
		return false
	case keymap.ActionPanelPinToggle:
		a.pinCtrl.ToggleDedupSelection()
		return false
	case keymap.ActionPanelInvertSelection:
		if a.model.DedupView.FocusCopies {
			a.dedupCtrl.ToggleCopiesPaneSelectAll()
		}
		return false
	case keymap.ActionPanelSwitch:
		a.dedupCtrl.SwitchPane()
		return false
	case keymap.ActionNavUp:
		a.dedupCtrl.MoveSelection(-1)
		a.dedupCtrl.EnsureSelectionVisible(visible)
	case keymap.ActionNavDown:
		a.dedupCtrl.MoveSelection(1)
		a.dedupCtrl.EnsureSelectionVisible(visible)
	case keymap.ActionNavPageUp:
		a.dedupCtrl.MoveSelection(-visible)
		a.dedupCtrl.EnsureSelectionVisible(visible)
	case keymap.ActionNavPageDown:
		a.dedupCtrl.MoveSelection(visible)
		a.dedupCtrl.EnsureSelectionVisible(visible)
	case keymap.ActionNavTop:
		a.dedupCtrl.SelectEdge(false)
		a.dedupCtrl.EnsureSelectionVisible(visible)
	case keymap.ActionNavBottom:
		a.dedupCtrl.SelectEdge(true)
		a.dedupCtrl.EnsureSelectionVisible(visible)
	case keymap.ActionNavOpen, keymap.ActionNavOpenCurrent:
		if a.dedupOpenSelectedFile() {
			return false
		}
		a.dedupCtrl.NavigateFromSelection()
		a.closeDedupView()
	}
	return false
}

// handleDedupStripKey handles keys while the Selected strip of marked files has focus: cursor
// moves, unmarking the row, revealing it in the main tree, the type-to-jump filter, and the
// dedup-wide actions that do not depend on the tree cursor. Everything else is swallowed.
func (a *App) handleDedupStripKey(action string, event *tcell.EventKey) bool {
	c := a.dedupCtrl
	if event.Key() == tcell.KeyDelete {
		action = keymap.ActionPanelSelectToggle
	}
	if action == "" && keymap.IsPlainPrintableRune(event) {
		a.handleListFilterKey(c, event)
		c.EnsureSelectionVisible(a.dedupVisibleRows())
		return false
	}
	visible := a.dedupVisibleRows()
	switch action {
	case keymap.ActionDedupClose:
		a.closeDedupView()
	case keymap.ActionPanelSwitch:
		c.SwitchPane()
	case keymap.ActionDedupPrevPane:
		c.SwitchPanePrev()
	case keymap.ActionNavUp:
		c.MoveSelection(-1)
	case keymap.ActionNavDown:
		c.MoveSelection(1)
	case keymap.ActionNavPageUp:
		c.MoveSelection(-visible)
	case keymap.ActionNavPageDown:
		c.MoveSelection(visible)
	case keymap.ActionNavTop:
		c.SelectEdge(false)
	case keymap.ActionNavBottom:
		c.SelectEdge(true)
	case keymap.ActionPanelSelectToggle:
		c.UnmarkStripRow()
	case keymap.ActionNavOpen, keymap.ActionNavOpenCurrent:
		c.RevealStripRow()
	case keymap.ActionFileView:
		a.dedupViewFile(c.StripFile())
	case keymap.ActionPanelSelectedToggleTree:
		c.ToggleStripTree()
	case keymap.ActionOpenInPrimary, keymap.ActionOpenInSecondary:
		c.OpenStripRowInPanel(a.openInPanelID(action))
	case keymap.ActionPanelTreeCollapseAll, keymap.ActionDedupCollapseAll,
		keymap.ActionPanelTreeExpandAllShallow, keymap.ActionDedupExpandAll:
		c.FoldStripRows(action)
	case keymap.ActionDedupToggleNode:
		c.ExpandStripRow()
	case keymap.ActionDedupCollapse:
		c.CollapseStripRow()
	case keymap.ActionPanelRefresh, keymap.ActionDedupToggleSort, keymap.ActionDedupToggleEmpty,
		keymap.ActionDedupFilterDialog, keymap.ActionDedupToggleTree, keymap.ActionDedupHashPotential,
		keymap.ActionPanelSelectGroup, keymap.ActionPanelUnselectGroup, keymap.ActionFileDelete,
		keymap.ActionPanelClearSelection, keymap.ActionPanelFocusSelected, keymap.ActionPanelToggleSplitOrientation:
		a.tryDispatchDedup(action)
	}
	c.EnsureSelectionVisible(a.dedupVisibleRows())
	return false
}

// listFilterCtrl is a list view's type-to-jump filter (Dedup panes, Commands list).
type listFilterCtrl interface {
	CancelFilter()
	CycleFilterMatch(delta int)
	ClearFilter()
	BackspaceFilter()
	AppendFilterRune(r rune)
}

// handleListFilterKey edits c's type-to-jump filter. It reports whether the key
// was consumed; Enter and Insert close the filter and fall through to their
// normal action. Callers re-scroll the selection into view afterwards.
func (a *App) handleListFilterKey(c listFilterCtrl, event *tcell.EventKey) bool {
	switch event.Key() {
	case tcell.KeyEnter, tcell.KeyInsert:
		c.CancelFilter()
		return false
	case tcell.KeyEsc:
		c.CancelFilter()
	case tcell.KeyUp:
		c.CycleFilterMatch(-1)
	case tcell.KeyDown:
		c.CycleFilterMatch(1)
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if event.Modifiers()&tcell.ModCtrl != 0 {
			c.ClearFilter()
		} else {
			c.BackspaceFilter()
		}
	case tcell.KeyCtrlL:
		c.ClearFilter()
	case tcell.KeyRune: // filterRetainsKey / the caller only pass plain printable runes
		c.AppendFilterRune(tcellshim.EventRune(event))
	}
	return true
}
