package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/paranoidi/paras-commander/internal/jobs"
)

func TestPanelZoomSplitsColumnsOnlyInBrowser(t *testing.T) {
	if !PanelZoomSplitsColumns(ViewBrowser, true) {
		t.Fatal("browser + zoom: want split columns")
	}
	if PanelZoomSplitsColumns(ViewBrowser, false) {
		t.Fatal("browser + zoom off: no split")
	}
	for _, vm := range []ViewMode{ViewJobs, ViewCommands, ViewMessages, ViewFilePreview} {
		if PanelZoomSplitsColumns(vm, true) {
			t.Fatalf("%v + zoom: auxiliary views must not use zoomed split", vm)
		}
	}
}

func TestJobPercentDoneCompletedReportsFull(t *testing.T) {
	p := jobPercentDone(JobEntry{Status: "completed", DoneFiles: 99, TotalFiles: 100})
	if p != 100 {
		t.Fatalf("completed job with stale DoneFiles: got %v, want 100", p)
	}
}

func TestJobPercentDoneRunningUsesByteRatioWhenTotalBytesSet(t *testing.T) {
	p := jobPercentDone(JobEntry{
		Status: "running", DoneFiles: 1, TotalFiles: 10,
		DoneBytes: 500_000_000, TotalBytes: 1_000_000_000,
	})
	if p != 50 {
		t.Fatalf("got %v, want 50 from DoneBytes/TotalBytes", p)
	}
}

func TestJobPercentDoneRunningFallsBackToFilesWhenNoByteTotal(t *testing.T) {
	p := jobPercentDone(JobEntry{Status: "running", DoneFiles: 50, TotalFiles: 100, TotalBytes: 0})
	if p != 50 {
		t.Fatalf("got %v, want 50 from DoneFiles/TotalFiles", p)
	}
}

func TestJobPercentDoneSingleLargeFileUsesBytes(t *testing.T) {
	p := jobPercentDone(JobEntry{
		Status: "running", DoneFiles: 0, TotalFiles: 1,
		DoneBytes: 400_000_000, TotalBytes: 1_000_000_000,
	})
	if p != 40 {
		t.Fatalf("got %v, want 40 while first file still in progress", p)
	}
}

func TestJobPercentDoneCapsByteRatioAt100(t *testing.T) {
	p := jobPercentDone(JobEntry{
		Status: "running", DoneFiles: 1, TotalFiles: 2,
		DoneBytes: 2_000_000_000, TotalBytes: 1_000_000_000,
	})
	if p != 100 {
		t.Fatalf("got %v, want 100", p)
	}
}

