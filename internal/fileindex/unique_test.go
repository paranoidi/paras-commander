package fileindex

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/paranoidi/fileindex/db"
	"github.com/paranoidi/paras-commander/internal/compare"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

// uniqueTree indexes a tree of random-word files and returns its root and the index.
func uniqueTree(t *testing.T, files map[string][]byte) (string, *Index) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeUniqueFiles(t, root, files)
	x := testIndex(t, initIndex(t))
	if err := x.ScanTask([]string{root}).Run(context.Background(), &recReporter{}); err != nil {
		t.Fatal(err)
	}
	return root, x
}

func writeUniqueFiles(t *testing.T, root string, files map[string][]byte) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// uniqueRels is the listed files relative to root, sorted.
func uniqueRels(t *testing.T, root string, files []db.Found) []string {
	t.Helper()
	out := make([]string, 0, len(files))
	for _, f := range files {
		rel, err := filepath.Rel(root, f.Path)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, rel)
	}
	return out
}

func TestUniqueFiles(t *testing.T) {
	root, x := uniqueTree(t, map[string][]byte{
		"harbor/lone.txt":        []byte("only one of me"),
		"harbor/meadow.txt":      []byte("clover and thistle"),
		"orchard/clover.txt":     []byte("clover and thistle"),
		"harbor/twin-east.txt":   []byte("two inside"),
		"harbor/deep/twin-w.txt": []byte("two inside"),
		"harbor/lantern.jpg":     jpegWithExif(t, "camera A"),
		"orchard/pebble.jpg":     jpegWithExif(t, "camera B, longer"),
		"harbor/tundra.txt":      nil,
		"harbor/spruce.txt":      []byte("sibling prefix"),
		"harbor-north/fern.txt":  []byte("sibling prefix"),
		"orchard/bramble.txt":    []byte("a lone patch"),
	})
	at := func(dir string) string { return filepath.Join(root, dir) }

	for _, tc := range []struct {
		name  string
		scope []string
		want  []string
		// checked counts the compared files, with and without copies outside.
		checked int
	}{
		{
			// meadow, lantern (metadata only) and spruce (a directory sharing the name's prefix is
			// outside) have copies outside; both twins stay; the empty file is skipped.
			"one directory", []string{at("harbor")},
			[]string{"harbor/deep/twin-w.txt", "harbor/lone.txt", "harbor/twin-east.txt"}, 6,
		},
		{
			// A copy in the other selected directory is not outside the scope.
			"two directories", []string{at("harbor"), at("orchard")},
			[]string{
				"harbor/deep/twin-w.txt", "harbor/lantern.jpg", "harbor/lone.txt", "harbor/meadow.txt",
				"harbor/twin-east.txt", "orchard/bramble.txt", "orchard/clover.txt", "orchard/pebble.jpg",
			}, 9,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := x.UniqueFiles(tc.scope)
			if err != nil {
				t.Fatal(err)
			}
			if got := uniqueRels(t, root, res.Files); !slices.Equal(got, tc.want) {
				t.Fatalf("files = %v, want %v", got, tc.want)
			}
			if res.Empty != 1 || res.Checked != tc.checked || res.CheckedBytes == 0 {
				t.Fatalf("empty = %d checked = %d (%d bytes), want %d", res.Empty, res.Checked, res.CheckedBytes, tc.checked)
			}
			if len(res.Unverified) != 0 || len(res.NotIndexed) != 0 {
				t.Fatalf("unverified = %v, notIndexed = %v", res.Unverified, res.NotIndexed)
			}
		})
	}
}

func TestUniqueFilesFlagsWhatItCannotRuleOut(t *testing.T) {
	head := func(first byte) []byte {
		b := make([]byte, 30000)
		b[0] = first
		return b
	}
	root, x := uniqueTree(t, map[string][]byte{
		"orchard/anchor.bin": head('a'),
		"harbor/lone.txt":    []byte("only one of me"),
	})
	writeUniqueFiles(t, root, map[string][]byte{
		"harbor/willow.bin":  head('a'), // same size and head as a file outside
		"harbor/sparrow.bin": head('c'), // no match, but not fully hashed
	})
	if err := x.ScanFastTask([]string{root}).Run(context.Background(), &recReporter{}); err != nil {
		t.Fatal(err)
	}
	res, err := x.UniqueFiles([]string{filepath.Join(root, "harbor")})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"harbor/lone.txt", "harbor/sparrow.bin", "harbor/willow.bin"}
	if got := uniqueRels(t, root, res.Files); !slices.Equal(got, want) {
		t.Fatalf("files = %v, want %v", got, want)
	}
	for rel, flagged := range map[string]bool{"harbor/lone.txt": false, "harbor/sparrow.bin": true, "harbor/willow.bin": true} {
		if res.Unverified[filepath.Join(root, rel)] != flagged {
			t.Errorf("%s: unverified = %v, want %v", rel, !flagged, flagged)
		}
	}
	if want := []string{filepath.Join(root, "harbor/sparrow.bin"), filepath.Join(root, "harbor/willow.bin")}; !slices.Equal(res.ToHash, want) {
		t.Fatalf("toHash = %v, want %v", res.ToHash, want)
	}
	// Hashing them settles both: willow matches the file outside, sparrow is proven unique.
	if err := x.HashFilesTask(res.ToHash, func() {}).Run(context.Background(), &recReporter{}); err != nil {
		t.Fatal(err)
	}
	settled, err := x.UniqueFiles([]string{filepath.Join(root, "harbor")})
	if err != nil {
		t.Fatal(err)
	}
	if got := uniqueRels(t, root, settled.Files); !slices.Equal(got, []string{"harbor/lone.txt", "harbor/sparrow.bin"}) || len(settled.Unverified) != 0 || len(settled.ToHash) != 0 {
		t.Fatalf("settled: files = %v unverified = %v toHash = %v", got, settled.Unverified, settled.ToHash)
	}
}

