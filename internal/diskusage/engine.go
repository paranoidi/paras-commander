package diskusage

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/fschange"
	"github.com/paranoidi/paras-commander/internal/fswalk"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

type scanJob struct {
	childAbs       []string
	ignore         ShouldIgnoreFolder
	sourcePanel    int // 0=left, 1=right; matches ui.PrimaryPanel / ui.SecondaryPanel.
	listingVolGate ListingVolumeGate
	// origin, when set, is the directory childAbs lists: its unlisted children are walked too,
	// and its own total is cached once every child is.
	origin string
	// enqueuedAt is when the job was queued; SizePendingDue measures the pending marker delay
	// from it.
	enqueuedAt time.Time
	// background marks work nobody asked for (refresh scans): while a job shares the root's
	// volume its walk is paced, not just limited to one worker.
	background bool
}

// anyPanel is the sourcePanel of a refresh scan: it is pending in every panel.
const anyPanel = -2

// forPanel reports whether work started from sourcePanel shows as pending in panelID.
func forPanel(sourcePanel, panelID int) bool {
	return sourcePanel == panelID || sourcePanel == anyPanel
}

// maxTouchedRewalks bounds how often a walk root changed by applied filesystem changes is walked
// again before its result is merged anyway.
const maxTouchedRewalks = 3

// Engine tracks cached subtree sizes and runs sequential subtree walks keyed by listing children.
type Engine struct {
	mu sync.RWMutex

	cache      pathMap[int64]
	fileCounts pathMap[int64]
	// excluded records absPaths ScanExcluded has already determined would not be descended into,
	// so render-path callers (pathImpact) can check IsKnownExcluded instead of re-Stat'ing on
	// every frame. Populated by DirectoriesNeedingScan's background pass (see MarkExcluded).
	// ponytail: keyed by path only, not by the listingDev/descendIntoMountPoints context that
	// produced it — a path selected under two panels with different listing devices, or a
	// descend_into_mount_points toggle mid-session, can leave a stale entry. Revisit only if
	// that's ever actually reported; the cost is a wrong pending/excluded display hint, never
	// incorrect byte totals for anything that gets scanned.
	excluded pathMap[bool]
	// index links the keys of cache, fileCounts and excluded into a trie (guarded by mu), so a
	// directory rename or removal finds its subtree's keys without scanning the whole cache.
	index *keyIndex
	// activeWalkRoots maps an in-flight walk root to the panel that started that subtree scan.
	activeWalkRoots map[string]int
	// refreshPending holds dirty paths whose size was dropped from their cached ancestors and is
	// not walked back yet. Whichever walk next merges such a path, or a root above it, moves that
	// root's cached ancestors by its change in total (addRefreshedLocked); other walks leave
	// ancestors alone.
	refreshPending map[string]bool
	// touchedWalkRoots marks active walk roots that applied filesystem changes overlapped while
	// they were walked: the walk may hold sizes from before the change, so it is walked again.
	touchedWalkRoots map[string]bool

	updates chan struct{}

	// events carries subtree-complete and job-finished notifications for idle-sort UX etc.
	events chan Event

	// gen increments on each dequeued scan session and on Abort; planner compares against the
	// generation it started with to drop stale walk results.
	gen atomic.Uint64

	// cacheVersion increments on every cache mutation, so callers can cheaply detect whether
	// cached results changed since they last checked (e.g. to skip a redundant recheck).
	cacheVersion atomic.Uint64

	jobMu   sync.Mutex
	jobCond *sync.Cond
	queue   []scanJob
	// curJobRoots lists top-level roots of the job currently processed by the worker that are
	// not finished yet (walk not completed). Nil when idle between jobs.
	curJobRoots map[string]struct{}
	// curJobSourcePanel is the panel that queued the current job (valid while curJobRoots != nil).
	curJobSourcePanel int
	// curJobOrigin is the origin of the current job ("" when none), pending until the job ends.
	curJobOrigin string
	// curJob is the job the worker is processing (valid while curJobRoots != nil), kept so
	// StartPriorityScan can requeue its unfinished roots after preempting it.
	curJob scanJob

	// runPlannerHook, when non-nil (tests only), replaces runPlanner in the worker.
	runPlannerHook func(sess uint64, childAbs []string, shouldIgnore ShouldIgnoreFolder, sourcePanel int)

	// walkReadDir, when non-nil (tests only), replaces ReadDirInfos inside WalkFolder.
	walkReadDir ReadDir

	// sessionCancel cancels the WalkFolder context of the job the worker is processing.
	// Stored under jobMu; nil when the worker is idle between jobs.
	sessionCancel context.CancelFunc

	// workerBusy is true while the worker is executing a dequeued scan job (runPlanner or hook).
	workerBusy atomic.Bool

	// sizerMatch and sizer total paths that are not walked on disk (SetSubtreeSizer); set
	// once before the first scan. sizedEpoch counts ForgetSized calls, so a sizer query that
	// raced one is not cached.
	sizerMatch func(path string) bool
	sizer      SubtreeSizer
	sizedEpoch atomic.Uint64
	// sizedKeys are the cache keys the sizer filled (guarded by mu), so ForgetSized drops them
	// without sweeping the whole cache.
	sizedKeys map[string]struct{}

	// pendingMarkerDelayMS is [panels].pending_marker_delay_ms (SetPendingMarkerDelayMS). Atomic
	// because queueRefresh arms the reveal from applyLoop, not the UI goroutine.
	pendingMarkerDelayMS atomic.Int64

	// fsWalk configures adaptive concurrent subdirectory walks in WalkFolder.
	fsWalk fswalk.Params

	// refreshIgnore and refreshDescend configure refresh scans of dirty paths (SetRefreshIgnore);
	// guarded by jobMu.
	refreshIgnore  ShouldIgnoreFolder
	refreshDescend bool

	// contended reports whether a path shares a volume with a running job (SetVolumeContention);
	// nil means never. Guarded by jobMu.
	contended func(path string) bool

	// applyMu guards pending, the filesystem change batches Apply queued for applyLoop.
	applyMu   sync.Mutex
	pending   [][]fschange.Change
	applyWake chan struct{}
	// applyQueued and applyDone count batches queued and applied, so tests can wait for a pass.
	applyQueued atomic.Uint64
	applyDone   atomic.Uint64
	// sweptKeys counts the keys visited by applied directory renames and removals (tests).
	sweptKeys atomic.Uint64
	// lockBudget is how long a write pass (applyBatches, walkAndMerge) holds mu before it yields.
	lockBudget time.Duration
}

