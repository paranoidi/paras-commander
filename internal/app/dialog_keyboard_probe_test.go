package app

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
)

func openKeyTestApp(t *testing.T) *App {
	t.Helper()
	app := newApp(t, newScreen(t, 80, 24), t.TempDir())
	app.model.Message = ""
	if !app.runOptionsAction(keymap.ActionUITestKeyboard) {
		t.Fatal("test keyboard is not an Options action")
	}
	if !app.model.KeyTestDialog.Open || app.inputMode() != InputModeKeyTestDialog {
		t.Fatal("dialog did not open")
	}
	return app
}

func probeKey(app *App, key tcell.Key, r rune, mod tcell.ModMask) (quit bool) {
	quit, _ = app.handleKey(tcell.NewEventKey(key, r, mod))
	return quit
}

func TestKeyTestProbingCapturesRawKeys(t *testing.T) {
	app := openKeyTestApp(t)
	st := &app.model.KeyTestDialog
	// Keys that normally close, confirm, quit or open menus are only answers while probing.
	steps := []struct {
		key  tcell.Key
		r    rune
		mod  tcell.ModMask
		want dialog.KeyTestStatus
		recv string
	}{
		{tcell.KeyEnter, 0, tcell.ModNone, dialog.KeyTestFailed, "Enter"}, // legacy Ctrl+M
		{tcell.KeyF10, 0, tcell.ModNone, dialog.KeyTestFailed, "F10"},     // Ctrl+1 asked: F10 does not quit
		{tcell.KeyRune, 'o', tcell.ModAlt, dialog.KeyTestPassed, ""},      // Alt+O is the dialog OK chord elsewhere
		{tcell.KeyEsc, 0, tcell.ModNone, dialog.KeyTestSkipped, ""},       // Esc skips instead of closing
		{tcell.KeyF3, 0, tcell.ModShift, dialog.KeyTestPassed, ""},        // Shift+F3
	}
	for i, s := range steps {
		if quit := probeKey(app, s.key, s.r, s.mod); quit {
			t.Fatalf("step %d quit the app", i)
		}
		if !st.Open {
			t.Fatalf("step %d closed the dialog", i)
		}
		if got := st.Results[i]; got.Status != s.want || got.Received != s.recv {
			t.Fatalf("step %d result = %+v, want status %v received %q", i, got, s.want, s.recv)
		}
	}
	if st.Phase != dialog.KeyTestSummary || st.Passed() != 2 {
		t.Fatalf("phase %v passed %d, want summary with 2 passes", st.Phase, st.Passed())
	}
}

func TestKeyTestCSIuChordsPass(t *testing.T) {
	app := openKeyTestApp(t)
	st := &app.model.KeyTestDialog
	probeKey(app, tcell.KeyRune, 'm', tcell.ModCtrl) // CSI-u 109;5u
	probeKey(app, tcell.KeyRune, '1', tcell.ModCtrl)
	probeKey(app, tcell.KeyRune, 'o', tcell.ModAlt)
	probeKey(app, tcell.KeyLeft, 0, tcell.ModCtrl)
	probeKey(app, tcell.KeyF3, 0, tcell.ModShift)
	if st.Phase != dialog.KeyTestSummary || !st.AllPassed() {
		t.Fatalf("results = %+v, want all passed", st.Results)
	}
}

func TestKeyTestSummaryRetestAndClose(t *testing.T) {
	app := openKeyTestApp(t)
	st := &app.model.KeyTestDialog
	for range keymap.TerminalProbes {
		probeKey(app, tcell.KeyEsc, 0, tcell.ModNone)
	}
	if st.Phase != dialog.KeyTestSummary || st.Passed() != 0 {
		t.Fatalf("phase %v", st.Phase)
	}
	// Retest is the first button: Enter restarts.
	probeKey(app, tcell.KeyEnter, 0, tcell.ModNone)
	if !st.Open || st.Phase != dialog.KeyTestProbing || st.Index != 0 {
		t.Fatalf("after Retest: %+v", *st)
	}
	for range keymap.TerminalProbes {
		probeKey(app, tcell.KeyEsc, 0, tcell.ModNone)
	}
	probeKey(app, tcell.KeyEsc, 0, tcell.ModNone) // summary: Esc closes
	if app.model.KeyTestDialog.Open {
		t.Fatal("Esc in the summary did not close the dialog")
	}
}

func TestKeyTestNoButtonsWhileProbing(t *testing.T) {
	app := openKeyTestApp(t)
	d, ok := app.activeDialog(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone))
	if !ok {
		t.Fatal("no active dialog")
	}
	if !d.buttons.none() {
		t.Fatal("Enter / Esc buttons must not act while probing")
	}
	spec, _ := d.spec()
	if len(spec.Buttons) != 0 {
		t.Fatalf("probing spec has buttons %+v", spec.Buttons)
	}
}
