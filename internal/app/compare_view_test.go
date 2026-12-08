package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v3"
	comparepkg "github.com/paranoidi/paras-commander/internal/compare"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/menu"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

func TestCompareViewFooterEscFirst(t *testing.T) {
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, t.TempDir())
	app.model.ViewMode = ui.ViewCompare
	app.model.CompareView.IgnoreEmpty = true
	keys := app.activeFooterKeys()
	if len(keys) == 0 {
		t.Fatal("footer keys empty")
	}
	if keys[0] != menu.FooterEscClose {
		t.Fatalf("footer[0] = %+v, want Esc Close", keys[0])
	}
	var foundMerge bool
	for _, fk := range keys {
		if fk.Key == tcell.KeyF5 && fk.Hint == "Merge" {
			foundMerge = true
		}
	}
	if !foundMerge {
		t.Fatalf("footer missing F5 Merge: %+v", keys)
	}
	var foundToggleEmpty bool
	for _, fk := range keys {
		if fk.Hint == "Show empty" || fk.Hint == "Ignore empty" {
			foundToggleEmpty = true
		}
	}
	if !foundToggleEmpty {
		t.Fatalf("footer missing toggle-empty hint: %+v", keys)
	}
	var foundMenu bool
	for _, fk := range keys {
		if fk.Key == tcell.KeyF9 && fk.Hint == "Menu" {
			foundMenu = true
		}
	}
	if !foundMenu {
		t.Fatalf("footer missing F9 Menu: %+v", keys)
	}
}

func TestCompareViewAltFOpensFilterDialog(t *testing.T) {
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, t.TempDir())
	app.model.ViewMode = ui.ViewCompare

	app.handleCompareViewKey(tcell.NewEventKey(tcell.KeyRune, "f", tcell.ModAlt))
	if !app.model.FilterDialog.Open || app.model.FilterDialog.Target != dialog.FilterTargetCompare {
		t.Fatal("Alt+F in compare should open the Filter dialog for compare rows")
	}
}

func TestCompareViewOpenIgnoresEmptyByDefault(t *testing.T) {
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, t.TempDir())
	left := pathloc.MustParse(t.TempDir())
	right := pathloc.MustParse(t.TempDir())
	app.model.Primary.Path = left
	app.model.Secondary.Path = right

	app.openComparePanels()
	if !app.model.CompareView.IgnoreEmpty {
		t.Fatal("open: IgnoreEmpty = false, want true")
	}
}

func TestCompareViewToggleEmpty(t *testing.T) {
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, t.TempDir())
	app.model.ViewMode = ui.ViewCompare
	app.model.CompareView = ui.CompareViewState{IgnoreEmpty: true, Filter: comparepkg.FilterAll}
	app.model.CompareSnapshot = comparepkg.Snapshot{
		Rows: []comparepkg.Row{
			{Kind: comparepkg.KindPrimaryOnly, PrimaryRel: "empty.txt", Size: 0, HashDone: true},
			{Kind: comparepkg.KindPrimaryOnly, PrimaryRel: "data.bin", Size: 10, HashDone: true},
		},
	}

	if n := len(app.compareCtrl.FilteredRows()); n != 1 {
		t.Fatalf("filtered with ignore = %d, want 1", n)
	}
	if !app.tryDispatchCompare(keymap.ActionCompareToggleEmpty) {
		t.Fatal("toggle-empty not dispatched")
	}
	if app.model.CompareView.IgnoreEmpty {
		t.Fatal("after toggle: IgnoreEmpty still true")
	}
	if n := len(app.compareCtrl.FilteredRows()); n != 2 {
		t.Fatalf("filtered after show = %d, want 2", n)
	}
	keys := app.activeFooterKeys()
	var foundToggleEmpty bool
	for _, fk := range keys {
		if fk.Hint == "Ignore empty" || fk.Hint == "Show empty" {
			foundToggleEmpty = true
		}
	}
	if !foundToggleEmpty {
		t.Fatalf("footer missing toggle-empty hint after toggle: %+v", keys)
	}
}