// New returns an engine with the same default walk settings as config.Default().
func New() *Engine {
	return NewWithAdaptiveIO(config.Default().AdaptiveIO)
}

// NewWithAdaptiveIO creates an engine using adaptive walk params from config.
func NewWithAdaptiveIO(cfg config.AdaptiveIOConfig) *Engine {
	idx := newKeyIndex()
	e := &Engine{
		cache:            newPathMap[int64](idx),
		fileCounts:       newPathMap[int64](idx),
		excluded:         newPathMap[bool](idx),
		index:            idx,
		lockBudget:       config.DiskUsageLockBudget,
		activeWalkRoots:  make(map[string]int),
		touchedWalkRoots: make(map[string]bool),
		refreshPending:   make(map[string]bool),
		sizedKeys:        make(map[string]struct{}),
		updates:          make(chan struct{}, 1),
		events:           make(chan Event, 256),
		applyWake:        make(chan struct{}, 1),
		fsWalk:           cfg.Params(),
	}
	e.pendingMarkerDelayMS.Store(config.DefaultPendingMarkerDelayMS)
	// Start at 1 so a caller's zero-value "last checked version" never matches a live engine's
	// version, forcing that caller's first check to actually run.
	e.cacheVersion.Store(1)
	e.jobCond = sync.NewCond(&e.jobMu)
	go e.workerLoop()
	go e.applyLoop()
	return e
}

func (e *Engine) workerLoop() {
	for {
		e.jobMu.Lock()
		for len(e.queue) == 0 {
			e.jobCond.Wait()
		}
		job := e.queue[0]
		e.queue = e.queue[1:]
		roots := make(map[string]struct{}, len(job.childAbs))
		for _, raw := range job.childAbs {
			roots[raw] = struct{}{}
		}
		e.curJobRoots = roots
		e.curJobSourcePanel = job.sourcePanel
		e.curJobOrigin = job.origin
		e.curJob = job
		sess := e.gen.Add(1)
		ctx, cancel := context.WithCancel(context.Background())
		e.sessionCancel = cancel
		// Flip busy under jobMu so DiskScanBusy never observes "queue empty, worker idle"
		// between the pop and the start of the walk.
		e.workerBusy.Store(true)
		e.jobMu.Unlock()

		func() {
			defer func() {
				cancel()
				e.jobMu.Lock()
				e.curJobRoots = nil
				e.curJobSourcePanel = -1
				e.curJobOrigin = ""
				e.sessionCancel = nil
				e.jobMu.Unlock()
			}()
			defer e.workerBusy.Store(false)

			gate := job.listingVolGate
			if gate.FromRoot && len(job.childAbs) == 1 {
				gate.RefDev, gate.Valid = pathStatDevice(pathloc.Clean(job.childAbs[0]))
			}
			combined := ComposeListingVolumeIgnore(job.ignore, gate)
			if e.runPlannerHook != nil {
				e.runPlannerHook(sess, job.childAbs, combined, job.sourcePanel)
			} else {
				e.runPlanner(ctx, sess, job.childAbs, combined, job.sourcePanel, job.origin, job.background)
			}
		}()
	}
}

