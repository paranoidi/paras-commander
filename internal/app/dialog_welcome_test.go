package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
)

// newWelcomeApp builds an app that persists its config under a temp dir and opens the welcome
// screen through the Options action.
func newWelcomeApp(t *testing.T) (*App, config.Paths) {
	t.Helper()
	paths := config.Paths{ConfigDir: filepath.Join(t.TempDir(), "welcome-config")}.WithResolvedLocations()
	dir := t.TempDir()
	app := newTestApp(t, newScreen(t, 100, 30), Options{
		CWD:    func() (string, error) { return dir, nil },
		Config: config.Default(),
		Paths:  paths,
		Theme:  *theme.Default(),
	})
	app.config.UI.KeyRepeatDebounceMS = 0
	app.config.Shell.Persistent = false
	app.model.Message = ""
	if !app.runOptionsAction(keymap.ActionUIWelcome) {
		t.Fatal("welcome is not an Options action")
	}
	if !app.model.WelcomeDialog.Open || app.inputMode() != InputModeWelcomeDialog {
		t.Fatal("welcome dialog did not open")
	}
	return app, paths
}

func welcomeKey(app *App, key tcell.Key, r rune, mod tcell.ModMask) {
	app.handleKey(tcell.NewEventKey(key, string(r), mod))
}

