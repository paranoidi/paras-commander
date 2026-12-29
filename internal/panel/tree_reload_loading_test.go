package panel

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/testutil"
)

func touchTreeFile(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, p)
}

// treeLoadHarness records ScheduleTreeChildLoad requests and plays the app: CancelTreeChildLoads
// discards everything in flight, settle lands what is pending.
type treeLoadHarness struct {
	t          *testing.T
	s          *State
	pending    []string
	dispatched []string
}

func newTreeLoadHarness(t *testing.T, s *State) *treeLoadHarness {
	h := &treeLoadHarness{t: t, s: s}
	s.ScheduleTreeChildLoad = func(r TreeChildLoadRequest) bool {
		h.pending = append(h.pending, r.DirID)
		h.dispatched = append(h.dispatched, r.DirID)
		return true
	}
	s.CancelTreeChildLoads = func() { h.pending = nil }
	return h
}

// land applies the oldest pending load from disk.
func (h *treeLoadHarness) land() {
	h.t.Helper()
	id := h.pending[0]
	h.pending = h.pending[1:]
	entries, err := h.s.loadTreeChildren(id)
	h.s.ApplyTreeChildLoad(id, entries, err, 10)
}

func (h *treeLoadHarness) settle() {
	h.t.Helper()
	for n := 0; len(h.pending) > 0; n++ {
		if n > 100 {
			h.t.Fatal("loads never settle")
		}
		h.land()
	}
}

func (h *treeLoadHarness) refresh(prefetch map[string]TreePrefetchResult) {
	h.t.Helper()
	s := h.s
	be, _, _, _, err := s.fetchBackendEntries(s.Path)
	if err != nil {
		h.t.Fatal(err)
	}
	if _, err := s.ApplyPeriodicRefresh(s.Path, be, 10, nil, prefetch, true); err != nil {
		h.t.Fatal(err)
	}
}

func orchardTree(t *testing.T) (*State, string) {
	root := t.TempDir()
	orchard := filepath.Join(root, "orchard")
	touchTreeFile(t, filepath.Join(orchard, "ember.txt"))
	touchTreeFile(t, filepath.Join(root, "lantern.txt"))
	s, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	s.SetListLayout(ListLayoutTree, 10)
	return &s, orchard
}

func TestSameDirReloadRedispatchesFirstExpandInFlight(t *testing.T) {
	s, orchard := orchardTree(t)
	h := newTreeLoadHarness(t, s)
	if err := s.ExpandTreeCursorRow(10); err != nil {
		t.Fatal(err)
	}
	if len(h.dispatched) != 1 {
		t.Fatalf("dispatches = %v, want one", h.dispatched)
	}
	touchTreeFile(t, filepath.Join(s.Path.String(), "willow.txt"))
	h.refresh(nil)
	if len(h.dispatched) != 2 || h.dispatched[1] != orchard || len(h.pending) != 1 {
		t.Fatalf("dispatched = %v pending = %v, want orchard re-dispatched", h.dispatched, h.pending)
	}
	if n := findTreeNode(s.TreeRoots, orchard); n == nil || !n.Value.Loading {
		t.Fatal("orchard must be loading again after the reload")
	}
	h.settle()
	if !s.TreeExpanded[orchard] {
		t.Fatal("orchard must be expanded once the re-dispatched load lands")
	}
	if n := findTreeNode(s.TreeRoots, orchard); n == nil || n.Children == nil {
		t.Fatal("orchard children missing after the re-dispatched load")
	}
}

func TestSameDirReloadServesLoadingFolderFromPrefetch(t *testing.T) {
	s, orchard := orchardTree(t)
	h := newTreeLoadHarness(t, s)
	if err := s.ExpandTreeCursorRow(10); err != nil {
		t.Fatal(err)
	}
	entries, err := s.loadTreeChildren(orchard)
	if err != nil {
		t.Fatal(err)
	}
	h.refresh(map[string]TreePrefetchResult{orchard: {Entries: entries}})
	if len(h.dispatched) != 1 {
		t.Fatalf("dispatched = %v, want no re-dispatch when prefetch serves the folder", h.dispatched)
	}
	if !s.TreeExpanded[orchard] {
		t.Fatal("orchard must be expanded from prefetch")
	}
}

