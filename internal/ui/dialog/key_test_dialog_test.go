package dialog

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// keyTestGoldenState builds a dialog state. variant: "idle" (just opened), "start" (first probe
// asked), "retry" (third asked again after a wrong key), "mixed" (probing, fourth asked after a
// pass, a failure and a skip), "allok" and "failed" (summary, every kind of outcome), "explain" (a few keys explained), "explainhint" (the same after a
// first Esc). focus: test, close.
func keyTestGoldenState(variant, focus string) KeyTestDialogState {
	st := NewKeyTestDialogState()
	if variant != "idle" {
		st.StartProbing()
	}
	record := func(rs ...KeyTestResult) {
		for _, r := range rs {
			st.Record(r)
		}
	}
	pass := KeyTestResult{Status: KeyTestPassed}
	fail := func(got string) KeyTestResult { return KeyTestResult{Status: KeyTestFailed, Received: got} }
	skip := KeyTestResult{Status: KeyTestSkipped}
	switch variant {
	case "mixed":
		record(pass, fail("Enter"), skip)
	case "retry":
		record(pass, pass)
		st.Fail("Enter")
	case "allok":
		record(pass, pass, pass, pass, pass, pass)
	case "failed":
		record(fail("Enter"), fail("1"), pass, skip, fail("F15"), skip)
	case "explain", "explainhint":
		st.StartExplaining()
		now := time.Now()
		st.RecordExplained(tcell.NewEventKey(tcell.KeyRune, "a", tcell.ModAlt), now)
		st.RecordExplained(tcell.NewEventKey(tcell.KeyF3, "", tcell.ModShift), now)
		st.RecordExplained(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone), now)
		if variant == "explainhint" {
			st.RecordExplained(tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone), now)
		}
	}
	if focus == "close" {
		st.Focus = KeyTestClose
	}
	return st
}

func TestKeyTestDialogGoldenRender(t *testing.T) {
	var cases []simpleGolden
	add := func(w, h int, variant, focus string) {
		st := keyTestGoldenState(variant, focus)
		cases = append(cases, simpleGolden{fmt.Sprintf("%dx%d_%s_focus-%s", w, h, variant, focus), w, h, func(s tcell.Screen, l Layout) {
			DrawKeyTestDialog(s, l, st, asciiDialogStyles(), "")
		}})
	}
	add(80, 24, "idle", "test")
	add(80, 24, "start", "test")
	add(80, 24, "mixed", "test")
	add(80, 24, "retry", "test")
	add(80, 24, "allok", "close")
	add(80, 24, "failed", "test")
	add(80, 24, "failed", "close")
	add(80, 24, "explain", "test")
	add(80, 24, "explainhint", "test")
	add(80, 18, "failed", "test")
	add(60, 24, "failed", "test")  // width = W-4, hints clipped
	add(80, 14, "failed", "test")  // short screen
	add(80, 13, "mixed", "test")   // probing keeps the asked row in view
	add(80, 13, "explain", "test") // Explain keeps the newest key in view
	add(100, 40, "failed", "test") // large screen
	runSimpleGoldens(t, "key_test", cases)
}

func TestKeyTestRecordAdvancesAndEnds(t *testing.T) {
	st := NewKeyTestDialogState()
	st.StartProbing()
	n := len(keymap.TerminalProbes)
	for i := 0; i < n; i++ {
		if st.Phase != KeyTestProbing || st.Index != i {
			t.Fatalf("before record %d: phase %v index %d", i, st.Phase, st.Index)
		}
		st.Record(KeyTestResult{Status: KeyTestPassed})
	}
	if st.Phase != KeyTestSummary || !st.AllPassed() || st.Passed() != n {
		t.Fatalf("after %d probes: phase %v passed %d", n, st.Phase, st.Passed())
	}
	st.Record(KeyTestResult{Status: KeyTestFailed}) // ignored in the summary
	if !st.AllPassed() {
		t.Fatal("a record in the summary changed a result")
	}
}

