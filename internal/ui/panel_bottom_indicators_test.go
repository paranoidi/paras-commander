package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/theme"
)

func TestCollectPanelBottomIndicatorsOrder(t *testing.T) {
	t.Parallel()
	ctx := PanelBottomIndicatorContext{
		PanelID:                PrimaryPanel,
		SelectedBottomHint:     true,
		QuickViewDriverPanelID: -1,
		State: panel.State{
			Path:            pathloc.MustParse("/tmp"),
			GitignoreActive: true,
		},
		Styles: theme.Default(),
	}
	got := collectPanelBottomIndicators(ctx)
	var nonEnd []panelBottomIndicatorSegment
	for _, seg := range got {
		if seg.Edge != PanelBottomEdgeEnd {
			nonEnd = append(nonEnd, seg)
		}
	}
	if len(nonEnd) != 2 {
		t.Fatalf("len = %d, want 2 (start + physical left)", len(nonEnd))
	}
	got = nonEnd
	if got[0].ID != PanelBottomIndicatorSelected || got[0].Edge != PanelBottomEdgeStart {
		t.Fatalf("first = %+v, want selections on start edge", got[0])
	}
	if got[1].ID != PanelBottomIndicatorGitignore || got[1].Edge != PanelBottomEdgePhysicalLeft {
		t.Fatalf("second = %+v, want gitignore on physical left", got[1])
	}
}

func TestPanelBottomIndicatorStyleHonorsGitignoreAndDotfilesTheme(t *testing.T) {
	t.Parallel()
	status := tcell.StyleDefault.Foreground(tcell.ColorRed)
	frame := tcell.StyleDefault.Foreground(tcell.ColorBlue)
	styles := theme.Default()
	styles.PanelStatusGitignore = status
	styles.PanelStatusDotfilesHidden = status
	styles.PanelActiveFrame = frame
	styles.PanelInactiveFrame = frame
	ctx := PanelBottomIndicatorContext{
		FileListActive: true,
		BorderStyle:    frame,
		Styles:         styles,
	}
	if got := panelBottomIndicatorStyle(ctx, PanelBottomIndicatorGitignore); got != status {
		t.Fatalf("gitignore style = %v, want status %v (not frame %v)", got, status, frame)
	}
	if got := panelBottomIndicatorStyle(ctx, PanelBottomIndicatorDotfilesHidden); got != status {
		t.Fatalf("dotfiles_hidden style = %v, want status %v (not frame %v)", got, status, frame)
	}
}

func TestPanelBottomIndicatorStyleUsesThemeAndFrame(t *testing.T) {
	t.Parallel()
	styles := theme.Default()
	frame := styles.PanelActiveFrame
	ctx := PanelBottomIndicatorContext{
		FileListActive: true,
		BorderStyle:    frame,
		Styles:         styles,
	}
	wantSel := styles.PanelBottomIndicator(theme.PanelBottomIndicatorKeySelected, true, false)
	if got := panelBottomIndicatorStyle(ctx, PanelBottomIndicatorSelected); got != wantSel {
		t.Fatalf("selections style = %v, want %v", got, wantSel)
	}
	wantGit := styles.PanelBottomIndicator(theme.PanelBottomIndicatorKeyGitignore, true, false)
	if got := panelBottomIndicatorStyle(ctx, PanelBottomIndicatorGitignore); got != wantGit {
		t.Fatalf("gitignore style = %v, want %v", got, wantGit)
	}
}

func TestCollectPanelBottomIndicatorsDotfilesHiddenVisible(t *testing.T) {
	t.Parallel()
	styles := theme.Default()
	ctx := PanelBottomIndicatorContext{
		PanelID:                PrimaryPanel,
		QuickViewDriverPanelID: -1,
		State: panel.State{
			Path:                 pathloc.MustParse("/tmp"),
			DotfilesHiddenActive: true,
		},
		Styles: styles,
	}
	got := collectPanelBottomIndicators(ctx)
	var physical []panelBottomIndicatorSegment
	for _, seg := range got {
		if seg.Edge == PanelBottomEdgePhysicalLeft {
			physical = append(physical, seg)
		}
	}
	if len(physical) != 1 || physical[0].ID != PanelBottomIndicatorDotfilesHidden {
		t.Fatalf("physical = %+v, want dotfiles_hidden only", physical)
	}
	want := " " + styles.IconHiddenDotfiles() + " "
	if physical[0].Label != want {
		t.Fatalf("label = %q, want %q", physical[0].Label, want)
	}
}

