package ui

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/oplog"
	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/search"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
)

func screenRowText(screen tcell.Screen, rect Rect, y int) string {
	var b strings.Builder
	for x := rect.X; x < rect.X+rect.Width; x++ {
		ch, _, _ := screen.Get(x, y)
		if ch == "" {
			ch = " "
		}
		b.WriteString(ch)
	}
	return b.String()
}

func newOpsScreen(t *testing.T) tcell.Screen {
	t.Helper()
	screen := tcelltest.NewScreen(t, 70, 10)
	return screen
}

func TestDrawJobsOperationsPanelRowsAndFilterLabel(t *testing.T) {
	screen := newOpsScreen(t)
	rect := Rect{X: 0, Y: 0, Width: 70, Height: 8}
	win := JobsOpsWindow{JobID: "copy-1", Total: 3, Rows: []JobOperationRow{
		{Op: JobOperation{Result: oplog.Failed, Label: "quarry/third.txt", Reason: "permission denied"}, Ranges: []search.Range{{Start: 0, End: 6}}},
		{Op: JobOperation{Result: oplog.Skipped, Label: "quarry/second.txt", Reason: "exists"}},
		{Op: JobOperation{Result: oplog.Done, Label: "quarry/first.txt"}},
	}}
	st := JobsViewState{OpsResultHidden: dialog.JobResultSuccess}
	st.OpsFilter.Query = "quarry"
	drawJobsOperationsPanel(screen, rect, st, win, "", theme.Default(), false, true, false, false)

	if top := screenRowText(screen, rect, rect.Y); !strings.HasPrefix(top, "┌─> quarry ") || strings.Contains(top, "Operations") {
		t.Fatalf("top border = %q, want the query at the top left in place of the title", top)
	}
	for i, want := range []string{"quarry/third.txt: permission denied", "quarry/second.txt: exists", "quarry/first.txt"} {
		if row := screenRowText(screen, rect, rect.Y+1+i); !strings.Contains(row, want) {
			t.Fatalf("row %d = %q, want %q", i, row, want)
		}
	}
	if bottom := screenRowText(screen, rect, rect.Y+rect.Height-1); !strings.Contains(bottom, "─ Failed + Skipped ─") {
		t.Fatalf("bottom border = %q, want the active filters", bottom)
	}
}

func TestDrawJobsOperationsPanelPendingAndScanning(t *testing.T) {
	screen := newOpsScreen(t)
	rect := Rect{X: 0, Y: 0, Width: 70, Height: 8}
	win := JobsOpsWindow{JobID: "copy-1", Total: 2, Scanning: true, Rows: []JobOperationRow{{Pending: true}, {Pending: true}}}
	var st JobsViewState
	st.OpsFilter.Query = "lantern"
	drawJobsOperationsPanel(screen, rect, st, win, "", theme.Default(), false, true, false, false)
	if row := screenRowText(screen, rect, rect.Y+1); !strings.Contains(row, "…") {
		t.Fatalf("pending row = %q, want a placeholder", row)
	}
	if bottom := screenRowText(screen, rect, rect.Y+rect.Height-1); !strings.Contains(bottom, "─ filtering… ─") {
		t.Fatalf("bottom border = %q, want the scanning note", bottom)
	}
	if top := screenRowText(screen, rect, rect.Y); !strings.HasPrefix(top, "┌─> lantern ") {
		t.Fatalf("top border = %q, want the query", top)
	}
}

func TestDrawJobsOperationsPanelQueryNoMatchAndCaret(t *testing.T) {
	screen := newOpsScreen(t)
	rect := Rect{X: 0, Y: 0, Width: 70, Height: 8}
	var st JobsViewState
	st.OpsFilter.Query, st.OpsFilter.Cursor, st.OpsFilter.Editing = "fern", 4, true
	styles := theme.Default()
	drawJobsOperationsPanel(screen, rect, st, JobsOpsWindow{JobID: "copy-1"}, "", styles, false, true, false, false)
	if _, style, _ := screen.Get(rect.X+2, rect.Y); style != styles.FuzzyInputNomatch {
		t.Fatal("a query matching nothing must use the no-match style")
	}
	if _, style, _ := screen.Get(rect.X+2+len("> fern"), rect.Y); style != styles.FuzzyInputNomatch.Reverse(true) {
		t.Fatal("editing query in the focused pane must show a caret after the text")
	}
}

