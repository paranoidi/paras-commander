package dialog

import (
	"slices"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

func indexTagsState(names ...string) IndexTagsDialogState {
	return NewIndexTagsDialog([]string{"/orchard"}, names, nil, 1, true)
}

func TestIndexTagsInitialStates(t *testing.T) {
	st := NewIndexTagsDialog([]string{"/a", "/b"}, []string{"amber", "birch", "cedar"}, map[string]int{"amber": 2, "birch": 1}, 2, true)
	got := []dlg.CheckState{st.Tags[0].State, st.Tags[1].State, st.Tags[2].State}
	if !slices.Equal(got, []dlg.CheckState{dlg.CheckOn, dlg.CheckMixed, dlg.CheckOff}) {
		t.Fatalf("states = %v", got)
	}
}

func TestIndexTagsToggleCycles(t *testing.T) {
	st := NewIndexTagsDialog([]string{"/a", "/b"}, []string{"amber", "birch"}, map[string]int{"amber": 1}, 2, true)
	var got []dlg.CheckState
	for range 3 {
		st.ToggleCell(0, 0)
		got = append(got, st.Tags[0].State)
	}
	if !slices.Equal(got, []dlg.CheckState{dlg.CheckOn, dlg.CheckOff, dlg.CheckMixed}) {
		t.Fatalf("mixed cycle = %v", got)
	}
	st.ToggleCell(0, 1)
	if st.Tags[1].State != dlg.CheckOn {
		t.Fatalf("state = %v", st.Tags[1].State)
	}
	st.ToggleCell(0, 1)
	if st.Tags[1].State != dlg.CheckOff {
		t.Fatalf("state = %v", st.Tags[1].State)
	}
}

func TestIndexTagsEdits(t *testing.T) {
	st := NewIndexTagsDialog([]string{"/a", "/b"}, []string{"amber", "birch", "cedar", "dune"}, map[string]int{"amber": 2, "birch": 1, "dune": 2}, 2, true)
	st.ToggleCell(0, 0)           // amber off
	st.ToggleCell(0, 1)           // birch mixed -> on
	st.ToggleCell(1, 1)           // dune off ...
	st.ToggleCell(1, 1)           // ... and back: no edit
	st.AddTags([]string{"azure"}) // new
	st.AddTags([]string{"cedar"}) // existing
	add, remove := st.Edits()
	if !slices.Equal(add, []string{"azure", "birch", "cedar"}) || !slices.Equal(remove, []string{"amber"}) {
		t.Fatalf("add %v remove %v", add, remove)
	}
}

func TestIndexTagsAddKeepsOrderAndMovesCursor(t *testing.T) {
	st := indexTagsState("amber", "cedar", "dune")
	st.AddTags([]string{"birch", "ember"})
	names := []string{}
	for _, tag := range st.Tags {
		names = append(names, tag.Name)
	}
	if !slices.Equal(names, []string{"amber", "birch", "cedar", "dune", "ember"}) {
		t.Fatalf("names = %v", names)
	}
	if st.Cursor != 2 || st.Col != 0 {
		t.Fatalf("cursor = %d/%d, want ember's cell", st.Cursor, st.Col)
	}
}

func TestIndexTagsJump(t *testing.T) {
	st := indexTagsState("coral", "birch", "bronze", "cedar")
	for _, r := range "br" {
		st.TypeJump(r)
	}
	if st.JumpQuery != "br" || !st.CanCycleJump() {
		t.Fatalf("query %q, can cycle %v", st.JumpQuery, st.CanCycleJump())
	}
	st.TypeJump('z') // birch drops out, bronze stays
	if st.cursorTag() != 2 || st.CanCycleJump() {
		t.Fatalf("tag %d, can cycle %v", st.cursorTag(), st.CanCycleJump())
	}
	st.TypeJump('q') // no match: kept, and the cursor stays
	if st.JumpQuery != "brzq" || !st.jumpNoMatch() || st.cursorTag() != 2 {
		t.Fatalf("query %q, no match %v, tag %d", st.JumpQuery, st.jumpNoMatch(), st.cursorTag())
	}
	st.BackspaceJump()
	if st.JumpQuery != "brz" || st.jumpNoMatch() {
		t.Fatalf("query %q, no match %v", st.JumpQuery, st.jumpNoMatch())
	}
	st.BackspaceJump()
	first := st.cursorTag()
	st.CycleJump(1)
	second := st.cursorTag()
	st.CycleJump(1)
	if first == second || st.cursorTag() != first {
		t.Fatalf("cycle: %d, %d, %d", first, second, st.cursorTag())
	}
	st.BackspaceJump()
	st.BackspaceJump()
	if st.JumpQuery != "" {
		t.Fatalf("query = %q", st.JumpQuery)
	}
}

func renderIndexTags(t *testing.T, st IndexTagsDialogState, w, h int) string {
	t.Helper()
	screen := tcelltest.NewScreen(t, w, h)
	DrawIndexTagsDialog(screen, Layout{Width: w, Height: h}, st, theme.Default())
	screen.Show()
	return tcelltest.DumpRect(screen, 0, 0, w, h)
}

func renderIndexTagBrowse(t *testing.T, st IndexTagBrowseDialogState, w, h int) string {
	t.Helper()
	screen := tcelltest.NewScreen(t, w, h)
	DrawIndexTagBrowseDialog(screen, Layout{Width: w, Height: h}, st, theme.Default())
	screen.Show()
	return tcelltest.DumpRect(screen, 0, 0, w, h)
}

func TestIndexTagsJumpTextOnTopBorder(t *testing.T) {
	styles := theme.Default()
	_, surface, _ := tcellshim.StyleParts(styles.DialogSurface)
	for _, tc := range []struct {
		name, query string
		want        tcell.Style
	}{
		{"match", "b", styles.FuzzyInput.Background(surface)},
		{"no match", "q", styles.FuzzyInputNomatch.Background(surface)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := indexTagsState("coral", "birch")
			st.TypeJump(rune(tc.query[0]))
			const w, h = 80, 24
			screen := tcelltest.NewScreen(t, w, h)
			DrawIndexTagsDialog(screen, Layout{Width: w, Height: h}, st, styles)
			screen.Show()
			dump := tcelltest.DumpRect(screen, 0, 0, w, h)
			if !strings.Contains(dump, "─> "+tc.query) || !strings.Contains(dump, "─ Tags ─") {
				t.Fatalf("the query should sit beside the title on the top border:\n%s", dump)
			}
			for y := range h {
				for x := range w {
					if r, style, _ := screen.Get(x, y); r == ">" {
						if style != tc.want {
							t.Fatalf("query style = %v, want %v", style, tc.want)
						}
						return
					}
				}
			}
			t.Fatal("no query on screen")
		})
	}
}

