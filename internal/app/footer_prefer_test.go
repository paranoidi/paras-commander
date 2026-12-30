package app

import (
	"testing"

	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/menu"
)

func preferAltKeys(t *testing.T) {
	t.Helper()
	keymap.SetPreferFunctionKeys(false)
	t.Cleanup(func() { keymap.SetPreferFunctionKeys(true) })
}

// footerLabels maps each entry's Hint to its KeyLabel.
func footerLabels(keys []menu.FunctionKey) map[string]string {
	m := map[string]string{}
	for _, fk := range keys {
		m[fk.Hint] = fk.KeyLabel
	}
	return m
}

func TestPreferFunctionKeysOnLeavesFooterUnchanged(t *testing.T) {
	app := newApp(t, newScreen(t, 80, 24), t.TempDir())
	got := app.preferAltFooterKeys(app.activeFooterKeys())
	want := app.activeFooterKeys()
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("entry %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestPreferFunctionKeysOffRelabelsBrowserFooter(t *testing.T) {
	app := newApp(t, newScreen(t, 80, 24), t.TempDir())
	preferAltKeys(t)
	keys := app.preferAltFooterKeys(app.activeFooterKeys())
	labels := footerLabels(keys)
	for hint, want := range map[string]string{
		"Help": "?", "Copy": "C-c", "Mov": "C-m", "Rename": "C-r", "Quit": "C-M-q",
		"Menu": "M-m", "Delete": "Delete", "View": "C-M-v", "Quick view": "C-v", "Edit": "M-e", "Mkdir": "C-M-m",
	} {
		if labels[hint] != want {
			t.Errorf("%s KeyLabel = %q, want %q", hint, labels[hint], want)
		}
	}
	for _, fk := range keys {
		if fk.Hint == "Mov" && (fk.HintShiftPrefix != "" || fk.Key != 0) {
			t.Errorf("Mov kept its Shift word or F-key event: %+v", fk)
		}
		switch fk.ActionID {
		case keymap.ActionAppUserMenuEdit, keymap.ActionFileMkdirOpenInOther, keymap.ActionAppQuitImmediate:
			t.Errorf("low-value Shift twin got its own entry: %+v", fk)
		}
		if fk.HintShiftPrefix != "" && fk.ShiftKeyLabel != "S-"+fk.KeyLabel {
			t.Errorf("stale Shift word: %+v", fk)
		}
		if fk.Hint == "Rename" && fk.ActionID != keymap.ActionFileRename {
			t.Errorf("Rename ActionID = %q", fk.ActionID)
		}
	}
}

func TestPreferFunctionKeysOffRelabelsViewFooters(t *testing.T) {
	app := newApp(t, newScreen(t, 80, 24), t.TempDir())
	preferAltKeys(t)
	for _, tc := range []struct {
		view ui.ViewMode
		want map[string]string
	}{
		{ui.ViewJobs, map[string]string{"Filter": "C-v", "Menu": "M-m"}},
		{ui.ViewCommands, map[string]string{"Term": "C-d", "Kill": "C-k"}},
		{ui.ViewMessages, map[string]string{"Clear": "C-d"}},
		{ui.ViewFilePreview, map[string]string{"Reload": "R", "Style": "t", "Help": "?", "Quit": "C-M-q"}},
	} {
		app.model.ViewMode = tc.view
		labels := footerLabels(app.preferAltFooterKeys(app.activeFooterKeys()))
		for hint, want := range tc.want {
			if labels[hint] != want {
				t.Errorf("view %v: %s KeyLabel = %q, want %q", tc.view, hint, labels[hint], want)
			}
		}
	}
}

func TestPreferFunctionKeysOffFindFooterHasNoFunctionKey(t *testing.T) {
	app := newApp(t, newScreen(t, 80, 24), t.TempDir())
	preferAltKeys(t)
	check := func(name string) {
		t.Helper()
		keys := app.preferAltFooterKeys(app.activeFooterKeys())
		for _, fk := range keys {
			if keymap.IsFunctionKey(fk.KeyLabel) || fk.HintShiftPrefix != "" {
				t.Errorf("%s: %q shows %q with Shift word %q", name, fk.Hint, fk.KeyLabel, fk.HintShiftPrefix)
			}
		}
		labels := footerLabels(keys)
		for hint, want := range map[string]string{
			"Parent dirs": "C-p", "View": "C-v", "Edit": "M-e", "Select all": "C-s", "Unselect all": "C-M-s",
			"Select group": "C-g", "Unselect group": "C-M-g",
		} {
			if labels[hint] != want {
				t.Errorf("%s: %s KeyLabel = %q, want %q", name, hint, labels[hint], want)
			}
		}
	}
	app.model.FindDialog.Vis = dialog.VisOpen
	check("find")
	app.model.FindDialog.Vis = dialog.VisClosed
	app.model.IndexFindDialog.Vis = dialog.VisOpen
	check("find in index")
}

// The find chords run before the query's text editing, so a shared chord would break the editing.
func TestFindDialogKeysLeaveQueryEditingKeysAlone(t *testing.T) {
	editing := map[string]string{}
	for id, chords := range keymap.DefaultDialogInputOverlayKeys() {
		for _, c := range chords {
			editing[c] = id
		}
	}
	for id, chords := range keymap.DefaultFindDialogOverlayKeys() {
		for _, c := range chords {
			if other, ok := editing[c]; ok {
				t.Errorf("%s of %s shadows %s", c, id, other)
			}
		}
	}
}
