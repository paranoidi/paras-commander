package preview

import (
	"cmp"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/panelcarousel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/pathpick"
	previewrun "github.com/paranoidi/paras-commander/internal/preview"
	"github.com/paranoidi/paras-commander/internal/preview/prefetch"
	"github.com/paranoidi/paras-commander/internal/ui/previewpanel"
)

// ensurePrefetch starts, stops, or restarts the prefetch engine to match live config.
func (h *Handler) ensurePrefetch() {
	cfg := h.host.Config().Preview
	if !cfg.Prefetch || !cfg.Images {
		h.stopPrefetch()
		return
	}
	want := prefetchEngineConfig(cfg)
	if h.prefetch != nil {
		if want == h.prefetchCfg {
			return
		}
		// A settings dialog changed something the running engine froze at construction — most
		// importantly the still-decode max edge, which moves with the image protocol (the M-F3
		// preview settings dialog switches that at runtime, and Sixel under tmux clamps to
		// [preview].tmux_sixel_max_edge_px while every other combination uses
		// [preview].image_max_edge_px), and the image-metadata level, whose still-tier cached
		// caption embeds the level it was rendered at. Keeping an old value means prefetch warms
		// one LoadStill/LoadRender key while the live preview asks for another: every image then
		// re-decodes on first selection (visible as the prefetch loading icon flashing on an
		// entry the warm tint already called preloaded). Restart so both sides agree on the keys
		// again.
		h.stopPrefetch()
	}
	h.prefetchCfg = want
	engine := prefetch.NewEngine(h.ctx, want, func() {
		h.syncPrefetchLoadingMarks()
		h.postRenderWake()
	})
	h.mu.Lock()
	h.prefetch = engine
	h.mu.Unlock()
}

// prefetchEngine reads h.prefetch for callers off the UI goroutine (the Cache's OnChange worker
// callback and the warm-map debounce timer); the UI goroutine writes it under h.mu.
func (h *Handler) prefetchEngine() *prefetch.Engine {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.prefetch
}

// prefetchEngineConfig derives the engine config from live preview settings. The two max-edge
// values and the image-metadata level resolve exactly as a live request's do (previewRequest →
// runImageCtx), so prefetched entries share the cache keys the foreground path will look up.
func prefetchEngineConfig(cfg config.PreviewConfig) prefetch.Config {
	protocol := previewrun.ResolveImageProtocol(cfg, os.Getenv)
	inTmux := os.Getenv("TMUX") != ""
	return prefetch.Config{
		Workers:           effectivePrefetchWorkers(cfg.PrefetchWorkers, runtime.GOMAXPROCS(0)),
		MemoryMaxMB:       cfg.PrefetchMemoryMaxMB,
		RenderCacheMaxMB:  cfg.RenderCacheMaxMB,
		VideoDiskMaxMB:    cfg.VideoThumbCacheMaxMB,
		DiskDir:           videoThumbCacheDir(cfg.VideoThumbCacheDir),
		ImageMaxEdgePx:    previewrun.EffectiveStillMaxEdge(cfg, protocol, inTmux),
		VideoMaxEdgePx:    previewrun.EffectiveVideoThumbMaxEdge(cfg, protocol, inTmux),
		VideoThumbCols:    cfg.VideoThumbCols,
		VideoThumbRows:    cfg.VideoThumbRows,
		VideoThumbWorkers: cfg.VideoThumbWorkers,
		ImageMetadata:     cfg.ImageMetadata,
		VideoMetadata:     cfg.VideoMetadata,
	}
}

// videoThumbCacheDir resolves [preview].video_thumb_cache_dir; "" (unset, or not absolute once a
// leading ~ is expanded) selects the default directory.
func videoThumbCacheDir(configured string) string {
	home, _ := os.UserHomeDir()
	dir := pathpick.ExpandTilde(home, configured)
	if !filepath.IsAbs(dir) {
		return ""
	}
	return dir
}

