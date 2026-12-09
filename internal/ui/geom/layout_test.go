package geom

import (
	"testing"

	"github.com/paranoidi/paras-commander/internal/config"
)

func TestCalculateLayoutSplitsScreenIntoExpectedRegions(t *testing.T) {
	layout := CalculateLayout(100, 30, true, PanelWidthSplit{})

	if layout.TooSmall {
		t.Fatal("TooSmall = true, want false")
	}
	if layout.Menu != (Rect{X: 0, Y: 0, Width: 100, Height: 1}) {
		t.Fatalf("Menu = %+v", layout.Menu)
	}
	if layout.Primary != (Rect{X: 0, Y: 1, Width: 50, Height: 28}) {
		t.Fatalf("Left = %+v", layout.Primary)
	}
	if layout.Secondary != (Rect{X: 50, Y: 1, Width: 50, Height: 28}) {
		t.Fatalf("Right = %+v", layout.Secondary)
	}
	if layout.Footer.Y != 29 {
		t.Fatalf("footer = %+v, want y=29", layout.Footer)
	}
}

func TestCalculateLayoutHandlesOddWidth(t *testing.T) {
	layout := CalculateLayout(101, 20, true, PanelWidthSplit{})

	if layout.Primary.Width != 50 {
		t.Fatalf("Left.Width = %d, want 50", layout.Primary.Width)
	}
	if layout.Secondary.X != 50 || layout.Secondary.Width != 51 {
		t.Fatalf("Right = %+v, want x=50 width=51", layout.Secondary)
	}
}

func TestCalculateLayoutMarksSmallTerminal(t *testing.T) {
	layout := CalculateLayout(39, 8, true, PanelWidthSplit{})
	if !layout.TooSmall {
		t.Fatal("TooSmall = false, want true")
	}

	layout = CalculateLayout(40, 7, true, PanelWidthSplit{})
	if !layout.TooSmall {
		t.Fatal("TooSmall = false, want true")
	}
}

func TestCalculateLayoutOmitsMenuRowWhenShowMenuBarFalse(t *testing.T) {
	layout := CalculateLayout(100, 30, false, PanelWidthSplit{})

	if layout.TooSmall {
		t.Fatal("TooSmall = true, want false")
	}
	if layout.Menu != (Rect{}) {
		t.Fatalf("Menu = %+v, want empty", layout.Menu)
	}
	if layout.Primary != (Rect{X: 0, Y: 0, Width: 50, Height: 29}) {
		t.Fatalf("Left = %+v", layout.Primary)
	}
	if layout.Secondary != (Rect{X: 50, Y: 0, Width: 50, Height: 29}) {
		t.Fatalf("Right = %+v", layout.Secondary)
	}
	if layout.Footer.Y != 29 {
		t.Fatalf("footer = %+v, want y=29", layout.Footer)
	}
}

func TestCalculateLayoutWithOrientationReservesStatusCmdWidth(t *testing.T) {
	layout := CalculateLayoutWithOrientation(LayoutInput{Width: 100, Height: 30, ShowMenuBar: true, StatusCmdWidth: 15})

	if layout.StatusCmd != (Rect{X: 0, Y: 0, Width: 15, Height: 1}) {
		t.Fatalf("StatusCmd = %+v", layout.StatusCmd)
	}
	if layout.Menu != (Rect{X: 15, Y: 0, Width: 85, Height: 1}) {
		t.Fatalf("Menu = %+v", layout.Menu)
	}
}

func TestCalculateLayoutWithOrientationClampsStatusCmdWidthToTerminalWidth(t *testing.T) {
	layout := CalculateLayoutWithOrientation(LayoutInput{Width: 40, Height: 30, ShowMenuBar: true, StatusCmdWidth: 200})

	if layout.StatusCmd.Width != 40 {
		t.Fatalf("StatusCmd.Width = %d, want 40", layout.StatusCmd.Width)
	}
	if layout.Menu != (Rect{X: 40, Y: 0, Width: 0, Height: 1}) {
		t.Fatalf("Menu = %+v", layout.Menu)
	}
}

func TestCalculateLayoutWithOrientationOmitsStatusCmdWhenMenuBarHidden(t *testing.T) {
	layout := CalculateLayoutWithOrientation(LayoutInput{Width: 100, Height: 30, ShowMenuBar: false, StatusCmdWidth: 15})

	if layout.StatusCmd != (Rect{}) {
		t.Fatalf("StatusCmd = %+v, want empty", layout.StatusCmd)
	}
	if layout.Menu != (Rect{}) {
		t.Fatalf("Menu = %+v, want empty", layout.Menu)
	}
}

