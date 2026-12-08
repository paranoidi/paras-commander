package app

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/config"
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

// startKeyTestProbing presses Test on the freshly opened dialog.
func startKeyTestProbing(t *testing.T, app *App) {
	t.Helper()
	probeKey(app, tcell.KeyEnter, 0, tcell.ModNone) // Test is the focused first button
	if app.model.KeyTestDialog.Phase != dialog.KeyTestProbing {
		t.Fatalf("Test did not start probing: phase %v", app.model.KeyTestDialog.Phase)
	}
}

func probeKey(app *App, key tcell.Key, r rune, mod tcell.ModMask) (quit bool) {
	quit, _ = app.handleKey(tcell.NewEventKey(key, string(r), mod))
	return quit
}

func TestKeyTestOpensOnButtonsAndTestStartsProbing(t *testing.T) {
	app := openKeyTestApp(t)
	st := &app.model.KeyTestDialog
	if st.Phase != dialog.KeyTestIdle || app.keyTestCapturing() {
		t.Fatalf("open phase %v, want idle buttons", st.Phase)
	}
	d, _ := app.activeDialog(tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone))
	if d.buttons.none() {
		t.Fatal("Esc must close the idle dialog")
	}
	probeKey(app, tcell.KeyRune, 't', tcell.ModNone) // mnemonic T
	if st.Phase != dialog.KeyTestProbing || st.Index != 0 {
		t.Fatalf("after Test: %+v", *st)
	}
	if app.model.WelcomeDialog.KeyboardDone {
		t.Fatal("starting a run marked the step done")
	}
}

func TestKeyTestIdleEscCloses(t *testing.T) {
	app := openKeyTestApp(t)
	probeKey(app, tcell.KeyEsc, 0, tcell.ModNone)
	if app.model.KeyTestDialog.Open {
		t.Fatal("Esc on the idle dialog did not close it")
	}
}

func TestKeyTestExplainShowsKeysAndExits(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  tcell.Key
		r    rune
	}{{"Esc", tcell.KeyEsc, 0}, {"q", tcell.KeyRune, 'q'}} {
		t.Run(tc.name, func(t *testing.T) {
			app := openKeyTestApp(t)
			st := &app.model.KeyTestDialog
			probeKey(app, tcell.KeyRune, 'e', tcell.ModNone) // mnemonic E
			if st.Phase != dialog.KeyTestExplaining {
				t.Fatalf("phase %v, want explaining", st.Phase)
			}
			// Keys that normally quit, close or open menus are only shown.
			for _, k := range []struct {
				key tcell.Key
				mod tcell.ModMask
			}{{tcell.KeyF10, tcell.ModNone}, {tcell.KeyEnter, tcell.ModNone}, {tcell.KeyF9, tcell.ModNone}} {
				if probeKey(app, k.key, 0, k.mod) || !st.Open || st.Phase != dialog.KeyTestExplaining {
					t.Fatalf("%v was not just shown", k.key)
				}
			}
			if len(st.Explained) != 3 || !strings.Contains(st.Explained[0], "F10") {
				t.Fatalf("history = %q", st.Explained)
			}
			probeKey(app, tc.key, tc.r, tcell.ModNone)
			if st.ExitKey != tc.name || st.Phase != dialog.KeyTestExplaining {
				t.Fatalf("after the first press: exitKey %q phase %v", st.ExitKey, st.Phase)
			}
			probeKey(app, tc.key, tc.r, tcell.ModNone)
			if st.Phase != dialog.KeyTestIdle || !st.Open {
				t.Fatalf("second press: phase %v open %v, want idle buttons", st.Phase, st.Open)
			}
			probeKey(app, tcell.KeyEsc, 0, tcell.ModNone) // buttons again: Esc closes
			if st.Open {
				t.Fatal("Esc on the buttons did not close the dialog")
			}
		})
	}
}

