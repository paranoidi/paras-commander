package preview

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	previewrun "github.com/paranoidi/paras-commander/internal/preview"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/previewpanel"
)

// configCountingHost wraps fakeHost to count Config() calls. SchedulePrefetchFromActivePanel
// always calls Config() once via ensurePrefetch and once via prefetchSurfaceActive; a rebuild
// (queue not skipped) reads it a third time for PrefetchWindow. Counting calls per invocation
// distinguishes the short-circuit path (2 calls) from a rebuild (3 calls) without needing to
// peek into the unexported prefetch.Engine queue.
type configCountingHost struct {
	*fakeHost
	configCalls int
}

func (h *configCountingHost) Config() config.Config {
	h.configCalls++
	return h.fakeHost.Config()
}

func TestSchedulePrefetchFromActivePanel_SkipsRebuildWhenUnchanged(t *testing.T) {
	handler, fh := newTestHandler(t, 80, 24)
	ch := &configCountingHost{fakeHost: fh}
	handler.host = ch
	t.Cleanup(handler.stopPrefetch)

	root := t.TempDir()
	handler.model.Primary = panel.State{
		Path: pathloc.MustParse(root),
		Entries: []localfs.Entry{
			{Name: "a.jpg", Path: filepath.Join(root, "a.jpg"), Type: localfs.EntryFile},
			{Name: "b.png", Path: filepath.Join(root, "b.png"), Type: localfs.EntryFile},
		},
		Cursor: 0,
	}
	handler.model.ActivePanel = ui.PrimaryPanel
	handler.model.Inactive.QuickView[ui.PrimaryPanel] = true

	handler.SchedulePrefetchFromActivePanel()
	if ch.configCalls != 3 {
		t.Fatalf("first call (path/cursor changed): Config() called %d times, want 3 (rebuild)", ch.configCalls)
	}

	ch.configCalls = 0
	handler.SchedulePrefetchFromActivePanel()
	if ch.configCalls != 2 {
		t.Fatalf("second call (nothing changed): Config() called %d times, want 2 (short-circuit)", ch.configCalls)
	}

	ch.configCalls = 0
	handler.model.Primary.Cursor = 1
	handler.SchedulePrefetchFromActivePanel()
	if ch.configCalls != 3 {
		t.Fatalf("cursor moved: Config() called %d times, want 3 (rebuild)", ch.configCalls)
	}
}

// TestSchedulePrefetchFromActivePanel_RebuildsWhenEntryCountChanges covers a listing change that
// moves neither the cursor nor the path — e.g. M-. revealing hidden/gitignored files. Without
// comparing VisibleEntryCount too, the skip-rebuild check would treat this as "nothing changed"
// and never (re)schedule the near-caret window for the newly-visible entries.
func TestSchedulePrefetchFromActivePanel_RebuildsWhenEntryCountChanges(t *testing.T) {
	handler, fh := newTestHandler(t, 80, 24)
	ch := &configCountingHost{fakeHost: fh}
	handler.host = ch
	t.Cleanup(handler.stopPrefetch)

	root := t.TempDir()
	handler.model.Primary = panel.State{
		Path: pathloc.MustParse(root),
		Entries: []localfs.Entry{
			{Name: "a.jpg", Path: filepath.Join(root, "a.jpg"), Type: localfs.EntryFile},
			{Name: "b.png", Path: filepath.Join(root, "b.png"), Type: localfs.EntryFile},
		},
		Cursor: 0,
	}
	handler.model.ActivePanel = ui.PrimaryPanel
	handler.model.Inactive.QuickView[ui.PrimaryPanel] = true

	handler.SchedulePrefetchFromActivePanel()
	if ch.configCalls != 3 {
		t.Fatalf("first call: Config() called %d times, want 3 (rebuild)", ch.configCalls)
	}

	// Same path, same cursor — only the listing grew (e.g. a hidden file became visible).
	ch.configCalls = 0
	handler.model.Primary.Entries = append(handler.model.Primary.Entries,
		localfs.Entry{Name: ".hidden.jpg", Path: filepath.Join(root, ".hidden.jpg"), Type: localfs.EntryFile})
	handler.SchedulePrefetchFromActivePanel()
	if ch.configCalls != 3 {
		t.Fatalf("entry count changed: Config() called %d times, want 3 (rebuild, not skipped)", ch.configCalls)
	}
}

