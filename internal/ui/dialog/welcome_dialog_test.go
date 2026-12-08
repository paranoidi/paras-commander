package dialog

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// welcomeGoldenState builds a welcome dialog. variant: "none", "debounce", "keyboard" or "both"
// (the steps done). focus: steps0, steps1, show, close.
func welcomeGoldenState(variant, focus string) WelcomeDialogState {
	st := WelcomeDialogState{Open: true, ShowAtStartup: true}
	st.DebounceDone = variant == "debounce" || variant == "both"
	st.KeyboardDone = variant == "keyboard" || variant == "both"
	switch focus {
	case "steps1":
		st.Cursor = 1
	case "show":
		st.Focus = WelcomeShow
	case "close":
		st.Focus = dlg.Cancel
	}
	return st
}

func TestWelcomeDialogGoldenRender(t *testing.T) {
	var cases []simpleGolden
	add := func(w, h int, variant, focus string, styles *theme.Theme, tag string) {
		st := welcomeGoldenState(variant, focus)
		name := fmt.Sprintf("%dx%d_%s_focus-%s%s", w, h, variant, focus, tag)
		cases = append(cases, simpleGolden{name, w, h, func(s tcell.Screen, l Layout) {
			DrawWelcomeDialog(s, l, st, "F1", "F9", styles)
		}})
	}
	ascii := asciiDialogStyles()
	add(80, 24, "none", "steps0", ascii, "")
	add(80, 24, "none", "steps1", ascii, "")
	add(80, 24, "debounce", "steps0", ascii, "")
	add(80, 24, "keyboard", "steps1", ascii, "")
	add(80, 24, "both", "steps0", ascii, "")
	add(80, 24, "both", "show", ascii, "")
	add(80, 24, "both", "close", ascii, "")
	add(80, 24, "none", "steps0", theme.Default(), "_nerd")
	add(80, 24, "both", "steps0", theme.Default(), "_nerd")
	add(60, 24, "none", "steps0", ascii, "")  // width = W-4, descriptions clipped
	add(46, 24, "both", "steps0", ascii, "")  // near the 44 floor
	add(80, 14, "none", "steps0", ascii, "")  // short screen
	add(100, 40, "both", "steps0", ascii, "") // large screen
	runSimpleGoldens(t, "welcome", cases)
}

func TestWelcomeKeyHintsComeFromTheCaller(t *testing.T) {
	for _, tc := range []struct{ help, menu, want string }{
		{"F1", "F9", "Press F1 at any time for help, F9 for the menu."},
		{"?", "", "Press ? at any time for help."},
		{"", "F2", "Press F2 for the menu."},
		{"", "", ""},
	} {
		if got := welcomeKeyHint(tc.help, tc.menu); got != tc.want {
			t.Errorf("welcomeKeyHint(%q, %q) = %q, want %q", tc.help, tc.menu, got, tc.want)
		}
	}
}

func TestWelcomeDoneStepIsMarkedDone(t *testing.T) {
	styles := asciiDialogStyles()
	spec := WelcomeDialogView(WelcomeDialogState{Open: true, DebounceDone: true}, "F1", "F9", styles)
	var rows []string
	for _, it := range spec.Groups[0].Columns[0] {
		if it.ID == WelcomeSteps {
			for _, r := range it.Rows {
				rows = append(rows, r.Text)
			}
		}
	}
	if len(rows) != 2 || !strings.Contains(rows[0], "done") || strings.Contains(rows[1], "done") {
		t.Fatalf("rows = %q, want only the first step done", rows)
	}
}
