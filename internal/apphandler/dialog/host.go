package dialog

import (
	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/apphandler/host"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/search"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
)

// Host supplies cross-cutting app services the dialog handler cannot import from internal/app.
type Host interface {
	host.LayoutHost
	host.MessageHost
	host.PanelNavigationHost

	// FocusedPanel is the panel file operations act on (the active browser column or a view's
	// focused embedded panel); DestinationPanel is where they go (App.otherBrowserPanelID).
	FocusedPanel() *panel.State
	DestinationPanel() *panel.State
	DestinationPanelID() int
	PanelByID(panelID int) *panel.State
	FocusedViewportRows() int
	PanelViewportRows(panelID int) int
	// RefreshEmbeddedPanels re-lists every open view panel (dedup browse, Other copies) whose view
	// is shown, marking the others stale; onApplied(id) is the reload hook of panel id (may be nil).
	RefreshEmbeddedPanels(onApplied func(id int) func())
	// PruneVanished closes the panel tabs whose directory no longer exists and unpins the
	// pinned items whose path no longer exists (async).
	PruneVanished()
	// IsEmbeddedPanel reports whether id is an open view panel.
	IsEmbeddedPanel(id int) bool

	// FilterCursorEntry is the basename and kind of the row under the cursor of what the Filter
	// dialog targets (active panel, Compare or Find duplicates); its extension seeds the ghost
	// pattern. ok is false when there is no cursor row.
	FilterCursorEntry(target dialog.FilterTarget) (name string, isDir, ok bool)

	// ForgetComparePaths prunes deleted paths from the open Compare view's results.
	ForgetComparePaths(paths []string)

	// RefreshCompare rescans the open Compare view, keeping its filters, focus and cursor.
	RefreshCompare()

	// CloseJobsView leaves the jobs view for the browser (jobs.close); a no-op elsewhere.
	CloseJobsView()

	// ClearTransientMessage clears the status banner (e.g. when a transfer/extract dialog opens).
	ClearTransientMessage()

	// Config and Styles return the App's live config/theme (not a snapshot): both are mutable
	// at runtime from the settings and theme dialogs, so the handler must re-read them on every
	// use rather than caching a copy from construction time.
	Config() config.Config
	Styles() *theme.Theme

	// OpenMessageDialog opens the generic centered message dialog (single OK button), used for
	// surfacing errors that don't fit a transient status-line message (e.g. extract-plan failures).
	OpenMessageDialog(title, message string)

	// InQuickFilterUI reports whether the active panel's quick filter is being edited, so
	// opening a bookmarks/add-bookmark dialog can cancel it first.
	InQuickFilterUI() bool

	// OpenFileInExternalEditor releases the terminal, runs the user's $EDITOR on path, and
	// repaints on return. Used by the mass-rename dialog's "External $EDITOR" mode.
	OpenFileInExternalEditor(path string) error

	// ExecuteSFTPPassword runs the SFTP password prompt's OK action; the SFTP connect/password
	// dialogs and their state remain owned by internal/app.
	ExecuteSFTPPassword()

	// ExecuteIndexInit runs the "create the fileindex database?" prompt's Yes (FileDialogIndexInit).
	ExecuteIndexInit()

	// CancelSFTPPassword releases the SFTP password waiter when FileDialogSFTPPassword is
	// dismissed (Esc, Alt+C, or CloseFileDialog).
	CancelSFTPPassword()

	// HandlePathPickerScrollingQueryKey handles a focused edit key on the path picker's query
	// row through internal/app's shared scrollquery glue (internal/app/scrolling_query.go).
	HandlePathPickerScrollingQueryKey(ev *tcell.EventKey) bool

	// SyncFilteredListRanks / ClampFilteredListSelection / HandleFilteredListSelectionKey are
	// internal/app's shared fuzzy-list ranking/selection helpers (internal/app/filtered_list.go),
	// also used by the find, history, SFTP-connect, and preview-style-picker dialogs.
	SyncFilteredListRanks(lines []string, query string, matchRangeSlots int, caseInsensitive bool) (ranked []int, matchRanges [][]search.Range)
	ClampFilteredListSelection(selected *int, rankedLen int)
	HandleFilteredListSelectionKey(ev *tcell.EventKey, focus int, selected *int, rankedLen int, listRows func() int, ensureScroll func()) bool

	// PinTogglePath pins/unpins path in the app-owned pin list and shows a status message.
	PinTogglePath(name, path string, isDir bool)
	// EditFile opens path in the external editor; failures show as a status message.
	EditFile(path string)
}
