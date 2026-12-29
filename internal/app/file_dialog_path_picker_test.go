package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
)

func TestSymlinkDialogRightAtEndIsNoOp(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"))

	screen := tcelltest.NewScreen(t, 80, 24)

	app := newTestApp(t, screen, testOptions(root))
	p := app.focusedPanel()
	for i := 0; i < p.VisibleEntryCount(); i++ {
		entry, _, ok := p.VisibleEntry(i)
		if ok && entry.Name == "a.txt" {
			p.Cursor = i
			break
		}
	}

	app.dispatch(keymap.ActionFileSymlink)
	f := app.dialogCtrl.FocusedField()
	if f == nil || !f.PathPicker {
		t.Fatal("symlink target field should have PathPicker enabled")
	}

	app.dialogCtrl.HandleFileDialogKey(tcell.NewEventKey(tcell.KeyEnd, "", tcell.ModNone))
	cursorAtEnd := f.Cursor
	app.dialogCtrl.HandleFileDialogKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone))
	if f.Cursor != cursorAtEnd {
		t.Fatalf("Right at end should stay at end: cursor = %d, want %d", f.Cursor, cursorAtEnd)
	}
}

func TestSymlinkDialogTabAcceptsFilesystemCompletion(t *testing.T) {
	root := t.TempDir()
	fooDir := filepath.Join(root, "foo")
	if err := os.MkdirAll(fooDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "a.txt"))

	screen := tcelltest.NewScreen(t, 80, 24)

	app := newTestApp(t, screen, testOptions(root))
	p := app.focusedPanel()
	for i := 0; i < p.VisibleEntryCount(); i++ {
		entry, _, ok := p.VisibleEntry(i)
		if ok && entry.Name == "a.txt" {
			p.Cursor = i
			break
		}
	}

	app.dispatch(keymap.ActionFileSymlink)
	f := app.dialogCtrl.FocusedField()
	if f == nil {
		t.Fatal("symlink target field missing")
	}

	prefix := filepath.Join(root, "f")
	f.Value = prefix
	f.Cursor = len([]rune(prefix))
	app.dialogCtrl.SyncPathFieldCompletion(f, app.dialogCtrl.TransferDestinationTextWidth())
	if len(f.Completion.Items) != 1 || f.Completion.Items[0].Name != "foo" {
		t.Fatalf("Completion.Items = %+v, want single foo candidate", f.Completion.Items)
	}

	app.dialogCtrl.HandleFileDialogKey(tcell.NewEventKey(tcell.KeyTab, "", tcell.ModNone))
	want := filepath.Join(root, "foo") + "/"
	if f.Value != want {
		t.Fatalf("Value = %q want %q", f.Value, want)
	}
}

func TestSymlinkDialogBookmarkShortcutOpensPathPicker(t *testing.T) {
	root := t.TempDir()
	dst := filepath.Join(root, "dst")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "a.txt"))
	marksPath := filepath.Join(root, "marks")
	if err := os.WriteFile(marksPath, []byte("m : "+dst+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	screen := tcelltest.NewScreen(t, 80, 24)

	cfg := config.Default()
	cfg.Bookmarks.File = marksPath
	app := newTestApp(t, screen, Options{
		CWD:    func() (string, error) { return root, nil },
		Config: cfg,
	})
	p := app.focusedPanel()
	for i := 0; i < p.VisibleEntryCount(); i++ {
		entry, _, ok := p.VisibleEntry(i)
		if ok && entry.Name == "a.txt" {
			p.Cursor = i
			break
		}
	}

	app.dispatch(keymap.ActionFileSymlink)
	f := app.dialogCtrl.FocusedField()
	if f == nil || !f.PathPicker {
		t.Fatal("symlink target field should have PathPicker enabled")
	}

	// The bookmarks path-picker keyboard shortcut (default Alt+B) opens the picker directly
	// on a path-picker-capable field; there is no trailing icon to focus first.
	app.dialogCtrl.HandleFileDialogKey(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModAlt))
	if !app.model.PathPicker.Vis.Open() || app.model.PathPicker.Purpose != dialog.PathPickerPurposeApplyFileDialogField {
		t.Fatalf("path picker = open %v purpose %v, want ApplyFileDialogField",
			app.model.PathPicker.Vis.Open(), app.model.PathPicker.Purpose)
	}
}
