package ui

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/geom"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

func TestLeaderMenuVisibleItemsThreeColumnsGrowRows(t *testing.T) {
	layout := geom.Layout{Width: 80, Height: 24, Menu: geom.Rect{Height: 1}, Footer: geom.Rect{Y: 23, Height: 1}}
	items := make([]LeaderMenuItem, 4)
	if got := len(LeaderMenuVisibleItems(layout, items)); got != 4 {
		t.Fatalf("visible = %d, want 4", got)
	}
	items = make([]LeaderMenuItem, 7)
	if got := len(LeaderMenuVisibleItems(layout, items)); got != 7 {
		t.Fatalf("visible = %d, want 7", got)
	}
}

func TestLeaderMenuContentRowsWithGroupHeaders(t *testing.T) {
	items := []LeaderMenuItem{
		{GroupTitle: "File", GroupColumn: 0},
		{Key: 'c', Label: "Copy", GroupColumn: 0},
		{Key: 'M', Label: "Move", GroupColumn: 0},
		{Key: 'm', Label: "Mkdir", GroupColumn: 0},
		{GroupTitle: "App", GroupColumn: 2},
		{Key: '?', Label: "Help", GroupColumn: 2},
	}
	if got := leaderMenuContentRows(items); got != 4 {
		t.Fatalf("rows = %d, want 4 (max of col0=4 and col2=2)", got)
	}
}

func TestLeaderMenuSplitByColumn(t *testing.T) {
	items := []LeaderMenuItem{
		{GroupTitle: "File", GroupColumn: 0},
		{Key: 'c', Label: "Copy", GroupColumn: 0},
		{GroupTitle: "Selection", GroupColumn: 1},
		{Key: 'g', Label: "Select group", GroupColumn: 1},
		{GroupTitle: "Navigation", GroupColumn: 2},
		{Key: 'h', Label: "History", GroupColumn: 2},
	}
	buckets := leaderMenuSplitByColumn(items)
	if len(buckets[0]) != 2 || len(buckets[1]) != 2 || len(buckets[2]) != 2 {
		t.Fatalf("buckets = %d/%d/%d, want 2/2/2", len(buckets[0]), len(buckets[1]), len(buckets[2]))
	}
}

func TestLeaderMenuIndexForKeyCaseSensitiveWhenConfigured(t *testing.T) {
	items := []LeaderMenuItem{
		{Key: 'f', Label: "Find files"},
		{Key: 'F', Label: "Find duplicates"},
	}
	if i, ok := LeaderMenuIndexForKey(items, 'f'); !ok || i != 0 {
		t.Fatalf("f = %d %v, want 0 true", i, ok)
	}
	if i, ok := LeaderMenuIndexForKey(items, 'F'); !ok || i != 1 {
		t.Fatalf("F = %d %v, want 1 true", i, ok)
	}
	if _, ok := LeaderMenuIndexForKey(items, 'd'); ok {
		t.Fatal("d should not match")
	}
}

func TestLeaderMenuIndexForKeySkipsGroupHeaders(t *testing.T) {
	items := []LeaderMenuItem{
		{GroupTitle: "Tools", GroupColumn: 1},
		{Key: 'f', Label: "Find files", GroupColumn: 1},
		{Key: 'F', Label: "Find duplicates", GroupColumn: 1},
	}
	if i, ok := LeaderMenuIndexForKey(items, 'F'); !ok || i != 1 {
		t.Fatalf("F = %d %v, want action index 1", i, ok)
	}
}

func TestLeaderMenuIndexForKeyCaseInsensitiveForAutoKeys(t *testing.T) {
	items := []LeaderMenuItem{{Label: "git status"}, {Label: "Print working directory"}}
	if i, ok := LeaderMenuIndexForKey(items, 'G'); !ok || i != 0 {
		t.Fatalf("G = %d %v, want 0 true", i, ok)
	}
	if i, ok := LeaderMenuIndexForKey(items, 'p'); !ok || i != 1 {
		t.Fatalf("p = %d %v, want 1 true", i, ok)
	}
}

