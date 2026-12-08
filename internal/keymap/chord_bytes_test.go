package keymap

import (
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

// chordForm is one byte sequence a terminal sends for a chord.
type chordForm struct{ kind, raw string }

const (
	esc = "\x1b"
	// keyProbeSentinel (F12) follows every sequence under test so the test knows when the screen has
	// posted all the events of the sequence before it.
	keyProbeSentinel = "\x1b[24~"
)

// altIntroducers are the runes tcell reads after ESC as the start of a control string or SS2/SS3
// (CSI, OSC, SOS, PM, APC, ST, SS2, SS3, DCS), so Alt plus one of them has no legacy ESC-prefix form
// (the app's altShiftTty recovers N, O and P; internal/app tests cover that).
const altIntroducers = `[]^_\XNOP`

var fKeyCSI = map[tcell.Key]int{
	tcell.KeyF5: 15, tcell.KeyF6: 17, tcell.KeyF7: 18, tcell.KeyF8: 19,
	tcell.KeyF9: 20, tcell.KeyF10: 21, tcell.KeyF11: 23, tcell.KeyF12: 24,
}

// chordForms lists what terminals send for ch (a ParseKey result): the legacy bytes where the chord
// has an unambiguous legacy encoding, then the extended-key forms (kitty CSI-u, xterm
// modifyOtherKeys, CSI 1;m modifier parameters) that terminals with extended keys send.
func chordForms(ch Chord) []chordForm {
	var out []chordForm
	add := func(kind, raw string) { out = append(out, chordForm{kind, raw}) }
	// mp is the xterm modifier parameter: 1 + shift + 2 alt + 4 ctrl.
	mp := func(mod tcell.ModMask) int {
		m := 1
		if mod&tcell.ModShift != 0 {
			m++
		}
		if mod&tcell.ModAlt != 0 {
			m += 2
		}
		if mod&tcell.ModCtrl != 0 {
			m += 4
		}
		return m
	}
	csiU := func(cp rune, mod tcell.ModMask) {
		add("csi-u", fmt.Sprintf("\x1b[%d;%du", cp, mp(mod)))
		add("modifyOtherKeys", fmt.Sprintf("\x1b[27;%d;%d~", mp(mod), cp))
	}
	mod := ch.Mod
	plain := mod == 0
	altOnly := mod == tcell.ModAlt

	switch k := ch.Key; {
	case k == tcell.KeyRune:
		r := ch.Rune
		cp := r
		if unicode.IsUpper(r) {
			// Shift is folded into an uppercase letter; CSI-u reports the lowercase code point plus Shift.
			cp = unicode.ToLower(r)
			mod |= tcell.ModShift
		}
		switch {
		case plain:
			add("legacy", string(r))
		case altOnly && !strings.ContainsRune(altIntroducers, r):
			add("legacy", esc+string(r))
		case r == ' ' && mod == tcell.ModCtrl:
			add("legacy NUL", "\x00")
		case r == ' ' && mod == tcell.ModCtrl|tcell.ModAlt:
			add("legacy ESC NUL", "\x1b\x00")
		}
		if !plain {
			csiU(cp, mod)
		}

	case k >= tcell.KeyCtrlA && k <= tcell.KeyCtrlZ:
		letter := rune('a' + k - tcell.KeyCtrlA)
		c0 := string(rune(k - tcell.KeyCtrlA + 1))
		ambiguous := letter == 'h' || letter == 'i' || letter == 'm' // Backspace, Tab, Enter bytes
		switch {
		case plain && !ambiguous:
			add("legacy", c0)
		case altOnly && letter != 'i': // ESC TAB is Backtab
			add("legacy", esc+c0)
		}
		csiU(letter, mod|tcell.ModCtrl)

	case k == tcell.KeyUp || k == tcell.KeyDown || k == tcell.KeyRight || k == tcell.KeyLeft || k == tcell.KeyHome || k == tcell.KeyEnd:
		final := map[tcell.Key]string{
			tcell.KeyUp: "A", tcell.KeyDown: "B", tcell.KeyRight: "C", tcell.KeyLeft: "D", tcell.KeyHome: "H", tcell.KeyEnd: "F",
		}[k]
		if plain {
			add("csi", "\x1b["+final)
			add("ss3", "\x1bO"+final)
		} else {
			add("csi", fmt.Sprintf("\x1b[1;%d%s", mp(mod), final))
		}

	case k == tcell.KeyPgUp || k == tcell.KeyPgDn || k == tcell.KeyInsert || k == tcell.KeyDelete:
		n := map[tcell.Key]int{tcell.KeyPgUp: 5, tcell.KeyPgDn: 6, tcell.KeyInsert: 2, tcell.KeyDelete: 3}[k]
		if plain {
			add("csi", fmt.Sprintf("\x1b[%d~", n))
		} else {
			add("csi", fmt.Sprintf("\x1b[%d;%d~", n, mp(mod)))
		}

	case k >= tcell.KeyF1 && k <= tcell.KeyF4:
		final := string(rune('P' + k - tcell.KeyF1))
		if plain {
			add("ss3", "\x1bO"+final)
		} else {
			add("csi", fmt.Sprintf("\x1b[1;%d%s", mp(mod), final))
		}

	case k >= tcell.KeyF5 && k <= tcell.KeyF12:
		if plain {
			add("csi", fmt.Sprintf("\x1b[%d~", fKeyCSI[k]))
		} else {
			add("csi", fmt.Sprintf("\x1b[%d;%d~", fKeyCSI[k], mp(mod)))
		}

	case k == tcell.KeyTab:
		if plain {
			add("legacy", "\t")
		} else {
			add("csi-u", fmt.Sprintf("\x1b[9;%du", mp(mod)))
		}
	case k == tcell.KeyBacktab:
		if plain {
			add("legacy", "\x1b[Z")
		}
		add("csi-u", fmt.Sprintf("\x1b[9;%du", mp(mod|tcell.ModShift)))
	case k == tcell.KeyEnter:
		if plain {
			add("legacy", "\r")
		} else {
			add("csi-u", fmt.Sprintf("\x1b[13;%du", mp(mod)))
		}
	case k == tcell.KeyEsc:
		if plain {
			add("legacy", esc)
		} else {
			add("csi-u", fmt.Sprintf("\x1b[27;%du", mp(mod)))
		}
	case k == tcell.KeyBackspace:
		switch {
		case plain:
			add("legacy DEL", "\x7f")
			add("legacy BS", "\x08")
		case altOnly:
			add("legacy", "\x1b\x7f")
		}
		if !plain {
			add("csi-u", fmt.Sprintf("\x1b[127;%du", mp(mod)))
		}
	}
	return out
}

// keyProbe feeds raw bytes to a real tcell screen over a mock terminal under the production keyboard protocol and
// returns the key events it posts for them.
type keyProbe struct {
	t     *testing.T
	mt    vt.MockTerm
	s     tcell.Screen
	cache map[string][]*tcell.EventKey
}

func newKeyProbe(t *testing.T) *keyProbe {
	t.Helper()
	mt := vt.NewMockTerm(vt.MockOptSize{X: 40, Y: 5})
	s, err := tcell.NewTerminfoScreenFromTty(mt, tcell.OptKeyboardProtocol(tcellshim.KeyboardProtocol), tcell.OptNegotiation(false))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { go s.Fini() }) // Fini sleeps 50 ms right after Init
	if got := s.KeyboardProtocol(); got != tcellshim.KeyboardProtocol {
		t.Fatalf("screen keyboard protocol %v, want %v", got, tcellshim.KeyboardProtocol)
	}
	return &keyProbe{t: t, mt: mt, s: s, cache: map[string][]*tcell.EventKey{}}
}

