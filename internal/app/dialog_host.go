package app

import (
	"github.com/gdamore/tcell/v2"
	dialogctrl "github.com/paranoidi/paras-commander/internal/apphandler/dialog"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/search"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
)

// dialogHost implements apphandler/dialog.Host for *App.
type dialogHost struct {
	appShellHost
}

func (h dialogHost) NavigatePanelToPath(panelID int, path, selectName string) error {
	return h.app.navigatePanelToDirectory(panelID, path, selectName)
}

func (h dialogHost) CloseJobsView() { h.app.jobsCtrl.TryDispatch(keymap.ActionJobsClose) }

func (h dialogHost) DestinationPanel() *panel.State { return h.app.otherBrowserPanel() }

func (h dialogHost) DestinationPanelID() int { return h.app.otherBrowserPanelID() }

func (h dialogHost) PanelByID(panelID int) *panel.State { return h.app.panelByID(panelID) }

func (h dialogHost) FocusedViewportRows() int { return h.app.focusedViewportRows() }

func (h dialogHost) PanelViewportRows(panelID int) int { return h.app.panelViewportRows(panelID) }

func (h dialogHost) RefreshEmbeddedPanels(onApplied func(id int) func()) {
	h.app.refreshEmbeddedPanels(onApplied)
}

func (h dialogHost) PruneVanishedTabs() { h.app.pruneVanishedTabs() }

func (h dialogHost) IsEmbeddedPanel(id int) bool { return h.app.isEmbeddedPanel(id) }

func (h dialogHost) ClearTransientMessage() { h.app.clearTransientMessage() }

func (h dialogHost) FilterCursorEntry(target dialog.FilterTarget) (string, bool, bool) {
	return h.app.filterCursorEntry(target)
}

func (h dialogHost) ForgetComparePaths(paths []string) { h.app.compareCtrl.ForgetPaths(paths) }

func (h dialogHost) RefreshCompare() { h.app.compareCtrl.Refresh() }

func (h dialogHost) Config() config.Config { return h.app.config }

func (h dialogHost) Styles() theme.Theme { return h.app.styles }

func (h dialogHost) ExecuteSFTPPassword() {
	var pw string
	if fields := h.app.model.FileDialog.Fields; len(fields) > 0 {
		pw = fields[0].Value
	}
	// Complete the waiter before CloseFileDialog, which cancels any remaining password wait.
	h.app.finishSFTPPassword(pw)
	h.app.executeSFTPPassword()
}

func (h dialogHost) CancelSFTPPassword() { h.app.cancelSFTPPassword() }

func (h dialogHost) ExecuteIndexInit() { h.app.fileindexCtrl.SubmitInit() }

func (h dialogHost) OpenMessageDialog(title, message string) { h.app.openMessageDialog(title, message) }

func (h dialogHost) InQuickFilterUI() bool { return h.app.inQuickFilterUI() }

func (h dialogHost) OpenFileInExternalEditor(path string) error {
	return h.app.openFileInExternalEditor(path)
}

func (h dialogHost) EditFile(path string) { h.app.editFileAt(path) }

func (h dialogHost) HandlePathPickerScrollingQueryKey(ev *tcell.EventKey) bool {
	return h.app.handleScrollingQueryKey(ev, true, h.app.pathPickerScrollingQuery())
}

func (h dialogHost) SyncFilteredListRanks(lines []string, query string, matchRangeSlots int, caseInsensitive bool) (ranked []int, matchRanges [][]search.Range) {
	return syncFilteredListRanks(lines, query, matchRangeSlots, caseInsensitive)
}

func (h dialogHost) ClampFilteredListSelection(selected *int, rankedLen int) {
	clampFilteredListSelection(selected, rankedLen)
}

func (h dialogHost) HandleFilteredListSelectionKey(ev *tcell.EventKey, focus int, selected *int, rankedLen int, listRows func() int, ensureScroll func()) bool {
	return handleFilteredListSelectionKey(ev, focus, selected, rankedLen, listRows, ensureScroll)
}

var _ dialogctrl.Host = dialogHost{}

func (h dialogHost) PinTogglePath(name, path string, isDir bool) {
	h.app.pinCtrl.TogglePath(name, path, isDir)
}
