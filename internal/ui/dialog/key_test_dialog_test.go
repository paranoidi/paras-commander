package dialog

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// keyTestGoldenState builds a dialog state. variant: "start" (first probe asked), "mixed"
// (probing, fourth asked after a pass, a failure and a skip), "allok" and "failed" (summary, every
// kind of outcome). focus: retest, close.
func keyTestGoldenState(variant, focus string) KeyTestDialogState {
	st := NewKeyTestDialogState()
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
	case "allok":
		record(pass, pass, pass, pass, pass)
	case "failed":
		record(fail("Enter"), fail("1"), pass, skip, fail("F15"))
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
	add(80, 24, "start", "retest")
	add(80, 24, "mixed", "retest")
	add(80, 24, "allok", "retest")
	add(80, 24, "failed", "retest")
	add(80, 24, "failed", "close")
	add(80, 18, "failed", "retest")
	add(60, 24, "failed", "retest")  // width = W-4, hints clipped
	add(80, 14, "failed", "retest")  // short screen
	add(80, 13, "mixed", "retest")   // probing keeps the asked row in view
	add(100, 40, "failed", "retest") // large screen
	runSimpleGoldens(t, "key_test", cases)
}

func TestKeyTestRecordAdvancesAndEnds(t *testing.T) {
	st := NewKeyTestDialogState()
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

func TestKeyTestSummaryShowsHintOnFailedRowsOnly(t *testing.T) {
	st := keyTestGoldenState("failed", "retest")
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

// TestKeyTestDialogKeepsSizeWhenDone pins that the dialog does not resize between the probing phase
// and the summary, whatever the outcome.
func TestKeyTestDialogKeepsSizeWhenDone(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {80, 40}, {80, 14}, {60, 24}} {
		l := Layout{Width: size[0], Height: size[1]}
		want := keyTestRect(t, keyTestGoldenState("start", "retest"), l)
		for _, variant := range []string{"mixed", "allok", "failed"} {
			if got := keyTestRect(t, keyTestGoldenState(variant, "retest"), l); got != want {
				t.Errorf("%dx%d %s: rect %+v, probing rect %+v", size[0], size[1], variant, got, want)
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