// The file outside a potential match is hashed too: only the fast-hashed side can settle it.
func TestUniqueFilesHashTargetsTheFastHashedSideOutside(t *testing.T) {
	head := make([]byte, 30000)
	root, x := uniqueTree(t, map[string][]byte{"orchard/anchor.bin": head})
	writeUniqueFiles(t, root, map[string][]byte{"harbor/willow.bin": head})
	if err := x.ScanFastTask([]string{root}).Run(context.Background(), &recReporter{}); err != nil {
		t.Fatal(err)
	}
	res, err := x.UniqueFiles([]string{filepath.Join(root, "orchard")})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.ToHash, []string{filepath.Join(root, "harbor/willow.bin")}) {
		t.Fatalf("toHash = %v", res.ToHash)
	}
}

func TestUniqueFilesOtherSideOfPotentialMatchIsFlagged(t *testing.T) {
	head := func(first byte) []byte {
		b := make([]byte, 30000)
		b[0] = first
		return b
	}
	root, x := uniqueTree(t, map[string][]byte{"orchard/anchor.bin": head('a')})
	writeUniqueFiles(t, root, map[string][]byte{"harbor/willow.bin": head('a')})
	if err := x.ScanFastTask([]string{root}).Run(context.Background(), &recReporter{}); err != nil {
		t.Fatal(err)
	}
	// The other side of the potential match is fully hashed, and still cannot be ruled out.
	res, err := x.UniqueFiles([]string{filepath.Join(root, "orchard")})
	if err != nil {
		t.Fatal(err)
	}
	if got := uniqueRels(t, root, res.Files); !slices.Equal(got, []string{"orchard/anchor.bin"}) || !res.Unverified[res.Files[0].Path] {
		t.Fatalf("files = %v, unverified = %v", got, res.Unverified)
	}
}

