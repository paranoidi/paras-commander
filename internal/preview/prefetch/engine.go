package prefetch

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"sort"
	"sync"

	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/localfs"
	previewrun "github.com/paranoidi/paras-commander/internal/preview"
	"github.com/paranoidi/paras-commander/internal/ui/previewpanel"
)

// ResolveStat is the stat used when a listing omitted mtime/size. Tests replace
// this with a blocking fake to prove ScheduleFromListing / IsEntryWarm do not
// call it on the caller's goroutine.
var ResolveStat = os.Stat

// Kind classifies a prefetch job.
type Kind int

const (
	KindImage Kind = iota
	KindVideo
)

// Item is one candidate file near the caret.
type Item struct {
	Path   string
	Kind   Kind
	Offset int // signed distance from the caret: negative = before, positive = after
	Mtime  int64
	Size   int64
	// NeedStat is true when the listing omitted mtime/size. The worker stats
	// before touching cache keys; the UI/schedule path must not.
	NeedStat bool
}

// Config configures the prefetch engine.
type Config struct {
	Workers           int
	MemoryMaxMB       int
	RenderCacheMaxMB  int
	VideoDiskMaxMB    int
	ImageMaxEdgePx    int
	VideoMaxEdgePx    int
	VideoThumbCols    int
	VideoThumbRows    int
	VideoThumbWorkers int
	// DiskDir is the video thumbnail cache directory; empty means DefaultDir.
	DiskDir string
	// ImageMetadata is [preview].image_metadata — part of the comparable Config so a level
	// change (via the M-F3 preview settings dialog) makes ensurePrefetch restart the engine:
	// the still tier's cached meta string embeds the caption for the level it was decoded at.
	ImageMetadata string
	// VideoMetadata is [preview].video_metadata: the caption takes rows from the video grid, so it
	// decides which render payload is warmed.
	VideoMetadata bool
}

// RenderBox is the exact on-screen pixel box the currently active preview surface would render
// an image into — protocol, exact target pixel size, and tmux/unicode-placeholder flags — supplied
// by the app layer so background prefetch can eagerly warm Cache.LoadRender, not just the
// intermediate maxEdge PNG. nil means no box is currently determinable (e.g. no preview surface
// laid out), in which case eager render-warming is skipped for that Schedule call.
type RenderBox struct {
	Proto              previewpanel.ImageProtocol
	UnicodePlaceholder bool
	InTmux             bool
	MaxPxW, MaxPxH     int
	// TextWidth / CellPxH are the surface's wrap width and cell pixel height, needed to derive
	// the caption-shrunk render budget (previewrun.ImageRenderBudgetPxH) identically to the
	// foreground render path.
	TextWidth, CellPxH int
}

// Engine owns the worker pool and shared Cache.
type Engine struct {
	cache  *Cache
	cfg    Config
	ctx    context.Context
	cancel context.CancelFunc

	mu           sync.Mutex
	pending      []Item
	renderBox    *RenderBox
	cond         *sync.Cond
	wg           sync.WaitGroup
	resolvedMeta map[string]resolvedMtimeSize
}

type resolvedMtimeSize struct {
	mtime, size int64
}

// currentRenderBox returns the render box passed to the most recent Schedule call.
func (e *Engine) currentRenderBox() *RenderBox {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.renderBox
}