func TestNavigationBackReExpandsFolderThatWasLoading(t *testing.T) {
	s, orchard := orchardTree(t)
	h := newTreeLoadHarness(t, s)
	home := s.Path
	if err := s.ExpandTreeCursorRow(10); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	touchTreeFile(t, filepath.Join(other, "meadow", "harbor.txt"))
	otherLoc, err := pathloc.File(other)
	if err != nil {
		t.Fatal(err)
	}
	// Leaving remembers the expand intent (load() does this before applying the new listing).
	s.rememberCursorForPath(home.String())
	if err := s.ApplyListing(otherLoc, nil, "", 10, 0, false); err != nil {
		t.Fatal(err)
	}
	if len(h.pending) != 0 || s.TreeExpanded[orchard] {
		t.Fatalf("pending = %v expanded = %v, want the abandoned load gone in the other directory", h.pending, s.TreeExpanded[orchard])
	}
	be, _, _, _, err := s.fetchBackendEntries(home)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyListing(home, be, "", 10, 0, false); err != nil {
		t.Fatal(err)
	}
	if len(h.dispatched) != 2 || len(h.pending) != 1 || !s.TreeExpanded[orchard] {
		t.Fatalf("dispatched = %v pending = %v expanded = %v, want the load restarted on return", h.dispatched, h.pending, s.TreeExpanded[orchard])
	}
	h.settle()
	if n := findTreeNode(s.TreeRoots, orchard); n == nil || n.Children == nil || !s.TreeExpanded[orchard] {
		t.Fatal("orchard must be expanded with children after the restarted load lands")
	}
}

func TestCollapseDuringLoadTakesEffectAndLateResultStaysCollapsed(t *testing.T) {
	s, orchard := orchardTree(t)
	h := newTreeLoadHarness(t, s)
	pine := filepath.Join(orchard, "pine")
	touchTreeFile(t, filepath.Join(pine, "willow.txt"))
	if err := s.ExpandTreeCursorRow(10); err != nil {
		t.Fatal(err)
	}
	s.TreeExpanded[pine] = true // remembered nested expansion that a landing orchard would cascade into
	if err := s.CollapseTreeCursorRow(10); err != nil {
		t.Fatal(err)
	}
	if s.TreeExpanded[orchard] {
		t.Fatal("collapse during the load must clear the expand intent at once")
	}
	h.settle()
	n := findTreeNode(s.TreeRoots, orchard)
	if n == nil || n.Children == nil || n.Value.Loading {
		t.Fatal("late result must still attach the children")
	}
	if s.TreeExpanded[orchard] || s.VisibleEntryCount() != 2 {
		t.Fatalf("expanded = %v rows = %d, want orchard collapsed", s.TreeExpanded[orchard], s.VisibleEntryCount())
	}
	if len(h.dispatched) != 1 {
		t.Fatalf("dispatched = %v, want no nested load for a collapsed folder", h.dispatched)
	}
	// Expanding again uses the attached children without another fetch.
	if err := s.ExpandTreeCursorRow(10); err != nil {
		t.Fatal(err)
	}
	if !s.TreeExpanded[orchard] || len(h.dispatched) != 1 || s.VisibleEntryCount() != 4 {
		t.Fatalf("expanded = %v dispatched = %v rows = %d, want expanded from cache", s.TreeExpanded[orchard], h.dispatched, s.VisibleEntryCount())
	}
}

func TestCollapseThenReExpandDuringLoadDoesNotRefetch(t *testing.T) {
	s, orchard := orchardTree(t)
	h := newTreeLoadHarness(t, s)
	if err := s.ExpandTreeCursorRow(10); err != nil {
		t.Fatal(err)
	}
	if err := s.ToggleTreeExpand(10); err != nil { // collapse
		t.Fatal(err)
	}
	if err := s.ToggleTreeExpand(10); err != nil { // expand again, load still in flight
		t.Fatal(err)
	}
	if !s.TreeExpanded[orchard] || len(h.dispatched) != 1 {
		t.Fatalf("expanded = %v dispatched = %v, want intent set and no second fetch", s.TreeExpanded[orchard], h.dispatched)
	}
	h.settle()
	if n := findTreeNode(s.TreeRoots, orchard); n == nil || n.Children == nil || !s.TreeExpanded[orchard] {
		t.Fatal("orchard must be expanded once the load lands")
	}
	if s.VisibleEntryCount() != 3 {
		t.Fatalf("rows = %d, want orchard, its child and lantern", s.VisibleEntryCount())
	}
}

func TestFailedLoadClearsIntentAndRetries(t *testing.T) {
	s, orchard := orchardTree(t)
	h := newTreeLoadHarness(t, s)
	if err := s.ExpandTreeCursorRow(10); err != nil {
		t.Fatal(err)
	}
	h.pending = nil
	s.ApplyTreeChildLoad(orchard, nil, os.ErrPermission, 10)
	if s.TreeExpanded[orchard] {
		t.Fatal("a failed load must clear the expand intent")
	}
	if err := s.ExpandTreeCursorRow(10); err != nil {
		t.Fatal(err)
	}
	if len(h.dispatched) != 2 || !s.TreeExpanded[orchard] {
		t.Fatalf("dispatched = %v expanded = %v, want a retry fetch", h.dispatched, s.TreeExpanded[orchard])
	}
}