func TestCalculateLayoutZoomWidensActiveLeftColumn(t *testing.T) {
	layout := CalculateLayout(100, 30, true, PanelWidthSplit{
		Zoom: true, ActivePanel: 0, ActivePercent: 70, InactivePercent: 30,
	})
	if layout.Primary.Width != 70 || layout.Secondary.Width != 30 {
		t.Fatalf("Left=%+v Right=%+v want widths 70/30", layout.Primary, layout.Secondary)
	}
	if layout.Secondary.X != 70 {
		t.Fatalf("Right.X = %d, want 70", layout.Secondary.X)
	}
}

func TestCalculateLayoutHideInactivePanelGivesActiveFullWidth(t *testing.T) {
	layout := CalculateLayout(100, 30, true, PanelWidthSplit{
		HideInactivePanel: true,
		ActivePanel:       0,
	})
	if layout.Primary.Width != 100 || layout.Secondary.Width != 0 {
		t.Fatalf("Left=%+v Right=%+v want widths 100/0", layout.Primary, layout.Secondary)
	}
	layout = CalculateLayout(100, 30, true, PanelWidthSplit{
		HideInactivePanel: true,
		ActivePanel:       1,
	})
	if layout.Primary.Width != 0 || layout.Secondary.Width != 100 {
		t.Fatalf("Left=%+v Right=%+v want widths 0/100", layout.Primary, layout.Secondary)
	}
}

func TestCalculateLayoutZoomWidensActiveRightColumn(t *testing.T) {
	layout := CalculateLayout(100, 30, true, PanelWidthSplit{
		Zoom: true, ActivePanel: 1, ActivePercent: 70, InactivePercent: 30,
	})
	if layout.Primary.Width != 30 || layout.Secondary.Width != 70 {
		t.Fatalf("Left=%+v Right=%+v want widths 30/70", layout.Primary, layout.Secondary)
	}
	if layout.Secondary.X != 30 {
		t.Fatalf("Right.X = %d, want 30", layout.Secondary.X)
	}
}

func TestCalculateLayoutSwapPanesPutsSecondaryOnTheLeft(t *testing.T) {
	layout := CalculateLayout(100, 30, true, PanelPaneSplit{
		SwapPanes: true, Zoom: true, ActivePanel: 1, ActivePercent: 70, InactivePercent: 30,
	})
	if layout.Secondary != (Rect{X: 0, Y: 1, Width: 70, Height: 28}) {
		t.Fatalf("Secondary (first slot) = %+v, want x=0 width=70", layout.Secondary)
	}
	if layout.Primary != (Rect{X: 70, Y: 1, Width: 30, Height: 28}) {
		t.Fatalf("Primary (second slot) = %+v, want x=70 width=30", layout.Primary)
	}
}

func TestCalculateLayoutStackedSwapPanesPutsSecondaryOnTop(t *testing.T) {
	layout := CalculateLayoutWithOrientation(LayoutInput{
		Width: 80, Height: 40, ShowMenuBar: true,
		Split: PanelPaneSplit{
			SwapPanes: true, Zoom: true, ActivePanel: 1, ActivePercent: 70, InactivePercent: 30,
		},
		Orientation: SplitVertical,
	})
	panelH := 38
	wantPrimaryH := (panelH * 30) / 100
	wantSecondaryH := panelH - wantPrimaryH
	if layout.Secondary != (Rect{X: 0, Y: 1, Width: 80, Height: wantSecondaryH}) {
		t.Fatalf("Secondary (first slot) = %+v, want y=1 height=%d", layout.Secondary, wantSecondaryH)
	}
	if layout.Primary.Y != 1+wantSecondaryH || layout.Primary.Height != panelH-wantSecondaryH {
		t.Fatalf("Primary (second slot) = %+v, want y=%d height=%d", layout.Primary, 1+wantSecondaryH, panelH-wantSecondaryH)
	}
}

func TestPanelListRows(t *testing.T) {
	rows := PanelListRows(Rect{Width: 50, Height: 12})
	if rows != 9 {
		t.Fatalf("PanelListRows() = %d, want 9", rows)
	}

	rows = PanelListRows(Rect{Width: 7, Height: 12})
	if rows != 0 {
		t.Fatalf("PanelListRows() = %d, want 0 for narrow panel", rows)
	}
}

func TestSelectedStripListRows(t *testing.T) {
	// One more list line than file panel at same height (no column header row).
	if n := SelectedStripListRows(Rect{Width: 50, Height: 12}); n != 10 {
		t.Fatalf("SelectedStripListRows = %d, want 10", n)
	}
	if SelectedStripListRows(Rect{Width: 7, Height: 12}) != 0 {
		t.Fatal("narrow strip should yield 0 rows")
	}
}