func TestJobDetailLinesOmitDestinationForDelete(t *testing.T) {
	t.Parallel()
	now := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	del := JobEntry{
		ID:      "del",
		Type:    string(jobs.TypeDelete),
		Status:  "running",
		Sources: []string{"/tmp/remove-me"},
	}
	copyJob := JobEntry{
		ID:          "cp",
		Type:        string(jobs.TypeCopy),
		Status:      "running",
		Sources:     []string{"/tmp/a"},
		Destination: "/tmp/b",
	}
	delLines := detailStaticLines(del, now, 80, "", false)
	for _, line := range delLines {
		if strings.Contains(line, "Destination:") {
			t.Fatalf("delete job details must not include destination row; got %q", line)
		}
	}
	copyLines := detailStaticLines(copyJob, now, 80, "", false)
	found := false
	for _, line := range copyLines {
		if strings.Contains(line, "Destination:") {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("copy job details should include destination row")
	}
}

func TestJobDetailProgressLineDeleteOmitsByteRatio(t *testing.T) {
	t.Parallel()
	now := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

	delNoBytes := JobEntry{
		ID:         "del",
		Type:       string(jobs.TypeDelete),
		Status:     "running",
		DoneFiles:  2,
		TotalFiles: 5,
	}
	line := jobDetailProgressLine(delNoBytes)
	if strings.Contains(line, "bytes") || strings.Contains(line, "deleted") {
		t.Fatalf("delete with no DoneBytes should not show byte suffix; got %q", line)
	}
	if !strings.Contains(line, "2 / 5 items") {
		t.Fatalf("expected item progress; got %q", line)
	}

	delWithBytes := JobEntry{
		ID:         "del2",
		Type:       string(jobs.TypeDelete),
		Status:     "completed",
		DoneFiles:  5,
		TotalFiles: 5,
		DoneBytes:  19_000_000_000,
		TotalBytes: 0,
	}
	line = jobDetailProgressLine(delWithBytes)
	if strings.Contains(line, "/ 0") {
		t.Fatalf("delete must not show zero total bytes; got %q", line)
	}
	if !strings.Contains(line, "deleted") {
		t.Fatalf("expected deleted byte label; got %q", line)
	}

	copyLine := jobDetailProgressLine(JobEntry{
		Type:       string(jobs.TypeCopy),
		Status:     "running",
		DoneFiles:  1,
		TotalFiles: 10,
		DoneBytes:  500,
		TotalBytes: 1000,
	})
	if !strings.Contains(copyLine, "500 / 1000 bytes") {
		t.Fatalf("copy should keep byte ratio; got %q", copyLine)
	}

	lines := detailStaticLines(delWithBytes, now, 80, "", false)
	for _, l := range lines {
		if strings.Contains(l, "/ 0") && strings.Contains(l, "bytes") {
			t.Fatalf("detailStaticLines must not show / 0 bytes for delete; got %q", l)
		}
	}
}

func TestJobDetailProgressLineShowsScanningIndicatorWhileBackgroundScanIncomplete(t *testing.T) {
	t.Parallel()

	running := JobEntry{
		Type:           string(jobs.TypeCopy),
		Status:         "running",
		DoneFiles:      1,
		TotalFiles:     10,
		TotalsComplete: false,
	}
	if line := jobDetailProgressLine(running); !strings.Contains(line, "scanning") {
		t.Fatalf("copy job still transferring with incomplete background scan should show scanning indicator; got %q", line)
	}

	complete := running
	complete.TotalsComplete = true
	if line := jobDetailProgressLine(complete); strings.Contains(line, "scanning") {
		t.Fatalf("job with TotalsComplete should not show scanning indicator; got %q", line)
	}

	scanningStatus := running
	scanningStatus.Status = "scanning"
	if line := jobDetailProgressLine(scanningStatus); strings.Contains(line, "scanning…") {
		t.Fatalf("status already scanning should not duplicate the indicator; got %q", line)
	}

	finished := running
	finished.Status = "completed"
	if line := jobDetailProgressLine(finished); strings.Contains(line, "scanning") {
		t.Fatalf("finished job should never show scanning indicator; got %q", line)
	}

	del := running
	del.Type = string(jobs.TypeDelete)
	if line := jobDetailProgressLine(del); strings.Contains(line, "scanning") {
		t.Fatalf("delete jobs never pre-scan; must not show scanning indicator; got %q", line)
	}

	flatten := running
	flatten.Type = string(jobs.TypeFlatten)
	if line := jobDetailProgressLine(flatten); strings.Contains(line, "scanning") {
		t.Fatalf("flatten jobs never count; must not show scanning indicator; got %q", line)
	}

	movedEstimate := complete
	movedEstimate.Type, movedEstimate.EstimatedBytes, movedEstimate.TotalBytes = string(jobs.TypeMove), 4096, 8192
	if line := jobDetailProgressLine(movedEstimate); strings.Contains(line, "scanning") || strings.Contains(line, "estimated") {
		t.Fatalf("move with a finished count shows exact totals; got %q", line)
	}
}

func TestJobDetailProgressLineMoveSuffix(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		job  JobEntry
		want string // "" = no suffix
	}{
		{"queued, not counted", JobEntry{Status: "queued"}, "(size unknown)"},
		{"queued, counting", JobEntry{Status: "queued", Counting: true, TotalFiles: 2, TotalBytes: 10}, "(scanning…)"},
		{"queued, counted", JobEntry{Status: "queued", TotalFiles: 2, TotalBytes: 10, EstimatedBytes: 10}, "(estimated)"},
		{"queued, will rename", JobEntry{Status: "queued", RenameExpected: true}, ""},
		{"running, renaming", JobEntry{Status: "running", StartedAt: time.Now(), TotalFiles: 1}, ""},
		{"running, counting its copy", JobEntry{Status: "running", StartedAt: time.Now(), TotalFiles: 1, Counting: true}, "(scanning…)"},
	} {
		tc.job.Type = string(jobs.TypeMove)
		line := jobDetailProgressLine(tc.job)
		if tc.want == "" && strings.Contains(line, "(") || !strings.Contains(line, tc.want) {
			t.Errorf("%s: line = %q, want suffix %q", tc.name, line, tc.want)
		}
	}
}

