package dialog

import (
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// Welcome dialog widget IDs. The Close button is dlg.Cancel.
const (
	WelcomeSteps = dlg.ID("welcome-steps")
	WelcomeShow  = dlg.ID("welcome-show")
	WelcomeFKeys = dlg.ID("welcome-fkeys")
)

// Welcome step rows, in the order the list shows them.
const (
	WelcomeStepDebounce = iota
	WelcomeStepKeyboard
	WelcomeStepCount
)

// WelcomeStepMnemonics are the Alt letters that open the steps (list rows have no mnemonics, so
// the key handler maps them).
var WelcomeStepMnemonics = [WelcomeStepCount]rune{WelcomeStepDebounce: 'd', WelcomeStepKeyboard: 'k'}

const (
	welcomeWidth = 68
	welcomeMinW  = 44
)

var welcomeSteps = [WelcomeStepCount]struct{ name, desc string }{
	WelcomeStepDebounce: {"Calibrate debounce", "tunes how fast held keys move the cursor"},
	WelcomeStepKeyboard: {"Test keyboard", "checks Ctrl/Alt shortcuts reach pc"},
}

// WelcomeDialogState is the startup welcome screen: setup steps that open other dialogs on top of
// it, the prefer-function-keys checkbox and the show-at-startup checkbox. Done flags mirror the [ui] config keys.
type WelcomeDialogState struct {
	Open bool
	// Focus is the focused widget ("" = the steps list, the first widget).
	Focus dlg.ID
	// Cursor is the highlighted step row.
	Cursor        int
	ShowAtStartup bool
	// PreferFunctionKeys mirrors [ui].prefer_function_keys.
	PreferFunctionKeys bool
	DebounceDone       bool
	KeyboardDone       bool
}

// StepDone reports whether setup step i is done.
func (s WelcomeDialogState) StepDone(i int) bool {
	if i == WelcomeStepDebounce {
		return s.DebounceDone
	}
	return s.KeyboardDone
}

// WelcomeDialogView is the dialog's widget spec. helpKey and menuKey are the labels of the keys
// bound to help and the menu bar ("" when unbound). The spec is unclamped: it always draws.
func WelcomeDialogView(state WelcomeDialogState, helpKey, menuKey string, styles *theme.Theme) dlg.Spec {
	nameW := 0
	for _, st := range welcomeSteps {
		nameW = max(nameW, utf8.RuneCountInString(st.name))
	}
	rows := make([]dlg.ListRow, 0, WelcomeStepCount)
	for i, st := range welcomeSteps {
		status, desc := "", st.desc
		if state.StepDone(i) {
			status, desc = "completed", "done"
		}
		icon, iconStyle := setupStatusIcon(styles, status)
		head := icon + " " + st.name
		spans := []primitive.Span{{Start: 0, End: utf8.RuneCountInString(icon), Style: iconStyle}}
		pad := strings.Repeat(" ", nameW-utf8.RuneCountInString(st.name)+3)
		descStart := utf8.RuneCountInString(head + pad)
		spans = append(spans, primitive.Span{Start: descStart, End: descStart + utf8.RuneCountInString(desc), Style: styles.DialogOptionDisabledStyle()})
		rows = append(rows, dlg.ListRow{Text: head + pad + desc, Spans: spans})
	}
	items := []dlg.Item{
		{Kind: dlg.KindLabel, Label: "A twin-panel file manager for the terminal."},
	}
	if hint := welcomeKeyHint(helpKey, menuKey); hint != "" {
		items = append(items, dlg.Item{Kind: dlg.KindLabel, Label: hint})
	}
	items = append(items,
		dlg.Item{Kind: dlg.KindLabel},
		dlg.Item{Kind: dlg.KindLabel, Label: "Set up your terminal"},
		dlg.Item{Kind: dlg.KindLabel},
		dlg.Item{ID: WelcomeSteps, Kind: dlg.KindList, Rows: rows, Cursor: state.Cursor, Height: len(rows), MinHeight: len(rows)},
		dlg.Item{Kind: dlg.KindLabel},
		dlg.Item{ID: WelcomeFKeys, Kind: dlg.KindCheckbox, Label: PreferFunctionKeysLabel, Mnemonic: 'p', On: state.PreferFunctionKeys},
		dlg.Item{ID: WelcomeShow, Kind: dlg.KindCheckbox, Label: "Show this screen at startup", Mnemonic: 's', On: state.ShowAtStartup},
	)
	return dlg.Spec{
		Title: "Welcome to Paras Commander", Width: welcomeWidth, MinWidth: welcomeMinW, Unclamped: true, Margin: true,
		Groups:  []dlg.Group{{Columns: [][]dlg.Item{items}}},
		Buttons: []dlg.Button{{ID: dlg.Cancel, Label: "Close", Mnemonic: 'C'}},
	}
}

// welcomeKeyHint is the "Press F1 ..., F9 ..." line; a key that is not bound leaves its clause out.
func welcomeKeyHint(helpKey, menuKey string) string {
	var parts []string
	if helpKey != "" {
		parts = append(parts, helpKey+" at any time for help")
	}
	if menuKey != "" {
		parts = append(parts, menuKey+" for the menu")
	}
	if len(parts) == 0 {
		return ""
	}
	return "Press " + strings.Join(parts, ", ") + "."
}

// DrawWelcomeDialog renders the welcome dialog from its widget spec.
func DrawWelcomeDialog(screen tcell.Screen, layout Layout, state WelcomeDialogState, helpKey, menuKey string, styles *theme.Theme) {
	if !state.Open {
		return
	}
	dlg.Draw(screen, layout.Width, layout.Height, WelcomeDialogView(state, helpKey, menuKey, styles), state.Focus, styles)
}