func TestFitJobOperationKeepsLabelAndReason(t *testing.T) {
	op := JobOperation{Result: oplog.Failed, Label: "harbor/locked.dat", Reason: "open /srv/harbor/locked.dat: permission denied"}
	text, labelEnd, whole := fitJobOperation(op, 200)
	if text != op.Text() || labelEnd != len(op.Label) || !whole {
		t.Fatalf("wide: %q %d %v", text, labelEnd, whole)
	}
	text, labelEnd, _ = fitJobOperation(op, 40)
	if n := len([]rune(text)); n > 40 {
		t.Fatalf("narrow text %q is %d runes, want <= 40", text, n)
	}
	label := string([]rune(text)[:labelEnd])
	if !strings.HasSuffix(label, "locked.dat") || !strings.HasPrefix(string([]rune(text)[labelEnd:]), ": open") {
		t.Fatalf("narrow text %q: want the basename kept, then the reason start", text)
	}
}

func TestJobFilesLineColorsFailedAndSkipped(t *testing.T) {
	j := JobEntry{ID: "copy-1", OpsStats: oplog.Stats{Done: 1234, Failed: 2, Skipped: 5}}
	var text strings.Builder
	for _, p := range jobFilesLineParts(j) {
		text.WriteString(p.Text)
	}
	if got, want := text.String(), "Files:       1234 done, 2 failed, 5 skipped"; got != want {
		t.Fatalf("line = %q, want %q", got, want)
	}
	styles := theme.Default()
	body := tcell.StyleDefault
	spans := jobFilesLineSpans(j, styles, body)
	if len(spans) != 2 {
		t.Fatalf("spans = %+v, want failed and skipped", spans)
	}
	line := []rune(text.String())
	if s := string(line[spans[0].Start:spans[0].End]); s != "2 failed" || spans[0].Style != styles.JobsOperationOn(theme.JobsOperationFailed, body) {
		t.Fatalf("failed span = %q", s)
	}
	if s := string(line[spans[1].Start:spans[1].End]); s != "5 skipped" || spans[1].Style != styles.JobsOperationOn(theme.JobsOperationSkipped, body) {
		t.Fatalf("skipped span = %q", s)
	}
	if parts := jobFilesLineParts(JobEntry{ID: "copy-2"}); parts != nil {
		t.Fatalf("empty log parts = %+v, want no line", parts)
	}
	dropped := jobFilesLineParts(JobEntry{OpsStats: oplog.Stats{Done: 10, Dropped: 4}})
	if last := dropped[len(dropped)-1].Text; last != " (log incomplete, 4 dropped)" {
		t.Fatalf("dropped note = %q", last)
	}
}

func TestJobFilesLineShowsCanceledItems(t *testing.T) {
	styles := theme.Default()
	body := tcell.StyleDefault
	for _, tc := range []struct {
		name string
		j    JobEntry
		want string
	}{
		{"copy counted", JobEntry{Type: "copy", Status: "canceled", TotalFiles: 40, TotalDirs: 6, ProcessedItems: 13, TotalsComplete: true, OpsStats: oplog.Stats{Done: 12, Failed: 1}}, "Files:       12 done, 1 failed, 21 canceled"},
		{"copy still scanning", JobEntry{Type: "copy", Status: "canceled", TotalFiles: 40, OpsStats: oplog.Stats{Done: 12}}, "Files:       12 done, canceled: incomplete scan"},
		{"delete before any row", JobEntry{Type: "delete", Status: "canceled", TotalFiles: 3}, "Files:       0 done, 3 canceled"},
		{"move", JobEntry{Type: "move", Status: "canceled", TotalFiles: 40, TotalsComplete: true, OpsStats: oplog.Stats{Done: 2}}, "Files:       2 done, canceled: incomplete scan"},
		{"flatten", JobEntry{Type: "flatten", Status: "canceled", TotalFiles: 40, TotalsComplete: true}, "Files:       0 done, canceled: unsupported"},
		{"completed", JobEntry{Type: "copy", Status: "completed", TotalFiles: 40, TotalsComplete: true, OpsStats: oplog.Stats{Done: 12}}, "Files:       12 done"},
	} {
		var text strings.Builder
		for _, p := range jobFilesLineParts(tc.j) {
			text.WriteString(p.Text)
		}
		if got := text.String(); got != tc.want {
			t.Fatalf("%s: line = %q, want %q", tc.name, got, tc.want)
		}
		if tc.j.Status != "canceled" {
			continue
		}
		spans := jobFilesLineSpans(tc.j, styles, body)
		last := spans[len(spans)-1]
		line := []rune(text.String())
		if s := string(line[last.Start:last.End]); !strings.Contains(s, "canceled") || last.Style != styles.JobsOperationOn(theme.JobsOperationSkipped, body) {
			t.Fatalf("%s: canceled span = %q, want it in the skipped (yellow) style", tc.name, s)
		}
	}
}