func TestSchedulePrefetchFromActivePanel_HeldDuringNavCoalesce(t *testing.T) {
	handler, fh := newTestHandler(t, 80, 24)
	ch := &configCountingHost{fakeHost: fh}
	handler.host = ch
	t.Cleanup(handler.stopPrefetch)

	root := t.TempDir()
	handler.model.Primary = panel.State{
		Path: pathloc.MustParse(root),
		Entries: []localfs.Entry{
			{Name: "a.jpg", Path: filepath.Join(root, "a.jpg"), Type: localfs.EntryFile},
			{Name: "b.png", Path: filepath.Join(root, "b.png"), Type: localfs.EntryFile},
		},
		Cursor: 0,
	}
	handler.model.ActivePanel = ui.PrimaryPanel
	handler.model.Inactive.QuickView[ui.PrimaryPanel] = true

	handler.SchedulePrefetchFromActivePanel()
	ch.configCalls = 0

	// Simulate rapid key-repeat scrolling: the caret moves but the quick-view nav-coalesce
	// debounce hasn't fired yet. No rebuild — and no engine.Config() read past ensurePrefetch —
	// should happen until the debounce clears the flag.
	handler.quickViewNavSkipReconcile.Store(true)
	handler.model.Primary.Cursor = 1
	handler.SchedulePrefetchFromActivePanel()
	if ch.configCalls != 1 {
		t.Fatalf("during nav coalesce: Config() called %d times, want 1 (held, no rebuild)", ch.configCalls)
	}
	if handler.prefetchLast.active.cursor != 0 {
		t.Fatalf("during nav coalesce: prefetchLast.active.cursor = %d, want unchanged at 0", handler.prefetchLast.active.cursor)
	}

	// Debounce fires: flag clears, next call rebuilds for the settled position.
	ch.configCalls = 0
	handler.quickViewNavSkipReconcile.Store(false)
	handler.SchedulePrefetchFromActivePanel()
	if ch.configCalls != 3 {
		t.Fatalf("after nav coalesce clears: Config() called %d times, want 3 (rebuild)", ch.configCalls)
	}
	if handler.prefetchLast.active.cursor != 1 {
		t.Fatalf("after nav coalesce clears: prefetchLast.active.cursor = %d, want 1", handler.prefetchLast.active.cursor)
	}
}

