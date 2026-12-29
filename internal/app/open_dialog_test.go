package app

import (
	"testing"

	"github.com/gdamore/tcell/v3"

	sftpb "github.com/paranoidi/paras-commander/internal/fsbackend/sftp"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
)

// A host key prompt arrives from a background connection: it must own the keys it is painted
// over, and background work must not put another dialog on it.
func TestHostKeyPromptOwnsKeysOverAnOpenDialog(t *testing.T) {
	app := newFindDialogTestApp(t)
	app.model.FindDialog.Vis = dialog.VisOpen
	app.openHostKeyDialog(sftpb.HostKeyPrompt{Host: "harbor.example"})
	if got := app.inputMode(); got != InputModeHostKeyDialog {
		t.Fatalf("inputMode = %v, want the host key dialog", got)
	}
	app.dialogCtrl.PromptDanglingDirDelete([]string{"/meadow"})
	if app.model.FileDialog.Open {
		t.Fatal("a delete prompt opened over the host key dialog")
	}
	app.handleKey(tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone))
	if app.model.HostKeyDialog.Open || !app.model.FindDialog.Vis.Open() {
		t.Fatal("Esc must close the host key dialog and leave Find open")
	}
}

// Every dialog has an input mode, except those run by their view's own key handler.
func TestEveryDialogHasAnInputMode(t *testing.T) {
	for id := ui.DialogNone + 1; id < ui.DialogCompareMerge; id++ {
		if _, ok := dialogInputModes[id]; !ok {
			t.Errorf("DialogID %d has no input mode", id)
		}
	}
}
