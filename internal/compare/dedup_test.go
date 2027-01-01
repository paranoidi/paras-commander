package compare

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/paranoidi/paras-commander/internal/fsbackend/file" // register default backend for HashFile
	"github.com/paranoidi/paras-commander/internal/fswalk"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

func writeFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// startDedup starts a session and returns a channel of its terminal/await snapshots
// (Done, Error, AwaitConfirm) in order. At most a couple are ever sent per run.
func startDedup(t *testing.T, dir string, confirmHashBytes int64) (*DedupSession, <-chan DedupSnapshot) {
	t.Helper()
	root, err := pathloc.File(dir)
	if err != nil {
		t.Fatal(err)
	}
	phases := make(chan DedupSnapshot, 8)
	sess := StartDedup(context.Background(), root, DedupOptions{
		ReadWorkers:      fixedWorkers(2),
		ConfirmHashBytes: confirmHashBytes,
		OnUpdate: func(s DedupSnapshot) {
			switch s.Phase {
			case DedupDone, DedupError, DedupAwaitConfirm:
				phases <- s
			}
		},
	})
	return sess, phases
}

func TestDedupGroupsAndSizePrefilter(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "unique.txt", "unique-content-xyz") // size 18, unique -> never hashed
	writeFile(t, dir, "a/dup1.txt", "duplicate!")         // size 10
	writeFile(t, dir, "b/dup2.txt", "duplicate!")         // size 10, identical -> duplicate pair
	writeFile(t, dir, "collide.txt", "0123456789")        // size 10, same size, different content

	sess, phases := startDedup(t, dir, 0)
	defer sess.Close()
	snap := <-phases

	if snap.Phase != DedupDone {
		t.Fatalf("phase = %v, want DedupDone", snap.Phase)
	}
	if snap.Walked != 4 {
		t.Fatalf("walked = %d, want 4", snap.Walked)
	}
	// Size prefilter: only the three size-10 files are candidates; unique.txt is skipped.
	if snap.HashTotal != 3 {
		t.Fatalf("hashTotal = %d, want 3 (unique-sized file must not be hashed)", snap.HashTotal)
	}
	if len(snap.Groups) != 1 {
		t.Fatalf("groups = %d, want 1", len(snap.Groups))
	}
	g := snap.Groups[0]
	if len(g.Files) != 2 {
		t.Fatalf("group files = %d, want 2", len(g.Files))
	}
	if g.Files[0].Rel != "a/dup1.txt" || g.Files[1].Rel != "b/dup2.txt" {
		t.Fatalf("group files = %v, want sorted [a/dup1.txt b/dup2.txt]", g.Files)
	}
}

func TestDedupWalkingPublishesFileCount(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "alpha.txt", "a")
	writeFile(t, dir, "beta.txt", "b")

	root, err := pathloc.File(dir)
	if err != nil {
		t.Fatal(err)
	}

	var walking []DedupSnapshot
	sess := StartDedup(context.Background(), root, DedupOptions{
		OnUpdate: func(s DedupSnapshot) {
			if s.Phase == DedupWalking && s.Walked > 0 {
				walking = append(walking, s)
			}
		},
	})
	defer sess.Close()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if p := sess.Snapshot().Phase; p == DedupDone || p == DedupError {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	if len(walking) == 0 {
		t.Fatal("expected walking snapshots with file count")
	}
	if walking[0].Walked < 1 {
		t.Fatalf("first walking update = %d, want >= 1", walking[0].Walked)
	}
	if got := sess.Snapshot().Walked; got != 2 {
		t.Fatalf("walked = %d, want 2", got)
	}
}