func TestCollectPanelBottomIndicatorsStashAfterGitignore(t *testing.T) {
	t.Parallel()
	ctx := PanelBottomIndicatorContext{
		PanelID:                PrimaryPanel,
		QuickViewDriverPanelID: -1,
		State: panel.State{
			Path:                 pathloc.MustParse("/tmp"),
			GitignoreActive:      true,
			DotfilesHiddenActive: true,
			SelectionStashPaths:  []string{"/tmp/a.txt"},
		},
		Styles: theme.Default(),
	}
	got := collectPanelBottomIndicators(ctx)
	var physical []panelBottomIndicatorSegment
	for _, seg := range got {
		if seg.Edge == PanelBottomEdgePhysicalLeft {
			physical = append(physical, seg)
		}
	}
	if len(physical) != 3 {
		t.Fatalf("len = %d, want dotfiles_hidden + gitignore + stash", len(physical))
	}
	got = physical
	if got[0].ID != PanelBottomIndicatorDotfilesHidden || got[1].ID != PanelBottomIndicatorGitignore || got[2].ID != PanelBottomIndicatorStash {
		t.Fatalf("order = %+v, want dotfiles_hidden then gitignore then stash", got)
	}
	if got[1].Label == "" || got[1].Label[0] != ' ' {
		t.Fatalf("stash label = %q", got[1].Label)
	}
}

func TestCollectPanelBottomIndicatorsJobWriteVisible(t *testing.T) {
	t.Parallel()
	styles := theme.Default()
	ctx := PanelBottomIndicatorContext{
		PanelID:                PrimaryPanel,
		QuickViewDriverPanelID: -1,
		State:                  panel.State{Path: pathloc.MustParse("/tmp")},
		Styles:                 styles,
		JobWriteMark:           true,
		JobWriteStatus:         "running",
	}
	got := collectPanelBottomIndicators(ctx)
	var seg *panelBottomIndicatorSegment
	for i := range got {
		if got[i].ID == PanelBottomIndicatorJobWrite {
			seg = &got[i]
		}
	}
	if seg == nil {
		t.Fatal("job_write segment not present when JobWriteMark is true")
	}
	if seg.Edge != PanelBottomEdgePhysicalRight {
		t.Fatalf("job_write edge = %v, want PhysicalRight", seg.Edge)
	}
	wantLabel := " " + string(styles.IconFilelistJob()) + " "
	if seg.Label != wantLabel {
		t.Fatalf("label = %q, want %q", seg.Label, wantLabel)
	}
}

func TestPanelBottomIndicatorRegistryIncludesEndEdgeIndicators(t *testing.T) {
	t.Parallel()
	var hasSync, hasQuickView, hasOther, hasJobWrite bool
	for _, spec := range panelBottomIndicatorRegistry {
		switch spec.ID {
		case PanelBottomIndicatorSync:
			hasSync = spec.Edge == PanelBottomEdgeEnd
		case PanelBottomIndicatorQuickView:
			hasQuickView = spec.Edge == PanelBottomEdgeEnd
		case PanelBottomIndicatorOtherPanel:
			hasOther = spec.Edge == PanelBottomEdgeEnd
		case PanelBottomIndicatorJobWrite:
			hasJobWrite = spec.Edge == PanelBottomEdgePhysicalRight
		}
	}
	if !hasSync || !hasQuickView || !hasOther {
		t.Fatalf("registry end edge: sync=%v quick_view=%v other_panel=%v", hasSync, hasQuickView, hasOther)
	}
	if !hasJobWrite {
		t.Fatal("job_write must be on PhysicalRight")
	}
}

