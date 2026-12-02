package panel

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/paranoidi/paras-commander/internal/localfs"
)

// A selected path outside the listing is resolved from the off-listing metadata; only a path in
// neither goes to the resolver, and UnresolvedSelectedPaths names exactly those.
func TestSelectedEntriesUsesOffListingMetaBeforeResolver(t *testing.T) {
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

	var resolved []string
	entries, err := s.SelectedEntries(false, func(path string) (localfs.Entry, error) {
		resolved = append(resolved, path)
		return localfs.Entry{Name: "birch.txt", Path: path}, nil
	})
	if err != nil || len(entries) != 2 {
		t.Fatalf("entries = %v err = %v", entries, err)
	}
	if len(resolved) != 1 || resolved[0] != unknown {
		t.Fatalf("resolver ran for %v, want only %s", resolved, unknown)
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

	// skipMissing still skips a failing resolver.
	s.AddSelection(unknown)
	s.SetOffListingMeta(nil)
	entries, err = s.SelectedEntries(true, func(string) (localfs.Entry, error) { return localfs.Entry{}, errors.New("gone") })
	if err != nil || len(entries) != 0 {
		t.Fatalf("skipMissing: entries = %v err = %v", entries, err)
	}
}
