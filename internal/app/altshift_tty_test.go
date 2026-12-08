package app

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

func TestRewriteAltShift(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"bare", "\x1bO", "\x1b[27;3;79~"},
		{"followed by non-SS3 key", "\x1bOz1", "\x1b[27;3;79~z1"},
		{"F10 final x is a real SS3 key", "\x1bOx", "\x1bOx"},
		{"arrow up (application mode)", "\x1bOA", "\x1bOA"},
		{"F1", "\x1bOP", "\x1bOP"},
		{"alt+o lowercase untouched", "\x1bo", "\x1bo"},
		{"csi untouched", "\x1b[27;5;79~", "\x1b[27;5;79~"},
		{"two in a row", "\x1bO\x1bO", "\x1b[27;3;79~\x1b[27;3;79~"},
		{"between keys", "a\x1bOb", "a\x1b[27;3;79~b"},
		{"arrow then alt+shift+o", "\x1bOA\x1bO", "\x1bOA\x1b[27;3;79~"},
		{"alt+shift+n", "\x1bN", "\x1b[27;3;78~"},
		{"alt+shift+n keeps next key", "\x1bNq", "\x1b[27;3;78~q"},
		{"alt+n lowercase untouched", "\x1bn", "\x1bn"},
		{"alt+shift+p", "\x1bP", "\x1b[27;3;80~"},
		{"alt+shift+p then another key", "\x1bP\x1bP", "\x1b[27;3;80~\x1b[27;3;80~"},
		{"xtversion DCS reply untouched", "\x1bP>|xterm(1)\x1b\\", "\x1bP>|xterm(1)\x1b\\"},
	}
	for _, c := range cases {
		if got := string(rewriteAltShift([]byte(c.in))); got != c.want {
			t.Errorf("%s: rewrite(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

// scriptedTty feeds scripted reads to altShiftTty.
type scriptedTty struct {
	tcell.Tty
	reads [][]byte
}

func (f *scriptedTty) Read(p []byte) (int, error) {
	r := f.reads[0]
	f.reads = f.reads[1:]
	return copy(p, r), nil
}

// A rewrite longer than the caller's buffer must come out across several Reads, in order, losing nothing.
func TestAltShiftTtyReadOverflow(t *testing.T) {
	tty := &altShiftTty{Tty: &scriptedTty{reads: [][]byte{[]byte("\x1bO")}}}
	var got []byte
	buf := make([]byte, 2) // 2 in, 9 out; read it back 2 bytes at a time
	for first := true; first || len(tty.pending) > 0; first = false {
		n, _ := tty.Read(buf)
		got = append(got, buf[:n]...)
	}
	if !bytes.Equal(got, altShiftOSeq) {
		t.Fatalf("reassembled %q, want %q", got, altShiftOSeq)
	}
}

// tcellKeyEvents sends raw to a real tcell screen over a mock terminal, optionally through altShiftTty
// (the production wrapper), and returns the key events the screen posts.
func tcellKeyEvents(t *testing.T, raw []byte, viaAltShift bool) []*tcell.EventKey {
	t.Helper()
	mt := vt.NewMockTerm(vt.MockOptSize{X: 40, Y: 5})
	var tty tcell.Tty = mt
	if viaAltShift {
		tty = &altShiftTty{Tty: mt}
	}
	s, err := tcell.NewTerminfoScreenFromTty(tty, tcell.OptKeyboardProtocol(tcellshim.KeyboardProtocol), tcell.OptNegotiation(false))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { go s.Fini() }) // Fini sleeps 50 ms right after Init
	mt.SendRaw(raw)
	// tcell's ESC timeout is 50 ms (defaultEscapeTimeout). Wait up to 1 s for a key, then drain until the
	// queue stays empty for 2x the timeout, so zero-event tripwires still outwait the timeout under -race.
	const escTimeout = 50 * time.Millisecond
	var out []*tcell.EventKey
	deadline := time.Now().Add(time.Second)
	quietSince := time.Now()
	for time.Now().Before(deadline) || len(out) > 0 {
		if tcellshim.Pending(s) {
			if k, ok := tcellshim.Poll(s).(*tcell.EventKey); ok {
				out = append(out, k)
			}
			quietSince = time.Now()
			continue
		}
		if len(out) > 0 && time.Since(quietSince) > 2*escTimeout {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	return out
}

// TestTcellStillDropsBareEscN is the ESC N twin of TestTcellStillDropsBareEscO: it fails once tcell posts
// Alt+N for ESC N itself (gdamore/tcell#1242), the cue to drop the ESC N rewrite from rewriteAltShift.
func TestTcellStillDropsBareEscN(t *testing.T) {
	for _, k := range tcellKeyEvents(t, []byte("\x1bN"), false) {
		if k.Key() == tcell.KeyRune && tcellshim.EventRune(k) == 'N' {
			t.Fatalf("tcell now decodes ESC N as %v itself (gdamore/tcell#1242 fixed?): drop the ESC N rewrite "+
				"in internal/app/altshift_tty.go and this test", k)
		}
	}
}

// TestTcellStillDropsBareEscO is a tripwire, not a regression test. It PASSES while tcell still has the
// bug the Alt+Shift+O workaround exists for, and FAILS once a tcell upgrade fixes it, which is the cue to
// delete the workaround. See commit c5170a25 "fix(input): deliver Alt+Shift+O outside tmux".
func TestTcellStillDropsBareEscO(t *testing.T) {
	if got := tcellKeyEvents(t, []byte("\x1bO"), false); len(got) != 0 {
		desc := make([]string, len(got))
		for i, k := range got {
			desc[i] = fmt.Sprintf("{key=%v rune=%q mod=%v}", k.Key(), tcellshim.EventRune(k), k.Modifiers())
		}
		t.Fatalf(`tcell now handles a bare ESC O itself (it posted %d key event(s): %s), so the Alt+Shift+O workaround is probably obsolete.

It was added in commit c5170a25 ("fix(input): deliver Alt+Shift+O outside tmux"): tcell used to enter its
SS3 state on ESC O, wait with no timeout and drop the key, so M-O ("Other copies") never fired outside tmux.

To retire it (git show c5170a25 lists the files):
  1. delete internal/app/altshift_tty.go, newscreen_unix.go, newscreen_other.go and this test file
  2. in internal/app/app.go use tcell.NewScreen() instead of newTerminalScreen()
  3. before deleting, run kb-compare.sh in WezTerm without tmux and confirm Alt+Shift+O reaches the app
     (F1, then F4, then Alt+Shift+O should list "Other copies"); this test checks the parser, not a terminal`,
			len(got), strings.Join(desc, ", "))
	}
}

// End to end: the bytes WezTerm sends for Alt+Shift+O, run through the rewrite and tcell's real input
// parser, resolve to the default "Other copies" binding. Without the rewrite tcell posts no event at all.
func TestAltShiftOReachesOtherCopiesBinding(t *testing.T) {
	assertRewriteReachesBinding(t, "\x1bO", 'O', "M-O")
}

// The bytes WezTerm sends for Alt+Shift+N resolve to the M-N binding; without the rewrite tcell drops them.
func TestAltShiftNReachesBinding(t *testing.T) {
	assertRewriteReachesBinding(t, "\x1bN", 'N', "M-N")
}

// The bytes terminals send for Alt+Shift+P resolve to the M-P binding; without the rewrite tcell reads ESC P
// as a DCS introducer and drops the key.
func TestAltShiftPReachesBinding(t *testing.T) {
	assertRewriteReachesBinding(t, "\x1bP", 'P', "M-P")
}

func assertRewriteReachesBinding(t *testing.T, raw string, r rune, key string) {
	t.Helper()
	got := tcellKeyEvents(t, []byte(raw), true)
	if len(got) != 1 || got[0].Key() != tcell.KeyRune || tcellshim.EventRune(got[0]) != r || got[0].Modifiers()&tcell.ModAlt == 0 {
		t.Fatalf("rewritten %q decoded to %v, want one Alt+%q key", raw, got, r)
	}

	want, err := keymap.ParseKey(key)
	if err != nil {
		t.Fatal(err)
	}
	if ch := keymap.CanonicalChord(keymap.EventChord(got[0])); ch != keymap.CanonicalChord(want) {
		t.Fatalf("event chord %+v does not match the %s binding %+v", ch, key, keymap.CanonicalChord(want))
	}
}