func TestSplitPanelColumnAllocatesStripBelowFilePanel(t *testing.T) {
	col := Rect{X: 0, Y: 0, Width: 50, Height: 28}
	file, strip := SplitPanelColumn(col, 3, 5, 3)
	if file.Y != 0 || strip.Y <= file.Y {
		t.Fatalf("file=%+v strip=%+v", file, strip)
	}
	if file.Height+strip.Height != col.Height {
		t.Fatalf("heights sum %d+%d want %d", file.Height, strip.Height, col.Height)
	}
	if SelectedStripListRows(strip) < 1 {
		t.Fatalf("strip list rows = %d", SelectedStripListRows(strip))
	}
	if PanelListRows(file) < 3 {
		t.Fatalf("file list rows = %d want >=3", PanelListRows(file))
	}
}

func TestSplitPanelColumnHidesStripWhenNoItems(t *testing.T) {
	col := Rect{X: 0, Y: 0, Width: 50, Height: 28}
	file, strip := SplitPanelColumn(col, 0, 5, 3)
	if strip.Height != 0 {
		t.Fatalf("strip = %+v want height 0", strip)
	}
	if file != col {
		t.Fatalf("file = %+v want full column %+v", file, col)
	}
}

func TestSplitPanelForSelectedSideBySideGrowsWhenFocused(t *testing.T) {
	col := Rect{X: 0, Y: 0, Width: 40, Height: 40}
	_, unfocusedStrip := SplitPanelForSelected(col, SelectedStripSplitParams{
		StripItemCount: 20, MaxRows: 5, ActivePercent: 50,
		StripFocused: false, Orientation: SplitHorizontal, MinFileContentRows: 3,
	})
	_, focusedStrip := SplitPanelForSelected(col, SelectedStripSplitParams{
		StripItemCount: 20, MaxRows: 5, ActivePercent: 50,
		StripFocused: true, Orientation: SplitHorizontal, MinFileContentRows: 3,
	})
	if focusedStrip.Height <= unfocusedStrip.Height {
		t.Fatalf("focused strip height %d, want taller than unfocused %d", focusedStrip.Height, unfocusedStrip.Height)
	}
	if focusedStrip.Height < 15 {
		t.Fatalf("focused strip height %d, want grown toward 50%%", focusedStrip.Height)
	}
}

func TestSplitPanelForSelectedStackedPlacesStripRight(t *testing.T) {
	col := Rect{X: 0, Y: 2, Width: 80, Height: 20}
	file, strip := SplitPanelForSelected(col, SelectedStripSplitParams{
		StripItemCount: 12, MaxRows: 5, ActivePercent: 50,
		StripFocused: false, Orientation: SplitVertical, MinFileContentRows: 3,
	})
	if strip.Height == 0 {
		t.Fatal("expected strip")
	}
	if strip.Height != col.Height {
		t.Fatalf("strip height = %d, want full column %d", strip.Height, col.Height)
	}
	if strip.Y != col.Y || file.Y != col.Y {
		t.Fatalf("file and strip must share top Y")
	}
	if file.X+file.Width != strip.X {
		t.Fatalf("strip should sit to the right of file list")
	}
	if strip.Width != col.Width/2 {
		t.Fatalf("strip width = %d, want 50%% of %d", strip.Width, col.Width)
	}
	if file.Height != col.Height {
		t.Fatalf("file height = %d, want full column", file.Height)
	}
}

func TestSplitJobsSecondaryColumnSizesDetailToLineCount(t *testing.T) {
	col := Rect{X: 0, Y: 0, Width: 50, Height: 28}
	detail, activity := SplitJobsSecondaryColumn(col, 10)
	wantDetailH := 10 + jobsDetailChromeRows
	if detail.Height != wantDetailH {
		t.Fatalf("detail.Height = %d, want %d (lines + chrome)", detail.Height, wantDetailH)
	}
	if activity.Height != col.Height-wantDetailH {
		t.Fatalf("activity.Height = %d, want %d", activity.Height, col.Height-wantDetailH)
	}
	if detail.Height+activity.Height != col.Height {
		t.Fatal("heights must fill column")
	}
}

func TestSplitJobsSecondaryColumnReservesActivityMinimumWhenCramped(t *testing.T) {
	col := Rect{X: 0, Y: 0, Width: 50, Height: 12}
	detail, activity := SplitJobsSecondaryColumn(col, 100)
	if activity.Height != jobsSubpanelMinFrameH {
		t.Fatalf("activity.Height = %d, want activity minimum %d", activity.Height, jobsSubpanelMinFrameH)
	}
	if detail.Height != col.Height-activity.Height {
		t.Fatalf("detail.Height = %d", detail.Height)
	}
}

func TestSplitJobsSecondaryColumnOmitsActivityWhenTooShort(t *testing.T) {
	col := Rect{X: 0, Y: 0, Width: 50, Height: 6}
	detail, activity := SplitJobsSecondaryColumn(col, 3)
	if activity.Height != 0 {
		t.Fatalf("activity = %+v want omitted", activity)
	}
	if detail != col {
		t.Fatalf("detail = %+v want full column", detail)
	}
}