// TestCompareViewViMotionHJKLOnlyWhenModeOn verifies 'h'/'l' move the column focus like the
// arrow keys only while vi-motion mode is on, mirroring the browser's own hjkl gating.
func TestCompareViewViMotionHJKLOnlyWhenModeOn(t *testing.T) {
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, t.TempDir())
	app.model.ViewMode = ui.ViewCompare
	app.model.CompareView = ui.CompareViewState{FocusColumn: ui.CompareColumnSecondary}
	app.model.CompareSnapshot = comparepkg.Snapshot{
		Rows: []comparepkg.Row{
			{PrimaryRel: "a.txt", SecondaryRel: "b.txt", Kind: comparepkg.KindContentDiff, HashDone: true},
		},
	}

	app.handleCompareViewKey(tcell.NewEventKey(tcell.KeyRune, "h", tcell.ModNone))
	if app.model.CompareView.FocusColumn != ui.CompareColumnSecondary {
		t.Fatalf("vi-motion off: 'h' moved FocusColumn to %v, want unchanged secondary", app.model.CompareView.FocusColumn)
	}

	app.model.ViMotionMode = true
	app.handleCompareViewKey(tcell.NewEventKey(tcell.KeyRune, "h", tcell.ModNone))
	if app.model.CompareView.FocusColumn != ui.CompareColumnPrimary {
		t.Fatalf("vi-motion on: 'h' FocusColumn = %v, want primary", app.model.CompareView.FocusColumn)
	}
	app.handleCompareViewKey(tcell.NewEventKey(tcell.KeyRune, "l", tcell.ModNone))
	if app.model.CompareView.FocusColumn != ui.CompareColumnSecondary {
		t.Fatalf("vi-motion on: 'l' FocusColumn = %v, want secondary", app.model.CompareView.FocusColumn)
	}
}

// TestCompareViewViMotionLeaderLetterOnlyWhenModeOn verifies a bound leader-menu letter (here
// 'c', compare.close) fires its action directly only while vi-motion mode is on.
func TestCompareViewViMotionLeaderLetterOnlyWhenModeOn(t *testing.T) {
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, t.TempDir())
	app.model.ViewMode = ui.ViewCompare

	app.handleCompareViewKey(tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModNone))
	if app.model.ViewMode != ui.ViewCompare {
		t.Fatal("vi-motion off: 'c' must not close the compare view")
	}

	app.model.ViMotionMode = true
	app.handleCompareViewKey(tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModNone))
	if app.model.ViewMode != ui.ViewBrowser {
		t.Fatalf("vi-motion on: 'c' should dispatch compare.close directly, ViewMode = %v", app.model.ViewMode)
	}
}

func TestCompareViewLeftRightColumnFocus(t *testing.T) {
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, t.TempDir())
	app.model.ViewMode = ui.ViewCompare
	app.model.CompareView = ui.CompareViewState{FocusColumn: ui.CompareColumnSecondary}
	app.model.CompareSnapshot = comparepkg.Snapshot{
		Rows: []comparepkg.Row{
			{PrimaryRel: "a.txt", SecondaryRel: "b.txt", Kind: comparepkg.KindContentDiff, HashDone: true},
		},
	}

	app.handleCompareViewKey(tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModNone))
	if app.model.CompareView.FocusColumn != ui.CompareColumnPrimary {
		t.Fatalf("after left: FocusColumn = %v, want primary", app.model.CompareView.FocusColumn)
	}

	app.handleCompareViewKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone))
	if app.model.CompareView.FocusColumn != ui.CompareColumnSecondary {
		t.Fatalf("after right: FocusColumn = %v, want secondary", app.model.CompareView.FocusColumn)
	}
}

func TestCompareViewAltArrowsLeaveColumnFocus(t *testing.T) {
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, t.TempDir())
	app.model.ViewMode = ui.ViewCompare
	app.model.CompareView = ui.CompareViewState{FocusColumn: ui.CompareColumnSecondary}
	before := app.focusedPanel().PathString()

	app.handleCompareViewKey(tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModAlt))
	if app.model.CompareView.FocusColumn != ui.CompareColumnSecondary {
		t.Fatalf("Alt+Left moved column focus to %v", app.model.CompareView.FocusColumn)
	}
	if app.model.ViewMode != ui.ViewCompare || app.focusedPanel().PathString() != before {
		t.Fatalf("Alt+Left acted: view %v, path %q", app.model.ViewMode, app.focusedPanel().PathString())
	}
}

