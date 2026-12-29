package panel

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/paranoidi/paras-commander/internal/gitstatus"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/treeflat"
)

func TestToggleTreeExpandCollapseReusesCachedChildren(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	if err := os.Mkdir(meadow, 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(meadow, "harbor.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(meadow, "willow.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "beacon.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}
	if got := state.VisibleEntryCount(); got != 2 {
		t.Fatalf("VisibleEntryCount before expand = %d, want 2", got)
	}
	// Directories sort first, so the cursor should already be on the "meadow" row.
	entry, ok := state.CurrentEntry()
	if !ok || entry.Type != localfs.EntryDirectory {
		t.Fatalf("CurrentEntry = %+v ok=%v, want directory row", entry, ok)
	}

	if err := state.ToggleTreeExpand(10); err != nil {
		t.Fatalf("ToggleTreeExpand (expand): %v", err)
	}
	if got := state.VisibleEntryCount(); got != 4 {
		t.Fatalf("VisibleEntryCount after expand = %d, want 4 (2 top-level + 2 children)", got)
	}

	// Collapse must not drop the cached children.
	state.Cursor = 0
	if err := state.ToggleTreeExpand(10); err != nil {
		t.Fatalf("ToggleTreeExpand (collapse): %v", err)
	}
	if got := state.VisibleEntryCount(); got != 2 {
		t.Fatalf("VisibleEntryCount after collapse = %d, want 2", got)
	}

	// Remove the on-disk children so a re-fetch would be observable, then re-expand: the
	// cached children must still be shown (no re-read of the now-empty directory).
	if err := os.Remove(filepath.Join(meadow, "harbor.txt")); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if err := os.Remove(filepath.Join(meadow, "willow.txt")); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	state.Cursor = 0
	if err := state.ToggleTreeExpand(10); err != nil {
		t.Fatalf("ToggleTreeExpand (re-expand): %v", err)
	}
	if got := state.VisibleEntryCount(); got != 4 {
		t.Fatalf("VisibleEntryCount after re-expand = %d, want 4 (cached children, not re-fetched)", got)
	}
}

// TestApplyListingRebuildsTreeRowsOnNavigate is the regression test for the tree-mode navigation
// bug: after Left/Right (or Enter) navigation while in tree mode, VisibleEntry rows must reflect
// the new directory's entries, not the tree built from whichever directory tree mode was first
// toggled on in.
func TestApplyListingRebuildsTreeRowsOnNavigate(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "beacon.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "harbor.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(other, "willow.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}
	if got := state.VisibleEntryCount(); got != 1 {
		t.Fatalf("VisibleEntryCount in %s = %d, want 1", root, got)
	}

	if err := state.NavigateTo(other, "", 10); err != nil {
		t.Fatalf("NavigateTo(%s): %v", other, err)
	}

	if got := state.VisibleEntryCount(); got != 2 {
		t.Fatalf("VisibleEntryCount after navigating to %s = %d, want 2 (stale tree rows from %s)", other, got, root)
	}
	entry, _, ok := state.VisibleEntry(0)
	if !ok {
		t.Fatal("VisibleEntry(0) ok = false, want true")
	}
	if entry.Path != filepath.Join(other, "harbor.txt") {
		t.Fatalf("VisibleEntry(0).Path = %q, want harbor.txt under %s (got stale entry from %s)", entry.Path, other, root)
	}
}

// TestApplyListingSortsTreeRootsOnNavigate is the regression test for the ApplyListing
// TreeRoots-reseeded-before-ApplySort ordering bug: depth-0 tree rows must reflect the panel's
// active sort setting after navigating while in tree mode, not raw backend/filesystem order.
// Reverse-name sort is used so a fix-independent alphabetical backend read order (harbor before
// willow) would fail before the fix and pass after.
func TestApplyListingSortsTreeRootsOnNavigate(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "beacon.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "harbor.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(other, "willow.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	state.Sort = SortState{Mode: SortName, Reverse: true}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}

	if err := state.NavigateTo(other, "", 10); err != nil {
		t.Fatalf("NavigateTo(%s): %v", other, err)
	}

	if got := state.VisibleEntryCount(); got != 2 {
		t.Fatalf("VisibleEntryCount after navigate = %d, want 2", got)
	}
	entry0, _, ok := state.VisibleEntry(0)
	if !ok {
		t.Fatal("VisibleEntry(0) ok = false, want true")
	}
	entry1, _, ok := state.VisibleEntry(1)
	if !ok {
		t.Fatal("VisibleEntry(1) ok = false, want true")
	}
	if entry0.Name != "willow.txt" || entry1.Name != "harbor.txt" {
		t.Fatalf("VisibleEntry order = [%s, %s], want [willow.txt, harbor.txt] (reverse-name sort applied to depth-0 tree rows)", entry0.Name, entry1.Name)
	}
}

func TestSetListLayoutRoundTripPreservesFlatEntries(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "meadow"), 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "beacon.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	wantPaths := make([]string, len(state.Entries))
	for i, e := range state.Entries {
		wantPaths[i] = e.Path
	}

	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}
	if !state.SetListLayout(ListLayoutFlat, 10) {
		t.Fatal("SetListLayout(Flat) = false, want true")
	}
	if state.ListLayout != ListLayoutFlat {
		t.Fatalf("ListLayout = %v, want Flat", state.ListLayout)
	}
	if len(state.Entries) != len(wantPaths) {
		t.Fatalf("len(Entries) = %d, want %d", len(state.Entries), len(wantPaths))
	}
	for i, e := range state.Entries {
		if e.Path != wantPaths[i] {
			t.Fatalf("Entries[%d].Path = %q, want %q", i, e.Path, wantPaths[i])
		}
	}
}

func TestSetListLayoutBlockedByCarouselMode(t *testing.T) {
	root := t.TempDir()
	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	state.CarouselMode = true
	if state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = true while CarouselMode active, want false")
	}
	if state.ListLayout != ListLayoutFlat {
		t.Fatalf("ListLayout = %v, want Flat (blocked)", state.ListLayout)
	}
}

func TestToggleTreeExpandNoOpOnFileRow(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "lantern.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}
	before := state.VisibleEntryCount()
	if err := state.ToggleTreeExpand(10); err != nil {
		t.Fatalf("ToggleTreeExpand: %v", err)
	}
	if got := state.VisibleEntryCount(); got != before {
		t.Fatalf("VisibleEntryCount changed on file row: got %d, want %d", got, before)
	}
	if len(state.TreeExpanded) != 0 {
		t.Fatalf("TreeExpanded = %v, want empty (no-op on file row)", state.TreeExpanded)
	}
}

func TestExpandTreeCursorRow(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	nested := filepath.Join(meadow, "nested")
	deep := filepath.Join(nested, "deep")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(meadow, "harbor.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(nested, "valley.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(deep, "stone.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "beacon.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 20) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}

	rowOf := func(path string) int {
		t.Helper()
		for i := 0; i < state.VisibleEntryCount(); i++ {
			if e, _, ok := state.VisibleEntry(i); ok && e.Path == path {
				return i
			}
		}
		t.Fatalf("row for %s not found among %d visible rows", path, state.VisibleEntryCount())
		return -1
	}

	// Press 1: expand meadow (cursor starts on it — directories sort first).
	if err := state.ExpandTreeCursorRow(20); err != nil {
		t.Fatalf("ExpandTreeCursorRow press1: %v", err)
	}
	if !state.TreeExpanded[meadow] {
		t.Fatal("TreeExpanded[meadow] = false after press1")
	}
	if state.TreeExpanded[nested] {
		t.Fatal("TreeExpanded[nested] = true after press1, want still collapsed")
	}
	if got := state.VisibleEntryCount(); got != 4 {
		t.Fatalf("VisibleEntryCount after press1 = %d, want 4 (meadow + nested + harbor + beacon)", got)
	}

	// Press 2 on already-expanded meadow: deepen one level → expand nested.
	if err := state.ExpandTreeCursorRow(20); err != nil {
		t.Fatalf("ExpandTreeCursorRow press2: %v", err)
	}
	if !state.TreeExpanded[nested] {
		t.Fatal("TreeExpanded[nested] = false after press2, want expanded")
	}
	if state.TreeExpanded[deep] {
		t.Fatal("TreeExpanded[deep] = true after press2, want still collapsed")
	}
	entry, ok := state.CurrentEntry()
	if !ok || entry.Path != meadow {
		t.Fatalf("cursor after press2 = %+v ok=%v, want meadow", entry, ok)
	}
	if got := state.VisibleEntryCount(); got != 6 {
		t.Fatalf("VisibleEntryCount after press2 = %d, want 6", got)
	}

	// Press 3: deepen again → expand deep.
	if err := state.ExpandTreeCursorRow(20); err != nil {
		t.Fatalf("ExpandTreeCursorRow press3: %v", err)
	}
	if !state.TreeExpanded[deep] {
		t.Fatal("TreeExpanded[deep] = false after press3, want expanded")
	}
	if got := state.VisibleEntryCount(); got != 7 {
		t.Fatalf("VisibleEntryCount after press3 = %d, want 7", got)
	}

	// No-op on a file row.
	state.Cursor = rowOf(filepath.Join(meadow, "harbor.txt"))
	before := state.VisibleEntryCount()
	if err := state.ExpandTreeCursorRow(20); err != nil {
		t.Fatalf("ExpandTreeCursorRow (file row): %v", err)
	}
	if got := state.VisibleEntryCount(); got != before {
		t.Fatalf("VisibleEntryCount changed on file row: got %d, want %d", got, before)
	}
}

// TestExpandTreeCursorRowDeepensUnevenFrontier: when one child dir under the selection is already
// expanded and a sibling is still collapsed, one deepen press expands the sibling and the open
// child's children in the same frontier step.
func TestExpandTreeCursorRowDeepensUnevenFrontier(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	alpha := filepath.Join(meadow, "alpha")
	bravo := filepath.Join(meadow, "bravo")
	alphaChild := filepath.Join(alpha, "canyon")
	if err := os.MkdirAll(alphaChild, 0o755); err != nil {
		t.Fatalf("MkdirAll(alphaChild): %v", err)
	}
	if err := os.MkdirAll(bravo, 0o755); err != nil {
		t.Fatalf("MkdirAll(bravo): %v", err)
	}
	if err := os.WriteFile(filepath.Join(alphaChild, "river.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bravo, "harbor.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 20) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}

	rowOf := func(path string) int {
		t.Helper()
		for i := 0; i < state.VisibleEntryCount(); i++ {
			if e, _, ok := state.VisibleEntry(i); ok && e.Path == path {
				return i
			}
		}
		t.Fatalf("row for %s not found among %d visible rows", path, state.VisibleEntryCount())
		return -1
	}

	if err := state.ExpandTreeCursorRow(20); err != nil {
		t.Fatalf("ExpandTreeCursorRow(meadow): %v", err)
	}
	state.Cursor = rowOf(alpha)
	if err := state.ExpandTreeCursorRow(20); err != nil {
		t.Fatalf("ExpandTreeCursorRow(alpha): %v", err)
	}
	if !state.TreeExpanded[alpha] || state.TreeExpanded[bravo] || state.TreeExpanded[alphaChild] {
		t.Fatalf("precondition: alpha=%v bravo=%v alphaChild=%v",
			state.TreeExpanded[alpha], state.TreeExpanded[bravo], state.TreeExpanded[alphaChild])
	}

	state.Cursor = rowOf(meadow)
	if err := state.ExpandTreeCursorRow(20); err != nil {
		t.Fatalf("ExpandTreeCursorRow deepen: %v", err)
	}
	if !state.TreeExpanded[bravo] {
		t.Fatal("TreeExpanded[bravo] = false, want expanded (collapsed sibling)")
	}
	if !state.TreeExpanded[alphaChild] {
		t.Fatal("TreeExpanded[alphaChild] = false, want expanded (frontier under open alpha)")
	}
	entry, ok := state.CurrentEntry()
	if !ok || entry.Path != meadow {
		t.Fatalf("cursor after deepen = %+v ok=%v, want meadow", entry, ok)
	}
}

func TestCollapseTreeCursorRow(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	if err := os.Mkdir(meadow, 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(meadow, "harbor.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	// Outside tree mode: no-op.
	if err := state.CollapseTreeCursorRow(10); err != nil {
		t.Fatalf("CollapseTreeCursorRow (outside tree mode): %v", err)
	}

	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}

	// No-op: row is not expanded yet.
	if err := state.CollapseTreeCursorRow(10); err != nil {
		t.Fatalf("CollapseTreeCursorRow (not expanded): %v", err)
	}
	if got := state.VisibleEntryCount(); got != 1 {
		t.Fatalf("VisibleEntryCount = %d, want 1 (unchanged)", got)
	}

	if err := state.ExpandTreeCursorRow(10); err != nil {
		t.Fatalf("ExpandTreeCursorRow: %v", err)
	}
	if got := state.VisibleEntryCount(); got != 2 {
		t.Fatalf("VisibleEntryCount after expand = %d, want 2", got)
	}

	state.Cursor = 0
	if err := state.CollapseTreeCursorRow(10); err != nil {
		t.Fatalf("CollapseTreeCursorRow: %v", err)
	}
	if got := state.VisibleEntryCount(); got != 1 {
		t.Fatalf("VisibleEntryCount after collapse = %d, want 1", got)
	}
}

// TestCollapseTreeCursorRowJumpsToAndCollapsesParent covers the collapse-or-jump-to-parent
// behavior: when the cursor isn't itself sitting on an expanded directory, CollapseTreeCursorRow
// walks up to the immediate parent and collapses that instead of doing nothing.
func TestCollapseTreeCursorRowJumpsToAndCollapsesParent(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	nested := filepath.Join(meadow, "nested")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(meadow, "harbor.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(nested, "deep.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "beacon.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}

	// rowOf finds the visible row index for path (child listing order is not directories-
	// first, unlike the top-level ApplySort, so tests must look rows up by path, not assume a
	// fixed index).
	rowOf := func(path string) int {
		t.Helper()
		for i := 0; i < state.VisibleEntryCount(); i++ {
			if e, _, ok := state.VisibleEntry(i); ok && e.Path == path {
				return i
			}
		}
		t.Fatalf("row for %s not found among %d visible rows", path, state.VisibleEntryCount())
		return -1
	}

	// Cursor starts on "meadow" (top-level directories sort first). Expand it.
	if err := state.ExpandTreeCursorRow(10); err != nil {
		t.Fatalf("ExpandTreeCursorRow(meadow): %v", err)
	}
	if got := state.VisibleEntryCount(); got != 4 {
		t.Fatalf("VisibleEntryCount after expanding meadow = %d, want 4", got)
	}

	// Cursor on harbor.txt, a file child of the expanded "meadow": collapsing should jump to
	// and collapse the parent ("meadow"), not no-op.
	state.Cursor = rowOf(filepath.Join(meadow, "harbor.txt"))
	if err := state.CollapseTreeCursorRow(10); err != nil {
		t.Fatalf("CollapseTreeCursorRow (file child): %v", err)
	}
	if state.TreeExpanded[meadow] {
		t.Fatal("TreeExpanded[meadow] = true, want false after collapsing via file-child cursor")
	}
	if got := state.VisibleEntryCount(); got != 2 {
		t.Fatalf("VisibleEntryCount after collapse = %d, want 2 (meadow, beacon.txt)", got)
	}
	entry, ok := state.CurrentEntry()
	if !ok || entry.Path != meadow {
		t.Fatalf("CurrentEntry after collapse = %+v ok=%v, want cursor on meadow", entry, ok)
	}

	// Re-expand meadow, cursor lands back on it.
	if err := state.ExpandTreeCursorRow(10); err != nil {
		t.Fatalf("ExpandTreeCursorRow(meadow) re-expand: %v", err)
	}
	if got := state.VisibleEntryCount(); got != 4 {
		t.Fatalf("VisibleEntryCount after re-expand = %d, want 4", got)
	}

	// Cursor on "nested", a collapsed nested directory (not itself expanded): collapsing
	// should jump to and collapse its parent ("meadow"), not toggle "nested".
	state.Cursor = rowOf(nested)
	if err := state.CollapseTreeCursorRow(10); err != nil {
		t.Fatalf("CollapseTreeCursorRow (nested collapsed dir): %v", err)
	}
	if state.TreeExpanded[meadow] {
		t.Fatal("TreeExpanded[meadow] = true, want false after collapsing via nested-dir cursor")
	}
	if got := state.VisibleEntryCount(); got != 2 {
		t.Fatalf("VisibleEntryCount after collapse = %d, want 2 (meadow, beacon.txt)", got)
	}
	entry, ok = state.CurrentEntry()
	if !ok || entry.Path != meadow {
		t.Fatalf("CurrentEntry after collapse = %+v ok=%v, want cursor on meadow", entry, ok)
	}

	// Existing behavior preserved: cursor directly on an expanded directory collapses that
	// same directory in place, not its grandparent. Re-expand meadow, then expand nested too.
	if err := state.ExpandTreeCursorRow(10); err != nil {
		t.Fatalf("ExpandTreeCursorRow(meadow) re-expand 2: %v", err)
	}
	state.Cursor = rowOf(nested)
	if err := state.ExpandTreeCursorRow(10); err != nil {
		t.Fatalf("ExpandTreeCursorRow(nested): %v", err)
	}
	if got := state.VisibleEntryCount(); got != 5 {
		t.Fatalf("VisibleEntryCount after expanding nested = %d, want 5", got)
	}
	state.Cursor = rowOf(nested) // back on "nested", which is now expanded
	if err := state.CollapseTreeCursorRow(10); err != nil {
		t.Fatalf("CollapseTreeCursorRow (nested expanded): %v", err)
	}
	if state.TreeExpanded[nested] {
		t.Fatal("TreeExpanded[nested] = true, want false")
	}
	if !state.TreeExpanded[meadow] {
		t.Fatal("TreeExpanded[meadow] = false, want true (must not collapse the grandparent)")
	}
	entry, ok = state.CurrentEntry()
	if !ok || entry.Path != nested {
		t.Fatalf("CurrentEntry after in-place collapse = %+v ok=%v, want cursor on nested", entry, ok)
	}

	// Depth-0 no-op: cursor on a top-level file with nothing expanded above it.
	before := state.VisibleEntryCount()
	state.Cursor = rowOf(filepath.Join(root, "beacon.txt"))
	beaconIdx := state.Cursor
	wantExpanded := map[string]bool{}
	for k, v := range state.TreeExpanded {
		wantExpanded[k] = v
	}
	if err := state.CollapseTreeCursorRow(10); err != nil {
		t.Fatalf("CollapseTreeCursorRow (depth-0 file): %v", err)
	}
	if state.Cursor != beaconIdx {
		t.Fatalf("Cursor = %d, want unchanged %d (depth-0 no-op)", state.Cursor, beaconIdx)
	}
	if got := state.VisibleEntryCount(); got != before {
		t.Fatalf("VisibleEntryCount = %d, want unchanged %d (depth-0 no-op)", got, before)
	}
	for k, v := range wantExpanded {
		if state.TreeExpanded[k] != v {
			t.Fatalf("TreeExpanded[%s] changed, want unchanged (depth-0 no-op)", k)
		}
	}
}

// TestJumpTreeSiblingDir covers next/prev sibling-directory jumps from a nested file, no-wrap
// at the ends, and no-ops outside tree mode / on a depth-0 file.
func TestJumpTreeSiblingDir(t *testing.T) {
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	bravo := filepath.Join(root, "bravo")
	charlie := filepath.Join(root, "charlie")
	for _, dir := range []string{alpha, bravo, charlie} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatalf("Mkdir(%s): %v", dir, err)
		}
	}
	if err := os.WriteFile(filepath.Join(bravo, "harbor.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "beacon.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	state.JumpTreeSiblingDir(1, 10) // outside tree mode: no-op

	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}

	rowOf := func(path string) int {
		t.Helper()
		for i := 0; i < state.VisibleEntryCount(); i++ {
			if e, _, ok := state.VisibleEntry(i); ok && e.Path == path {
				return i
			}
		}
		t.Fatalf("row for %s not found among %d visible rows", path, state.VisibleEntryCount())
		return -1
	}

	state.Cursor = rowOf(bravo)
	if err := state.ExpandTreeCursorRow(10); err != nil {
		t.Fatalf("ExpandTreeCursorRow(bravo): %v", err)
	}

	// Nested file under bravo → next sibling dir is charlie; prev is alpha.
	state.Cursor = rowOf(filepath.Join(bravo, "harbor.txt"))
	state.JumpTreeSiblingDir(1, 10)
	entry, ok := state.CurrentEntry()
	if !ok || entry.Path != charlie {
		t.Fatalf("after next from nested file: CurrentEntry = %+v ok=%v, want %s", entry, ok, charlie)
	}
	state.Cursor = rowOf(filepath.Join(bravo, "harbor.txt"))
	state.JumpTreeSiblingDir(-1, 10)
	entry, ok = state.CurrentEntry()
	if !ok || entry.Path != alpha {
		t.Fatalf("after prev from nested file: CurrentEntry = %+v ok=%v, want %s", entry, ok, alpha)
	}

	// No wrap past the last / first sibling directory.
	state.Cursor = rowOf(charlie)
	state.JumpTreeSiblingDir(1, 10)
	entry, ok = state.CurrentEntry()
	if !ok || entry.Path != charlie {
		t.Fatalf("next at last sibling: CurrentEntry = %+v ok=%v, want unchanged %s", entry, ok, charlie)
	}
	state.Cursor = rowOf(alpha)
	state.JumpTreeSiblingDir(-1, 10)
	entry, ok = state.CurrentEntry()
	if !ok || entry.Path != alpha {
		t.Fatalf("prev at first sibling: CurrentEntry = %+v ok=%v, want unchanged %s", entry, ok, alpha)
	}

	// Depth-0 file: no parent directory → no-op.
	state.Cursor = rowOf(filepath.Join(root, "beacon.txt"))
	beaconIdx := state.Cursor
	state.JumpTreeSiblingDir(1, 10)
	if state.Cursor != beaconIdx {
		t.Fatalf("Cursor after jump on depth-0 file = %d, want unchanged %d", state.Cursor, beaconIdx)
	}
}

func TestCollapseAllTree(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	if err := os.Mkdir(meadow, 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(meadow, "harbor.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	// Outside tree mode: no-op, must not panic or flip layout.
	state.CollapseAllTree(10)

	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}
	if err := state.ExpandTreeCursorRow(10); err != nil {
		t.Fatalf("ExpandTreeCursorRow: %v", err)
	}
	if got := state.VisibleEntryCount(); got != 2 {
		t.Fatalf("VisibleEntryCount after expand = %d, want 2", got)
	}

	// Manual expand leaves treeExpandAllDepth at 0 → CollapseAllTree clears remaining expansions.
	state.CollapseAllTree(10)
	if got := state.VisibleEntryCount(); got != 1 {
		t.Fatalf("VisibleEntryCount after CollapseAllTree = %d, want 1", got)
	}
	if len(state.TreeExpanded) != 0 {
		t.Fatalf("TreeExpanded = %v, want empty after CollapseAllTree", state.TreeExpanded)
	}
}

func TestCollapseAllTreeOneLevelUndoesExpandAll(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	nested := filepath.Join(meadow, "nested")
	deeper := filepath.Join(nested, "deeper")
	if err := os.MkdirAll(deeper, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(deeper, "deep.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}
	if err := state.ExpandAllTreeShallow(10); err != nil {
		t.Fatalf("ExpandAllTreeShallow 1: %v", err)
	}
	if err := state.ExpandAllTreeShallow(10); err != nil {
		t.Fatalf("ExpandAllTreeShallow 2: %v", err)
	}
	if !state.TreeExpanded[meadow] || !state.TreeExpanded[nested] {
		t.Fatalf("TreeExpanded meadow/nested = %v/%v, want both true", state.TreeExpanded[meadow], state.TreeExpanded[nested])
	}
	if state.TreeExpanded[deeper] {
		t.Fatal("TreeExpanded[deeper] = true, want false before collapse")
	}

	state.CollapseAllTree(10)
	if !state.TreeExpanded[meadow] {
		t.Fatal("TreeExpanded[meadow] = false after one collapse, want true (depth-0 stays)")
	}
	if state.TreeExpanded[nested] {
		t.Fatal("TreeExpanded[nested] = true after one collapse, want false (depth-1 collapsed)")
	}
	if state.treeExpandAllDepth != 1 {
		t.Fatalf("treeExpandAllDepth = %d, want 1", state.treeExpandAllDepth)
	}
}

// TestCollapseAllTreeFullyClearsEverything resets expand-all depth and all expansions in one press.
func TestCollapseAllTreeFullyClearsEverything(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	nested := filepath.Join(meadow, "nested")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(nested, "deep.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}
	if err := state.ExpandAllTreeShallow(10); err != nil {
		t.Fatalf("ExpandAllTreeShallow 1: %v", err)
	}
	if err := state.ExpandAllTreeShallow(10); err != nil {
		t.Fatalf("ExpandAllTreeShallow 2: %v", err)
	}
	state.CollapseAllTreeFully(10)
	if len(state.TreeExpanded) != 0 {
		t.Fatalf("TreeExpanded = %v, want empty", state.TreeExpanded)
	}
	if state.treeExpandAllDepth != 0 {
		t.Fatalf("treeExpandAllDepth = %d, want 0", state.treeExpandAllDepth)
	}
	if got := state.VisibleEntryCount(); got != 1 {
		t.Fatalf("VisibleEntryCount = %d, want 1", got)
	}
}

func TestCollapseAllTreeCursorLandsOnRootAncestorNotOldIndex(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	nested := filepath.Join(meadow, "nested")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(nested, "deep.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "beacon.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}

	rowOf := func(path string) int {
		t.Helper()
		for i := 0; i < state.VisibleEntryCount(); i++ {
			if e, _, ok := state.VisibleEntry(i); ok && e.Path == path {
				return i
			}
		}
		t.Fatalf("row for %s not found among %d visible rows", path, state.VisibleEntryCount())
		return -1
	}

	// Expand meadow, then nested, and put the cursor on the deeply nested file.
	if err := state.ExpandTreeCursorRow(10); err != nil {
		t.Fatalf("ExpandTreeCursorRow(meadow): %v", err)
	}
	state.Cursor = rowOf(nested)
	if err := state.ExpandTreeCursorRow(10); err != nil {
		t.Fatalf("ExpandTreeCursorRow(nested): %v", err)
	}
	state.Cursor = rowOf(filepath.Join(nested, "deep.txt"))

	state.CollapseAllTree(10)

	// Manual expands (treeExpandAllDepth 0) still full-clear: cursor follows "meadow" (the
	// depth-0 ancestor) rather than landing on whatever entry now occupies the old numeric index.
	entry, ok := state.CurrentEntry()
	if !ok || entry.Path != meadow {
		t.Fatalf("CurrentEntry after CollapseAllTree = %+v ok=%v, want cursor on meadow", entry, ok)
	}
}

func TestCollapseAllTreeCursorMovesToCollapsedDepthAncestor(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	nested := filepath.Join(meadow, "nested")
	deeper := filepath.Join(nested, "deeper")
	if err := os.MkdirAll(deeper, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(deeper, "deep.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}
	if err := state.ExpandAllTreeShallow(10); err != nil {
		t.Fatalf("ExpandAllTreeShallow 1: %v", err)
	}
	if err := state.ExpandAllTreeShallow(10); err != nil {
		t.Fatalf("ExpandAllTreeShallow 2: %v", err)
	}
	if err := state.ExpandAllTreeShallow(10); err != nil {
		t.Fatalf("ExpandAllTreeShallow 3: %v", err)
	}
	deepFile := filepath.Join(deeper, "deep.txt")
	for i := 0; i < state.VisibleEntryCount(); i++ {
		if e, _, ok := state.VisibleEntry(i); ok && e.Path == deepFile {
			state.Cursor = i
			break
		}
	}
	state.CollapseAllTree(10)
	entry, ok := state.CurrentEntry()
	if !ok || entry.Path != deeper {
		t.Fatalf("CurrentEntry after one-level collapse = %+v ok=%v, want deeper (collapsed-depth ancestor)", entry, ok)
	}
}

func TestExpandAllTreeShallow(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	nested := filepath.Join(meadow, "nested")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(nested, "deep.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	orchard := filepath.Join(root, "orchard")
	if err := os.Mkdir(orchard, 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(orchard, "ember.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}
	// Depth-0: meadow, orchard (2 dirs). Both should expand by one level.
	if got := state.VisibleEntryCount(); got != 2 {
		t.Fatalf("VisibleEntryCount before expand-all = %d, want 2", got)
	}

	if err := state.ExpandAllTreeShallow(10); err != nil {
		t.Fatalf("ExpandAllTreeShallow: %v", err)
	}
	// meadow -> nested (1 child), orchard -> ember.txt (1 child): 2 roots + 2 children = 4.
	if got := state.VisibleEntryCount(); got != 4 {
		t.Fatalf("VisibleEntryCount after ExpandAllTreeShallow = %d, want 4 (depth-0 dirs expanded by one level only)", got)
	}
	if !state.TreeExpanded[meadow] {
		t.Fatalf("TreeExpanded[%s] = false, want true", meadow)
	}
	if !state.TreeExpanded[orchard] {
		t.Fatalf("TreeExpanded[%s] = false, want true", orchard)
	}
	// "nested" is a depth-1 directory with its own child ("deep.txt"); it must NOT be
	// auto-expanded by the shallow expand-all.
	if state.TreeExpanded[nested] {
		t.Fatalf("TreeExpanded[%s] = true, want false (shallow expand must not recurse)", nested)
	}
}

// TestExpandAllTreeShallowSecondPressDeepensWholeTree covers Ctrl+Alt+Right pressed twice:
// first expands depth-0 roots; second expands every depth-1 directory across the tree (not
// only under the cursor), without recursing to depth 2 in one press.
func TestExpandAllTreeShallowSecondPressDeepensWholeTree(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	nested := filepath.Join(meadow, "nested")
	deeper := filepath.Join(nested, "deeper")
	if err := os.MkdirAll(deeper, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(deeper, "deep.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	orchard := filepath.Join(root, "orchard")
	grove := filepath.Join(orchard, "grove")
	if err := os.MkdirAll(grove, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(grove, "ember.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}
	if err := state.ExpandAllTreeShallow(10); err != nil {
		t.Fatalf("ExpandAllTreeShallow (roots): %v", err)
	}
	// Cursor on expanded meadow — second press must still deepen the whole tree.
	for i := 0; i < state.VisibleEntryCount(); i++ {
		e, _, ok := state.VisibleEntry(i)
		if ok && e.Path == meadow {
			state.Cursor = i
			break
		}
	}
	if err := state.ExpandAllTreeShallow(10); err != nil {
		t.Fatalf("ExpandAllTreeShallow (depth 1): %v", err)
	}
	if !state.TreeExpanded[nested] {
		t.Fatalf("TreeExpanded[%s] = false, want true (depth-1 under meadow)", nested)
	}
	if !state.TreeExpanded[grove] {
		t.Fatalf("TreeExpanded[%s] = false, want true (depth-1 under orchard, not only cursor branch)", grove)
	}
	if state.TreeExpanded[deeper] {
		t.Fatalf("TreeExpanded[%s] = true, want false (must not recurse past one level)", deeper)
	}
	cur, _, ok := state.VisibleEntry(state.Cursor)
	if !ok || cur.Path != meadow {
		t.Fatalf("cursor after deepen = %q ok=%v, want meadow", cur.Path, ok)
	}
}

// TestExpandAllTreeShallowDepthLimit caps successive deepen presses at 5, then returns
// ErrExpandAllDepthLimit; CollapseAllTree resets the counter.
func TestExpandAllTreeShallowDepthLimit(t *testing.T) {
	root := t.TempDir()
	// Chain of 6 nested dirs so press 5 can expand depth-4 without running out of levels.
	path := root
	for i := 0; i < 6; i++ {
		path = filepath.Join(path, "layer")
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatalf("Mkdir layer %d: %v", i, err)
		}
	}
	if err := os.WriteFile(filepath.Join(path, "leaf.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}
	for i := 0; i < MaxExpandAllShallowDepth; i++ {
		if err := state.ExpandAllTreeShallow(10); err != nil {
			t.Fatalf("ExpandAllTreeShallow press %d: %v", i+1, err)
		}
	}
	if err := state.ExpandAllTreeShallow(10); !errors.Is(err, ErrExpandAllDepthLimit) {
		t.Fatalf("press %d err = %v, want ErrExpandAllDepthLimit", MaxExpandAllShallowDepth+1, err)
	}
	state.CollapseAllTreeFully(10)
	if err := state.ExpandAllTreeShallow(10); err != nil {
		t.Fatalf("ExpandAllTreeShallow after CollapseAllTreeFully: %v", err)
	}
}

// TestExpandAllTreeShallowAsyncCoalescesRedrawAndKeepsCursor covers the async expand-all path:
// N quiet ScheduleTreeChildLoad dispatches must not rebuild/steal cursor on intermediate
// ApplyTreeChildLoad calls — only the last apply rebuilds, and the cursor stays on the anchor.
func TestExpandAllTreeShallowAsyncCoalescesRedrawAndKeepsCursor(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	alpha := filepath.Join(meadow, "alpha")
	bravo := filepath.Join(meadow, "bravo")
	for _, dir := range []string{alpha, bravo} {
		if err := os.MkdirAll(filepath.Join(dir, "child"), 0o755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
	}
	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}
	// Sync expand roots so meadow's children are visible.
	if err := state.ExpandAllTreeShallow(10); err != nil {
		t.Fatalf("ExpandAllTreeShallow (roots): %v", err)
	}
	for i := 0; i < state.VisibleEntryCount(); i++ {
		e, _, ok := state.VisibleEntry(i)
		if ok && e.Path == meadow {
			state.Cursor = i
			break
		}
	}

	var scheduled []string
	state.ScheduleTreeChildLoad = func(req TreeChildLoadRequest) bool {
		scheduled = append(scheduled, req.DirID)
		return true
	}
	beforeCount := state.VisibleEntryCount()
	if err := state.ExpandAllTreeShallow(10); err != nil {
		t.Fatalf("ExpandAllTreeShallow (under meadow): %v", err)
	}
	if len(scheduled) != 2 {
		t.Fatalf("scheduled = %v, want 2 child dirs", scheduled)
	}
	if len(state.treeExpandAwait) != 2 {
		t.Fatalf("treeExpandAwait = %d, want 2", len(state.treeExpandAwait))
	}
	if got := state.VisibleEntryCount(); got != beforeCount {
		t.Fatalf("VisibleEntryCount while quiet = %d, want %d (no intermediate rebuild)", got, beforeCount)
	}

	alphaEntries := []localfs.Entry{{Name: "child", Path: filepath.Join(alpha, "child"), Type: localfs.EntryDirectory}}
	if state.ApplyTreeChildLoad(alpha, alphaEntries, nil, 10) {
		t.Fatal("first ApplyTreeChildLoad returned true, want false (quiet coalesce)")
	}
	cur, _, ok := state.VisibleEntry(state.Cursor)
	if !ok || cur.Path != meadow {
		t.Fatalf("cursor after first apply = %q ok=%v, want meadow", cur.Path, ok)
	}
	if !state.TreeExpanded[bravo] {
		t.Fatal("bravo's expand intent must be recorded at dispatch")
	}
	if n := findTreeNode(state.TreeRoots, bravo); n == nil || n.Children != nil {
		t.Fatal("bravo must have no children until its apply")
	}

	bravoEntries := []localfs.Entry{{Name: "child", Path: filepath.Join(bravo, "child"), Type: localfs.EntryDirectory}}
	if !state.ApplyTreeChildLoad(bravo, bravoEntries, nil, 10) {
		t.Fatal("last ApplyTreeChildLoad returned false, want true (final rebuild)")
	}
	if len(state.treeExpandAwait) != 0 {
		t.Fatalf("treeExpandAwait after final = %d, want 0", len(state.treeExpandAwait))
	}
	if !state.TreeExpanded[alpha] || !state.TreeExpanded[bravo] {
		t.Fatalf("TreeExpanded alpha/bravo = %v/%v, want both true", state.TreeExpanded[alpha], state.TreeExpanded[bravo])
	}
	cur, _, ok = state.VisibleEntry(state.Cursor)
	if !ok || cur.Path != meadow {
		t.Fatalf("cursor after final apply = %q ok=%v, want meadow", cur.Path, ok)
	}
}

// TestExpandAllTreeAsyncKeepsCursorViewportRow is the regression test for reattachTreeCursorByID
// walking the highlight down the screen: when an expand-all level inserts new rows above the
// cursor's node, the cursor must stay on the same visual viewport row (Cursor - ScrollOffset),
// not just somewhere in the viewport.
func TestExpandAllTreeAsyncKeepsCursorViewportRow(t *testing.T) {
	root := t.TempDir()
	dirs := []string{"apple", "birch", "cedar", "dune", "elm", "fern", "gorse", "holly"}
	for _, name := range dirs {
		dir := filepath.Join(root, name)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatalf("Mkdir: %v", err)
		}
		for _, leaf := range []string{"leaf.txt", "twig.txt"} {
			if err := os.WriteFile(filepath.Join(dir, leaf), []byte("x"), 0o644); err != nil {
				t.Fatalf("WriteFile: %v", err)
			}
		}
	}

	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	vr := 5
	if !state.SetListLayout(ListLayoutTree, vr) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}
	if got := state.VisibleEntryCount(); got != len(dirs) {
		t.Fatalf("VisibleEntryCount = %d, want %d", got, len(dirs))
	}

	// Put the cursor on "gorse" (index 6), scrolled so it sits on viewport row 3.
	state.Cursor = 6
	state.ScrollOffset = 3
	wantRow := state.Cursor - state.ScrollOffset
	wantEntry, _, ok := state.VisibleEntry(state.Cursor)
	if !ok || filepath.Base(wantEntry.Path) != "gorse" {
		t.Fatalf("cursor entry = %+v ok=%v, want gorse", wantEntry, ok)
	}
	wantID := wantEntry.Path

	var scheduled []string
	state.ScheduleTreeChildLoad = func(req TreeChildLoadRequest) bool {
		scheduled = append(scheduled, req.DirID)
		return true
	}
	if err := state.ExpandAllTreeShallow(vr); err != nil {
		t.Fatalf("ExpandAllTreeShallow: %v", err)
	}
	if len(scheduled) != len(dirs) {
		t.Fatalf("scheduled = %v, want %d dirs", scheduled, len(dirs))
	}

	// Apply every scheduled directory's children, alphabetically-earlier ones first, so rows land
	// above the anchor before the coalesced rebuild fires on the last apply.
	for i, dirID := range scheduled {
		des, err := os.ReadDir(dirID)
		if err != nil {
			t.Fatalf("ReadDir(%s): %v", dirID, err)
		}
		var entries []localfs.Entry
		for _, de := range des {
			entries = append(entries, localfs.Entry{Name: de.Name(), Path: filepath.Join(dirID, de.Name()), Type: localfs.EntryFile})
		}
		redrew := state.ApplyTreeChildLoad(dirID, entries, nil, vr)
		want := i == len(scheduled)-1
		if redrew != want {
			t.Fatalf("ApplyTreeChildLoad(%s) = %v, want %v", dirID, redrew, want)
		}
	}

	gotEntry, _, ok := state.VisibleEntry(state.Cursor)
	if !ok || gotEntry.Path != wantID {
		t.Fatalf("cursor entry after expand = %+v ok=%v, want %q", gotEntry, ok, wantID)
	}
	if gotRow := state.Cursor - state.ScrollOffset; gotRow != wantRow {
		t.Fatalf("viewport row after expand = %d, want %d (Cursor=%d ScrollOffset=%d)", gotRow, wantRow, state.Cursor, state.ScrollOffset)
	}
}

// TestExpandAllTreeFullyAsyncCascadesThroughLevels covers Alt+Shift+Right when
// ScheduleTreeChildLoad is wired: each level's expand dispatches async loads, and
// finishTreeChildLoadApply must drive the next level automatically as those loads land, until the
// whole tree reaches max depth. Only the level-terminal ApplyTreeChildLoad call in each level's
// batch (the one that drains treeExpandAwait to 0) should report a redraw — that rebuild is what
// surfaces the next level's Loading icons (or, on the final level, the fully-settled result).
// Also covers pressing Alt+Shift+Right again once fully expanded: it must return
// ErrExpandAllDepthLimit rather than looping forever or re-expanding.
func TestExpandAllTreeFullyAsyncCascadesThroughLevels(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	alpha := filepath.Join(meadow, "alpha")
	bravo := filepath.Join(meadow, "bravo")
	for _, dir := range []string{alpha, bravo} {
		if err := os.MkdirAll(filepath.Join(dir, "child"), 0o755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
	}
	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}

	var scheduled []string
	state.ScheduleTreeChildLoad = func(req TreeChildLoadRequest) bool {
		scheduled = append(scheduled, req.DirID)
		return true
	}

	if err := state.ExpandAllTreeFully(10); err != nil {
		t.Fatalf("ExpandAllTreeFully: %v", err)
	}
	if len(state.treeExpandAwait) == 0 {
		t.Fatal("treeExpandAwait = 0, want > 0 (level 0 dispatched asynchronously)")
	}
	if !state.treeExpandAllAuto {
		t.Fatal("treeExpandAllAuto = false, want true")
	}

	// Drain the dispatched loads level by level, feeding each directory's real (possibly empty)
	// children back in via ApplyTreeChildLoad, until driveExpandAllTreeAuto stops scheduling more.
	// Within a level's batch, only the last apply (which drains treeExpandAwait to 0) should
	// report a redraw: it rebuilds treeRows either with the next level's freshly-dispatched
	// Loading icons, or — on the final level — with the fully-settled cascade result.
	var levelCount int
	pending := scheduled
	scheduled = nil
	for len(pending) > 0 {
		levelCount++
		for i, dirID := range pending {
			des, err := os.ReadDir(dirID)
			if err != nil {
				t.Fatalf("ReadDir(%s): %v", dirID, err)
			}
			var entries []localfs.Entry
			for _, de := range des {
				typ := localfs.EntryFile
				if de.IsDir() {
					typ = localfs.EntryDirectory
				}
				entries = append(entries, localfs.Entry{Name: de.Name(), Path: filepath.Join(dirID, de.Name()), Type: typ})
			}
			redrew := state.ApplyTreeChildLoad(dirID, entries, nil, 10)
			want := i == len(pending)-1
			if redrew != want {
				t.Fatalf("level %d results[%d] = %v, want %v (only the level-terminal apply should signal a redraw)", levelCount, i, redrew, want)
			}
		}
		pending = scheduled
		scheduled = nil
	}
	if levelCount == 0 {
		t.Fatal("no ApplyTreeChildLoad calls made")
	}
	if state.treeExpandAllDepth != MaxExpandAllShallowDepth {
		t.Fatalf("treeExpandAllDepth = %d, want %d", state.treeExpandAllDepth, MaxExpandAllShallowDepth)
	}
	if state.treeExpandAllAuto {
		t.Fatal("treeExpandAllAuto = true, want false once the cascade completes")
	}
	if len(state.treeExpandAwait) != 0 {
		t.Fatalf("treeExpandAwait = %d, want 0", len(state.treeExpandAwait))
	}
	if !state.TreeExpanded[alpha] || !state.TreeExpanded[bravo] {
		t.Fatalf("TreeExpanded alpha/bravo = %v/%v, want both true", state.TreeExpanded[alpha], state.TreeExpanded[bravo])
	}
	if err := state.ExpandAllTreeFully(10); !errors.Is(err, ErrExpandAllDepthLimit) {
		t.Fatalf("ExpandAllTreeFully once fully expanded err = %v, want ErrExpandAllDepthLimit", err)
	}
}

// TestExpandAllTreeFullyOutrunsLaggingGitStatus is the regression test for the "Alt-G, u (unstaged
// filter), Alt+Shift+Right no longer expands to maximum depth" bug: an earlier version scoped
// expandAllTreeDirsAtDepth to the active entry filter's Match, but for a git-status filter Match
// reads State.GitByPath, which for a directory's children is only populated once that directory's
// own async git-status fetch (scheduleTreeChildGitStatus, see tree_load.go) lands — a dispatch
// separate from, and not waited on by, the tree-child *listing* fetch driveExpandAllTreeAuto
// actually advances the cascade on. So the instant a level's listing lands and the cascade checks
// whether to descend into it, that level's own git-status cell can easily still be in flight; a
// filter-aware expand would see the zero-value Cell, conclude "doesn't match", and stop the
// cascade right there — even though the real (not-yet-arrived) status does match. This test wires
// separate, independently-controlled mocks for the tree-child listing scheduler and the git-status
// scheduler so the listing for "alpha" can land while its git-status fetch is still deliberately
// left unresolved, then asserts expand-all still opens alpha regardless (expand-all must never
// consult the filter — see expandAllTreeDirsAtDepth's doc comment).
func TestExpandAllTreeFullyOutrunsLaggingGitStatus(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	alpha := filepath.Join(meadow, "alpha")
	if err := os.MkdirAll(alpha, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(alpha, "leaf.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}
	state.GitColumnActive = true
	state.gitWorkRoot = "/fake/repo"
	// Simulates the cwd-level git status fetch (prepareGitColumn) having already landed before the
	// user pressed expand-all: "meadow" itself is known-modified, but nothing below it yet.
	state.GitByPath = map[string]gitstatus.Cell{meadow: {Unstaged: gitstatus.Modified}}
	state.SetEntryFilter(GitUnstagedFilter())

	var scheduledLoads []string
	state.ScheduleTreeChildLoad = func(req TreeChildLoadRequest) bool {
		scheduledLoads = append(scheduledLoads, req.DirID)
		return true
	}
	var scheduledGitStatus []string
	state.ScheduleGitStatus = func(req GitStatusRequest) bool {
		// Deliberately does not populate GitByPath — simulates the fetch staying in flight
		// through the rest of this test, i.e. the worst case of the race.
		scheduledGitStatus = append(scheduledGitStatus, req.ListDir)
		return true
	}

	if err := state.ExpandAllTreeFully(10); err != nil {
		t.Fatalf("ExpandAllTreeFully: %v", err)
	}
	if len(scheduledLoads) != 1 || scheduledLoads[0] != meadow {
		t.Fatalf("scheduledLoads after first press = %v, want [%q]", scheduledLoads, meadow)
	}
	scheduledLoads = nil

	// Lands meadow's listing (contains "alpha"): this dispatches alpha's own (still unresolved)
	// git-status fetch and, synchronously as part of the same call (driveExpandAllTreeAuto via
	// finishTreeChildLoadApply), drives the cascade's attempt to descend into depth 1 — the exact
	// moment the race matters. The call legitimately returns false here: it dispatched a further
	// async load for alpha and is still coalescing (treeExpandAwait > 0), so no redraw yet — that
	// alone is not the bug, it is what proves the cascade didn't stop at meadow.
	state.ApplyTreeChildLoad(meadow, []localfs.Entry{{Name: "alpha", Path: alpha, Type: localfs.EntryDirectory}}, nil, 10)
	if len(scheduledGitStatus) != 1 || scheduledGitStatus[0] != meadow {
		t.Fatalf("scheduledGitStatus after meadow's load = %v, want [%q]", scheduledGitStatus, meadow)
	}
	if _, stillUnresolved := state.GitByPath[alpha]; stillUnresolved {
		t.Fatal("test bug: GitByPath[alpha] should still be unset, simulating the lagging fetch")
	}
	if len(scheduledLoads) != 1 || scheduledLoads[0] != alpha {
		t.Fatalf("scheduledLoads after meadow's load applied = %v, want [%q] — expand-all must attempt to descend into alpha even though its git-status cell hasn't arrived yet", scheduledLoads, alpha)
	}

	// Land alpha's own (empty) listing to finish the cascade, and only now let its git-status
	// fetch resolve (simulating it finally arriving) — confirms the end-to-end result once
	// everything settles: alpha ends up expanded and visible under the filter.
	state.ApplyTreeChildLoad(alpha, nil, nil, 10)
	state.GitByPath[alpha] = gitstatus.Cell{Unstaged: gitstatus.Modified}
	state.RefreshEntryFilter()
	if !state.TreeExpanded[alpha] {
		t.Fatal("TreeExpanded[alpha] = false, want true once alpha's own listing has landed")
	}
}

// TestCollapseAllTreeDuringActiveFullExpandCascadeStaysCollapsed is the regression test for
// pressing Ctrl+Alt+Left (collapse one level) while an Alt+Shift+Right ("expand all to max
// depth") cascade is still resolving async child loads in the background: without disarming
// treeExpandAllAuto, finishTreeChildLoadApply keeps calling driveExpandAllTreeAuto as the
// remaining loads land, which silently re-expands whatever the collapse just closed — the tree
// looks like the collapse key did nothing.
func TestCollapseAllTreeDuringActiveFullExpandCascadeStaysCollapsed(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	alpha := filepath.Join(meadow, "alpha")
	bravo := filepath.Join(meadow, "bravo")
	for _, dir := range []string{alpha, bravo} {
		if err := os.MkdirAll(filepath.Join(dir, "child"), 0o755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
	}
	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}

	var scheduled []string
	state.ScheduleTreeChildLoad = func(req TreeChildLoadRequest) bool {
		scheduled = append(scheduled, req.DirID)
		return true
	}
	drainOneLevel := func() {
		t.Helper()
		pending := scheduled
		scheduled = nil
		for _, dirID := range pending {
			des, err := os.ReadDir(dirID)
			if err != nil {
				t.Fatalf("ReadDir(%s): %v", dirID, err)
			}
			var entries []localfs.Entry
			for _, de := range des {
				typ := localfs.EntryFile
				if de.IsDir() {
					typ = localfs.EntryDirectory
				}
				entries = append(entries, localfs.Entry{Name: de.Name(), Path: filepath.Join(dirID, de.Name()), Type: typ})
			}
			state.ApplyTreeChildLoad(dirID, entries, nil, 10)
		}
	}

	if err := state.ExpandAllTreeFully(10); err != nil {
		t.Fatalf("ExpandAllTreeFully: %v", err)
	}
	if !state.treeExpandAllAuto {
		t.Fatal("treeExpandAllAuto = false, want true (cascade should still be armed)")
	}

	// Drain level 0 (meadow) and level 1 (alpha, bravo) fully, so both are genuinely
	// TreeExpanded — matching what a user would actually see on screen — while leaving level 2
	// (alpha/child, bravo/child) dispatched but still in flight.
	drainOneLevel() // meadow's own load lands; cascades to dispatching alpha+bravo
	drainOneLevel() // alpha+bravo land; cascades to dispatching alpha/child+bravo/child
	if !state.TreeExpanded[alpha] || !state.TreeExpanded[bravo] {
		t.Fatalf("TreeExpanded alpha/bravo = %v/%v, want both true before collapsing",
			state.TreeExpanded[alpha], state.TreeExpanded[bravo])
	}
	if !state.treeExpandAllAuto {
		t.Fatal("treeExpandAllAuto = false, want still true (level 2 loads still pending)")
	}
	if len(scheduled) == 0 {
		t.Fatal("no further loads scheduled — test setup didn't leave the cascade mid-flight")
	}

	// User presses Ctrl+Alt+Left now, while level 2's loads are still mid-flight. This must
	// collapse the deepest currently-visible level (alpha/bravo, depth 1) rather than silently
	// doing nothing, and must stop the cascade from continuing to deepen.
	state.CollapseAllTree(10)
	if state.treeExpandAllAuto {
		t.Fatal("treeExpandAllAuto = true after CollapseAllTree, want false (must disarm the cascade)")
	}
	if !state.TreeExpanded[meadow] || state.TreeExpanded[alpha] || state.TreeExpanded[bravo] {
		t.Fatalf("after collapse: meadow=%v alpha=%v bravo=%v, want meadow expanded, alpha/bravo collapsed",
			state.TreeExpanded[meadow], state.TreeExpanded[alpha], state.TreeExpanded[bravo])
	}

	// Let the stale in-flight level-2 loads land. With the cascade disarmed, this must not
	// re-expand alpha/bravo (the collapse just closed) or resume deepening further.
	drainOneLevel()
	if state.treeExpandAllAuto {
		t.Fatal("treeExpandAllAuto = true after draining stale loads, want false (must stay disarmed)")
	}
	if state.TreeExpanded[alpha] || state.TreeExpanded[bravo] {
		t.Fatalf("after draining stale in-flight loads: alpha=%v bravo=%v, want both still collapsed",
			state.TreeExpanded[alpha], state.TreeExpanded[bravo])
	}
}

// TestCollapseAllTreeOnUnevenTreeCollapsesEveryBranchFrontier is the regression test for a tree
// with branches of very different depths — the common shape of a real directory tree, and
// exactly what ExpandAllTreeFully produces after "expand all to max depth" (each branch expands
// as deep as it independently goes). A shared-absolute-depth collapse model can spend an entire
// press on whichever branch happens to be deepest, leaving a shallower branch the user is
// actually looking at untouched for several more presses even though it's fully expanded. One
// CollapseAllTree press must instead peel every branch's own frontier simultaneously: the shallow
// branch collapses completely (it has nothing deeper to peel), and the deep branch retreats by
// exactly one level — both in the same press.
func TestCollapseAllTreeOnUnevenTreeCollapsesEveryBranchFrontier(t *testing.T) {
	root := t.TempDir()
	shallow := filepath.Join(root, "shallow")
	if err := os.Mkdir(shallow, 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(shallow, "leaf.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	deep := filepath.Join(root, "deep")
	mid := filepath.Join(deep, "mid")
	inner := filepath.Join(mid, "inner")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(inner, "leaf.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}
	if err := state.ExpandAllTreeFully(10); err != nil {
		t.Fatalf("ExpandAllTreeFully: %v", err)
	}
	if !state.TreeExpanded[shallow] || !state.TreeExpanded[deep] || !state.TreeExpanded[mid] || !state.TreeExpanded[inner] {
		t.Fatalf("after full expand: shallow=%v deep=%v mid=%v inner=%v, want all true",
			state.TreeExpanded[shallow], state.TreeExpanded[deep], state.TreeExpanded[mid], state.TreeExpanded[inner])
	}

	state.CollapseAllTree(10)

	if state.TreeExpanded[shallow] {
		t.Fatal("shallow still expanded after one CollapseAllTree press, want collapsed — its branch has nothing deeper to peel")
	}
	if state.TreeExpanded[inner] {
		t.Fatal("inner still expanded after one CollapseAllTree press, want collapsed — it's the deep branch's frontier")
	}
	if !state.TreeExpanded[deep] || !state.TreeExpanded[mid] {
		t.Fatalf("deep/mid = %v/%v after one press, want both still expanded (only their frontier, inner, should have peeled)",
			state.TreeExpanded[deep], state.TreeExpanded[mid])
	}
}

// TestCollapseAllTreeAbandonsInFlightLoads is the regression test for a tree-child fetch that was
// in flight (dispatched by an ExpandAllTreeFully cascade, or any expand) when the user pressed
// collapse. CollapseAllTree must abandon it outright — clear Loading on every in-flight node,
// reset the coalesce counter, and cancel the goroutine via CancelTreeChildLoads — rather than
// merely gate its late result: without abandoning it, a straggler landing after the collapse
// could still set TreeExpanded[dirID] = true, invisible if its parent is also collapsed, but if
// the parent is still expanded elsewhere in the tree, silently reintroducing newly visible content
// well after the user asked to collapse everything.
func TestCollapseAllTreeAbandonsInFlightLoads(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	alpha := filepath.Join(meadow, "alpha")
	bravo := filepath.Join(meadow, "bravo")
	for _, dir := range []string{alpha, bravo} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
	}
	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}

	var scheduled []string
	state.ScheduleTreeChildLoad = func(req TreeChildLoadRequest) bool {
		scheduled = append(scheduled, req.DirID)
		return true
	}
	var cancels int
	state.CancelTreeChildLoads = func() { cancels++ }
	drain := func(dirID string) {
		t.Helper()
		des, err := os.ReadDir(dirID)
		if err != nil {
			t.Fatalf("ReadDir(%s): %v", dirID, err)
		}
		var entries []localfs.Entry
		for _, de := range des {
			typ := localfs.EntryFile
			if de.IsDir() {
				typ = localfs.EntryDirectory
			}
			entries = append(entries, localfs.Entry{Name: de.Name(), Path: filepath.Join(dirID, de.Name()), Type: typ})
		}
		state.ApplyTreeChildLoad(dirID, entries, nil, 10)
	}

	if err := state.ExpandAllTreeFully(10); err != nil {
		t.Fatalf("ExpandAllTreeFully: %v", err)
	}
	// Drain meadow's own load (level 0) so it's genuinely expanded, cascading to dispatching
	// alpha/bravo (level 1) — leave those two in flight, not yet landed.
	pending := scheduled
	scheduled = nil
	for _, d := range pending {
		drain(d)
	}
	if !state.TreeExpanded[meadow] {
		t.Fatal("meadow should be expanded before collapsing")
	}
	if len(scheduled) == 0 {
		t.Fatal("no further loads scheduled — test setup didn't leave alpha/bravo in flight")
	}
	stragglers := scheduled
	scheduled = nil

	// User collapses now, while alpha/bravo are still in flight. meadow has no expanded
	// directory child yet (alpha/bravo haven't landed), so meadow itself is the frontier and
	// collapses.
	state.CollapseAllTree(10)
	if state.TreeExpanded[meadow] {
		t.Fatal("meadow should be collapsed after CollapseAllTree")
	}
	if got := findTreeNode(state.TreeRoots, alpha); got == nil || got.Value.Loading {
		t.Fatalf("alpha node Loading = %v (found=%v), want false after CollapseAllTree abandons it",
			got != nil && got.Value.Loading, got != nil)
	}
	if got := findTreeNode(state.TreeRoots, bravo); got == nil || got.Value.Loading {
		t.Fatalf("bravo node Loading = %v (found=%v), want false after CollapseAllTree abandons it",
			got != nil && got.Value.Loading, got != nil)
	}
	if len(state.treeExpandAwait) != 0 {
		t.Fatalf("treeExpandAwait = %d after CollapseAllTree, want 0", len(state.treeExpandAwait))
	}
	if cancels != 1 {
		t.Fatalf("CancelTreeChildLoads called %d times, want 1", cancels)
	}

	// The straggler loads for alpha/bravo land now, after the collapse — Loading was already
	// cleared by the abandon above, so ApplyTreeChildLoad must reject them as stale.
	for _, d := range stragglers {
		des, err := os.ReadDir(d)
		if err != nil {
			t.Fatalf("ReadDir(%s): %v", d, err)
		}
		var entries []localfs.Entry
		for _, de := range des {
			typ := localfs.EntryFile
			if de.IsDir() {
				typ = localfs.EntryDirectory
			}
			entries = append(entries, localfs.Entry{Name: de.Name(), Path: filepath.Join(d, de.Name()), Type: typ})
		}
		if changed := state.ApplyTreeChildLoad(d, entries, nil, 10); changed {
			t.Fatalf("ApplyTreeChildLoad(%s) = true after abandon, want false (stale)", d)
		}
	}
	if state.TreeExpanded[alpha] || state.TreeExpanded[bravo] {
		t.Fatalf("alpha/bravo = %v/%v after straggler loads landed post-collapse, want both still false",
			state.TreeExpanded[alpha], state.TreeExpanded[bravo])
	}
	if state.TreeExpanded[meadow] {
		t.Fatal("meadow should still be collapsed after stragglers landed")
	}
}

// TestQuickFilterMatchesExpandedTreeChild is the regression test for the quick-filter-does-not-
// search-expanded-leafs bug: rebuildFilter must build its corpus from VisibleEntry/
// VisibleEntryCount (which include flattened tree rows), not from the flat, depth-0-only
// s.Entries slice.
func TestQuickFilterMatchesExpandedTreeChild(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	if err := os.Mkdir(meadow, 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(meadow, "harbor.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "beacon.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}
	// Cursor starts on "meadow" (directories sort first).
	if err := state.ToggleTreeExpand(10); err != nil {
		t.Fatalf("ToggleTreeExpand: %v", err)
	}

	state.OpenFilter(10)
	for _, r := range "harbor" {
		state.AppendFilterRune(r, 10)
	}

	if !state.Filter.HasMatches() {
		t.Fatal("FilterHasMatches() = false, want true for expanded tree child harbor.txt")
	}
	entry, ok := state.CurrentEntry()
	if !ok || entry.Name != "harbor.txt" {
		t.Fatalf("CurrentEntry() = %+v ok=%v, want harbor.txt (expanded tree child)", entry, ok)
	}
}

// TestSelectGroupMatchesExpandedTreeChild is the regression test for the sibling bug to the
// quick-filter one above: SelectGroup/UnselectGroup/InvertSelection iterated s.Entries directly
// (the flat, depth-0-only list), so a group-select pattern could never match a file only visible
// inside an expanded tree directory. Switching to VisibleEntry/VisibleEntryCount fixes it.
func TestSelectGroupMatchesExpandedTreeChild(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	if err := os.Mkdir(meadow, 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(meadow, "harbor.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "beacon.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}
	// Cursor starts on "meadow" (directories sort first).
	if err := state.ToggleTreeExpand(10); err != nil {
		t.Fatalf("ToggleTreeExpand: %v", err)
	}

	if _, err := state.SelectGroup(FilterSpec{Pattern: "harbor.txt", Scope: ScopeBoth, CaseSensitive: true, Mode: GroupPatternShell}, GroupSelectMeta{}); err != nil {
		t.Fatalf("SelectGroup: %v", err)
	}
	harborPath := filepath.Join(meadow, "harbor.txt")
	if !state.SelectedPaths[harborPath] {
		t.Fatalf("SelectedPaths[%q] = false, want true (expanded tree child must be selectable)", harborPath)
	}

	if _, err := state.UnselectGroup(FilterSpec{Pattern: "harbor.txt", Scope: ScopeBoth, CaseSensitive: true, Mode: GroupPatternShell}, GroupSelectMeta{}); err != nil {
		t.Fatalf("UnselectGroup: %v", err)
	}
	if state.SelectedPaths[harborPath] {
		t.Fatal("SelectedPaths still true after UnselectGroup on expanded tree child")
	}
}

// TestInvertSelectionCoversExpandedTreeChild confirms InvertSelection toggles selection for
// rows only visible inside an expanded tree directory, not just the depth-0 listing.
func TestInvertSelectionCoversExpandedTreeChild(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	if err := os.Mkdir(meadow, 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(meadow, "harbor.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}
	if err := state.ToggleTreeExpand(10); err != nil {
		t.Fatalf("ToggleTreeExpand: %v", err)
	}

	state.InvertSelection()

	harborPath := filepath.Join(meadow, "harbor.txt")
	if !state.SelectedPaths[harborPath] {
		t.Fatalf("SelectedPaths[%q] = false after InvertSelection, want true (expanded tree child included)", harborPath)
	}
}

// TestFilterResultsStayValidAfterTreeExpandChangesRowLayout proves rebuildTreeRows keeps an
// active filter's results in sync: expanding "meadow" inserts a new row above "aardvark.txt",
// shifting its row index. Without a rebuildFilter call in rebuildTreeRows, the filter's stale
// Index would keep pointing at the old row position (now occupied by "harbor.txt").
func TestFilterResultsStayValidAfterTreeExpandChangesRowLayout(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	if err := os.Mkdir(meadow, 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(meadow, "harbor.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "aardvark.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}
	if got := state.VisibleEntryCount(); got != 2 {
		t.Fatalf("VisibleEntryCount before expand = %d, want 2 (meadow, aardvark.txt)", got)
	}

	state.OpenFilter(10)
	for _, r := range "aardvark" {
		state.AppendFilterRune(r, 10)
	}
	if !state.Filter.HasMatches() {
		t.Fatal("FilterHasMatches() = false before expand, want true")
	}

	// The filter match moved the cursor onto aardvark.txt (a file); move it back to meadow
	// (row 0) so ToggleTreeExpand acts on the directory, not the no-op file row.
	state.Cursor = 0

	// Expanding meadow inserts harbor.txt above aardvark.txt: rows become
	// meadow(0), harbor.txt(1), aardvark.txt(2).
	if err := state.ToggleTreeExpand(10); err != nil {
		t.Fatalf("ToggleTreeExpand: %v", err)
	}
	if got := state.VisibleEntryCount(); got != 3 {
		t.Fatalf("VisibleEntryCount after expand = %d, want 3", got)
	}

	if !state.Filter.HasMatches() {
		t.Fatal("FilterHasMatches() = false after expand, want true (filter must stay in sync)")
	}
	if ranges := state.MatchRanges(2); len(ranges) == 0 {
		t.Fatal("MatchRanges(2) empty, want match on aardvark.txt's new row after tree rebuild")
	}
	if ranges := state.MatchRanges(1); len(ranges) != 0 {
		t.Fatalf("MatchRanges(1) = %v, want no match on harbor.txt's row (stale filter index)", ranges)
	}
}

// TestNavigateBackRestoresTreeExpansionAndCursor covers per-directory tree expansion + highlight
// recall: expanding a subdirectory and moving the cursor onto a nested file, navigating away, then
// back must restore both the expanded set and the exact highlighted row — not just the row index,
// since tree-mode Cursor indexes treeRows, not Entries.
func TestNavigateBackRestoresTreeExpansionAndCursor(t *testing.T) {
	root := t.TempDir()
	harbor := filepath.Join(root, "harbor")
	if err := os.Mkdir(harbor, 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(harbor, "willow.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "beacon.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "cinder.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}
	// Directories sort first, so the cursor sits on "harbor".
	if err := state.ExpandTreeCursorRow(10); err != nil {
		t.Fatalf("ExpandTreeCursorRow: %v", err)
	}
	if !state.selectVisibleEntryByPath(filepath.Join(harbor, "willow.txt")) {
		t.Fatal("selectVisibleEntryByPath(willow.txt) = false, want true")
	}

	if err := state.NavigateTo(other, "", 10); err != nil {
		t.Fatalf("NavigateTo(%s): %v", other, err)
	}
	if err := state.NavigateTo(root, "", 10); err != nil {
		t.Fatalf("NavigateTo(%s): %v", root, err)
	}

	if !state.TreeExpanded[harbor] {
		t.Fatalf("TreeExpanded[%s] = false after navigating back, want true", harbor)
	}
	entry, ok := state.CurrentEntry()
	if !ok || entry.Name != "willow.txt" {
		t.Fatalf("CurrentEntry = %+v ok=%v, want willow.txt", entry, ok)
	}
}

// TestNavigateBackRestoresTreeExpandAllDepth covers persisting the expand-all deepen counter
// per directory: deepen twice, leave, return — next expand-all continues at depth 3, not 1.
func TestNavigateBackRestoresTreeExpandAllDepth(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	nested := filepath.Join(meadow, "nested")
	deeper := filepath.Join(nested, "deeper")
	if err := os.MkdirAll(deeper, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(deeper, "leaf.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "cinder.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}
	if err := state.ExpandAllTreeShallow(10); err != nil {
		t.Fatalf("ExpandAllTreeShallow 1: %v", err)
	}
	if err := state.ExpandAllTreeShallow(10); err != nil {
		t.Fatalf("ExpandAllTreeShallow 2: %v", err)
	}
	if state.treeExpandAllDepth != 2 {
		t.Fatalf("treeExpandAllDepth before leave = %d, want 2", state.treeExpandAllDepth)
	}

	if err := state.NavigateTo(other, "", 10); err != nil {
		t.Fatalf("NavigateTo(%s): %v", other, err)
	}
	if err := state.NavigateTo(root, "", 10); err != nil {
		t.Fatalf("NavigateTo(%s): %v", root, err)
	}
	if state.treeExpandAllDepth != 2 {
		t.Fatalf("treeExpandAllDepth after return = %d, want 2", state.treeExpandAllDepth)
	}
	if !state.TreeExpanded[meadow] || !state.TreeExpanded[nested] {
		t.Fatalf("TreeExpanded meadow/nested = %v/%v after return, want both true", state.TreeExpanded[meadow], state.TreeExpanded[nested])
	}
	// Third deepen should open deeper, not re-expand roots.
	if err := state.ExpandAllTreeShallow(10); err != nil {
		t.Fatalf("ExpandAllTreeShallow 3 after return: %v", err)
	}
	if !state.TreeExpanded[deeper] {
		t.Fatalf("TreeExpanded[%s] = false after third deepen, want true", deeper)
	}
	if state.treeExpandAllDepth != 3 {
		t.Fatalf("treeExpandAllDepth after third deepen = %d, want 3", state.treeExpandAllDepth)
	}
}

// TestApplyListingAbandonsInFlightTreeLoads is the regression test for navigating away (or
// refreshing) while a tree-mode child fetch is still in flight: ApplyListing re-roots TreeRoots
// from the freshly-fetched listing before restoring remembered expansions, so anything still
// dispatched against the old TreeRoots is dead work and must be abandoned rather than left to
// land on a tree that no longer contains its node.
func TestApplyListingAbandonsInFlightTreeLoads(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	if err := os.Mkdir(meadow, 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(meadow, "willow.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "cinder.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}

	var scheduled []string
	state.ScheduleTreeChildLoad = func(req TreeChildLoadRequest) bool {
		scheduled = append(scheduled, req.DirID)
		return true // never lands — left in flight
	}
	var cancels int
	state.CancelTreeChildLoads = func() { cancels++ }

	if err := state.ExpandAllTreeFully(10); err != nil {
		t.Fatalf("ExpandAllTreeFully: %v", err)
	}
	if len(scheduled) == 0 {
		t.Fatal("no load scheduled — test setup didn't leave meadow in flight")
	}
	inFlight := scheduled[0]

	if err := state.NavigateTo(other, "", 10); err != nil {
		t.Fatalf("NavigateTo(%s): %v", other, err)
	}
	if cancels != 1 {
		t.Fatalf("CancelTreeChildLoads called %d times after navigating away, want 1", cancels)
	}
	if len(state.treeExpandAwait) != 0 {
		t.Fatalf("treeExpandAwait = %d after navigating away, want 0", len(state.treeExpandAwait))
	}
	if changed := state.ApplyTreeChildLoad(inFlight, nil, nil, 10); changed {
		t.Fatalf("ApplyTreeChildLoad(%s) = true after navigating away, want false (stale)", inFlight)
	}
}

// TestTreeRefreshKeepsFilteredCursorIdentity is the characterizing test for capturing
// priorTreeCursorID from treeRows[displayIndex]: a filter that hides an earlier same-name
// row makes Cursor a display index, so indexing treeRows with it restores the hidden path
// (or a neighbor) instead of the visible cursor's path.
func TestTreeRefreshKeepsFilteredCursorIdentity(t *testing.T) {
	root := t.TempDir()
	amber := filepath.Join(root, "amber.txt")
	harbor := filepath.Join(root, "harbor.txt")
	notes := filepath.Join(root, "notes.txt")
	for _, path := range []string{amber, harbor, notes} {
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
	}

	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}

	state.SetEntryFilter(&EntryFilter{
		ID:    "hide-amber",
		Label: "hide amber",
		Match: func(e localfs.Entry, _ *State) bool {
			return e.Path != amber
		},
	})
	state.selectVisibleEntryByPath(notes)
	entry, ok := state.CurrentEntry()
	if !ok || entry.Path != notes {
		t.Fatalf("cursor before refresh = %+v ok=%v, want %q", entry, ok, notes)
	}
	raw, rawOK := state.rawIndexForCursor()
	if !rawOK || raw == state.Cursor {
		t.Fatalf("filter should make display cursor %d differ from raw index %d", state.Cursor, raw)
	}
	if state.Cursor >= len(state.treeRows) || state.treeRows[state.Cursor].ID == notes {
		t.Fatalf("treeRows[displayCursor] must be a different path so the bug is observable")
	}
	priorScroll := state.ScrollOffset
	priorCursor := state.Cursor

	if err := state.Refresh(10); err != nil {
		t.Fatalf("Refresh: %v", err)
	}

	got, ok := state.CurrentEntry()
	if !ok || got.Path != notes {
		t.Fatalf("cursor after refresh = %q ok=%v, want %q (filtered display index must not pick treeRows[Cursor])", got.Path, ok, notes)
	}
	if state.Cursor != priorCursor {
		t.Fatalf("display cursor = %d, want %d", state.Cursor, priorCursor)
	}
	if state.ScrollOffset != priorScroll {
		t.Fatalf("ScrollOffset = %d, want %d", state.ScrollOffset, priorScroll)
	}
}

// TestSameDirRefreshPreservesExpansionAndRefetchesChildren covers the same-directory-reload path
// (periodic refresh, post-file-op reload): an expanded directory must stay expanded across a
// refresh, and its children must be re-fetched from disk rather than served from the stale cache
// — a file deleted inside the expanded directory must disappear from the tree.
func TestSameDirRefreshPreservesExpansionAndRefetchesChildren(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	if err := os.Mkdir(meadow, 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	doomed := filepath.Join(meadow, "quartz.txt")
	if err := os.WriteFile(doomed, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(meadow, "salted.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}
	if err := state.ExpandTreeCursorRow(10); err != nil {
		t.Fatalf("ExpandTreeCursorRow: %v", err)
	}
	if got := state.VisibleEntryCount(); got != 3 {
		t.Fatalf("VisibleEntryCount after expand = %d, want 3 (meadow + 2 children)", got)
	}

	if err := os.Remove(doomed); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if err := state.Refresh(10); err != nil {
		t.Fatalf("Refresh: %v", err)
	}

	if !state.TreeExpanded[meadow] {
		t.Fatal("TreeExpanded[meadow] = false after refresh, want true (still expanded)")
	}
	if got := state.VisibleEntryCount(); got != 2 {
		t.Fatalf("VisibleEntryCount after refresh = %d, want 2 (meadow + salted.txt; quartz.txt re-fetched away)", got)
	}
	if state.SelectVisibleEntry("quartz.txt") {
		t.Fatal("quartz.txt still visible after refresh, want re-fetch to drop it (not served from cache)")
	}
}

// TestReturnToDrasticallyChangedDirectory covers the "drastic content changes" degrade-gracefully
// requirement: returning to a directory whose expanded subdirectory and highlighted file both
// vanished (replaced with unrelated content) must show no stale rows, disregard the vanished
// expansion, and fall back the cursor to the nearest remaining row rather than crashing or
// resurrecting deleted entries.
func TestReturnToDrasticallyChangedDirectory(t *testing.T) {
	root := t.TempDir()
	lagoon := filepath.Join(root, "lagoon")
	if err := os.Mkdir(lagoon, 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	nested := filepath.Join(lagoon, "ember.txt")
	if err := os.WriteFile(nested, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "cinder.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	state, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !state.SetListLayout(ListLayoutTree, 10) {
		t.Fatal("SetListLayout(Tree) = false, want true")
	}
	if err := state.ExpandTreeCursorRow(10); err != nil {
		t.Fatalf("ExpandTreeCursorRow: %v", err)
	}
	if !state.selectVisibleEntryByPath(nested) {
		t.Fatal("selectVisibleEntryByPath(ember.txt) = false, want true")
	}

	if err := state.NavigateTo(other, "", 10); err != nil {
		t.Fatalf("NavigateTo(%s): %v", other, err)
	}

	if err := os.RemoveAll(lagoon); err != nil {
		t.Fatalf("RemoveAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "granite.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	if err := state.NavigateTo(root, "", 10); err != nil {
		t.Fatalf("NavigateTo(%s): %v", root, err)
	}

	// A stale TreeExpanded[lagoon] entry (if any survives) is inert: treeflat.Flatten only
	// consults flags for nodes that exist in the fresh TreeRoots, and lagoon has none.
	if state.SelectVisibleEntry("ember.txt") {
		t.Fatal("ember.txt still selectable after deletion, want it gone from the tree")
	}
	if got := state.VisibleEntryCount(); got != 1 {
		t.Fatalf("VisibleEntryCount = %d, want 1 (granite.txt only, lagoon removed)", got)
	}
	entry, ok := state.CurrentEntry()
	if !ok || entry.Name != "granite.txt" {
		t.Fatalf("CurrentEntry = %+v ok=%v, want granite.txt (nearest-remaining fallback)", entry, ok)
	}
}

// A filter that hides a parent but keeps its grandchild makes the filtered depth sequence jump
// (0 -> 2); connector recomputation must not index past its ancestor stack.
func TestRecomputeFilteredTreeConnectorsDepthJump(t *testing.T) {
	s := &State{ListLayout: ListLayoutTree}
	s.treeRows = []treeflat.Row[TreeEntry]{{Depth: 0}, {Depth: 1}, {Depth: 2}, {Depth: 0}}
	for _, idx := range [][]int{{0, 2, 3}, {2}} {
		s.filteredIdx = idx
		s.recomputeFilteredTreeConnectors()
		for i, raw := range idx {
			d := s.treeRows[raw].Depth
			if d > 0 && len(s.filteredTreeShape[i].AncestorHasNext) < d-1 {
				t.Fatalf("filter %v row %d: AncestorHasNext len %d, depth %d", idx, i, len(s.filteredTreeShape[i].AncestorHasNext), d)
			}
		}
	}
}