// Updates notifies the UI that cache or pending scans changed (coalesced).
func (e *Engine) Updates() <-chan struct{} {
	return e.updates
}

// Events returns structured disk-scan notifications (subtree indexed, job finished).
func (e *Engine) Events() <-chan Event {
	return e.events
}

func (e *Engine) poke() {
	select {
	case e.updates <- struct{}{}:
	default:
	}
}

func (e *Engine) signalJobFinished(sess uint64) {
	e.jobMu.Lock()
	empty := len(e.queue) == 0
	e.jobMu.Unlock()
	select {
	case e.events <- Event{Kind: EventJobFinished, Generation: sess, QueueEmpty: empty}:
	default:
	}
}

func (e *Engine) signalSubtreeIndexed(sess uint64, rootAbs string, sourcePanel int) {
	select {
	case e.events <- Event{
		Kind:        EventSubtreeIndexed,
		Generation:  sess,
		RootAbs:     pathloc.Clean(rootAbs),
		SourcePanel: sourcePanel,
	}:
	default:
	}
}

// DiskScanBusy reports whether a scan job is queued or subtree walks are still in progress.
// It is independent of the current panel or directory listing.
func (e *Engine) DiskScanBusy() bool {
	if e == nil {
		return false
	}
	e.jobMu.Lock()
	queued := len(e.queue)
	busy := e.workerBusy.Load()
	e.jobMu.Unlock()
	if busy {
		return true
	}
	e.mu.RLock()
	activeN := len(e.activeWalkRoots)
	e.mu.RUnlock()
	return queued > 0 || activeN > 0
}

// pathIsOrUnder reports whether child is root or a strict descendant of root (path segments).
func pathIsOrUnder(child, root string) bool {
	return isOrUnderClean(pathloc.Clean(child), pathloc.Clean(root))
}

// isOrUnderClean is pathIsOrUnder for two paths that are already pathloc.Clean'd, without the
// per-call cleaning and concatenation (the size column calls it for every root on every repaint).
func isOrUnderClean(c, r string) bool {
	return c == r || (len(c) > len(r) && c[len(r)] == filepath.Separator && strings.HasPrefix(c, r))
}

// cleanKeys returns a pathloc.Clean'd copy of paths, so queued jobs hold the keys the walk caches
// under and pendingSince matches them without cleaning.
func cleanKeys(paths []string) []string {
	out := make([]string, len(paths))
	for i, raw := range paths {
		out[i] = pathloc.Clean(raw)
	}
	return out
}

// PendingForPanel reports whether childAbs should show the disk-scan folder tint for the given
// panel (ui.PrimaryPanel=0, ui.SecondaryPanel=1): queued for that panel, walking for that panel, or
// under such a root. Scans started from another panel do not affect this panel's tint.
func (e *Engine) PendingForPanel(childAbs string, panelID int) bool {
	_, ok := e.pendingSince(childAbs, panelID)
	return ok
}

// SetPendingMarkerDelayMS sets how long a scan must be pending before SizePendingDue reports it:
// -1 never, 0 immediately, N > 0 after N ms. Safe at any time (config reload).
func (e *Engine) SetPendingMarkerDelayMS(ms int) {
	if e != nil {
		e.pendingMarkerDelayMS.Store(int64(ms))
	}
}

// SizePendingDue reports whether absPath's size column should show the pending marker for the
// panel: PendingForPanel, and the matching job has been waiting at least the marker delay. The
// folder tint is not delayed (PendingForPanel).
func (e *Engine) SizePendingDue(absPath string, panelID int) bool {
	if e == nil {
		return false
	}
	ms := e.pendingMarkerDelayMS.Load()
	if ms < 0 {
		return false
	}
	// A cached size is what the row shows; skip the scan lookup (one per row per repaint).
	if _, cached := e.Size(absPath); cached {
		return false
	}
	since, ok := e.pendingSince(absPath, panelID)
	return ok && time.Since(since) >= time.Duration(ms)*time.Millisecond
}

