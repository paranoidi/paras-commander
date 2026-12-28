package ui

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/theme"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

type partialDiskUsagePainter struct {
	sizes map[string]int64
}

func (p partialDiskUsagePainter) ByteSize(path string) (int64, bool) {
	if p.sizes == nil {
		return 0, false
	}
	n, ok := p.sizes[path]
	return n, ok
}

func (partialDiskUsagePainter) FileCount(string) (int64, bool)   { return 0, false }
func (partialDiskUsagePainter) PendingForPanel(string, int) bool { return false }
func (partialDiskUsagePainter) SizePendingDue(string, int) bool  { return false }
func (partialDiskUsagePainter) DiskScanBusy() bool               { return true }
func (partialDiskUsagePainter) DiskScanExcluded(string, bool, uint64, bool, func(string) bool) bool {
	return false
}
func (partialDiskUsagePainter) IsKnownExcluded(string) bool { return false }

func TestPaintDiskUsageBrowserPanelsOnlyScopedPanel(t *testing.T) {
	t.Parallel()
	const w, h = 80, 24
	screen := tcelltest.NewScreen(t, w, h)

	root := "/scan/root"
	scanned := root + "/alpha"
	model := Model{
		ViewMode:       ViewBrowser,
		ActivePanel:    PrimaryPanel,
		ActiveSubFocus: SubFocusFileList,
		Primary: panel.State{
			Columns: panel.ColumnsBrief,
			Path:    pathloc.MustParse(root),
			Entries: []localfs.Entry{
				{Name: "alpha", Path: scanned, Type: localfs.EntryDirectory},
				{Name: "notes.txt", Path: root + "/notes.txt", Type: localfs.EntryFile, Size: 12},
			},
			Cursor: 0,
		},
		Secondary: panel.State{
			Path: pathloc.MustParse("/elsewhere"),
			Entries: []localfs.Entry{
				{Name: "beta", Path: "/elsewhere/beta", Type: localfs.EntryDirectory},
			},
		},
		DiskUsageShown:      true,
		DiskUsagePanelID:    PrimaryPanel,
		DiskUsageScanOrigin: root,
		DiskUsageScanRoots:  []string{scanned, root + "/notes.txt"},
		DiskUsage: partialDiskUsagePainter{
			sizes: map[string]int64{scanned: 4096},
		},
		MenuBarActivitySpinner: true,
		SpinPhase:              1,
	}
	styles := theme.Default()
	layout := CalculateLayoutWithOrientation(w, h, true, PanelPaneSplit{
		ActivePanel:     PrimaryPanel,
		ActivePercent:   50,
		InactivePercent: 50,
	}, SplitHorizontal, 0, 0, false, false)

	Render(screen, model, styles)
	secondaryBefore := hashScreenRegion(screen, layout.Secondary)
	primaryBefore := hashScreenRegion(screen, layout.Primary)

	model.DiskUsage = partialDiskUsagePainter{
		sizes: map[string]int64{scanned: 8192},
	}
	model.SpinPhase = 2

	if !PaintDiskUsageBrowserPanelsOnly(screen, layout, model, styles) {
		t.Fatal("expected partial disk-usage paint to succeed")
	}

	if got := hashScreenRegion(screen, layout.Secondary); got != secondaryBefore {
		t.Fatal("secondary panel outside scan scope should be unchanged")
	}
	if got := hashScreenRegion(screen, layout.Primary); got == primaryBefore {
		t.Fatal("primary panel in scan scope should be repainted")
	}
}

func TestPaintBrowserListNavPanelOnlySkipsOtherColumn(t *testing.T) {
	t.Parallel()
	const w, h = 80, 24
	screen := tcelltest.NewScreen(t, w, h)

	model := Model{
		ViewMode:       ViewBrowser,
		ActivePanel:    SecondaryPanel,
		ActiveSubFocus: SubFocusFileList,
		Primary: panel.State{
			Path: pathloc.MustParse("/nas/share"),
			Entries: []localfs.Entry{
				{Name: "slowdir", Path: "/nas/share/slowdir", Type: localfs.EntryDirectory},
			},
		},
		Secondary: panel.State{
			Path: pathloc.MustParse("/local/home"),
			Entries: []localfs.Entry{
				{Name: "alpha", Path: "/local/home/alpha", Type: localfs.EntryDirectory},
				{Name: "beta", Path: "/local/home/beta", Type: localfs.EntryDirectory},
			},
			Cursor: 1,
		},
	}
	styles := theme.Default()
	layout := CalculateLayoutWithOrientation(w, h, true, PanelPaneSplit{
		ActivePanel:     SecondaryPanel,
		ActivePercent:   50,
		InactivePercent: 50,
	}, SplitHorizontal, 0, 0, false, false)

	Render(screen, model, styles)
	primaryBefore := hashScreenRegion(screen, layout.Primary)
	model.Secondary.Cursor = 0
	if !PaintBrowserListNavPanelOnly(screen, layout, model, styles, SecondaryPanel) {
		t.Fatal("expected list-nav partial paint to succeed")
	}
	if got := hashScreenRegion(screen, layout.Primary); got != primaryBefore {
		t.Fatal("inactive NAS column should be unchanged during active-panel list nav paint")
	}
}

