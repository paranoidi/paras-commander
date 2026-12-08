package keymap

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v3"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

// TerminalProbe is one check of the Options "Test keyboard" dialog: a chord the user is asked to
// press and the short fix hint shown after what arrived when it fails. Each probe stands for one
// independent way terminals fail, not for one binding (the user docs list the chords that fail
// together and the tmux settings).
type TerminalProbe struct {
	// Key is the chord in keybindings.toml spelling.
	Key string
	// Label is the chord as the user presses it ("Ctrl+M").
	Label string
	// Hint is the short fix shown on the failed row, after what arrived.
	Hint string
}

// TerminalProbes are the checks, in the order they are asked. The matching rule is ProbeMatches.
var TerminalProbes = []TerminalProbe{
	{Key: "C-m", Label: "Ctrl+M", Hint: "enable extended keys (CSI-u)"},
	{Key: "C-1", Label: "Ctrl+1", Hint: "enable extended keys (CSI-u)"},
	{Key: "M-o", Label: "Alt+O", Hint: "set Alt/Option to send Meta"},
	{Key: "C-left", Label: "Ctrl+Left", Hint: "tmux: set extended-keys on"},
	{Key: "S-F3", Label: "Shift+F3", Hint: "shifted F-keys not reported"},
	{Key: "M-N", Label: "Alt+Shift+N", Hint: "Alt+Shift letters not reported"},
}

// ProbeMatches reports whether ev is the chord p asks for. It compares the raw event, not the
// canonical chord alone: tcell gives KeyCtrlM the value of KeyEnter (KeyCtrlI of Tab, KeyCtrlH of
// Backspace) and CanonicalChord folds them, so a bare Enter would otherwise pass for Ctrl+M. A
// probe spelled with a Ctrl modifier therefore needs ModCtrl on the event itself.
func ProbeMatches(p TerminalProbe, ev *tcell.EventKey) bool {
	if ev == nil {
		return false
	}
	want, err := ParseKey(p.Key)
	if err != nil {
		return false
	}
	if probeWantsCtrl(p.Key) && NormalizeAltMeta(ev.Modifiers())&tcell.ModCtrl == 0 {
		return false
	}
	got := EventChord(ev)
	if got.Key == tcell.KeyRune {
		// A terminal that reports Alt+Shift+a as 'a' + Shift still sent the chord "M-A".
		if got.Mod&tcell.ModShift != 0 && unicode.IsLetter(got.Rune) {
			got.Rune = unicode.ToUpper(got.Rune)
		}
		got.Mod &^= tcell.ModShift
	}
	return CanonicalChord(want) == CanonicalChord(got)
}

// probeWantsCtrl reports whether the probe's key spelling carries the Ctrl modifier.
func probeWantsCtrl(key string) bool {
	k := strings.ToLower(key)
	return strings.HasPrefix(k, "c-") || strings.Contains(k, "-c-")
}

// ProbeReceived names what arrived for the "received ..." text of a failed probe. A bare Enter,
// Tab, Backspace or NUL is named as such (DisplayEvent would call them C-m, C-i, C-h, C-Space).
func ProbeReceived(ev *tcell.EventKey) string {
	if ev == nil {
		return ""
	}
	mod := NormalizeAltMeta(ev.Modifiers())
	if mod&tcell.ModCtrl == 0 {
		name := ""
		switch ev.Key() {
		case tcell.KeyEnter:
			name = "Enter"
		case tcell.KeyTab:
			name = "Tab"
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			name = "Backspace"
		case tcell.KeyNUL:
			name = "NUL"
		}
		if name != "" {
			if mod&tcell.ModAlt != 0 {
				name = "M-" + name
			}
			if mod&tcell.ModShift != 0 {
				name = "S-" + name
			}
			return name
		}
	}
	return DisplayEvent(ev)
}

// ExplainEvent is one row of the Test keyboard dialog's Explain phase: the chord in
// keybindings.toml spelling (ProbeReceived), then what tcell reports for the raw event: its key
// name, the rune if any and the modifiers as the terminal sent them (before Meta is folded into Alt).
func ExplainEvent(ev *tcell.EventKey) string {
	if ev == nil {
		return ""
	}
	key := tcell.KeyNames[ev.Key()]
	if ev.Key() == tcell.KeyRune {
		key = "Rune"
	}
	var mods []string
	for _, m := range []struct {
		mask tcell.ModMask
		name string
	}{{tcell.ModCtrl, "Ctrl"}, {tcell.ModAlt, "Alt"}, {tcell.ModMeta, "Meta"}, {tcell.ModShift, "Shift"}} {
		if ev.Modifiers()&m.mask != 0 {
			mods = append(mods, m.name)
		}
	}
	if len(mods) == 0 {
		mods = []string{"none"}
	}
	out := fmt.Sprintf("%-10s key=%s", ProbeReceived(ev), key)
	if tcellshim.EventRune(ev) != 0 {
		out += fmt.Sprintf(" rune=%q", tcellshim.EventRune(ev))
	}
	return out + " mod=" + strings.Join(mods, "+")
}
