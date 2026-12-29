package preview

import (
	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/apphandler/host"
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

// Host supplies cross-cutting app services the preview handler cannot import from internal/app.
type Host interface {
	host.LayoutHost

	SetTransientMessage(text string, urgency ui.MessageUrgency)
	SetErrorMessage(title string, err error)
	// AddTaskJob queues a task job working on sources.
	AddTaskJob(task *jobs.Task, sources []pathloc.Path)
	// FocusedPanelSources is the focused panel's selection, else its cursor entry.
	FocusedPanelSources() []string
	HandleQuit() bool
	HandleQuitImmediate() bool
	Dispatch(actionID string)
	ActionFromKeyEvent(ev *tcell.EventKey) string
	// ActionForPreviewMenuKey reverse-looks-up the action bound to `:` preview-menu letter r, for
	// vi-motion mode's "every preview-menu letter fires directly" shortcut.
	ActionForPreviewMenuKey(r rune) (string, bool)

	// FocusedPanel is the panel F3 and the preview prefetch read (the active browser column or a
	// view's focused embedded panel); OtherBrowserPanelID is the inactive browser column quick view
	// and latched sync paint into.
	FocusedPanel() *panel.State
	PanelByID(panelID int) *panel.State
	OtherBrowserPanelID() int
	FocusedViewportRows() int
	PanelViewportRows(panelID int) int
	SelectedStripViewportRows(panelID int) int
	FocusSelectedStrip() bool
	InQuickFilterUI() bool
	LaunchedAsFileViewer() bool
	SwitchPanel()
	SyncFollowTargetPath(driver *panel.State) (string, bool)
	PanelSyncFollowHeldListNav(resolvedAction string, event *tcell.EventKey) bool
	ArmPanelSyncFollowNavCoalesceAfterListNav()
	// SetInactiveMode changes what the inactive column is used for, driven by the active panel,
	// ends what the previous mode left running and returns that mode.
	SetInactiveMode(mode ui.InactiveMode) (prev ui.InactiveMode)
	ArmCursorNameHintNavCoalesceAfterListNav()
	PathVolumeContendsWithActiveJob(path string) bool
	// OpenPanel registers state in the app's panel registry and returns its ID; ClosePanel
	// retires it (in-flight results for the ID are dropped). The quick-view directory overlay is
	// opened while it is shown and closed when cleared.
	OpenPanel(state *panel.State) int
	ClosePanel(panelID int)
	// GitStatusScheduler and AsyncLoadScheduler return the shared per-panel-ID schedulers
	// (internal/app), for panelID one of ui.PrimaryPanel, ui.SecondaryPanel, or an ID from
	// OpenPanel — the latter populates QuickViewDirOverlay through the same
	// scheduling/gen-counter/apply machinery as a real panel instead of a quickview-only fork.
	GitStatusScheduler(panelID int) panel.GitStatusScheduler
	AsyncLoadScheduler(panelID int) panel.AsyncLoadScheduler
	// ScheduleCarouselParentSnapshot and ScheduleCarouselChildSnapshot dispatch an async fetch
	// (off the UI thread, timeout-guarded) that fills panelID's CarouselSideCache.Parent/Child —
	// internal/panel.State.SnapshotParent/SnapshotChild only ever read that cache, so painting
	// the carousel never blocks on I/O. Each reads the live panel's current path/cursor itself to
	// build the request.
	ScheduleCarouselParentSnapshot(panelID int, viewportRows int)
	ScheduleCarouselChildSnapshot(panelID int, viewportRows int)
	// PeekGitStatus returns cached Git cells for listDir without shelling out to git, so the
	// quick-view directory overlay can paint the correct git column on its first synchronous
	// frame when the data is already cached; ok is false on a cache miss.
	PeekGitStatus(workRoot, listDir string, paths []gitstatus.ListingPaths) (statuses map[string]gitstatus.Cell, ok bool)
	EffectivePaneSplitOrientation() ui.SplitOrientation
	PanelPaneSplit(width int, filePreviewOpen bool) ui.PanelPaneSplit
	LayoutForTerminalSizePreview(width, height int, filePreviewOpen bool) ui.Layout
	TerminalLayoutRows() int
	BrowserMenuDefinitions() []menu.Definition
	AutohideInactivePanel() bool
	EditActiveFile()
	EditFullscreenPreviewFile()
	OpenDeleteDialogForPreviewedFile()
	OpenPreviewLeaderMenu()
	OpenPreviewCopyMenu()
	// FilePreviewFullscreenClosed is called at the end of CloseFilePreviewFullscreen, once
	// the view mode is already back to the browser, so app-side callers can restore any
	// dialog the F3 preview was launched from (e.g. the Pin dialog). No-op when the preview
	// wasn't launched from such a caller.
	FilePreviewFullscreenClosed()
	HandleFileDialogFieldKey(ev *tcell.EventKey, f *dialog.FileDialogField, afterEdit func()) bool

	// Config and Styles return the App's live config/theme (not a snapshot): both are mutable at
	// runtime from the settings and theme dialogs, so the handler must re-read them on every use
	// rather than caching a copy from construction time.
	Config() config.Config
	Styles() *theme.Theme
	// SetPreviewStyle mutates the live config's preview.style in place (no persist, no message);
	// used for the style picker's live-preview-while-navigating and Esc-revert behavior.
	SetPreviewStyle(style string)
	// ApplyPreviewStyle validates, persists, and reports the final Chroma style selection.
	ApplyPreviewStyle(name string) bool
}
