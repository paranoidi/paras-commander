package fsbackend

import (
	"testing"
	"time"

	"github.com/paranoidi/paras-commander/internal/pathloc"
)

func TestEntriesListingEqual(t *testing.T) {
	mod := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	a := []Entry{
		{Name: "a.txt", Type: EntryFile, Size: 1, ModifiedAt: mod},
		{Name: "dir", Type: EntryDirectory, Size: 0, ModifiedAt: mod},
	}
	b := []Entry{
		{Name: "dir", Type: EntryDirectory, Size: 0, ModifiedAt: mod},
		{Name: "a.txt", Type: EntryFile, Size: 1, ModifiedAt: mod},
	}
	if !EntriesListingEqual(a, b) {
		t.Fatal("order-independent equal listings reported as different")
	}
	c := append([]Entry(nil), a...)
	c[0].Size = 2
	if EntriesListingEqual(a, c) {
		t.Fatal("size change not detected")
	}
	if EntriesListingEqual(a, a[:1]) {
		t.Fatal("length mismatch not detected")
	}
}

func TestEntriesListingEqualIndexState(t *testing.T) {
	mod := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	file := func(status string) []Entry {
		return []Entry{{Name: "willow.txt", Type: EntryFile, Size: 7, ModifiedAt: mod, IndexStatus: status}}
	}
	dir := func(status string) []Entry {
		return []Entry{{Name: "orchard", Type: EntryDirectory, ModifiedAt: mod, IndexStatus: status}}
	}
	// A file that became a ghost row keeps its indexed size and mtime; only the state differs.
	if EntriesListingEqual(file("indexed"), file("missing")) || EntriesListingEqual(file("missing"), file("indexed")) {
		t.Fatal("file indexed <-> missing not detected")
	}
	// The drift pass owns these directory states, so a fresh overlay must equal any of them.
	for _, st := range []string{"indexed", "tagged", "unchecked", "differs", "unhashed"} {
		if !EntriesListingEqual(dir("indexed"), dir(st)) {
			t.Fatalf("directory state %q counted as a change", st)
		}
	}
	if EntriesListingEqual(dir("indexed"), dir("missing")) || EntriesListingEqual(dir("new"), dir("indexed")) {
		t.Fatal("directory ghost/new transition not detected")
	}
}

func TestEntriesListingEqualSeesMetadataButNotAccessTime(t *testing.T) {
	stamp := time.Unix(1700000000, 0)
	base := Entry{Name: "orchard.txt", Mode: 0o644, Owner: "wren", Group: "wren", Links: 1, ChangedAt: stamp, AccessedAt: stamp}
	for name, change := range map[string]func(*Entry){
		"mode":    func(e *Entry) { e.Mode = 0o600 },
		"owner":   func(e *Entry) { e.Owner = "heron" },
		"group":   func(e *Entry) { e.Group = "heron" },
		"links":   func(e *Entry) { e.Links = 2 },
		"changed": func(e *Entry) { e.ChangedAt = stamp.Add(time.Second) },
	} {
		other := base
		change(&other)
		if EntriesListingEqual([]Entry{base}, []Entry{other}) {
			t.Fatalf("%s change not detected", name)
		}
	}
	other := base
	other.AccessedAt = stamp.Add(time.Hour)
	if !EntriesListingEqual([]Entry{base}, []Entry{other}) {
		t.Fatal("an access time change must not count")
	}
}

func TestEntriesListingEqualSeesUnhashed(t *testing.T) {
	mod := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	row := func(unhashed bool) []Entry {
		return []Entry{{Name: "willow.txt", Type: EntryFile, Size: 7, ModifiedAt: mod, IndexStatus: "indexed", Unhashed: unhashed}}
	}
	if EntriesListingEqual(row(true), row(false)) || EntriesListingEqual(row(false), row(true)) {
		t.Fatal("an Unhashed flip is not a difference")
	}
	if !EntriesListingEqual(row(true), row(true)) {
		t.Fatal("equal rows differ")
	}
}

// A directory listed as unhashed may show differs on the panel; NoHash, not the state, tells a
// change of it apart, as Unhashed stays true while only samples arrive.
func TestEntriesListingEqualNoHash(t *testing.T) {
	dir := func(status string, noHash bool) []Entry {
		return []Entry{{Name: "orchard", Type: EntryDirectory, IndexStatus: status, Unhashed: true, NoHash: noHash}}
	}
	if !EntriesListingEqual(dir("differs", true), dir("unhashed", true)) {
		t.Fatal("a drift result over an unhashed directory counted as a change")
	}
	if EntriesListingEqual(dir("unhashed", true), dir("indexed", false)) || EntriesListingEqual(dir("differs", false), dir("unhashed", true)) {
		t.Fatal("a NoHash flip is not a difference")
	}
	file := func(status string, noHash bool) []Entry {
		return []Entry{{Name: "willow.txt", Type: EntryFile, IndexStatus: status, Unhashed: true, NoHash: noHash}}
	}
	if EntriesListingEqual(file("unhashed", true), file("sampled", false)) || EntriesListingEqual(file("", true), file("", false)) {
		t.Fatal("unhashed -> sampled is not a difference")
	}
}

func TestPanelEntryCarriesUnhashed(t *testing.T) {
	loc := pathloc.MustParse("/orchard/willow.txt")
	e := Entry{Name: "willow.txt", Loc: loc, Type: EntryFile, Unhashed: true, NoHash: true}
	if p := ToPanelEntry(e); !p.Unhashed || !p.NoHash || !FromPanelEntry(p).Unhashed || !FromPanelEntry(p).NoHash {
		t.Fatal("Unhashed lost in the conversion")
	}
}

func TestContentHashIsPartOfListingEquality(t *testing.T) {
	mod := time.Unix(1_700_000_000, 0)
	mk := func(hash string) []Entry {
		return []Entry{{Name: "willow.txt", Type: EntryFile, Size: 7, ModifiedAt: mod, IndexStatus: "indexed", ContentHash: hash}}
	}
	if EntriesListingEqual(mk("aaaa"), mk("bbbb")) {
		t.Fatal("a content hash change is not a difference")
	}
	loc := pathloc.MustParse("/harbor/willow.txt")
	e := Entry{Name: "willow.txt", Loc: loc, Type: EntryFile, ContentHash: "aaaa"}
	if ToPanelEntry(e).ContentHash != "aaaa" || FromPanelEntry(ToPanelEntry(e)).ContentHash != "aaaa" {
		t.Fatal("ContentHash lost in the conversion")
	}
}