func TestCompareViewOpenUsesPrimaryColumnFocus(t *testing.T) {
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, t.TempDir())
	left := pathloc.MustParse(t.TempDir())
	right := pathloc.MustParse(t.TempDir())
	app.model.Primary.Path = left
	app.model.Secondary.Path = right

	app.openComparePanels()
	if app.model.ViewMode != ui.ViewCompare {
		t.Fatal("compare view did not open")
	}
	if app.model.CompareView.FocusColumn != ui.CompareColumnPrimary {
		t.Fatalf("open FocusColumn = %v, want primary", app.model.CompareView.FocusColumn)
	}
}

func TestCompareViewF9OpensCompareMenu(t *testing.T) {
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, t.TempDir())
	left := pathloc.MustParse(t.TempDir())
	right := pathloc.MustParse(t.TempDir())
	app.model.Primary.Path = left
	app.model.Secondary.Path = right
	app.openComparePanels()

	defs := menu.ActiveDefinitions(app.model.MenuDefinitions)
	if len(defs) == 0 {
		t.Fatal("compare view has no menu definitions")
	}
	if defs[0].ID != menu.TopCompare {
		t.Fatalf("open first menu = %s, want TopCompare", defs[0].ID)
	}
	for _, def := range defs {
		switch def.ID {
		case menu.TopPanelLeft, menu.TopPanelRight, menu.TopCommand, menu.TopOptions:
			t.Fatalf("compare view menu bar includes unavailable top menu %q", def.Label)
		}
		for _, item := range def.Items {
			switch item.Action {
			case keymap.ActionFileEdit, keymap.ActionFileView, keymap.ActionCopy, keymap.ActionMove:
				t.Fatalf("compare view menu includes browser file op %q", item.Label)
			}
		}
	}

	app.dispatch(keymap.ActionAppOpenMenu)
	if !app.model.Menu.Open {
		t.Fatal("F9/open-menu did not open the compare menu bar")
	}
	if app.model.Menu.ActiveMenu != menu.DefaultIndexCompare() {
		t.Fatalf("ActiveMenu = %d, want DefaultIndexCompare", app.model.Menu.ActiveMenu)
	}

	var closeItem menu.Item
	var foundClose bool
	for _, item := range defs[0].Items {
		if item.Action == keymap.ActionCompareClose {
			closeItem = item
			foundClose = true
			break
		}
	}
	if !foundClose {
		t.Fatal("compare actions menu missing close")
	}
	app.activateMenuSelection(defs[0], closeItem)
	if app.model.ViewMode != ui.ViewBrowser {
		t.Fatalf("activating close: ViewMode = %v, want browser", app.model.ViewMode)
	}
}

func TestCompareViewKeyRightVisuallyFocusesRightColumn(t *testing.T) {
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, t.TempDir())
	app.model.ViewMode = ui.ViewCompare
	app.model.CompareSnapshot = comparepkg.Snapshot{
		PrimaryRoot:   pathloc.MustParse("/left-root"),
		SecondaryRoot: pathloc.MustParse("/right-root"),
		Phase:         comparepkg.PhaseDone,
		Rows: []comparepkg.Row{
			{PrimaryRel: "alpha.txt", SecondaryRel: "beta.txt", Kind: comparepkg.KindContentDiff, HashDone: true},
		},
	}
	app.model.CompareView = ui.CompareViewState{
		Selected:    0,
		Filter:      comparepkg.FilterAll,
		FocusColumn: ui.CompareColumnPrimary,
	}

	app.render()
	leftX, rightX, lineY := compareViewColumnCoords(t, app)
	styles := theme.Default()
	if !compareColumnHasCursorBG(screen, styles, leftX, lineY) {
		t.Fatal("open: left column should have cursor background")
	}
	if compareColumnHasCursorBG(screen, styles, rightX, lineY) {
		t.Fatal("open: right column should not have cursor background")
	}

	_, _ = app.handleKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone))
	app.render()
	if app.model.CompareView.FocusColumn != ui.CompareColumnSecondary {
		t.Fatalf("after right: FocusColumn = %v, want secondary", app.model.CompareView.FocusColumn)
	}
	if compareColumnHasCursorBG(screen, styles, leftX, lineY) {
		t.Fatal("after right: left column should not have cursor background")
	}
	if !compareColumnHasCursorBG(screen, styles, rightX, lineY) {
		t.Fatal("after right: right column should have cursor background")
	}
}