func TestPaintBrowserListNavPanelOnlyViMotionBorderColor(t *testing.T) {
	t.Parallel()
	const w, h = 80, 24
	screen := tcelltest.NewScreen(t, w, h)

	model := Model{
		ViewMode:       ViewBrowser,
		ActivePanel:    PrimaryPanel,
		ActiveSubFocus: SubFocusFileList,
		ViMotionMode:   true,
		Primary: panel.State{
			Path: pathloc.MustParse("/local/home"),
			Entries: []localfs.Entry{
				{Name: "alpha", Path: "/local/home/alpha", Type: localfs.EntryDirectory},
				{Name: "beta", Path: "/local/home/beta", Type: localfs.EntryDirectory},
			},
			Cursor: 1,
		},
		Secondary: panel.State{
			Path: pathloc.MustParse("/nas/share"),
			Entries: []localfs.Entry{
				{Name: "slowdir", Path: "/nas/share/slowdir", Type: localfs.EntryDirectory},
			},
		},
	}
	styles := theme.Default()
	layout := CalculateLayoutWithOrientation(w, h, true, PanelPaneSplit{
		ActivePanel:     PrimaryPanel,
		ActivePercent:   50,
		InactivePercent: 50,
	}, SplitHorizontal, 0, 0, false, false)

	Render(screen, model, styles)
	model.Primary.Cursor = 0
	if !PaintBrowserListNavPanelOnly(screen, layout, model, styles, PrimaryPanel) {
		t.Fatal("expected list-nav partial paint to succeed")
	}

	wantFG, _, _ := tcellshim.StyleParts(styles.PanelViMotionFrame)
	notWantFG, _, _ := tcellshim.StyleParts(styles.PanelActiveFrame)
	_, priStyle, _ := screen.Get(layout.Primary.X, layout.Primary.Y)
	priFG, _, _ := tcellshim.StyleParts(priStyle)
	if priFG != wantFG {
		t.Fatalf("active panel border fg = %v, want vi-motion frame fg %v", priFG, wantFG)
	}
	if priFG == notWantFG {
		t.Fatal("active panel border should not use the plain active frame color while vi-motion mode is on")
	}
}

func TestPaintBrowserListNavPanelOnlyTransferTargetBorderColor(t *testing.T) {
	t.Parallel()
	const w, h = 80, 24
	screen := tcelltest.NewScreen(t, w, h)

	model := Model{
		ViewMode:                 ViewBrowser,
		ActivePanel:              PrimaryPanel,
		ActiveSubFocus:           SubFocusFileList,
		DestinationTargetPrimary: true,
		Primary: panel.State{
			Path: pathloc.MustParse("/local/home"),
			Entries: []localfs.Entry{
				{Name: "alpha", Path: "/local/home/alpha", Type: localfs.EntryDirectory},
				{Name: "beta", Path: "/local/home/beta", Type: localfs.EntryDirectory},
			},
			Cursor: 1,
		},
		Secondary: panel.State{
			Path: pathloc.MustParse("/nas/share"),
			Entries: []localfs.Entry{
				{Name: "slowdir", Path: "/nas/share/slowdir", Type: localfs.EntryDirectory},
			},
		},
	}
	styles := theme.Default()
	layout := CalculateLayoutWithOrientation(w, h, true, PanelPaneSplit{
		ActivePanel:     PrimaryPanel,
		ActivePercent:   50,
		InactivePercent: 50,
	}, SplitHorizontal, 0, 0, false, false)

	Render(screen, model, styles)
	model.Primary.Cursor = 0
	if !PaintBrowserListNavPanelOnly(screen, layout, model, styles, PrimaryPanel) {
		t.Fatal("expected list-nav partial paint to succeed")
	}

	wantFG, _, _ := tcellshim.StyleParts(styles.PanelTargetFrame)
	notWantFG, _, _ := tcellshim.StyleParts(styles.PanelActiveFrame)
	_, priStyle, _ := screen.Get(layout.Primary.X, layout.Primary.Y)
	priFG, _, _ := tcellshim.StyleParts(priStyle)
	if priFG != wantFG {
		t.Fatalf("active panel border fg = %v, want transfer-target frame fg %v", priFG, wantFG)
	}
	if priFG == notWantFG {
		t.Fatal("active panel border should not use the plain active frame color while it is the transfer target")
	}
	// The path title ("┌─ /local/home") starts three cells in from the corner.
	wantTitleFG, _, _ := tcellshim.StyleParts(styles.PanelTargetTitle)
	r, titleStyle, _ := screen.Get(layout.Primary.X+3, layout.Primary.Y)
	if titleFG, _, _ := tcellshim.StyleParts(titleStyle); r != "/" || titleFG != wantTitleFG {
		t.Fatalf("title cell = %q fg %v, want \"/\" in transfer-target title fg %v", r, titleFG, wantTitleFG)
	}
}