func TestCollapseAllDuringLoadDropsIntent(t *testing.T) {
	s, orchard := orchardTree(t)
	h := newTreeLoadHarness(t, s)
	if err := s.ExpandTreeCursorRow(10); err != nil {
		t.Fatal(err)
	}
	s.treeExpandAllDepth = 1 // partial-collapse path, not the clear-everything one
	s.CollapseAllTree(10)
	if s.TreeExpanded[orchard] || len(h.pending) != 0 {
		t.Fatalf("expanded = %v pending = %v, want the abandoned load's intent dropped", s.TreeExpanded[orchard], h.pending)
	}
	if err := s.ExpandTreeCursorRow(10); err != nil {
		t.Fatal(err)
	}
	if len(h.dispatched) != 2 {
		t.Fatalf("dispatched = %v, want a fresh fetch after the abandon", h.dispatched)
	}
}

func TestRefreshPlanSkipsFolderStillLoading(t *testing.T) {
	s, _ := orchardTree(t)
	newTreeLoadHarness(t, s)
	if err := s.ExpandTreeCursorRow(10); err != nil {
		t.Fatal(err)
	}
	if plan := s.TreeRefreshPlan(10, 4); len(plan) != 0 {
		t.Fatalf("plan = %v, want the loading folder left to its own fetch", plan)
	}
}

func TestExpandAllFullyCompletesAfterMidCascadeReload(t *testing.T) {
	root := t.TempDir()
	cedar := filepath.Join(root, "alder", "birch", "cedar")
	reed := filepath.Join(root, "willow", "reed")
	touchTreeFile(t, filepath.Join(cedar, "ember.txt"))
	touchTreeFile(t, filepath.Join(reed, "lantern.txt"))
	st, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	s := &st
	s.SetListLayout(ListLayoutTree, 10)
	h := newTreeLoadHarness(t, s)
	if err := s.ExpandAllTreeFully(10); err != nil {
		t.Fatal(err)
	}
	if len(h.pending) != 2 {
		t.Fatalf("pending = %v, want the two depth-0 dirs", h.pending)
	}
	h.land() // alder lands, willow still in flight
	touchTreeFile(t, filepath.Join(root, "orchard.txt"))
	h.refresh(nil)
	h.settle()
	for _, id := range []string{filepath.Join(root, "alder"), filepath.Join(root, "alder", "birch"), cedar, filepath.Join(root, "willow"), reed} {
		if !s.TreeExpanded[id] {
			t.Errorf("%s not expanded after cascade", id)
		}
	}
	if len(s.treeExpandAwait) != 0 || s.treeExpandAllAuto {
		t.Fatalf("quiet = %d auto = %v, want 0 and disarmed", len(s.treeExpandAwait), s.treeExpandAllAuto)
	}
}

func TestExpandAllFullyDrivenWhenReloadResolvesLevelFromPrefetch(t *testing.T) {
	root := t.TempDir()
	cedar := filepath.Join(root, "alder", "birch", "cedar")
	touchTreeFile(t, filepath.Join(cedar, "ember.txt"))
	st, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	s := &st
	s.SetListLayout(ListLayoutTree, 10)
	h := newTreeLoadHarness(t, s)
	if err := s.ExpandAllTreeFully(10); err != nil {
		t.Fatal(err)
	}
	alder := filepath.Join(root, "alder")
	entries, err := s.loadTreeChildren(alder)
	if err != nil {
		t.Fatal(err)
	}
	h.refresh(map[string]TreePrefetchResult{alder: {Entries: entries}})
	if len(h.pending) != 1 || h.pending[0] != filepath.Join(alder, "birch") {
		t.Fatalf("pending = %v, want the cascade to have moved on to birch", h.pending)
	}
	h.settle()
	if !s.TreeExpanded[cedar] || len(s.treeExpandAwait) != 0 || s.treeExpandAllAuto {
		t.Fatalf("cedar=%v quiet=%d auto=%v, want fully expanded and disarmed", s.TreeExpanded[cedar], len(s.treeExpandAwait), s.treeExpandAllAuto)
	}
}

