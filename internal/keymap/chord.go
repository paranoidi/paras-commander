package keymap

import (
	"github.com/gdamore/tcell/v3"
	"unicode"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

// Chord is a single key chord (no multi-stroke sequences).
type Chord struct {
	Key  tcell.Key
	Rune rune
	Mod  tcell.ModMask
}

// NormalizeAltMeta maps ModMeta into ModAlt. Many terminals encode the physical
// Alt/Option key as ModMeta (or Meta+Alt together) while our TOML "M-" prefix
// parses as ModAlt only, so lookup would otherwise miss those chords.
func NormalizeAltMeta(m tcell.ModMask) tcell.ModMask {
	if m&tcell.ModMeta != 0 {
		m = (m &^ tcell.ModMeta) | tcell.ModAlt
	}
	return m
}

// AltLetterModifiers reports whether m is Alt-only for a letter mnemonic after
// normalizing Meta→Alt (no Ctrl/Shift).
func AltLetterModifiers(m tcell.ModMask) bool {
	return NormalizeAltMeta(m) == tcell.ModAlt
}

// IsPlainPrintableRune reports whether ev is a printable rune with no modifiers (used to
// distinguish plain Space/letter presses, e.g. a checkbox space-toggle, from Alt+space or
// Ctrl+space chords, which never reach this check).
func IsPlainPrintableRune(event *tcell.EventKey) bool {
	return event.Key() == tcell.KeyRune && event.Modifiers() == tcell.ModNone && unicode.IsPrint(tcellshim.EventRune(event))
}

// RemapViMotionKey substitutes h/j/k/l plain-rune events for the equivalent arrow-key event
// (Left/Down/Up/Right), so vi-motion mode's hjkl navigation flows through each view's existing,
// unmodified arrow-key handling rather than a hand-written per-view action mapping. Any other
// event (including h/j/k/l with a modifier) passes through unchanged.
func RemapViMotionKey(event *tcell.EventKey) *tcell.EventKey {
	if event.Key() != tcell.KeyRune || event.Modifiers() != tcell.ModNone {
		return event
	}
	var target tcell.Key
	switch tcellshim.EventRune(event) {
	case 'h':
		target = tcell.KeyLeft
	case 'j':
		target = tcell.KeyDown
	case 'k':
		target = tcell.KeyUp
	case 'l':
		target = tcell.KeyRight
	default:
		return event
	}
	return tcell.NewEventKey(target, "", event.Modifiers())
}

// EventChord returns a normalized chord representation of ev for reverse-map keys.
func EventChord(ev *tcell.EventKey) Chord {
	if ev == nil {
		return Chord{}
	}
	mod := NormalizeAltMeta(ev.Modifiers())
	key := ev.Key()
	if key == tcell.KeyRune {
		r := tcellshim.EventRune(ev)
		// Kitty CSI-u reports Alt+Shift+n as 'n' + Shift, so fold Shift into the uppercase rune
		// like ParseKey does. Ctrl chords keep Shift.
		if mod&tcell.ModShift != 0 && mod&tcell.ModCtrl == 0 && unicode.IsLower(r) {
			r = unicode.ToUpper(r)
			mod &^= tcell.ModShift
		}
		return Chord{Key: tcell.KeyRune, Rune: r, Mod: mod}
	}
	return Chord{Key: key, Mod: mod}
}

// CanonicalChord collapses the shapes a terminal delivers one chord in, so parsed bindings match
// live events. The canonical forms are what tcell's legacy keyboard mode produces:
//
//   - Ctrl+letter is KeyCtrlA..KeyCtrlZ with ModCtrl cleared (the key type carries Ctrl). A
//     terminal that reports it as rune 'd' plus ModCtrl (CSI-u, ESC+C0 under Alt) is folded into it.
//   - Ctrl+Space (byte NUL, CSI-u) is KeyRune ' ' with ModCtrl kept, like every other Ctrl+rune
//     chord (Ctrl+1, Ctrl+[). Alt+Ctrl+Space arrives from ESC NUL as Alt+Ctrl+'`' and is folded in.
//   - Enter, Tab, Backspace and Esc are their own keys, never Ctrl+M/I/H/[.
func CanonicalChord(ch Chord) Chord {
	if ch.Key >= tcell.KeyCtrlA && ch.Key <= tcell.KeyCtrlZ {
		return Chord{Key: ch.Key, Mod: ch.Mod &^ tcell.ModCtrl}
	}
	if ch.Key != tcell.KeyRune || ch.Mod&tcell.ModCtrl == 0 {
		return ch
	}
	// tcell's legacy ESC+C0 path adds 0x60 to the control byte, so Alt+Ctrl+Space (ESC NUL, as
	// tmux 3.4 always delivers it) arrives as Alt+Ctrl+'`'.
	if ch.Rune == '`' {
		return Chord{Key: tcell.KeyRune, Rune: ' ', Mod: ch.Mod}
	}
	if lr := unicode.ToLower(ch.Rune); lr >= 'a' && lr <= 'z' {
		return Chord{Key: tcell.KeyCtrlA + tcell.Key(lr-'a'), Mod: ch.Mod &^ tcell.ModCtrl}
	}
	return ch
}