func TestCompareViewKeyDownScrollsBeforeCursorLeavesViewport(t *testing.T) {
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, t.TempDir())
	app.model.ViewMode = ui.ViewCompare
	app.config.UI.Scroll.Mode = "minimal"
	app.syncScrollFromConfig()
	t.Cleanup(func() { ui.SetListScroll(panel.ScrollModeEdge, 0) })

	visible := app.compareVisibleRows()
	if visible < 3 {
		t.Fatalf("compareVisibleRows() = %d, want >= 3", visible)
	}
	rows := make([]comparepkg.Row, visible+3)
	for i := range rows {
		name := fmt.Sprintf("entry-%02d.txt", i)
		rows[i] = comparepkg.Row{
			PrimaryRel: name, SecondaryRel: name,
			Kind: comparepkg.KindEqual, HashDone: true,
		}
	}
	app.model.CompareSnapshot = comparepkg.Snapshot{
		PrimaryRoot:   pathloc.MustParse("/left-root"),
		SecondaryRoot: pathloc.MustParse("/right-root"),
		Phase:         comparepkg.PhaseDone,
		Rows:          rows,
	}
	app.model.CompareView = ui.CompareViewState{Selected: 0, Filter: comparepkg.FilterAll}

	for i := 0; i < visible; i++ {
		app.handleCompareViewKey(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone))
	}
	st := app.model.CompareView
	if st.Selected != visible {
		t.Fatalf("Selected = %d, want %d", st.Selected, visible)
	}
	if st.ListScroll != 1 {
		t.Fatalf("ListScroll = %d, want 1 (scroll as soon as cursor would leave viewport)", st.ListScroll)
	}
	if st.Selected < st.ListScroll || st.Selected >= st.ListScroll+visible {
		t.Fatalf("Selected %d outside visible window [%d, %d)", st.Selected, st.ListScroll, st.ListScroll+visible)
	}
}

func compareViewColumnCoords(t *testing.T, app *App) (leftX, rightX, lineY int) {
	t.Helper()
	width, height := app.screen.Size()
	layout := app.layoutForTerminalSize(width, height)
	rect := ui.MergeTwinPanelRects(layout.Primary, layout.Secondary, app.model.SplitOrientation)
	contentX := rect.X + 2
	contentW := rect.Width - 4
	pathW := (contentW - 2 - 1) / 2
	statusX := contentX + pathW
	rightX = statusX + 2 + 1
	return contentX, rightX, rect.Y + 2
}

func compareColumnHasCursorBG(screen tcell.Screen, styles *theme.Theme, x, y int) bool {
	_, activeBG, _ := tcellshim.StyleParts(styles.PanelCursorActive)
	for dx := 0; dx < 8; dx++ {
		ch, st, _ := screen.Get(x+dx, y)
		if ch != "" && ch != " " {
			_, bg, _ := tcellshim.StyleParts(st)
			return bg == activeBG
		}
	}
	_, st, _ := screen.Get(x, y)
	_, bg, _ := tcellshim.StyleParts(st)
	return bg == activeBG
}

func TestCompareViewDeleteOpensDialogForFocusedColumnCursor(t *testing.T) {
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, t.TempDir())
	left, right := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(right, "lantern.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.model.ViewMode = ui.ViewCompare
	app.model.CompareView = ui.CompareViewState{Filter: comparepkg.FilterAll, FocusColumn: ui.CompareColumnSecondary}
	app.model.CompareSnapshot = comparepkg.Snapshot{
		PrimaryRoot:   pathloc.MustParse(left),
		SecondaryRoot: pathloc.MustParse(right),
		Rows:          []comparepkg.Row{{Kind: comparepkg.KindSecondaryOnly, SecondaryRel: "lantern.txt", Size: 1, HashDone: true}},
	}

	if !app.tryDispatchCompare(keymap.ActionFileDelete) {
		t.Fatal("file.delete not handled in compare")
	}
	fd := app.model.FileDialog
	if !fd.Open || fd.DialogType != dialog.FileDialogDelete || len(fd.DeleteEntries) != 1 ||
		fd.DeleteEntries[0].Path != filepath.Join(right, "lantern.txt") {
		t.Fatalf("delete dialog = %+v", fd)
	}
}