func TestDrawPanelBottomIndicatorsJobWriteOnPhysicalRight(t *testing.T) {
	t.Parallel()
	styles := theme.Default()
	icon := styles.IconFilelistJob()
	label := " " + string(icon) + " "
	labelW := len([]rune(label))

	for _, panelID := range []int{PrimaryPanel, SecondaryPanel} {
		t.Run(fmt.Sprintf("panel_%d", panelID), func(t *testing.T) {
			screen := tcell.NewSimulationScreen("UTF-8")
			if err := screen.Init(); err != nil {
				t.Fatalf("Init: %v", err)
			}
			defer screen.Fini()
			const width, height = 40, 8
			screen.SetSize(width, height)
			rect := Rect{X: 0, Y: 0, Width: width, Height: height}
			ctx := PanelBottomIndicatorContext{
				PanelID:                panelID,
				SyncDriverPanelID:      -1,
				QuickViewDriverPanelID: -1,
				State:                  panel.State{Path: pathloc.MustParse("/tmp")},
				Styles:                 styles,
				BorderStyle:            styles.PanelActiveFrame,
				JobWriteMark:           true,
				JobWriteStatus:         "running",
				SplitOrientation:       SplitHorizontal,
			}
			finalizeBottomCtx(rect, &ctx)
			drawPanelBottomIndicators(screen, rect, ctx)

			bottomY := height - 1
			lastIn := width - 2
			row := tcelltest.TextAt(screen, 1, bottomY, width-2)
			idx := strings.LastIndex(row, label)
			if idx < 0 {
				t.Fatalf("panel %d bottom = %q, want job_write label %q on physical right", panelID, row, label)
			}
			// idx is relative to TextAt start at column 1; glyph should end at lastIn.
			rightmost := 1 + idx + labelW - 1
			if rightmost != lastIn {
				t.Fatalf("panel %d job_write ends at col %d, want lastIn %d (row=%q)", panelID, rightmost, lastIn, row)
			}
		})
	}
}

func entryCountTestState(files, dirs int, words ...string) panel.State {
	entries := []localfs.Entry{{Name: "..", Type: localfs.EntryDirectory}}
	for i := 0; i < dirs; i++ {
		entries = append(entries, localfs.Entry{Name: "dir" + words[i%len(words)], Type: localfs.EntryDirectory})
	}
	for i := 0; i < files; i++ {
		entries = append(entries, localfs.Entry{Name: "file" + words[i%len(words)], Type: localfs.EntryFile})
	}
	return panel.State{Path: pathloc.MustParse("/tmp"), Entries: entries}
}

// entryCountBottomRow draws the bottom row of a panel and returns it (interior columns only).
func entryCountBottomRow(t *testing.T, width int, panelID int, mutate func(*PanelBottomIndicatorContext)) string {
	t.Helper()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer screen.Fini()
	const height = 8
	screen.SetSize(width, height)
	styles := theme.Default()
	rect := Rect{X: 0, Y: 0, Width: width, Height: height}
	primitive.Box(screen, primitive.Rect(rect), styles.PanelActiveFrame, primitive.SharpBorder)
	ctx := PanelBottomIndicatorContext{
		PanelID:                panelID,
		SyncDriverPanelID:      -1,
		QuickViewDriverPanelID: -1,
		State:                  entryCountTestState(3, 2, "harbor", "willow"),
		Styles:                 styles,
		BorderStyle:            styles.PanelActiveFrame,
		SplitOrientation:       SplitHorizontal,
	}
	ctx.EntryCounts = true
	if mutate != nil {
		mutate(&ctx)
	}
	finalizeBottomCtx(rect, &ctx)
	drawPanelBottomIndicators(screen, rect, ctx)
	return tcelltest.TextAt(screen, 1, height-1, width-2)
}

func TestEntryCountLabel(t *testing.T) {
	t.Parallel()
	styles := theme.Default()
	for _, tc := range []struct {
		files, dirs int
		want        string
	}{
		{3, 2, " 3f 2d "},
		{4, 0, " 4f "},
		{0, 5, " 5d "},
		{0, 0, ""},
	} {
		ctx := PanelBottomIndicatorContext{State: entryCountTestState(tc.files, tc.dirs, "meadow"), Styles: styles}
		if got := panelBottomIndicatorLabel(PanelBottomIndicatorEntryCount, ctx); got != tc.want {
			t.Errorf("counts %d/%d = %q, want %q", tc.files, tc.dirs, got, tc.want)
		}
	}
}