// withDefaults fills unset fields with the built-in defaults.
func (cfg Config) withDefaults() Config {
	if cfg.Workers < 1 {
		cfg.Workers = config.DefaultPreviewPrefetchWorkers
	}
	if cfg.MemoryMaxMB < 1 {
		cfg.MemoryMaxMB = config.DefaultPreviewPrefetchMemoryMaxMB
	}
	if cfg.RenderCacheMaxMB < 1 {
		cfg.RenderCacheMaxMB = config.DefaultPreviewRenderCacheMaxMB
	}
	if cfg.VideoDiskMaxMB < 1 {
		cfg.VideoDiskMaxMB = config.DefaultPreviewVideoThumbCacheMaxMB
	}
	if cfg.VideoThumbCols < 1 {
		cfg.VideoThumbCols = config.DefaultPreviewVideoThumbCols
	}
	if cfg.VideoThumbRows < 1 {
		cfg.VideoThumbRows = config.DefaultPreviewVideoThumbRows
	}
	if cfg.VideoThumbWorkers < 1 {
		cfg.VideoThumbWorkers = config.DefaultPreviewVideoThumbWorkers
	}
	if cfg.DiskDir == "" {
		if d, err := DefaultDir(); err == nil {
			cfg.DiskDir = d
		}
	}
	return cfg
}

// NewEngine starts workers when workers > 0. Caller must Close. onChange, if non-nil, is the
// wake for loading-mark redraw; it is a parameter rather than a Config field so Config stays
// comparable — the app layer compares the live-derived config against the running engine's to
// notice a settings change that moves the cache keys (see apphandler/preview.ensurePrefetch).
func NewEngine(parent context.Context, cfg Config, onChange func()) *Engine {
	cfg = cfg.withDefaults()
	ctx, cancel := context.WithCancel(parent)
	e := &Engine{
		cache: NewCache(
			int64(cfg.MemoryMaxMB)*1024*1024,
			int64(cfg.VideoDiskMaxMB)*1024*1024,
			int64(cfg.RenderCacheMaxMB)*1024*1024,
			cfg.DiskDir,
		),
		cfg:    cfg,
		ctx:    ctx,
		cancel: cancel,
	}
	e.cond = sync.NewCond(&e.mu)
	if onChange != nil {
		e.cache.SetOnChange(onChange)
	}
	for i := 0; i < cfg.Workers; i++ {
		e.wg.Add(1)
		go e.worker()
	}
	return e
}

// Cache returns the shared MediaCache for display paths.
func (e *Engine) Cache() *Cache { return e.cache }

// Close stops workers.
func (e *Engine) Close() {
	e.cancel()
	e.mu.Lock()
	e.pending = nil
	e.cond.Broadcast()
	e.mu.Unlock()
	e.wg.Wait()
}

