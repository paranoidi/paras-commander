package dialog

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/paranoidi/paras-commander/internal/columnprofile"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/search"

	"github.com/gdamore/tcell/v3"
	comparepkg "github.com/paranoidi/paras-commander/internal/compare"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/videothumbs"
)

// Render goldens for the small button/radio/checkbox dialogs. Each case draws one dialog on a
// blank fake screen and dumps the 16 screen rows around the vertical center (every rune
// and style), so a dialog that grows, shrinks or shifts shows up as a diff. Focus positions are
// named by the per-dialog helpers below, which are the only code that knows how each state
// encodes focus.

const simpleGoldenRoot = "testdata/simple_dialogs"

type simpleGolden struct {
	name string
	w, h int
	draw func(screen tcell.Screen, layout Layout)
}

// goldenBandRows is how many screen rows a dialog's goldens dump around the vertical center;
// dialogs not listed dump 16.
var goldenBandRows = map[string]int{}

func dumpDialogBand(t *testing.T, c simpleGolden, rows int) string {
	t.Helper()
	screen := tcelltest.NewScreen(t, c.w, c.h)
	c.draw(screen, Layout{Width: c.w, Height: c.h})
	screen.Show()
	top := max(c.h/2-rows/2, 0)
	return tcelltest.DumpRect(screen, 0, top, c.w, min(rows, c.h-top))
}

func checkGoldenFile(t *testing.T, dir, name, got string) {
	t.Helper()
	path := filepath.Join(dir, name+".golden")
	if *updateGolden {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden (run with -update to create): %v", err)
	}
	if string(want) != got {
		t.Errorf("%s differs from golden %s\n--- got ---\n%s\n--- want ---\n%s", name, path, got, want)
	}
}

func bandRows(dialogName string) int {
	if n := goldenBandRows[dialogName]; n > 0 {
		return n
	}
	return 16
}

func runSimpleGoldens(t *testing.T, dialogName string, cases []simpleGolden) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			checkGoldenFile(t, filepath.Join(simpleGoldenRoot, dialogName), c.name, dumpDialogBand(t, c, bandRows(dialogName)))
		})
	}
}

func TestUndoConfirmGoldenRender(t *testing.T) {
	var cases []simpleGolden
	for _, focus := range []string{"yes"} {
		st := undoGoldenState(focus)
		cases = append(cases, simpleGolden{fmt.Sprintf("80x24_focus-%s", focus), 80, 24, func(s tcell.Screen, l Layout) {
			DrawUndoConfirmDialog(s, l, st, asciiDialogStyles())
		}})
	}
	runSimpleGoldens(t, "undo_confirm", cases)
}

func TestOpenFilesConfirmGoldenRender(t *testing.T) {
	st := OpenFilesConfirmState{Open: true, Focus: OpenFilesYes, Paths: make([]string, 7)}
	runSimpleGoldens(t, "open_files_confirm", []simpleGolden{{"80x24_focus-yes", 80, 24, func(s tcell.Screen, l Layout) {
		DrawOpenFilesConfirmDialog(s, l, st, asciiDialogStyles())
	}}})
}

func TestDiskUsagePromptGoldenRender(t *testing.T) {
	var cases []simpleGolden
	for _, scanning := range []bool{false, true} {
		st := DiskUsagePromptState{Open: true, Focus: DiskUsageRescan, Scanning: scanning}
		variant := "shown"
		if scanning {
			variant = "scanning"
		}
		cases = append(cases, simpleGolden{fmt.Sprintf("80x24_%s_focus-rescan", variant), 80, 24, func(s tcell.Screen, l Layout) {
			DrawDiskUsagePromptDialog(s, l, st, asciiDialogStyles())
		}})
	}
	runSimpleGoldens(t, "disk_usage_prompt", cases)
}

func TestVideoThumbsDialogGoldenRender(t *testing.T) {
	var cases []simpleGolden
	for _, c := range []struct {
		variant string
		counts  videothumbs.Counts
	}{
		{"scanning", videothumbs.Counts{Videos: 12, Cached: 3, NewBytes: 9 << 18, CachedBytes: 300 << 20, MaxBytes: 1 << 30}},
		{"too-small", videothumbs.Counts{Done: true, Videos: 9000, Cached: 3, NewBytes: 2 << 30, CachedBytes: 300 << 20, MaxBytes: 1 << 30}},
		{"none", videothumbs.Counts{Done: true, MaxBytes: 1 << 30}},
	} {
		st := VideoThumbsDialogState{Open: true, Focus: VideoThumbsGenerate, Target: "/meadow/lantern", Counts: c.counts}
		cases = append(cases, simpleGolden{"80x24_" + c.variant, 80, 24, func(s tcell.Screen, l Layout) {
			DrawVideoThumbsDialog(s, l, st, asciiDialogStyles())
		}})
	}
	runSimpleGoldens(t, "video_thumbs", cases)
}