func TestKeyTestFailGivesOneRetry(t *testing.T) {
	st := NewKeyTestDialogState()
	st.StartProbing()
	st.Fail("Enter")
	if st.Index != 0 || st.Retry != "Enter" || st.Results[0].Status != KeyTestPending {
		t.Fatalf("after first wrong key: index %d retry %q result %+v", st.Index, st.Retry, st.Results[0])
	}
	st.Fail("F10")
	if st.Index != 1 || st.Retry != "" || st.Results[0] != (KeyTestResult{Status: KeyTestFailed, Received: "F10"}) {
		t.Fatalf("after second wrong key: index %d retry %q result %+v", st.Index, st.Retry, st.Results[0])
	}
	st.Fail("x")
	st.Record(KeyTestResult{Status: KeyTestPassed})
	if st.Index != 2 || st.Retry != "" || st.Results[1].Status != KeyTestPassed {
		t.Fatalf("wrong then pass: index %d retry %q result %+v", st.Index, st.Retry, st.Results[1])
	}
}

func TestKeyTestSummaryShowsHintOnFailedRowsOnly(t *testing.T) {
	st := keyTestGoldenState("failed", "test")
	spec, ok := KeyTestDialogView(st, Layout{Width: 100, Height: 40}, asciiDialogStyles())
	if !ok {
		t.Fatal("does not fit")
	}
	list, _ := spec.Item(keyTestList)
	if len(list.Rows) != len(keymap.TerminalProbes) {
		t.Fatalf("list has %d rows, want one per probe", len(list.Rows))
	}
	for i, p := range keymap.TerminalProbes {
		failed := st.Results[i].Status == KeyTestFailed
		if got := strings.Contains(list.Rows[i].Text, ": "+p.Hint); got != failed {
			t.Errorf("probe %s (failed=%v): hint shown = %v in %q", p.Key, failed, got, list.Rows[i].Text)
		}
	}
}

// TestKeyTestDialogKeepsSizeWhenDone pins that the dialog does not resize between its phases,
// whatever the outcome.
func TestKeyTestDialogKeepsSizeWhenDone(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {80, 40}, {80, 14}, {60, 24}} {
		l := Layout{Width: size[0], Height: size[1]}
		want := keyTestRect(t, keyTestGoldenState("idle", "test"), l)
		for _, variant := range []string{"start", "mixed", "allok", "failed", "explain", "explainhint"} {
			if got := keyTestRect(t, keyTestGoldenState(variant, "test"), l); got != want {
				t.Errorf("%dx%d %s: rect %+v, idle rect %+v", size[0], size[1], variant, got, want)
			}
		}
	}
}

func keyTestRect(t *testing.T, st KeyTestDialogState, l Layout) dlg.Rect {
	t.Helper()
	spec, ok := KeyTestDialogView(st, l, asciiDialogStyles())
	if !ok {
		t.Fatalf("%dx%d: spec does not fit", l.Width, l.Height)
	}
	p, ok := dlg.Place(l.Width, l.Height, spec)
	if !ok {
		t.Fatalf("%dx%d: does not place", l.Width, l.Height)
	}
	return p.Rect
}

func TestKeyTestOpensIdleWithButtons(t *testing.T) {
	st := NewKeyTestDialogState()
	if st.Phase != KeyTestIdle || st.Capturing() || st.Passed() != 0 {
		t.Fatalf("new state: phase %v capturing %v", st.Phase, st.Capturing())
	}
	spec, ok := KeyTestDialogView(st, Layout{Width: 80, Height: 24}, asciiDialogStyles())
	if !ok {
		t.Fatal("does not fit")
	}
	var labels []string
	for _, b := range spec.Buttons {
		labels = append(labels, b.Label)
	}
	if strings.Join(labels, ",") != "Test,Explain,Close" {
		t.Fatalf("buttons = %v", labels)
	}
}