// Schedule replaces the pending queue with items sorted by a five-tier priority ladder: the
// caret's exact entry, then its immediate ±prefetchNearRadius neighbors, then the two exact
// PgUp/PgDn landing offsets (±pageSize), then the rest of the caret's ±window band (biased
// toward dir — positive = caret moving toward later entries, negative = earlier, 0 = no bias),
// then the vicinity of each landing offset's own ±window band. Within each tier items are
// nearest-first. Non-media entries are dropped, and so are already-warm ones — for images
// "warm" means both the still-PNG tier (HasStill) and the render-payload tier for the current
// box (HasRender) are warm, since a still-warm item can still need its render payload rebuilt
// for a new/changed box. Items currently in flight (Cache.InFlight) are also skipped, since a
// worker is already warming them and re-queuing would just let a different idle worker block
// inside doFlight's singleflight wait instead of doing other work.
//
// Tier 5 (landing vicinity) is a hard gate, not just a sort tail: whenever this call also has any
// tier ≤4 (near-cursor/landing-center) item outstanding, every tier-5 item is dropped from the
// queue entirely rather than merely sorted last. Workers are not preemptible once dispatched
// (runJob), so without this gate a worker can pick up a low-value tier-5 job from an older
// Schedule call and sit on it while a fresh call's near-cursor work waits — this is what caused
// the worker-starvation regression during ordinary one-at-a-time cursor scrolling. Once the caret
// settles and a later Schedule call has no tier ≤4 work left, tier-5 items are scheduled normally
// to backfill the landing vicinity.
func (e *Engine) Schedule(items []Item, dir, pageSize, window int, box *RenderBox) {
	type scored struct {
		it    Item
		group int
	}
	scoredItems := make([]scored, 0, len(items))
	hasNearWork := false
	for _, it := range items {
		if it.Path == "" {
			continue
		}
		if e.cache.InFlight(it.Path) {
			// Some worker is already warming this path right now (LoadStill or LoadRender — either
			// way runJob handles both stages for an image in one dispatch). Re-queuing it here would
			// let a different, idle worker dequeue it and block inside LoadRender's doFlight
			// singleflight wait instead of doing other work — this is what caused a near-cursor
			// throughput stall during rapid single-step scrolling. It'll be re-evaluated fresh (and
			// re-included if still needed) on the next Schedule call once the in-flight work finishes.
			continue
		}
		switch it.Kind {
		case KindImage:
			if e.isImageWarm(it.Path, it.Mtime, it.Size, box) {
				continue
			}
		case KindVideo:
			if e.isVideoWarm(it.Path, it.Mtime, it.Size, box) {
				continue
			}
		default:
			continue
		}
		g := priorityGroup(it.Offset, dir, pageSize, window)
		if g <= 4 {
			hasNearWork = true
		}
		scoredItems = append(scoredItems, scored{it, g})
	}
	sort.SliceStable(scoredItems, func(i, j int) bool {
		if scoredItems[i].group != scoredItems[j].group {
			return scoredItems[i].group < scoredItems[j].group
		}
		return abs(scoredItems[i].it.Offset) < abs(scoredItems[j].it.Offset)
	})
	filtered := make([]Item, 0, len(scoredItems))
	for _, s := range scoredItems {
		if s.group == 5 && hasNearWork {
			// Landing vicinity waits for the caret's own window to fully warm first — see the
			// doc comment above and priorityGroup's tier ladder. Dropped here (not just sorted
			// last) so a worker never gets tied up on this low-value work while a fresh Schedule
			// call still has near-cursor work outstanding; it'll be picked up on a later call
			// once hasNearWork goes false (the caret has settled and the window is warm).
			continue
		}
		filtered = append(filtered, s.it)
	}
	e.mu.Lock()
	e.pending = filtered
	e.renderBox = box
	e.cond.Broadcast()
	e.mu.Unlock()
}

// isImageWarm reports whether path's prefetch cache is warm for an image: both the intermediate
// decode tier (HasStill) and, when box is known, the render-payload tier for that exact box
// (HasRender). Shared by Schedule's dedup filter and IsEntryWarm so the two-tier warmness rule
// can't drift between them. The render-payload check uses the same caption-shrunk box runJob
// warms (via the still tier's cached caption, peeked through Cache.StillMeta) so a caption that
// eats into the image's pixel budget can't make an already-decoded item look permanently cold.
func (e *Engine) isImageWarm(path string, mtime, size int64, box *RenderBox) bool {
	if !e.cache.HasStill(path, mtime, size, e.cfg.ImageMaxEdgePx) {
		return false
	}
	if box == nil {
		return true
	}
	shrunkBox := *box
	if caption, ok := e.cache.StillMeta(path, mtime, size, e.cfg.ImageMaxEdgePx); ok {
		shrunkBox.MaxPxH = previewrun.ImageRenderBudgetPxH(box.MaxPxH, box.CellPxH, box.TextWidth, caption)
	}
	return e.cache.HasRender(path, mtime, size, shrunkBox.Proto, shrunkBox.UnicodePlaceholder, shrunkBox.InTmux, shrunkBox.MaxPxW, shrunkBox.MaxPxH)
}