// TestPaintBrowserListNavPanelOnlyShowsQuickViewIndicator guards against the cheaper
// single-panel partial repaint (the path App.renderBrowserListNavUpdate falls into while a nav
// key is held down and quick-view coalescing is active — see browserListNavPartialRenderEligible
// in internal/app/render.go) losing the quick-view cursor-row indicator icon. It has its own
// PanelContext construction, separate from drawBrowserPanel's, so it needs the same wiring.
func TestPaintBrowserListNavPanelOnlyShowsQuickViewIndicator(t *testing.T) {
	t.Parallel()
	const w, h = 80, 24
	screen := tcelltest.NewScreen(t, w, h)

	model := Model{
		ViewMode:         ViewBrowser,
		ActivePanel:      PrimaryPanel,
		ActiveSubFocus:   SubFocusFileList,
		QuickViewEnabled: true,
		QuickViewPanel:   PrimaryPanel,
		Primary: panel.State{
			Path: pathloc.MustParse("/local/home"),
			Entries: []localfs.Entry{
				{Name: "alpha", Path: "/local/home/alpha", Type: localfs.EntryFile},
				{Name: "beta", Path: "/local/home/beta", Type: localfs.EntryFile},
			},
			Cursor: 0,
		},
		Secondary: panel.State{
			Path: pathloc.MustParse("/nas/share"),
		},
	}
	styles := theme.Default()
	layout := CalculateLayoutWithOrientation(w, h, true, PanelPaneSplit{
		ActivePanel:     PrimaryPanel,
		ActivePercent:   50,
		InactivePercent: 50,
	}, SplitHorizontal, 0, 0, false, false)

	Render(screen, model, styles)
	model.Primary.Cursor = 1
	if !PaintBrowserListNavPanelOnly(screen, layout, model, styles, PrimaryPanel) {
		t.Fatal("expected list-nav partial paint to succeed")
	}

	x, y := layout.Primary.X+layout.Primary.Width-1, layout.Primary.Y+2+model.Primary.Cursor
	ch, _, _ := screen.Get(x, y)
	r, _ := utf8.DecodeRuneInString(ch)
	if r != quickViewIndicatorIconRight {
		t.Fatalf("indicator icon at (%d,%d) = %q, want %q — partial nav repaint must carry the same QuickViewIndicator wiring as the full render", x, y, r, quickViewIndicatorIconRight)
	}
}

func TestPaintDiskUsageBrowserPanelsOnlyRejectsNonBrowser(t *testing.T) {
	t.Parallel()
	screen := tcelltest.NewScreen(t, 80, 24)
	layout := CalculateLayoutWithOrientation(80, 24, true, PanelPaneSplit{}, SplitHorizontal, 0, 0, false, false)
	model := Model{ViewMode: ViewJobs}
	if PaintDiskUsageBrowserPanelsOnly(screen, layout, model, theme.Default()) {
		t.Fatal("expected false for non-browser view")
	}
}

