package keymap

import (
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

func TestCtrlQTerminalEncodings(t *testing.T) {
	m, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		ev   *tcell.EventKey
	}{
		{"KeyCtrlQ", tcell.NewEventKey(tcell.KeyCtrlQ, "", tcell.ModNone)},
		{"KeyCtrlQ modctrl", tcell.NewEventKey(tcell.KeyCtrlQ, "", tcell.ModCtrl)},
		{"Rune0x11 no mod", tcell.NewEventKey(tcell.KeyRune, string(rune(0x11)), tcell.ModNone)},
		{"Rune q modctrl", tcell.NewEventKey(tcell.KeyRune, "q", tcell.ModCtrl)},
	}
	for _, c := range cases {
		ev := c.ev
		ch := CanonicalChord(EventChord(ev))
		id, ok := m.Lookup(ev)
		t.Logf("%s key=%d rune=%q mod=%v chord=%+v -> %q %v", c.name, ev.Key(), tcellshim.EventRune(ev), ev.Modifiers(), ch, id, ok)
		if !ok || id != ActionJobsAnswerBlocker {
			t.Errorf("%s = %q %v, want jobs.answer-blocker", c.name, id, ok)
		}
	}
	ch, err := ParseKey("C-q")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("ParseKey C-q = %+v", ch)
}