func TestQuitConfirmGoldenRender(t *testing.T) {
	var cases []simpleGolden
	for _, variant := range []string{"default", "commands"} {
		for _, focus := range []string{"stay"} {
			st := quitGoldenState(focus, variant == "commands")
			cases = append(cases, simpleGolden{fmt.Sprintf("80x24_%s_focus-%s", variant, focus), 80, 24, func(s tcell.Screen, l Layout) {
				DrawQuitConfirmDialog(s, l, st, asciiDialogStyles())
			}})
		}
	}
	runSimpleGoldens(t, "quit_confirm", cases)
}

func TestCompareFilterGoldenRender(t *testing.T) {
	var cases []simpleGolden
	add := func(w, h int, mode CompareFilterDialogMode, secondary bool, filter comparepkg.Filter, focus string) {
		st := compareFilterGoldenState(mode, secondary, filter, focus)
		name := fmt.Sprintf("%dx%d_mode%d_sec%v_filter%d_focus-%s", w, h, mode, secondary, filter, focus)
		cases = append(cases, simpleGolden{name, w, h, func(s tcell.Screen, l Layout) {
			DrawCompareFilterDialog(s, l, st, asciiDialogStyles())
		}})
	}
	partial := comparepkg.FilterPrimaryOnly | comparepkg.FilterContentDiff
	for _, filter := range []comparepkg.Filter{comparepkg.FilterAll, comparepkg.FilterNone, partial} {
		for _, focus := range []string{"item0", "ok"} {
			add(80, 24, CompareFilterModeCategory, false, filter, focus)
		}
	}
	for _, focus := range []string{"item1"} {
		add(80, 24, CompareFilterModeSelect, false, partial, focus)
		add(80, 24, CompareFilterModeUnselect, true, partial, focus)
	}
	add(80, 24, CompareFilterModeSelect, true, comparepkg.FilterAll, "ok")
	add(80, 24, CompareFilterModeUnselect, false, comparepkg.FilterNone, "cancel")
	add(34, 24, CompareFilterModeCategory, false, partial, "item2") // narrow: clamped to 30
	add(27, 24, CompareFilterModeCategory, false, partial, "item2") // too narrow to draw
	add(80, 11, CompareFilterModeCategory, false, partial, "item2") // too short to draw
	runSimpleGoldens(t, "compare_filter", cases)
}

func TestJobsResultFilterGoldenRender(t *testing.T) {
	var cases []simpleGolden
	add := func(w, h int, filter JobResultFilter, focus string) {
		st := jobsResultFilterGoldenState(filter, focus)
		cases = append(cases, simpleGolden{fmt.Sprintf("%dx%d_filter%d_focus-%s", w, h, filter, focus), w, h, func(s tcell.Screen, l Layout) {
			DrawJobsResultFilterDialog(s, l, st, asciiDialogStyles())
		}})
	}
	for _, filter := range []JobResultFilter{JobResultAll, JobResultNone, JobResultFailed} {
		add(80, 24, filter, "item0")
	}
	add(80, 24, JobResultSuccess, "item2")
	add(80, 24, JobResultFailed, "ok")
	add(80, 24, JobResultAll, "cancel")
	add(27, 24, JobResultAll, "item1") // narrow: clamped
	add(80, 8, JobResultAll, "item1")  // too short to draw
	runSimpleGoldens(t, "jobs_result_filter", cases)
}

func TestHostKeyGoldenRender(t *testing.T) {
	var cases []simpleGolden
	add := func(w, h int, fp, focus string) {
		st := hostKeyGoldenState(fp, focus)
		cases = append(cases, simpleGolden{fmt.Sprintf("%dx%d_fp%d_focus-%s", w, h, len(fp), focus), w, h, func(s tcell.Screen, l Layout) {
			DrawHostKeyDialog(s, l, st, asciiDialogStyles())
		}})
	}
	short := "tulip+meadow/harbor+lantern=willow"
	long := "tulip+meadow/harbor+lantern=willow+copper/marble+anchor=orchard+velvet/silver+timber=ribbon"
	for _, focus := range []string{"accept"} {
		add(80, 24, short, focus)
	}
	add(80, 24, long, "save")
	add(100, 30, long, "reject")
	add(60, 24, long, "accept") // width = W-4
	add(46, 24, short, "save")  // below the 44 floor: widened to W-2 at most
	add(40, 24, long, "reject")
	runSimpleGoldens(t, "hostkey", cases)
}