func TestLeaderMenuAutoKeySkipsLaterPinnedKey(t *testing.T) {
	items := []LeaderMenuItem{{Label: "Test stuff"}, {Key: 't', Label: "Tools"}}
	if got := leaderMenuKeys(items)[0]; got != 's' {
		t.Fatalf("display key 0 = %q, want s", got)
	}
	if got := leaderMenuKeys(items)[1]; got != 't' {
		t.Fatalf("display key 1 = %q, want t", got)
	}
	if i, ok := LeaderMenuIndexForKey(items, 't'); !ok || i != 1 {
		t.Fatalf("t = %d %v, want 1 true", i, ok)
	}
	if i, ok := LeaderMenuIndexForKey(items, 's'); !ok || i != 0 {
		t.Fatalf("s = %d %v, want 0 true", i, ok)
	}
}

func TestLeaderMenuDuplicatePinnedKeyFallsBack(t *testing.T) {
	items := []LeaderMenuItem{{Key: 't', Label: "Tools"}, {Key: 't', Label: "Test stuff"}}
	if got := leaderMenuKeys(items)[0]; got != 't' {
		t.Fatalf("display key 0 = %q, want t", got)
	}
	if got := leaderMenuKeys(items)[1]; got != 's' {
		t.Fatalf("display key 1 = %q, want s (auto fallback, t already pinned)", got)
	}
	if i, ok := LeaderMenuIndexForKey(items, 't'); !ok || i != 0 {
		t.Fatalf("t = %d %v, want 0 true", i, ok)
	}
	if i, ok := LeaderMenuIndexForKey(items, 's'); !ok || i != 1 {
		t.Fatalf("s = %d %v, want 1 true", i, ok)
	}
}

func leaderMenuMacroX(layout geom.Layout, items []LeaderMenuItem, macroCol int) int {
	visible := LeaderMenuVisibleItems(layout, items)
	rect := LeaderMenuRect(layout, leaderMenuContentRows(visible))
	buckets := leaderMenuSplitByColumn(visible)
	showDirectKeys := LeaderMenuShowDirectKeys(layout, items)
	xs, _, _ := leaderMenuGroupedLayout(rect, buckets, showDirectKeys)
	return xs[macroCol]
}

func TestDrawLeaderMenuRendersConfiguredCase(t *testing.T) {
	screen := tcelltest.NewScreen(t, 80, 50)

	layout := geom.Layout{Width: 80, Height: 50, Footer: geom.Rect{Y: 49, Height: 1}}
	state := LeaderMenuState{
		Open: true,
		Items: []LeaderMenuItem{
			{GroupTitle: "Tools", GroupColumn: 1},
			{Key: 'f', Label: "Find files", GroupColumn: 1},
			{Key: 'F', Label: "Find duplicates", GroupColumn: 1},
		},
	}
	DrawLeaderMenu(screen, layout, state, theme.Default())

	wantKeyFG, _, _ := tcellshim.StyleParts(theme.Default().LeaderMenuKey)
	x := leaderMenuMacroX(layout, state.Items, 1)
	mainc, style, _ := screen.Get(x, 46)
	fg, _, _ := tcellshim.StyleParts(style)
	if mainc != "f" || fg != wantKeyFG {
		t.Fatalf("first key at (%d,46) = %q fg=%v, want f", x, mainc, fg)
	}
}

func TestDrawLeaderMenuRendersGroupTitleCyan(t *testing.T) {
	screen := tcelltest.NewScreen(t, 80, 50)

	layout := geom.Layout{Width: 80, Height: 50, Footer: geom.Rect{Y: 49, Height: 1}}
	state := LeaderMenuState{
		Open:  true,
		Items: []LeaderMenuItem{{GroupTitle: "File", GroupColumn: 0}, {Key: 'c', Label: "Copy", GroupColumn: 0}},
	}
	DrawLeaderMenu(screen, layout, state, theme.Default())

	wantFG, _, _ := tcellshim.StyleParts(theme.Default().LeaderMenuGroup)
	x := leaderMenuMacroX(layout, state.Items, 0)
	_, style, _ := screen.Get(x, 46)
	fg, _, _ := tcellshim.StyleParts(style)
	if fg != wantFG {
		t.Fatalf("group fg = %v, want %v", fg, wantFG)
	}
	mainc, _, _ := screen.Get(x, 46)
	if mainc != "F" {
		t.Fatalf("group title start = %q, want F (File)", mainc)
	}
}