// TestPaintDiskUsageBrowserPanelsOnlyDeclinesWithoutPanelInScope pins that a scan outside the
// Disk Usage view (nothing in scope) is not "painted" by the spinner alone: the caller must fall
// back to a full render, which repaints cells such as the size column's pending marker.
func TestPaintDiskUsageBrowserPanelsOnlyDeclinesWithoutPanelInScope(t *testing.T) {
	t.Parallel()
	screen := tcelltest.NewScreen(t, 80, 24)
	layout := CalculateLayoutWithOrientation(80, 24, true, PanelPaneSplit{}, SplitHorizontal, 0, 0, false, false)
	model := Model{
		ViewMode:               ViewBrowser,
		Primary:                panel.State{Path: pathloc.MustParse("/scan/root")},
		Secondary:              panel.State{Path: pathloc.MustParse("/elsewhere")},
		DiskUsage:              partialDiskUsagePainter{},
		MenuBarActivitySpinner: true,
	}
	if PaintDiskUsageBrowserPanelsOnly(screen, layout, model, theme.Default()) {
		t.Fatal("expected false with no panel in disk-usage scope, spinner visible or not")
	}
}

func hashScreenRegion(screen tcell.Screen, rect Rect) uint64 {
	if rect.Width <= 0 || rect.Height <= 0 {
		return 0
	}
	hsh := uint64(14695981039346656037)
	for y := rect.Y; y < rect.Y+rect.Height; y++ {
		for x := rect.X; x < rect.X+rect.Width; x++ {
			str, sty, width := screen.Get(x, y)
			hsh ^= uint64(width)
			hsh *= 1099511628211
			for i := 0; i < len(str); i++ {
				hsh ^= uint64(str[i])
				hsh *= 1099511628211
			}
			fg, bg, attr := tcellshim.StyleParts(sty)
			hsh ^= uint64(fg)
			hsh *= 1099511628211
			hsh ^= uint64(bg)
			hsh *= 1099511628211
			hsh ^= uint64(attr)
			hsh *= 1099511628211
		}
	}
	return hsh
}

// The indicator's arrow and edge follow where the driver is drawn, not its identity, in the full
// render and in the partial nav repaint.
func TestQuickViewIndicatorFollowsSwappedPanes(t *testing.T) {
	t.Parallel()
	const w, h = 80, 24
	for _, tc := range []struct {
		name        string
		driver      int
		orientation SplitOrientation
		want        string
		atEnd       bool // right-aligned
	}{
		{"primary drawn right", PrimaryPanel, SplitHorizontal, "← Quick view", false},
		{"secondary drawn left", SecondaryPanel, SplitHorizontal, "Quick view →", true},
		{"primary drawn bottom", PrimaryPanel, SplitVertical, "↑ Quick view", false},
		{"secondary drawn top", SecondaryPanel, SplitVertical, "Quick view ↓", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			model := Model{
				ViewMode: ViewBrowser, SwapPanes: true, SplitOrientation: tc.orientation,
				ActivePanel: tc.driver, QuickViewEnabled: true, QuickViewPanel: tc.driver,
				Primary:   panel.State{Path: pathloc.MustParse("/meadow")},
				Secondary: panel.State{Path: pathloc.MustParse("/harbor")},
			}
			layout := CalculateLayoutWithOrientation(w, h, false, PanelPaneSplit{
				ActivePanel: tc.driver, ActivePercent: 50, InactivePercent: 50, SwapPanes: true,
			}, tc.orientation, 0, 0, false, false)
			rect := layout.Primary
			if tc.driver == SecondaryPanel {
				rect = layout.Secondary
			}
			y := rect.Y + rect.Height - 1
			check := func(paint string, screen tcell.Screen) {
				t.Helper()
				row := tcelltest.TextAt(screen, rect.X+1, y, rect.Width-2)
				ok := strings.HasPrefix(row, " "+tc.want+" ")
				if tc.atEnd {
					ok = strings.HasSuffix(row, " "+tc.want+" ")
				}
				if !ok {
					t.Errorf("%s: driver edge = %q, want %q (at end: %v)", paint, row, tc.want, tc.atEnd)
				}
			}
			full := tcelltest.NewScreen(t, w, h)
			Render(full, model, theme.Default())
			check("full", full)
			partial := tcelltest.NewScreen(t, w, h)
			if !PaintBrowserListNavPanelOnly(partial, layout, model, theme.Default(), tc.driver) {
				t.Fatal("partial paint declined")
			}
			check("partial", partial)
		})
	}
}
