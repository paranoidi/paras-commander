package keymap

import (
	"testing"

	"github.com/gdamore/tcell/v3"
)

func probeByKey(t *testing.T, key string) TerminalProbe {
	t.Helper()
	for _, p := range TerminalProbes {
		if p.Key == key {
			return p
		}
	}
	t.Fatalf("no probe %q", key)
	return TerminalProbe{}
}

// TestProbeMatchesEventShapes feeds the event shapes tcell's input processor produces for each
// probe (legacy bytes, CSI-u, modifyOtherKeys) and checks pass / fail and the received text.
func TestProbeMatchesEventShapes(t *testing.T) {
	ctrlAlt := tcell.ModCtrl | tcell.ModAlt
	cases := []struct {
		name     string
		probe    string
		ev       *tcell.EventKey
		want     bool
		received string
	}{
		// C-m: legacy sends CR, which is Enter.
		{"C-m legacy CR", "C-m", tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone), false, "Enter"},
		{"C-m legacy CR rune shape", "C-m", tcell.NewEventKey(tcell.KeyRune, "\r", tcell.ModNone), false, "Enter"},
		{"C-m CSI-u", "C-m", tcell.NewEventKey(tcell.KeyRune, "m", tcell.ModCtrl), true, "C-m"},
		{"C-m CSI-u key ctrl-m", "C-m", tcell.NewEventKey(tcell.KeyCtrlM, "", tcell.ModCtrl), true, "C-m"},
		{"C-m not Ctrl+Enter shape sans ctrl", "C-m", tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModShift), false, "S-Enter"},
		{"C-m Tab", "C-m", tcell.NewEventKey(tcell.KeyTab, "", tcell.ModNone), false, "Tab"},
		{"C-m Backspace", "C-m", tcell.NewEventKey(tcell.KeyBackspace, "", tcell.ModNone), false, "Backspace"},
		{"C-m bare NUL", "C-m", tcell.NewEventKey(tcell.KeyRune, " ", tcell.ModCtrl), false, "C-Space"},
		{"C-m other ctrl letter", "C-m", tcell.NewEventKey(tcell.KeyCtrlJ, "", tcell.ModCtrl), false, "C-j"},
		{"C-m Esc", "C-m", tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone), false, "Esc"},

		// C-1: legacy sends the digit.
		{"C-1 legacy", "C-1", tcell.NewEventKey(tcell.KeyRune, "1", tcell.ModNone), false, "1"},
		{"C-1 legacy NUL-ish C-2", "C-1", tcell.NewEventKey(tcell.KeyRune, " ", tcell.ModCtrl), false, "C-Space"},
		{"C-1 CSI-u", "C-1", tcell.NewEventKey(tcell.KeyRune, "1", tcell.ModCtrl), true, "C-1"},
		{"C-1 modifyOtherKeys", "C-1", tcell.NewEventKey(tcell.KeyRune, "1", tcell.ModCtrl), true, "C-1"},
		{"C-1 alt digit", "C-1", tcell.NewEventKey(tcell.KeyRune, "1", tcell.ModAlt), false, "M-1"},
		{"C-1 ctrl alt digit", "C-1", tcell.NewEventKey(tcell.KeyRune, "1", ctrlAlt), false, "C-M-1"},

		// M-o: legacy Esc prefix works; Option-as-glyph and plain o do not.
		{"M-o legacy esc prefix", "M-o", tcell.NewEventKey(tcell.KeyRune, "o", tcell.ModAlt), true, "M-o"},
		{"M-o meta bit", "M-o", tcell.NewEventKey(tcell.KeyRune, "o", tcell.ModMeta), true, "M-o"},
		{"M-o CSI-u", "M-o", tcell.NewEventKey(tcell.KeyRune, "o", tcell.ModAlt), true, "M-o"},
		{"M-o option glyph", "M-o", tcell.NewEventKey(tcell.KeyRune, "ø", tcell.ModNone), false, "ø"},
		{"M-o plain", "M-o", tcell.NewEventKey(tcell.KeyRune, "o", tcell.ModNone), false, "o"},

		// C-left: xterm modifier parameter vs a plain Left.
		{"C-left CSI 1;5D", "C-left", tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModCtrl), true, "C-←"},
		{"C-left plain", "C-left", tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModNone), false, "←"},
		{"C-left alt", "C-left", tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModAlt), false, "M-←"},
		{"C-left right", "C-left", tcell.NewEventKey(tcell.KeyRight, "", tcell.ModCtrl), false, "C-→"},

		// S-F3: terminfo shift-F3 vs the F15 some terminals send.
		{"S-F3 CSI 1;2R", "S-F3", tcell.NewEventKey(tcell.KeyF3, "", tcell.ModShift), true, "S-F3"},
		{"S-F3 plain F3", "S-F3", tcell.NewEventKey(tcell.KeyF3, "", tcell.ModNone), false, "F3"},
		{"S-F3 as F15", "S-F3", tcell.NewEventKey(tcell.KeyF15, "", tcell.ModNone), false, ""},

		// M-N: legacy Alt+Shift+n is the rune 'N' with Alt; the kitty protocol sends 'n' with Shift.
		{"M-N legacy", "M-N", tcell.NewEventKey(tcell.KeyRune, "N", tcell.ModAlt), true, "M-N"},
		{"M-N kitty", "M-N", tcell.NewEventKey(tcell.KeyRune, "n", tcell.ModAlt|tcell.ModShift), true, ""},
		{"M-N lowercase alt", "M-N", tcell.NewEventKey(tcell.KeyRune, "n", tcell.ModAlt), false, "M-n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := probeByKey(t, c.probe)
			if got := ProbeMatches(p, c.ev); got != c.want {
				t.Fatalf("ProbeMatches(%s) = %v, want %v", c.probe, got, c.want)
			}
			if c.received != "" {
				if got := ProbeReceived(c.ev); got != c.received {
					t.Fatalf("ProbeReceived = %q, want %q", got, c.received)
				}
			}
		})
	}
}

func TestProbeMatchesNilAndTable(t *testing.T) {
	if ProbeMatches(TerminalProbes[0], nil) || ProbeReceived(nil) != "" {
		t.Fatal("nil event matched")
	}
	for _, p := range TerminalProbes {
		if _, err := ParseKey(p.Key); err != nil {
			t.Errorf("probe %q does not parse: %v", p.Key, err)
		}
		if p.Label == "" || p.Hint == "" {
			t.Errorf("probe %q lacks label, hint or also list", p.Key)
		}
	}
}