func TestDrawLeaderMenuOmitsDirectKeyWhenWidthConstrained(t *testing.T) {
	screen := tcelltest.NewScreen(t, 40, 50)

	items := []LeaderMenuItem{
		{GroupTitle: "File", GroupColumn: 0},
		{Key: 'c', Label: "Copy", GroupColumn: 0, DirectKey: "F5"},
		{GroupTitle: "Tools", GroupColumn: 1},
		{Key: 'f', Label: "Find files", GroupColumn: 1, DirectKey: "C-f"},
	}
	layout := geom.Layout{Width: 40, Height: 50, Footer: geom.Rect{Y: 49, Height: 1}}
	if LeaderMenuShowDirectKeys(layout, items) {
		t.Fatal("expected direct keys suppressed at minimum width")
	}

	state := LeaderMenuState{Open: true, Items: items}
	styles := theme.Default()
	DrawLeaderMenu(screen, layout, state, styles)

	wantArrowFG, _, _ := tcellshim.StyleParts(styles.LeaderMenuArrow)
	x := leaderMenuMacroX(layout, items, 1)
	y := 48
	suffixCol := x + 4 + len("Find files")
	mainc, style, _ := screen.Get(suffixCol+1, y)
	fg, _, _ := tcellshim.StyleParts(style)
	if mainc == "C" && fg == wantArrowFG {
		t.Fatalf("direct key suffix at (%d,%d) should be omitted when width is constrained", suffixCol+1, y)
	}
}

func TestDrawLeaderMenuOmitsDirectKeyWhenEntriesHidden(t *testing.T) {
	screen := tcelltest.NewScreen(t, 80, 8)

	items := []LeaderMenuItem{
		{GroupTitle: "Tools", GroupColumn: 1},
		{Key: 'f', Label: "Find files", GroupColumn: 1, DirectKey: "C-f"},
		{Key: 'F', Label: "Find duplicates", GroupColumn: 1, DirectKey: "C-M-f"},
		{Key: 'C', Label: "Compare panels", GroupColumn: 1, DirectKey: "C-M-c"},
		{Key: 'R', Label: "Run for each", GroupColumn: 1, DirectKey: "C-M-r"},
		{Key: 'x', Label: "Extra one", GroupColumn: 1, DirectKey: "C-x"},
		{Key: 'y', Label: "Extra two", GroupColumn: 1, DirectKey: "C-y"},
	}
	layout := geom.Layout{Width: 80, Height: 8, Footer: geom.Rect{Y: 7, Height: 1}}
	if LeaderMenuHiddenActionCount(layout, items) == 0 {
		t.Fatal("test setup: expected hidden leader menu actions")
	}

	state := LeaderMenuState{Open: true, Items: items}
	styles := theme.Default()
	DrawLeaderMenu(screen, layout, state, styles)

	wantArrowFG, _, _ := tcellshim.StyleParts(styles.LeaderMenuArrow)
	x := leaderMenuMacroX(layout, items, 1)
	y := 2 // group header on row 1, first action on row 2
	suffixCol := x + 4 + len("Find files")
	mainc, style, _ := screen.Get(suffixCol+1, y)
	fg, _, _ := tcellshim.StyleParts(style)
	if mainc == "C" && fg == wantArrowFG {
		t.Fatalf("direct key suffix at (%d,%d) should be omitted when entries are hidden", suffixCol+1, y)
	}
}

