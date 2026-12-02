package ui

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	comparepkg "github.com/paranoidi/paras-commander/internal/compare"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/theme"
)

func dedupBottomRowText(screen tcell.Screen, y, w int) string {
	var b strings.Builder
	for x := range w {
		r, _, _ := screen.Get(x, y)
		b.WriteString(r)
	}
	return b.String()
}

func TestDrawDedupViewBottomBorderExplainsCursorRowIcons(t *testing.T) {
	styles := theme.Default()
	layout := Layout{
		Primary:   Rect{X: 0, Y: 1, Width: 40, Height: 13},
		Secondary: Rect{X: 40, Y: 1, Width: 40, Height: 13},
	}
	snap := comparepkg.DedupSnapshot{
		Root:  pathloc.MustParse("/scan/root"),
		Phase: comparepkg.DedupDone,
		Groups: []comparepkg.DedupGroup{{
			Size: 4,
			Files: []comparepkg.DedupFile{
				{Rel: "meadow/lantern.txt", Abs: pathloc.MustParse("/scan/root/meadow/lantern.txt")},
				{Rel: "lantern.txt", Abs: pathloc.MustParse("/scan/root/lantern.txt")},
			},
		}},
	}
	base := DedupViewState{
		IgnoreEmpty: true,
		TreeDirs:    true,
		Marked:      map[string]bool{"/scan/root/meadow/lantern.txt": true},
		MarkedCount: 1,
	}
	list, _ := DedupRowsFromSnapshot(snap, base)
	dirIdx, fileIdx := -1, -1
	for i, row := range list {
		switch {
		case row.Value.Kind == DedupRowDir && row.Value.DirRel == "meadow":
			dirIdx = i
		case row.Value.Kind == DedupRowFile && row.Value.AbsKey == "/scan/root/lantern.txt":
			fileIdx = i
		}
	}
	if dirIdx < 0 || fileIdx < 0 {
		t.Fatalf("rows = %+v", list)
	}

	for _, tc := range []struct {
		name  string
		idx   int
		focus bool
		stale bool
		want  string
	}{
		{"marked dir row", dirIdx, false, false, "contains marked files"},
		{"plain file row", fileIdx, false, false, ""},
		{"unfocused pane", dirIdx, true, false, ""},
		{"held nav key", dirIdx, false, true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			screen := tcell.NewSimulationScreen("UTF-8")
			if err := screen.Init(); err != nil {
				t.Fatalf("Init() error = %v", err)
			}
			defer screen.Fini()
			screen.SetSize(80, 16)
			view := base
			view.Main = DedupPane{Selected: tc.idx}
			view.SourceRow = tc.idx
			view.FocusCopies = tc.focus
			view.SourceStale = tc.stale
			drawDedupView(screen, layout, view, snap, list, nil, styles, false, "", SplitHorizontal, nil, ListRowHover{})
			got := dedupBottomRowText(screen, 13, 40)
			if tc.want == "" {
				if strings.Contains(got, "contains") {
					t.Fatalf("bottom row %q, want no legend", got)
				}
				return
			}
			// Border-overlaid labels keep one space of padding on each side.
			wantPadded := "─ " + string(styles.IconFilelistSelectionSubtree()) + " " + tc.want + " ─"
			if !strings.Contains(got, wantPadded) {
				t.Fatalf("bottom row %q, want %q", got, wantPadded)
			}
		})
	}
}

func TestDedupRowLegendListsDirDupAndHiddenIcons(t *testing.T) {
	styles := theme.Default()
	d := &DedupRowData{Kind: DedupRowDir, DirRel: "orchard", DirDup: comparepkg.DirExact, DirHidden: true}
	p := dedupPaneParams{TwinDirs: map[string]bool{}}
	got := dedupRowLegend(styles, p, comparepkg.DedupSnapshot{}, d, false, false)
	want := string(styles.IconDedupFullDir()) + " exact duplicate folder, " + string(styles.IconDedupHidden()) + " has skipped items"
	if got != want {
		t.Fatalf("legend %q, want %q", got, want)
	}
	// The related-copy + is never explained.
	if got := dedupRowLegend(styles, p, comparepkg.DedupSnapshot{}, &DedupRowData{Kind: DedupRowDir, DirRel: "x"}, true, false); !strings.Contains(got, "contains copies") {
		t.Fatalf("within legend %q", got)
	}
	file := &DedupRowData{Kind: DedupRowFile}
	if got := dedupRowLegend(styles, p, comparepkg.DedupSnapshot{}, file, true, false); got != "" {
		t.Fatalf("related + legend %q, want empty", got)
	}
}

