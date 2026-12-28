package app

import (
	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

func (a *App) handleVideoThumbsDialogKey(event *tcell.EventKey) bool {
	st := &a.model.VideoThumbsDialog
	if ev, ok := dlg.HandleKey(dialog.VideoThumbsDialogView(*st), &st.Focus, event); ok {
		a.applyVideoThumbsDialogEvent(ev)
	}
	return false
}

// applyVideoThumbsDialogEvent answers the video thumbnails dialog (key or click).
func (a *App) applyVideoThumbsDialogEvent(ev dlg.Event) {
	if ev.ID != "" {
		a.previewCtrl.AnswerVideoThumbs(ev.ID)
	}
}

// runBrowserPairAction runs an action that works on the browser's panels only; it does nothing in
// the other views.
func (a *App) runBrowserPairAction(actionID string) {
	if a.model.ViewMode != ui.ViewBrowser {
		return
	}
	switch actionID {
	case keymap.ActionPanelDiskUsageScan:
		a.requestDiskUsageScanForPanel(a.model.ActivePanel)
	case keymap.ActionPreviewGenerateVideoThumbs:
		a.previewCtrl.OpenVideoThumbsDialog()
	}
}