func TestSplitJobsSecondaryColumnFlexTopSizesBottomToLineCount(t *testing.T) {
	col := Rect{X: 0, Y: 0, Width: 50, Height: 28}
	top, bottom := SplitJobsSecondaryColumnFlexTop(col, 10)
	wantBottomH := 10 + jobsDetailChromeRows
	if bottom.Height != wantBottomH {
		t.Fatalf("bottom.Height = %d, want %d (lines + chrome)", bottom.Height, wantBottomH)
	}
	if top.Height != col.Height-wantBottomH {
		t.Fatalf("top.Height = %d, want %d", top.Height, col.Height-wantBottomH)
	}
	if top.Height+bottom.Height != col.Height {
		t.Fatal("heights must fill column")
	}
}

func TestSplitJobsSecondaryColumnFlexTopReservesBottomMinimumWhenCramped(t *testing.T) {
	col := Rect{X: 0, Y: 0, Width: 50, Height: 12}
	top, bottom := SplitJobsSecondaryColumnFlexTop(col, 100)
	if bottom.Height != jobsSubpanelMinFrameH {
		t.Fatalf("bottom.Height = %d, want minimum %d", bottom.Height, jobsSubpanelMinFrameH)
	}
	if top.Height != col.Height-bottom.Height {
		t.Fatalf("top.Height = %d", top.Height)
	}
}

func TestSplitJobsSecondaryPanelsReservesConflictAboveDetail(t *testing.T) {
	col := Rect{X: 0, Y: 0, Width: 50, Height: 30}
	conflict, detail, ops := SplitJobsSecondaryPanels(col, true, 8)
	if conflict.Height != jobsConflictPanelMinFrameH {
		t.Fatalf("conflict.Height = %d, want %d", conflict.Height, jobsConflictPanelMinFrameH)
	}
	if conflict.Y != col.Y {
		t.Fatalf("conflict.Y = %d, want 0", conflict.Y)
	}
	if detail.Y != col.Y+conflict.Height {
		t.Fatalf("detail should sit below conflict, got detail=%+v conflictH=%d", detail, conflict.Height)
	}
	if ops.Y != detail.Y+detail.Height {
		t.Fatalf("operations should sit below detail, got ops=%+v detail=%+v", ops, detail)
	}
	if detail.Height+ops.Height+conflict.Height != col.Height {
		t.Fatalf("sum of panel heights = %d+%d+%d want %d", conflict.Height, detail.Height, ops.Height, col.Height)
	}
}

func TestSplitJobsSecondaryPanelsNoConflictMatchesColumnSplit(t *testing.T) {
	col := Rect{X: 0, Y: 0, Width: 50, Height: 28}
	wantD, wantO := SplitJobsSecondaryColumn(col, 10)
	conflict, detail, ops := SplitJobsSecondaryPanels(col, false, 10)
	if conflict.Height != 0 {
		t.Fatalf("conflict = %+v want height 0", conflict)
	}
	if detail != wantD || ops != wantO {
		t.Fatalf("detail=%+v ops=%+v want detail=%+v ops=%+v", detail, ops, wantD, wantO)
	}
}

func TestCalculateLayoutStackedSplitsHeight(t *testing.T) {
	layout := CalculateLayoutWithOrientation(LayoutInput{
		Width: 100, Height: 30, ShowMenuBar: true, Split: PanelPaneSplit{},
		Orientation: SplitVertical,
	})
	if layout.TooSmall {
		t.Fatal("TooSmall = true, want false")
	}
	if layout.Primary != (Rect{X: 0, Y: 1, Width: 100, Height: 14}) {
		t.Fatalf("Primary = %+v", layout.Primary)
	}
	if layout.Secondary != (Rect{X: 0, Y: 15, Width: 100, Height: 14}) {
		t.Fatalf("Secondary = %+v", layout.Secondary)
	}
}

func TestCalculateLayoutStackedHandlesOddHeight(t *testing.T) {
	layout := CalculateLayoutWithOrientation(LayoutInput{
		Width: 80, Height: 17, ShowMenuBar: true, Split: PanelPaneSplit{},
		Orientation: SplitVertical,
	})
	if layout.Primary.Height != 7 || layout.Secondary.Height != 8 {
		t.Fatalf("Primary.Height=%d Secondary.Height=%d want 7/8", layout.Primary.Height, layout.Secondary.Height)
	}
	if layout.Secondary.Y != layout.Primary.Y+layout.Primary.Height {
		t.Fatalf("Secondary.Y = %d want %d", layout.Secondary.Y, layout.Primary.Y+layout.Primary.Height)
	}
}