func TestDrawLeaderMenuRendersDirectKeySuffix(t *testing.T) {
	screen := tcelltest.NewScreen(t, 80, 50)

	layout := geom.Layout{Width: 80, Height: 50, Footer: geom.Rect{Y: 49, Height: 1}}
	state := LeaderMenuState{
		Open: true,
		Items: []LeaderMenuItem{
			{GroupTitle: "Tools", GroupColumn: 1},
			{Key: 'f', Label: "Find files", GroupColumn: 1, DirectKey: "C-f"},
		},
	}
	styles := theme.Default()
	DrawLeaderMenu(screen, layout, state, styles)

	wantLabelFG, _, _ := tcellshim.StyleParts(styles.LeaderMenuLabel)
	wantArrowFG, _, _ := tcellshim.StyleParts(styles.LeaderMenuArrow)
	x := leaderMenuMacroX(layout, state.Items, 1)
	y := 47           // group header on row above action
	labelCol := x + 4 // key, space, arrow, space
	mainc, style, _ := screen.Get(labelCol, y)
	fg, _, _ := tcellshim.StyleParts(style)
	if mainc != "F" || fg != wantLabelFG {
		t.Fatalf("label start at (%d,%d) = %q fg=%v, want F with label fg", labelCol, y, mainc, fg)
	}
	suffixCol := labelCol + len("Find files")
	mainc, style, _ = screen.Get(suffixCol, y)
	fg, _, _ = tcellshim.StyleParts(style)
	if mainc != " " || fg != wantArrowFG {
		t.Fatalf("suffix space at (%d,%d) = %q fg=%v, want space with arrow fg", suffixCol, y, mainc, fg)
	}
	mainc, style, _ = screen.Get(suffixCol+1, y)
	fg, _, _ = tcellshim.StyleParts(style)
	if mainc != "C" || fg != wantArrowFG {
		t.Fatalf("suffix key at (%d,%d) = %q fg=%v, want C with arrow fg", suffixCol+1, y, mainc, fg)
	}
}

func TestLeaderMenuGroupedLayoutKeepsGapsAndMargins(t *testing.T) {
	items := []LeaderMenuItem{
		{GroupTitle: "File", GroupColumn: 0},
		{Key: 'c', Label: "Copy", GroupColumn: 0},
		{GroupTitle: "Selection", GroupColumn: 1},
		{Key: 'g', Label: "Select group", GroupColumn: 1},
		{GroupTitle: "Tools", GroupColumn: 2},
		{Key: 'f', Label: "Find files", GroupColumn: 2},
		{GroupTitle: "App", GroupColumn: 3},
		{Key: 'q', Label: "Quit", GroupColumn: 3},
	}
	for width := 40; width <= 220; width++ {
		rect := geom.Rect{Width: width, Height: 10}
		xs, widths, _ := leaderMenuGroupedLayout(rect, leaderMenuSplitByColumn(items), false)
		for i := range leaderMenuMacroColumns - 1 {
			if gap := xs[i+1] - (xs[i] + widths[i]); gap < leaderMenuColumnGap || gap > leaderMenuMaxColumnGap {
				t.Fatalf("width %d: gap %d..%d = %d", width, i, i+1, gap)
			}
		}
		last := leaderMenuMacroColumns - 1
		left, right := xs[0]-leaderMenuLeftMargin, width-leaderMenuRightMargin-(xs[last]+widths[last])
		if left < 0 || right < 0 || left-right > 1 || right-left > 1 {
			t.Fatalf("width %d: block not spread or centered between the margins: left %d right %d", width, left, right)
		}
	}
}

func leaderMenuSlotTestItems(cols int) []LeaderMenuItem {
	var items []LeaderMenuItem
	for c := range cols {
		items = append(items,
			LeaderMenuItem{GroupTitle: "Group", GroupColumn: c},
			LeaderMenuItem{Key: rune('a' + c), Label: "Item", GroupColumn: c, DirectKey: "C-M-x"})
	}
	return items
}

// TestLeaderMenuGroupedLayoutMovesSmoothly pins that a one-column resize never moves a column by
// more than a couple of cells, and never back against the resize (no rounding jitter): there is one
// arrangement at every width, not a fallback to jump to. The one width where the direct-key hints
// switch on changes the column widths, so the columns re-flow there.
func TestLeaderMenuGroupedLayoutMovesSmoothly(t *testing.T) {
	for cols := 1; cols <= leaderMenuMacroColumns; cols++ {
		buckets := leaderMenuSplitByColumn(leaderMenuSlotTestItems(cols))
		prev, _, prevDirect := leaderMenuGroupedLayout(geom.Rect{Width: 30, Height: 10}, buckets, true)
		for width := 31; width <= 220; width++ {
			xs, _, direct := leaderMenuGroupedLayout(geom.Rect{Width: width, Height: 10}, buckets, true)
			for c := range cols {
				if d := xs[c] - prev[c]; direct == prevDirect && (d < 0 || d > 2) {
					t.Fatalf("%d columns, width %d: column %d moved %d cells (%d -> %d)", cols, width, c, d, prev[c], xs[c])
				}
			}
			prev, prevDirect = xs, direct
		}
	}
}