func TestColumnsDialogGoldenRender(t *testing.T) {
	var cases []simpleGolden
	add := func(w, h, n int, checked, focus string) {
		st := metaGoldenState(n, checked, focus)
		cases = append(cases, simpleGolden{fmt.Sprintf("%dx%d_n%d_checked-%s_focus-%s", w, h, n, checked, focus), w, h, func(s tcell.Screen, l Layout) {
			DrawColumnsDialog(s, l, st, asciiDialogStyles())
		}})
	}
	for _, checked := range []string{"none", "mixed", "all"} {
		for _, focus := range []string{"item0", "ok"} {
			add(80, 24, 3, checked, focus)
		}
	}
	add(80, 24, 1, "mixed", "item0")
	add(80, 24, 5, "mixed", "item4")
	add(50, 24, 3, "mixed", "item1") // width = W-4
	add(32, 24, 3, "all", "ok")      // narrow: 28 wide is the smallest
	add(80, 24, 3, "mixed", "item1")
	add(80, 7, 3, "mixed", "item2") // too short: height clamps to 5
	sectioned := metaGoldenState(2, "mixed", "item2")
	for i, label := range []string{"Status", "Tags", "Copies", "First seen", "Last seen"} {
		sectioned.Entries = append(sectioned.Entries, MetaEntry{Name: label, Label: label, Section: "Fileindex"})
		sectioned.Checked = append(sectioned.Checked, i < 2)
	}
	cases = append(cases, simpleGolden{"80x24_n7_section_focus-item2", 80, 24, func(s tcell.Screen, l Layout) {
		DrawColumnsDialog(s, l, sectioned, asciiDialogStyles())
	}})
	withFile := metaGoldenState(3, "mixed", "item0")
	withFile.FileColumns = panel.ColumnsModified.With(panel.ColumnOwner)
	cases = append(cases, simpleGolden{"80x24_file_columns_ticked", 80, 24, func(s tcell.Screen, l Layout) {
		DrawColumnsDialog(s, l, withFile, asciiDialogStyles())
	}})
	noMeta := ColumnsDialogState{Open: true, FileColumns: panel.ColumnsBrief}
	cases = append(cases, simpleGolden{"80x24_file_section_only", 80, 24, func(s tcell.Screen, l Layout) {
		DrawColumnsDialog(s, l, noMeta, asciiDialogStyles())
	}})
	items := append(columnprofile.Builtins(), columnprofile.Profile{Name: "orchard", Description: "owner and group"})
	ranked := make([]int, len(items))
	for i := range ranked {
		ranked[i] = i
	}
	picker := ColumnsDialogState{Open: true, Phase: ColumnsPhaseLoadPicker, DefaultProfile: "brief", SearchIcon: "/", Picker: ColumnsProfilePicker{
		Items:  items,
		Ranked: ranked, MatchRanges: make([][]search.Range, len(items)), Selected: 1,
	}}
	cases = append(cases, simpleGolden{"80x24_load_picker", 80, 24, func(s tcell.Screen, l Layout) {
		DrawColumnsDialog(s, l, picker, asciiDialogStyles())
	}})
	prompt := ColumnsDialogState{Open: true, Phase: ColumnsPhaseSavePrompt, SaveName: PromptField{Value: "orchard", Cursor: 7}}
	cases = append(cases, simpleGolden{"80x24_save_prompt", 80, 24, func(s tcell.Screen, l Layout) {
		DrawColumnsDialog(s, l, prompt, asciiDialogStyles())
	}})
	runSimpleGoldens(t, "columns", cases)
}

func TestStashRestoreGoldenRender(t *testing.T) {
	var cases []simpleGolden
	add := func(w, h int, focus string) {
		st := stashRestoreGoldenState(focus)
		cases = append(cases, simpleGolden{fmt.Sprintf("%dx%d_focus-%s", w, h, focus), w, h, func(s tcell.Screen, l Layout) {
			DrawStashRestoreDialog(s, l, st, asciiDialogStyles())
		}})
	}
	for _, focus := range []string{"replace"} {
		add(80, 24, focus)
	}
	add(120, 30, "merge")
	add(70, 24, "drop-all") // 66 wide, below the 68 floor: widened to W-2 at most
	add(60, 24, "cancel")
	runSimpleGoldens(t, "stash_restore", cases)
}

func TestCompareSelectionGoldenRender(t *testing.T) {
	var cases []simpleGolden
	add := func(w, h, selected int, focus string) {
		st := compareSelectionGoldenState(selected, focus)
		cases = append(cases, simpleGolden{fmt.Sprintf("%dx%d_sel-%d_focus-%s", w, h, selected, focus), w, h, func(s tcell.Screen, l Layout) {
			DrawCompareSelectionDialog(s, l, st, asciiDialogStyles())
		}})
	}
	add(80, 24, 3, "stash")
	add(80, 24, 1, "drop")
	add(50, 24, 12, "cancel") // narrower than the 60 wide spec
	runSimpleGoldens(t, "compare_selection", cases)
}

func TestDedupReturnGoldenRender(t *testing.T) {
	var cases []simpleGolden
	add := func(w, h int, scope, focus string) {
		st := dedupReturnGoldenState(scope, focus)
		cases = append(cases, simpleGolden{fmt.Sprintf("%dx%d_scope-%s_focus-%s", w, h, scope, focus), w, h, func(s tcell.Screen, l Layout) {
			DrawDedupReturnDialog(s, l, st, asciiDialogStyles(), DedupReturnView(st, "/home/user/orchard/meadow", 12, 3<<20, "/home/user"))
		}})
	}
	for _, scope := range []string{"none", "one", "many"} {
		for _, focus := range []string{"first"} {
			add(80, 24, scope, focus)
		}
	}
	add(60, 24, "none", "second")
	add(50, 24, "many", "first")
	runSimpleGoldens(t, "dedup_return", cases)
}