func TestDrawJobsOperationsPanelSourceDeletedIcon(t *testing.T) {
	screen := newOpsScreen(t)
	rect := Rect{X: 0, Y: 0, Width: 70, Height: 8}
	win := JobsOpsWindow{JobID: "move-1", Total: 2, Rows: []JobOperationRow{
		{Op: JobOperation{Result: oplog.Skipped, Label: "harbor/lantern.txt", Reason: ops.ReasonSourceDeleted, SourceDeleted: true}},
		{Op: JobOperation{Result: oplog.Skipped, Label: "harbor/meadow.txt", Reason: ops.ReasonSourceDeleted}}, // the reason text alone is not the outcome
	}}
	th := theme.Default()
	th.UseNerdfontIcons = true
	drawJobsOperationsPanel(screen, rect, JobsViewState{}, win, "", th, false, true, false, false)

	for i, want := range []string{th.IconJobsOperation(theme.JobsOperationSourceDeleted), th.IconJobsOperation(theme.JobsOperationSkipped)} {
		if row := screenRowText(screen, rect, rect.Y+1+i); !strings.Contains(row, want) {
			t.Fatalf("row %d = %q, want icon %q", i, row, want)
		}
	}
	if th.IconJobsOperation(theme.JobsOperationSourceDeleted) != "" {
		t.Fatalf("source deleted icon = %q", th.IconJobsOperation(theme.JobsOperationSourceDeleted))
	}
}

// TestDrawJobsOperationsPanelActiveRow: the item being worked on is the newest row, drawn with
// the job icon above the records, and it scrolls away with them.
func TestDrawJobsOperationsPanelActiveRow(t *testing.T) {
	screen := newOpsScreen(t)
	rect := Rect{X: 0, Y: 0, Width: 70, Height: 8}
	win := JobsOpsWindow{JobID: "copy-1", Total: 1, Active: []string{"harbor/willow.bin"}, Rows: []JobOperationRow{
		{Op: JobOperation{Result: oplog.Done, Label: "harbor/lantern.txt"}},
	}}
	th := theme.Default()
	drawJobsOperationsPanel(screen, rect, JobsViewState{}, win, "", th, false, true, false, false)

	if row := screenRowText(screen, rect, rect.Y+1); !strings.Contains(row, th.IconJobsList("running")+"  harbor/willow.bin") {
		t.Fatalf("top row = %q, want the job icon and the active item", row)
	}
	if row := screenRowText(screen, rect, rect.Y+2); !strings.Contains(row, "harbor/lantern.txt") {
		t.Fatalf("second row = %q, want the newest record", row)
	}
	if got := win.DisplayTotal(); got != 2 {
		t.Fatalf("DisplayTotal = %d, want 2", got)
	}
	if off, n := win.RecordSpan(0, 6); off != 0 || n != 5 {
		t.Fatalf("RecordSpan(0, 6) = %d, %d, want 0, 5", off, n)
	}
	if off, n := win.RecordSpan(3, 6); off != 2 || n != 6 {
		t.Fatalf("RecordSpan(3, 6) = %d, %d, want 2, 6", off, n)
	}

	// Several items at once, scrolled past the newest of them.
	win.Active = []string{"harbor/clover.bin", "harbor/sorrel.bin", "harbor/willow.bin"}
	win.Scroll = 1
	rect.Height = 5 // 3 content rows
	if off, n := win.RecordSpan(1, 3); off != 0 || n != 1 {
		t.Fatalf("RecordSpan(1, 3) = %d, %d, want 0, 1", off, n)
	}
	drawJobsOperationsPanel(screen, rect, JobsViewState{}, win, "", th, false, true, false, false)
	for i, want := range []string{"harbor/sorrel.bin", "harbor/willow.bin", "harbor/lantern.txt"} {
		if row := screenRowText(screen, rect, rect.Y+1+i); !strings.Contains(row, want) {
			t.Fatalf("scrolled row %d = %q, want %q", i, row, want)
		}
	}
}