// effectivePrefetchWorkers leaves at least one CPU free for the main/UI goroutine — the fixed
// decode/resize/encode cost per prefetched image (internal/preview/raster.go) is pure-Go and
// CPU-heavy, and saturating every core with it starves input handling badly enough to blow past
// the quick-view debounce window during rapid key-repeat scrolling. The configured value remains
// the upper bound; only the effective worker count is capped.
func effectivePrefetchWorkers(configured, gomaxprocs int) int {
	return min(configured, max(1, gomaxprocs-1))
}

func (h *Handler) stopPrefetch() {
	if h.prefetch == nil {
		return
	}
	// Close outside h.mu: it waits for workers whose OnChange callback takes h.mu.
	h.prefetch.Close()
	// Clear the skip-rebuild guard too: a restart (ensurePrefetch noticing changed settings)
	// leaves the caret exactly where it was, so without this the next
	// SchedulePrefetchFromActivePanel call would short-circuit and the fresh engine would sit
	// idle until the user moved the cursor.
	h.prefetchLast = prefetchKey{}
	h.mu.Lock()
	h.prefetch = nil
	h.model.PreviewPrefetchLoading = nil
	h.model.PreviewPrefetchWarm = nil
	h.prefetchLastEntries = nil
	h.prefetchLastBox = nil
	h.mu.Unlock()
}

// syncPrefetchLoadingMarks copies in-flight paths into the model for row suffix paint. It also
// schedules a debounced warm-icon snapshot refresh (scheduleWarmMapRebuild), since this is the
// Cache's OnChange callback and can fire from a background prefetch-worker goroutine whenever a
// decode/render completes — not just when the cursor moves.
func (h *Handler) syncPrefetchLoadingMarks() {
	engine := h.prefetchEngine()
	if engine == nil {
		h.mu.Lock()
		h.model.PreviewPrefetchLoading = nil
		h.mu.Unlock()
		h.scheduleWarmMapRebuild()
		return
	}
	paths := engine.Cache().SnapshotInFlight()
	m := make(map[string]struct{}, len(paths))
	for _, p := range paths {
		m[p] = struct{}{}
	}
	h.mu.Lock()
	h.model.PreviewPrefetchLoading = m
	h.mu.Unlock()
	h.scheduleWarmMapRebuild()
}

// prefetchWarmMapDebounceDelay is short enough that the warm-icon tint still feels responsive,
// but long enough to coalesce a burst of near-simultaneous decode/render completions into one
// rebuild instead of one per completion.
const prefetchWarmMapDebounceDelay = 20 * time.Millisecond

// scheduleWarmMapRebuild debounces rebuildPrefetchWarmMap — see prefetchWarmMapDebounce's doc
// comment on Handler.
func (h *Handler) scheduleWarmMapRebuild() {
	h.prefetchWarmMapDebounce.Arm(prefetchWarmMapDebounceDelay, func() {
		h.rebuildPrefetchWarmMap()
		h.postRenderWake()
	})
}

// rebuildPrefetchWarmMap recomputes the debug preloaded/not-preloaded icon-tint snapshot from the
// most recently scheduled window and render box (prefetchLastEntries/prefetchLastBox). Called both
// after a full SchedulePrefetchFromActivePanel rebuild and from syncPrefetchLoadingMarks (the
// Cache's OnChange handler), so the tint also refreshes as background work completes between
// cursor moves, not only when the cursor itself moves.
func (h *Handler) rebuildPrefetchWarmMap() {
	engine := h.prefetchEngine()
	if engine == nil {
		h.mu.Lock()
		h.model.PreviewPrefetchWarm = nil
		h.mu.Unlock()
		return
	}
	h.mu.RLock()
	entries := h.prefetchLastEntries
	box := h.prefetchLastBox
	h.mu.RUnlock()
	warm := make(map[string]struct{}, len(entries))
	for _, ent := range entries {
		if engine.IsEntryWarm(ent, box) {
			warm[ent.Path] = struct{}{}
		}
	}
	h.mu.Lock()
	h.model.PreviewPrefetchWarm = warm
	h.mu.Unlock()
}

// mediaCache returns the shared MediaCache when prefetch is enabled.
func (h *Handler) mediaCache() previewrun.MediaCache {
	h.ensurePrefetch()
	if h.prefetch == nil {
		return nil
	}
	return h.prefetch.Cache()
}

