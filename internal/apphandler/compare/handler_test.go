package compare

import (
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	comparepkg "github.com/paranoidi/paras-commander/internal/compare"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/menu"
)

type compareHandlerHost struct{}

func (compareHandlerHost) PanelPlace(int) string { return "" }

func (compareHandlerHost) NavigatePanelToPath(int, string, string) error { return nil }
func (compareHandlerHost) TogglePanelSelection(int, string) bool         { return false }
func (compareHandlerHost) SetPanelSelections(int, []string, bool) int    { return 0 }
func (compareHandlerHost) ClearPanelSelection(int)                       {}
func (compareHandlerHost) SetTransientMessage(string, ui.MessageUrgency) {}
func (compareHandlerHost) ClearTransientMessage()                        {}
func (compareHandlerHost) CompareMenuDefinitions() []menu.Definition     { return nil }
func (compareHandlerHost) BrowserMenuDefinitions() []menu.Definition     { return nil }

func TestMoveColumnFocusMapsLeftRightToPrimarySecondary(t *testing.T) {
	model := &ui.Model{
		CompareView: ui.CompareViewState{Filter: comparepkg.FilterAll, FocusColumn: ui.CompareColumnSecondary},
		CompareSnapshot: comparepkg.Snapshot{
			Rows: []comparepkg.Row{
				{PrimaryRel: "a.txt", SecondaryRel: "b.txt", Kind: comparepkg.KindContentDiff, HashDone: true},
			},
		},
	}
	h := New(Deps{Host: compareHandlerHost{}, Model: model})

	h.MoveColumnFocus(-1)
	if model.CompareView.FocusColumn != ui.CompareColumnPrimary {
		t.Fatalf("left: FocusColumn = %v, want primary", model.CompareView.FocusColumn)
	}

	h.MoveColumnFocus(1)
	if model.CompareView.FocusColumn != ui.CompareColumnSecondary {
		t.Fatalf("right: FocusColumn = %v, want secondary", model.CompareView.FocusColumn)
	}
}

func TestOpenSetsPrimaryColumnFocus(t *testing.T) {
	model := &ui.Model{
		Primary:   panelStateAt(pathloc.MustParse("/a")),
		Secondary: panelStateAt(pathloc.MustParse("/b")),
	}
	h := New(Deps{Host: compareHandlerHost{}, Model: model})
	h.Open()
	defer h.Close()

	if model.CompareView.FocusColumn != ui.CompareColumnPrimary {
		t.Fatalf("open FocusColumn = %v, want primary", model.CompareView.FocusColumn)
	}
	if !model.CompareView.IgnoreEmpty {
		t.Fatal("open IgnoreEmpty = false, want true")
	}
}

func panelStateAt(p pathloc.Path) panel.State {
	s := panel.State{}
	s.Path = p
	return s
}

func TestCloseFiresOnCloseOnce(t *testing.T) {
	model := &ui.Model{
		Primary:   panelStateAt(pathloc.MustParse("/alpha")),
		Secondary: panelStateAt(pathloc.MustParse("/beta")),
	}
	h := New(Deps{Host: compareHandlerHost{}, Model: model})
	var calls atomic.Int32
	if !h.OpenPaths(pathloc.MustParse("/alpha"), pathloc.MustParse("/beta"), func() {
		calls.Add(1)
	}) {
		t.Fatal("OpenPaths failed")
	}
	h.Close()
	h.Close()
	if calls.Load() != 1 {
		t.Fatalf("onClose calls = %d, want 1", calls.Load())
	}
	if model.ViewMode != ui.ViewBrowser {
		t.Fatalf("ViewMode = %v, want browser", model.ViewMode)
	}
}

func TestRefreshDoesNotFireOnClose(t *testing.T) {
	model := &ui.Model{
		Primary:   panelStateAt(pathloc.MustParse("/alpha")),
		Secondary: panelStateAt(pathloc.MustParse("/beta")),
	}
	h := New(Deps{Host: compareHandlerHost{}, Model: model})
	var calls atomic.Int32
	if !h.OpenPaths(pathloc.MustParse("/alpha"), pathloc.MustParse("/beta"), func() {
		calls.Add(1)
	}) {
		t.Fatal("OpenPaths failed")
	}
	h.Refresh()
	if calls.Load() != 0 {
		t.Fatalf("Refresh fired onClose %d times, want 0", calls.Load())
	}
	if model.ViewMode != ui.ViewCompare {
		t.Fatalf("ViewMode = %v, want compare", model.ViewMode)
	}
	h.Close()
	if calls.Load() != 1 {
		t.Fatalf("Close onClose calls = %d, want 1", calls.Load())
	}
}