func TestWelcomeOpensAtStartupOnlyWhenEnabled(t *testing.T) {
	for _, tc := range []struct {
		name    string
		show    bool
		dev     bool
		chooser string
		want    bool
	}{
		{"enabled", true, false, "", true},
		{"disabled", false, false, "", false},
		{"dev mode", false, true, "", true},
		{"chooser mode", true, false, filepath.Join(t.TempDir(), "picked.txt"), false},
		{"dev chooser mode", false, true, filepath.Join(t.TempDir(), "picked.txt"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := newApp(t, newScreen(t, 100, 30), t.TempDir())
			app.config.UI.ShowWelcome = tc.show
			app.devMode = tc.dev
			app.chooserFile = tc.chooser
			if app.model.WelcomeDialog.Open {
				t.Fatal("test apps must not open the welcome screen on their own")
			}
			app.openWelcomeAtStartup()
			if got := app.model.WelcomeDialog.Open; got != tc.want {
				t.Fatalf("welcome open = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestWelcomeShowsKeymapHints(t *testing.T) {
	app, _ := newWelcomeApp(t)
	if app.model.WelcomeHelpKey != "F1" || app.model.WelcomeMenuKey != "F9" {
		t.Fatalf("hints = %q / %q, want the keymap's help and menu keys", app.model.WelcomeHelpKey, app.model.WelcomeMenuKey)
	}
}

func TestWelcomeDebounceStepReturnsToWelcomeDone(t *testing.T) {
	app, paths := newWelcomeApp(t)
	welcomeKey(app, tcell.KeyEnter, 0, tcell.ModNone) // cursor starts on the debounce step
	if app.inputMode() != InputModeDebounceCalibrateDialog || !app.model.WelcomeDialog.Open {
		t.Fatalf("mode = %v welcome open = %v, want debounce on top of the open welcome", app.inputMode(), app.model.WelcomeDialog.Open)
	}
	if app.model.DebounceCalibrateDialog.Phase != dialog.DebounceCalibrateMeasuring {
		t.Fatal("the debounce step did not start measuring")
	}
	if app.model.WelcomeDialog.DebounceDone {
		t.Fatal("step done before OK")
	}
	// Leave measuring for the edit phase without Esc (that returns to the welcome screen).
	app.model.DebounceCalibrateDialog.Phase = dialog.DebounceCalibrateEdit
	welcomeKey(app, tcell.KeyRune, 'o', tcell.ModAlt) // OK
	if app.model.DebounceCalibrateDialog.Open || app.inputMode() != InputModeWelcomeDialog {
		t.Fatalf("mode = %v, want the welcome screen back", app.inputMode())
	}
	if !app.model.WelcomeDialog.DebounceDone || !app.config.UI.DebounceCalibrated || app.model.WelcomeDialog.KeyboardDone {
		t.Fatalf("welcome = %+v, want only the debounce step done", app.model.WelcomeDialog)
	}
	reloaded, err := config.LoadFromPaths(paths)
	if err != nil {
		t.Fatalf("LoadFromPaths: %v", err)
	}
	if !reloaded.UI.DebounceCalibrated || reloaded.UI.KeyboardTested {
		t.Fatalf("persisted flags = %v / %v, want true / false", reloaded.UI.DebounceCalibrated, reloaded.UI.KeyboardTested)
	}
}

func TestWelcomeDebounceCancelKeepsStepOpen(t *testing.T) {
	app, _ := newWelcomeApp(t)
	welcomeKey(app, tcell.KeyEnter, 0, tcell.ModNone)
	welcomeKey(app, tcell.KeyEsc, 0, tcell.ModNone) // one Esc while measuring returns to the welcome screen
	if app.model.DebounceCalibrateDialog.Open || !app.model.WelcomeDialog.Open {
		t.Fatalf("debounce open = %v welcome open = %v, want the welcome screen left", app.model.DebounceCalibrateDialog.Open, app.model.WelcomeDialog.Open)
	}
	if app.model.WelcomeDialog.DebounceDone || app.config.UI.DebounceCalibrated {
		t.Fatal("a cancelled calibration marked the step done")
	}
}

func TestWelcomeKeyboardStepDoneAtSummary(t *testing.T) {
	app, paths := newWelcomeApp(t)
	welcomeKey(app, tcell.KeyDown, 0, tcell.ModNone)
	welcomeKey(app, tcell.KeyEnter, 0, tcell.ModNone)
	if app.inputMode() != InputModeKeyTestDialog || !app.model.WelcomeDialog.Open {
		t.Fatalf("mode = %v, want the keyboard test on top of the open welcome", app.inputMode())
	}
	welcomeKey(app, tcell.KeyEnter, 0, tcell.ModNone) // Test starts the run
	for i := range keymap.TerminalProbes {
		if app.model.WelcomeDialog.KeyboardDone {
			t.Fatalf("step done after %d of %d probes", i, len(keymap.TerminalProbes))
		}
		welcomeKey(app, tcell.KeyEsc, 0, tcell.ModNone) // skipped probes still reach the summary
	}
	if !app.model.WelcomeDialog.KeyboardDone || !app.config.UI.KeyboardTested {
		t.Fatalf("welcome = %+v, want the keyboard step done", app.model.WelcomeDialog)
	}
	welcomeKey(app, tcell.KeyEsc, 0, tcell.ModNone) // closes the summary
	if app.model.KeyTestDialog.Open || app.inputMode() != InputModeWelcomeDialog {
		t.Fatalf("mode = %v, want the welcome screen back", app.inputMode())
	}
	reloaded, err := config.LoadFromPaths(paths)
	if err != nil {
		t.Fatalf("LoadFromPaths: %v", err)
	}
	if !reloaded.UI.KeyboardTested || reloaded.UI.DebounceCalibrated {
		t.Fatalf("persisted flags = %v / %v, want true / false", reloaded.UI.KeyboardTested, reloaded.UI.DebounceCalibrated)
	}
}

func TestWelcomeStepMnemonics(t *testing.T) {
	app, _ := newWelcomeApp(t)
	welcomeKey(app, tcell.KeyRune, 'k', tcell.ModAlt)
	if !app.model.KeyTestDialog.Open {
		t.Fatal("Alt+K did not open the keyboard test")
	}
}

func TestWelcomeShowAtStartupCheckboxPersists(t *testing.T) {
	app, paths := newWelcomeApp(t)
	welcomeKey(app, tcell.KeyRune, 's', tcell.ModAlt)
	if app.model.WelcomeDialog.ShowAtStartup || app.config.UI.ShowWelcome {
		t.Fatalf("show at startup = %v / %v, want off", app.model.WelcomeDialog.ShowAtStartup, app.config.UI.ShowWelcome)
	}
	reloaded, err := config.LoadFromPaths(paths)
	if err != nil {
		t.Fatalf("LoadFromPaths: %v", err)
	}
	if reloaded.UI.ShowWelcome {
		t.Fatal("show_welcome = true after the toggle, want persisted false")
	}
	welcomeKey(app, tcell.KeyRune, 's', tcell.ModAlt)
	if !app.model.WelcomeDialog.ShowAtStartup {
		t.Fatal("second toggle did not turn it back on")
	}
}

func TestWelcomePreferFunctionKeysCheckboxAppliesAndPersists(t *testing.T) {
	app, paths := newWelcomeApp(t)
	t.Cleanup(func() { keymap.SetPreferFunctionKeys(true) })
	welcomeKey(app, tcell.KeyRune, 'p', tcell.ModAlt)
	if app.model.WelcomeDialog.PreferFunctionKeys || app.config.UI.PreferFunctionKeys || keymap.PreferFunctionKeys() {
		t.Fatal("prefer function keys still on after the toggle")
	}
	if app.model.WelcomeHelpKey == "F1" || app.model.WelcomeMenuKey == "F9" {
		t.Fatalf("hint line = %q / %q, want the non-F keys", app.model.WelcomeHelpKey, app.model.WelcomeMenuKey)
	}
	reloaded, err := config.LoadFromPaths(paths)
	if err != nil {
		t.Fatalf("LoadFromPaths: %v", err)
	}
	if reloaded.UI.PreferFunctionKeys {
		t.Fatal("prefer_function_keys = true after the toggle, want persisted false")
	}
}

func TestWelcomeCloseAndReopenReadsConfig(t *testing.T) {
	app, _ := newWelcomeApp(t)
	app.config.UI.DebounceCalibrated = true
	welcomeKey(app, tcell.KeyEsc, 0, tcell.ModNone)
	if app.model.WelcomeDialog.Open {
		t.Fatal("Esc did not close the welcome screen")
	}
	app.openWelcomeDialog()
	if st := app.model.WelcomeDialog; !st.DebounceDone || st.KeyboardDone || !st.ShowAtStartup {
		t.Fatalf("reopened welcome = %+v, want the debounce step done from the config", st)
	}
}

// TestWelcomeFooterShowsOnlyDialogKeys pins that the welcome screen and its step dialogs replace
// the browser's F-key footer (no F3 View, F5 Copy, ...) with the dialog footer.
func TestWelcomeFooterShowsOnlyDialogKeys(t *testing.T) {
	app, _ := newWelcomeApp(t)
	check := func(where string) {
		t.Helper()
		for _, fk := range app.activeFooterKeys() {
			if fk.Key == tcell.KeyF3 || fk.Key == tcell.KeyF5 {
				t.Errorf("%s: footer shows browser key %s %s", where, fk.KeyLabel, fk.Hint)
			}
		}
	}
	check("welcome")
	welcomeKey(app, tcell.KeyEnter, 0, tcell.ModNone)
	check("debounce step")
}

// TestWelcomeHiddenWhileStepOpen pins that a step dialog replaces the welcome screen on screen.
func TestWelcomeHiddenWhileStepOpen(t *testing.T) {
	app, _ := newWelcomeApp(t)
	if !welcomeDrawn(t, app) {
		t.Fatal("welcome screen not drawn")
	}
	welcomeKey(app, tcell.KeyDown, 0, tcell.ModNone)
	welcomeKey(app, tcell.KeyEnter, 0, tcell.ModNone) // Test keyboard
	if !app.model.KeyTestDialog.Open || welcomeDrawn(t, app) {
		t.Fatalf("key test open = %v, welcome still drawn behind it", app.model.KeyTestDialog.Open)
	}
}

func welcomeDrawn(t *testing.T, app *App) bool {
	t.Helper()
	screen := newScreen(t, 100, 30)
	ui.Render(screen, app.model, &app.styles)
	screen.Show()
	w, h := screen.Size()
	for y := 0; y < h; y++ {
		if strings.Contains(screenLine(screen, y, w), "Welcome to") {
			return true
		}
	}
	return false
}

// TestWelcomeDownFromLastStepFocusesCheckbox pins that Down on the last step moves on to the
// first checkbox and Up comes back to the steps.
func TestWelcomeDownFromLastStepFocusesCheckbox(t *testing.T) {
	app, _ := newWelcomeApp(t)
	st := &app.model.WelcomeDialog
	welcomeKey(app, tcell.KeyDown, 0, tcell.ModNone) // first step -> last step
	if st.Cursor != dialog.WelcomeStepCount-1 || st.Focus == dialog.WelcomeFKeys {
		t.Fatalf("after one Down: cursor %d focus %q", st.Cursor, st.Focus)
	}
	welcomeKey(app, tcell.KeyDown, 0, tcell.ModNone)
	if st.Focus != dialog.WelcomeFKeys {
		t.Fatalf("Down on the last step: focus %q, want the checkbox", st.Focus)
	}
	welcomeKey(app, tcell.KeyUp, 0, tcell.ModNone)
	if st.Focus != dialog.WelcomeSteps || st.Cursor != dialog.WelcomeStepCount-1 {
		t.Fatalf("Up from the checkbox: focus %q cursor %d, want the last step", st.Focus, st.Cursor)
	}
}
