package panel

import (
	"path/filepath"
	"testing"

	"github.com/paranoidi/paras-commander/internal/localfs"
)

// A selected path outside the listing is resolved from the off-listing metadata; a path in neither
// is left out of SelectedEntriesKnown's entries, and its unresolved half (UnresolvedSelectedPaths)
// names exactly those.
func TestSelectedEntriesUsesOffListingMeta(t *testing.T) {
	var s State
	if err := s.Load(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	known := filepath.Join(t.TempDir(), "willow.txt")
	unknown := filepath.Join(t.TempDir(), "birch.txt")
	s.AddSelection(known)
	s.AddSelection(unknown)
	if got := s.UnresolvedSelectedPaths(); len(got) != 2 {
		t.Fatalf("unresolved = %v, want both", got)
	}

	s.MergeOffListingMeta(map[string]localfs.Entry{known: {Name: "willow.txt", Path: known, Size: 7}})
	if got := s.UnresolvedSelectedPaths(); len(got) != 1 || got[0] != unknown {
		t.Fatalf("unresolved = %v, want [%s]", got, unknown)
	}

	// Only the known path is listed; the unknown one is left out, never stat-ed.
	entries, unresolved := s.SelectedEntriesKnown()
	if len(entries) != 1 || entries[0].Path != known {
		t.Fatalf("entries = %v, want only %s", entries, known)
	}
	if len(unresolved) != 1 || unresolved[0] != unknown {
		t.Fatalf("unresolved = %v, want [%s]", unresolved, unknown)
	}

	// Merging keeps what was there, and drops what is no longer selected.
	s.MergeOffListingMeta(map[string]localfs.Entry{unknown: {Name: "birch.txt", Path: unknown}})
	if _, ok := s.OffListingMetaAt(known); !ok {
		t.Fatal("merge dropped an existing entry")
	}
	s.RemoveSelections([]string{unknown})
	s.MergeOffListingMeta(map[string]localfs.Entry{unknown: {Name: "birch.txt", Path: unknown}})
	if _, ok := s.OffListingMetaAt(unknown); ok {
		t.Fatal("merge kept an entry for a path that is not selected")
	}
}