func (p *keyProbe) nextKey(wait time.Duration) *tcell.EventKey {
	timeout := time.After(wait)
	for {
		select {
		case ev := <-p.s.EventQ():
			if k, ok := ev.(*tcell.EventKey); ok {
				return k
			}
		case <-timeout:
			return nil
		}
	}
}

// events returns every key event the screen posts for raw (none when it swallows the bytes).
func (p *keyProbe) events(raw string) []*tcell.EventKey {
	if evs, ok := p.cache[raw]; ok {
		return evs
	}
	p.mt.SendRaw([]byte(raw))
	var out []*tcell.EventKey
	// The first event may wait for tcell's ESC timeout; a swallowed sequence posts nothing.
	first := p.nextKey(500 * time.Millisecond)
	if first != nil {
		out = append(out, first)
	}
	p.mt.SendRaw([]byte(keyProbeSentinel))
	for {
		k := p.nextKey(2 * time.Second)
		if k == nil {
			p.t.Fatalf("sentinel never arrived after %q", raw)
		}
		if k.Key() == tcell.KeyF12 && k.Modifiers() == tcell.ModNone {
			break
		}
		out = append(out, k)
	}
	p.cache[raw] = out
	return out
}

// TestDefaultBindingsResolveFromTerminalBytes is the byte-level proof that every default chord is
// reachable: for each default binding (global map and every overlay table) it sends the bytes a
// terminal sends for the chord through tcell's real input parser under the production keyboard
// protocol and checks that the table resolves the one resulting key event to the bound action.
func TestDefaultBindingsResolveFromTerminalBytes(t *testing.T) {
	type table struct {
		name string
		keys map[string][]string
	}
	tables := []table{{"main", DefaultActionKeys()}}
	for _, spec := range overlayRegistry {
		tables = append(tables, table{spec.TableName, spec.Defaults()})
	}
	probe := newKeyProbe(t)
	bindings, forms, extendedOnly := 0, 0, 0
	for _, tb := range tables {
		m, err := Build(tb.keys)
		if err != nil {
			t.Fatalf("[%s]: %v", tb.name, err)
		}
		actions := make([]string, 0, len(tb.keys))
		for a := range tb.keys {
			actions = append(actions, a)
		}
		sort.Strings(actions)
		for _, action := range actions {
			for _, key := range tb.keys[action] {
				ch, err := ParseKey(key)
				if err != nil {
					t.Fatalf("[%s] %s: %v", tb.name, key, err)
				}
				fs := chordForms(ch)
				if len(fs) == 0 {
					t.Errorf("[%s] %s (%s): no byte form known for chord %+v", tb.name, key, action, ch)
					continue
				}
				bindings++
				extended := true
				for _, f := range fs {
					extended = extended && (f.kind == "csi-u" || f.kind == "modifyOtherKeys")
				}
				if extended {
					extendedOnly++
					t.Logf("needs extended keys: [%s] %s (%s)", tb.name, key, action)
				}
				for _, f := range fs {
					forms++
					evs := probe.events(f.raw)
					if len(evs) != 1 {
						t.Errorf("[%s] %s (%s) %s %q: %d key events, want 1", tb.name, key, action, f.kind, f.raw, len(evs))
						continue
					}
					if got, ok := m.Lookup(evs[0]); !ok || got != action {
						t.Errorf("[%s] %s (%s) %s %q -> %s (%d, %q, mod %d): resolves to %q (%v)",
							tb.name, key, action, f.kind, f.raw, evs[0].Name(), evs[0].Key(), evs[0].Str(), evs[0].Modifiers(), got, ok)
					}
				}
			}
		}
	}
	t.Logf("%d bindings (%d need a terminal with extended keys), %d byte forms, %d distinct sequences through the real parser",
		bindings, extendedOnly, forms, len(probe.cache))
}