func TestDedupWalkingProgressRateLimited(t *testing.T) {
	dir := t.TempDir()
	const n = 40
	for i := range n {
		writeFile(t, dir, fmt.Sprintf("dir%d/file.txt", i), "x")
	}

	root, err := pathloc.File(dir)
	if err != nil {
		t.Fatal(err)
	}

	var updates int
	sess := StartDedup(context.Background(), root, DedupOptions{
		OnUpdate: func(s DedupSnapshot) {
			if s.Phase == DedupWalking && s.Walked > 0 {
				updates++
			}
		},
	})
	defer sess.Close()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if p := sess.Snapshot().Phase; p != DedupWalking {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	if updates >= n {
		t.Fatalf("walking updates = %d, want < %d (rate-limited)", updates, n)
	}
}

func TestDedupHashingPublishesCurrentPath(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "alpha/dup1.txt", "duplicate!")
	writeFile(t, dir, "beta/dup2.txt", "duplicate!")

	root, err := pathloc.File(dir)
	if err != nil {
		t.Fatal(err)
	}

	var hashing []DedupSnapshot
	sess := StartDedup(context.Background(), root, DedupOptions{
		ReadWorkers: fixedWorkers(1),
		OnUpdate: func(s DedupSnapshot) {
			if s.Phase == DedupHashing && s.Current != "" {
				hashing = append(hashing, s)
			}
		},
	})
	defer sess.Close()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		snap := sess.Snapshot()
		if snap.Phase == DedupDone || snap.Phase == DedupError {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	if len(hashing) == 0 {
		t.Fatal("expected hashing snapshots with a current path")
	}
	last := hashing[len(hashing)-1]
	if last.HashedBytes == 0 || last.HashTotal < 2 {
		t.Fatalf("hashing progress = %d bytes of %d files, want partial progress", last.HashedBytes, last.HashTotal)
	}
	if last.Current == "" {
		t.Fatal("hashing snapshot missing current path")
	}
	if last.Current != "alpha" && last.Current != "beta" {
		t.Fatalf("current = %q, want directory alpha or beta", last.Current)
	}
	if strings.Contains(last.Current, ".txt") {
		t.Fatalf("current = %q, want directory not filename", last.Current)
	}
}

func TestDedupHashingProgressRateLimited(t *testing.T) {
	dir := t.TempDir()
	const n = 12
	for i := range n {
		writeFile(t, dir, fmt.Sprintf("dir%d/dup.txt", i), "duplicate!")
	}

	root, err := pathloc.File(dir)
	if err != nil {
		t.Fatal(err)
	}

	var pathChanges int
	var prev string
	sess := StartDedup(context.Background(), root, DedupOptions{
		ReadWorkers: fixedWorkers(1),
		OnUpdate: func(s DedupSnapshot) {
			if s.Phase != DedupHashing || s.Current == "" {
				return
			}
			if s.Current != prev {
				pathChanges++
				prev = s.Current
			}
		},
	})
	defer sess.Close()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if p := sess.Snapshot().Phase; p == DedupDone || p == DedupError {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	// n tiny files hash in well under one progressInterval; the throttle should coalesce
	// them into far fewer visible path changes than one-per-file.
	if pathChanges >= n {
		t.Fatalf("path changes = %d, want < %d (rate-limited)", pathChanges, n)
	}
}

func TestDedupHashedBytesMonotonic(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a/dup1.txt", "duplicate!")
	writeFile(t, dir, "b/dup2.txt", "duplicate!")
	writeFile(t, dir, "c/dup3.txt", "duplicate!")

	root, err := pathloc.File(dir)
	if err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var seen []DedupSnapshot
	sess := StartDedup(context.Background(), root, DedupOptions{
		ReadWorkers:     fixedWorkers(2),
		ReadBufferBytes: 4,
		OnUpdate: func(s DedupSnapshot) {
			if s.Phase == DedupHashing || s.Phase == DedupDone {
				mu.Lock()
				seen = append(seen, s)
				mu.Unlock()
			}
		},
	})
	defer sess.Close()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if p := sess.Snapshot().Phase; p == DedupDone || p == DedupError {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(seen) == 0 {
		t.Fatal("expected hashing/done snapshots")
	}
	for i := 1; i < len(seen); i++ {
		if seen[i].HashedBytes < seen[i-1].HashedBytes {
			t.Fatalf("HashedBytes regressed at %d: %d -> %d", i, seen[i-1].HashedBytes, seen[i].HashedBytes)
		}
	}
	last := seen[len(seen)-1]
	if last.Phase != DedupDone {
		t.Fatalf("last phase = %v, want DedupDone", last.Phase)
	}
	if last.HashedBytes != last.HashBytesTotal {
		t.Fatalf("done HashedBytes = %d, want HashBytesTotal %d", last.HashedBytes, last.HashBytesTotal)
	}
}

func TestDedupCurrentFileAboveThreshold(t *testing.T) {
	dir := t.TempDir()
	content := strings.Repeat("harbor lantern meadow ", 6) // 132 bytes
	writeFile(t, dir, "alpha/voyage.dat", content)
	writeFile(t, dir, "beta/voyage.dat", content)

	run := func(t *testing.T, fileProgressBytes int64) []DedupSnapshot {
		t.Helper()
		root, err := pathloc.File(dir)
		if err != nil {
			t.Fatal(err)
		}
		var mu sync.Mutex
		var hashing []DedupSnapshot
		sess := StartDedup(context.Background(), root, DedupOptions{
			ReadWorkers:       fixedWorkers(1),
			ReadBufferBytes:   8, // several callbacks per file before completion
			FileProgressBytes: fileProgressBytes,
			OnUpdate: func(s DedupSnapshot) {
				if s.Phase == DedupHashing {
					mu.Lock()
					hashing = append(hashing, s)
					mu.Unlock()
				}
			},
		})
		defer sess.Close()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if p := sess.Snapshot().Phase; p == DedupDone || p == DedupError {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		mu.Lock()
		defer mu.Unlock()
		return append([]DedupSnapshot(nil), hashing...)
	}

	withFile := run(t, 1)
	found := false
	for _, s := range withFile {
		if s.CurrentFile == "" {
			continue
		}
		found = true
		if strings.Contains(s.CurrentFile, "/") {
			t.Fatalf("CurrentFile = %q, want filename without path", s.CurrentFile)
		}
		if s.CurrentFile != "voyage.dat" {
			t.Fatalf("CurrentFile = %q, want voyage.dat", s.CurrentFile)
		}
		if s.CurrentFileSize != int64(len(content)) {
			t.Fatalf("CurrentFileSize = %d, want %d", s.CurrentFileSize, len(content))
		}
		if s.CurrentFileDone <= 0 || s.CurrentFileDone > s.CurrentFileSize {
			t.Fatalf("CurrentFileDone = %d, want within (0, %d]", s.CurrentFileDone, s.CurrentFileSize)
		}
	}
	if !found {
		t.Fatal("expected a hashing snapshot with CurrentFile above threshold")
	}

	for _, s := range run(t, 0) {
		if s.CurrentFile != "" {
			t.Fatalf("CurrentFile = %q with threshold disabled, want empty", s.CurrentFile)
		}
	}
}

func TestDedupChunkedEarlyBail(t *testing.T) {
	dir := t.TempDir()
	// Chunk size 8. Size class A (24 bytes): two identical duplicates, one file
	// diverging in the first chunk, one diverging only in the last chunk.
	writeFile(t, dir, "a/copper.dat", "prefix00middle00suffix00")
	writeFile(t, dir, "b/copper.dat", "prefix00middle00suffix00")
	writeFile(t, dir, "c/early.dat", "DIFFER00middle00suffix00")
	writeFile(t, dir, "d/late.dat", "prefix00middle00DIFFER00")
	// Size class B (16 bytes): both share size-class-A's first chunk as prefix
	// but differ from each other there is no pair, so both bail in round one.
	// Their partial prefix digests equal each other and must not form a group.
	writeFile(t, dir, "e/willow.dat", "prefix00aaaaaaaa")
	writeFile(t, dir, "f/willow.dat", "prefix00bbbbbbbb")

	snap := runDedup(t, dir, DedupOptions{
		ReadWorkers: fixedWorkers(1),
		ChunkBytes:  8,
	})

	if snap.Phase != DedupDone {
		t.Fatalf("phase = %v (err %q), want DedupDone", snap.Phase, snap.Err)
	}
	if snap.HashedBytes != snap.HashBytesTotal {
		t.Fatalf("done HashedBytes = %d, want HashBytesTotal %d", snap.HashedBytes, snap.HashBytesTotal)
	}
	if snap.Hashed != snap.HashTotal {
		t.Fatalf("done Hashed = %d, want HashTotal %d", snap.Hashed, snap.HashTotal)
	}
	if len(snap.Groups) != 1 {
		t.Fatalf("groups = %d (%v), want exactly the copper.dat pair", len(snap.Groups), snap.Groups)
	}
	g := snap.Groups[0]
	if len(g.Files) != 2 || g.Files[0].Rel != "a/copper.dat" || g.Files[1].Rel != "b/copper.dat" {
		t.Fatalf("group files = %v, want [a/copper.dat b/copper.dat]", g.Files)
	}
	if want := sha256.Sum256([]byte("prefix00middle00suffix00")); g.Hash != want {
		t.Fatalf("group hash = %x, want full-file sha256 %x", g.Hash, want)
	}
}

func TestDedupConfirmGate(t *testing.T) {
	dir := t.TempDir()
	// Three size-10 candidates (30 bytes total); threshold 1 byte forces the confirmation gate.
	writeFile(t, dir, "a/dup1.txt", "duplicate!")
	writeFile(t, dir, "b/dup2.txt", "duplicate!")
	writeFile(t, dir, "collide.txt", "0123456789")

	sess, phases := startDedup(t, dir, 1)
	defer sess.Close()

	snap := <-phases
	if snap.Phase != DedupAwaitConfirm {
		t.Fatalf("phase = %v, want DedupAwaitConfirm", snap.Phase)
	}
	if snap.HashTotal != 3 {
		t.Fatalf("hashTotal = %d, want 3", snap.HashTotal)
	}
	if snap.HashBytesTotal != 30 {
		t.Fatalf("hashBytesTotal = %d, want 30", snap.HashBytesTotal)
	}

	sess.Confirm()
	got := <-phases
	if got.Phase != DedupDone {
		t.Fatalf("phase after confirm = %v, want DedupDone", got.Phase)
	}
	if len(got.Groups) != 1 {
		t.Fatalf("groups after confirm = %d, want 1", len(got.Groups))
	}
}

func TestDedupConfirmGateSkippedUnderByteThreshold(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a/dup1.txt", "duplicate!")
	writeFile(t, dir, "b/dup2.txt", "duplicate!")

	sess, phases := startDedup(t, dir, 30)
	defer sess.Close()

	snap := <-phases
	if snap.Phase != DedupDone {
		t.Fatalf("phase = %v, want DedupDone (20 bytes <= 30 byte threshold)", snap.Phase)
	}
}

func TestDedupSkipsSymlinks(t *testing.T) {
	rootDir := t.TempDir()
	scan := filepath.Join(rootDir, "scan")
	hidden := filepath.Join(rootDir, "hidden", "other")
	if err := os.MkdirAll(scan, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(hidden, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, scan, "real1.txt", "duplicate!")
	writeFile(t, scan, "real2.txt", "duplicate!")
	writeFile(t, hidden, "hidden-dup.txt", "duplicate!")
	if err := os.Symlink("real1.txt", filepath.Join(scan, "link1")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real2.txt", filepath.Join(scan, "link2")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "hidden", "other"), filepath.Join(scan, "other-link")); err != nil {
		t.Fatal(err)
	}

	sess, phases := startDedup(t, scan, 0)
	defer sess.Close()
	snap := <-phases

	if snap.Phase != DedupDone {
		t.Fatalf("phase = %v, want DedupDone", snap.Phase)
	}
	if snap.Walked != 2 {
		t.Fatalf("walked = %d, want 2 regular files (symlinks ignored)", snap.Walked)
	}
	if len(snap.Groups) != 1 {
		t.Fatalf("groups = %d, want 1", len(snap.Groups))
	}
	g := snap.Groups[0]
	if len(g.Files) != 2 {
		t.Fatalf("group files = %d, want 2", len(g.Files))
	}
	for _, f := range g.Files {
		if f.Rel != "real1.txt" && f.Rel != "real2.txt" {
			t.Fatalf("unexpected duplicate member %q", f.Rel)
		}
	}
}

func TestDedupTrimDisplayRootRel(t *testing.T) {
	group := func(rels ...string) []DedupGroup {
		g := DedupGroup{Size: 10}
		for _, rel := range rels {
			g.Files = append(g.Files, DedupFile{Rel: rel})
		}
		return []DedupGroup{g}
	}

	tests := []struct {
		name string
		grps []DedupGroup
		want string
	}{
		{
			name: "single chain to leaf dir",
			grps: group("alpha/bravo/charlie/copper.txt", "alpha/bravo/charlie/willow.txt"),
			want: "alpha/bravo/charlie",
		},
		{
			name: "nested only under chain",
			grps: group("alpha/bravo/charlie/delta/copper.txt", "alpha/bravo/charlie/delta/willow.txt"),
			want: "alpha/bravo/charlie/delta",
		},
		{
			name: "file at intermediate stops trim there",
			grps: group("alpha/copper.txt", "alpha/bravo/charlie/willow.txt"),
			want: "alpha",
		},
		{
			name: "file at scan root blocks trim",
			grps: group("copper.txt", "alpha/bravo/charlie/willow.txt"),
			want: "",
		},
		{
			name: "single child then sibling branches trims to parent",
			grps: group("alpha/bravo/copper.txt", "alpha/delta/willow.txt"),
			want: "alpha",
		},
		{
			name: "scan root single child then branches",
			grps: group("test-cases/diff-a/copper.txt", "test-cases/diff-b/willow.txt"),
			want: "test-cases",
		},
		{
			name: "flat scan root duplicates",
			grps: group("copper.txt", "willow.txt"),
			want: "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := dedupTrimDisplayRootRel(tc.grps); got != tc.want {
				t.Fatalf("dedupTrimDisplayRootRel() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDedupWithTrimmedDisplayRoot(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "alpha/bravo/charlie/copper.txt", "duplicate!")
	writeFile(t, dir, "alpha/bravo/charlie/willow.txt", "duplicate!")

	sess, phases := startDedup(t, dir, 0)
	defer sess.Close()
	snap := <-phases
	if snap.Phase != DedupDone {
		t.Fatalf("phase = %v, want DedupDone", snap.Phase)
	}

	trimmed := snap.WithTrimmedDisplayRoot()
	if !trimmed.DisplayRootTrimmed() {
		t.Fatal("DisplayRootTrimmed = false, want true")
	}
	wantRoot := filepath.Join(dir, "alpha", "bravo", "charlie")
	if got := trimmed.EffectiveDisplayRoot().String(); got != wantRoot {
		t.Fatalf("EffectiveDisplayRoot = %q, want %q", got, wantRoot)
	}
	if trimmed.Root.String() != snap.Root.String() {
		t.Fatalf("scan Root changed: %q -> %q", snap.Root, trimmed.Root)
	}
	for _, f := range trimmed.Groups[0].Files {
		if strings.Contains(f.Rel, "alpha/") {
			t.Fatalf("trimmed rel still contains chain prefix: %q", f.Rel)
		}
	}
}

// scanDedupCached runs a scan with the hash cache enabled and returns the Done snapshot.
func scanDedupCached(t *testing.T, dir, cacheFile string) DedupSnapshot {
	t.Helper()
	return runDedup(t, dir, DedupOptions{ReadWorkers: fixedWorkers(2), CacheFile: cacheFile})
}

// fixedWorkers pins the adaptive read limit so tests run at a known concurrency.
func fixedWorkers(n int) fswalk.Params {
	return fswalk.Params{InitialWorkers: n, MaxWorkers: n}
}

// runDedup scans dir with opts (OnUpdate is replaced) and returns the Done or
// Error snapshot.
func runDedup(t *testing.T, dir string, opts DedupOptions) DedupSnapshot {
	t.Helper()
	root, err := pathloc.File(dir)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan DedupSnapshot, 8)
	opts.OnUpdate = func(s DedupSnapshot) {
		if s.Phase == DedupDone || s.Phase == DedupError {
			done <- s
		}
	}
	sess := StartDedup(context.Background(), root, opts)
	defer sess.Close()
	select {
	case s := <-done:
		return s
	case <-time.After(10 * time.Second):
		t.Fatal("dedup scan timed out")
		return DedupSnapshot{}
	}
}

func TestDedupHashCacheSkipsUnchangedFiles(t *testing.T) {
	dir := t.TempDir()
	cache := filepath.Join(t.TempDir(), "hashes.gob")
	writeFile(t, dir, "maple.txt", "aaaa")
	writeFile(t, dir, "cedar.txt", "aaaa")
	if snap := scanDedupCached(t, dir, cache); len(snap.Groups) != 1 {
		t.Fatalf("first scan groups = %d, want 1", len(snap.Groups))
	}

	// Same size, same mtime, different bytes: only a cache hit still groups it.
	target := filepath.Join(dir, "cedar.txt")
	fi, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "cedar.txt", "bbbb")
	if err := os.Chtimes(target, fi.ModTime(), fi.ModTime()); err != nil {
		t.Fatal(err)
	}
	snap := scanDedupCached(t, dir, cache)
	if len(snap.Groups) != 1 {
		t.Fatalf("cached scan groups = %d, want 1 (cache not used)", len(snap.Groups))
	}
	if snap.HashBytesTotal != 0 {
		t.Fatalf("HashBytesTotal = %d, want 0 for a fully cached scan", snap.HashBytesTotal)
	}

	// A bumped mtime invalidates the entry, so the changed content drops out.
	future := fi.ModTime().Add(time.Hour)
	if err := os.Chtimes(target, future, future); err != nil {
		t.Fatal(err)
	}
	if snap := scanDedupCached(t, dir, cache); len(snap.Groups) != 0 {
		t.Fatalf("scan after mtime bump groups = %d, want 0", len(snap.Groups))
	}
}

func TestDedupHashCacheMixedGroup(t *testing.T) {
	dir := t.TempDir()
	cache := filepath.Join(t.TempDir(), "hashes.gob")
	writeFile(t, dir, "maple.txt", "aaaa")
	writeFile(t, dir, "cedar.txt", "aaaa")
	scanDedupCached(t, dir, cache)

	writeFile(t, dir, "birch.txt", "aaaa") // uncached identical copy
	writeFile(t, dir, "elm.txt", "zzzz")   // uncached, same size, different content
	snap := scanDedupCached(t, dir, cache)
	if len(snap.Groups) != 1 || len(snap.Groups[0].Files) != 3 {
		t.Fatalf("groups = %+v, want one group of 3", snap.Groups)
	}
	for _, f := range snap.Groups[0].Files {
		if f.Rel == "elm.txt" {
			t.Fatal("elm.txt has different content and must be excluded")
		}
	}
}

func TestDedupHashCachePersistsAfterCancel(t *testing.T) {
	dir := t.TempDir()
	cache := filepath.Join(t.TempDir(), "hashes.gob")
	writeFile(t, dir, "maple.txt", "aaaa")
	writeFile(t, dir, "cedar.txt", "aaaa")
	writeFile(t, dir, "birch.txt", "bbbbbbbb")
	writeFile(t, dir, "elm.txt", "bbbbbbbb")
	root, err := pathloc.File(dir)
	if err != nil {
		t.Fatal(err)
	}
	old := progressInterval
	progressInterval = 0 // publish every resolve so the trigger below is deterministic
	t.Cleanup(func() { progressInterval = old })
	// One worker; cancel once the first file resolves. A group's duplicates all
	// reach EOF before the cancel check, so at least one whole group is saved.
	var once sync.Once
	resolved := make(chan struct{})
	sess := StartDedup(context.Background(), root, DedupOptions{
		ReadWorkers: fixedWorkers(1),
		CacheFile:   cache,
		OnUpdate: func(s DedupSnapshot) {
			if s.Phase == DedupHashing && s.Hashed >= 1 {
				once.Do(func() { close(resolved) })
			}
		},
	})
	select {
	case <-resolved:
	case <-time.After(10 * time.Second):
		t.Fatal("hashing never started")
	}
	sess.Close()
	if got := len(loadHashCache(cache)); got < 2 {
		t.Fatalf("cache entries = %d, want at least 2", got)
	}
}

func scanDirGroups(t *testing.T, dir string) DedupSnapshot {
	t.Helper()
	sess, phases := startDedup(t, dir, 0)
	defer sess.Close()
	snap := <-phases
	if snap.Phase != DedupDone {
		t.Fatalf("phase = %v, want DedupDone", snap.Phase)
	}
	return snap
}

func dirGroupRels(snap DedupSnapshot, kind DedupDirKind) [][]string {
	var out [][]string
	for _, g := range snap.DirGroups {
		if g.Kind == kind {
			out = append(out, g.Rels)
		}
	}
	return out
}

func TestDedupDirGroupsExactMaximal(t *testing.T) {
	dir := t.TempDir()
	for _, base := range []string{"maple", "walnut"} {
		writeFile(t, dir, base+"/lantern.txt", "first body")
		writeFile(t, dir, base+"/inner/anchor.txt", "second body!")
	}
	snap := scanDirGroups(t, dir)
	exact := dirGroupRels(snap, DirExact)
	if len(exact) != 1 || strings.Join(exact[0], ",") != "maple,walnut" {
		t.Fatalf("exact groups = %v, want only maple,walnut (nested inner not separate)", exact)
	}
	if got := dirGroupRels(snap, DirContent); len(got) != 0 {
		t.Fatalf("content groups = %v, want none (exact suppresses)", got)
	}
	if snap.DirGroups[0].Hidden[0] || snap.DirGroups[0].Hidden[1] {
		t.Fatal("unexpected hidden flag")
	}
}

func TestDedupDirGroupsDifferingOrUniqueFile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "maple/lantern.txt", "first body")
	writeFile(t, dir, "walnut/lantern.txt", "first bodz")
	writeFile(t, dir, "birch/lantern.txt", "first body")
	writeFile(t, dir, "birch/unique.txt", "only here, unique size")
	snap := scanDirGroups(t, dir)
	if len(snap.DirGroups) != 0 {
		t.Fatalf("DirGroups = %+v, want none", snap.DirGroups)
	}
}

func TestDedupDirGroupsContentTier(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "maple/lantern.txt", "first body")
	writeFile(t, dir, "maple/anchor.txt", "second body!")
	writeFile(t, dir, "walnut/lantern.txt", "first body")
	writeFile(t, dir, "walnut/ribbon.txt", "second body!") // renamed
	snap := scanDirGroups(t, dir)
	if got := dirGroupRels(snap, DirExact); len(got) != 0 {
		t.Fatalf("exact groups = %v, want none", got)
	}
	if got := dirGroupRels(snap, DirContent); len(got) != 1 || strings.Join(got[0], ",") != "maple,walnut" {
		t.Fatalf("content groups = %v, want maple,walnut", got)
	}

	dir = t.TempDir()
	writeFile(t, dir, "maple/lantern.txt", "first body")
	writeFile(t, dir, "maple/deep/anchor.txt", "second body!")
	writeFile(t, dir, "walnut/lantern.txt", "first body")
	writeFile(t, dir, "walnut/anchor.txt", "second body!") // different layout
	snap = scanDirGroups(t, dir)
	if got := dirGroupRels(snap, DirContent); len(got) != 1 || strings.Join(got[0], ",") != "maple,walnut" {
		t.Fatalf("layout content groups = %v, want maple,walnut", got)
	}
}

func TestDedupDirGroupsHiddenItems(t *testing.T) {
	dir := t.TempDir()
	for _, base := range []string{"maple", "walnut"} {
		writeFile(t, dir, base+"/lantern.txt", "first body")
	}
	writeFile(t, dir, "walnut/.secret", "dotfile")
	snap := scanDirGroups(t, dir)
	if len(snap.DirGroups) != 1 {
		t.Fatalf("DirGroups = %+v, want one", snap.DirGroups)
	}
	g := snap.DirGroups[0]
	if g.Rels[0] != "maple" || g.Hidden[0] || !g.Hidden[1] {
		t.Fatalf("rels %v hidden %v, want hidden only on walnut", g.Rels, g.Hidden)
	}

	dir = t.TempDir()
	for _, base := range []string{"maple", "walnut"} {
		writeFile(t, dir, base+"/lantern.txt", "first body")
	}
	if err := os.MkdirAll(filepath.Join(dir, "maple", "hollow"), 0o755); err != nil {
		t.Fatal(err)
	}
	g = scanDirGroups(t, dir).DirGroups[0]
	if !g.Hidden[0] || g.Hidden[1] {
		t.Fatalf("hidden %v, want empty subdir flagged on maple only", g.Hidden)
	}
}

func TestDedupDirGroupsWithoutPathsAndTrim(t *testing.T) {
	dir := t.TempDir()
	for _, base := range []string{"maple", "walnut", "birch"} {
		writeFile(t, dir, "outer/"+base+"/lantern.txt", "first body")
	}
	snap := scanDirGroups(t, dir)
	if len(snap.DirGroups) != 1 || len(snap.DirGroups[0].Rels) != 3 {
		t.Fatalf("DirGroups = %+v, want one 3-member group", snap.DirGroups)
	}
	less := snap.WithoutPaths(map[string]bool{filepath.Join(dir, "outer/birch/lantern.txt"): true})
	if len(less.DirGroups) != 1 || len(less.DirGroups[0].Rels) != 2 || len(less.DirGroups[0].Hidden) != 2 {
		t.Fatalf("after removal DirGroups = %+v, want 2 members", less.DirGroups)
	}
	if len(snap.WithoutPaths(map[string]bool{
		filepath.Join(dir, "outer/birch/lantern.txt"): true,
		filepath.Join(dir, "outer/maple/lantern.txt"): true,
	}).DirGroups) != 0 {
		t.Fatal("group with <2 members must be dropped")
	}
	trimmed := snap.WithTrimmedDisplayRoot()
	if got := trimmed.DirGroups[0].Rels[0]; got != "birch" {
		t.Fatalf("trimmed rel = %q, want birch", got)
	}
	if snap.DirGroups[0].Rels[0] != "outer/birch" {
		t.Fatal("trim mutated the original snapshot")
	}
}

func TestDedupGrowingChunksAcrossRounds(t *testing.T) {
	dir := t.TempDir()
	// First chunk 4, cap 16: rounds read [0,4) [4,12) [12,28) [28,44) [44,48).
	// Each odd file diverges inside a different round, the pair reaches EOF.
	base := "lanternharborquietmeadowsilverorchardpebblefoxes"
	diverge := func(at int) string { return base[:at] + "#" + base[at+1:] }
	writeFile(t, dir, "a/meadow.bin", base)
	writeFile(t, dir, "b/meadow.bin", base)
	writeFile(t, dir, "c/first.bin", diverge(1))
	writeFile(t, dir, "d/second.bin", diverge(9))
	writeFile(t, dir, "e/third.bin", diverge(20))
	writeFile(t, dir, "f/last.bin", diverge(46))

	// MaxOpenFiles 0 keeps every candidate open across rounds; 1 keeps one and
	// reopens (seeking to the round's offset) the rest.
	for _, maxOpen := range []int{0, 1} {
		t.Run(fmt.Sprintf("max_open_%d", maxOpen), func(t *testing.T) {
			var opens atomic.Int32
			dedupOpen = func(ctx context.Context, loc pathloc.Path, offset int64) (io.ReadSeekCloser, error) {
				opens.Add(1)
				return openAt(ctx, loc, offset)
			}
			t.Cleanup(func() { dedupOpen = openAt })
			fdsBefore := openFDs(t)
			snap := runDedup(t, dir, DedupOptions{
				ReadWorkers:     fixedWorkers(3),
				ChunkBytes:      16,
				FirstChunkBytes: 4,
				MaxOpenFiles:    maxOpen,
			})

			if snap.Phase != DedupDone {
				t.Fatalf("phase = %v (err %q), want DedupDone", snap.Phase, snap.Err)
			}
			if len(snap.Groups) != 1 || len(snap.Groups[0].Files) != 2 {
				t.Fatalf("groups = %v, want only the meadow.bin pair", snap.Groups)
			}
			if want := sha256.Sum256([]byte(base)); snap.Groups[0].Hash != want {
				t.Fatalf("group hash = %x, want full-file sha256 %x", snap.Groups[0].Hash, want)
			}
			if snap.HashedBytes != snap.HashBytesTotal {
				t.Fatalf("done HashedBytes = %d, want HashBytesTotal %d", snap.HashedBytes, snap.HashBytesTotal)
			}
			// Six candidates: kept readers open each file once; with one slot the
			// rest reopen every round they survive.
			if got := opens.Load(); maxOpen == 0 && got != 6 {
				t.Fatalf("opens = %d, want 6 (one per candidate)", got)
			} else if maxOpen == 1 && got <= 6 {
				t.Fatalf("opens = %d, want > 6 when only one reader may stay open", got)
			}
			if after := openFDs(t); fdsBefore >= 0 && after != fdsBefore {
				t.Fatalf("open fds = %d after scan, want %d (readers leaked)", after, fdsBefore)
			}
		})
	}
}

// openFDs counts this process's open file descriptors, or -1 where
// /proc/self/fd is unavailable.
func openFDs(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return -1
	}
	return len(entries)
}

func TestDedupParallelReadsGroupManyClasses(t *testing.T) {
	dir := t.TempDir()
	// 12 size classes x 5 files: three copies plus two distinct files each, so
	// reads inside a round and across groups run concurrently.
	for class := range 12 {
		body := strings.Repeat(fmt.Sprintf("%02d", class), 20+class)
		for copyN := range 3 {
			writeFile(t, dir, fmt.Sprintf("copies/%02d/river%d.txt", class, copyN), body)
		}
		writeFile(t, dir, fmt.Sprintf("odd/%02d/stone.txt", class), "X"+body[1:])
		writeFile(t, dir, fmt.Sprintf("odd/%02d/cloud.txt", class), body[:len(body)-1]+"Y")
	}
	snap := runDedup(t, dir, DedupOptions{
		ReadWorkers:     fixedWorkers(4),
		ChunkBytes:      8,
		FirstChunkBytes: 2,
	})

	if snap.Phase != DedupDone {
		t.Fatalf("phase = %v (err %q), want DedupDone", snap.Phase, snap.Err)
	}
	if len(snap.Groups) != 12 {
		t.Fatalf("groups = %d, want 12", len(snap.Groups))
	}
	for _, g := range snap.Groups {
		if len(g.Files) != 3 {
			t.Fatalf("group %v has %d files, want the 3 river copies", g.Files, len(g.Files))
		}
		for _, f := range g.Files {
			if !strings.HasPrefix(f.Rel, "copies/") {
				t.Fatalf("unexpected group member %q", f.Rel)
			}
		}
	}
}

func TestDedupIndexedGroupsAndNoOpens(t *testing.T) {
	opens, checks := 0, 0
	dedupOpen = func(ctx context.Context, loc pathloc.Path, offset int64) (io.ReadSeekCloser, error) {
		opens++
		return nil, io.ErrUnexpectedEOF
	}
	t.Cleanup(func() { dedupOpen = openAt })

	root := pathloc.MustParse("fileindex:///orchard")
	same, other := [32]byte{1}, [32]byte{2}
	rels := map[string][32]byte{"pear/a.txt": same, "plum/b.txt": same, "fig/c.txt": same, "fig/d.txt": other, "nohash.txt": {}}
	var files []FileRecord
	for rel := range rels {
		abs, err := pathloc.FileIndex("/orchard/" + rel)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, FileRecord{Abs: abs, Rel: rel, Size: 5})
	}
	delete(rels, "nohash.txt")
	run := func() DedupSnapshot {
		done := make(chan DedupSnapshot, 4)
		sess := StartDedup(context.Background(), root, DedupOptions{
			Indexed: func(_ context.Context, progress func(done, total int)) ([]FileRecord, map[string][32]byte, int, error) {
				for i := range 1000 {
					progress(i, 1000)
				}
				return files, rels, 2, nil
			},
			OnUpdate: func(s DedupSnapshot) {
				if s.Phase == DedupQuerying && s.CheckTotal == 1000 {
					checks++
				}
				if s.Phase == DedupDone || s.Phase == DedupError {
					done <- s
				}
			},
		})
		defer sess.Close()
		return <-done
	}
	snap := run()
	if snap.Phase != DedupDone || len(snap.Groups) != 1 || len(snap.Groups[0].Files) != 3 || snap.LeftOut != 2 {
		t.Fatalf("snapshot = %+v, want one group of three and two left out", snap)
	}
	if checks != 100 {
		t.Fatalf("progress snapshots = %d, want one per percent", checks)
	}
	if opens != 0 {
		t.Fatalf("opens = %d, want 0", opens)
	}
}

// Potential keys group files whatever their hashes, flag the group, and never count as directory
// duplicates.
func TestRunIndexedPotentialGroup(t *testing.T) {
	root, err := pathloc.FileIndex("/orchard")
	if err != nil {
		t.Fatal(err)
	}
	record := func(rel string, key byte) FileRecord {
		abs, err := pathloc.FileIndex("/orchard/" + rel)
		if err != nil {
			t.Fatal(err)
		}
		return FileRecord{Abs: abs, Rel: rel, Size: 9000, Potential: [32]byte{key}}
	}
	files := []FileRecord{record("pear/full.bin", 7), record("plum/fast.bin", 7), record("quince/a.bin", 0), record("rowan/a.bin", 0)}
	hashes := map[string][32]byte{"pear/full.bin": {1}, "quince/a.bin": {2}, "rowan/a.bin": {2}}
	done := make(chan DedupSnapshot, 4)
	sess := StartDedup(context.Background(), root, DedupOptions{
		Indexed: func(context.Context, func(done, total int)) ([]FileRecord, map[string][32]byte, int, error) {
			return files, hashes, 0, nil
		},
		OnUpdate: func(s DedupSnapshot) {
			if s.Phase == DedupDone || s.Phase == DedupError {
				done <- s
			}
		},
	})
	defer sess.Close()
	snap := <-done
	if len(snap.Groups) != 2 {
		t.Fatalf("groups = %+v, want two", snap.Groups)
	}
	for _, g := range snap.Groups {
		if want := g.Files[0].Rel == "pear/full.bin"; g.Potential != want {
			t.Fatalf("group %+v: Potential = %v, want %v", g.Files, g.Potential, want)
		}
	}
	for _, dg := range snap.DirGroups {
		for _, m := range dg.Rels {
			if m == "plum" || m == "pear" {
				t.Fatalf("potential match made a directory duplicate: %+v", dg)
			}
		}
	}
}

// IndexedPartial lists only some files, so two folders whose listed files match are not called
// duplicate folders (the unlisted files could differ).
func TestRunIndexedPartialHasNoDirGroups(t *testing.T) {
	root := pathloc.MustParse("fileindex:///")
	same := [32]byte{3}
	hashes := map[string][32]byte{"orchard/pear/a.txt": same, "orchard/plum/a.txt": same}
	var files []FileRecord
	for rel := range hashes {
		abs, err := pathloc.FileIndex("/" + rel)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, FileRecord{Abs: abs, Rel: rel, Size: 5})
	}
	run := func(partial bool) DedupSnapshot {
		done := make(chan DedupSnapshot, 4)
		sess := StartDedup(context.Background(), root, DedupOptions{
			Indexed: func(context.Context, func(done, total int)) ([]FileRecord, map[string][32]byte, int, error) {
				return files, hashes, 0, nil
			},
			IndexedPartial: partial,
			OnUpdate: func(s DedupSnapshot) {
				if s.Phase == DedupDone || s.Phase == DedupError {
					done <- s
				}
			},
		})
		defer sess.Close()
		return <-done
	}
	if snap := run(false); len(snap.DirGroups) == 0 {
		t.Fatalf("complete listing: DirGroups empty, want the pear/plum pair (test would prove nothing)")
	}
	snap := run(true)
	if len(snap.Groups) != 1 || len(snap.DirGroups) != 0 {
		t.Fatalf("partial listing: groups = %d, dir groups = %+v, want one file group and no dir groups", len(snap.Groups), snap.DirGroups)
	}
}
