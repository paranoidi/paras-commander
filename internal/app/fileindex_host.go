package app

import (
	findctrl "github.com/paranoidi/paras-commander/internal/apphandler/find"
	fi "github.com/paranoidi/paras-commander/internal/fileindex"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
)

// fileindexHost implements apphandler/fileindex.Host for *App.
type fileindexHost struct {
	appShellHost
}

func (h fileindexHost) FocusedPanelSources() []string { return h.app.dialogCtrl.FocusedPanelSources() }

func (h fileindexHost) DestinationPanel() *panel.State { return h.app.otherBrowserPanel() }

func (h fileindexHost) PrimaryPanel() *panel.State { return &h.app.model.Primary }

func (h fileindexHost) SecondaryPanel() *panel.State { return &h.app.model.Secondary }

func (h fileindexHost) NavigatePanelToPath(panelID int, path, selectName string) error {
	return h.app.navigatePanelToDirectory(panelID, path, selectName)
}

func (h fileindexHost) AddTaskJob(task *jobs.Task, sources []pathloc.Path) {
	h.app.jobsCtrl.AddTaskJob(task, sources)
}

// TaskUnfinished reports whether a job running task exists and has not finished.
func (h fileindexHost) TaskUnfinished(task *jobs.Task) bool {
	for _, j := range h.app.jobState.AllJobs() {
		if j.Task == task {
			return !j.Status.IsFinished()
		}
	}
	return false
}

func (h fileindexHost) ToggleFileIndexMenu() { h.app.toggleFileIndexMenu() }

func (h fileindexHost) ReloadPanel(panelID int) {
	if err := h.app.panelByID(panelID).Refresh(h.app.panelViewportRows(panelID)); err != nil {
		h.app.setErrorMessage("Refresh failed", err)
	}
}

func (h fileindexHost) OpenFilePicker(title string, items []dialog.PathPickerItem, indexPanel bool) {
	h.app.dialogCtrl.OpenFilePicker(title, items, indexPanel)
}

func (h fileindexHost) SyncJobsList() { h.app.jobsCtrl.SyncJobsList() }

func (h fileindexHost) OpenCopiesView(origin string, indexPanel bool, copies []fi.CopyFile) {
	h.app.openCopiesView(origin, indexPanel, copies)
}

func (h fileindexHost) OpenCopiesInTabs(copies []fi.CopyFile) {
	h.app.openCopiesInTabs(copies)
}

func (h fileindexHost) OpenDedupOutside(dir string) { h.app.dedupCtrl.OpenOutside(dir) }

func (h fileindexHost) OpenDedupIndexed(dir string) { h.app.dedupCtrl.OpenIndexed(dir) }

func (h fileindexHost) RefreshMetaColumns() {
	h.app.refreshIndexViews()
}

func (h fileindexHost) PanelByID(panelID int) *panel.State { return h.app.panelByID(panelID) }

func (h fileindexHost) PanelViewportRows(panelID int) int { return h.app.panelViewportRows(panelID) }

func (h fileindexHost) Styles() *theme.Theme { return &h.app.styles }

func (h fileindexHost) OpenFullscreenFilePreviewAt(path string, isDir bool) error {
	return h.app.previewCtrl.OpenFullscreenFilePreviewAt(path, isDir)
}

func (h fileindexHost) EditFile(path string) { h.app.editFileAt(path) }

// openFindDialog is the one entry for panel.find-dialog: the find-in-index dialog on a
// fileindex:// panel, Find everywhere else.
func (a *App) openFindDialog(panelID int) {
	if a.panelByID(panelID).Path.Scheme() == pathloc.SchemeFileIndex {
		a.fileindexCtrl.OpenFindDialog(panelID)
		return
	}
	a.findCtrl.OpenDialog(panelID)
}

func (h fileindexHost) PinTogglePath(name, path string, isDir bool) {
	h.app.pinCtrl.TogglePath(name, path, isDir)
}

func (h fileindexHost) OpenGroupSelectDialog(mode findctrl.GroupSelectMode) {
	h.app.openGroupSelect(string(mode), "index-find")
}

// OpenUniqueFiles scopes the view by the focused panel's selected directories, so a selection kept
// after navigating away is stat-ed on a worker first.
func (h fileindexHost) OpenUniqueFiles() {
	if !h.app.dialogCtrl.AwaitSelectionResolve("Find unique files", h.app.uniqueCtrl.Open) {
		h.app.uniqueCtrl.Open()
	}
}
