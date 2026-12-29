package app

import (
	"context"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	sftpb "github.com/paranoidi/paras-commander/internal/fsbackend/sftp"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
)

func TestSFTPPasswordEnterCompletesWaiter(t *testing.T) {
	t.Parallel()
	app := testAppMinimal(t)
	result := make(chan passwordPromptResult, 1)
	go func() {
		pw, err := app.promptSFTPPassword(context.Background(), sftpb.PasswordPrompt{
			User: "alice",
			Host: "example.com",
		})
		result <- passwordPromptResult{password: pw, err: err}
	}()
	waitSFTPPasswordWait(t, app)
	app.openSFTPPasswordDialog(sftpb.PasswordPrompt{User: "alice", Host: "example.com"})
	for _, r := range "secret" {
		app.handleKey(tcell.NewEventKey(tcell.KeyRune, string(r), tcell.ModNone))
	}
	app.handleKey(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone))
	select {
	case got := <-result:
		if got.err != nil {
			t.Fatalf("OK must complete the waiter: %v", got.err)
		}
		if got.password != "secret" {
			t.Fatalf("password = %q, want secret", got.password)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("password waiter stranded after OK")
	}
	if app.model.SFTPPasswordDialog.Open {
		t.Fatal("password dialog still open after OK")
	}
}

// A password prompt comes from a background connection: it owns the keys over an open file dialog
// and leaves that dialog, with what was typed in it, as it was.
func TestSFTPPasswordPromptKeepsOpenFileDialog(t *testing.T) {
	t.Parallel()
	for name, key := range map[string]*tcell.EventKey{
		"answered": tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone),
		"canceled": tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			app := testAppMinimal(t)
			app.dispatch(keymap.ActionFileMkdir)
			if !app.model.FileDialog.Open {
				t.Fatal("mkdir dialog did not open")
			}
			typeKeys := func(s string) {
				for _, r := range s {
					app.handleKey(tcell.NewEventKey(tcell.KeyRune, string(r), tcell.ModNone))
				}
			}
			typeKeys("orchard")
			app.openSFTPPasswordDialog(sftpb.PasswordPrompt{User: "alice", Host: "example.com"})
			typeKeys("secret")
			if got := app.model.SFTPPasswordDialog.Password.Value; got != "secret" {
				t.Fatalf("password = %q, want the typed keys", got)
			}
			app.handleKey(key)
			fd := app.model.FileDialog
			if app.model.SFTPPasswordDialog.Open || !fd.Open || fd.DialogType != dialog.FileDialogMkdir || fd.Fields[0].Value != "orchard" {
				t.Fatalf("after the prompt: prompt open=%v, dialog = %+v", app.model.SFTPPasswordDialog.Open, fd)
			}
		})
	}
}