// TestLeaderMenuGroupedLayoutUsesOnlyUsedColumns pins that empty macro columns take no room:
// three long columns with direct keys fit where four equal slots would not.
func TestLeaderMenuGroupedLayoutUsesOnlyUsedColumns(t *testing.T) {
	items := []LeaderMenuItem{
		{GroupTitle: "Selected", GroupColumn: 0},
		{Key: 'g', Label: "Go to selected common root", GroupColumn: 0, DirectKey: "C-M-g"},
		{GroupTitle: "File", GroupColumn: 1},
		{Key: 'R', Label: "Run for each", GroupColumn: 1, DirectKey: "C-M-r"},
		{GroupTitle: "App", GroupColumn: 2},
		{Key: 'q', Label: "Quit", GroupColumn: 2, DirectKey: "F10"},
	}
	layout := geom.Layout{Width: 100, Height: 30, Footer: geom.Rect{Y: 29, Height: 1}}
	if !LeaderMenuShowDirectKeys(layout, items) {
		t.Fatal("direct keys dropped at width 100, where all three columns fit with them")
	}
	rect := LeaderMenuRect(layout, leaderMenuContentRows(items))
	xs, widths, direct := leaderMenuGroupedLayout(rect, leaderMenuSplitByColumn(items), true)
	if !direct || widths[0] != leaderMenuCellWidth("Go to selected common root", "C-M-g") {
		t.Fatalf("direct %v widths %v, want natural widths with direct keys", direct, widths[:3])
	}
	if xs[1] < xs[0]+widths[0]+leaderMenuColumnGap || xs[2] < xs[1]+widths[1]+leaderMenuColumnGap {
		t.Fatalf("columns overlap: xs %v widths %v", xs[:3], widths[:3])
	}
}

// TestLeaderMenuGroupedLayoutNarrowDropsKeysThenTruncates pins the fallbacks: direct keys go first,
// then the widest columns are capped, and the columns never overlap.
func TestLeaderMenuGroupedLayoutNarrowDropsKeysThenTruncates(t *testing.T) {
	items := []LeaderMenuItem{
		{GroupTitle: "Group", GroupColumn: 0},
		{Key: 'a', Label: "A rather long item label", GroupColumn: 0, DirectKey: "C-M-a"},
		{GroupTitle: "Other", GroupColumn: 1},
		{Key: 'b', Label: "Short", GroupColumn: 1, DirectKey: "C-M-b"},
	}
	buckets := leaderMenuSplitByColumn(items)
	natural := leaderMenuCellWidth("A rather long item label", "")
	if _, w, direct := leaderMenuGroupedLayout(geom.Rect{Width: 50, Height: 10}, buckets, true); direct || w[0] != natural {
		t.Fatalf("width 50: direct %v width %d, want keys dropped and natural width %d", direct, w[0], natural)
	}
	xs, w, _ := leaderMenuGroupedLayout(geom.Rect{Width: 36, Height: 10}, buckets, true)
	if w[0] >= natural || w[1] != leaderMenuCellWidth("Short", "") {
		t.Fatalf("width 36: widths %v, want the long column capped and the short one natural", w[:2])
	}
	if xs[0]+w[0]+leaderMenuColumnGap > xs[1] || xs[1]+w[1] > 36-leaderMenuRightMargin {
		t.Fatalf("width 36: xs %v widths %v overlap or overflow", xs[:2], w[:2])
	}
}

func TestDrawLeaderMenuRendersQuestionMarkHelp(t *testing.T) {
	screen := tcelltest.NewScreen(t, 80, 50)

	layout := geom.Layout{Width: 80, Height: 50, Footer: geom.Rect{Y: 49, Height: 1}}
	state := LeaderMenuState{
		Open:  true,
		Items: []LeaderMenuItem{{GroupTitle: "App", GroupColumn: 2}, {Key: '?', Label: "Help", GroupColumn: 2}},
	}
	DrawLeaderMenu(screen, layout, state, theme.Default())

	x := leaderMenuMacroX(layout, state.Items, 2)
	mainc, _, _ := screen.Get(x, 47)
	if mainc != "?" {
		t.Fatalf("help key = %q, want ?", mainc)
	}
}

