package dialog

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
	"github.com/paranoidi/paras-commander/internal/uiscrollbar"
)

// Test-keyboard dialog widget IDs. Close is also the dialog's Cancel button (dlg.Cancel is not
// used: Esc is a probe key while probing and an ordinary key to explain).
const (
	KeyTestRun     = dlg.ID("test")
	KeyTestExplain = dlg.ID("explain")
	KeyTestClose   = dlg.ID("close")
	keyTestList    = dlg.ID("keytest-list")
)

const (
	keyTestWidth   = 64
	keyTestMinW    = 40
	keyTestMinList = 3
	// keyTestKeyCol is the width of the chord column of a result row.
	keyTestKeyCol = 9
	// keyTestExplainMax caps the Explain history.
	keyTestExplainMax = 50
)

// KeyTestPhase is idle (buttons, nothing tested), probing (every key press answers the current
// probe), the summary (buttons, with results) or explaining (every key press is shown as received).
type KeyTestPhase int

const (
	KeyTestIdle KeyTestPhase = iota
	KeyTestProbing
	KeyTestSummary
	KeyTestExplaining
)

// KeyTestStatus is the outcome of one probe.
type KeyTestStatus int

const (
	KeyTestPending KeyTestStatus = iota
	KeyTestPassed
	KeyTestFailed
	KeyTestSkipped
)

// KeyTestResult is what happened to one probe: its status and, for a failure, what arrived.
type KeyTestResult struct {
	Status   KeyTestStatus
	Received string
}

// KeyTestDialogState is the Options test-keyboard dialog. Results has one entry per
// keymap.TerminalProbes row; Index is the probe being asked while probing.
type KeyTestDialogState struct {
	Open    bool
	Phase   KeyTestPhase
	Index   int
	Results []KeyTestResult
	// Retry is what arrived on the first wrong press of the current probe, "" when no retry is
	// pending. The probe is then asked again; a second wrong press records the failure (Fail).
	Retry string
	// Scroll is the first visible row of the list while the buttons show.
	Scroll int
	// Focus is the focused widget of the button row ("" = Test, the first button). A run that
	// ends with every probe passed lands on Close, any other on Test.
	Focus dlg.ID
	// Resume is the button phase (idle or summary) that leaving Explain returns to.
	Resume KeyTestPhase
	// Explained are the Explain rows, oldest first, capped at keyTestExplainMax.
	Explained []string
	// ExitKey is the Esc or q ("Esc", "q") that was just pressed in Explain and waits for its second
	// press, "" when none does; ExitAt is when it was pressed.
	ExitKey string
	ExitAt  time.Time
}

// NewKeyTestDialogState opens the dialog on its buttons with nothing tested yet.
func NewKeyTestDialogState() KeyTestDialogState {
	return KeyTestDialogState{Open: true, Results: make([]KeyTestResult, len(keymap.TerminalProbes))}
}

// Capturing reports whether every key press goes to the dialog raw (probing, explaining) instead of
// through the normal key handling.
func (s KeyTestDialogState) Capturing() bool {
	return s.Open && (s.Phase == KeyTestProbing || s.Phase == KeyTestExplaining)
}

// StartProbing begins a run at the first probe, dropping earlier results.
func (s *KeyTestDialogState) StartProbing() {
	s.Phase = KeyTestProbing
	s.Index = 0
	s.Retry = ""
	s.Results = make([]KeyTestResult, len(keymap.TerminalProbes))
	s.Scroll = 0
	s.Focus = ""
}

// StartExplaining enters the Explain phase with an empty history.
func (s *KeyTestDialogState) StartExplaining() {
	s.Resume = s.Phase
	s.Phase = KeyTestExplaining
	s.Explained = nil
	s.ExitKey = ""
}

// RecordExplained adds the key to the Explain history. A plain Esc or q pressed twice in a row
// within config.KeyTestExplainExitWindow (ev at now) leaves Explain for the button phase it came
// from and reports true; any other key, or a press after the window, starts over.
func (s *KeyTestDialogState) RecordExplained(ev *tcell.EventKey, now time.Time) (exited bool) {
	if s.Phase != KeyTestExplaining {
		return false
	}
	s.Explained = append(s.Explained, keymap.ExplainEvent(ev))
	if over := len(s.Explained) - keyTestExplainMax; over > 0 {
		s.Explained = s.Explained[over:]
	}
	exitKey := ""
	switch {
	case ev.Modifiers() != tcell.ModNone:
	case ev.Key() == tcell.KeyEsc:
		exitKey = "Esc"
	case ev.Key() == tcell.KeyRune && tcellshim.EventRune(ev) == 'q':
		exitKey = "q"
	}
	if exitKey != "" && exitKey == s.ExitKey && now.Sub(s.ExitAt) < config.KeyTestExplainExitWindow {
		s.Phase = s.Resume
		s.ExitKey = ""
		return true
	}
	s.ExitKey, s.ExitAt = exitKey, now
	return false
}