// opsWindowOf builds a window of n done records named by words, newest first, from record row
// offset on, with total records in the view.
func opsWindowOf(active string, total, offset int, words ...string) JobsOpsWindow {
	win := JobsOpsWindow{JobID: "copy-1", Total: total, Offset: offset, Active: []string{active}}
	for _, w := range words {
		win.Rows = append(win.Rows, JobOperationRow{Op: JobOperation{Result: oplog.Done, Label: "orchard/" + w + ".txt"}})
	}
	return win
}

// TestDrawJobsOperationsPanelScrolledHidesActive: scrolled away from the newest row, the active
// item is out of view instead of pinned on top.
func TestDrawJobsOperationsPanelScrolledHidesActive(t *testing.T) {
	screen := newOpsScreen(t)
	rect := Rect{X: 0, Y: 0, Width: 70, Height: 5} // 3 content rows
	win := opsWindowOf("orchard/kettle.bin", 5, 1, "pebble", "thistle", "marble")
	win.Scroll = 2
	drawJobsOperationsPanel(screen, rect, JobsViewState{}, win, "", theme.Default(), false, true, false, false)
	for i, want := range []string{"orchard/pebble.txt", "orchard/thistle.txt", "orchard/marble.txt"} {
		if row := screenRowText(screen, rect, rect.Y+1+i); !strings.Contains(row, want) {
			t.Fatalf("row %d = %q, want %q", i, row, want)
		}
	}
}

// TestDrawJobsOperationsPanelNewestLast: rows run oldest first with the active item last, and a
// short list stays at the top.
func TestDrawJobsOperationsPanelNewestLast(t *testing.T) {
	screen := newOpsScreen(t)
	rect := Rect{X: 0, Y: 0, Width: 70, Height: 8} // 6 content rows
	th := theme.Default()
	win := opsWindowOf("orchard/kettle.bin", 2, 0, "pebble", "thistle")
	drawJobsOperationsPanel(screen, rect, JobsViewState{}, win, "", th, false, true, false, true)
	for i, want := range []string{"orchard/thistle.txt", "orchard/pebble.txt", th.IconJobsList("running") + "  orchard/kettle.bin"} {
		if row := screenRowText(screen, rect, rect.Y+1+i); !strings.Contains(row, want) {
			t.Fatalf("row %d = %q, want %q", i, row, want)
		}
	}
	if row := screenRowText(screen, rect, rect.Y+4); strings.TrimSpace(strings.Trim(row, "│")) != "" {
		t.Fatalf("row 3 = %q, want empty below the newest row", row)
	}
}

// TestDrawJobsOperationsPanelNewestLastWrapKeepsNewestWhole: in a full wrapped pane the newest
// row is whole on the last lines and the oldest row is cut at the top.
func TestDrawJobsOperationsPanelNewestLastWrapKeepsNewestWhole(t *testing.T) {
	screen := newOpsScreen(t)
	rect := Rect{X: 0, Y: 0, Width: 20, Height: 5} // 3 content rows, 14 text columns
	win := JobsOpsWindow{JobID: "copy-1", Total: 2, Rows: []JobOperationRow{
		{Op: JobOperation{Result: oplog.Failed, Label: "meadow/a.txt", Reason: "denied"}},
		{Op: JobOperation{Result: oplog.Failed, Label: "meadow/b.txt", Reason: "denied"}},
	}}
	drawJobsOperationsPanel(screen, rect, JobsViewState{}, win, "", theme.Default(), false, true, true, true)
	if row := screenRowText(screen, rect, rect.Y+2); !strings.Contains(row, "meadow/a.txt") {
		t.Fatalf("row 1 = %q, want the newest row's first line", row)
	}
	if row := screenRowText(screen, rect, rect.Y+3); !strings.Contains(row, "denied") {
		t.Fatalf("row 2 = %q, want the newest row's reason", row)
	}
}