func TestOpenPathsOverlapLeavesViewUntouched(t *testing.T) {
	model := &ui.Model{
		ViewMode: ui.ViewDedup,
		DedupView: ui.DedupViewState{
			Marked: map[string]bool{"x": true},
		},
	}
	h := New(Deps{Host: compareHandlerHost{}, Model: model})
	parent := pathloc.MustParse("/warehouse")
	child := pathloc.MustParse("/warehouse/cellar")
	if h.OpenPaths(parent, child, func() { t.Fatal("onClose should not run") }) {
		t.Fatal("OpenPaths on overlapping trees: ok = true, want false")
	}
	if model.ViewMode != ui.ViewDedup {
		t.Fatalf("ViewMode = %v, want dedup", model.ViewMode)
	}
	if !model.DedupView.Marked["x"] {
		t.Fatal("dedup view state was modified")
	}
}

func TestDiscardReturnSkipsOnClose(t *testing.T) {
	model := &ui.Model{}
	h := New(Deps{Host: compareHandlerHost{}, Model: model})
	if !h.OpenPaths(pathloc.MustParse("/alpha"), pathloc.MustParse("/beta"), func() {
		t.Fatal("onClose should not run")
	}) {
		t.Fatal("OpenPaths failed")
	}
	h.DiscardReturn()
	h.Close()
	if model.ViewMode != ui.ViewBrowser {
		t.Fatalf("ViewMode = %v, want browser", model.ViewMode)
	}
}

func TestEnsureSelectionVisibleScrollsWhenCursorPastViewport(t *testing.T) {
	const visible = 5
	rows := make([]comparepkg.Row, 12)
	for i := range rows {
		name := fmt.Sprintf("row-%02d.txt", i)
		rows[i] = comparepkg.Row{PrimaryRel: name, SecondaryRel: name, Kind: comparepkg.KindEqual, HashDone: true}
	}
	model := &ui.Model{
		CompareView:     ui.CompareViewState{Filter: comparepkg.FilterAll, Selected: 0, ListScroll: 0},
		CompareSnapshot: comparepkg.Snapshot{Rows: rows, Phase: comparepkg.PhaseDone},
	}
	h := New(Deps{Host: compareHandlerHost{}, Model: model})

	// Cursor on last painted row (index visible-1) must not scroll yet.
	model.CompareView.Selected = visible - 1
	h.EnsureSelectionVisible(visible)
	if model.CompareView.ListScroll != 0 {
		t.Fatalf("at bottom of first page: ListScroll = %d, want 0", model.CompareView.ListScroll)
	}

	// One more Down must scroll so the selection stays in view.
	model.CompareView.Selected = visible
	h.EnsureSelectionVisible(visible)
	if model.CompareView.ListScroll != 1 {
		t.Fatalf("past viewport: ListScroll = %d, want 1", model.CompareView.ListScroll)
	}
	if model.CompareView.Selected < model.CompareView.ListScroll ||
		model.CompareView.Selected >= model.CompareView.ListScroll+visible {
		t.Fatalf("selected %d outside [%d, %d)", model.CompareView.Selected,
			model.CompareView.ListScroll, model.CompareView.ListScroll+visible)
	}
}

func TestCloseClearsFilterDialog(t *testing.T) {
	model := &ui.Model{
		Primary:   panelStateAt(pathloc.MustParse("/alpha")),
		Secondary: panelStateAt(pathloc.MustParse("/beta")),
	}
	h := New(Deps{Host: compareHandlerHost{}, Model: model})
	h.Open()
	h.OpenFilterDialog()
	if !model.CompareFilterDialog.Open {
		t.Fatal("filter dialog did not open")
	}
	h.Close()
	if model.CompareFilterDialog.Open {
		t.Fatal("filter dialog still open after Close")
	}
}

func TestRefreshClearsFilterDialog(t *testing.T) {
	model := &ui.Model{
		Primary:   panelStateAt(pathloc.MustParse("/alpha")),
		Secondary: panelStateAt(pathloc.MustParse("/beta")),
	}
	h := New(Deps{Host: compareHandlerHost{}, Model: model})
	h.Open()
	h.OpenFilterDialog()
	h.Refresh()
	if model.CompareFilterDialog.Open {
		t.Fatal("filter dialog still open after Refresh")
	}
	if model.ViewMode != ui.ViewCompare {
		t.Fatalf("ViewMode = %v, want compare", model.ViewMode)
	}
	h.Close()
}

