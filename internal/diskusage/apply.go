package diskusage

import (
	"time"

	"github.com/paranoidi/paras-commander/internal/fschange"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

// Apply queues a batch of filesystem changes (fschange.Sink). It only appends under a small lock,
// so job workers and the UI goroutine can call it freely; the engine's apply goroutine applies
// everything queued in one pass, in order, and the next pass takes whatever arrived meanwhile.
func (e *Engine) Apply(batch []fschange.Change) {
	if e == nil || len(batch) == 0 {
		return
	}
	e.applyMu.Lock()
	e.pending = append(e.pending, batch)
	e.applyQueued.Add(1)
	e.applyMu.Unlock()
	select {
	case e.applyWake <- struct{}{}:
	default:
	}
}

func (e *Engine) applyLoop() {
	for range e.applyWake {
		e.applyMu.Lock()
		batches := e.pending
		e.pending = nil
		e.applyMu.Unlock()
		if len(batches) == 0 {
			continue
		}
		e.applyBatches(batches)
		e.applyDone.Add(uint64(len(batches)))
	}
}

// applyIdle reports whether every queued batch has been applied (tests).
func (e *Engine) applyIdle() bool {
	return e.applyDone.Load() == e.applyQueued.Load()
}

// applyBatches applies batches in order under e.mu. Renames and removals collect into a sweep
// group so a burst (a merge move's children) is rewritten in one pass; the group is flushed
// before any change that touches a path in it, so ordering between overlapping changes is kept.
// Creations apply at once: their ancestor deltas are additive. A rename from an uncached path
// (an arrival) applies after the rest of its batch has landed, since the batch's renames are
// simultaneous and the arrival may replace one of their sources.
//
// A long backlog must not freeze readers (the UI reads the cache under e.mu.RLock), so once e.mu
// has been held longer than e.lockBudget the lock is released and retaken at the top of the
// next batch. That is the only place it yields: g is flushed first, because walks also write the
// cache under e.mu and must never see (or write into) keys that a half-applied group is about
// to move or drop.
func (e *Engine) applyBatches(batches [][]fschange.Change) {
	var refresh []string
	e.mu.Lock()
	held := time.Now()
	g := newSweepGroup()
	for _, batch := range batches {
		if time.Since(held) > e.lockBudget {
			e.flushSweepLocked(g)
			g = newSweepGroup()
			e.cacheVersion.Add(1)
			e.mu.Unlock()
			e.mu.Lock()
			held = time.Now()
		}
		if g.overlaps(batch) {
			e.flushSweepLocked(g)
			g = newSweepGroup()
		}
		var arrivals []fschange.Change
		for _, c := range batch {
			e.touchWalkRootsLocked(c)
			if !e.cache.Has(c.From) && c.Kind == fschange.Renamed {
				arrivals = append(arrivals, c)
			} else if e.applyChangeLocked(g, c) {
				refresh = append(refresh, c.Path)
			}
		}
		if len(arrivals) > 0 && len(arrivals) < len(batch) {
			e.flushSweepLocked(g)
			g = newSweepGroup()
		}
		for _, c := range arrivals {
			if e.arrivedLocked(g, c) {
				refresh = append(refresh, c.Path)
			}
		}
	}
	e.flushSweepLocked(g)
	e.cacheVersion.Add(1)
	e.mu.Unlock()
	e.poke()
	e.queueRefresh(refresh)
}

// touchWalkRootsLocked marks every active walk root that c's paths overlap, so the planner walks
// it again instead of merging sizes read before c. Caller holds e.mu.
func (e *Engine) touchWalkRootsLocked(c fschange.Change) {
	overlaps := func(p, r string) bool { return p != "" && (pathIsOrUnder(p, r) || pathIsOrUnder(r, p)) }
	for r := range e.activeWalkRoots {
		if overlaps(c.Path, r) || overlaps(c.From, r) {
			e.touchedWalkRoots[r] = true
		}
	}
}

// applyChangeLocked applies c, or adds it to g when it needs the sweep. It reports whether c.Path
// now has an unknown size under a scanned directory and needs a refresh scan. Caller holds e.mu.
func (e *Engine) applyChangeLocked(g *sweepGroup, c fschange.Change) (refresh bool) {
	switch c.Kind {
	case fschange.Renamed:
		g.rename(c.From, c.Path)
	case fschange.Dirty:
		return e.dirtyLocked(g, c.Path)
	case fschange.Removed:
		g.remove(c.Path)
	case fschange.Created:
		e.createdLocked(c.Path, c.Bytes, c.IsDir)
	}
	return false
}

// arrivedLocked applies a rename from an uncached (unscanned) path: a file counts like a
// creation; a directory's size is unknown, so it is handled like a dirty path. It reports whether
// a refresh scan is needed. Caller holds e.mu.
func (e *Engine) arrivedLocked(g *sweepGroup, c fschange.Change) (refresh bool) {
	if c.IsDir {
		return e.dirtyLocked(g, c.Path)
	}
	e.createdLocked(c.Path, c.Bytes, false)
	return false
}

// dirtyLocked drops p, whose size is now unknown, and marks it pending refresh when something
// above it is cached. It reports whether a refresh scan must be queued. Caller holds e.mu.
func (e *Engine) dirtyLocked(g *sweepGroup, p string) bool {
	_, scanned := e.cache.Nearest(p)
	g.remove(p)
	if !scanned || e.refreshPending[p] {
		return false // nothing to correct, or a refresh is already on its way
	}
	e.refreshPending[p] = true
	return true
}

// SetRefreshIgnore sets the ignore rule (the app's disk-usage ignore) and mount-point setting for
// the refresh scans the engine starts on its own for dirty paths.
func (e *Engine) SetRefreshIgnore(ignore ShouldIgnoreFolder, descendIntoMountPoints bool) {
	if e == nil {
		return
	}
	e.jobMu.Lock()
	e.refreshIgnore, e.refreshDescend = ignore, descendIntoMountPoints
	e.jobMu.Unlock()
}

// queueRefresh queues a refresh scan of each newly pending path, one job per path so the volume
// gate measures that path's own device, behind everything queued so scans the user asked for run
// first. They are background jobs, paced while a job shares their volume. Any walk that reaches
// the path first settles it instead (refreshPending).
func (e *Engine) queueRefresh(paths []string) {
	if len(paths) == 0 {
		return
	}
	e.jobMu.Lock()
	defer e.jobMu.Unlock()
	add := make([]scanJob, 0, len(paths))
	for _, p := range paths {
		add = append(add, scanJob{
			childAbs:       []string{p},
			ignore:         e.refreshIgnore,
			sourcePanel:    anyPanel,
			listingVolGate: ListingVolumeGate{Enabled: !e.refreshDescend, FromRoot: true},
			background:     true,
		})
	}
	e.pushLocked(false, add...)
}

// createdLocked counts a new path, or a file overwritten in place, into its cached ancestors. A
// walk caches every node, so when a scanned directory holds the path it gets its own entry, and
// so does every directory between them that appeared without a report (mkdir -p); a later removal
// can then subtract it. A cached directory is left alone and a cached file is replaced, so a walk
// that already saw the change is not counted twice. Nothing below an excluded directory is
// counted, as walks skip them. Caller holds e.mu.
func (e *Engine) createdLocked(p string, bytes int64, isDir bool) {
	old, had := e.cache.Get(p)
	if isDir {
		if had {
			return
		}
		bytes = 0
	}
	var files, oldFiles int64
	if !isDir {
		files = 1
		if had {
			oldFiles = e.fileCounts.Val(p)
		}
	}
	scanned := e.growAncestorsLocked(p, ancestorDelta{bytes - old, files - oldFiles}, ancestorDelta{bytes, files})
	if scanned || had { // an overwritten file with no scanned ancestor still keeps its entry current
		e.cache.Set(p, bytes)
		e.fileCounts.Set(p, files)
	}
}

// growAncestorsLocked moves every cached ancestor of p by d, stopping at an excluded one (walks
// never counted below it) and clamping at zero. A walk caches every node, so the directories
// between p and its nearest cached ancestor are new: they get total as their own entry. It
// reports whether any ancestor is cached. Caller holds e.mu.
func (e *Engine) growAncestorsLocked(p string, d, total ancestorDelta) bool {
	deltas := ancestorDeltas{}
	var missing []string
	for a := p; ; {
		parent := pathloc.Dir(a)
		if parent == a || e.excluded.Val(parent) {
			break
		}
		a = parent
		if e.cache.Has(a) {
			deltas[a] = d
		} else if len(deltas) == 0 {
			missing = append(missing, a)
		}
	}
	if len(deltas) == 0 {
		return false
	}
	e.applyAncestorDeltasLocked(deltas)
	for _, m := range missing {
		e.cache.Set(m, total.bytes)
		e.fileCounts.Set(m, total.files)
	}
	return true
}

// sweepGroup is a set of renames and removals applied together. Paths of one group never overlap
// except within a single batch, whose renames are simultaneous (swap semantics).
type sweepGroup struct {
	renames map[string]string // from -> to
	targets map[string]string // to -> from
	removed map[string]bool
	// paths holds every path in the group; ancestors every strict ancestor of one, so overlap
	// checks are O(depth) per change in both directions.
	paths     map[string]struct{}
	ancestors map[string]struct{}
}

func newSweepGroup() *sweepGroup {
	return &sweepGroup{
		renames:   map[string]string{},
		targets:   map[string]string{},
		removed:   map[string]bool{},
		paths:     map[string]struct{}{},
		ancestors: map[string]struct{}{},
	}
}

func (g *sweepGroup) empty() bool { return len(g.renames)+len(g.removed) == 0 }

func (g *sweepGroup) rename(from, to string) {
	g.renames[from] = to
	g.targets[to] = from
	g.track(from)
	g.track(to)
}

func (g *sweepGroup) remove(p string) {
	g.removed[p] = true
	g.track(p)
}

func (g *sweepGroup) track(p string) {
	g.paths[p] = struct{}{}
	for a := pathloc.Dir(p); ; a = pathloc.Dir(a) {
		if _, ok := g.ancestors[a]; ok {
			return
		}
		g.ancestors[a] = struct{}{}
		if pathloc.Dir(a) == a {
			return
		}
	}
}

// hit reports whether p is in g, under a path in g, or above one.
func (g *sweepGroup) hit(p string) bool {
	if p == "" {
		return false
	}
	if _, ok := g.ancestors[p]; ok {
		return true
	}
	_, ok := nearestAncestor(p, g.paths)
	return ok
}

// overlaps reports whether any path of batch is in g, under a path in g, or above one.
func (g *sweepGroup) overlaps(batch []fschange.Change) bool {
	if g.empty() {
		return false
	}
	for _, c := range batch {
		if g.hit(c.Path) || g.hit(c.From) {
			return true
		}
	}
	return false
}

// flushSweepLocked applies g: cached ancestor totals first (from the state before the group),
// then the keys. Caller holds e.mu.
func (e *Engine) flushSweepLocked(g *sweepGroup) {
	if g.empty() {
		return
	}
	d := ancestorDeltas{}
	for from, to := range g.renames {
		if nestedInOther(from, g.renames) {
			continue // carried inside the outer rename's size
		}
		e.addAncestorDeltasLocked(d, from, from, -1)
		e.addAncestorDeltasLocked(d, from, to, +1)
		if _, moving := g.renames[to]; !moving {
			e.addAncestorDeltasLocked(d, to, to, -1) // the tree this move replaced
		}
	}
	for r := range g.removed {
		if !nestedInOther(r, g.removed) { // a nested root's size is inside the outer root's
			e.addAncestorDeltasLocked(d, r, r, -1)
		}
	}
	e.applyAncestorDeltasLocked(d)
	e.rewriteKeysLocked(g)
}

// keyMove is one key's fate in a group: moved to to, or dropped when to is "".
type keyMove struct{ from, to string }

// rewriteKeysLocked moves the keys under a rename source to the target and drops the keys under a
// rename target or a removed path, in all three maps. Only the subtrees of the group's own paths
// are visited (through the key index), never the whole cache. A key under both a source and a
// target is moved, by its nearest source. Moved values are written after every deletion, so a
// swap or a move onto a replaced tree comes out right. Caller holds e.mu.
func (e *Engine) rewriteKeysLocked(g *sweepGroup) {
	roots := make(map[string]struct{}, 2*len(g.renames)+len(g.removed))
	for from, to := range g.renames {
		roots[from], roots[to] = struct{}{}, struct{}{}
	}
	for r := range g.removed {
		roots[r] = struct{}{}
	}
	var moves []keyMove
	for r := range roots {
		if nestedInOther(r, roots) {
			continue // the outer root's subtree covers it
		}
		e.index.subtree(r, func(k string) {
			if p, ok := nearestAncestor(k, g.renames); ok {
				moves = append(moves, keyMove{k, g.renames[p] + k[len(p):]})
				return
			}
			if _, ok := nearestAncestor(k, g.targets); ok {
				moves = append(moves, keyMove{from: k})
			} else if _, ok := nearestAncestor(k, g.removed); ok {
				moves = append(moves, keyMove{from: k})
			}
		})
	}
	e.sweptKeys.Add(uint64(len(moves)))
	applyMoves(&e.cache, moves)
	applyMoves(&e.fileCounts, moves)
	applyMoves(&e.excluded, moves)
}

// applyMoves carries out moves on m: every source key is deleted first, then the moved values are
// written at their new keys.
func applyMoves[V any](m *pathMap[V], moves []keyMove) {
	type kv struct {
		k string
		v V
	}
	var moved []kv
	for _, mv := range moves {
		v, ok := m.Get(mv.from)
		if !ok {
			continue
		}
		m.Delete(mv.from)
		if mv.to != "" {
			moved = append(moved, kv{mv.to, v})
		}
	}
	for _, x := range moved {
		m.Set(x.k, x.v)
	}
}

// SetVolumeContention sets the predicate telling whether a path shares a volume with a running
// job. Walks of such a root use one worker, and refresh scans are also paced. It runs on the
// disk-usage worker, so it must be goroutine-safe.
func (e *Engine) SetVolumeContention(fn func(path string) bool) {
	if e == nil {
		return
	}
	e.jobMu.Lock()
	e.contended = fn
	e.jobMu.Unlock()
}