func TestUniqueFilesReportsDirectoriesNotIndexed(t *testing.T) {
	root, x := uniqueTree(t, map[string][]byte{"harbor/lone.txt": []byte("only one of me")})
	missing := filepath.Join(root, "thistle")
	if err := os.Mkdir(missing, 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := x.UniqueFiles([]string{missing})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 0 || !slices.Equal(res.NotIndexed, []string{missing}) {
		t.Fatalf("nothing indexed: files = %v, notIndexed = %v", res.Files, res.NotIndexed)
	}
	res, err = x.UniqueFiles([]string{filepath.Join(root, "harbor"), missing})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 1 || !slices.Equal(res.NotIndexed, []string{missing}) {
		t.Fatalf("partly indexed: files = %v, notIndexed = %v", res.Files, res.NotIndexed)
	}
}

// Only a separate, unchanged file on disk counts as a copy, whatever the index says.
func TestVerifyCopies(t *testing.T) {
	root, x := uniqueTree(t, map[string][]byte{
		"harbor/kept.txt": []byte("kept words"), "orchard/kept.txt": []byte("kept words"),
		"harbor/gone.txt": []byte("gone words"), "orchard/gone.txt": []byte("gone words"),
		"harbor/second.txt": []byte("second words"), "orchard/second-a.txt": []byte("second words"), "orchard/second-b.txt": []byte("second words"),
		"harbor/edited.txt": []byte("edited words"), "orchard/edited.txt": []byte("edited words"),
		"harbor/local.txt": []byte("local words"), "orchard/local.txt": []byte("local words"),
		"harbor/linked.txt": []byte("linked words"), "orchard/linked.txt": []byte("linked words"),
		"harbor/removed.txt": []byte("removed words"), "orchard/removed.txt": []byte("removed words"),
		"harbor/lone.txt": []byte("no copy at all"),
	})
	linkIndexed(t, x, root, "harbor/linked.txt", "orchard/linked.txt")
	at := func(rel string) string { return filepath.Join(root, rel) }
	for _, rel := range []string{"orchard/gone.txt", "orchard/second-a.txt", "harbor/removed.txt"} {
		if err := os.Remove(at(rel)); err != nil {
			t.Fatal(err)
		}
	}
	writeUniqueFiles(t, root, map[string][]byte{
		"orchard/edited.txt": []byte("another text"), // the copy changed
		"harbor/local.txt":   []byte("a new text"),   // the file itself changed
	})
	res, err := x.UniqueFiles([]string{at("harbor")})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Copied) != 7 {
		t.Fatalf("copied = %+v, want all but lone.txt", res.Copied)
	}
	var got []db.Found
	run := func(ctx context.Context) error {
		missing, err := x.VerifyCopies(ctx, res.Copied, func(done, total int) {
			if done >= total {
				t.Errorf("progress %d of %d", done, total)
			}
		})
		got = nil
		for _, c := range missing {
			got = append(got, c.Found)
		}
		return err
	}
	if err := run(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []string{"harbor/edited.txt", "harbor/gone.txt", "harbor/linked.txt", "harbor/local.txt"}
	if rels := uniqueRels(t, root, got); !slices.Equal(rels, want) {
		t.Fatalf("missing = %v, want %v", rels, want)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := run(ctx); err == nil || got != nil {
		t.Fatalf("canceled: err = %v missing = %+v", err, got)
	}
}

func noProgress(int, int) {}

// The view deletes from these groups, so a group needs a separate, unchanged copy on disk on each
// side, and a member that is not on disk is never the one that is left.
func TestDedupOutsideChecksTheDisk(t *testing.T) {
	root, x := uniqueTree(t, map[string][]byte{
		"harbor/kept.txt": []byte("kept words"), "orchard/kept.txt": []byte("kept words"),
		"harbor/gone.txt": []byte("gone words"), "harbor/gone-twin.txt": []byte("gone words"), "orchard/gone.txt": []byte("gone words"),
		"harbor/second.txt": []byte("second words"), "orchard/second-a.txt": []byte("second words"), "orchard/second-b.txt": []byte("second words"),
		"harbor/edited.txt": []byte("edited words"), "orchard/edited.txt": []byte("edited words"),
		"harbor/linked.txt": []byte("linked words"), "orchard/linked.txt": []byte("linked words"),
		"harbor/removed.txt": []byte("removed words"), "orchard/removed.txt": []byte("removed words"),
	})
	linkIndexed(t, x, root, "harbor/linked.txt", "orchard/linked.txt")
	fast := make([]byte, 30000)
	writeUniqueFiles(t, root, map[string][]byte{"harbor/fast.bin": fast, "orchard/fast.bin": fast})
	if err := x.ScanFastTask([]string{root}).Run(context.Background(), &recReporter{}); err != nil {
		t.Fatal(err)
	}
	at := func(rel string) string { return filepath.Join(root, rel) }
	for _, rel := range []string{"orchard/gone.txt", "orchard/second-a.txt", "harbor/removed.txt", "orchard/fast.bin"} {
		if err := os.Remove(at(rel)); err != nil {
			t.Fatal(err)
		}
	}
	writeUniqueFiles(t, root, map[string][]byte{"orchard/edited.txt": []byte("another text")})
	files, _, unbacked, err := x.DedupOutside(context.Background(), at("harbor"), noProgress)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range files {
		rel, err := filepath.Rel(root, "/"+f.Rel)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, rel)
	}
	slices.Sort(got)
	want := []string{"harbor/kept.txt", "harbor/second.txt", "orchard/kept.txt", "orchard/second-b.txt"}
	// Left out with no copy: gone, its twin, edited, linked and fast.
	if !slices.Equal(got, want) || unbacked != 5 {
		t.Fatalf("files = %v unbacked = %d, want %v and 5", got, unbacked, want)
	}
}

// Find duplicates on the index deletes files too: only separate, unchanged files on disk match.
func TestDedupFilesChecksTheDisk(t *testing.T) {
	root, x := uniqueTree(t, map[string][]byte{
		"harbor/kept.txt": []byte("kept words"), "orchard/kept.txt": []byte("kept words"),
		"harbor/gone.txt": []byte("gone words"), "orchard/gone.txt": []byte("gone words"),
		"harbor/edited.txt": []byte("edited words"), "orchard/edited.txt": []byte("edited words"),
		"harbor/linked.txt": []byte("linked words"), "orchard/linked.txt": []byte("linked words"),
		"harbor/lone.txt": []byte("no copy at all"),
	})
	linkIndexed(t, x, root, "harbor/linked.txt", "orchard/linked.txt")
	fast := make([]byte, 30000)
	writeUniqueFiles(t, root, map[string][]byte{"harbor/hashed-a.bin": fast, "harbor/hashed-b.bin": fast})
	if err := x.ScanTask([]string{root}).Run(context.Background(), &recReporter{}); err != nil {
		t.Fatal(err)
	}
	writeUniqueFiles(t, root, map[string][]byte{"orchard/fast.bin": fast})
	if err := x.ScanFastTask([]string{root}).Run(context.Background(), &recReporter{}); err != nil {
		t.Fatal(err)
	}
	at := func(rel string) string { return filepath.Join(root, rel) }
	for _, rel := range []string{"orchard/gone.txt", "orchard/fast.bin"} {
		if err := os.Remove(at(rel)); err != nil {
			t.Fatal(err)
		}
	}
	writeUniqueFiles(t, root, map[string][]byte{"orchard/edited.txt": []byte("another text")})
	loc, err := pathloc.FileIndex(root)
	if err != nil {
		t.Fatal(err)
	}
	groups := func(only []string) (out []string, stale int) {
		t.Helper()
		files, hashes, stale, err := x.DedupFiles(context.Background(), loc, only, noProgress)
		if err != nil {
			t.Fatal(err)
		}
		byHash := map[[32]byte][]string{}
		for _, f := range files {
			if f.Potential != ([32]byte{}) {
				t.Errorf("%s is potential with no fast-hashed file left", f.Rel)
			}
			if h, ok := hashes[f.Rel]; ok {
				byHash[h] = append(byHash[h], f.Rel)
			}
		}
		for _, rels := range byHash {
			if len(rels) > 1 {
				out = append(out, rels...)
			}
		}
		slices.Sort(out)
		return out, stale
	}
	// gone.txt and fast.bin are gone, edited.txt changed; the linked pair is one file.
	want := []string{"harbor/hashed-a.bin", "harbor/hashed-b.bin", "harbor/kept.txt", "orchard/kept.txt"}
	if got, stale := groups(nil); !slices.Equal(got, want) || stale != 3 {
		t.Fatalf("groups = %v stale = %d, want %v and 3", got, stale, want)
	}
	// Within one subtree nothing outside it is looked at.
	if got, stale := groups([]string{"harbor"}); !slices.Equal(got, want[:2]) || stale != 0 {
		t.Fatalf("scoped groups = %v stale = %d, want %v and 0", got, stale, want[:2])
	}
}

// A file the index has no content hash for still counts against its directory: two directories are
// duplicates only when every file in them is known to match.
func TestUnhashedFileRulesOutDirectoryDuplicate(t *testing.T) {
	root, x := uniqueTree(t, map[string][]byte{
		"harbor/kept.txt": []byte("kept words"), "orchard/kept.txt": []byte("kept words"),
	})
	loc := at(t, root)
	dirGroups := func() int {
		t.Helper()
		done := make(chan compare.DedupSnapshot, 1)
		sess := compare.StartDedup(context.Background(), loc, compare.DedupOptions{
			Indexed: func(ctx context.Context, progress func(done, total int)) ([]compare.FileRecord, map[string][32]byte, int, error) {
				return x.DedupFiles(ctx, loc, nil, progress)
			},
			OnUpdate: func(s compare.DedupSnapshot) {
				if s.Phase == compare.DedupDone || s.Phase == compare.DedupError {
					done <- s
				}
			},
		})
		defer sess.Close()
		snap := <-done
		if snap.Phase != compare.DedupDone || len(snap.Groups) != 1 {
			t.Fatalf("snapshot = %+v, want the kept pair", snap)
		}
		return len(snap.DirGroups)
	}
	if n := dirGroups(); n != 1 {
		t.Fatalf("directory groups = %d, want 1", n)
	}
	writeUniqueFiles(t, root, map[string][]byte{"orchard/only-here.bin": make([]byte, 30000)})
	if err := x.ScanFastTask([]string{root}).Run(context.Background(), &recReporter{}); err != nil {
		t.Fatal(err)
	}
	if n := dirGroups(); n != 0 {
		t.Fatalf("directory groups = %d beside an unhashed file, want 0", n)
	}
}

// linkIndexed replaces the file at link with a hard link to target and indexes it, so both paths
// match the index and only os.SameFile tells that there is one file.
func linkIndexed(t *testing.T, x *Index, root, target, link string) {
	t.Helper()
	target, link = filepath.Join(root, target), filepath.Join(root, link)
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(target, link); err != nil {
		t.Fatal(err)
	}
	if err := x.ScanTask([]string{root}).Run(context.Background(), &recReporter{}); err != nil {
		t.Fatal(err)
	}
}