// An empty directory is loaded once: its empty child list must not read as "never loaded",
// or every expand-all level and refresh re-fetches it and its loading icon flickers forever.
func TestEmptyTreeDirLoadsOnce(t *testing.T) {
	root := t.TempDir()
	hollow := filepath.Join(root, "hollow")
	if err := os.Mkdir(hollow, 0o755); err != nil {
		t.Fatal(err)
	}
	touchTreeFile(t, filepath.Join(root, "meadow", "pebble.txt"))
	st, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	s := &st
	s.SetListLayout(ListLayoutTree, 10)
	h := newTreeLoadHarness(t, s)
	if err := s.ExpandAllTreeFully(10); err != nil {
		t.Fatal(err)
	}
	h.settle()
	baseline := s.LoadedTreeChildren()
	if _, ok := baseline[hollow]; !ok {
		t.Fatal("empty dir missing from loaded children; refresh would see it as changed every tick")
	}
	prefetch := make(map[string]TreePrefetchResult, len(baseline))
	for id, es := range baseline {
		prefetch[id] = TreePrefetchResult{Entries: es}
	}
	h.dispatched = nil
	h.refresh(prefetch)
	h.settle()
	n := 0
	for _, id := range h.dispatched {
		if id == hollow {
			n++
		}
	}
	if n != 0 {
		t.Fatalf("empty dir re-dispatched %d times on refresh, want 0 (%v)", n, h.dispatched)
	}
	if node := findTreeNode(s.TreeRoots, hollow); node == nil || node.Value.Loading {
		t.Fatalf("empty dir still loading: %+v", node)
	}
}

// A single-row expand already in flight when a cascade starts belongs to its first level, and one
// started beside a level does not end that level early.
func TestExpandAllFullyBesideSingleRowExpand(t *testing.T) {
	root := t.TempDir()
	dirs := []string{"apple", "birch", "cedar"}
	for _, d := range dirs {
		touchTreeFile(t, filepath.Join(root, d, "inner", "deep", "leaf.txt"))
	}
	for _, order := range [][]string{{"apple", "birch", "cedar"}, {"cedar", "birch", "apple"}} {
		st, err := New(root)
		if err != nil {
			t.Fatal(err)
		}
		s := &st
		s.SetListLayout(ListLayoutTree, 10)
		h := newTreeLoadHarness(t, s)
		if err := s.setTreeNodeExpanded(filepath.Join(root, "apple"), 0, true, false); err != nil {
			t.Fatal(err)
		}
		if err := s.ExpandAllTreeFully(10); err != nil {
			t.Fatal(err)
		}
		for i, d := range order {
			id := filepath.Join(root, d)
			entries, err := s.loadTreeChildren(id)
			if err != nil {
				t.Fatal(err)
			}
			s.ApplyTreeChildLoad(id, entries, nil, 10)
			if want := 1; i < len(order)-1 && s.treeExpandAllDepth != want {
				t.Fatalf("depth = %d after %d of 3 loads, want %d", s.treeExpandAllDepth, i+1, want)
			}
		}
		h.settle()
		for _, d := range dirs {
			if id := filepath.Join(root, d, "inner", "deep"); !s.TreeExpanded[id] {
				t.Errorf("order %v: %s not expanded", order, id)
			}
		}
		if len(s.treeExpandAwait) != 0 || s.treeExpandAllAuto {
			t.Errorf("await = %v auto = %v, want empty and disarmed", s.treeExpandAwait, s.treeExpandAllAuto)
		}
	}
}

func TestSingleRowLoadBesideBatchRedrawsAndKeepsBatch(t *testing.T) {
	root := t.TempDir()
	touchTreeFile(t, filepath.Join(root, "alder", "birch", "leaf.txt"))
	touchTreeFile(t, filepath.Join(root, "alder", "cedar", "leaf.txt"))
	touchTreeFile(t, filepath.Join(root, "willow", "leaf.txt"))
	st, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	s := &st
	s.SetListLayout(ListLayoutTree, 10)
	alder, willow := filepath.Join(root, "alder"), filepath.Join(root, "willow")
	if err := s.setTreeNodeExpanded(alder, 0, true, false); err != nil {
		t.Fatal(err)
	}
	_ = newTreeLoadHarness(t, s)
	if err := s.deepenTreeUnderCursor(alder, 0, 10); err != nil {
		t.Fatal(err)
	}
	if err := s.setTreeNodeExpanded(willow, 0, true, false); err != nil {
		t.Fatal(err)
	}
	entries, err := s.loadTreeChildren(willow)
	if err != nil {
		t.Fatal(err)
	}
	if !s.ApplyTreeChildLoad(willow, entries, nil, 10) {
		t.Error("single-row load beside a batch did not redraw")
	}
	if len(s.treeExpandAwait) != 2 {
		t.Errorf("await = %v, want the two batch loads", s.treeExpandAwait)
	}
}

func TestExpandAllFullyDisarmsOnError(t *testing.T) {
	root := t.TempDir()
	touchTreeFile(t, filepath.Join(root, "alder", "leaf.txt"))
	st, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	s := &st
	s.SetListLayout(ListLayoutTree, 10)
	if err := os.RemoveAll(filepath.Join(root, "alder")); err != nil {
		t.Fatal(err)
	}
	if err := s.ExpandAllTreeFully(10); err == nil {
		t.Fatal("want an error for the vanished directory")
	}
	if s.treeExpandAllAuto {
		t.Fatal("cascade still armed after an error")
	}
}