// With swapped panes the left column belongs to the Secondary panel: confirming a delete clears
// that panel's selection and leaves the other panel's alone.
func TestCompareViewDeleteClearsFocusedPanelSelectionWhenSwapped(t *testing.T) {
	screen := newScreen(t, 100, 30)
	app := newApp(t, screen, t.TempDir())
	left, right := t.TempDir(), t.TempDir()
	doomed := writeCompareFile(t, left, "orchard/lantern.txt", "left")
	kept := writeCompareFile(t, right, "quarry/willow.txt", "right")
	openCompareOn(t, app, left, right)
	app.model.CompareView.SwapPanels = true
	focused, other := app.panelByID(ui.SecondaryPanel), app.panelByID(ui.PrimaryPanel)
	focused.AddSelection(doomed)
	other.AddSelection(kept)

	pressKey(t, app, tcell.KeyF8, tcell.ModNone)
	settleFileOpProbe(t, app)
	fd := app.model.FileDialog
	if !fd.Open || fd.DialogType != dialog.FileDialogDelete || len(fd.DeleteEntries) != 1 || fd.DeleteEntries[0].Path != doomed {
		t.Fatalf("delete dialog = %+v", fd)
	}
	app.dialogCtrl.ExecuteFileDialog()

	if len(focused.SelectedPaths) != 0 {
		t.Fatalf("focused panel's selection = %v, want empty", focused.SelectedPaths)
	}
	if !other.IsSelectedPath(kept) {
		t.Fatalf("other panel's selection was cleared: %v", other.SelectedPaths)
	}
}

// A selected path highlights in its own column whichever panel holds that column's selection.
func TestCompareViewHighlightsSelectionInEitherPaneOrder(t *testing.T) {
	for _, tc := range []struct {
		name      string
		swap      bool
		leftOwner int
		rightOwn  int
	}{
		{"normal", false, ui.PrimaryPanel, ui.SecondaryPanel},
		{"swapped", true, ui.SecondaryPanel, ui.PrimaryPanel},
	} {
		t.Run(tc.name, func(t *testing.T) {
			screen := newScreen(t, 100, 30)
			app := newApp(t, screen, t.TempDir())
			app.model.ViewMode = ui.ViewCompare
			app.model.CompareView = ui.CompareViewState{Filter: comparepkg.FilterAll, SwapPanels: tc.swap}
			app.model.CompareSnapshot = comparepkg.Snapshot{
				PrimaryRoot:   pathloc.MustParse("/left-root"),
				SecondaryRoot: pathloc.MustParse("/right-root"),
				Phase:         comparepkg.PhaseDone,
				Rows: []comparepkg.Row{
					{Kind: comparepkg.KindContentDiff, PrimaryRel: "anchor.txt", SecondaryRel: "anchor.txt", Size: 1, HashDone: true},
					{Kind: comparepkg.KindContentDiff, PrimaryRel: "lantern.txt", SecondaryRel: "lantern.txt", Size: 1, HashDone: true},
					{Kind: comparepkg.KindContentDiff, PrimaryRel: "willow.txt", SecondaryRel: "willow.txt", Size: 1, HashDone: true},
				},
			}
			app.panelByID(tc.leftOwner).AddSelection("/left-root/lantern.txt")
			app.panelByID(tc.rightOwn).AddSelection("/right-root/willow.txt")
			app.render()

			leftX, rightX, lineY := compareViewColumnCoords(t, app)
			fg := func(x, y int) tcell.Color {
				t.Helper()
				for dx := 0; dx < 12; dx++ {
					if ch, st, _ := screen.Get(x+dx, y); ch != "" && ch != " " {
						f, _, _ := tcellshim.StyleParts(st)
						return f
					}
				}
				t.Fatalf("no text at (%d,%d)", x, y)
				return tcell.ColorDefault
			}
			selected, _, _ := tcellshim.StyleParts(app.styles.PanelListingSelectedStyle(false))
			if got := fg(leftX, lineY+1); got != selected {
				t.Errorf("selected left path fg = %v, want %v", got, selected)
			}
			if got := fg(rightX, lineY+2); got != selected {
				t.Errorf("selected right path fg = %v, want %v", got, selected)
			}
			if got := fg(rightX, lineY+1); got == selected {
				t.Error("unselected right path is highlighted")
			}
			if got := fg(leftX, lineY+2); got == selected {
				t.Error("unselected left path is highlighted")
			}
		})
	}
}