func TestEntryCountHiddenWhileListingPending(t *testing.T) {
	t.Parallel()
	ctx := PanelBottomIndicatorContext{State: entryCountTestState(3, 2, "meadow"), Styles: theme.Default(), EntryCounts: true}
	if !panelBottomIndicatorVisible(PanelBottomIndicatorEntryCount, ctx) {
		t.Fatal("count hidden without a pending load")
	}
	ctx.State.ListingPending = true
	ctx.State.ListingPendingPath = ctx.State.Path.String() + "/orchard"
	if panelBottomIndicatorVisible(PanelBottomIndicatorEntryCount, ctx) {
		t.Fatal("count shown while a navigation is pending")
	}
	ctx.State.ListingPendingPath = ctx.State.Path.String()
	if !panelBottomIndicatorVisible(PanelBottomIndicatorEntryCount, ctx) {
		t.Fatal("count hidden during a same-directory reload")
	}
}

func TestEntryCountLeftmostInRightSlot(t *testing.T) {
	t.Parallel()
	styles := theme.Default()
	label := " 3f 2d "
	syncPrimary := panelSyncIndicatorLabel(PrimaryPanel, SplitHorizontal)

	row := entryCountBottomRow(t, 60, PrimaryPanel, func(c *PanelBottomIndicatorContext) { c.SyncDriverPanelID = PrimaryPanel })
	if !strings.HasSuffix(row, "─"+label+"─"+syncPrimary) {
		t.Fatalf("primary bottom = %q, want a dash, the count, a dash, then sync %q", row, syncPrimary)
	}

	row = entryCountBottomRow(t, 60, SecondaryPanel, func(c *PanelBottomIndicatorContext) {
		c.SelectedBottomHint = true
		c.JobWriteMark, c.JobWriteStatus = true, "running"
	})
	tail := "─" + label + "─" + panelSelectedChromePadded + "─" + " " + string(styles.IconFilelistJob()) + " "
	if !strings.HasSuffix(row, tail) {
		t.Fatalf("secondary bottom = %q, want it to end with %q (count left of Selected hint)", row, tail)
	}
}

func TestEntryCountOmitted(t *testing.T) {
	t.Parallel()
	styles := theme.Default()
	f := styles.IconCountFiles()
	if row := entryCountBottomRow(t, 60, PrimaryPanel, func(c *PanelBottomIndicatorContext) { c.EntryCounts = false }); strings.Contains(row, f) {
		t.Fatalf("config off: bottom = %q, want no count", row)
	}
	if row := entryCountBottomRow(t, 60, PrimaryPanel, func(c *PanelBottomIndicatorContext) {
		c.State = entryCountTestState(0, 0, "meadow")
	}); strings.Contains(row, f) || strings.Contains(row, styles.IconCountFolders()) {
		t.Fatalf("zero entries: bottom = %q, want no count", row)
	}
	// Narrow: sync (8 cols) leaves no room for the 9-col count plus a dash in a 16-col panel.
	if row := entryCountBottomRow(t, 16, PrimaryPanel, func(c *PanelBottomIndicatorContext) { c.SyncDriverPanelID = PrimaryPanel }); strings.Contains(row, f) {
		t.Fatalf("narrow panel: bottom = %q, want count dropped", row)
	}
	// Wide enough for sync alone but not sync + count.
	w := len([]rune(panelSyncIndicatorLabel(PrimaryPanel, SplitHorizontal))) + 2 + 2
	if row := entryCountBottomRow(t, w, PrimaryPanel, func(c *PanelBottomIndicatorContext) { c.SyncDriverPanelID = PrimaryPanel }); strings.Contains(row, f) || !strings.Contains(row, "Sync") {
		t.Fatalf("width %d: bottom = %q, want sync kept and count dropped", w, row)
	}
}

// layoutTestCtx is a context with every kind of segment visible for the panel.
func layoutTestCtx(panelID int, orientation SplitOrientation) PanelBottomIndicatorContext {
	styles := theme.Default()
	state := entryCountTestState(3, 2, "harbor", "willow")
	state.GitignoreActive = true
	state.DotfilesHiddenActive = true
	return PanelBottomIndicatorContext{
		PanelID:                panelID,
		State:                  state,
		SelectedBottomHint:     true,
		SyncDriverPanelID:      panelID,
		QuickViewDriverPanelID: -1,
		Styles:                 styles,
		BorderStyle:            styles.PanelActiveFrame,
		SplitOrientation:       orientation,
		JobWriteMark:           true,
		JobWriteStatus:         "running",
		EntryCounts:            true,
	}
}