// ExpireExit forgets a pending first Esc or q once its window has passed and reports whether it did.
func (s *KeyTestDialogState) ExpireExit(now time.Time) bool {
	if s.ExitKey == "" || now.Sub(s.ExitAt) < config.KeyTestExplainExitWindow {
		return false
	}
	s.ExitKey = ""
	return true
}

// Fail handles a wrong key (received is what arrived): the first one for a probe only sets Retry
// and asks the same probe again, in case the wrong key was a slip; the second records the failure.
func (s *KeyTestDialogState) Fail(received string) {
	if s.Retry == "" {
		s.Retry = received
		return
	}
	s.Record(KeyTestResult{Status: KeyTestFailed, Received: received})
}

// Record stores the outcome of the current probe, clears any pending Retry and moves on; after the
// last one the phase is the summary.
func (s *KeyTestDialogState) Record(r KeyTestResult) {
	if s.Phase != KeyTestProbing || s.Index >= len(s.Results) {
		return
	}
	s.Retry = ""
	s.Results[s.Index] = r
	s.Index++
	if s.Index >= len(s.Results) {
		s.Phase = KeyTestSummary
		s.Scroll = 0
		s.Focus = ""
		if s.AllPassed() {
			s.Focus = KeyTestClose
		}
	}
}

// Passed is the number of probes that arrived correctly.
func (s KeyTestDialogState) Passed() int {
	n := 0
	for _, r := range s.Results {
		if r.Status == KeyTestPassed {
			n++
		}
	}
	return n
}

// AllPassed reports whether every probe passed.
func (s KeyTestDialogState) AllPassed() bool { return s.Passed() == len(s.Results) }

// KeyTestDialogView is the dialog's widget spec. All phases share one geometry, so the dialog does
// not resize when the phase changes: the list (one row per probe, its status glyph from the theme's
// job statuses, a failed row ending in the probe's fix hint; the received keys while explaining)
// above a separator and two bottom lines (the prompt or hint, and the count or button hint). The
// idle and summary phases have the Test / Explain / Close buttons; while probing or explaining
// there are none (every key is taken raw) and blank rows hold their place. ok is false when it does
// not fit the layout.
func KeyTestDialogView(state KeyTestDialogState, layout Layout, styles *theme.Theme) (spec dlg.Spec, ok bool) {
	probes := keymap.TerminalProbes
	var line1, line2 string
	var buttons []dlg.Button
	switch state.Phase {
	case KeyTestProbing:
		line1 = "All keys done."
		if state.Index < len(probes) {
			again := ""
			if state.Retry != "" {
				again = " again"
			}
			line1 = fmt.Sprintf("Press %s%s (%d of %d)", probes[state.Index].Label, again, state.Index+1, len(probes))
		}
		line2 = "Esc skips a key that does nothing."
	case KeyTestExplaining:
		line1 = "Press any key to see what arrives."
		line2 = "Esc or q twice exits."
		if state.ExitKey != "" {
			line2 = "Press " + state.ExitKey + " again to exit"
		}
	default:
		line1 = "Not tested yet."
		line2 = "Test asks for each key; Explain shows what arrives."
		if state.Phase == KeyTestSummary {
			line1 = fmt.Sprintf("%d of %d keys arrived correctly.", state.Passed(), len(probes))
			if state.AllPassed() {
				line1 = fmt.Sprintf("All %d keys arrived correctly.", len(probes))
			}
		}
		buttons = []dlg.Button{
			{ID: KeyTestRun, Label: "Test", Mnemonic: 'T'},
			{ID: KeyTestExplain, Label: "Explain", Mnemonic: 'E'},
			{ID: KeyTestClose, Label: "Close", Mnemonic: 'C'},
		}
	}
	rows := keyTestRows(state, styles)
	items := []dlg.Item{
		// The list always asks for one row per probe, so the dialog keeps its size in every phase.
		{ID: keyTestList, Kind: dlg.KindList, Height: len(probes), MinHeight: keyTestMinList},
		{Kind: dlg.KindSeparator},
		{Kind: dlg.KindLabel, Label: line1},
		{Kind: dlg.KindLabel, Label: line2},
	}
	if len(buttons) == 0 {
		// No buttons while every key is taken raw; blank rows take the button strip's place.
		items = append(items, dlg.Item{Kind: dlg.KindLabel}, dlg.Item{Kind: dlg.KindLabel})
	}
	spec = dlg.Spec{
		Title: "Test keyboard", Width: keyTestWidth, MinWidth: keyTestMinW, Unclamped: true, Margin: true,
		Groups:  []dlg.Group{{Columns: [][]dlg.Item{items}}},
		Buttons: buttons,
	}
	return fillList(spec, layout, keyTestList, func(height, _ int) dlg.Item {
		offset := state.Scroll
		switch state.Phase {
		case KeyTestProbing:
			offset = max(state.Index-height+1, 0) // keep the probe being asked in view
		case KeyTestExplaining:
			offset = max(len(rows)-height, 0) // newest key at the bottom
		}
		return scrollList(keyTestList, len(rows), height, offset, func(i int) dlg.ListRow { return rows[i] })
	})
}