// isVideoWarm is isImageWarm for a video: its grid, its probe and, when box is known, the render
// payload for that box. A video whose grid failed, or whose caption leaves no room for a grid, has
// nothing left to warm.
func (e *Engine) isVideoWarm(path string, mtime, size int64, box *RenderBox) bool {
	cols, rows, maxEdge := e.cfg.VideoThumbCols, e.cfg.VideoThumbRows, e.cfg.VideoMaxEdgePx
	if !e.cache.videoWarm(path, mtime, size, maxEdge, cols, rows) {
		return false
	}
	if box == nil || e.cache.isFailed(videoKey(path, mtime, size, maxEdge, cols, rows)) {
		return true
	}
	caption, ok := e.cache.probeCaption(path, mtime, size)
	if !ok {
		return false
	}
	budgetH, ok := e.videoBudgetPxH(box, caption)
	return !ok || e.cache.HasRender(path, mtime, size, box.Proto, box.UnicodePlaceholder, box.InTmux, box.MaxPxW, budgetH)
}

// videoBudgetPxH is the grid height the preview would use in box for a video with this caption.
func (e *Engine) videoBudgetPxH(box *RenderBox, caption string) (pxH int, ok bool) {
	if !e.cfg.VideoMetadata {
		caption = ""
	}
	return previewrun.VideoThumbBudgetPxH(box.MaxPxH, box.CellPxH, caption)
}

// prefetchNearRadius is the "immediate" cursor band highest non-exact
// priority — a small tuning constant for prefetch ordering, not a resource
// budget, so (like shrinkSixelForTmux's 0.75 retry factor) it stays a local
// const rather than a config field.
const prefetchNearRadius = 2