func TestCalculateLayoutStackedZoomWidensActivePrimary(t *testing.T) {
	layout := CalculateLayoutWithOrientation(LayoutInput{
		Width: 80, Height: 40, ShowMenuBar: true,
		Split:       PanelPaneSplit{Zoom: true, ActivePanel: 0, ActivePercent: 70, InactivePercent: 30},
		Orientation: SplitVertical,
	})
	panelH := 38
	wantPrimaryH := (panelH * 70) / 100
	if layout.Primary.Height != wantPrimaryH {
		t.Fatalf("Primary.Height = %d want %d", layout.Primary.Height, wantPrimaryH)
	}
	if layout.Secondary.Height != panelH-layout.Primary.Height {
		t.Fatalf("Secondary.Height = %d want %d", layout.Secondary.Height, panelH-layout.Primary.Height)
	}
}

func TestCalculateLayoutStackedHideInactiveGivesActiveFullHeight(t *testing.T) {
	layout := CalculateLayoutWithOrientation(LayoutInput{
		Width: 80, Height: 30, ShowMenuBar: true,
		Split:       PanelPaneSplit{HideInactivePanel: true, ActivePanel: 0},
		Orientation: SplitVertical,
	})
	if layout.Primary.Height != 28 || layout.Secondary.Height != 0 {
		t.Fatalf("Primary=%+v Secondary=%+v want heights 28/0", layout.Primary, layout.Secondary)
	}
}

func TestCalculateLayoutStackedMarksShortTerminal(t *testing.T) {
	layout := CalculateLayoutWithOrientation(LayoutInput{
		Width: 80, Height: 15, ShowMenuBar: true, Split: PanelPaneSplit{},
		Orientation: SplitVertical,
	})
	if !layout.TooSmall {
		t.Fatal("TooSmall = false, want true for height < minStackedHeight")
	}
}

func TestCalculateLayoutReservesTerminalPanelSideBySide(t *testing.T) {
	layout := CalculateLayoutWithOrientation(LayoutInput{
		Width: 100, Height: 30, ShowMenuBar: true, Split: PanelPaneSplit{},
		Orientation: SplitHorizontal, TerminalRows: 5,
	})
	if layout.TooSmall {
		t.Fatal("TooSmall = true, want false")
	}
	wantTerminal := Rect{X: 0, Y: 24, Width: 100, Height: 5}
	if layout.Terminal != wantTerminal {
		t.Fatalf("Terminal = %+v, want %+v", layout.Terminal, wantTerminal)
	}
	if layout.Primary.Height != 23 || layout.Secondary.Height != 23 {
		t.Fatalf("Primary=%+v Secondary=%+v want height 23 (panel area reduced by terminal)", layout.Primary, layout.Secondary)
	}
	if layout.Terminal.Y != layout.Footer.Y-layout.Terminal.Height {
		t.Fatalf("Terminal.Y = %d, want directly above footer (footerY=%d, height=%d)", layout.Terminal.Y, layout.Footer.Y, layout.Terminal.Height)
	}
}

func TestCalculateLayoutReservesTerminalPanelStacked(t *testing.T) {
	layout := CalculateLayoutWithOrientation(LayoutInput{
		Width: 80, Height: 40, ShowMenuBar: true, Split: PanelPaneSplit{},
		Orientation: SplitVertical, TerminalRows: 5,
	})
	if layout.TooSmall {
		t.Fatal("TooSmall = true, want false")
	}
	wantTerminal := Rect{X: 0, Y: 34, Width: 80, Height: 5}
	if layout.Terminal != wantTerminal {
		t.Fatalf("Terminal = %+v, want %+v", layout.Terminal, wantTerminal)
	}
	if layout.Primary.Height+layout.Secondary.Height != 33 {
		t.Fatalf("Primary=%+v Secondary=%+v want combined height 33 (panel area reduced by terminal)", layout.Primary, layout.Secondary)
	}
	if layout.Secondary.Y+layout.Secondary.Height != layout.Terminal.Y {
		t.Fatalf("Secondary bottom (%d) should meet Terminal.Y (%d)", layout.Secondary.Y+layout.Secondary.Height, layout.Terminal.Y)
	}
}

func TestCalculateLayoutClampsTerminalRowsToMinimumThree(t *testing.T) {
	layout := CalculateLayoutWithOrientation(LayoutInput{
		Width: 100, Height: 30, ShowMenuBar: true, Split: PanelPaneSplit{},
		Orientation: SplitHorizontal, TerminalRows: 1,
	})
	if layout.Terminal.Height != 3 {
		t.Fatalf("Terminal.Height = %d, want 3 (minimum content rows)", layout.Terminal.Height)
	}
}

