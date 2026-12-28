package videothumbs

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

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
func (r *fakeReporter) StartItem(string)             {}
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

// TestScanKeepsWalkOrder: videos are read in parallel, but the job goes through them in walk order.
func TestScanKeepsWalkOrder(t *testing.T) {
	root := t.TempDir()
	var want []string
	for i := range 200 {
		path := filepath.Join(root, fmt.Sprintf("lantern-%03d.mkv", i))
		write(t, path, strings.Repeat("x", i+1))
		want = append(want, path)
	}
	store := prefetch.NewVideoStore(prefetch.Config{Workers: 8, DiskDir: t.TempDir(), VideoMaxEdgePx: 128})
	var got []string
	for _, v := range finished(t, store, Options{Notify: func() {}}, root).videos {
		got = append(got, v.path)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("videos = %v", got)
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

	// A moved clip keeps its grid, also with another mtime.
	moved := filepath.Join(root, "meadow", "willow.mp4")
	if err := os.Mkdir(filepath.Dir(moved), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(clip, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(moved, time.Unix(1, 0), time.Unix(1, 0)); err != nil {
		t.Fatal(err)
	}
	if c := finished(t, store, Options{}, filepath.Dir(moved)).Counts(); c.Cached != 1 {
		t.Fatalf("after moving the clip: %+v, want it cached", c)
	}

	// Copies of a video share one grid.
	body, err := os.ReadFile(moved)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "meadow", "copy.mp4"), string(body))
	cache := t.TempDir()
	store = prefetch.NewVideoStore(prefetch.Config{Workers: 2, DiskDir: cache, VideoMaxEdgePx: 128})
	r = fakeReporter{}
	scan := finished(t, store, Options{}, filepath.Dir(moved))
	if c := scan.Counts(); c.Missing() != 2 || c.NewBytes != fallbackGridBytes {
		t.Fatalf("copies: %+v, want 2 missing and the size of 1 grid", c)
	}
	if err := scan.Task("Video thumbnails").Run(t.Context(), &r); err != nil {
		t.Fatal(err)
	}
	if r.items["copy.mp4"] != ops.ItemDone || r.items["willow.mp4"] != ops.ItemSkipped || r.last.DoneFiles != 2 {
		t.Fatalf("copies: items = %v, progress = %+v", r.items, r.last)
	}
	if grids, _ := filepath.Glob(filepath.Join(cache, "*.jpg")); len(grids) != 1 {
		t.Fatalf("copies made %d grids, want 1", len(grids))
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
	write(t, filepath.Join(root, "willow.mkv"), "y")
	store := prefetch.NewVideoStore(prefetch.Config{DiskDir: cache, VideoDiskMaxMB: 1})
	s := finished(t, store, Options{}, root)
	// Cache a grid of the full cap for the first video under the name the store uses for it.
	name := s.videos[0].grid
	write(t, filepath.Join(cache, name), strings.Repeat("x", 1<<20))

	err := s.Task("Video thumbnails").Run(t.Context(), &fakeReporter{})
	if err == nil || !strings.Contains(err.Error(), "cache is full") {
		t.Fatalf("err = %v, want cache is full", err)
	}
	if !store.Has(name) {
		t.Fatal("the cached grid was evicted")
	}
}

type progressReporter struct {
	fakeReporter
	progress chan jobs.TaskProgress
}

func (r *progressReporter) Progress(p jobs.TaskProgress) { r.progress <- p }

func TestTaskReportsAnUnfinishedScan(t *testing.T) {
	cache := t.TempDir()
	write(t, filepath.Join(cache, "grid.jpg"), "x")
	s := &Scan{
		store:  prefetch.NewVideoStore(prefetch.Config{DiskDir: cache, VideoDiskMaxMB: 1}),
		cancel: func() {},
		done:   make(chan struct{}),
		counts: Counts{Videos: 1},
		videos: []video{{path: "/harbor/lantern.mkv", grid: "grid.jpg"}},
		dir:    "/harbor",
	}
	task := s.Task("Video thumbnails")
	r := &progressReporter{progress: make(chan jobs.TaskProgress)}
	errc := make(chan error, 1)
	go func() {
		errc <- task.Run(t.Context(), r)
		close(r.progress)
	}()
	for range 2 { // at once, then again while the scan goes on
		if p := <-r.progress; p != (jobs.TaskProgress{DoneFiles: 1, CurrentPath: "/harbor"}) {
			t.Fatalf("while scanning: %+v", p)
		}
	}
	close(s.done)
	var last jobs.TaskProgress
	for p := range r.progress {
		last = p
	}
	if err := <-errc; err != nil {
		t.Fatal(err)
	}
	if last != (jobs.TaskProgress{Step: 1, DoneFiles: 1, TotalFiles: 1}) {
		t.Fatalf("after the scan: %+v", last)
	}
}
