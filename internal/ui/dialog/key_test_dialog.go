package dialog

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
	"github.com/paranoidi/paras-commander/internal/uiscrollbar"
)

// Test-keyboard dialog widget IDs. Close is also the dialog's Cancel button (dlg.Cancel is not
// used: Esc is a probe key while probing).
const (
	KeyTestRetest = dlg.ID("retest")
	KeyTestClose  = dlg.ID("close")
	keyTestList   = dlg.ID("keytest-list")
)

const (
	keyTestWidth   = 64
	keyTestMinW    = 40
	keyTestMinList = 3
	// keyTestKeyCol is the width of the chord column of a result row.
	keyTestKeyCol = 9
)

// KeyTestPhase is probing (every key press answers the current probe) or the summary.
type KeyTestPhase int

const (
	KeyTestProbing KeyTestPhase = iota
	KeyTestSummary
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
	// Scroll is the first visible row of the summary list.
	Scroll int
	// Focus is the focused widget of the summary ("" = Retest, the first button). A run that
	// ends with every probe passed lands on Close, any other on Retest.
	Focus dlg.ID
}

// NewKeyTestDialogState starts a run at the first probe.
func NewKeyTestDialogState() KeyTestDialogState {
	return KeyTestDialogState{Open: true, Results: make([]KeyTestResult, len(keymap.TerminalProbes))}
}

// Record stores the outcome of the current probe and moves on; after the last one the phase is
// the summary.
func (s *KeyTestDialogState) Record(r KeyTestResult) {
	if s.Phase != KeyTestProbing || s.Index >= len(s.Results) {
		return
	}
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

// KeyTestDialogView is the dialog's widget spec. Both phases share one geometry, so the dialog
// does not resize when the run completes: the result list (one row per probe, its status glyph from
// the theme's job statuses, a failed row ending in the probe's fix hint) above a separator and two
// bottom lines (the prompt and the Esc hint while probing, the count in the summary). While probing
// there are no buttons and blank rows hold their place. ok is false
// when it does not fit the layout.
func KeyTestDialogView(state KeyTestDialogState, layout Layout, styles *theme.Theme) (spec dlg.Spec, ok bool) {
	probes := keymap.TerminalProbes
	probing := state.Phase == KeyTestProbing
	var line1, line2 string
	var buttons []dlg.Button
	if probing {
		line1 = "All keys done."
		if state.Index < len(probes) {
			line1 = fmt.Sprintf("Press %s (%d of %d)", probes[state.Index].Label, state.Index+1, len(probes))
		}
		line2 = "Esc skips a key that does nothing."
	} else {
		line1 = fmt.Sprintf("%d of %d keys arrived correctly.", state.Passed(), len(probes))
		if state.AllPassed() {
			line1 = fmt.Sprintf("All %d keys arrived correctly.", len(probes))
		}
		line2 = "Retest asks for every key again."
		buttons = []dlg.Button{{ID: KeyTestRetest, Label: "Retest", Mnemonic: 'R'}, {ID: KeyTestClose, Label: "Close", Mnemonic: 'C'}}
	}
	rows := keyTestRows(state, styles)
	items := []dlg.Item{
		{ID: keyTestList, Kind: dlg.KindList, Height: len(rows), MinHeight: keyTestMinList},
		{Kind: dlg.KindSeparator},
		{Kind: dlg.KindLabel, Label: line1},
		{Kind: dlg.KindLabel, Label: line2},
	}
	if probing {
		// No buttons while probing (every key is a probe answer); blank rows take the button
		// strip's place so the dialog keeps its size when Retest / Close appear.
		items = append(items, dlg.Item{Kind: dlg.KindLabel}, dlg.Item{Kind: dlg.KindLabel})
	}
	spec = dlg.Spec{
		Title: "Test keyboard", Width: keyTestWidth, MinWidth: keyTestMinW, Unclamped: true, Margin: true,
		Groups:  []dlg.Group{{Columns: [][]dlg.Item{items}}},
		Buttons: buttons,
	}
	return fillList(spec, layout, keyTestList, func(height, _ int) dlg.Item {
		offset := state.Scroll
		if probing {
			offset = max(state.Index-height+1, 0) // keep the probe being asked in view
		}
		return scrollList(keyTestList, len(rows), height, offset, func(i int) dlg.ListRow { return rows[i] })
	})
}

// keyTestRows is the result list: one row per probe with its status glyph, chord and outcome.
func keyTestRows(state KeyTestDialogState, styles *theme.Theme) []dlg.ListRow {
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
