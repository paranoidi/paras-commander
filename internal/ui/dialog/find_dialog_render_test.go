package dialog

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/internal/draw"
)

func TestFindDialogTitleIndexingProgress(t *testing.T) {
	t.Parallel()
	th := theme.Default()
	st := FindDialogState{Indexing: true, IndexedCount: 123, Depth: 4, LevelDone: 3, LevelTotal: 8}
	got := findDialogTitle(st, th)
	if want := "Find (123…) Depth 4 · 37%"; got != want {
		t.Fatalf("title = %q, want %q", got, want)
	}
	th.UseNerdfontIcons = true
	got = findDialogTitle(st, th)
	if want := "Find (123…) " + th.IconDialogDepth() + "  4 · 37% " + string(th.IconMenuJob("scanning")); got != want {
		t.Fatalf("title = %q, want %q", got, want)
	}
}

func TestFindDialogTitleDepthIconSpacing(t *testing.T) {
	t.Parallel()
	th := theme.Default()
	th.UseNerdfontIcons = true
	st := FindDialogState{Indexing: true, IndexedCount: 1, Depth: 2, LevelDone: 1, LevelTotal: 2}
	got := findDialogTitle(st, th)
	if want := th.IconDialogDepth() + "  2 · 50%"; !strings.Contains(got, want) {
		t.Fatalf("title = %q, want it to contain %q", got, want)
	}
}

func TestFindDialogTitleIndexingCompactCount(t *testing.T) {
	t.Parallel()
	st := FindDialogState{Indexing: true, IndexedCount: 1_240_000, Depth: 1, LevelDone: 1, LevelTotal: 2}
	got := findDialogTitle(st, theme.Default())
	if !strings.HasPrefix(got, "Find (1.24M") {
		t.Fatalf("title = %q, want 1.24M prefix", got)
	}
}

func TestFormatIndexedCount(t *testing.T) {
	t.Parallel()
	cases := []struct {
		n    int
		want string
	}{
		{0, "0"},
		{999, "999"},
		{1000, "1K"},
		{342_430, "342K"},
		{999_999, "999K"},
		{1_000_000, "1.00M"},
		{1_240_000, "1.24M"},
		{20_487_177, "20.49M"},
	}
	for _, tc := range cases {
		if got := formatIndexedCount(tc.n); got != tc.want {
			t.Fatalf("formatIndexedCount(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
}

func TestFindDialogTitleIndexingNoWorkersYet(t *testing.T) {
	t.Parallel()
	st := FindDialogState{Indexing: true, IndexedCount: 5}
	got := findDialogTitle(st, theme.Default())
	if got != "Find (5…)" {
		t.Fatalf("title = %q, want %q", got, "Find (5…)")
	}
}

func TestFindDialogTitleDone(t *testing.T) {
	t.Parallel()
	st := FindDialogState{IndexDone: true, IndexedCount: 42}
	got := findDialogTitle(st, theme.Default())
	if got != "Find (42)" {
		t.Fatalf("title = %q, want %q", got, "Find (42)")
	}
	if strings.Contains(got, "workers") {
		t.Fatalf("done title must not mention workers: %q", got)
	}
}

func TestFindDialogTitleIndexingNoWorkerSuffixWord(t *testing.T) {
	t.Parallel()
	st := FindDialogState{Indexing: true, IndexedCount: 1, Depth: 1, LevelDone: 1, LevelTotal: 2}
	got := findDialogTitle(st, theme.Default())
	if strings.Contains(got, "workers") {
		t.Fatalf("title must not contain workers: %q", got)
	}
}

func TestDrawFindDialogShowsPinIconOnlyForPinnedRow(t *testing.T) {
	screen := tcelltest.NewScreen(t, 80, 24)

	layout := Layout{Width: 80, Height: 24}
	styles := theme.Default()
	state := FindDialogState{
		Vis:      VisOpen,
		RootPath: "/root",
		Entries: []FindEntry{
			{RelLine: "pinned.txt"},
			{RelLine: "other.txt"},
		},
		Ranked:   []int{0, 1},
		Selected: -1,
	}

	pinnedAbs := state.Entries[0].AbsPath(state.RootPath)
	rowMarks := func(absPath string) RowMarks {
		return RowMarks{Pinned: absPath == pinnedAbs}
	}

	DrawFindDialog(screen, layout, state, DialogRenderContext{Styles: styles}, nil, "", rowMarks)

	width, height, _, ok := FindDialogMetrics(layout, &FindDialogState{})
	if !ok {
		t.Fatal("FindDialogMetrics: want ok")
	}
	rect := draw.CenteredDialogRect(layout, width, height)
	checkboxRows := 1
	sepAfterCheckbox := rect.Y + 3 + checkboxRows
	listTop := sepAfterCheckbox + 1

	pinIcon := []rune(styles.IconPin())[0]
	rowHasIcon := func(y int) bool {
		for x := rect.X + 1; x < rect.X+rect.Width-1; x++ {
			str, _, _ := screen.Get(x, y)
			r, _ := utf8.DecodeRuneInString(str)
			if r == pinIcon {
				return true
			}
		}
		return false
	}
	if !rowHasIcon(listTop) {
		t.Error("expected pin icon on pinned row")
	}
	if rowHasIcon(listTop + 1) {
		t.Error("did not expect pin icon on unpinned row")
	}
}
