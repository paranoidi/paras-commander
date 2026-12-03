package panel

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

func matchNamesFixture(t *testing.T, names ...string) (State, string) {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s, s.Path.String()
}

func mapPtr(m map[string]struct{}) uintptr { return reflect.ValueOf(m).Pointer() }

func TestNamesDirectlyInCached(t *testing.T) {
	t.Parallel()
	s, dir := matchNamesFixture(t, "lantern", "meadow", "violin")
	m := s.NamesDirectlyIn(dir)
	if len(m) != 3 {
		t.Fatalf("names = %v", m)
	}
	if mapPtr(s.NamesDirectlyIn(dir)) != mapPtr(m) {
		t.Fatal("second call rebuilt the map")
	}
	cp := s
	if mapPtr(cp.NamesDirectlyIn(dir)) != mapPtr(m) {
		t.Fatal("State copy did not share the cache")
	}
	s.Move(1, 10)
	if mapPtr(s.NamesDirectlyIn(dir)) != mapPtr(m) {
		t.Fatal("cursor move invalidated the cache")
	}
	other := s.NamesDirectlyIn(filepath.Join(dir, "elsewhere"))
	if len(other) != 0 || mapPtr(other) == mapPtr(m) {
		t.Fatalf("different dir returned %v", other)
	}
}