func TestDedupPotentialRowShowsIconAndLegend(t *testing.T) {
	styles := theme.Default()
	d := &DedupRowData{Kind: DedupRowFile, Potential: true}
	icons := dedupRowSuffixIcons(styles, dedupPaneParams{}, d, false, false)
	if len(icons) != 1 || icons[0].Icon != styles.IconDedupPotential() || icons[0].Style != styles.PanelDedupPotential {
		t.Fatalf("icons = %+v", icons)
	}
	if got := dedupRowLegend(styles, dedupPaneParams{}, comparepkg.DedupSnapshot{}, d, false, false); !strings.Contains(got, dedupLegendPotential) {
		t.Fatalf("legend = %q", got)
	}
	snap := comparepkg.DedupSnapshot{Phase: comparepkg.DedupDone, Groups: []comparepkg.DedupGroup{{
		Size:      9000,
		Potential: true,
		Files: []comparepkg.DedupFile{
			{Rel: "lantern.bin", Abs: pathloc.MustParse("/scan/lantern.bin")},
			{Rel: "harbor.bin", Abs: pathloc.MustParse("/scan/harbor.bin")},
		},
	}}, Root: pathloc.MustParse("/scan")}
	for _, treeDirs := range []bool{true, false} {
		rows, _ := DedupRowsFromSnapshot(snap, DedupViewState{TreeDirs: treeDirs})
		files := 0
		for _, r := range rows {
			if r.Value.Kind == DedupRowFile {
				files++
				if !r.Value.Potential {
					t.Fatalf("treeDirs %v: row %+v not potential", treeDirs, r.Value)
				}
			}
		}
		if files != 2 {
			t.Fatalf("treeDirs %v: %d file rows, want 2", treeDirs, files)
		}
	}
}

func TestDedupLastCopyLegendOnlyWhenGroupAllMarked(t *testing.T) {
	styles := theme.Default()
	d := &DedupRowData{Kind: DedupRowFile}
	p := dedupPaneParams{}
	if got := dedupRowLegend(styles, p, comparepkg.DedupSnapshot{}, d, false, true); !strings.Contains(got, dedupLegendLastCopy) {
		t.Fatalf("legend = %q, want %q", got, dedupLegendLastCopy)
	}
	if got := dedupRowLegend(styles, p, comparepkg.DedupSnapshot{}, d, false, false); strings.Contains(got, dedupLegendLastCopy) {
		t.Fatalf("legend = %q, want no last-copy text", got)
	}
}

func TestDedupRenamedGroupShowsIconAndLegend(t *testing.T) {
	styles := theme.Default()
	d := &DedupRowData{Kind: DedupRowFile, Renamed: true}
	icons := dedupRowSuffixIcons(styles, dedupPaneParams{}, d, false, false)
	if len(icons) != 1 || icons[0].Icon != styles.IconFilelistRenamed() {
		t.Fatalf("icons = %+v", icons)
	}
	if got := dedupRowLegend(styles, dedupPaneParams{}, comparepkg.DedupSnapshot{}, d, false, false); !strings.Contains(got, dedupLegendRenamed) {
		t.Fatalf("legend = %q", got)
	}
	if got := dedupRowSuffixIcons(styles, dedupPaneParams{}, &DedupRowData{Kind: DedupRowFile}, false, false); len(got) != 0 {
		t.Fatalf("plain row icons = %+v", got)
	}

	mk := func(rels ...string) comparepkg.DedupGroup {
		g := comparepkg.DedupGroup{Size: 4}
		for _, r := range rels {
			g.Files = append(g.Files, comparepkg.DedupFile{Rel: r, Abs: pathloc.MustParse("/scan/" + r)})
		}
		return g
	}
	renamed := mk("alpha/meadow.txt", "beta/lantern.txt")
	same := mk("alpha/harbor.txt", "beta/harbor.txt")
	if !dedupGroupRenamed(renamed) || dedupGroupRenamed(same) {
		t.Fatalf("dedupGroupRenamed renamed=%v same=%v", dedupGroupRenamed(renamed), dedupGroupRenamed(same))
	}
	snap := comparepkg.DedupSnapshot{Phase: comparepkg.DedupDone, Root: pathloc.MustParse("/scan"), Groups: []comparepkg.DedupGroup{renamed, same}}
	for _, treeDirs := range []bool{true, false} {
		rows, _ := DedupRowsFromSnapshot(snap, DedupViewState{TreeDirs: treeDirs})
		for _, r := range rows {
			if r.Value.Kind != DedupRowFile {
				continue
			}
			want := r.Value.GroupIdx == 0
			if r.Value.Renamed != want {
				t.Fatalf("treeDirs %v: row %s Renamed=%v, want %v", treeDirs, r.Value.AbsKey, r.Value.Renamed, want)
			}
		}
	}
}
