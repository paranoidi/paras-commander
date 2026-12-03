package find

import (
	"context"
	"time"

	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"

	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
)

// GroupCountPayload is posted when an async group-select match count (StartGroupCount)
// finishes. Gen ties it back to the request that started it; HandleGroupCount discards it once
// a newer request has superseded it. Watermark is how many Entries the count covered, so
// ExtendGroupCount knows where to resume counting newly indexed entries from.
type GroupCountPayload struct {
	Gen       uint64
	Counts    dialog.ScopeCounts
	Watermark int
}

// groupCountAccum tracks the live group-select count's accumulated state between full
// StartGroupCount runs: the request and matcher that produced it, and how far (watermark) the
// accumulated files/dirs totals have counted into Entries. ExtendGroupCount advances it inline
// as new entries arrive from indexing; a full StartGroupCount replaces it outright.
type groupCountAccum struct {
	active   bool // a count is being tracked for the current pattern (even if it matched nothing)
	inFlight bool // an async full count is scheduled or running; ExtendGroupCount must wait

	req    GroupSelectRequest
	marked bool

	match      func(path string) bool
	scope      panel.PatternScope
	matchState bool // marks[path] == matchState is the "marked" filter (StartGroupCount's marked)

	counts     dialog.ScopeCounts
	dirsMatch  func(path string) bool // Dirs-scope matcher when req.Types restrict the Both scope; else nil
	watermark  int                    // entries covered so far by files/dirs
	entriesLen int                    // len(Entries) last observed, for IndexReplaced/shrink detection
}

// groupCountSnapshot is main-thread state copied out for the counting goroutine. Entries is
// append-only and RootPath is immutable for the life of a find session, so both are safe to
// read off-thread; MarkedPaths is a live, mutated map and is only safe to read because
// StopGroupCount fully waits for any in-flight count before a caller may mutate it.
type groupCountSnapshot struct {
	entries  []dialog.FindEntry
	indices  []int // nil means "all of entries[:len(entries)]" (unfiltered query)
	rootPath string
	marks    map[string]bool
	scope    panel.PatternScope
	matched  bool // count entries whose marked state equals matched
	match    func(path string) bool
	// dirsMatch, when non-nil, also counts the directories the Dirs scope matches (the type
	// checkboxes do not apply there); otherwise that count equals the Both scope's.
	dirsMatch func(path string) bool
}

// dirsScopeMatcher is the matcher of the Dirs scope when req's types make it differ from req's
// own: nil without types, and one matching nothing while the pattern is empty.
func dirsScopeMatcher(req GroupSelectRequest) (func(string) bool, error) {
	if req.Types == nil {
		return nil, nil
	}
	if req.Pattern == "" {
		return func(string) bool { return false }, nil
	}
	req.Types, req.Scope = nil, panel.ScopeDirs
	return NewPathMatcher(req)
}

// StartGroupCount (re)computes the group-select dialog's live match count off the main thread,
// debounced by config.UI.Find.QueryDebounceMS. Any previous in-flight or scheduled count is
// discarded first (StopGroupCount). Posts GroupCountPayload via the screen's event queue when
// the count finishes; stale/invalid patterns simply produce no payload.
func (h *Handler) StartGroupCount(req GroupSelectRequest, marked bool) {
	h.StopGroupCount()
	h.groupCountGen++
	gen := h.groupCountGen
	st := &h.model.FindDialog
	h.groupCountAcc = groupCountAccum{
		active:     !req.Empty(),
		inFlight:   !req.Empty(),
		req:        req,
		marked:     marked,
		entriesLen: len(st.Entries),
	}
	if req.Empty() {
		return
	}
	match, err := NewPathMatcher(req)
	if err != nil {
		h.groupCountAcc.active = false
		h.groupCountAcc.inFlight = false
		return
	}
	dirsMatch, err := dirsScopeMatcher(req)
	if err != nil {
		h.groupCountAcc.active = false
		h.groupCountAcc.inFlight = false
		return
	}
	h.groupCountAcc.match = match
	h.groupCountAcc.dirsMatch = dirsMatch
	h.groupCountAcc.scope = req.Scope
	h.groupCountAcc.matchState = marked

	indices, covered := h.findResultIndicesCovered(st)
	snap := groupCountSnapshot{
		entries:  st.Entries,
		indices:  indices,
		rootPath: st.RootPath,
		marks:    st.MarkedPaths,
		scope:    req.Scope,
		matched:  marked,
		match:    match,

		dirsMatch: dirsMatch,
	}

	ctx, cancel := context.WithCancel(context.Background())
	h.groupCountCancel = cancel
	delay := time.Duration(h.config.UI.Find.QueryDebounceMS) * time.Millisecond
	h.groupCount.Arm(delay, func() {
		// Commit to running (Add) only while still wanted, and do so under the same lock
		// StopGroupCount cancels under — so a cancel that happens first is guaranteed seen
		// here, and a commit that happens first is guaranteed waited for by StopGroupCount's
		// following Wait. This is what keeps Add/Wait race-free despite the debounce timer
		// and the cancellation racing on separate goroutines.
		h.groupCountMu.Lock()
		if ctx.Err() != nil {
			h.groupCountMu.Unlock()
			return
		}
		h.groupCountWG.Add(1)
		h.groupCountMu.Unlock()
		defer h.groupCountWG.Done()

		counts, ok := countGroupMatchesSnapshot(ctx, snap)
		if !ok {
			return
		}
		_ = h.screen.PostEvent(tcell.NewEventInterrupt(GroupCountPayload{Gen: gen, Counts: counts, Watermark: covered}))
	})
}