func TestCalculateLayoutShrinksTerminalWhenPanelAreaWouldStarve(t *testing.T) {
	layout := CalculateLayoutWithOrientation(LayoutInput{
		Width: 100, Height: 13, ShowMenuBar: true, Split: PanelPaneSplit{},
		Orientation: SplitHorizontal, TerminalRows: 10,
	})
	if layout.TooSmall {
		t.Fatal("TooSmall = true, want false")
	}
	if layout.Terminal.Height != 5 {
		t.Fatalf("Terminal.Height = %d, want 5 (shrunk to keep panel area at its minimum)", layout.Terminal.Height)
	}
	if layout.Primary.Height != 6 {
		t.Fatalf("Primary.Height = %d, want 6 (panelAreaMin preserved)", layout.Primary.Height)
	}
}

func TestCalculateLayoutOmitsTerminalWhenPanelAreaAlreadyAtMinimum(t *testing.T) {
	layout := CalculateLayoutWithOrientation(LayoutInput{
		Width: 100, Height: 8, ShowMenuBar: true, Split: PanelPaneSplit{},
		Orientation: SplitHorizontal, TerminalRows: 5,
	})
	if layout.TooSmall {
		t.Fatal("TooSmall = true, want false")
	}
	if layout.Terminal != (Rect{}) {
		t.Fatalf("Terminal = %+v, want omitted (zero rect)", layout.Terminal)
	}
	if layout.Primary.Height != 6 || layout.Secondary.Height != 6 {
		t.Fatalf("Primary=%+v Secondary=%+v want height 6 (unaffected by omitted terminal)", layout.Primary, layout.Secondary)
	}
}

func TestCalculateLayoutTerminalRowsIgnoredWhenTooSmall(t *testing.T) {
	layout := CalculateLayoutWithOrientation(LayoutInput{
		Width: 39, Height: 8, ShowMenuBar: true, Split: PanelPaneSplit{},
		Orientation: SplitHorizontal, TerminalRows: 5,
	})
	if !layout.TooSmall {
		t.Fatal("TooSmall = false, want true")
	}
	if layout.Terminal != (Rect{}) {
		t.Fatalf("Terminal = %+v, want zero rect when TooSmall", layout.Terminal)
	}
}

func TestMergePaneRectsSideBySide(t *testing.T) {
	primary := Rect{X: 0, Y: 1, Width: 50, Height: 28}
	secondary := Rect{X: 50, Y: 1, Width: 50, Height: 28}
	got := MergePaneRects(primary, secondary, SplitHorizontal)
	want := Rect{X: 0, Y: 1, Width: 100, Height: 28}
	if got != want {
		t.Fatalf("MergePaneRects = %+v want %+v", got, want)
	}
}

func TestMergePaneRectsSideBySideSwappedPrimaryOnRight(t *testing.T) {
	primary := Rect{X: 50, Y: 1, Width: 50, Height: 28}
	secondary := Rect{X: 0, Y: 1, Width: 50, Height: 28}
	got := MergePaneRects(primary, secondary, SplitHorizontal)
	want := Rect{X: 0, Y: 1, Width: 100, Height: 28}
	if got != want {
		t.Fatalf("MergePaneRects = %+v want %+v", got, want)
	}
}

func TestMergePaneRectsStacked(t *testing.T) {
	primary := Rect{X: 0, Y: 1, Width: 100, Height: 14}
	secondary := Rect{X: 0, Y: 15, Width: 100, Height: 14}
	got := MergePaneRects(primary, secondary, SplitVertical)
	want := Rect{X: 0, Y: 1, Width: 100, Height: 28}
	if got != want {
		t.Fatalf("MergePaneRects = %+v want %+v", got, want)
	}
}

func TestEffectiveSelectedPanelMaxRowsUsesConfigDefault(t *testing.T) {
	if got := EffectiveSelectedPanelMaxRows(0); got != config.DefaultSelectedPanelMaxRows {
		t.Fatalf("EffectiveSelectedPanelMaxRows(0) = %d, want config.DefaultSelectedPanelMaxRows (%d)", got, config.DefaultSelectedPanelMaxRows)
	}
	if got := EffectiveSelectedPanelMaxRows(-1); got != config.DefaultSelectedPanelMaxRows {
		t.Fatalf("EffectiveSelectedPanelMaxRows(-1) = %d, want config.DefaultSelectedPanelMaxRows (%d)", got, config.DefaultSelectedPanelMaxRows)
	}
	if got := EffectiveSelectedPanelMaxRows(7); got != 7 {
		t.Fatalf("EffectiveSelectedPanelMaxRows(7) = %d, want 7", got)
	}
}

func TestSplitJobsViewSideKeepsQueueInPrimary(t *testing.T) {
	primary := Rect{X: 0, Y: 1, Width: 50, Height: 28}
	secondary := Rect{X: 50, Y: 1, Width: 50, Height: 28}
	r := SplitJobsView(primary, secondary, false, false, 10, 0, false)
	_, detail, ops := SplitJobsSecondaryPanels(secondary, false, 10)
	if r.List != primary || r.Detail != detail || r.Operations != ops {
		t.Fatalf("side layout = %+v, want list %+v detail %+v ops %+v", r, primary, detail, ops)
	}
}