func TestJobDetailLineCountOmitsThroughputGraphWhenDisabled(t *testing.T) {
	t.Parallel()
	now := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	j := JobEntry{
		ID:              "x",
		Type:            "copy",
		Status:          "running",
		StartedAt:       now.Add(-time.Minute),
		Sources:         []string{"/tmp/a"},
		Destination:     "/tmp/b",
		ThroughputStrip: []float64{1, 2, 3, 4, 5},
	}
	on := JobDetailLineCount(j, now, true)
	off := JobDetailLineCount(j, now, false)
	if d := on - off; d != throughputGraphBodyRows {
		t.Fatalf("line delta = %d want %d (graph body rows)", d, throughputGraphBodyRows)
	}
}

func TestDetailLinesShowVerifyProgress(t *testing.T) {
	j := JobEntry{ID: "mv", Type: string(jobs.TypeMove), Status: "running", Sources: []string{"/tmp/lantern"}, Destination: "/tmp/quarry", CurrentPath: "/tmp/lantern/beacon.bin"}
	has := func(lines []string) bool {
		for _, l := range lines {
			if strings.HasPrefix(l, "Verifying:") {
				return true
			}
		}
		return false
	}
	if has(detailStaticLines(j, time.Now(), 80, "", false)) {
		t.Fatal("no Verifying line without a running verification")
	}
	j.VerifyDone, j.VerifyTotal = 512, 2048
	lines := detailStaticLines(j, time.Now(), 80, "", false)
	if !has(lines) || !strings.Contains(strings.Join(lines, "\n"), "(25%)") {
		t.Fatalf("lines = %q, want a 25%% Verifying line", lines)
	}
}

func TestDetailStaticLinesShowsTaskWorkers(t *testing.T) {
	j := JobEntry{ID: "1", Type: string(jobs.TypeTask), Title: "fileindex scan", Status: "running", Workers: 4}
	if lines := detailStaticLines(j, time.Now(), 80, "", false); !slices.Contains(lines, "Workers:     4") {
		t.Fatalf("lines = %q, want a Workers: 4 row", lines)
	}
	j.Workers = 0
	for _, line := range detailStaticLines(j, time.Now(), 80, "", false) {
		if strings.HasPrefix(line, "Workers:") {
			t.Fatalf("Workers row shown with no workers reported: %q", line)
		}
	}
}

func TestJobTaskStepStatus(t *testing.T) {
	for _, tc := range []struct {
		status string
		step   int
		want   [3]string
	}{
		{"running", 1, [3]string{"completed", "running", "queued"}},
		{"completed", 2, [3]string{"completed", "completed", "completed"}},
		{"canceled", 1, [3]string{"completed", "canceled", "queued"}},
		{"failed", 0, [3]string{"failed", "queued", "queued"}},
		{"queued", 0, [3]string{"queued", "queued", "queued"}},
	} {
		j := JobEntry{Status: tc.status, Step: tc.step, Steps: []string{"a", "b", "c"}}
		for i, w := range tc.want {
			if got := jobTaskStepStatus(j, i); got != w {
				t.Errorf("%s step %d: status[%d] = %q, want %q", tc.status, tc.step, i, got, w)
			}
		}
	}
}

func TestDetailStaticLinesOmitWarnings(t *testing.T) {
	j := JobEntry{ID: "w1", Type: string(jobs.TypeCopy), Warnings: []string{"relinked birch", "relinked maple"}}
	for _, l := range detailStaticLines(j, time.Now(), 80, "", false) {
		if strings.Contains(l, "Warnings") || strings.Contains(l, "birch") {
			t.Fatalf("Details must not list warnings; got %q", l)
		}
	}
}

func TestJobsMessagesWrappedScrollKeepsSelectionVisible(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("orchard meadow lantern ", 6) // wraps to several lines at width 20
	warns := []string{"quill", long, long, "ember"}
	rect := Rect{Width: 24, Height: 8} // text width 20, 6 content rows
	if got := JobsMessagesWrappedScroll(warns, rect, 0, 0); got != 0 {
		t.Fatalf("top selection scroll = %d", got)
	}
	got := JobsMessagesWrappedScroll(warns, rect, 0, 3)
	used := 0
	for i := got; i <= 3; i++ {
		used += len(jobsMessageLines(warns[i], 20))
	}
	if got > 3 || (used > 6 && got != 3) {
		t.Fatalf("scroll %d leaves selection off screen (%d lines)", got, used)
	}
	if got := JobsMessagesWrappedScroll(warns, rect, 3, 1); got != 1 {
		t.Fatalf("selection above scroll: got %d, want 1", got)
	}
}