// TestLeaderMenuActionAtMatchesDrawnCells clicks each drawn label, flat and grouped.
func TestLeaderMenuActionAtMatchesDrawnCells(t *testing.T) {
	layout := geom.Layout{Width: 80, Height: 24, Menu: geom.Rect{Height: 1}, Footer: geom.Rect{Y: 23, Height: 1}}
	flat := []LeaderMenuItem{{Label: "Harbor"}, {Label: "Meadow"}, {Label: "Lantern"}, {Label: "Velvet"}, {Label: "Copper"}}
	grouped := []LeaderMenuItem{
		{GroupTitle: "Garden", GroupColumn: 0},
		{Key: 'w', Label: "Walnut", GroupColumn: 0},
		{Key: 'p', Label: "Pepper", GroupColumn: 0},
		{GroupTitle: "Orchid", GroupColumn: 2},
		{Key: 'v', Label: "Violin", GroupColumn: 2},
	}
	for name, items := range map[string][]LeaderMenuItem{"flat": flat, "grouped": grouped} {
		state := LeaderMenuState{Open: true, Items: items}
		screen := tcelltest.NewScreen(t, 80, 24)
		DrawLeaderMenu(screen, layout, state, theme.Default())
		action := 0
		for _, it := range items {
			if it.GroupTitle != "" {
				x, y := findScreenText(t, screen, it.GroupTitle)
				if got, inside := LeaderMenuActionAt(layout, state, x, y); got != -1 || !inside {
					t.Errorf("%s: header %q hit = %d,%v want -1,true", name, it.GroupTitle, got, inside)
				}
				continue
			}
			x, y := findScreenText(t, screen, it.Label)
			if got, _ := LeaderMenuActionAt(layout, state, x, y); got != action {
				t.Errorf("%s: %q hit = %d want %d", name, it.Label, got, action)
			}
			action++
		}
		if _, inside := LeaderMenuActionAt(layout, state, 5, 2); inside {
			t.Errorf("%s: row 2 is above the strip", name)
		}
		screen.Fini()
	}
}

func findScreenText(t *testing.T, screen tcell.Screen, text string) (int, int) {
	t.Helper()
	w, h := screen.Size()
	want := []rune(text)
	for y := 0; y < h; y++ {
		row := []rune(tcelltest.TextAt(screen, 0, y, w))
		for x := 0; x+len(want) <= len(row); x++ {
			if string(row[x:x+len(want)]) == text {
				return x, y
			}
		}
	}
	t.Fatalf("%q not drawn", text)
	return 0, 0
}

func legendTestState() LeaderMenuState {
	return LeaderMenuState{
		Open: true,
		Items: []LeaderMenuItem{
			{GroupTitle: "Tools", GroupColumn: 0},
			{Key: 'a', Label: "Alpha", GroupColumn: 0},
			{Key: 'b', Label: "Bravo", GroupColumn: 0},
		},
		Legend: []primitive.LegendItem{
			{Icon: "=", Style: tcell.StyleDefault.Foreground(color.Green), Label: "indexed"},
			{Icon: "~", Style: tcell.StyleDefault.Foreground(color.Yellow), Label: "changed"},
			{Icon: "+", Style: tcell.StyleDefault.Foreground(color.Red), Label: "not in index"},
		},
	}
}

func legendRowText(screen tcell.Screen, y, w int) string {
	s := ""
	for x := 0; x < w; x++ {
		c, _, _ := screen.Get(x, y)
		s += c
	}
	return s
}

