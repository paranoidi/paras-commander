package app

import (
	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// openWelcomeDialog opens the welcome screen with its steps' done flags and the show-at-startup
// checkbox taken from the config, and the hints for help and the menu from the loaded keymap.
func (a *App) openWelcomeDialog() {
	a.clearTransientMessage()
	a.refreshWelcomeKeyHint()
	a.model.WelcomeDialog = dialog.WelcomeDialogState{
		Open:               true,
		ShowAtStartup:      a.config.UI.ShowWelcome,
		PreferFunctionKeys: a.config.UI.PreferFunctionKeys,
		DebounceDone:       a.config.UI.DebounceCalibrated,
		KeyboardDone:       a.config.UI.KeyboardTested,
	}
}

// openWelcomeAtStartup opens the welcome screen when [ui].show_welcome is on or pc runs in dev
// mode, except in file-picker (chooser) mode, which must reach the file list at once.
func (a *App) openWelcomeAtStartup() {
	if (a.config.UI.ShowWelcome || a.devMode) && a.chooserFile == "" {
		a.openWelcomeDialog()
	}
}

// refreshWelcomeKeyHint resolves the help and menu keys of the welcome screen's key hint line.
func (a *App) refreshWelcomeKeyHint() {
	a.model.WelcomeHelpKey = a.keys.Global.MenuBindingLabel(keymap.ActionAppShowHelp)
	a.model.WelcomeMenuKey = a.keys.Global.MenuBindingLabel(keymap.ActionAppOpenMenu)
}

func (a *App) closeWelcomeDialog() {
	a.model.WelcomeDialog = dialog.WelcomeDialogState{}
}

func (a *App) welcomeSpec() dlg.Spec {
	return dialog.WelcomeDialogView(a.model.WelcomeDialog, a.model.WelcomeHelpKey, a.model.WelcomeMenuKey, &a.styles)
}

// handleWelcomeDialogKey drives the welcome screen. It is checked after the step dialogs' input
// modes, so it only sees keys while no step dialog is open on top of it.
func (a *App) handleWelcomeDialogKey(event *tcell.EventKey) {
	st := &a.model.WelcomeDialog
	spec := a.welcomeSpec()
	if event.Key() == tcell.KeyRune && keymap.AltLetterModifiers(event.Modifiers()) {
		for step, r := range dialog.WelcomeStepMnemonics {
			if tcellshim.EventRune(event) == r {
				a.openWelcomeStep(step)
				return
			}
		}
	}
	if ev, ok := dlg.HandleMnemonic(spec, &st.Focus, event); ok {
		a.applyWelcomeEvent(ev)
		return
	}
	// A dlg list keeps Down on its last row; here Down from the last step goes on to the checkboxes.
	onSteps := st.Focus == dialog.WelcomeSteps || st.Focus == ""
	if onSteps && event.Key() == tcell.KeyDown && event.Modifiers() == tcell.ModNone && st.Cursor == dialog.WelcomeStepCount-1 {
		st.Focus = dialog.WelcomeFKeys
		return
	}
	if ev, ok := dlg.HandleKey(spec, &st.Focus, event); ok {
		a.applyWelcomeEvent(ev)
	}
}

// applyWelcomeEvent acts on a widget event of the welcome screen (key or click).
func (a *App) applyWelcomeEvent(ev dlg.Event) {
	st := &a.model.WelcomeDialog
	switch {
	case ev.Kind == dlg.EventListMove:
		st.Cursor = ev.Index
	case ev.ID == dialog.WelcomeSteps:
		a.openWelcomeStep(ev.Index)
	case ev.ID == dialog.WelcomeShow:
		st.ShowAtStartup = !st.ShowAtStartup
		a.config.UI.ShowWelcome = st.ShowAtStartup
		a.persistSetupFlag("show_welcome", st.ShowAtStartup)
	case ev.ID == dialog.WelcomeFKeys:
		st.PreferFunctionKeys = !st.PreferFunctionKeys
		a.setPreferFunctionKeys(st.PreferFunctionKeys)
		a.persistSetupFlag("prefer_function_keys", st.PreferFunctionKeys)
		a.refreshWelcomeKeyHint() // the "Press F1 ..." line names the keys the hints now show
	case ev.ID == dlg.Cancel:
		a.closeWelcomeDialog()
	}
}

// openWelcomeStep opens the dialog of a setup step in place of the welcome screen (which stays
// open, hidden, underneath), already measuring or probing.
func (a *App) openWelcomeStep(step int) {
	switch step {
	case dialog.WelcomeStepDebounce:
		a.openDebounceCalibrateDialog()
		a.beginDebounceCalibrateMeasuring()
	case dialog.WelcomeStepKeyboard:
		a.openKeyTestDialog()
	}
}

// markKeyboardTested records the Test keyboard step as done.
func (a *App) markKeyboardTested() {
	a.model.WelcomeDialog.KeyboardDone = true
	if !a.config.UI.KeyboardTested {
		a.config.UI.KeyboardTested = true
		a.persistSetupFlag("keyboard_tested", true)
	}
}

// persistSetupFlag writes one [ui] bool; a failed write leaves the in-memory value in place (the
// flag is a convenience, not worth an error dialog).
func (a *App) persistSetupFlag(key string, v bool) {
	_ = a.persistPartial(map[string]interface{}{"ui": map[string]interface{}{key: v}})
}