func TestNamesDirectlyInTracksListingChanges(t *testing.T) {
	t.Parallel()
	s, dir := matchNamesFixture(t, "lantern", "meadow")
	before := s.NamesDirectlyIn(dir)

	added := filepath.Join(dir, "harbor")
	if !s.InsertEntries([]localfs.Entry{{Name: "harbor", Path: added, Type: localfs.EntryFile}}, 10) {
		t.Fatal("InsertEntries did nothing")
	}
	got := s.NamesDirectlyIn(dir)
	if _, ok := got["harbor"]; !ok || mapPtr(got) == mapPtr(before) {
		t.Fatalf("insert not visible: %v", got)
	}

	if !s.RenameEntry(added, "willow", 10) {
		t.Fatal("RenameEntry did nothing")
	}
	got = s.NamesDirectlyIn(dir)
	if _, ok := got["willow"]; !ok {
		t.Fatalf("rename not visible: %v", got)
	}
	if _, ok := got["harbor"]; ok {
		t.Fatalf("old name still present: %v", got)
	}

	if err := os.WriteFile(filepath.Join(dir, "cedar"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.Refresh(10); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.NamesDirectlyIn(dir)["cedar"]; !ok {
		t.Fatal("reload not visible")
	}
}

func TestNamesDirectlyInLiteralRebuilds(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "orchard")
	s := State{Path: pathloc.MustParse(dir)}
	s.Entries = append(s.Entries, localfs.Entry{Name: "anchor", Path: filepath.Join(dir, "anchor")})
	if got := s.NamesDirectlyIn(dir); len(got) != 1 {
		t.Fatalf("got %v", got)
	}
	s.Entries = append(s.Entries, localfs.Entry{Name: "ember", Path: filepath.Join(dir, "ember")})
	if got := s.NamesDirectlyIn(dir); len(got) != 2 {
		t.Fatalf("direct Entries edit not seen: %v", got)
	}
}

// Tree rows and filters feed the name set, so expand, collapse, filter and layout changes must not
// serve the previous answer.
func TestNamesDirectlyInTracksTreeAndFilter(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, f := range []string{"meadow/anchor", "meadow/violin", "pebble"} {
		p := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	meadow := filepath.Join(s.Path.String(), "meadow")

	s.SetListLayout(ListLayoutTree, 10)
	if got := s.NamesDirectlyIn(meadow); len(got) != 0 {
		t.Fatalf("collapsed: %v", got)
	}
	if err := s.ToggleTreeExpand(10); err != nil { // cursor starts on meadow
		t.Fatal(err)
	}
	if got := s.NamesDirectlyIn(meadow); len(got) != 2 {
		t.Fatalf("expanded: %v", got)
	}
	s.SetEntryFilter(&EntryFilter{ID: "no-anchor", Match: func(e localfs.Entry, _ *State) bool { return e.Name != "anchor" }})
	got := s.NamesDirectlyIn(meadow)
	if _, hidden := got["anchor"]; hidden || len(got) != 1 {
		t.Fatalf("filtered: %v", got)
	}
	s.SetEntryFilter(nil)
	if got := s.NamesDirectlyIn(meadow); len(got) != 2 {
		t.Fatalf("filter cleared: %v", got)
	}
	if err := s.ToggleTreeExpand(10); err != nil {
		t.Fatal(err)
	}
	if got := s.NamesDirectlyIn(meadow); len(got) != 0 {
		t.Fatalf("collapsed again: %v", got)
	}

	top := s.Path.String()
	treeNames := s.NamesDirectlyIn(top)
	s.SetEntryFilter(&EntryFilter{ID: "no-pebble", Match: func(e localfs.Entry, _ *State) bool { return e.Name != "pebble" }})
	if _, hidden := s.NamesDirectlyIn(top)["pebble"]; hidden {
		t.Fatalf("tree filter must hide the name (before: %v)", treeNames)
	}
	s.SetListLayout(ListLayoutFlat, 10)
	if _, ok := s.NamesDirectlyIn(top)["pebble"]; !ok {
		t.Fatal("flat layout reads Entries unfiltered, so the name must return")
	}
}

// ContentHashCounts counts the hashes of the visible rows: an expanded child counts, a collapsed
// one does not, and a panel that does not browse with the fileindex has none.
func TestContentHashCountsFollowVisibleTreeRows(t *testing.T) {
	t.Parallel()
	s, dirID := setupTreeStateWithOneDir(t)
	s.ScheduleTreeChildLoad = func(TreeChildLoadRequest) bool { return true }
	if err := s.ExpandTreeCursorRow(10); err != nil {
		t.Fatal(err)
	}
	kids := []localfs.Entry{
		{Name: "violin.txt", Path: filepath.Join(dirID, "violin.txt"), Type: localfs.EntryFile, ContentHash: "twin"},
		{Name: "pebble.txt", Path: filepath.Join(dirID, "pebble.txt"), Type: localfs.EntryFile, ContentHash: "twin"},
		{Name: "willow.txt", Path: filepath.Join(dirID, "willow.txt"), Type: localfs.EntryFile, ContentHash: "odd"},
		{Name: "cedar.txt", Path: filepath.Join(dirID, "cedar.txt"), Type: localfs.EntryFile},
	}
	if !s.ApplyTreeChildLoad(dirID, kids, nil, 10) {
		t.Fatal("ApplyTreeChildLoad failed")
	}
	if got := s.ContentHashCounts(); got != nil {
		t.Fatalf("counts without WithIndex = %v, want nil", got)
	}
	s.WithIndex = true
	got := s.ContentHashCounts()
	if len(got) != 2 || got["twin"] != 2 || got["odd"] != 1 {
		t.Fatalf("counts = %v, want twin:2 odd:1", got)
	}
	if mapPtr2(s.ContentHashCounts()) != mapPtr2(got) {
		t.Fatal("second call rebuilt the map")
	}
	if err := s.ToggleTreeExpand(10); err != nil { // collapse: the children are no longer visible
		t.Fatal(err)
	}
	if got := s.ContentHashCounts(); len(got) != 0 {
		t.Fatalf("counts after collapse = %v, want none", got)
	}
}

func mapPtr2(m map[string]int) uintptr { return reflect.ValueOf(m).Pointer() }

func TestEntryCountsCachedAndTracksListing(t *testing.T) {
	t.Parallel()
	s, dir := matchNamesFixture(t, "lantern", "meadow")
	if err := os.Mkdir(filepath.Join(dir, "orchard"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := s.Refresh(10); err != nil {
		t.Fatal(err)
	}
	if f, d := s.EntryCounts(); f != 2 || d != 1 {
		t.Fatalf("counts = %d files %d dirs, want 2 1", f, d)
	}
	cp := s
	if cp.entryCounts != s.entryCounts || s.entryCounts.gen != s.matchNamesRowsGen {
		t.Fatal("counts not cached / shared with State copies")
	}
	added := filepath.Join(dir, "harbor")
	if !s.InsertEntries([]localfs.Entry{{Name: "harbor", Path: added, Type: localfs.EntryFile}}, 10) {
		t.Fatal("InsertEntries did nothing")
	}
	if f, d := s.EntryCounts(); f != 3 || d != 1 {
		t.Fatalf("after insert = %d files %d dirs, want 3 1", f, d)
	}
}

func TestClearEntriesDropsCachedCounts(t *testing.T) {
	t.Parallel()
	s, _ := matchNamesFixture(t, "lantern", "meadow")
	if f, _ := s.EntryCounts(); f != 2 {
		t.Fatalf("files = %d, want 2", f)
	}
	s.ClearEntries()
	if f, d := s.EntryCounts(); f != 0 || d != 0 {
		t.Fatalf("after ClearEntries = %d files %d dirs, want 0 0", f, d)
	}
}
