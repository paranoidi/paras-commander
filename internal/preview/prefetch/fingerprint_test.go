package prefetch

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/paranoidi/paras-commander/internal/localfs"
)

func writeFile(t *testing.T, path string, body []byte) fingerprintKey {
	t.Helper()
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
	return statKey(t, path)
}

func statKey(t *testing.T, path string) fingerprintKey {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fingerprintKey{path, fi.ModTime().UnixNano(), fi.Size()}
}

func TestFingerprintFollowsContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lantern.mkv")
	read := func(body []byte) fingerprint {
		t.Helper()
		writeFile(t, path, body)
		fp, err := readFingerprint(path)
		if err != nil {
			t.Fatal(err)
		}
		return fp
	}
	const all = fingerprintSamples * fingerprintSampleSize
	for _, size := range []int{0, 1, all, all + 1, 1 << 20} {
		body := bytes.Repeat([]byte("x"), size)
		fp := read(body)
		if read(body) != fp {
			t.Errorf("size %d: fingerprint is not stable", size)
		}
		if read(append(bytes.Clone(body), 'x')) == fp {
			t.Errorf("size %d: a longer file has the same fingerprint", size)
		}
		if size == 0 {
			continue
		}
		for _, at := range []int{0, size / 2, size - 1} {
			changed := bytes.Clone(body)
			changed[at] = 'y'
			if read(changed) == fp {
				t.Errorf("size %d: a change at %d went unnoticed", size, at)
			}
		}
	}
}

func TestFingerprintCacheEviction(t *testing.T) {
	c := newFingerprintCache(2)
	key := func(name string) fingerprintKey { return fingerprintKey{path: name} }
	has := func(name string) bool { _, ok := c.byKey[key(name)]; return ok }
	c.put(key("a"), fingerprint{1}, true)
	c.put(key("b"), fingerprint{2}, false)
	c.put(key("bulk"), fingerprint{3}, true)
	if !has("a") || !has("b") || has("bulk") {
		t.Fatal("a bulk insert into a full cache must be dropped")
	}
	c.peek(key("a"))
	c.put(key("c"), fingerprint{4}, false)
	if !has("a") || has("b") || !has("c") {
		t.Fatal("want the least recently used entry evicted")
	}
}

func TestFingerprintCacheReadsOnce(t *testing.T) {
	c := newFingerprintCache(2)
	key := writeFile(t, filepath.Join(t.TempDir(), "lantern.mkv"), []byte("x"))
	want, ok := c.resolve(key, false)
	if !ok {
		t.Fatal("resolve failed")
	}
	if err := os.Remove(key.path); err != nil {
		t.Fatal(err)
	}
	if got, ok := c.resolve(key, false); !ok || got != want {
		t.Fatal("the second resolve read the file")
	}
	key.mtime++
	if _, ok := c.resolve(key, false); ok {
		t.Fatal("a changed mtime must read the file again")
	}
}

func TestLoadVideoFindsGridOfMovedVideo(t *testing.T) {
	dir, cache := t.TempDir(), t.TempDir()
	key := writeFile(t, filepath.Join(dir, "lantern.mkv"), []byte("video"))
	calls := 0
	load := func(key fingerprintKey) {
		t.Helper()
		c := NewCache(1<<20, 1<<20, 1<<20, cache)
		b, err := c.LoadVideo(context.Background(), key.path, key.mtime, key.size, 64, 2, 2, nil,
			func(context.Context, func(done, total int)) ([]byte, error) {
				calls++
				return []byte("grid"), nil
			})
		if err != nil || string(b) != "grid" {
			t.Fatalf("LoadVideo = %q, %v", b, err)
		}
	}
	load(key)
	moved := filepath.Join(dir, "willow.mkv")
	if err := os.Rename(key.path, moved); err != nil {
		t.Fatal(err)
	}
	load(statKey(t, moved))
	if calls != 1 {
		t.Fatalf("generated %d times, want 1", calls)
	}
}

// Schedule and IsEntryWarm run on the UI goroutine, so a video whose fingerprint is unknown is
// queued for a worker, which finds its grid on disk.
func TestScheduleLeavesFingerprintToWorker(t *testing.T) {
	key := writeFile(t, filepath.Join(t.TempDir(), "harbor.mkv"), []byte("video"))
	fp, err := readFingerprint(key.path)
	if err != nil {
		t.Fatal(err)
	}
	notified := 0
	e := &Engine{
		cache: NewCache(1<<20, 1<<20, 1<<20, t.TempDir()),
		cfg:   Config{VideoMaxEdgePx: 64, VideoThumbCols: 2, VideoThumbRows: 2},
		ctx:   context.Background(),
	}
	e.cond = sync.NewCond(&e.mu)
	e.cache.SetOnChange(func() { notified++ })
	if err := e.cache.disk.put(videoDiskKey(fp, 64, 2, 2), []byte("grid")); err != nil {
		t.Fatal(err)
	}
	ent := localfs.Entry{Path: key.path, Type: localfs.EntryFile, ModifiedAt: time.Unix(0, key.mtime), Size: key.size}

	e.ScheduleFromListing(Listing{Entries: []localfs.Entry{ent}, Cursor: 0}, Listing{}, 5, 0, 0, nil)
	if e.IsEntryWarm(ent, nil) || len(e.pending) != 1 {
		t.Fatalf("pending = %d, want the video queued as cold", len(e.pending))
	}
	if _, ok := fingerprints.peek(key); ok {
		t.Fatal("the video was read on the caller's goroutine")
	}
	e.runJob(e.pending[0])
	if !e.IsEntryWarm(ent, nil) || notified != 1 {
		t.Fatalf("after the worker: warm = %v, notified %d times, want warm and once", e.IsEntryWarm(ent, nil), notified)
	}
}