// priorityGroup buckets an item into Schedule's five-tier ladder: exact caret position, the
// immediate ±prefetchNearRadius neighbors, the two exact PgUp/PgDn landing offsets, the rest of
// the caret's ±window band (biased toward dir), then the vicinity of each landing offset's own
// ±window band.
func priorityGroup(offset, dir, pageSize, window int) int {
	switch {
	case offset == 0:
		return 0
	case abs(offset) <= prefetchNearRadius:
		return 1
	case pageSize > 0 && (offset == pageSize || offset == -pageSize):
		return 2
	case abs(offset) <= window && (dir == 0 || (dir > 0) == (offset > 0)):
		return 3
	case abs(offset) <= window:
		return 4
	default:
		return 5 // landing-band vicinity; only reachable when pageSize > 0,
		// since withinPrefetchRange already excludes everything else
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// withinPrefetchRange reports whether offset falls inside the caret's ±window band or the
// vicinity (±window) of either PgUp/PgDn landing offset (±pageSize). pageSize <= 0 means no
// landing band is predicted, so only the caret's own window applies.
func withinPrefetchRange(offset, window, pageSize int) bool {
	if abs(offset) <= window {
		return true
	}
	return pageSize > 0 && (abs(offset-pageSize) <= window || abs(offset+pageSize) <= window)
}

// ScheduleFromListing builds Items from a panel listing around cursorIdx, biased toward dir.
// Entries outside the caret's ±window band and outside the vicinity of either PgUp/PgDn landing
// offset (±pageSize) are dropped, even if the caller didn't pre-slice entries to that range — the
// range invariant is enforced here so no caller can reintroduce whole-directory prefetch by
// passing an unbounded listing. previewed is the listing the cursor would enter next (empty when
// there is none); its items compete by distance from their own cursor, within ±window of it.
func (e *Engine) ScheduleFromListing(entries []localfs.Entry, cursorIdx, window, dir, pageSize int, box *RenderBox, previewed Listing) {
	items := e.listingItems(Listing{Entries: entries, Cursor: cursorIdx}, window, pageSize)
	items = append(items, e.listingItems(previewed, window, 0)...)
	e.Schedule(items, dir, pageSize, window, box)
}

// Listing is a run of panel rows and the index of the cursor in it.
type Listing struct {
	Entries []localfs.Entry
	Cursor  int
}

// listingItems builds the Items of the media files in l that withinPrefetchRange accepts.
func (e *Engine) listingItems(l Listing, window, pageSize int) []Item {
	entries, cursorIdx := l.Entries, l.Cursor
	if len(entries) == 0 {
		return nil
	}
	if cursorIdx < 0 {
		cursorIdx = 0
	}
	if cursorIdx >= len(entries) {
		cursorIdx = len(entries) - 1
	}
	items := make([]Item, 0, len(entries))
	for i, ent := range entries {
		offset := i - cursorIdx
		if !withinPrefetchRange(offset, window, pageSize) {
			continue
		}
		if ent.Type == localfs.EntryDirectory {
			continue
		}
		path := ent.Path
		var kind Kind
		switch {
		case localfs.IsImagePath(path):
			kind = KindImage
		case localfs.IsVideoPath(path):
			kind = KindVideo
		default:
			continue
		}
		mtime, size := e.resolveMtimeSize(ent)
		items = append(items, Item{
			Path:     path,
			Kind:     kind,
			Offset:   offset,
			Mtime:    mtime,
			Size:     size,
			NeedStat: metaNeedsLiveStat(ent) && !e.hasResolvedMeta(path),
		})
	}
	return items
}

func metaNeedsLiveStat(ent localfs.Entry) bool {
	// A symlink's listing entry describes the link; previews key the cache by its target.
	return ent.ModifiedAt.IsZero() || ent.Size == 0 || ent.Mode&fs.ModeSymlink != 0
}

// resolveMtimeSize returns listing mtime/size, or a previously worker-resolved
// pair. It never stats — unknown metadata is resolved in runJob.
func (e *Engine) resolveMtimeSize(ent localfs.Entry) (mtime, size int64) {
	mtime = ent.ModifiedAt.UnixNano()
	size = ent.Size
	if !metaNeedsLiveStat(ent) {
		return mtime, size
	}
	if m, ok := e.lookupResolvedMeta(ent.Path); ok {
		return m.mtime, m.size
	}
	return mtime, size
}

func (e *Engine) lookupResolvedMeta(path string) (resolvedMtimeSize, bool) {
	if e == nil {
		return resolvedMtimeSize{}, false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	m, ok := e.resolvedMeta[path]
	return m, ok
}

func (e *Engine) hasResolvedMeta(path string) bool {
	_, ok := e.lookupResolvedMeta(path)
	return ok
}

func (e *Engine) storeResolvedMeta(path string, mtime, size int64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.resolvedMeta == nil {
		e.resolvedMeta = make(map[string]resolvedMtimeSize)
	}
	e.resolvedMeta[path] = resolvedMtimeSize{mtime: mtime, size: size}
}

func (e *Engine) liveMtimeSize(it Item) Item {
	if !it.NeedStat {
		return it
	}
	fi, err := ResolveStat(it.Path)
	if err != nil {
		return it
	}
	it.Mtime = fi.ModTime().UnixNano()
	it.Size = fi.Size()
	it.NeedStat = false
	e.storeResolvedMeta(it.Path, it.Mtime, it.Size)
	return it
}

// IsEntryWarm reports whether ent's prefetch cache is currently warm — both the intermediate
// decode tier and the final render-payload tier for the given box (the same check Schedule uses to
// decide whether an item still needs work). It feeds Model.PreviewPrefetchWarm: the icon tint
// (internal/ui/panel_icon_strip.go) and the short preview debounce for warm entries. box == nil means no render box is currently known, so only the decode tier is checked.
func (e *Engine) IsEntryWarm(ent localfs.Entry, box *RenderBox) bool {
	mtime, size := e.resolveMtimeSize(ent)
	switch {
	case localfs.IsImagePath(ent.Path):
		return e.isImageWarm(ent.Path, mtime, size, box)
	case localfs.IsVideoPath(ent.Path):
		return e.isVideoWarm(ent.Path, mtime, size, box)
	default:
		return false
	}
}

func (e *Engine) takeNext() (Item, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for len(e.pending) == 0 {
		select {
		case <-e.ctx.Done():
			return Item{}, false
		default:
		}
		e.cond.Wait()
		if e.ctx.Err() != nil {
			return Item{}, false
		}
	}
	it := e.pending[0]
	e.pending = e.pending[1:]
	return it, true
}

func (e *Engine) worker() {
	defer e.wg.Done()
	for {
		it, ok := e.takeNext()
		if !ok {
			return
		}
		e.runJob(it)
	}
}

func (e *Engine) runJob(it Item) {
	it = e.liveMtimeSize(it)
	ctx := e.ctx
	switch it.Kind {
	case KindImage:
		pngBytes, caption, err := e.cache.LoadStill(ctx, it.Path, it.Mtime, it.Size, e.cfg.ImageMaxEdgePx, func(c context.Context) ([]byte, string, error) {
			return previewrun.DecodeStillMaxEdgePNG(c, it.Path, e.cfg.ImageMaxEdgePx, e.cfg.ImageMetadata)
		})
		if err != nil {
			return
		}
		box := e.currentRenderBox()
		if box == nil {
			return
		}
		// Shrink the render box by the caption's row count exactly like the foreground render
		// path (runImageCtx) does, so this warms the same render-payload cache key the
		// foreground path will actually ask for — see isImageWarm's doc comment.
		budgetH := previewrun.ImageRenderBudgetPxH(box.MaxPxH, box.CellPxH, box.TextWidth, caption)
		e.warmRender(ctx, it, box, budgetH, pngBytes)
	case KindVideo:
		// Even when everything is cached the fingerprint may only now be known, which turns the
		// entry warm (videoWarm), so always let the warm marks refresh.
		defer e.cache.notify()
		cols, rows, maxEdge := e.cfg.VideoThumbCols, e.cfg.VideoThumbRows, e.cfg.VideoMaxEdgePx
		box := e.currentRenderBox()
		if box == nil && e.cache.HasVideo(it.Path, it.Mtime, it.Size, maxEdge, cols, rows) {
			return
		}
		// A failure (unreadable/corrupt video, no duration) is recorded by LoadVideo, so videoWarm
		// reports warm and Schedule stops re-queuing it every reconcile. So is a TypeScript file.
		grid, err := e.cache.LoadVideo(ctx, it.Path, it.Mtime, it.Size, maxEdge, cols, rows, nil, func(c context.Context, notify func(done, total int)) ([]byte, error) {
			if localfs.IsTypeScript(it.Path) {
				return nil, errTypeScript
			}
			raw, _, err := e.cache.LoadProbe(c, it.Path, it.Mtime, it.Size)
			if err != nil {
				return nil, err
			}
			return previewrun.VideoThumbJPEG(c, it.Path, raw, cols, rows, maxEdge, e.cfg.VideoThumbWorkers, notify)
		})
		if err != nil || box == nil {
			return
		}
		_, caption, err := e.cache.LoadProbe(ctx, it.Path, it.Mtime, it.Size)
		if err != nil {
			return
		}
		budgetH, ok := e.videoBudgetPxH(box, caption)
		if !ok {
			return
		}
		e.warmRender(ctx, it, box, budgetH, grid)
	}
}

// errTypeScript is why a .ts file that holds text has no thumbnail grid.
var errTypeScript = errors.New("TypeScript, not video")

// warmRender caches the final payload of raster for box, budgetH high.
func (e *Engine) warmRender(ctx context.Context, it Item, box *RenderBox, budgetH int, raster []byte) {
	_, _, _, _ = e.cache.LoadRender(ctx, it.Path, it.Mtime, it.Size, box.Proto, box.UnicodePlaceholder, box.InTmux, box.MaxPxW, budgetH,
		func(context.Context) ([]byte, int, int, error) {
			return previewrun.EncodeRenderPayload(raster, box.MaxPxW, budgetH, box.Proto, box.UnicodePlaceholder, box.InTmux)
		})
}