func TestSplitJobsViewBottomSpansFullWidth(t *testing.T) {
	primary := Rect{X: 0, Y: 1, Width: 40, Height: 28}
	secondary := Rect{X: 40, Y: 1, Width: 60, Height: 28}
	r := SplitJobsView(primary, secondary, true, false, 15, 0, false)
	bandH := 15 + jobsDetailChromeRows
	if r.List != (Rect{X: 0, Y: 1, Width: 40, Height: bandH}) {
		t.Fatalf("list = %+v", r.List)
	}
	if r.Detail != (Rect{X: 40, Y: 1, Width: 60, Height: bandH}) {
		t.Fatalf("detail = %+v", r.Detail)
	}
	if r.Conflict.Height != 0 {
		t.Fatalf("conflict = %+v, want hidden", r.Conflict)
	}
	if r.Operations != (Rect{X: 0, Y: 1 + bandH, Width: 100, Height: 28 - bandH}) {
		t.Fatalf("operations = %+v", r.Operations)
	}
}

func TestSplitJobsViewBottomKeepsMinimumBand(t *testing.T) {
	primary := Rect{X: 0, Y: 0, Width: 40, Height: 40}
	secondary := Rect{X: 40, Y: 0, Width: 60, Height: 40}
	r := SplitJobsView(primary, secondary, true, false, 3, 0, false)
	if r.List.Height != jobsOpsBottomMinBandH || r.Detail.Height != jobsOpsBottomMinBandH || r.Operations.Y != jobsOpsBottomMinBandH {
		t.Fatalf("short details layout = %+v, want %d-row band", r, jobsOpsBottomMinBandH)
	}
}

func TestSplitJobsViewBottomStacksConflictAboveDetail(t *testing.T) {
	primary := Rect{X: 0, Y: 0, Width: 50, Height: 40}
	secondary := Rect{X: 50, Y: 0, Width: 50, Height: 40}
	r := SplitJobsView(primary, secondary, true, true, 8, 0, false)
	if r.Conflict != (Rect{X: 50, Y: 0, Width: 50, Height: jobsConflictPanelMinFrameH}) {
		t.Fatalf("conflict = %+v", r.Conflict)
	}
	if r.Detail.Y != jobsConflictPanelMinFrameH || r.Detail.Height != 8+jobsDetailChromeRows {
		t.Fatalf("detail = %+v", r.Detail)
	}
	if r.List.Height != r.Conflict.Height+r.Detail.Height || r.Operations.Y != r.List.Height {
		t.Fatalf("list %+v operations %+v", r.List, r.Operations)
	}
}

func TestSplitJobsViewBottomReservesOperationsMinimum(t *testing.T) {
	primary := Rect{X: 0, Y: 0, Width: 50, Height: 14}
	secondary := Rect{X: 50, Y: 0, Width: 50, Height: 14}
	r := SplitJobsView(primary, secondary, true, false, 100, 0, false)
	if r.Operations.Height != jobsSubpanelMinFrameH || r.Operations.Width != 100 {
		t.Fatalf("operations = %+v, want full width minimum frame", r.Operations)
	}
}

func TestSplitJobsViewBottomFallsBackToSideWhenTooShort(t *testing.T) {
	primary := Rect{X: 0, Y: 0, Width: 50, Height: 20}
	secondary := Rect{X: 50, Y: 0, Width: 50, Height: 20}
	r := SplitJobsView(primary, secondary, true, true, 4, 0, false)
	if r.List != primary {
		t.Fatalf("list = %+v, want side layout fallback", r.List)
	}
}

func TestSplitJobsViewBottomHalvesStackedColumns(t *testing.T) {
	primary := Rect{X: 0, Y: 0, Width: 100, Height: 15}
	secondary := Rect{X: 0, Y: 15, Width: 100, Height: 15}
	r := SplitJobsView(primary, secondary, true, false, 6, 0, false)
	if r.List.Width != 50 || r.Detail.X != 50 || r.Detail.Width != 50 || r.Operations.Width != 100 {
		t.Fatalf("stacked bottom layout = %+v", r)
	}
}

