package app

import (
	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// openKeyTestDialog starts the Options test-keyboard dialog at its first probe.
func (a *App) openKeyTestDialog() {
	a.clearTransientMessage()
	a.model.KeyTestDialog = dialog.NewKeyTestDialogState()
}

func (a *App) closeKeyTestDialog() {
	a.model.KeyTestDialog = dialog.KeyTestDialogState{}
}

func (a *App) retestKeyTestDialog() {
	a.model.KeyTestDialog = dialog.NewKeyTestDialogState()
}

// keyTestProbing reports whether the dialog is asking for probe keys: every key press, whatever
// it is, answers the current probe, so handleKey routes it here before any other key handling.
func (a *App) keyTestProbing() bool {
	st := &a.model.KeyTestDialog
	return st.Open && st.Phase == dialog.KeyTestProbing
}

// handleKeyTestProbeKey records the raw key as the current probe's answer: a pass when it is the
// chord asked for, a skip on a bare Esc, else a failure carrying what arrived.
func (a *App) handleKeyTestProbeKey(event *tcell.EventKey) {
	st := &a.model.KeyTestDialog
	p := keymap.TerminalProbes[st.Index]
	switch {
	case keymap.ProbeMatches(p, event):
		st.Record(dialog.KeyTestResult{Status: dialog.KeyTestPassed})
	case event.Key() == tcell.KeyEsc && event.Modifiers() == tcell.ModNone:
		st.Record(dialog.KeyTestResult{Status: dialog.KeyTestSkipped})
	default:
		st.Record(dialog.KeyTestResult{Status: dialog.KeyTestFailed, Received: keymap.ProbeReceived(event)})
	}
	if st.Phase == dialog.KeyTestSummary {
		a.markKeyboardTested() // a run that reached the summary is a done setup step
	}
}

// handleKeyTestDialogKey drives the summary phase (Retest / Close and the list scroll).
func (a *App) handleKeyTestDialogKey(event *tcell.EventKey) {
	st := &a.model.KeyTestDialog
	w, h := a.screen.Size()
	spec, ok := dialog.KeyTestDialogView(*st, a.layoutForTerminalSize(w, h), &a.styles)
	if !ok {
		return
	}
	if ev, ok := dlg.HandleMnemonic(spec, &st.Focus, event); ok {
		a.applyKeyTestEvent(ev)
		return
	}
	if ev, ok := dlg.HandleKey(spec, &st.Focus, event); ok {
		a.applyKeyTestEvent(ev)
	}
}

// applyKeyTestEvent acts on a widget event of the dialog (key or click).
func (a *App) applyKeyTestEvent(ev dlg.Event) {
	switch {
	case ev.Kind == dlg.EventListMove:
		a.model.KeyTestDialog.Scroll = ev.Offset
	case ev.ID == dialog.KeyTestRetest:
		a.retestKeyTestDialog()
	case ev.ID == dialog.KeyTestClose:
		a.closeKeyTestDialog()
	}
}