func TestIndexTagsJumpTextIsLimitedAndKeepsTheTitle(t *testing.T) {
	st := indexTagsState("coral", "birch")
	full := strings.Repeat("q", indexTagsJumpMaxRunes)
	for range indexTagsJumpMaxRunes + 5 {
		st.TypeJump('q')
	}
	if st.JumpQuery != full {
		t.Fatalf("query = %q, want %q", st.JumpQuery, full)
	}
	if got := renderIndexTags(t, st, indexTagsMinWidth+4, 24); !strings.Contains(got, "─> "+full) || !strings.Contains(got, "─ Tags ─") {
		t.Fatalf("the longest query should fit beside the title:\n%s", got)
	}
	// A screen too narrow for the minimum width clips the query, never the title.
	if got := renderIndexTags(t, st, 30, 24); !strings.Contains(got, "─ Tags ─") {
		t.Fatalf("the title should stay on a narrow screen:\n%s", got)
	}
}

func TestIndexTagsGridComesFirst(t *testing.T) {
	st := indexTagsState("coral", "birch")
	if st.Focus != IndexTagsGrid {
		t.Fatalf("focus = %q, want the grid", st.Focus)
	}
	got := renderIndexTags(t, st, 80, 24)
	if strings.Index(got, "coral") > strings.Index(got, "New tags") {
		t.Fatalf("the grid should sit above the new-tags input:\n%s", got)
	}
}

func TestIndexTagsRecursiveNeedsDirectory(t *testing.T) {
	layout := Layout{Width: 80, Height: 24}
	files := NewIndexTagsDialog([]string{"/a"}, []string{"coral"}, nil, 1, false)
	if _, ok := IndexTagsDialogView(&files, layout, theme.Default()).Item(IndexTagsRecursive); ok {
		t.Fatal("no Recursive expected for plain files")
	}
	dirs := NewIndexTagsDialog([]string{"/a"}, []string{"coral"}, nil, 1, true)
	if _, ok := IndexTagsDialogView(&dirs, layout, theme.Default()).Item(IndexTagsRecursive); !ok {
		t.Fatal("Recursive expected with a directory among the targets")
	}
}

