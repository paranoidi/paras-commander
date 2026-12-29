package app

import (
	"fmt"

	"github.com/gdamore/tcell/v3"
	previewctrl "github.com/paranoidi/paras-commander/internal/apphandler/preview"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/gitstatus"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/menu"
)

// previewHost implements apphandler/preview.Host for *App.
type previewHost struct {
	appShellHost
}

func (h previewHost) ActionForPreviewMenuKey(r rune) (string, bool) {
	return h.app.keys.ActionForPreviewMenuKey(r)
}

func (h previewHost) AddTaskJob(task *jobs.Task, sources []pathloc.Path) {
	h.app.jobsCtrl.AddTaskJob(task, sources)
}

func (h previewHost) FocusedPanelSources() []string { return h.app.dialogCtrl.FocusedPanelSources() }

func (h previewHost) PanelByID(panelID int) *panel.State { return h.app.panelByID(panelID) }

func (h previewHost) OtherBrowserPanelID() int { return h.app.otherBrowserPanelID() }

func (h previewHost) FocusedViewportRows() int { return h.app.focusedViewportRows() }

func (h previewHost) PanelViewportRows(panelID int) int { return h.app.panelViewportRows(panelID) }

func (h previewHost) SelectedStripViewportRows(panelID int) int {
	return h.app.selectedStripViewportRows(panelID)
}

func (h previewHost) FocusSelectedStrip() bool { return h.app.focusSelectedStrip() }

func (h previewHost) InQuickFilterUI() bool { return h.app.inQuickFilterUI() }

func (h previewHost) LaunchedAsFileViewer() bool { return h.app.launchedFileViewer }

func (h previewHost) SwitchPanel() { h.app.switchPanel() }

func (h previewHost) SyncFollowTargetPath(driver *panel.State) (string, bool) {
	return h.app.syncFollowTargetPath(driver)
}

func (h previewHost) PanelSyncFollowHeldListNav(resolvedAction string, event *tcell.EventKey) bool {
	return h.app.panelSyncFollowHeldListNav(resolvedAction, event)
}

func (h previewHost) ArmPanelSyncFollowNavCoalesceAfterListNav() {
	h.app.armPanelSyncFollowNavCoalesceAfterListNav()
}

func (h previewHost) SetInactiveMode(mode ui.InactiveMode) ui.InactiveMode {
	return h.app.setInactiveMode(mode)
}

func (h previewHost) ArmCursorNameHintNavCoalesceAfterListNav() {
	h.app.armCursorNameHintNavCoalesceAfterListNav()
}

func (h previewHost) PathVolumeContendsWithActiveJob(path string) bool {
	return h.app.pathVolumeContendsWithActiveJob(path)
}

func (h previewHost) OpenPanel(state *panel.State) int { return h.app.openPanel(state) }

func (h previewHost) ClosePanel(panelID int) { h.app.closePanel(panelID) }

func (h previewHost) GitStatusScheduler(panelID int) panel.GitStatusScheduler {
	return h.app.gitStatusScheduler(panelID)
}

func (h previewHost) AsyncLoadScheduler(panelID int) panel.AsyncLoadScheduler {
	return h.app.asyncLoadScheduler(panelID)
}

func (h previewHost) ScheduleCarouselParentSnapshot(panelID int, viewportRows int) {
	h.app.scheduleCarouselParentSnapshot(panelID, viewportRows)
}

func (h previewHost) ScheduleCarouselChildSnapshot(panelID int, viewportRows int) {
	h.app.scheduleCarouselChildSnapshot(panelID, viewportRows)
}

func (h previewHost) PeekGitStatus(workRoot, listDir string, paths []gitstatus.ListingPaths) (map[string]gitstatus.Cell, bool) {
	if h.app.gitStatusCache == nil {
		return nil, false
	}
	return h.app.gitStatusCache.PeekStatusesForListing(workRoot, listDir, paths)
}

func (h previewHost) EffectivePaneSplitOrientation() ui.SplitOrientation {
	return h.app.effectivePaneSplitOrientation()
}

func (h previewHost) PanelPaneSplit(width int, filePreviewOpen bool) ui.PanelPaneSplit {
	return h.app.panelPaneSplit(width, filePreviewOpen)
}

func (h previewHost) LayoutForTerminalSizePreview(width, height int, filePreviewOpen bool) ui.Layout {
	return h.app.layoutForTerminalSizePreview(width, height, filePreviewOpen)
}

func (h previewHost) TerminalLayoutRows() int { return h.app.terminalLayoutRows() }

func (h previewHost) BrowserMenuDefinitions() []menu.Definition {
	return h.app.browserMenuDefinitions()
}

func (h previewHost) AutohideInactivePanel() bool {
	return h.app.autohideInactivePanel()
}

func (h previewHost) EditActiveFile() { h.app.editActiveFile() }

func (h previewHost) EditFullscreenPreviewFile() { h.app.editFullscreenPreviewFile() }

func (h previewHost) OpenDeleteDialogForPreviewedFile() {
	h.app.dialogCtrl.OpenDeleteDialogForPath(h.app.model.FullscreenFilePreview.ListedPath(), h.app.model.FullscreenFilePreview.TitleBase)
}

func (h previewHost) OpenPreviewLeaderMenu() { h.app.togglePreviewLeaderMenu() }

func (h previewHost) OpenPreviewCopyMenu() { h.app.toggleCopyMenu() }

// FilePreviewFullscreenClosed reopens the dialog the just-closed fullscreen viewer was opened
// from (Pin, Find, Find in index or the file-list picker), restored as it was; no-op otherwise.
func (h previewHost) FilePreviewFullscreenClosed() {
	h.app.pinCtrl.ReopenAfterPreviewClose()
	h.app.findCtrl.ReopenAfterPreviewClose()
	h.app.fileindexCtrl.ReopenFindAfterPreviewClose()
	h.app.dialogCtrl.ReopenFilePickerAfterPreviewClose()
}

func (h previewHost) HandleFileDialogFieldKey(ev *tcell.EventKey, f *dialog.FileDialogField, afterEdit func()) bool {
	return dialog.HandleFileDialogFieldKey(ev, f, h.app.keys.DialogInput, afterEdit)
}

func (h previewHost) Config() config.Config { return h.app.config }

func (h previewHost) Styles() *theme.Theme { return &h.app.styles }

func (h previewHost) SetPreviewStyle(style string) { h.app.config.Preview.Style = style }

// ApplyPreviewStyle validates, persists, and reports the final Chroma style selection (F3 style
// picker Enter). Mutates the live App config directly, not a handler-side snapshot.
func (h previewHost) ApplyPreviewStyle(name string) bool {
	validated := config.NormalizePreviewStyle(name)
	h.app.config.Preview.Style = validated
	msg := fmt.Sprintf("Preview style changed to %s", validated)
	urgency := ui.MessageUrgencyInfo
	if err := h.app.persistPartial(map[string]interface{}{
		"preview": map[string]interface{}{
			"style": validated,
		},
	}); err != nil {
		msg = fmt.Sprintf("%s (config save failed: %v)", msg, err)
		urgency = ui.MessageUrgencyWarn
	}
	h.app.setTransientMessage(msg, urgency)
	return true
}

var _ previewctrl.Host = previewHost{}