// pendingSince is PendingForPanel plus the enqueue time of the job that makes childAbs pending.
func (e *Engine) pendingSince(childAbs string, panelID int) (time.Time, bool) {
	if e == nil {
		return time.Time{}, false
	}
	c := pathloc.Clean(childAbs)

	e.mu.RLock()
	for r, pan := range e.activeWalkRoots {
		if forPanel(pan, panelID) && isOrUnderClean(c, r) {
			e.mu.RUnlock()
			// The walk root belongs to the current job; take its time under jobMu, not mu.
			e.jobMu.Lock()
			defer e.jobMu.Unlock()
			return e.curJob.enqueuedAt, true
		}
	}
	e.mu.RUnlock()

	e.jobMu.Lock()
	defer e.jobMu.Unlock()
	for _, j := range e.queue {
		if !forPanel(j.sourcePanel, panelID) {
			continue
		}
		if j.origin != "" && c == j.origin {
			return j.enqueuedAt, true
		}
		for _, r := range j.childAbs { // clean: see cleanKeys
			if isOrUnderClean(c, r) {
				return j.enqueuedAt, true
			}
		}
	}
	if e.curJobRoots != nil && forPanel(e.curJobSourcePanel, panelID) {
		if e.curJobOrigin != "" && c == e.curJobOrigin {
			return e.curJob.enqueuedAt, true
		}
		for r := range e.curJobRoots {
			if isOrUnderClean(c, r) {
				return e.curJob.enqueuedAt, true
			}
		}
	}
	return time.Time{}, false
}

func (e *Engine) finishCurJobRoot(abs string) {
	if e == nil {
		return
	}
	p := pathloc.Clean(abs)
	e.jobMu.Lock()
	if e.curJobRoots != nil {
		delete(e.curJobRoots, p)
	}
	e.jobMu.Unlock()
}

// CacheVersion returns a counter incremented on every cache mutation, so callers can cheaply
// detect whether cached results changed since they last checked.
func (e *Engine) CacheVersion() uint64 {
	return e.cacheVersion.Load()
}

// Size returns cached subtree or file aggregate if present for absPath.
func (e *Engine) Size(absPath string) (int64, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	n, ok := e.cache.Get(pathloc.Clean(absPath))
	return n, ok
}

// ByteSize and PendingForPanel implement ui.DiskUsagePainter for the render layer.
func (e *Engine) ByteSize(absPath string) (int64, bool) {
	return e.Size(absPath)
}

// SetSize records an externally computed subtree total (e.g. a copy job's counting walk), writing
// byte size and file count together the same way a walk does so FileCount stays consistent.
func (e *Engine) SetSize(absPath string, files int, bytes int64) {
	if e == nil {
		return
	}
	p := pathloc.Clean(absPath)
	e.mu.Lock()
	e.cache.Set(p, bytes)
	e.fileCounts.Set(p, int64(files))
	e.cacheVersion.Add(1)
	e.mu.Unlock()
	e.poke()
}

