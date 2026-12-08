package dialog

import (
	"fmt"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// Open files confirmation button IDs. Yes opens the files, No (or Esc) leaves them alone.
const (
	OpenFilesYes = dlg.ID("yes")
	OpenFilesNo  = dlg.ID("no")
)

// OpenFilesConfirmState holds the confirmation shown before opening more selected files than
// config.OpenSelectedConfirmThreshold externally.
type OpenFilesConfirmState struct {
	Open  bool
	Focus dlg.ID // OpenFilesYes (the default) or OpenFilesNo
	// Paths are the files Yes opens.
	Paths []string
}

// OpenFilesConfirmView is the confirmation's widget spec: one message line above Yes / No.
func OpenFilesConfirmView(s OpenFilesConfirmState) dlg.Spec {
	return dlg.Spec{
		Title: "Open files", Width: 44, Unclamped: true,
		Groups: []dlg.Group{{Columns: [][]dlg.Item{{
			{Kind: dlg.KindLabel, Label: fmt.Sprintf("Open %d files?", len(s.Paths))},
		}}}},
		Buttons: []dlg.Button{
			{ID: OpenFilesYes, Label: "Yes", Mnemonic: 'Y'},
			{ID: OpenFilesNo, Label: "No", Mnemonic: 'N'},
		},
	}
}

// DrawOpenFilesConfirmDialog paints the confirmation from its widget spec (see OpenFilesConfirmView).
func DrawOpenFilesConfirmDialog(screen tcell.Screen, layout Layout, state OpenFilesConfirmState, styles *theme.Theme) {
	dlg.Draw(screen, layout.Width, layout.Height, OpenFilesConfirmView(state), state.Focus, styles)
}