func TestDrawLeaderMenuLegendDrawsAndWraps(t *testing.T) {
	screen := tcelltest.NewScreen(t, 80, 30)
	state := legendTestState()

	wide := geom.Layout{Width: 80, Height: 30, Footer: geom.Rect{Y: 29, Height: 1}}
	rect, _, lines, ok := leaderMenuPlacement(wide, state)
	if !ok || len(lines) != 1 {
		t.Fatalf("wide: ok=%v lines=%v, want one legend line", ok, lines)
	}
	// margin + 3 item rows (header, a, b) ... grouped column = 3 rows, + blank + legend + margin.
	if want := 2 + 3 + 1 + 1; rect.Height != want {
		t.Fatalf("wide height = %d, want %d", rect.Height, want)
	}
	DrawLeaderMenu(screen, wide, state, theme.Default())
	row := legendRowText(screen, rect.Y+rect.Height-2, 80)
	if !strings.Contains(row, "= indexed") || !strings.Contains(row, "~ changed") || !strings.Contains(row, "+ not in index") {
		t.Fatalf("legend row = %q", row)
	}
	lineW := 0
	for _, it := range state.Legend {
		lineW += it.Width()
	}
	lineW += primitive.LegendGap * (len(state.Legend) - 1)
	right := rect.X + rect.Width - leaderMenuRightMargin
	if want := rect.X + leaderMenuLeftMargin + (right-rect.X-leaderMenuLeftMargin-lineW)/2; strings.Index(row, "=") != want {
		t.Fatalf("legend starts at %d, want centered at %d", strings.Index(row, "="), want)
	}
	_, st, _ := screen.Get(strings.Index(row, "="), rect.Y+rect.Height-2)
	if fg, _, _ := tcellshim.StyleParts(st); fg != color.Green {
		t.Fatalf("icon fg = %v, want green", fg)
	}

	narrow := geom.Layout{Width: 30, Height: 30, Footer: geom.Rect{Y: 29, Height: 1}}
	nrect, _, nlines, ok := leaderMenuPlacement(narrow, state)
	if !ok || len(nlines) < 2 {
		t.Fatalf("narrow: ok=%v lines=%v, want wrapped legend", ok, nlines)
	}
	if nrect.Height != 2+3+1+len(nlines) {
		t.Fatalf("narrow height = %d", nrect.Height)
	}
	screen.Clear()
	DrawLeaderMenu(screen, narrow, state, theme.Default())
	for y := 0; y < 30; y++ {
		if r := legendRowText(screen, y, 80); strings.TrimSpace(r[30:]) != "" {
			t.Fatalf("row %d painted outside the strip: %q", y, r)
		}
	}

	state.Legend = nil
	if r2, _, _, _ := leaderMenuPlacement(wide, state); r2.Height != 2+3 {
		t.Fatalf("no legend height = %d", r2.Height)
	}
}

func TestLeaderMenuActionAtIgnoresLegend(t *testing.T) {
	layout := geom.Layout{Width: 80, Height: 30, Footer: geom.Rect{Y: 29, Height: 1}}
	state := legendTestState()
	rect, visible, lines, _ := leaderMenuPlacement(layout, state)
	for _, c := range leaderMenuCells(rect, visible, false) {
		if c.Action < 0 {
			continue
		}
		if got, in := LeaderMenuActionAt(layout, state, c.X, c.Y); !in || got != c.Action {
			t.Fatalf("cell action %d at (%d,%d) = %d %v", c.Action, c.X, c.Y, got, in)
		}
	}
	legendY := rect.Y + rect.Height - 1 - len(lines)
	if got, in := LeaderMenuActionAt(layout, state, leaderMenuLeftMargin, legendY); !in || got != -1 {
		t.Fatalf("legend click = %d %v, want -1 true", got, in)
	}
}

func TestDrawLeaderMenuHoverPaintsCell(t *testing.T) {
	layout := geom.Layout{Width: 80, Height: 24, Menu: geom.Rect{Height: 1}, Footer: geom.Rect{Y: 23, Height: 1}}
	items := []LeaderMenuItem{{Label: "Harbor"}, {Label: "Meadow"}}
	state := LeaderMenuState{Open: true, Items: items, Hover: LeaderMenuHover{Active: true, Action: 1}}
	screen := tcelltest.NewScreen(t, 80, 24)
	styles := theme.Default()
	DrawLeaderMenu(screen, layout, state, styles)
	_, hoverBG, _ := tcellshim.StyleParts(styles.LeaderMenuHover)
	rect, visible, _, _ := leaderMenuPlacement(layout, state)
	for _, cell := range leaderMenuCells(rect, visible, false) {
		for x := cell.X; x < cell.X+cell.Width; x++ {
			_, st, _ := screen.Get(x, cell.Y)
			_, bg, _ := tcellshim.StyleParts(st)
			if hovered := cell.Action == 1; hovered != (bg == hoverBG) {
				t.Fatalf("action %d cell x=%d bg=%v hover bg=%v", cell.Action, x, bg, hoverBG)
			}
		}
	}
}