func TestSplitJobsViewMessagesSideBetweenDetailAndOperations(t *testing.T) {
	primary := Rect{X: 0, Y: 1, Width: 50, Height: 40}
	secondary := Rect{X: 50, Y: 1, Width: 50, Height: 40}
	base := SplitJobsView(primary, secondary, false, false, 10, 0, false)
	if base.Messages.Height != 0 {
		t.Fatalf("no warnings: messages = %+v, want hidden", base.Messages)
	}
	r := SplitJobsView(primary, secondary, false, false, 10, 80, false)
	if r.Messages.Height != jobsMessagesMaxFrameH || r.Messages.Y != r.Detail.Y+r.Detail.Height {
		t.Fatalf("messages = %+v, want capped frame under detail %+v", r.Messages, r.Detail)
	}
	if r.Operations.Y != r.Messages.Y+r.Messages.Height || r.Operations.Height != base.Operations.Height-jobsMessagesMaxFrameH {
		t.Fatalf("operations = %+v, base %+v", r.Operations, base.Operations)
	}
	if few := SplitJobsView(primary, secondary, false, false, 10, 2, false); few.Messages.Height != 4 {
		t.Fatalf("two warnings: messages height = %d, want 4", few.Messages.Height)
	}
}

func TestSplitJobsViewMessagesBottomInBandRightColumn(t *testing.T) {
	primary := Rect{X: 0, Y: 1, Width: 40, Height: 40}
	secondary := Rect{X: 40, Y: 1, Width: 60, Height: 40}
	r := SplitJobsView(primary, secondary, true, false, 10, 80, false)
	if r.Messages.Height != jobsMessagesMaxFrameH || r.Messages.X != r.Detail.X {
		t.Fatalf("messages = %+v", r.Messages)
	}
	if r.Messages.Y != r.Detail.Y+r.Detail.Height || r.Messages.Y+r.Messages.Height != r.Operations.Y {
		t.Fatalf("messages %+v not between detail %+v and operations %+v", r.Messages, r.Detail, r.Operations)
	}
}

func TestSplitJobsViewOutputCarvedFromOperationsTop(t *testing.T) {
	primary := Rect{X: 0, Y: 1, Width: 50, Height: 40}
	secondary := Rect{X: 50, Y: 1, Width: 50, Height: 40}
	for _, bottom := range []bool{false, true} {
		base := SplitJobsView(primary, secondary, bottom, false, 10, 80, false)
		if base.Output.Height != 0 {
			t.Fatalf("bottom=%v: showOutput=false gave Output %+v", bottom, base.Output)
		}
		r := SplitJobsView(primary, secondary, bottom, false, 10, 80, true)
		ops := base.Operations
		if r.Output != (Rect{X: ops.X, Y: ops.Y, Width: ops.Width, Height: ops.Height / 2}) {
			t.Fatalf("bottom=%v: Output = %+v, want top half of %+v", bottom, r.Output, ops)
		}
		if r.Operations != (Rect{X: ops.X, Y: ops.Y + ops.Height/2, Width: ops.Width, Height: ops.Height - ops.Height/2}) {
			t.Fatalf("bottom=%v: Operations = %+v, want rest of %+v", bottom, r.Operations, ops)
		}
		if r.Messages != base.Messages || r.Detail != base.Detail {
			t.Fatalf("bottom=%v: Output moved Messages/Detail", bottom)
		}
	}
}

func TestSplitJobsViewOutputDroppedWithoutRoom(t *testing.T) {
	// Operations is 2*jobsSubpanelMinFrameH-1 rows: the half-sized Output would be too short.
	for _, bottom := range []bool{false, true} {
		primary := Rect{X: 0, Y: 0, Width: 50, Height: 30}
		secondary := Rect{X: 50, Y: 0, Width: 50, Height: 30}
		// Shrink the screen until Operations is one row short of fitting two minimum frames.
		var base JobsViewRects
		for h := 30; h > 0; h-- {
			primary.Height, secondary.Height = h, h
			base = SplitJobsView(primary, secondary, bottom, false, 6, 0, false)
			if base.Operations.Height < 2*jobsSubpanelMinFrameH {
				break
			}
		}
		if base.Operations.Height != 2*jobsSubpanelMinFrameH-1 {
			t.Fatalf("bottom=%v: setup Operations height = %d", bottom, base.Operations.Height)
		}
		r := SplitJobsView(primary, secondary, bottom, false, 6, 0, true)
		if r.Output.Height != 0 || r.Operations != base.Operations {
			t.Fatalf("bottom=%v: Output %+v Operations %+v, want Output dropped and Operations %+v", bottom, r.Output, r.Operations, base.Operations)
		}
	}
}

// A focused strip at 50% must be as tall as the lower half of an evenly split neighbour column
// (the find-duplicates browse panel: height - height/2), also for odd column heights.
func TestFocusedStripMatchesHalfColumn(t *testing.T) {
	for _, h := range []int{40, 41, 57} {
		_, strip := SplitPanelForSelected(Rect{Width: 60, Height: h}, SelectedStripSplitParams{
			StripItemCount: 500, ActivePercent: 50, StripFocused: true,
		})
		if want := h - h/2; strip.Height != want {
			t.Fatalf("height %d: strip %d, want %d", h, strip.Height, want)
		}
	}
}