func TestDetailStaticLinesSharedParentShowsFromAndItems(t *testing.T) {
	t.Parallel()
	j := JobEntry{ID: "1", Type: "copy", Status: "running", Destination: "/srv/meadow",
		Sources: []string{"/srv/orchard/lantern.txt", "/srv/orchard/quarry.bin", "/srv/orchard/willow"}}
	lines := detailStaticLines(j, time.Now(), 80, "", false)
	if !slices.Contains(lines, "From:        /srv/orchard/") || !slices.Contains(lines, "Items:       lantern.txt, quarry.bin, willow") {
		t.Fatalf("lines = %q, want From and Items rows", lines)
	}
	for _, l := range lines {
		if strings.HasPrefix(l, "Sources:") {
			t.Fatalf("unexpected Sources row %q", l)
		}
	}
	if n := jobsDetailLabelRunes("Items:       lantern.txt"); n != len("Items:       ") {
		t.Fatalf("label runes = %d", n)
	}
}

func TestDetailStaticLinesItemsOverflowShowsMore(t *testing.T) {
	t.Parallel()
	j := JobEntry{ID: "1", Type: "copy", Status: "running",
		Sources: []string{"/srv/orchard/lantern.txt", "/srv/orchard/quarry.bin", "/srv/orchard/willow", "/srv/orchard/ember"}}
	lines := detailStaticLines(j, time.Now(), 34, "", false) // budget 21
	if !slices.Contains(lines, "Items:       lantern.txt (+3 more)") {
		t.Fatalf("lines = %q", lines)
	}
	lines = detailStaticLines(j, time.Now(), 47, "", false)
	if !slices.Contains(lines, "Items:       lantern.txt, quarry.bin (+2 more)") {
		t.Fatalf("lines = %q", lines)
	}
	lines = detailStaticLines(j, time.Now(), 25, "", false) // budget 12: first name truncated
	for _, l := range lines {
		if strings.HasPrefix(l, "Items:") && (!strings.HasSuffix(l, " (+3 more)") || utf8.RuneCountInString(l) > 25) {
			t.Fatalf("Items row %q does not fit", l)
		}
	}
}

func TestDetailStaticLinesSharedAncestor(t *testing.T) {
	t.Parallel()
	j := JobEntry{ID: "1", Type: "copy", Status: "running", Sources: []string{"/srv/orchard/lantern.txt", "/srv/meadow/", "/srv/orchard"}}
	lines := detailStaticLines(j, time.Now(), 80, "", false)
	if !slices.Contains(lines, "From:        /srv/") || !slices.Contains(lines, "Items:       orchard/lantern.txt, meadow, orchard") {
		t.Fatalf("lines = %q, want From /srv/ and relative Items", lines)
	}
}

func TestDetailStaticLinesNoSharedDirKeepsSources(t *testing.T) {
	t.Parallel()
	j := JobEntry{ID: "1", Type: "copy", Status: "running", Sources: []string{"sftp://harbor/lantern.txt", "sftp://meadow/quarry.bin"}}
	lines := detailStaticLines(j, time.Now(), 80, "", false)
	if !slices.Contains(lines, "Sources:     sftp://harbor/lantern.txt (+1 more)") {
		t.Fatalf("lines = %q, want Sources row", lines)
	}
}

func TestDetailStaticLinesSingleSourceSplits(t *testing.T) {
	t.Parallel()
	j := JobEntry{ID: "1", Type: "copy", Status: "running", Sources: []string{"/srv/orchard/lantern"}}
	lines := detailStaticLines(j, time.Now(), 80, "", false)
	if !slices.Contains(lines, "From:        /srv/orchard/") || !slices.Contains(lines, "Items:       lantern") {
		t.Fatalf("lines = %q, want From and Items rows", lines)
	}
}

// BenchmarkDetailStaticLinesManySources covers a delete of thousands of items:
// the Items row must stay linear in the source count (it lagged the jobs view).
func BenchmarkDetailStaticLinesManySources(b *testing.B) {
	words := []string{"lantern", "quarry", "willow", "meadow", "harbor", "thistle"}
	j := JobEntry{ID: "1", Type: "delete", Status: "completed", Sources: make([]string, 5000)}
	for i := range j.Sources {
		j.Sources[i] = fmt.Sprintf("/srv/orchard/%s-%s-%04d.txt", words[i%len(words)], words[(i/7)%len(words)], i)
	}
	now := time.Now()
	for b.Loop() {
		detailStaticLines(j, now, 80, "", false)
	}
}