// keyTestRows is the Explain history while explaining, else the result list: one row per probe with its status glyph, chord and outcome.
func keyTestRows(state KeyTestDialogState, styles *theme.Theme) []dlg.ListRow {
	if state.Phase == KeyTestExplaining {
		rows := make([]dlg.ListRow, 0, len(state.Explained))
		for _, line := range state.Explained {
			rows = append(rows, dlg.ListRow{Text: line})
		}
		return rows
	}
	rows := make([]dlg.ListRow, 0, len(keymap.TerminalProbes))
	for i, p := range keymap.TerminalProbes {
		res := KeyTestResult{}
		if i < len(state.Results) {
			res = state.Results[i]
		}
		status, text := "", ""
		switch {
		case res.Status == KeyTestPassed:
			status, text = "completed", "ok"
		case res.Status == KeyTestFailed:
			status, text = "failed", "received "+res.Received+": "+p.Hint
		case res.Status == KeyTestSkipped:
			status, text = "canceled", "skipped"
		case state.Phase == KeyTestProbing && i == state.Index:
			status, text = "running", "waiting ..."
			if state.Retry != "" {
				text = "received " + state.Retry + ", try again"
			}
		}
		rows = append(rows, keyTestRow(styles, status, p.Key, text))
	}
	return rows
}

// setupStatusIcon is the status glyph and style of a setup-style row: the theme's job status in
// its status style, or the dimmed untested mark when status is "". The Test keyboard rows and the
// welcome screen's steps share it. Without Nerd Font icons the marks are ASCII (setupStatusASCII).
func setupStatusIcon(styles *theme.Theme, status string) (string, tcell.Style) {
	if status == "" {
		return styles.IconDialogUntested(), styles.DialogOptionDisabledStyle()
	}
	icon := styles.IconJobsList(status)
	if !styles.UseNerdfontIcons {
		icon = setupStatusASCII[status] // the job-status glyphs are Nerd Font ones
	}
	return icon, styles.StatusStyleOn(status, styles.DialogSurface)
}

// setupStatusASCII are the setup-row status marks without Nerd Font icons.
var setupStatusASCII = map[string]string{"completed": "*", "failed": "x", "canceled": "-", "running": ">"}

// keyTestRow is one result row: the status icon (the theme's job status in its status style, or
// the dimmed untested mark for a probe not asked yet), then the chord padded to its column and the
// outcome.
func keyTestRow(styles *theme.Theme, status, key, text string) dlg.ListRow {
	icon, style := setupStatusIcon(styles, status)
	return dlg.ListRow{
		Text:  icon + " " + padKeyTestKey(key) + text,
		Spans: []primitive.Span{{Start: 0, End: utf8.RuneCountInString(icon), Style: style}},
	}
}

func padKeyTestKey(key string) string {
	if n := keyTestKeyCol - utf8.RuneCountInString(key); n > 0 {
		return key + strings.Repeat(" ", n)
	}
	return key + " "
}

// DrawKeyTestDialog renders the test-keyboard dialog from its widget spec.
func DrawKeyTestDialog(screen tcell.Screen, layout Layout, state KeyTestDialogState, styles *theme.Theme, scrollbarStyle uiscrollbar.Style) {
	if !state.Open {
		return
	}
	if spec, ok := KeyTestDialogView(state, layout, styles); ok {
		spec.ScrollbarStyle = scrollbarStyle
		dlg.Draw(screen, layout.Width, layout.Height, spec, state.Focus, styles)
	}
}
