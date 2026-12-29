package panel

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/quickfilter"
)

func hideTestState(t *testing.T, hide bool, files ...string) State {
	t.Helper()
	root := t.TempDir()
	for _, f := range files {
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
	s.FilterOptions = func() quickfilter.Options {
		return quickfilter.Options{CaseInsensitive: true, Hide: hide}
	}
	return s
}

func typeQuery(s *State, q string) {
	for _, r := range q {
		s.AppendFilterRune(r, 10)
	}
}

func TestQuickFilterHideNarrowsFlatListing(t *testing.T) {
	s := hideTestState(t, true, "marble", "violet", "violin", "lantern")
	typeQuery(&s, "vio")
	if got := visibleNames(&s); !slices.Equal(got, []string{"violet", "violin"}) {
		t.Fatalf("visible while typing = %v", got)
	}
	s.CancelFilter(10)
	s.SettleQuickFilter(10)
	if got := s.VisibleEntryCount(); got != 4 {
		t.Fatalf("count after cancel = %d, want 4", got)
	}
}

func TestQuickFilterHideCancelKeepsCursorEntry(t *testing.T) {
	s := hideTestState(t, true, "marble", "violet", "violin", "lantern")
	typeQuery(&s, "vio")
	cur, _ := s.CurrentEntry()
	s.CancelFilter(10)
	s.SettleQuickFilter(10)
	after, _ := s.CurrentEntry()
	if cur.Name != after.Name || cur.Name[:3] != "vio" {
		t.Fatalf("cursor entry %q before cancel, %q after", cur.Name, after.Name)
	}
}

func TestQuickFilterHideOffKeepsAllRows(t *testing.T) {
	s := hideTestState(t, false, "marble", "violet", "violin", "lantern")
	typeQuery(&s, "vio")
	if got := s.VisibleEntryCount(); got != 4 {
		t.Fatalf("count = %d, want 4", got)
	}
}

func TestQuickFilterHideNoMatchShowsNothing(t *testing.T) {
	s := hideTestState(t, true, "marble", "violet")
	typeQuery(&s, "zzzz")
	if got := s.VisibleEntryCount(); got != 0 {
		t.Fatalf("count = %d, want 0", got)
	}
	s.ClearFilter(10)
	if got := s.VisibleEntryCount(); got != 2 {
		t.Fatalf("count after clear = %d, want 2", got)
	}
}

func TestQuickFilterHideCombinesWithEntryFilter(t *testing.T) {
	s := hideTestState(t, true, "marble", "violet", "violin", "lantern")
	s.SetEntryFilter(&EntryFilter{ID: "no-violin", Match: func(e localfs.Entry, _ *State) bool { return e.Name != "violin" }})
	if got := s.VisibleEntryCount(); got != 3 {
		t.Fatalf("entry filter count = %d, want 3", got)
	}
	typeQuery(&s, "vio")
	if got := visibleNames(&s); !slices.Equal(got, []string{"violet"}) {
		t.Fatalf("visible = %v, want only violet", got)
	}
	s.CancelFilter(10)
	s.SettleQuickFilter(10)
	if got := s.VisibleEntryCount(); got != 3 {
		t.Fatalf("count after cancel = %d, want entry filter only (3)", got)
	}
}

func TestQuickFilterHideTreeKeepsAncestors(t *testing.T) {
	s := hideTestState(t, true, "meadow/anchor", "meadow/violin", "pebble", "violet")
	s.SetListLayout(ListLayoutTree, 10)
	if err := s.ToggleTreeExpand(10); err != nil { // cursor starts on meadow
		t.Fatal(err)
	}
	if got := s.VisibleEntryCount(); got != 5 {
		t.Fatalf("unfiltered tree rows = %d, want 5", got)
	}
	typeQuery(&s, "vio")
	if got := visibleNames(&s); !slices.Equal(got, []string{"meadow", "violin", "violet"}) {
		t.Fatalf("visible = %v", got)
	}
	s.CancelFilter(10)
	s.SettleQuickFilter(10)
	if got := s.VisibleEntryCount(); got != 5 {
		t.Fatalf("count after cancel = %d, want 5", got)
	}
}

func TestQuickFilterHideCancelDefersRestore(t *testing.T) {
	s := hideTestState(t, true, "marble", "violet", "violin", "lantern")
	typeQuery(&s, "vio")
	cur, _ := s.CurrentEntry()
	s.CancelFilter(10)
	if got := s.VisibleEntryCount(); got != 2 {
		t.Fatalf("count right after cancel = %d, want 2 (frozen)", got)
	}
	if after, _ := s.CurrentEntry(); after.Name != cur.Name {
		t.Fatalf("cursor entry %q after cancel, want %q", after.Name, cur.Name)
	}
	s.SettleQuickFilter(10)
	if got := s.VisibleEntryCount(); got != 4 {
		t.Fatalf("count after settle = %d, want 4", got)
	}
	if after, _ := s.CurrentEntry(); after.Name != cur.Name {
		t.Fatalf("cursor entry %q after settle, want %q", after.Name, cur.Name)
	}
}

func TestQuickFilterHideSettleWaitsForNavigation(t *testing.T) {
	s := hideTestState(t, true, "marble", "violet", "violin", "lantern")
	typeQuery(&s, "vio")
	cur, _ := s.CurrentEntry()
	s.CancelFilter(10)
	s.Loading.Begin(&AsyncLoadRequest{Loc: pathloc.MustParse(filepath.Join(t.TempDir(), "elsewhere"))})
	s.SettleQuickFilter(10)
	if got := s.VisibleEntryCount(); got != 2 {
		t.Fatalf("count during navigation = %d, want 2", got)
	}
	s.Loading.Finish()
	s.SettleQuickFilter(10)
	if got := s.VisibleEntryCount(); got != 4 {
		t.Fatalf("count after navigation cleared = %d, want 4", got)
	}
	if after, _ := s.CurrentEntry(); after.Name != cur.Name {
		t.Fatalf("cursor entry %q, want %q", after.Name, cur.Name)
	}
}