// TestSyncPrefetchLoadingMarksRefreshesWarmMap guards against the bug where a file that finished
// warming in the background between cursor moves kept showing a stale (cold) icon tint until the
// next actual cursor movement forced a full SchedulePrefetchFromActivePanel rebuild.
// syncPrefetchLoadingMarks (the Cache's OnChange callback) must refresh PreviewPrefetchWarm itself,
// from the cached prefetchLastEntries/prefetchLastBox snapshot, with no cursor movement involved.
func TestSyncPrefetchLoadingMarksRefreshesWarmMap(t *testing.T) {
	handler, fh := newTestHandler(t, 80, 24)
	handler.host = fh
	t.Cleanup(handler.stopPrefetch)

	root := t.TempDir()
	aPath := filepath.Join(root, "a.jpg")
	// A real JPEG: the prefetch scheduled below decodes it in the background under the same
	// cache key as the LoadStill further down, and whichever finishes first must warm the key
	// (an undecodable file would cache a failure that LoadStill then returns).
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(aPath, jpg.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(aPath)
	if err != nil {
		t.Fatal(err)
	}
	mtime, size := fi.ModTime().UnixNano(), fi.Size()

	handler.model.Primary = panel.State{
		Path: pathloc.MustParse(root),
		Entries: []localfs.Entry{
			{Name: "a.jpg", Path: aPath, Type: localfs.EntryFile},
		},
		Cursor: 0,
	}
	handler.model.ActivePanel = ui.PrimaryPanel
	handler.model.Inactive.QuickView[ui.PrimaryPanel] = true

	handler.SchedulePrefetchFromActivePanel()
	if _, warm := handler.model.PreviewPrefetchWarm[aPath]; warm {
		t.Fatalf("PreviewPrefetchWarm[%q] = true before any decode; want false", aPath)
	}

	// Simulate a background decode finishing (Cache's OnChange fires this, from a worker
	// goroutine) without any cursor movement in between. maxEdge must match what ensurePrefetch
	// configured the engine with, or the cache key won't line up with what IsEntryWarm looks up.
	cfg := fh.Config().Preview
	protocol := previewrun.ResolveImageProtocol(cfg, os.Getenv)
	maxEdge := previewrun.EffectiveStillMaxEdge(cfg, protocol, os.Getenv("TMUX") != "")
	if _, _, err := handler.prefetch.Cache().LoadStill(context.Background(), aPath, mtime, size, maxEdge,
		func(context.Context) ([]byte, string, error) { return []byte("still"), "", nil }); err != nil {
		t.Fatal(err)
	}
	handler.syncPrefetchLoadingMarks()

	// syncPrefetchLoadingMarks debounces the warm-map rebuild (prefetchWarmMapDebounceDelay), so
	// poll rather than asserting immediately.
	deadline := time.Now().Add(500 * time.Millisecond)
	for {
		handler.mu.RLock()
		_, warm := handler.model.PreviewPrefetchWarm[aPath]
		handler.mu.RUnlock()
		if warm {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("PreviewPrefetchWarm[%q] = false after background warm + syncPrefetchLoadingMarks; want true (no cursor move needed)", aPath)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestEffectivePrefetchWorkers(t *testing.T) {
	cases := []struct {
		configured, gomaxprocs, want int
	}{
		{configured: 4, gomaxprocs: 8, want: 4}, // plenty of cores: configured value wins
		{configured: 4, gomaxprocs: 4, want: 3}, // leaves one core free
		{configured: 4, gomaxprocs: 2, want: 1}, // low core count: capped hard
		{configured: 4, gomaxprocs: 1, want: 1}, // single core: floor of 1, never 0
		{configured: 1, gomaxprocs: 8, want: 1}, // configured value still the upper bound
	}
	for _, c := range cases {
		if got := effectivePrefetchWorkers(c.configured, c.gomaxprocs); got != c.want {
			t.Errorf("effectivePrefetchWorkers(%d, %d) = %d, want %d", c.configured, c.gomaxprocs, got, c.want)
		}
	}
}

// A settings change that moves the cache keys must restart the engine. The M-F3
// image-capabilities dialog switches [preview].image_protocol at runtime, and under tmux that
// changes the effective still-decode max edge (tmux_sixel_max_edge_px for Sixel vs
// image_max_edge_px for Kitty) — an engine frozen at the old value warms LoadStill keys the live
// preview path never asks for, so every image re-decodes on first selection.
func TestEnsurePrefetch_RestartsWhenStillMaxEdgeChanges(t *testing.T) {
	t.Setenv("TMUX", "/tmp/tmux-1000/default,1,0")
	handler, fh := newTestHandler(t, 80, 24)
	t.Cleanup(handler.stopPrefetch)

	fh.cfg.Preview.ImageProtocol = config.PreviewImageProtocolKitty
	handler.ensurePrefetch()
	kittyEngine := handler.prefetch
	if kittyEngine == nil {
		t.Fatal("ensurePrefetch: no engine started")
	}
	kittyEdge := handler.prefetchCfg.ImageMaxEdgePx

	handler.ensurePrefetch()
	if handler.prefetch != kittyEngine {
		t.Fatal("ensurePrefetch restarted the engine with unchanged config")
	}

	fh.cfg.Preview.ImageProtocol = config.PreviewImageProtocolSixel
	handler.ensurePrefetch()
	if handler.prefetch == kittyEngine {
		t.Fatal("ensurePrefetch kept the old engine after the image protocol changed")
	}
	if got := handler.prefetchCfg.ImageMaxEdgePx; got == kittyEdge {
		t.Fatalf("still max edge unchanged after protocol switch: %d", got)
	}
	if want := previewrun.EffectiveStillMaxEdge(fh.cfg.Preview, previewpanel.ImageProtocolSixel, true); handler.prefetchCfg.ImageMaxEdgePx != want {
		t.Fatalf("still max edge = %d, want %d (tmux sixel clamp)", handler.prefetchCfg.ImageMaxEdgePx, want)
	}
	if handler.prefetchLast.surfaceActive {
		t.Fatal("restart left the skip-rebuild guard armed; fresh engine would stay idle")
	}
}

// TestEnsurePrefetch_RestartsWhenImageMetadataChanges guards the still tier's cached caption
// staying in sync with the M-F3 preview settings dialog: the caption embeds the configured
// image_metadata level, so a level change must restart the engine (dropping the now-stale
// cache) exactly like a protocol change does.
func TestEnsurePrefetch_RestartsWhenImageMetadataChanges(t *testing.T) {
	handler, fh := newTestHandler(t, 80, 24)
	t.Cleanup(handler.stopPrefetch)

	fh.cfg.Preview.ImageMetadata = config.PreviewImageMetadataOff
	handler.ensurePrefetch()
	offEngine := handler.prefetch
	if offEngine == nil {
		t.Fatal("ensurePrefetch: no engine started")
	}

	handler.ensurePrefetch()
	if handler.prefetch != offEngine {
		t.Fatal("ensurePrefetch restarted the engine with unchanged config")
	}

	fh.cfg.Preview.ImageMetadata = config.PreviewImageMetadataFull
	handler.ensurePrefetch()
	if handler.prefetch == offEngine {
		t.Fatal("ensurePrefetch kept the old engine after image_metadata changed")
	}
	if got := handler.prefetchCfg.ImageMetadata; got != config.PreviewImageMetadataFull {
		t.Fatalf("prefetchCfg.ImageMetadata = %q, want %q", got, config.PreviewImageMetadataFull)
	}
	if handler.prefetchLast.surfaceActive {
		t.Fatal("restart left the skip-rebuild guard armed; fresh engine would stay idle")
	}
}

// The directory quick view lists is prefetched around its own cursor, once its listing has landed
// and without a caret move, unless [preview].prefetch_previewed_directory is off.
func TestSchedulePrefetchFromActivePanel_PreviewedDirectory(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		handler, fh := newTestHandler(t, 80, 24)
		t.Cleanup(handler.stopPrefetch)
		fh.cfg.Preview.PrefetchPreviewedDirectory = enabled
		fh.cfg.Preview.PrefetchWindow = 1

		root := t.TempDir()
		dir := filepath.Join(root, "lantern")
		handler.model.Primary = panel.State{
			Path:    pathloc.MustParse(root),
			Entries: []localfs.Entry{{Name: "lantern", Path: dir, Type: localfs.EntryDirectory}},
		}
		handler.model.ActivePanel = ui.PrimaryPanel
		handler.model.Inactive.QuickView[ui.PrimaryPanel] = true

		ov := panel.State{Path: pathloc.MustParse(dir), Cursor: 2}
		for _, name := range []string{"amber.jpg", "birch.jpg", "cedar.jpg", "delta.jpg", "ember.jpg"} {
			ov.Entries = append(ov.Entries, localfs.Entry{Name: name, Path: filepath.Join(dir, name), Type: localfs.EntryFile})
		}
		ov.Loading.Begin(&panel.AsyncLoadRequest{Loc: ov.Path})
		handler.model.QuickViewDirOverlay = ov
		handler.model.QuickViewDirOverlayActive = true

		scheduled := func() string {
			handler.SchedulePrefetchFromActivePanel()
			var names []string
			for _, ent := range handler.prefetchLastEntries {
				names = append(names, ent.Name)
			}
			return strings.Join(names, " ")
		}
		if got := scheduled(); got != "lantern" {
			t.Fatalf("enabled=%v, still loading: scheduled %q, want only the active panel's row", enabled, got)
		}
		handler.model.QuickViewDirOverlay.Loading.Finish()
		want := "lantern"
		if enabled {
			want = "lantern birch.jpg cedar.jpg delta.jpg"
		}
		if got := scheduled(); got != want {
			t.Fatalf("enabled=%v, loaded: scheduled %q, want %q", enabled, got, want)
		}
	}
}

// The carousel child column gets the same treatment as quick view's listing, and a cached listing
// of another directory is never used.
func TestSchedulePrefetchFromActivePanel_CarouselChildDirectory(t *testing.T) {
	handler, fh := newTestHandler(t, 160, 24)
	t.Cleanup(handler.stopPrefetch)
	fh.cfg.Preview.PrefetchWindow = 1

	root := t.TempDir()
	dir := filepath.Join(root, "lantern")
	handler.model.Primary = panel.State{
		Path:         pathloc.MustParse(root),
		Entries:      []localfs.Entry{{Name: "lantern", Path: dir, Type: localfs.EntryDirectory}},
		CarouselMode: true,
	}
	handler.model.ActivePanel = ui.PrimaryPanel
	cache := &handler.model.Primary.CarouselSideCache
	cache.Child = panel.ListingSnapshot{Path: pathloc.MustParse(dir), Cursor: 2}
	for _, name := range []string{"amber.jpg", "birch.jpg", "cedar.jpg", "delta.jpg", "ember.jpg"} {
		cache.Child.Entries = append(cache.Child.Entries, localfs.Entry{Name: name, Path: filepath.Join(dir, name), Type: localfs.EntryFile})
	}
	cache.ChildOK = true
	cache.ChildCursorDir = filepath.Join(root, "meadow")

	for _, step := range []struct {
		name, want string
		change     func()
	}{
		{"cache of another directory", "lantern", func() {}},
		{"listing arrived", "lantern birch.jpg cedar.jpg delta.jpg", func() { cache.ChildCursorDir = dir }},
		{"option off", "lantern", func() { fh.cfg.Preview.PrefetchPreviewedDirectory = false }},
	} {
		step.change()
		handler.SchedulePrefetchFromActivePanel()
		var names []string
		for _, ent := range handler.prefetchLastEntries {
			names = append(names, ent.Name)
		}
		if got := strings.Join(names, " "); got != step.want {
			t.Fatalf("%s: scheduled %q, want %q", step.name, got, step.want)
		}
	}
}