// layoutCells maps each bottom-row column to the placed segment (or -1) holding it, failing the
// test when two segments overlap or one leaves the interior.
func layoutCells(t *testing.T, rect Rect, lay panelBottomLayout) map[int]PanelBottomIndicatorID {
	t.Helper()
	cells := map[int]PanelBottomIndicatorID{}
	for _, p := range lay.Placed {
		if p.Y != rect.Y+rect.Height-1 {
			continue
		}
		w := len([]rune(p.Seg.Label))
		if p.X < rect.X+1 || p.X+w-1 > rect.X+rect.Width-2 {
			t.Fatalf("%s at %d..%d leaves the interior of %+v", p.Seg.ID, p.X, p.X+w-1, rect)
		}
		for x := p.X; x < p.X+w; x++ {
			if prev, dup := cells[x]; dup {
				t.Fatalf("column %d held by both %s and %s", x, prev, p.Seg.ID)
			}
			cells[x] = p.Seg.ID
		}
	}
	return cells
}

func TestLayoutPanelBottomClusters(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name        string
		panelID     int
		orientation SplitOrientation
		wantOrder   []PanelBottomIndicatorID // left to right on the bottom row
		wantTopSync bool
	}{
		{"primary horizontal", PrimaryPanel, SplitHorizontal, []PanelBottomIndicatorID{
			PanelBottomIndicatorSelected, PanelBottomIndicatorDotfilesHidden, PanelBottomIndicatorGitignore,
			PanelBottomIndicatorEntryCount, PanelBottomIndicatorSync, PanelBottomIndicatorJobWrite}, false},
		{"primary vertical", PrimaryPanel, SplitVertical, []PanelBottomIndicatorID{
			PanelBottomIndicatorSelected, PanelBottomIndicatorDotfilesHidden, PanelBottomIndicatorGitignore,
			PanelBottomIndicatorEntryCount, PanelBottomIndicatorSync, PanelBottomIndicatorJobWrite}, false},
		{"secondary horizontal", SecondaryPanel, SplitHorizontal, []PanelBottomIndicatorID{
			PanelBottomIndicatorSync, PanelBottomIndicatorDotfilesHidden, PanelBottomIndicatorGitignore,
			PanelBottomIndicatorEntryCount, PanelBottomIndicatorSelected, PanelBottomIndicatorJobWrite}, false},
		{"secondary vertical", SecondaryPanel, SplitVertical, []PanelBottomIndicatorID{
			PanelBottomIndicatorDotfilesHidden, PanelBottomIndicatorGitignore,
			PanelBottomIndicatorEntryCount, PanelBottomIndicatorSelected, PanelBottomIndicatorJobWrite}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rect := Rect{X: 5, Y: 2, Width: 90, Height: 8}
			lay := layoutPanelBottom(rect, layoutTestCtx(tc.panelID, tc.orientation))
			cells := layoutCells(t, rect, lay)
			var got []PanelBottomIndicatorID
			for x := rect.X + 1; x <= rect.X+rect.Width-2; x++ {
				if id, ok := cells[x]; ok && (len(got) == 0 || got[len(got)-1] != id) {
					got = append(got, id)
				}
			}
			if fmt.Sprint(got) != fmt.Sprint(tc.wantOrder) {
				t.Fatalf("bottom row order = %v, want %v", got, tc.wantOrder)
			}
			var topSync bool
			for _, p := range lay.Placed {
				if p.Seg.ID == PanelBottomIndicatorSync && p.Y == rect.Y {
					topSync = true
				}
			}
			if topSync != tc.wantTopSync {
				t.Fatalf("sync on top row = %v, want %v", topSync, tc.wantTopSync)
			}
		})
	}
}

// Secondary on a horizontal split paints Sync (End) and the PhysicalLeft chain from the same
// corner; they must sit side by side rather than overlap.
func TestSecondaryHorizontalSyncAndGitignoreDoNotOverlap(t *testing.T) {
	t.Parallel()
	row := entryCountBottomRow(t, 60, SecondaryPanel, func(c *PanelBottomIndicatorContext) {
		c.SyncDriverPanelID = SecondaryPanel
		c.State.GitignoreActive = true
		c.EntryCounts = false
	})
	want := panelSyncIndicatorLabel(SecondaryPanel, SplitHorizontal) + "─" + panelGitignoreChromePadded
	if !strings.HasPrefix(row, want) {
		t.Fatalf("bottom = %q, want it to start with %q", row, want)
	}
}

