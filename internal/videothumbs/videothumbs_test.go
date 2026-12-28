package videothumbs

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/preview/prefetch"
)

type fakeReporter struct {
	last  jobs.TaskProgress
	warns []string
	items map[string]ops.ItemResult // by base name
}

func (r *fakeReporter) Progress(p jobs.TaskProgress) { r.last = p }
func (r *fakeReporter) Warn(msg string)              { r.warns = append(r.warns, msg) }
func (r *fakeReporter) RecordItem(path string, res ops.ItemResult, _ string) {
	if r.items == nil {
		r.items = map[string]ops.ItemResult{}
	}
	r.items[filepath.Base(path)] = res
}
func (r *fakeReporter) FinishSource(int)       {}
func (r *fakeReporter) Journal([]ops.UndoStep) {}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func finished(t *testing.T, store *prefetch.VideoStore, opts Options, roots ...string) *Scan {
	t.Helper()
	s := StartScan(t.Context(), store, roots, opts)
	<-s.done
	return s
}

func TestScanFindsVideosRecursively(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "lantern.mkv"), "x")
	write(t, filepath.Join(root, "harbor", "deep", "willow.MP4"), "x")
	write(t, filepath.Join(root, "harbor", "notes.txt"), "x")
	write(t, filepath.Join(root, "harbor", "module.ts"), "export const a = 1\n")
	write(t, filepath.Join(root, "harbor", "stream.ts"), "G@\x00\x10")
	write(t, filepath.Join(root, "harbor", "empty.mkv"), "")
	write(t, filepath.Join(root, ".cinder", "hidden.mkv"), "x")
	store := prefetch.NewVideoStore(prefetch.Config{DiskDir: t.TempDir(), VideoMaxEdgePx: 128})

	if c := finished(t, store, Options{}, root).Counts(); !c.Done || c.Videos != 3 || c.Cached != 0 || c.NewBytes == 0 {
		t.Fatalf("counts = %+v, want 3 videos, none cached", c)
	}
	if c := finished(t, store, Options{ShowHidden: true}, root).Counts(); c.Videos != 4 {
		t.Fatalf("with hidden: %d videos, want 4", c.Videos)
	}
	// Overlapping roots, a file root and a symlinked directory root.
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(filepath.Join(root, "harbor"), link); err != nil {
		t.Skip(err)
	}
	if c := finished(t, store, Options{}, root, filepath.Join(root, "lantern.mkv")).Counts(); c.Videos != 3 {
		t.Fatalf("overlapping roots: %d videos, want 3", c.Videos)
	}
	if c := finished(t, store, Options{}, link).Counts(); c.Videos != 2 {
		t.Fatalf("symlink root: %d videos, want 2", c.Videos)
	}
}

func TestTaskGeneratesMissingGrids(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " not on PATH")
		}
	}
	root := t.TempDir()
	clip := filepath.Join(root, "harbor", "lantern.mp4")
	write(t, clip, "")
	cmd := exec.Command("ffmpeg", "-f", "lavfi", "-i", "testsrc=duration=2:size=160x120:rate=10", "-y", clip)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v\n%s", err, out)
	}
	write(t, filepath.Join(root, "broken.mkv"), "not a video")
	store := prefetch.NewVideoStore(prefetch.Config{Workers: 2, DiskDir: t.TempDir(), VideoMaxEdgePx: 128})

	var r fakeReporter
	if err := finished(t, store, Options{}, root).Task("Video thumbnails").Run(t.Context(), &r); err != nil {
		t.Fatal(err)
	}
	if r.last.DoneFiles != 2 || r.last.TotalFiles != 2 {
		t.Fatalf("progress = %+v, want 2 of 2", r.last)
	}
	if len(r.items) != 2 || r.items["lantern.mp4"] != ops.ItemDone || r.items["broken.mkv"] != ops.ItemFailed {
		t.Fatalf("items = %v, want lantern.mp4 done and broken.mkv failed", r.items)
	}
	if c := finished(t, store, Options{}, root).Counts(); c.Cached != 1 || c.Missing() != 1 {
		t.Fatalf("after the job: %+v, want 1 cached", c)
	}

	if len(r.warns) != 1 || !strings.HasPrefix(r.warns[0], "broken.mkv: ") || !strings.Contains(r.warns[0], "Invalid data") {
		t.Fatalf("warnings = %q, want ffprobe's output for broken.mkv", r.warns)
	}
	// A rerun reports the cached grid as skipped.
	r = fakeReporter{}
	_ = finished(t, store, Options{}, root).Task("Video thumbnails").Run(t.Context(), &r)
	if r.items["lantern.mp4"] != ops.ItemSkipped {
		t.Fatalf("rerun items = %v, want lantern.mp4 skipped", r.items)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := finished(t, store, Options{}, root).Task("Video thumbnails").Run(ctx, &r); err == nil {
		t.Fatal("canceled task returned nil")
	}
}

func TestTaskStopsWhenItsGridsFillTheCache(t *testing.T) {
	root, cache := t.TempDir(), t.TempDir()
	write(t, filepath.Join(root, "lantern.mkv"), "x")
	write(t, filepath.Join(root, "willow.mkv"), "x")
	store := prefetch.NewVideoStore(prefetch.Config{DiskDir: cache, VideoDiskMaxMB: 1})
	s := finished(t, store, Options{}, root)
	// Cache a grid of the full cap for the first video under the name the store uses for it.
	name := store.FileName(s.videos[0].path, s.videos[0].mtime, s.videos[0].size)
	write(t, filepath.Join(cache, name), strings.Repeat("x", 1<<20))

	err := s.Task("Video thumbnails").Run(t.Context(), &fakeReporter{})
	if err == nil || !strings.Contains(err.Error(), "cache is full") {
		t.Fatalf("err = %v, want cache is full", err)
	}
	if !store.Has(s.videos[0].path, s.videos[0].mtime, s.videos[0].size) {
		t.Fatal("the cached grid was evicted")
	}
}
