package app

import (
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// openKeyTestDialog opens the Options test-keyboard dialog on its buttons; nothing is asked until
// Test is pressed.
func (a *App) openKeyTestDialog() {
	a.clearTransientMessage()
	a.model.KeyTestDialog = dialog.NewKeyTestDialogState()
}

func (a *App) closeKeyTestDialog() {
	a.keyTestExplainExit.Stop()
	a.model.KeyTestDialog = dialog.KeyTestDialogState{}
}

// keyTestCapturing reports whether the dialog takes every key press raw (probing: the answer to the
// current probe; explaining: shown as received), so handleKey routes it here before any other key
// handling.
func (a *App) keyTestCapturing() bool { return a.model.KeyTestDialog.Capturing() }

// handleKeyTestRawKey gives the raw key to the phase that takes it.
func (a *App) handleKeyTestRawKey(event *tcell.EventKey) {
	if a.model.KeyTestDialog.Phase == dialog.KeyTestExplaining {
		a.handleKeyTestExplainKey(event)
		return
	}
	a.handleKeyTestProbeKey(event)
}

// keyTestExplainExitPayload is posted when the window for the second Esc or q has passed.
type keyTestExplainExitPayload struct{}

// handleKeyTestExplainKey shows the raw key and leaves Explain on a second plain Esc or q. A first
// one arms a timer that repaints once the window passes, so the "press again" hint goes away by
// itself.
func (a *App) handleKeyTestExplainKey(event *tcell.EventKey) {
	st := &a.model.KeyTestDialog
	a.keyTestExplainExit.Stop()
	if st.RecordExplained(event, time.Now()) {
		return
	}
	if st.ExitKey != "" {
		a.keyTestExplainExit.Arm(config.KeyTestExplainExitWindow, func() {
			_ = tcellshim.Wake(a.screen, keyTestExplainExitPayload{})
		})
	}
}

// applyKeyTestExplainExit drops the pending first Esc or q once its window has passed and reports
// whether the dialog needs a repaint.
func (a *App) applyKeyTestExplainExit() bool {
	st := &a.model.KeyTestDialog
	return st.Open && st.ExpireExit(time.Now())
}

// handleKeyTestProbeKey records the raw key as the current probe's answer: a pass when it is the
// chord asked for, a skip on a bare Esc, else a wrong key: the first one asks again, the second
// is a failure carrying what arrived.
func (a *App) handleKeyTestProbeKey(event *tcell.EventKey) {
	st := &a.model.KeyTestDialog
	p := keymap.TerminalProbes[st.Index]
	switch {
	case keymap.ProbeMatches(p, event):
		st.Record(dialog.KeyTestResult{Status: dialog.KeyTestPassed})
	case event.Key() == tcell.KeyEsc && event.Modifiers() == tcell.ModNone:
		st.Record(dialog.KeyTestResult{Status: dialog.KeyTestSkipped})
	default:
		st.Fail(keymap.ProbeReceived(event))
	}
	if st.Phase == dialog.KeyTestSummary {
		a.markKeyboardTested() // a run that reached the summary is a done setup step
	}
}

// handleKeyTestDialogKey drives the button phases (Test / Explain / Close and the list scroll).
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
	case ev.ID == dialog.KeyTestRun:
		a.model.KeyTestDialog.StartProbing()
	case ev.ID == dialog.KeyTestExplain:
		a.model.KeyTestDialog.StartExplaining()
	case ev.ID == dialog.KeyTestClose:
		a.closeKeyTestDialog()
	}
}