// The entry count drops before any other segment as the panel narrows, and every width stays
// overlap free.
func TestLayoutPanelBottomDropsEntryCountFirst(t *testing.T) {
	t.Parallel()
	for _, panelID := range []int{PrimaryPanel, SecondaryPanel} {
		for _, orientation := range []SplitOrientation{SplitHorizontal, SplitVertical} {
			full := layoutTestCtx(panelID, orientation)
			countDroppedAlone := false
			for width := 120; width >= 5; width-- {
				rect := Rect{Width: width, Height: 8}
				lay := layoutPanelBottom(rect, full)
				layoutCells(t, rect, lay)
				placed := map[PanelBottomIndicatorID]bool{}
				for _, p := range lay.Placed {
					placed[p.Seg.ID] = true
				}
				missing := 0
				for _, seg := range collectPanelBottomIndicators(full) {
					if !placed[seg.ID] {
						missing++
					}
				}
				if !placed[PanelBottomIndicatorEntryCount] && missing == 1 {
					countDroppedAlone = true
				}
				if placed[PanelBottomIndicatorEntryCount] && missing > 0 {
					t.Fatalf("panel %d %v width %d: count kept while %d other segment(s) dropped", panelID, orientation, width, missing)
				}
			}
			if !countDroppedAlone {
				t.Errorf("panel %d %v: no width drops only the count", panelID, orientation)
			}
		}
	}
}

// The count keeps a free column on both sides of the centered selection-size label.
func TestLayoutPanelBottomCountClearsSelectionSpan(t *testing.T) {
	t.Parallel()
	for _, panelID := range []int{PrimaryPanel, SecondaryPanel} {
		for width := 20; width <= 100; width++ {
			rect := Rect{Width: width, Height: 8}
			ctx := layoutTestCtx(panelID, SplitHorizontal)
			ctx.SelectedBottomHint = false
			ctx.SelectionSizeLabel = "3 items (1 KiB)"
			finalizeBottomCtx(rect, &ctx)
			layoutCells(t, rect, ctx.Layout)
			for _, p := range ctx.Layout.Placed {
				w := len([]rune(p.Seg.Label))
				if ctx.SelectionSizeCenterStart <= 0 {
					continue
				}
				if p.X+w-1 >= ctx.SelectionSizeCenterStart && p.X <= ctx.SelectionSizeCenterEnd {
					t.Fatalf("panel %d width %d: %s overlaps the selection span", panelID, width, p.Seg.ID)
				}
				if p.Seg.ID == PanelBottomIndicatorEntryCount && p.X-1 <= ctx.SelectionSizeCenterEnd && p.X > ctx.SelectionSizeCenterStart {
					t.Fatalf("panel %d width %d: count touches the selection span", panelID, width)
				}
			}
		}
	}
}

// The cursor-name span is exactly the free gap between the clusters.
func TestPanelBottomCenterOverlaySpanIsFreeGap(t *testing.T) {
	t.Parallel()
	for _, panelID := range []int{PrimaryPanel, SecondaryPanel} {
		for _, orientation := range []SplitOrientation{SplitHorizontal, SplitVertical} {
			for _, width := range []int{40, 60, 90} {
				rect := Rect{X: 3, Width: width, Height: 8}
				ctx := layoutTestCtx(panelID, orientation)
				finalizeBottomCtx(rect, &ctx)
				cells := layoutCells(t, rect, ctx.Layout)
				start, end, ok := panelBottomCenterOverlaySpan(ctx)
				if !ok {
					if width >= 90 {
						t.Fatalf("panel %d %v width %d: no span", panelID, orientation, width)
					}
					continue
				}
				for x := start; x <= end; x++ {
					if id, held := cells[x]; held {
						t.Fatalf("panel %d %v width %d: span %d..%d covers %s at %d", panelID, orientation, width, start, end, id, x)
					}
				}
				if _, held := cells[start-1]; start-1 > rect.X && !held && start-1 != ctx.Layout.LeftEnd {
					t.Fatalf("panel %d %v width %d: column %d before the span is neither held nor the chain separator", panelID, orientation, width, start-1)
				}
				if _, held := cells[end+1]; end+1 < rect.X+rect.Width-1 && !held {
					t.Fatalf("panel %d %v width %d: column %d after the span is free", panelID, orientation, width, end+1)
				}
			}
		}
	}
}
