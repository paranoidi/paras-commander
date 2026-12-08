package dialog

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/filterpattern"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/search"
)

// Render goldens for the Select / Unselect group dialog (harness: simple_dialog_golden_test.go).
// The screen is dumped in full. groupSelectGoldenFocus is the only code that knows how the state
// encodes focus.

func init() { goldenBandRows["group_select"] = 26 }

func groupSelectGoldenFocus(t *testing.T, st *GroupSelectState, name string) {
	t.Helper()
	st.Focus = patternGoldenFocus(t, name)
}

func groupSelectGoldenState(t *testing.T, variant, focus string) GroupSelectState {
	t.Helper()
	st := GroupSelectState{Open: true, Mode: "select", Context: "panel", PatternMode: panel.GroupPatternShell}
	typed := func(text string) {
		st.Text, st.TextCursor = text, len([]rune(text))
	}
	switch variant {
	case "empty":
	case "unselect":
		st.Mode = "unselect"
		typed("*.mp4")
		st.PreviewShow, st.Preview = true, ScopeCounts{Files: 3, Dirs: 2, BothDirs: 2}
	case "typed":
		typed("*.mp4")
		st.PreviewShow, st.Preview = true, ScopeCounts{Files: 3, Dirs: 2, BothDirs: 2}
	case "many":
		typed("*")
		st.PreviewShow, st.Preview = true, ScopeCounts{Files: 12345, Dirs: 678, BothDirs: 678}
	case "zero":
		typed("zzz")
		st.PreviewShow = true
	case "bad-regex":
		typed("(harbor")
		st.PatternMode = panel.GroupPatternRegex
	case "compile-hint":
		typed("orchard")
		st.PatternCompileHint = "nothing compiled"
	case "scrolled":
		typed(strings.Repeat("meadow-", 12))
		st.TextScroll = 30
		st.PreviewShow, st.Preview = true, ScopeCounts{Files: 1}
	case "options":
		typed("*.zip")
		st.Types[FilterTypeVideos], st.Types[FilterTypeArchives] = true, true
		st.CaseSensitive, st.Scope = true, panel.ScopeBoth
		st.PatternMode = panel.GroupPatternRegex
		st.PreviewShow, st.Preview = true, ScopeCounts{Files: 9, Dirs: 1, BothDirs: 1}
	case "scope-dirs":
		typed("anchor")
		st.Types[FilterTypePictures], st.Types[FilterTypeDocuments] = true, true
		st.Scope = panel.ScopeDirs
		st.PreviewShow, st.Preview = true, ScopeCounts{Dirs: 4, BothDirs: 4}
	case "find":
		st.Context = "find"
		typed("lantern")
		st.FullPath = true
		st.PreviewShow, st.Preview = true, ScopeCounts{Files: 5}
	case "find-empty":
		st.Context = "find"
	case "output":
		st.Context = "output"
		st.Mode = "unselect"
		typed("quartz")
		st.PreviewShow, st.Preview = true, ScopeCounts{Files: 2}
	case "meta":
		st.MetaColumnCount = 2
		st.IncludeMetaColumns = true
		typed("lantern")
		st.PreviewShow, st.Preview = true, ScopeCounts{Files: 5}
	case "meta-only":
		st.MetaColumnCount = 2
		st.IncludeMetaColumns, st.OnlyMetaColumns = true, true
		st.Types[FilterTypeAudio] = true
	default:
		t.Fatalf("unknown group select variant %q", variant)
	}
	groupSelectGoldenFocus(t, &st, focus)
	return st
}

func TestGroupSelectGoldenRender(t *testing.T) {
	var cases []simpleGolden
	add := func(w, h int, variant, focus string) {
		st := groupSelectGoldenState(t, variant, focus)
		cases = append(cases, simpleGolden{fmt.Sprintf("%dx%d_%s_focus-%s", w, h, variant, focus), w, h, func(s tcell.Screen, l Layout) {
			DrawGroupSelectDialog(s, l, st, asciiDialogStyles())
		}})
	}
	for _, pos := range []string{"shell", "pattern", "ok"} {
		add(80, 24, "empty", pos)
	}
	for _, pos := range []string{"pattern", "includemeta", "ok"} {
		add(80, 25, "meta", pos)
	}
	for _, pos := range []string{"pattern", "fullpath", "ok"} {
		add(80, 24, "find", pos)
	}
	for _, v := range []string{"typed", "unselect", "many", "zero", "bad-regex", "compile-hint", "scrolled", "options", "scope-dirs", "output", "find-empty"} {
		for _, pos := range []string{"pattern", "ok"} {
			add(80, 24, v, pos)
		}
	}
	add(80, 24, "options", "case")
	add(80, 24, "options", "videos")
	add(80, 24, "scope-dirs", "videos")
	add(80, 24, "scope-dirs", "scopedirs")
	add(80, 25, "meta-only", "onlymeta")
	add(80, 25, "meta-only", "audio")
	add(34, 24, "typed", "pattern")
	add(34, 24, "find", "fullpath")
	add(34, 25, "meta", "ok")
	add(70, 24, "scrolled", "pattern")
	add(80, 12, "typed", "pattern")

	picker := GroupSelectState{Open: true, Mode: "select", SavedPatternScreens: SavedPatternScreens{Phase: PatternPhaseLoadPicker, Picker: SavedPatternPicker{
		Items: []filterpattern.Pattern{
			{Name: "harbor", Description: "willow clips", Pattern: "*.mkv", Mode: filterpattern.ModeShell},
			{Name: "lantern", Pattern: "meadow/", Mode: filterpattern.ModeSimple, FullPath: true},
		},
		Ranked: []int{0, 1}, MatchRanges: make([][]search.Range, 2),
	}}}
	cases = append(cases, simpleGolden{"80x24_load_picker", 80, 24, func(s tcell.Screen, l Layout) {
		DrawGroupSelectDialog(s, l, picker, asciiDialogStyles())
	}})
	prompt := GroupSelectState{Open: true, Mode: "unselect", SavedPatternScreens: SavedPatternScreens{Phase: PatternPhaseSavePrompt, SaveName: PromptField{Value: "orchard", Cursor: 7}}}
	cases = append(cases, simpleGolden{"80x24_save_prompt", 80, 24, func(s tcell.Screen, l Layout) {
		DrawGroupSelectDialog(s, l, prompt, asciiDialogStyles())
	}})
	runSimpleGoldens(t, "group_select", cases)
}