func TestKeyTestExplainTimeout(t *testing.T) {
	app := openKeyTestApp(t)
	st := &app.model.KeyTestDialog
	probeKey(app, tcell.KeyRune, 'e', tcell.ModNone)
	probeKey(app, tcell.KeyEsc, 0, tcell.ModNone)
	// The timer's payload clears the hint once the window has passed ...
	if app.applyKeyTestExplainExit() || st.ExitKey == "" {
		t.Fatal("the hint went before its window ended")
	}
	st.ExitAt = st.ExitAt.Add(-config.KeyTestExplainExitWindow)
	if !app.applyKeyTestExplainExit() || st.ExitKey != "" {
		t.Fatal("the hint stayed after its window ended")
	}
	// ... and a press after the window is a first press again.
	probeKey(app, tcell.KeyEsc, 0, tcell.ModNone)
	st.ExitAt = st.ExitAt.Add(-config.KeyTestExplainExitWindow)
	probeKey(app, tcell.KeyEsc, 0, tcell.ModNone)
	if st.Phase != dialog.KeyTestExplaining || st.ExitKey != "Esc" {
		t.Fatalf("a press after the window exited: phase %v exitKey %q", st.Phase, st.ExitKey)
	}
}

func TestKeyTestExplainExitHintExpiresByItself(t *testing.T) {
	app := openKeyTestApp(t)
	st := &app.model.KeyTestDialog
	probeKey(app, tcell.KeyRune, 'e', tcell.ModNone)
	probeKey(app, tcell.KeyRune, 'q', tcell.ModNone)
	if st.ExitKey != "q" || !app.keyTestExplainExit.Armed() {
		t.Fatalf("exitKey %q armed %v", st.ExitKey, app.keyTestExplainExit.Armed())
	}
	probeKey(app, tcell.KeyRune, 'x', tcell.ModNone) // another key drops the pending press and its timer
	if st.ExitKey != "" || app.keyTestExplainExit.Armed() {
		t.Fatalf("exitKey %q armed %v after another key", st.ExitKey, app.keyTestExplainExit.Armed())
	}
}

func TestKeyTestProbingCapturesRawKeys(t *testing.T) {
	app := openKeyTestApp(t)
	startKeyTestProbing(t, app)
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
		{tcell.KeyRune, 'n', tcell.ModAlt, dialog.KeyTestFailed, "M-n"},   // Alt+Shift+N arrived without Shift
	}
	for i, s := range steps {
		if s.want == dialog.KeyTestFailed { // the first wrong key only asks again
			probeKey(app, s.key, s.r, s.mod)
			if st.Index != i || st.Retry != s.recv {
				t.Fatalf("step %d: index %d retry %q after the first wrong key", i, st.Index, st.Retry)
			}
		}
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
	startKeyTestProbing(t, app)
	st := &app.model.KeyTestDialog
	probeKey(app, tcell.KeyRune, 'm', tcell.ModCtrl) // CSI-u 109;5u
	probeKey(app, tcell.KeyRune, '1', tcell.ModCtrl)
	probeKey(app, tcell.KeyRune, 'o', tcell.ModAlt)
	probeKey(app, tcell.KeyLeft, 0, tcell.ModCtrl)
	probeKey(app, tcell.KeyF3, 0, tcell.ModShift)
	probeKey(app, tcell.KeyRune, 'n', tcell.ModAlt|tcell.ModShift) // kitty protocol
	if st.Phase != dialog.KeyTestSummary || !st.AllPassed() {
		t.Fatalf("results = %+v, want all passed", st.Results)
	}
}

func TestKeyTestSummaryTestAgainAndClose(t *testing.T) {
	app := openKeyTestApp(t)
	startKeyTestProbing(t, app)
	st := &app.model.KeyTestDialog
	for range keymap.TerminalProbes {
		probeKey(app, tcell.KeyEsc, 0, tcell.ModNone)
	}
	if st.Phase != dialog.KeyTestSummary || st.Passed() != 0 {
		t.Fatalf("phase %v", st.Phase)
	}
	// Test is the first button: Enter restarts.
	probeKey(app, tcell.KeyEnter, 0, tcell.ModNone)
	if !st.Open || st.Phase != dialog.KeyTestProbing || st.Index != 0 {
		t.Fatalf("after Test: %+v", *st)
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
	startKeyTestProbing(t, app)
	d, ok := app.activeDialog(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone))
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