// FileCount returns cached recursive file count for absPath when present.
func (e *Engine) FileCount(absPath string) (int64, bool) {
	if e == nil {
		return 0, false
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	n, ok := e.fileCounts.Get(pathloc.Clean(absPath))
	return n, ok
}

// DiskScanExcluded implements ui.DiskUsagePainter. It Stat's absPath — callers on a hot path
// covering many paths (e.g. a render loop over a large selection) should prefer IsKnownExcluded
// plus a background pass that calls MarkExcluded, rather than calling this per path inline.
func (e *Engine) DiskScanExcluded(absPath string, descendIntoMountPoints bool, listingDev uint64, listingDevValid bool, goduIgnore func(string) bool) bool {
	if e == nil || e.sized(pathloc.Clean(absPath)) {
		return false
	}
	var gi ShouldIgnoreFolder
	if goduIgnore != nil {
		gi = goduIgnore
	}
	return ScanExcluded(absPath, descendIntoMountPoints, listingDev, listingDevValid, gi)
}

// MarkExcluded records that absPath was determined excluded from disk-usage scanning (by a
// background DirectoriesNeedingScan pass), so IsKnownExcluded can answer without a Stat.
func (e *Engine) MarkExcluded(absPath string) {
	if e == nil {
		return
	}
	e.mu.Lock()
	e.excluded.Set(pathloc.Clean(absPath), true)
	e.mu.Unlock()
}

// IsKnownExcluded reports whether absPath was previously found excluded via MarkExcluded.
// O(1), no filesystem access — unlike DiskScanExcluded, safe to call on a render hot path.
func (e *Engine) IsKnownExcluded(absPath string) bool {
	if e == nil {
		return false
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.excluded.Val(pathloc.Clean(absPath))
}

// nestedInOther reports whether a strict ancestor of p is a key of m.
func nestedInOther[V any](p string, m map[string]V) bool {
	parent := pathloc.Dir(p)
	if parent == p {
		return false
	}
	_, ok := nearestAncestor(parent, m)
	return ok
}

// ancestorDelta is a pending change to one ancestor's cached total.
type ancestorDelta struct{ bytes, files int64 }

// ancestorDeltas accumulates changes per ancestor path, so a tree leaving one ancestor and
// entering another sharing it nets out before any total is clamped.
type ancestorDeltas map[string]ancestorDelta

// addAncestorDeltasLocked adds sign × the cached size and file count of sizeKey to every cached
// strict ancestor of at. Walks skip excluded trees, so the climb stops at an excluded ancestor:
// totals above it never held at. An excluded or uncached sizeKey adds nothing. Caller holds e.mu.
func (e *Engine) addAncestorDeltasLocked(d ancestorDeltas, sizeKey, at string, sign int64) {
	bytes, ok := e.cache.Get(sizeKey)
	if !ok || e.excluded.Val(sizeKey) {
		return
	}
	files := e.fileCounts.Val(sizeKey)
	for a := at; ; {
		parent := pathloc.Dir(a)
		if parent == a || e.excluded.Val(parent) {
			return
		}
		a = parent
		if e.cache.Has(a) {
			v := d[a]
			d[a] = ancestorDelta{v.bytes + sign*bytes, v.files + sign*files}
		}
	}
}

// applyAncestorDeltasLocked writes d into the cache, clamping at zero: an ancestor scanned before
// a descendant grew can hold less than that descendant does now. Caller holds e.mu.
func (e *Engine) applyAncestorDeltasLocked(d ancestorDeltas) {
	for a, v := range d {
		e.cache.Set(a, max(e.cache.Val(a)+v.bytes, 0))
		if n, ok := e.fileCounts.Get(a); ok {
			e.fileCounts.Set(a, max(n+v.files, 0))
		}
	}
}

// nearestAncestor returns k or the closest of its ancestors (cache keys are clean) present in m.
func nearestAncestor[V any](k string, m map[string]V) (string, bool) {
	for p := k; ; {
		if _, ok := m[p]; ok {
			return p, true
		}
		parent := pathloc.Dir(p)
		if parent == p {
			return "", false
		}
		p = parent
	}
}

// InvalidateRoots drops the cached size, file count and exclusion mark of each path itself,
// leaving descendants cached. O(len(paths)), so it is cheap enough for the UI goroutine. A rescan of each root overwrites its descendants anyway.
func (e *Engine) InvalidateRoots(paths []string) {
	if e == nil || len(paths) == 0 {
		return
	}
	e.mu.Lock()
	for _, raw := range paths {
		k := pathloc.Clean(raw)
		e.cache.Delete(k)
		e.fileCounts.Delete(k)
		e.excluded.Delete(k)
	}
	e.cacheVersion.Add(1)
	e.mu.Unlock()
	e.poke()
}

// ClearCache aborts in-flight scans and removes all cached subtree sizes.
func (e *Engine) ClearCache() {
	if e == nil {
		return
	}
	e.Abort()
	e.mu.Lock()
	e.cache.Clear()
	e.fileCounts.Clear()
	e.excluded.Clear()
	clear(e.refreshPending)
	clear(e.sizedKeys)
	e.cacheVersion.Add(1)
	e.mu.Unlock()
	e.poke()
}

// Abort invalidates in-flight scan work; results from walks already running are dropped if they finish after this bump.
func (e *Engine) Abort() {
	e.gen.Add(1)

	e.jobMu.Lock()
	e.queue = nil
	e.curJobRoots = nil
	e.curJobSourcePanel = -1
	cancel := e.sessionCancel
	e.jobMu.Unlock()
	e.jobCond.Broadcast()
	if cancel != nil {
		cancel()
	}

	e.mu.Lock()
	clear(e.activeWalkRoots)
	clear(e.touchedWalkRoots)
	e.mu.Unlock()

	e.poke()
}

// StartScanFromListing walks each path in childAbs sequentially in two passes (unknown subtree keys first, then refreshes known keys).
//
// Caller supplies absolute pathloc.Clean child paths consistent with filesystem listing Paths.
// sourcePanel is the panel that initiated the scan (same values as ui.PrimaryPanel / ui.SecondaryPanel).
func (e *Engine) StartScanFromListing(childAbs []string, shouldIgnore ShouldIgnoreFolder, sourcePanel int, volGate ListingVolumeGate) {
	e.enqueue(scanJob{childAbs: childAbs, ignore: shouldIgnore, sourcePanel: sourcePanel, listingVolGate: volGate})
}

// StartScanFromDirectory is StartScanFromListing for childAbs listed from origin. Children
// missing from childAbs (e.g. dotfiles hidden in the panel) are walked too, so once every child
// is walked the origin's own total is cached and shows on its row in the parent listing.
func (e *Engine) StartScanFromDirectory(origin string, childAbs []string, shouldIgnore ShouldIgnoreFolder, sourcePanel int, volGate ListingVolumeGate) {
	e.enqueue(scanJob{childAbs: childAbs, ignore: shouldIgnore, sourcePanel: sourcePanel, listingVolGate: volGate, origin: pathloc.Clean(origin)})
}

func (e *Engine) enqueue(job scanJob) {
	if e == nil {
		return
	}
	e.jobMu.Lock()
	e.pushLocked(true, job)
	e.jobMu.Unlock()
}

// pushLocked queues jobs, in order, ahead of everything queued (front) or behind it. Their roots
// are cleaned and a job without an enqueue time is stamped now (a requeued job keeps its own). It
// wakes the worker and arms the pending marker reveal once for the push. Caller holds jobMu.
func (e *Engine) pushLocked(front bool, jobs ...scanJob) {
	now := time.Now()
	for i := range jobs {
		jobs[i].childAbs = cleanKeys(jobs[i].childAbs)
		if jobs[i].enqueuedAt.IsZero() {
			jobs[i].enqueuedAt = now
		}
	}
	if front {
		e.queue = append(jobs, e.queue...)
	} else {
		e.queue = append(e.queue, jobs...)
	}
	e.jobCond.Signal()
	e.armPendingReveal()
}

// armPendingReveal pokes Updates once the pending marker delay has passed, so the spinner-driven
// poll repaints the size column even when the walk delivers no cache update meanwhile. A fire
// after the scan has finished is skipped; each push arms its own timer because a later job needs
// its own reveal.
func (e *Engine) armPendingReveal() {
	if d := time.Duration(e.pendingMarkerDelayMS.Load()) * time.Millisecond; d > 0 {
		time.AfterFunc(d, func() {
			if e.DiskScanBusy() {
				e.poke()
			}
		})
	}
}

// StartPriorityScan is StartScanFromListing for scans the user is actively waiting on (e.g. the
// delete confirmation's size summary): it preempts the job the worker is running, so the
// priority job runs next, and requeues that job's unfinished roots right after it. The root
// that was mid-walk is walked again from scratch.
func (e *Engine) StartPriorityScan(childAbs []string, shouldIgnore ShouldIgnoreFolder, sourcePanel int, volGate ListingVolumeGate) {
	if e == nil {
		return
	}
	jobs := []scanJob{{childAbs: childAbs, ignore: shouldIgnore, sourcePanel: sourcePanel, listingVolGate: volGate}}
	var cancel context.CancelFunc
	e.jobMu.Lock()
	if len(e.curJobRoots) > 0 {
		rest := e.curJob
		rest.childAbs = nil
		for _, raw := range e.curJob.childAbs {
			if _, ok := e.curJobRoots[raw]; ok {
				rest.childAbs = append(rest.childAbs, raw)
			}
		}
		jobs = append(jobs, rest)
		// Bump gen before cancel so the preempted planner drops its partial walk instead of
		// caching truncated sizes.
		e.gen.Add(1)
		cancel = e.sessionCancel
	}
	e.pushLocked(true, jobs...)
	e.jobMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (e *Engine) runPlanner(ctx context.Context, sess uint64, childAbs []string, shouldIgnore ShouldIgnoreFolder, sourcePanel int, origin string, background bool) {
	originComplete := false
	if origin != "" && !e.sized(origin) {
		childAbs, originComplete = withUnlistedChildren(origin, childAbs)
	}
	// finish caches the origin's total, from its walked children or from the sizer.
	finish := func(walked []string) {
		if e.gen.Load() != sess {
			return
		}
		switch {
		case originComplete:
			e.cacheOriginTotal(origin, walked)
		case origin != "" && e.sized(origin):
			if e.cacheSized(ctx, sess, origin) {
				e.poke()
			}
		}
		e.signalJobFinished(sess)
	}
	if len(childAbs) == 0 {
		finish(nil)
		return
	}

	type stage struct {
		path string
	}

	passUnknown := []stage{}
	passKnown := []stage{}

	e.mu.RLock()
	for _, raw := range childAbs {
		p := pathloc.Clean(raw)
		if e.cache.Has(p) {
			if e.fileCounts.Has(p) {
				passKnown = append(passKnown, stage{path: p})
				continue
			}
		}
		passUnknown = append(passUnknown, stage{path: p})
	}
	e.mu.RUnlock()

	passes := [][]stage{passUnknown, passKnown}

	e.classifyListingExclusions(childAbs, shouldIgnore)
	walkIgnore := e.markingIgnore(shouldIgnore)

	// walked lists the children whose totals this job cached; a child gone before its walk
	// counts as nothing toward the origin's total.
	walked := make([]string, 0, len(childAbs))
	for _, grp := range passes {
		for _, job := range grp {
			if e.gen.Load() != sess || ctx.Err() != nil {
				return
			}

			jobPath := pathloc.Clean(job.path)

			e.mu.Lock()
			e.activeWalkRoots[jobPath] = sourcePanel
			delete(e.touchedWalkRoots, jobPath)
			e.mu.Unlock()
			e.poke()

			if e.sized(jobPath) {
				ok := e.cacheSized(ctx, sess, jobPath)
				e.mu.Lock()
				delete(e.activeWalkRoots, jobPath)
				e.mu.Unlock()
				e.finishCurJobRoot(jobPath)
				if ok {
					walked = append(walked, jobPath)
					e.signalSubtreeIndexed(sess, jobPath, sourcePanel)
				}
				e.poke()
				continue
			}

			fi, err := os.Stat(jobPath)
			if err != nil {
				e.mu.Lock()
				delete(e.activeWalkRoots, jobPath)
				e.takeRefreshPendingLocked(jobPath) // gone: its removal already left ancestors right
				e.mu.Unlock()
				e.finishCurJobRoot(jobPath)
				e.poke()
				continue
			}
			if !fi.IsDir() {
				if e.gen.Load() != sess {
					e.mu.Lock()
					delete(e.activeWalkRoots, jobPath)
					e.mu.Unlock()
					e.finishCurJobRoot(jobPath)
					e.poke()
					continue
				}
				e.mu.Lock()
				if e.takeRefreshPendingLocked(jobPath) {
					e.addRefreshedLocked(jobPath, fi.Size(), 1)
				}
				e.cache.Set(jobPath, fi.Size())
				e.fileCounts.Set(jobPath, 1)
				e.cacheVersion.Add(1)
				delete(e.activeWalkRoots, jobPath)
				e.mu.Unlock()
				e.finishCurJobRoot(jobPath)
				walked = append(walked, jobPath)
				e.signalSubtreeIndexed(sess, jobPath, sourcePanel)
				e.poke()
				continue
			}

			e.jobMu.Lock()
			contended := e.contended
			e.jobMu.Unlock()
			if !e.walkAndMerge(ctx, sess, jobPath, walkIgnore, contended, background) {
				e.mu.Lock()
				delete(e.activeWalkRoots, jobPath)
				e.mu.Unlock()
				e.finishCurJobRoot(jobPath)
				e.poke()
				return
			}
			e.mu.Lock()
			delete(e.activeWalkRoots, jobPath)
			e.mu.Unlock()

			e.finishCurJobRoot(jobPath)
			walked = append(walked, jobPath)
			e.signalSubtreeIndexed(sess, jobPath, sourcePanel)
			e.poke()
		}
	}
	finish(walked)
}

// withUnlistedChildren appends origin's children missing from childAbs. complete is false when
// origin could not be read, so its total would be a guess.
func withUnlistedChildren(origin string, childAbs []string) (all []string, complete bool) {
	entries, err := os.ReadDir(origin)
	if err != nil {
		return childAbs, false
	}
	listed := make(map[string]struct{}, len(childAbs))
	for _, raw := range childAbs {
		listed[pathloc.Clean(raw)] = struct{}{}
	}
	all = childAbs
	for _, entry := range entries {
		p := filepath.Join(origin, entry.Name()) //nolint:forbidigo // an entry of origin read from disk by os.ReadDir
		if _, ok := listed[p]; !ok {
			all = append(all, p)
		}
	}
	return all, true
}

// cacheOriginTotal caches origin's total as the sum of its walked direct children's totals.
func (e *Engine) cacheOriginTotal(origin string, walked []string) {
	var bytes, files int64
	e.mu.Lock()
	for _, p := range walked {
		if pathloc.Dir(p) != origin {
			continue
		}
		bytes += e.cache.Val(p)
		files += e.fileCounts.Val(p)
	}
	e.cache.Set(origin, bytes)
	e.fileCounts.Set(origin, files)
	e.cacheVersion.Add(1)
	e.mu.Unlock()
	e.poke()
}

// walkAndMerge walks the directory jobPath and merges every node's size and file count into the
// cache in chunks. When applied filesystem changes touch the root mid-walk or mid-merge, the walk
// may hold sizes from before them, so it starts over (up to maxTouchedRewalks times). When a
// dirty path pending refresh is at or under the root, the root's cached ancestors move by its
// change in total as the root's own key is written. False when the session went stale.
// mergeClockStride is how many keys walkAndMerge writes between lock-budget clock checks.
const mergeClockStride = 256

func (e *Engine) walkAndMerge(ctx context.Context, sess uint64, jobPath string, walkIgnore ShouldIgnoreFolder, contended func(string) bool, background bool) bool {
	// A root on a volume a job is using walks with one worker; a background walk also sleeps
	// between slices (pacedReadDir) until the job ends. Decided once per root.
	walkParams, readDir := e.fsWalk, e.walkReadDir
	if contended != nil && contended(jobPath) {
		walkParams.InitialWorkers, walkParams.MaxWorkers = 1, 1
		if background {
			if readDir == nil {
				readDir = ReadDirInfos
			}
			readDir = pacedReadDir(ctx, jobPath, contended, readDir)
		}
	}
walk:
	for rewalks := 0; ; rewalks++ {
		tree := WalkFolder(ctx, jobPath, readDir, walkIgnore, nil, walkParams)
		if e.gen.Load() != sess {
			return false
		}
		merged := map[string]int64{}
		FlattenSizes(tree, merged)
		mergedFiles := map[string]int64{}
		FlattenFileCounts(tree, mergedFiles)
		keys := make([]string, 0, len(merged))
		for k := range merged {
			keys = append(keys, k)
		}
		// The merge yields mu once held past lockBudget, checking the clock every
		// mergeClockStride keys, so UI readers never wait on a whole large walk.
		for i := 0; i < len(keys); {
			if e.gen.Load() != sess {
				return false
			}
			e.mu.Lock()
			if e.touchedWalkRoots[jobPath] && rewalks < maxTouchedRewalks {
				delete(e.touchedWalkRoots, jobPath)
				e.mu.Unlock()
				continue walk
			}
			held, start := time.Now(), i
			for ; i < len(keys); i++ {
				if i > start && i%mergeClockStride == 0 && time.Since(held) > e.lockBudget {
					break
				}
				k := keys[i]
				if k == jobPath && e.takeRefreshPendingLocked(jobPath) {
					e.addRefreshedLocked(jobPath, merged[k], mergedFiles[k])
				}
				e.cache.Set(k, merged[k])
				if fc, ok := mergedFiles[k]; ok {
					e.fileCounts.Set(k, fc)
				}
			}
			e.cacheVersion.Add(1)
			e.mu.Unlock()
		}
		return e.gen.Load() == sess
	}
}

// takeRefreshPendingLocked clears every pending refresh at or under root and reports whether
// there was one. Caller holds e.mu.
func (e *Engine) takeRefreshPendingLocked(root string) bool {
	found := false
	for p := range e.refreshPending {
		if pathIsOrUnder(p, root) {
			delete(e.refreshPending, p)
			found = true
		}
	}
	return found
}

// addRefreshedLocked moves root's cached ancestors by the change from root's cached total to the
// freshly walked one, just before that is written. A dirty path was dropped, so the ancestors of
// a root at or above it regain what the walk found there. Caller holds e.mu.
func (e *Engine) addRefreshedLocked(root string, bytes, files int64) {
	if e.excluded.Val(root) {
		return
	}
	if d := (ancestorDelta{bytes - e.cache.Val(root), files - e.fileCounts.Val(root)}); d != (ancestorDelta{}) {
		e.growAncestorsLocked(root, d, ancestorDelta{bytes, files})
	}
}

// classifyListingExclusions records scan-root paths that the ignore/volume gate would skip,
// so panel paint can use IsKnownExcluded without Stat'ing.
func (e *Engine) classifyListingExclusions(childAbs []string, shouldIgnore ShouldIgnoreFolder) {
	if e == nil || shouldIgnore == nil {
		return
	}
	for _, raw := range childAbs {
		p := pathloc.Clean(raw)
		if !e.sized(p) && shouldIgnore(p) {
			e.MarkExcluded(p)
		}
	}
}

func (e *Engine) markingIgnore(base ShouldIgnoreFolder) ShouldIgnoreFolder {
	if base == nil {
		return nil
	}
	return func(abs string) bool {
		if !base(abs) {
			return false
		}
		e.MarkExcluded(abs)
		return true
	}
}