func explainKey(st *KeyTestDialogState, key tcell.Key, r rune, mod tcell.ModMask, at time.Time) bool {
	return st.RecordExplained(tcell.NewEventKey(key, string(r), mod), at)
}

func TestKeyTestExplainExit(t *testing.T) {
	t0 := time.Now()
	window := config.KeyTestExplainExitWindow
	esc := func(st *KeyTestDialogState, at time.Time) bool {
		return explainKey(st, tcell.KeyEsc, 0, tcell.ModNone, at)
	}
	q := func(st *KeyTestDialogState, at time.Time) bool {
		return explainKey(st, tcell.KeyRune, 'q', tcell.ModNone, at)
	}
	newState := func() *KeyTestDialogState {
		st := NewKeyTestDialogState()
		st.StartExplaining()
		return &st
	}
	for name, press := range map[string]func(*KeyTestDialogState, time.Time) bool{"Esc": esc, "q": q} {
		t.Run(name+" twice exits", func(t *testing.T) {
			st := newState()
			if press(st, t0) || st.ExitKey != name {
				t.Fatalf("first press: exitKey %q", st.ExitKey)
			}
			if !press(st, t0.Add(window-time.Millisecond)) || st.Phase != KeyTestIdle {
				t.Fatalf("second press inside the window did not exit: phase %v", st.Phase)
			}
		})
		t.Run(name+" after the window starts over", func(t *testing.T) {
			st := newState()
			press(st, t0)
			if press(st, t0.Add(window)) || st.Phase != KeyTestExplaining || st.ExitAt != t0.Add(window) {
				t.Fatal("a press after the window exited or did not become the first press")
			}
		})
		t.Run(name+" expires by itself", func(t *testing.T) {
			st := newState()
			press(st, t0)
			if st.ExpireExit(t0.Add(window-time.Millisecond)) || st.ExitKey == "" {
				t.Fatal("expired early")
			}
			if !st.ExpireExit(t0.Add(window)) || st.ExitKey != "" {
				t.Fatal("did not expire")
			}
		})
		t.Run("another key resets after "+name, func(t *testing.T) {
			st := newState()
			press(st, t0)
			explainKey(st, tcell.KeyRune, 'x', tcell.ModNone, t0.Add(time.Millisecond))
			if press(st, t0.Add(2*time.Millisecond)) || st.Phase != KeyTestExplaining {
				t.Fatal("Esc / q after another key exited")
			}
		})
	}
	st := newState()
	esc(st, t0)
	if q(st, t0.Add(time.Millisecond)) || st.ExitKey != "q" {
		t.Fatal("Esc then q must not exit")
	}
	st = newState()
	explainKey(st, tcell.KeyRune, 'q', tcell.ModCtrl, t0)
	if explainKey(st, tcell.KeyRune, 'q', tcell.ModCtrl, t0) || st.ExitKey != "" {
		t.Fatal("Ctrl+q counted as q")
	}
}

func TestKeyTestExplainReturnsToSummaryAndCapsHistory(t *testing.T) {
	st := keyTestGoldenState("allok", "close")
	st.StartExplaining()
	now := time.Now()
	for i := 0; i < keyTestExplainMax+10; i++ {
		explainKey(&st, tcell.KeyRune, 'a', tcell.ModNone, now)
	}
	if len(st.Explained) != keyTestExplainMax {
		t.Fatalf("history %d rows, want %d", len(st.Explained), keyTestExplainMax)
	}
	explainKey(&st, tcell.KeyEsc, 0, tcell.ModNone, now)
	explainKey(&st, tcell.KeyEsc, 0, tcell.ModNone, now)
	if st.Phase != KeyTestSummary || !st.AllPassed() {
		t.Fatalf("phase %v passed %d: Explain lost the results", st.Phase, st.Passed())
	}
}
