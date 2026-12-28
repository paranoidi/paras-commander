package panel

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// dirFilterFixture is orchard/{plum.txt,pear.log} and grove/fig.log beside maple.txt and
// birch.log, with the panel at the root.
func dirFilterFixture(t *testing.T) (*State, string) {
	t.Helper()
	root := t.TempDir()
	for _, p := range []string{"orchard/plum.txt", "orchard/pear.log", "grove/fig.log", "maple.txt", "birch.log"} {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	return &s, root
}

func setPattern(t *testing.T, s *State, spec FilterSpec) {
	t.Helper()
	f, err := PatternFilter(spec, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.SetEntryFilter(f)
}

func wantVisible(t *testing.T, s *State, what string, want ...string) {
	t.Helper()
	var got []string
	for i := range s.VisibleEntryCount() {
		if e, _, _ := s.VisibleEntry(i); e.Name != ".." {
			got = append(got, e.Name)
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("%s: visible %v, want %v", what, got, want)
	}
}

func goTo(t *testing.T, s *State, dir string) {
	t.Helper()
	if err := s.Load(dir); err != nil {
		t.Fatal(err)
	}
}

func TestDirOnlyFilterIsSuspendedElsewhere(t *testing.T) {
	s, root := dirFilterFixture(t)
	orchard := filepath.Join(root, "orchard")
	setPattern(t, s, FilterSpec{Pattern: "*.txt"}) // converted: must not stay active deeper
	setPattern(t, s, FilterSpec{Pattern: "*.txt", DirOnly: true})
	wantVisible(t, s, "set", "maple.txt")
	if got := s.ActiveEntryFilter.Label; got != "Filter (here): *.txt" {
		t.Fatalf("label %q", got)
	}

	goTo(t, s, orchard)
	if s.ActiveEntryFilter != nil {
		t.Fatal("filter in effect in a subdirectory")
	}
	wantVisible(t, s, "subdirectory", "plum.txt", "pear.log")

	// A panel-wide filter set elsewhere leaves the directory's own in place.
	setPattern(t, s, FilterSpec{Pattern: "*.log"})
	wantVisible(t, s, "panel-wide", "pear.log")
	dup := s.Duplicate()
	for _, p := range []*State{s, &dup} {
		goTo(t, p, root)
		wantVisible(t, p, "returned", "maple.txt")
	}
	if err := s.Refresh(0); err != nil {
		t.Fatal(err)
	}
	wantVisible(t, s, "refreshed", "maple.txt")

	s.ClearEntryFilter()
	wantVisible(t, s, "cleared: panel-wide takes over", "birch.log")
	s.ClearEntryFilter()
	wantVisible(t, s, "cleared twice", "orchard", "grove", "maple.txt", "birch.log")
	goTo(t, &dup, orchard)
	goTo(t, &dup, root)
	wantVisible(t, &dup, "the copy keeps its filter", "maple.txt")
}

func TestDirOnlyFilterInTreeView(t *testing.T) {
	s, root := dirFilterFixture(t)
	if !s.SetListLayout(ListLayoutTree, 20) {
		t.Fatal("no tree layout")
	}
	if err := s.ExpandAllTreeShallow(20); err != nil {
		t.Fatal(err)
	}
	spec := FilterSpec{Pattern: "or*", DirOnly: true}
	setPattern(t, s, spec)
	wantVisible(t, s, "top level only", "orchard", "plum.txt", "pear.log")
	if files, dirs, _ := s.CountPatternMatches(FilterSpec{Pattern: "*.log", DirOnly: true}, GroupSelectMeta{}); files != 1 || dirs != 0 {
		t.Fatalf("top-level count = %d files %d dirs, want 1 and 0", files, dirs)
	}

	spec.Pattern, spec.TreeLeaves = "*.log", true
	setPattern(t, s, spec)
	wantVisible(t, s, "with tree leaves", "orchard", "pear.log", "grove", "fig.log", "birch.log")
	if files, _, _ := s.CountPatternMatches(spec, GroupSelectMeta{}); files != 3 {
		t.Fatalf("count with leaves = %d, want 3", files)
	}
	goTo(t, s, filepath.Join(root, "orchard"))
	wantVisible(t, s, "subdirectory", "plum.txt", "pear.log")
}

// A nested directory the pattern does not match is on screen, so collapse-one-level peels it first.
func TestCollapseAllTreeUnderTopLevelOnlyFilter(t *testing.T) {
	s, root := dirFilterFixture(t)
	cellar := filepath.Join(root, "orchard", "cellar")
	if err := os.MkdirAll(filepath.Join(cellar, "shelf"), 0o755); err != nil {
		t.Fatal(err)
	}
	goTo(t, s, root)
	s.SetListLayout(ListLayoutTree, 20)
	if err := s.ExpandAllTreeFully(20); err != nil {
		t.Fatal(err)
	}
	setPattern(t, s, FilterSpec{Pattern: "or*", DirOnly: true})
	orchard := filepath.Join(root, "orchard")
	for range 5 {
		if !s.TreeExpanded[cellar] {
			break
		}
		s.CollapseAllTree(20)
	}
	if s.TreeExpanded[cellar] || !s.TreeExpanded[orchard] {
		t.Fatalf("expanded = %v, want orchard open and cellar closed", s.TreeExpanded)
	}
}