func bottomRowTestItems() []LeaderMenuItem {
	return []LeaderMenuItem{
		{GroupTitle: "Garden", GroupColumn: 0},
		{Key: 'w', Label: "Walnut", GroupColumn: 0},
		{Key: 'p', Label: "Pepper", GroupColumn: 0},
		{GroupTitle: "Orchid", GroupColumn: 3},
		{Key: 'v', Label: "Violin", GroupColumn: 3},
		{Key: 'h', Label: "Harbor", GroupColumn: 0, Bottom: true},
		{Key: 'm', Label: "Meadow", GroupColumn: 1, Bottom: true},
		{Key: 'l', Label: "Lantern", GroupColumn: 2, Bottom: true},
		{Key: 'c', Label: "Copper", GroupColumn: 3, Bottom: true},
	}
}

func TestLeaderMenuBottomRowLayoutAndHitTest(t *testing.T) {
	layout := geom.Layout{Width: 80, Height: 24, Menu: geom.Rect{Height: 1}, Footer: geom.Rect{Y: 23, Height: 1}}
	items := bottomRowTestItems()
	if got := leaderMenuContentRows(items); got != 5 {
		t.Fatalf("rows = %d, want 5 (3 regular + blank + bottom)", got)
	}
	state := LeaderMenuState{Open: true, Items: items}
	screen := tcelltest.NewScreen(t, 80, 24)
	DrawLeaderMenu(screen, layout, state, theme.Default())
	_, pepperY := findScreenText(t, screen, "Pepper")
	xs := make([]int, 0, 4)
	action := 0
	for _, it := range items {
		if it.GroupTitle != "" {
			continue
		}
		x, y := findScreenText(t, screen, it.Label)
		if it.Bottom {
			xs = append(xs, x)
			if y != pepperY+2 {
				t.Errorf("%q row = %d, want %d (one blank row below the last regular row)", it.Label, y, pepperY+2)
			}
		}
		if got, _ := LeaderMenuActionAt(layout, state, x, y); got != action {
			t.Errorf("%q hit = %d want %d", it.Label, got, action)
		}
		action++
	}
	if x, _ := findScreenText(t, screen, "Garden"); x != xs[0]-leaderMenuCellPrefix {
		t.Errorf("column 0 group x = %d, bottom label x = %d", x, xs[0])
	}
	for i := 1; i < len(xs); i++ {
		if xs[i] <= xs[i-1] {
			t.Errorf("bottom xs not increasing: %v", xs)
		}
	}
	// The group title and the bottom-row label share their column's x.
	if x, _ := findScreenText(t, screen, "Orchid"); x != xs[3]-leaderMenuCellPrefix {
		t.Errorf("column 3 group x = %d, bottom label x = %d", x, xs[3])
	}
}

func TestLeaderMenuBottomRowDroppedWhenTooShort(t *testing.T) {
	items := bottomRowTestItems()
	// 3 content rows fit the regular rows (header + 2 items) but not the blank + bottom rows.
	layout := geom.Layout{Width: 80, Height: 7, Menu: geom.Rect{Height: 1}, Footer: geom.Rect{Y: 6, Height: 1}}
	if got := leaderMenuMaxContentRows(layout); got != 3 {
		t.Fatalf("max rows = %d, want 3", got)
	}
	visible := LeaderMenuVisibleItems(layout, items)
	for _, it := range visible {
		if it.Bottom {
			t.Fatalf("bottom row must be dropped: %+v", visible)
		}
	}
	if len(visible) != 5 {
		t.Fatalf("visible = %d, want 5", len(visible))
	}
}