func TestRefreshReplacesSessionAndCloseJoins(t *testing.T) {
	left := t.TempDir()
	right := t.TempDir()
	for i := 0; i < 20; i++ {
		name := fmt.Sprintf("willow-%02d.txt", i)
		if err := os.WriteFile(filepath.Join(left, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(right, name), []byte(name+"-b"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	model := &ui.Model{
		Primary:   panelStateAt(pathloc.MustParse(left)),
		Secondary: panelStateAt(pathloc.MustParse(right)),
	}
	h := New(Deps{Host: compareHandlerHost{}, Model: model})
	h.Open()
	h.Refresh()
	if model.ViewMode != ui.ViewCompare {
		t.Fatalf("ViewMode = %v, want compare after refresh", model.ViewMode)
	}
	h.Close()
	if model.ViewMode != ui.ViewBrowser {
		t.Fatalf("ViewMode = %v, want browser after close", model.ViewMode)
	}
}

func TestEnsureSelectionVisibleClampsMaxScroll(t *testing.T) {
	rows := make([]comparepkg.Row, 10)
	for i := range rows {
		rows[i] = comparepkg.Row{PrimaryRel: "f.txt", Kind: comparepkg.KindPrimaryOnly, HashDone: true}
	}
	model := &ui.Model{
		CompareView:     ui.CompareViewState{Filter: comparepkg.FilterAll, Selected: 9, ListScroll: 100},
		CompareSnapshot: comparepkg.Snapshot{Rows: rows, Phase: comparepkg.PhaseDone},
	}
	h := New(Deps{Host: compareHandlerHost{}, Model: model})
	h.EnsureSelectionVisible(4)
	if model.CompareView.ListScroll != 6 {
		t.Fatalf("ListScroll = %d, want 6 (max 10-4)", model.CompareView.ListScroll)
	}
}

func TestOpenWithSwappedPanesPutsVisualLeftPanelFirst(t *testing.T) {
	dirs := []string{t.TempDir(), t.TempDir()}
	model := &ui.Model{
		Primary:   panelStateAt(pathloc.MustParse(dirs[0])),
		Secondary: panelStateAt(pathloc.MustParse(dirs[1])),
		SwapPanes: true,
	}
	h := New(Deps{Host: compareHandlerHost{}, Model: model})
	h.Open()
	defer h.Close()

	if got := h.openedPrimary.String(); got != dirs[1] {
		t.Fatalf("compare left root = %q, want the visually-left (secondary) panel %q", got, dirs[1])
	}
	row := comparepkg.Row{PrimaryRel: "a.txt", SecondaryRel: "a.txt"}
	_, left, _, _ := h.sideOf(row, false)
	_, right, _, _ := h.sideOf(row, true)
	if left != ui.SecondaryPanel || right != ui.PrimaryPanel {
		t.Fatalf("sideOf panels left=%d right=%d, want secondary/primary", left, right)
	}
	// Refresh keeps the swap.
	h.Refresh()
	if got := h.openedPrimary.String(); got != dirs[1] {
		t.Fatalf("after refresh left root = %q, want %q", got, dirs[1])
	}
}

// A carousel quick view that forces its order draws the driver first; Compare's left column
// follows the drawing, not the swap preference.
func TestOpenWithForcedQuickViewOrderPutsDrawnLeftPanelFirst(t *testing.T) {
	dirs := []string{t.TempDir(), t.TempDir()}
	model := &ui.Model{
		Primary:                   panelStateAt(pathloc.MustParse(dirs[0])),
		Secondary:                 panelStateAt(pathloc.MustParse(dirs[1])),
		CarouselQuickViewOrdering: true,
		Inactive:                  ui.InactivePanelState{Mode: ui.InactiveQuickView, Driver: ui.SecondaryPanel},
	}
	model.Secondary.CarouselMode = true
	h := New(Deps{Host: compareHandlerHost{}, Model: model})
	h.Open()
	defer h.Close()

	if got := h.openedPrimary.String(); got != dirs[1] {
		t.Fatalf("compare left root = %q, want the forced-first (secondary) panel %q", got, dirs[1])
	}
	if got := model.CompareView.PanelID(false); got != ui.SecondaryPanel {
		t.Fatalf("left column panel = %d, want Secondary", got)
	}
	if model.SwapPanes {
		t.Fatal("Open wrote the swap preference")
	}
}
