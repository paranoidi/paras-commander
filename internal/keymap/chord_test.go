package keymap

import (
	"testing"

	"github.com/gdamore/tcell/v3"
)

func TestRemapViMotionKey(t *testing.T) {
	cases := []struct {
		rune rune
		want tcell.Key
	}{
		{'h', tcell.KeyLeft},
		{'j', tcell.KeyDown},
		{'k', tcell.KeyUp},
		{'l', tcell.KeyRight},
	}
	for _, tc := range cases {
		in := tcell.NewEventKey(tcell.KeyRune, string(tc.rune), tcell.ModNone)
		out := RemapViMotionKey(in)
		if out.Key() != tc.want {
			t.Fatalf("remap %q = %v, want %v", tc.rune, out.Key(), tc.want)
		}
	}
}

func TestRemapViMotionKeyPassesThroughOtherRunes(t *testing.T) {
	in := tcell.NewEventKey(tcell.KeyRune, "m", tcell.ModNone)
	if out := RemapViMotionKey(in); out != in {
		t.Fatalf("non-hjkl rune should pass through unchanged, got %v", out)
	}
}

func TestRemapViMotionKeyIgnoresModifiedHJKL(t *testing.T) {
	// A modified h/j/k/l (e.g. Alt+h) is not a plain vi-motion press; it must pass through
	// unchanged so any chord bound to it keeps working.
	in := tcell.NewEventKey(tcell.KeyRune, "h", tcell.ModAlt)
	if out := RemapViMotionKey(in); out != in {
		t.Fatalf("Alt+h should pass through unchanged, got %v", out)
	}
}

func TestRemapViMotionKeyPassesThroughNonRuneKeys(t *testing.T) {
	in := tcell.NewEventKey(tcell.KeyUp, "", tcell.ModNone)
	if out := RemapViMotionKey(in); out != in {
		t.Fatalf("non-rune key should pass through unchanged, got %v", out)
	}
}

// Kitty CSI-u delivers Alt+Shift+n as 'n' with Shift; it must hit M-N, not M-n.
func TestLookupFoldsShiftIntoUppercaseRune(t *testing.T) {
	b, err := DefaultBundle()
	if err != nil {
		t.Fatal(err)
	}
	ev := tcell.NewEventKey(tcell.KeyRune, "n", tcell.ModAlt|tcell.ModShift)
	if id, ok := b.Global.Lookup(ev); !ok || id != ActionFileIndexCopiesInTabs {
		t.Fatalf("Alt+Shift+n = %q, %v; want %s", id, ok, ActionFileIndexCopiesInTabs)
	}
	plain := tcell.NewEventKey(tcell.KeyRune, "n", tcell.ModAlt)
	if id, _ := b.Global.Lookup(plain); id != ActionPanelPinDialog {
		t.Fatalf("Alt+n = %q; want %s", id, ActionPanelPinDialog)
	}
	if c := EventChord(tcell.NewEventKey(tcell.KeyRune, "x", tcell.ModCtrl|tcell.ModShift)); c.Mod&tcell.ModShift == 0 || c.Rune != 'x' {
		t.Fatalf("Ctrl+Shift chord changed: %+v", c)
	}
}