// StopGroupCount cancels and fully waits for any in-flight or scheduled async count. Required
// before any MarkedPaths mutation (ApplyGroupSelect, dialog close) since a counting goroutine
// may still be reading that same map.
func (h *Handler) StopGroupCount() {
	h.groupCount.Invalidate()
	h.groupCountMu.Lock()
	cancel := h.groupCountCancel
	h.groupCountCancel = nil
	if cancel != nil {
		cancel()
	}
	h.groupCountMu.Unlock()
	h.groupCountWG.Wait()
	h.groupCountAcc.inFlight = false
}

// HandleGroupCount reports p's counts along with whether p is still current — Gen matches the
// latest StartGroupCount call. Callers should discard a stale (ok=false) payload. On a current
// payload, it also updates the accumulator so ExtendGroupCount can resume from p's watermark.
func (h *Handler) HandleGroupCount(p GroupCountPayload) (counts dialog.ScopeCounts, ok bool) {
	ok = p.Gen == h.groupCountGen
	if ok {
		h.groupCountAcc.counts = p.Counts
		h.groupCountAcc.watermark = p.Watermark
		h.groupCountAcc.inFlight = false
		h.groupCountAcc.entriesLen = len(h.model.FindDialog.Entries)
	}
	return p.Counts, ok
}

// ExtendGroupCount advances the live group-select count for entries that arrived since the last
// full count (StartGroupCount) or extension, without a full async recount: it only visits
// entries beyond the watermark, so cost is proportional to the batch just indexed rather than
// the whole corpus. Called from the unchanged-key branch of updateGroupSelectPreview on every
// Run-loop iteration (including scan/rank interrupts) — a free hook for "corpus grew". changed
// is false when there was nothing to do: no active count, a full count is in-flight (it will
// catch up via its own watermark once its payload lands), or no new entries are covered yet.
// ponytail: runs inline on the main thread; move to a goroutine if a single batch ever gets huge.
func (h *Handler) ExtendGroupCount() (counts dialog.ScopeCounts, changed bool) {
	acc := &h.groupCountAcc
	if !acc.active || acc.inFlight {
		return acc.counts, false
	}
	st := &h.model.FindDialog
	if len(st.Entries) < acc.entriesLen {
		// Entries were replaced wholesale (IndexReplaced / hidden-strip) or otherwise shrank:
		// the accumulated count and watermark no longer describe this corpus. Restart.
		h.StartGroupCount(acc.req, acc.marked)
		return acc.counts, true
	}
	acc.entriesLen = len(st.Entries)
	indices, covered := h.findResultIndicesCovered(st)
	if covered <= acc.watermark {
		return acc.counts, false
	}
	snap := groupCountSnapshot{
		entries:  st.Entries,
		indices:  deltaGroupCountIndices(indices, acc.watermark, covered),
		rootPath: st.RootPath,
		marks:    st.MarkedPaths,
		scope:    acc.scope,
		matched:  acc.matchState,
		match:    acc.match,

		dirsMatch: acc.dirsMatch,
	}
	delta, _ := countGroupMatchesSnapshot(context.Background(), snap)
	acc.counts.Files += delta.Files
	acc.counts.Dirs += delta.Dirs
	acc.counts.BothDirs += delta.BothDirs
	acc.watermark = covered
	return acc.counts, true
}

// deltaGroupCountIndices returns just the part of full needed to extend a count that has
// already covered watermark entries out of covered: entries at index >= watermark. full==nil
// means the query is empty (unfiltered, entries [0,covered) all count); the return is always
// non-nil since nil has the different meaning "no filter" to countGroupMatchesSnapshot.
func deltaGroupCountIndices(full []int, watermark, covered int) []int {
	if full == nil {
		if watermark >= covered {
			return []int{}
		}
		out := make([]int, 0, covered-watermark)
		for i := watermark; i < covered; i++ {
			out = append(out, i)
		}
		return out
	}
	out := make([]int, 0, len(full))
	for _, idx := range full {
		if idx >= watermark {
			out = append(out, idx)
		}
	}
	return out
}

// countGroupMatchesSnapshot is the pure match-count core over a snapshot, shared by the async
// count above and the synchronous CountGroupMatches (tests). ctx is checked every 4096 entries
// so a superseded count on a huge corpus aborts promptly instead of running to completion.
// Entries are counted under snap.scope (Both in the dialog's preview); directories also count
// for the Dirs scope, through dirsMatch when set, else as the scope's own matches.
func countGroupMatchesSnapshot(ctx context.Context, snap groupCountSnapshot) (counts dialog.ScopeCounts, ok bool) {
	n := len(snap.entries)
	if snap.indices != nil {
		n = len(snap.indices)
	}
	for i := 0; i < n; i++ {
		if i%4096 == 0 && ctx.Err() != nil {
			return dialog.ScopeCounts{}, false
		}
		idx := i
		if snap.indices != nil {
			idx = snap.indices[i]
		}
		if idx < 0 || idx >= len(snap.entries) {
			continue
		}
		ent := snap.entries[idx]
		if !snap.scope.Targets(ent.IsDir) {
			continue
		}
		path := pathloc.Clean(ent.AbsPath(snap.rootPath))
		if path == "" || snap.marks[path] != snap.matched {
			continue
		}
		if snap.match(path) {
			if ent.IsDir {
				counts.BothDirs++
			} else {
				counts.Files++
			}
		}
		if ent.IsDir && snap.dirsMatch != nil && snap.dirsMatch(path) {
			counts.Dirs++
		}
	}
	if snap.dirsMatch == nil {
		counts.Dirs = counts.BothDirs
	}
	return counts, true
}