// TestCompareViewExternalBrowserUsesFocusedColumn verifies M-x reveals the focused side's
// file directory, and that side's root when the row has no entry there.
func TestCompareViewExternalBrowserUsesFocusedColumn(t *testing.T) {
	left, right := t.TempDir(), t.TempDir()
	for _, d := range []string{filepath.Join(left, "orchard"), filepath.Join(right, "harbor")} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var opened []string
	old := runDetachedXDGOpen
	runDetachedXDGOpen = func(p string) error { opened = append(opened, p); return nil }
	t.Cleanup(func() { runDetachedXDGOpen = old })

	app := newApp(t, newScreen(t, 80, 24), left)
	app.panelByID(ui.SecondaryPanel).Path = pathloc.MustParse(right)
	app.model.ViewMode = ui.ViewCompare
	app.model.CompareSnapshot = comparepkg.Snapshot{
		PrimaryRoot:   pathloc.MustParse(left),
		SecondaryRoot: pathloc.MustParse(right),
		Phase:         comparepkg.PhaseDone,
		Rows: []comparepkg.Row{
			{PrimaryRel: "orchard/lantern.txt", SecondaryRel: "harbor/lantern.txt", Kind: comparepkg.KindContentDiff, HashDone: true},
			{PrimaryRel: "orchard/pebble.txt", Kind: comparepkg.KindPrimaryOnly, HashDone: true},
		},
	}
	app.model.CompareView = ui.CompareViewState{Filter: comparepkg.FilterAll, FocusColumn: ui.CompareColumnSecondary}
	altX := tcell.NewEventKey(tcell.KeyRune, "x", tcell.ModAlt)

	_, _ = app.handleKey(altX)
	app.model.CompareView.FocusColumn = ui.CompareColumnPrimary
	_, _ = app.handleKey(altX)
	app.model.CompareView.FocusColumn = ui.CompareColumnSecondary
	app.model.CompareView.Selected = 1
	_, _ = app.handleKey(altX)

	want := []string{filepath.Join(right, "harbor"), filepath.Join(left, "orchard"), right}
	if fmt.Sprint(opened) != fmt.Sprint(want) {
		t.Fatalf("opened = %v, want %v", opened, want)
	}
}

// TestCompareCategoryChords verifies the Ctrl+arrow chords replace the Category checkboxes,
// keep the name filter, and shadow the global tree expand/collapse chords in this view.
func TestCompareCategoryChords(t *testing.T) {
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, t.TempDir())
	left, right := t.TempDir(), t.TempDir()
	writeCompareFile(t, left, "lantern.txt", "same")
	writeCompareFile(t, right, "lantern.txt", "same")
	writeCompareFile(t, left, "meadow.txt", "left")
	writeCompareFile(t, right, "orchard.txt", "right")
	writeCompareFile(t, left, "quiver.txt", "aa")
	writeCompareFile(t, right, "quiver.txt", "bbb")
	writeCompareFile(t, left, "harbor.txt", "drifting cargo")
	writeCompareFile(t, right, "willow.txt", "drifting cargo")
	openCompareOn(t, app, left, right)
	waitCompareDone(t, app)
	nameFilter := func(string) bool { return true }
	app.model.CompareView.NameFilter = nameFilter
	app.model.CompareView.NameFilterLabel = "keep"

	for _, tc := range []struct {
		key  tcell.Key
		mod  tcell.ModMask
		want comparepkg.Filter
		rows int
	}{
		{tcell.KeyLeft, tcell.ModCtrl, comparepkg.FilterPrimaryOnly, 1},
		{tcell.KeyRight, tcell.ModCtrl, comparepkg.FilterSecondaryOnly, 1},
		{tcell.KeyDown, tcell.ModCtrl, comparepkg.FilterContentDiff, 1},
		{tcell.KeyDown, tcell.ModCtrl | tcell.ModAlt, comparepkg.FilterRelocated, 1},
		{tcell.KeyUp, tcell.ModCtrl, comparepkg.FilterAll, 5},
	} {
		app.handleKey(tcell.NewEventKey(tc.key, "", tc.mod))
		st := app.model.CompareView
		if st.Filter != tc.want {
			t.Fatalf("key %v: filter = %v, want %v", tc.key, st.Filter, tc.want)
		}
		if n := len(app.compareCtrl.FilteredRows()); n != tc.rows {
			t.Fatalf("key %v: rows = %d, want %d", tc.key, n, tc.rows)
		}
		if st.NameFilter == nil || st.NameFilterLabel != "keep" {
			t.Fatalf("key %v: name filter was cleared", tc.key)
		}
		if st.FocusColumn != ui.CompareColumnPrimary {
			t.Fatalf("key %v: moved the column focus", tc.key)
		}
	}
}
