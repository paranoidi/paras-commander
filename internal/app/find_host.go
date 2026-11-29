package app

import (
	"github.com/gdamore/tcell/v2"
	findctrl "github.com/paranoidi/paras-commander/internal/apphandler/find"
	"github.com/paranoidi/paras-commander/internal/gitignore"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/scrollquery"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
)

type findHost struct {
	appShellHost
}

func (h findHost) PanelByID(panelID int) *panel.State { return h.app.panelByID(panelID) }

func (h findHost) FocusedViewportRows() int { return h.app.focusedViewportRows() }

func (h findHost) InQuickFilterUI() bool { return h.app.inQuickFilterUI() }

func (h findHost) NavigatePanelToPath(panelID int, path, selectName string) error {
	return h.app.navigatePanelToDirectory(panelID, path, selectName)
}

func (h findHost) HandleScrollingQueryKey(ev *tcell.EventKey, inputFocused bool, edit findctrl.ScrollingQueryEdit) bool {
	inner, ok := edit.Value().(scrollquery.Edit)
	if !ok {
		return false
	}
	return h.app.handleScrollingQueryKey(ev, inputFocused, inner)
}

func (h findHost) FindDialogScrollingQuery(st *dialog.FindDialogState, width int, onChange func()) findctrl.ScrollingQueryEdit {
	edit := scrollquery.NewEdit(&st.Query, &st.QueryCursor, &st.QueryScroll, width, onChange)
	return findctrl.NewScrollingQueryEdit(edit)
}

func (h findHost) Styles() *theme.Theme { return &h.app.styles }

func (h findHost) GitignoreCache() *gitignore.Cache { return h.app.gitignoreCache }

func (h findHost) PanelViewportRows(panelID int) int { return h.app.panelViewportRows(panelID) }

func (h findHost) OpenGroupSelectDialog(mode findctrl.GroupSelectMode, forFind bool) {
	context := "panel"
	if forFind {
		context = "find"
	}
	h.app.openGroupSelect(string(mode), context)
}

func (h findHost) OpenFullscreenFilePreviewAt(path string, isDir bool) error {
	return h.app.previewCtrl.OpenFullscreenFilePreviewAt(path, isDir)
}

func (h findHost) EditFile(path string) { h.app.editFileAt(path) }

func (h findHost) PinTogglePath(name, path string, isDir bool) {
	h.app.pinCtrl.TogglePath(name, path, isDir)
}

var _ findctrl.Host = findHost{}