// activeRenderBox returns the exact pixel box the currently active preview surface (quick view or
// carousel — whichever is driving prefetch, see prefetchSurfaceActive) would render an image into,
// for prefetch.Engine to eagerly warm Cache.LoadRender. Returns nil when no box is determinable.
func (h *Handler) activeRenderBox(quickView bool) *prefetch.RenderBox {
	var tw, contentH int
	var ok bool
	if quickView {
		tw, contentH, ok = h.inactivePanelPreviewLayoutMetrics(true)
	} else {
		tw, contentH, ok = h.carouselChildPreviewLayoutMetrics()
	}
	if !ok || tw < 1 || contentH < 1 {
		return nil
	}
	if _, ttyOK := h.screen.Tty(); !ttyOK {
		return nil
	}
	cfg := h.host.Config().Preview
	if !cfg.Images {
		return nil
	}
	proto := previewrun.ResolveImageProtocol(cfg, os.Getenv)
	if proto == previewpanel.ImageProtocolNone {
		return nil
	}
	cw, ch := previewpanel.CellPixelDims(h.screen)
	return &prefetch.RenderBox{
		Proto:              proto,
		UnicodePlaceholder: proto == previewpanel.ImageProtocolKitty && previewrun.TmuxSupportsKittyUnicodePlaceholders(os.Getenv, cfg),
		InTmux:             os.Getenv("TMUX") != "",
		MaxPxW:             tw * cw,
		MaxPxH:             contentH * ch,
		TextWidth:          tw,
		CellPxH:            ch,
	}
}

// SchedulePrefetchFromActivePanel rebuilds the near-caret prefetch queue from the active listing.
// When prefetch is gated to preview surfaces (default), clears the queue unless quick view is
// latched or the active panel is in carousel mode — unless [preview].prefetch_always is on.
func (h *Handler) SchedulePrefetchFromActivePanel() {
	h.ensurePrefetch()
	if h.prefetch == nil {
		return
	}
	if h.prefetchNavCoalesceHeld() {
		// A quick-view or carousel nav-coalesce debounce is pending — the user is still
		// actively moving the caret and hasn't settled on an entry yet. Hold off dispatching
		// any decode work until that debounce fires (ApplyQuickViewPreviewFlush /
		// ApplyCarouselPreviewFlush clear the flag), so rapid key-repeat scrolling never starts
		// background decodes for entries the caret is only passing through. prefetchLast
		// stays at its pre-scroll value, so the first call after the debounce fires sees the
		// caret position as changed and rebuilds for real.
		return
	}
	if !h.prefetchSurfaceActive() {
		if h.prefetchLast.surfaceActive {
			h.prefetch.Schedule(nil, 0, 0, 0, nil)
			h.prefetchLast = prefetchKey{}
			h.mu.Lock()
			h.prefetchLastEntries = nil
			h.prefetchLastBox = nil
			h.mu.Unlock()
			h.rebuildPrefetchWarmMap()
		}
		return
	}
	p := h.host.FocusedPanel()
	if p == nil {
		return
	}
	if h.host.PathVolumeContendsWithActiveJob(p.PathString()) {
		// A job is already saturating this volume; skip starting new prefetch decodes.
		// The next caret move reschedules, so this is self-healing.
		return
	}
	// Skip the cache-lookup/sort/Schedule rebuild when nothing has moved since the previous
	// call — reconcileAfterEvent runs this on every input event, including repeats that don't
	// touch the active panel at all, so this keeps that common case free.
	previewed := h.previewedDirectory()
	key := prefetchKey{surfaceActive: true, active: listingKeyOf(p), previewed: listingKeyOf(previewed)}
	if key == h.prefetchLast {
		return
	}
	dir := 0
	if p.Path == h.prefetchLast.active.path {
		dir = cmp.Compare(p.Cursor, h.prefetchLast.active.cursor)
	}
	h.prefetchLast = key

	window := h.host.Config().Preview.PrefetchWindow
	pageSize := max(h.host.FocusedViewportRows(), 1) // matches panel.State.Page's own floor-at-1
	active := listingAround(p, pageSize+window)
	var landing prefetch.Listing
	// Checked after the skip guard: it can stat the directory, on a volume a job may be saturating.
	if previewed != nil && !h.host.PathVolumeContendsWithActiveJob(previewed.PathString()) {
		landing = listingAround(previewed, window)
	}
	var box *prefetch.RenderBox
	switch {
	case h.model.QuickViewDisplayActive():
		box = h.activeRenderBox(true)
	case p.CarouselMode:
		box = h.activeRenderBox(false)
	}
	h.mu.Lock()
	h.prefetchLastEntries = slices.Concat(active.Entries, landing.Entries)
	h.prefetchLastBox = box
	h.mu.Unlock()
	h.rebuildPrefetchWarmMap()

	h.prefetch.ScheduleFromListing(active, landing, window, dir, pageSize, box)
}

