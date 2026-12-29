package dialog

import (
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"

	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// SFTPPasswordInput is the SFTP password prompt's input widget ID. The buttons are dlg.OK and
// dlg.Cancel.
const SFTPPasswordInput = dlg.ID("password")

// SFTPPasswordDialogState asks for the password of an SFTP login while the connection waits.
type SFTPPasswordDialogState struct {
	Open bool
	// Login is user@host.
	Login string
	// Password is the masked input row.
	Password FileDialogField
	// Focus is the focused widget (SFTPPasswordInput, dlg.OK or dlg.Cancel); empty is the input.
	Focus dlg.ID
}

// FocusOnInput reports whether the password field has focus.
func (s SFTPPasswordDialogState) FocusOnInput() bool {
	return s.Focus == "" || s.Focus == SFTPPasswordInput
}

// SFTPPasswordView is the SFTP password prompt's widget spec. A long login widens the dialog.
func SFTPPasswordView(s SFTPPasswordDialogState) dlg.Spec {
	label := "Password for " + s.Login + ":"
	return dlg.Spec{
		Title: "SSH password", Width: max(PreferredFormDialogWidth, utf8.RuneCountInString(label)+5), Unclamped: true,
		Groups: []dlg.Group{{Columns: [][]dlg.Item{{
			{Kind: dlg.KindLabel, Label: label},
			maskedPasswordInput(SFTPPasswordInput, s.Password),
		}}}},
		Buttons: []dlg.Button{dlg.OKButton, dlg.CancelButton},
	}
}

// DrawSFTPPasswordDialog paints the SFTP password prompt from its widget spec.
func DrawSFTPPasswordDialog(screen tcell.Screen, layout Layout, state SFTPPasswordDialogState, styles *theme.Theme) {
	if !state.Open {
		return
	}
	dlg.Draw(screen, layout.Width, layout.Height, SFTPPasswordView(state), state.Focus, styles)
}
