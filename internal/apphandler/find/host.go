package find

import (
	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/apphandler/host"
	"github.com/paranoidi/paras-commander/internal/gitignore"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
)

// Host supplies cross-cutting app services the find handler cannot import from internal/app.
type Host interface {
	host.LayoutHost
	host.MessageHost
	host.SelectionHost

	PanelByID(panelID int) *panel.State
	FocusedPanel() *panel.State
	FocusedViewportRows() int
	InQuickFilterUI() bool
	host.PanelNavigationHost
	HandleScrollingQueryKey(ev *tcell.EventKey, inputFocused bool, edit ScrollingQueryEdit) bool
	FindDialogScrollingQuery(st *dialog.FindDialogState, width int, onChange func()) ScrollingQueryEdit
	// Styles is the live theme (the dialog spec's icon widths depend on it).
	Styles() *theme.Theme
	GitignoreCache() *gitignore.Cache
	PanelViewportRows(panelID int) int
	OpenGroupSelectDialog(mode GroupSelectMode, forFind bool)
	OpenFullscreenFilePreviewAt(path string, isDir bool) error
	// EditFile runs the external editor on the local file path; errors become an "Edit" message.
	EditFile(path string)
	// PinTogglePath pins/unpins path (add-or-remove) in the app-owned pin list and shows a
	// transient "Pinned"/"Unpinned" status message using name (the entry's display basename).
	PinTogglePath(name, path string, isDir bool)
}