// listingAround returns p's visible rows within reach of its cursor.
func listingAround(p *panel.State, reach int) prefetch.Listing {
	start := max(p.Cursor-reach, 0)
	end := min(p.Cursor+reach+1, p.VisibleEntryCount())
	l := prefetch.Listing{Entries: make([]localfs.Entry, 0, max(end-start, 0)), Cursor: p.Cursor - start}
	for i := start; i < end; i++ {
		if ent, _, ok := p.VisibleEntry(i); ok {
			l.Entries = append(l.Entries, ent)
		}
	}
	return l
}

// prefetchKey identifies what one SchedulePrefetchFromActivePanel call schedules from.
type prefetchKey struct {
	surfaceActive     bool
	active, previewed listingKey
}

// listingKey identifies a listing's rows and cursor. The row count catches a listing change that
// moves neither the caret nor the path (hidden files toggled, an async listing arriving).
type listingKey struct {
	path          pathloc.Path
	cursor, count int
}

// listingKeyOf returns p's key, zero for nil.
func listingKeyOf(p *panel.State) listingKey {
	if p == nil {
		return listingKey{}
	}
	return listingKey{path: p.Path, cursor: p.Cursor, count: p.VisibleEntryCount()}
}

// previewedDirectory returns the directory listing that quick view or the carousel child column
// shows, whose cursor is already where entering the directory would put it, or nil when there is
// nothing to prefetch from it. While either loads it still holds the previous directory's rows, so
// it does not count until the load is done.
func (h *Handler) previewedDirectory() *panel.State {
	var dir *panel.State
	if h.model.QuickViewDirOverlayActive {
		if ov := &h.model.QuickViewDirOverlay; !ov.Loading.Pending() {
			dir = ov
		}
	} else {
		dir = h.carouselChildDirectory()
	}
	if dir == nil || !dir.Path.IsLocal() || !h.host.Config().Preview.PrefetchPreviewedDirectory {
		return nil
	}
	return dir
}

// carouselChildDirectory returns the listing in the focused panel's carousel child column, or nil
// when the column shows something else or its listing for the current row has not arrived.
func (h *Handler) carouselChildDirectory() *panel.State {
	p := h.host.FocusedPanel()
	if !p.CarouselMode || !p.CarouselChildCacheValid() ||
		panelcarousel.ChildPreviewKindFor(*p, h.model.QuickViewDisplayActive(), h.carouselFilePreviewEligible()) != panelcarousel.ChildPreviewDirectoryListing {
		return nil
	}
	child := p.CarouselSideCache.Child
	return &panel.State{Path: child.Path, Entries: child.Entries, Cursor: child.Cursor}
}

// prefetchNavCoalesceHeld reports whether a quick-view or carousel nav-coalesce debounce is
// currently pending, i.e. the caret is mid-scroll and hasn't settled yet.
func (h *Handler) prefetchNavCoalesceHeld() bool {
	return h.quickViewNavSkipReconcile.Load() || h.carouselPreviewNavSkipSnapshot.Load()
}

// prefetchSurfaceActive reports whether background prefetch should run for the current UI.
func (h *Handler) prefetchSurfaceActive() bool {
	cfg := h.host.Config().Preview
	if cfg.PrefetchAlways {
		return true
	}
	if h.model.QuickViewDisplayActive() {
		return true
	}
	p := h.host.FocusedPanel()
	return p != nil && p.CarouselMode
}
