package app

import (
	"bytes"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

const (
	modifyOtherKeysOn  = "\x1b[>4;2m"
	modifyOtherKeysOff = "\x1b[>4;0m"
)

// TestKeyboardProtocolSequences pins what tcell writes for the production keyboard protocol:
// modifyOtherKeys on at Init and Resume, off at Suspend and Fini, and nothing from the kitty
// protocol (the subshell hand-off relies on Suspend/Resume alone).
func TestKeyboardProtocolSequences(t *testing.T) {
	tty := &captureTty{MockTerm: vt.NewMockTerm(vt.MockOptSize{X: 40, Y: 5})}
	s, err := tcell.NewTerminfoScreenFromTty(tty, tcell.OptKeyboardProtocol(tcellshim.KeyboardProtocol), tcell.OptNegotiation(false))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	if got := s.KeyboardProtocol(); got != tcell.XTermKeyboard {
		t.Fatalf("KeyboardProtocol() = %v, want XTermKeyboard", got)
	}
	step := func(name string, run func(), want, forbid string) {
		t.Helper()
		tty.take()
		run()
		out := tty.take()
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("%s: output lacks %q", name, want)
		}
		if bytes.Contains(out, []byte(forbid)) {
			t.Errorf("%s: output contains %q", name, forbid)
		}
		if bytes.Contains(out, []byte("\x1b[>1u")) || bytes.Contains(out, []byte("\x1b[<u")) {
			t.Errorf("%s: output contains a kitty keyboard sequence: %q", name, out)
		}
	}
	step("Suspend", func() { _ = s.Suspend() }, modifyOtherKeysOff, modifyOtherKeysOn)
	step("Resume", func() { _ = s.Resume() }, modifyOtherKeysOn, modifyOtherKeysOff)
	step("Fini", func() {
		done := make(chan struct{})
		go func() { s.Fini(); close(done) }() // Fini sleeps 50 ms right after Init
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("Fini did not return")
		}
	}, modifyOtherKeysOff, modifyOtherKeysOn)
}

// TestKeyboardProtocolInitSequence checks the enable sequence at Init.
func TestKeyboardProtocolInitSequence(t *testing.T) {
	tty := &captureTty{MockTerm: vt.NewMockTerm(vt.MockOptSize{X: 40, Y: 5})}
	s, err := tcell.NewTerminfoScreenFromTty(tty, tcell.OptKeyboardProtocol(tcellshim.KeyboardProtocol), tcell.OptNegotiation(false))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { go s.Fini() })
	if out := tty.take(); !bytes.Contains(out, []byte(modifyOtherKeysOn)) {
		t.Fatalf("Init output lacks %q: %q", modifyOtherKeysOn, out)
	}
}
