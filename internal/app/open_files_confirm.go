package app

import (
	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// openFilesConfirmed opens paths externally, asking first when there are more than
// config.OpenSelectedConfirmThreshold of them.
func (a *App) openFilesConfirmed(paths []string) {
	if len(paths) <= config.OpenSelectedConfirmThreshold {
		a.openFilesExternally(paths)
		return
	}
	a.model.OpenFilesConfirm = dialog.OpenFilesConfirmState{Open: true, Focus: dialog.OpenFilesYes, Paths: paths}
}

// handleOpenFilesConfirmKey drives the open-files confirmation; Yes opens the files.
func (a *App) handleOpenFilesConfirmKey(event *tcell.EventKey) bool {
	d := &a.model.OpenFilesConfirm
	if ev, ok := dlg.HandleKey(dialog.OpenFilesConfirmView(*d), &d.Focus, event); ok {
		a.applyOpenFilesConfirmEvent(ev)
	}
	return false
}

// applyOpenFilesConfirmEvent answers the open-files confirmation (key or click).
func (a *App) applyOpenFilesConfirmEvent(ev dlg.Event) {
	if ev.ID != "" {
		a.answerOpenFilesConfirm(ev.ID == dialog.OpenFilesYes)
	}
}

// answerOpenFilesConfirm closes the confirmation; yes opens the files.
func (a *App) answerOpenFilesConfirm(yes bool) {
	paths := a.model.OpenFilesConfirm.Paths
	a.model.OpenFilesConfirm = dialog.OpenFilesConfirmState{}
	if yes {
		a.openFilesExternally(paths)
	}
}
