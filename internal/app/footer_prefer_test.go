package app

import (
	"testing"

	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/ui"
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
		"Menu": "M-m", "Delete": "Delete", "View": "C-v", "Edit": "M-e", "Mkdir": "C-M-m",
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