func TestIndexTagsEmptyDatabase(t *testing.T) {
	st := indexTagsState()
	if st.Focus != IndexTagsInput {
		t.Fatalf("focus = %q, want the input", st.Focus)
	}
	spec := IndexTagsDialogView(&st, Layout{Width: 80, Height: 24}, theme.Default())
	if _, ok := spec.Item(IndexTagsGrid); ok {
		t.Fatal("no grid expected without tags")
	}
	if got := renderIndexTags(t, st, 80, 24); !strings.Contains(got, "No tags yet") {
		t.Fatalf("missing the empty note:\n%s", got)
	}
}

func TestIndexTagsGridScrollsOnShortScreen(t *testing.T) {
	var names []string
	for _, a := range "abcdefgh" {
		for _, b := range "abcd" {
			names = append(names, string(a)+string(b))
		}
	}
	st := indexTagsState(names...)
	layout := Layout{Width: 80, Height: 20}
	spec := IndexTagsDialogView(&st, layout, theme.Default())
	grid, ok := spec.Item(IndexTagsGrid)
	if !ok || grid.Height >= len(names)/2 || grid.Height < indexTagsMinListRows {
		t.Fatalf("grid height = %d, ok %v", grid.Height, ok)
	}
}

func TestIndexTagsGoldenRender(t *testing.T) {
	names := []string{"amber", "birch", "bronze", "cedar", "dune"}
	counts := map[string]int{"amber": 2, "bronze": 1}
	state := func() IndexTagsDialogState { return NewIndexTagsDialog([]string{"/a", "/b"}, names, counts, 2, true) }
	var many []string
	for _, a := range "abcdefgh" {
		for _, b := range "abcd" {
			many = append(many, "tag-"+string(a)+string(b))
		}
	}
	add := func(cases *[]simpleGolden, name string, w, h int, st IndexTagsDialogState) {
		*cases = append(*cases, simpleGolden{name, w, h, func(s tcell.Screen, l Layout) {
			DrawIndexTagsDialog(s, l, st, asciiDialogStyles())
		}})
	}
	var cases []simpleGolden
	add(&cases, "80x24_default", 80, 24, state())
	grid := state()
	grid.Focus, grid.Cursor, grid.Col = IndexTagsGrid, 1, 1
	add(&cases, "80x24_grid", 80, 24, grid)
	add(&cases, "80x24_files_only", 80, 24, NewIndexTagsDialog([]string{"/a"}, names, nil, 1, false))
	input := state()
	input.Focus, input.Input, input.InputCursor = IndexTagsInput, "clover", 6
	add(&cases, "80x24_input", 80, 24, input)
	jump := state()
	jump.Focus = IndexTagsGrid
	jump.TypeJump('b')
	jump.TypeJump('r')
	add(&cases, "80x24_jump", 80, 24, jump)
	nomatch := state()
	nomatch.Focus = IndexTagsGrid
	nomatch.TypeJump('q')
	add(&cases, "80x24_jump_nomatch", 80, 24, nomatch)
	overflow := NewIndexTagsDialog([]string{"/a"}, many, nil, 1, true)
	overflow.Focus, overflow.Cursor = IndexTagsGrid, 5
	add(&cases, "80x20_overflow", 80, 20, overflow)
	add(&cases, "80x24_empty", 80, 24, NewIndexTagsDialog([]string{"/a"}, nil, nil, 1, true))
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			checkGoldenFile(t, simpleGoldenRoot+"/index_tags", c.name, dumpDialogBand(t, c, c.h))
		})
	}
}

func TestIndexTagsShowsTarget(t *testing.T) {
	file := NewIndexTagsDialog([]string{"/orchard/harvest-notes.txt"}, []string{"coral"}, nil, 1, false)
	dir := NewIndexTagsDialog([]string{"fileindex:///meadow/orchard"}, []string{"coral"}, nil, 1, true)
	several := NewIndexTagsDialog([]string{"/a", "/b"}, []string{"coral"}, nil, 2, true)
	panelDir := NewIndexTagsDialog([]string{"/meadow/orchard"}, []string{"coral"}, nil, 1, true)
	panelDir.PanelDir = "/meadow/orchard"
	for _, tc := range []struct {
		st         IndexTagsDialogState
		want, name string
	}{
		{file, "File: harvest-notes.txt", "harvest-notes.txt"},
		{dir, "Directory: orchard/", "orchard/"},
		{several, "2 selected entries", ""},
		{panelDir, "Current directory: /meadow/orchard", "orchard/"},
	} {
		if got := renderIndexTags(t, tc.st, 80, 24); !strings.Contains(got, tc.want) {
			t.Errorf("missing %q:\n%s", tc.want, got)
		}
		if got := tc.st.TargetName(); got != tc.name {
			t.Errorf("name = %q, want %q", got, tc.name)
		}
	}
}
