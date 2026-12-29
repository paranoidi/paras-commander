package app

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/fileindex"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
	"github.com/paranoidi/paras-commander/internal/ui"
)

// indexDriftPayload carries progress of one panel's drift pass seq (panel.IndexDriftRequest.Seq):
// a finished subdirectory (dirs, name to differs, unchecked or indexed) or the end of the pass
// (done), however it ended.
type indexDriftPayload struct {
	panelID int
	dir     pathloc.Path
	seq     uint64
	dirs    map[string]string
	done    bool
	// explicit marks the result of an explicit (unlimited) request; it is never overwritten by
	// a later automatic result.
	explicit bool
}

// indexDriftRevealPayload is posted when the pending marker delay of drift pass seq on panelID
// has run out, so the checking icon of a pass that is still running gets painted.
type indexDriftRevealPayload struct {
	panelID int
	seq     uint64
}

// explicitDriftNames records, for the panel's current path and listing epoch, which directory
// names had an explicit drift requested (asked, by the selection scan) and delivered (done).
type explicitDriftNames struct {
	key         string
	asked, done map[string]bool
}

// explicitDriftFor returns panelID's record, emptied when the path or listing epoch changed.
func (a *App) explicitDriftFor(panelID int) *explicitDriftNames {
	p := a.panelByID(panelID)
	key := fmt.Sprintf("%s\x00%d", p.Path.String(), p.ListingEpoch)
	ex := &a.panelInst(panelID).explicitDrift
	if ex.key != key || ex.asked == nil {
		*ex = explicitDriftNames{key: key, asked: map[string]bool{}, done: map[string]bool{}}
	}
	return ex
}

// indexChangedPayload asks the event loop to refresh what shows index data (refreshIndexViewsIn),
// after the index changed (a scan or prune ended, a scan tagged a path, an entry was removed or
// moved). dirs names the directories changed; nil means anything may have.
// shown (may be nil) is fileindex.Index.OnChange's: called once the reloads have started.
type indexChangedPayload struct {
	dirs  []string
	shown func()
}

// indexScanWakePayload is posted (throttled) after a running scan committed results; the directories
// wait in asyncWakeQueues.indexScan.
type indexScanWakePayload struct{}

// indexDriftState is a panel's cancel and directory of the drift passes: walks for different
// subdirectories of one panel directory run side by side under one context, and a request for
// another directory cancels them.
type indexDriftState struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	ctx    context.Context
	dir    pathloc.Path
}

// applyIndexPendingMarkerDelay hands both panels [panels].pending_marker_delay_ms for the checking icon.
func (a *App) applyIndexPendingMarkerDelay() {
	for _, id := range []int{ui.PrimaryPanel, ui.SecondaryPanel} {
		a.panelByID(id).IndexPendingMarkerDelayMS = a.config.Panels.PendingMarkerDelayMS
	}
}

// wireIndexOverlay installs the overlay and drift hooks on both panels.
func (a *App) wireIndexOverlay() {
	a.applyIndexPendingMarkerDelay()
	for _, id := range []int{ui.PrimaryPanel, ui.SecondaryPanel} {
		p := a.panelByID(id)
		p.IndexOverlay = a.fileIndex.Overlay
		p.ScheduleIndexDrift = a.indexDriftScheduler(id)
		p.IndexAutoDriftDepth = a.config.FileIndex.AutoDriftDepth()
		p.WithIndex = a.config.FileIndex.StartBrowseWith
	}
	forget := a.disk.engine.ForgetSized
	a.fileIndex.OnChange = func(dirs []string, shown func()) {
		forget()
		if a.screen == nil || tcellshim.Wake(a.screen, indexChangedPayload{dirs: dirs, shown: shown}) != nil {
			if shown != nil {
				shown()
			}
		}
	}
	a.fileIndex.OnScanCommit = a.queueIndexScanWake
}

// queueIndexScanWake records directories a running scan committed results for and, for the first of
// a window, schedules the wake: it only adds to a queue, so the scan never waits on the UI. Safe
// from any goroutine.
func (a *App) queueIndexScanWake(dirs []string) {
	first := false
	for _, d := range dirs {
		if asyncWakes(a).indexScan.push(d) {
			first = true
		}
	}
	if !first {
		return
	}
	time.AfterFunc(config.DefaultIndexScanRefreshInterval, func() {
		select {
		case <-a.jobStopCh:
			return
		default:
		}
		postGuaranteedWake(a.screen, indexScanWakePayload{})
	})
}

// handleIndexScanWake re-lists the panels showing a directory a running scan committed results for,
// or one below it (a directory row stays scanning until everything under it is hashed), so rows
// change state as results land. Outside the browser or behind a modal the directories are dropped:
// the scan's end refreshes everything (UI goroutine).
func (a *App) handleIndexScanWake() {
	dirs := asyncWakes(a).indexScan.drain()
	if len(dirs) == 0 || a.model.ViewMode != ui.ViewBrowser || a.model.ModalDialogOpen() {
		return
	}
	for _, id := range []int{ui.PrimaryPanel, ui.SecondaryPanel} {
		p := a.panelByID(id)
		if !p.ShowsIndex() || showsTagListing(p) {
			continue
		}
		ids, matched := a.scanCommitHits(p, dirs)
		if len(matched) == 0 {
			continue
		}
		if a.scheduleListingRefresh(id, listingRefreshOpts{treeIDs: ids, indexProgress: true}) {
			a.queueIndexScanWake(matched) // transient skip: ask again after one more window
		}
	}
}

// scanCommitHits picks, from the host directories a scan committed, those at or under the directory
// the panel shows or one of its expanded tree directories, as the index records them (ShownDir, so
// a fileindex:// panel matches too). It returns the tree node ids whose listings show a hit (every
// expanded directory above it: each lists the row leading to it) and the directories that hit, for
// a retry. Each directory's ancestors are looked up in the set of shown ones, so the cost is its
// depth.
func (a *App) scanCommitHits(p *panel.State, dirs []string) (ids, matched []string) {
	shown := map[string]string{} // host directory -> tree node id, "" for the panel's own
	if host := a.fileIndex.ShownDir(p.Path); host != "" {
		shown[host] = ""
	}
	for _, id := range watchTreeIDs(p) {
		if loc, err := pathloc.Parse(id); err == nil {
			if host := a.fileIndex.ShownDir(loc); host != "" {
				shown[host] = id
			}
		}
	}
	if len(shown) == 0 {
		return nil, nil
	}
	for _, d := range dirs {
		hit := false
		for cur := d; ; cur = pathloc.Dir(cur) {
			if id, ok := shown[cur]; ok {
				hit = true
				if id != "" && !slices.Contains(ids, id) {
					ids = append(ids, id)
				}
			}
			if pathloc.Dir(cur) == cur {
				break
			}
		}
		if hit {
			matched = append(matched, d)
		}
	}
	return ids, matched
}

// showsTagListing reports whether the panel lists by a tag query: a structure view, or the list of
// a flat one (inside a flat row it lists the plain index, but inside a grouped row only the
// matching files). Any index change can alter such a
// listing, so it reloads on a task's end (OnChange) but not on every scan commit (OnScanCommit,
// handleIndexScanWake: a running scan commits constantly).
func showsTagListing(p *panel.State) bool {
	q, ok := p.Path.TagQuery()
	return ok && (q.FiltersRows() || p.Path.IsTagList())
}

// indexChangeAffects reports whether a change to dirs shows in the panel: at or above its directory,
// or at one of its expanded tree directories. nil dirs means anything may have changed, and any
// change may have changed a tag listing.
func (a *App) indexChangeAffects(p *panel.State, dirs []string) bool {
	if dirs == nil || showsTagListing(p) {
		return true
	}
	shown := a.fileIndex.ShownDir(p.Path)
	for _, d := range dirs {
		if shown != "" && (shown == d || strings.HasPrefix(shown, strings.TrimSuffix(d, "/")+"/")) {
			return true
		}
	}
	ids, _ := matchChangedDirs(pathloc.Path{}, watchTreeIDs(p), dirs)
	return len(ids) > 0
}

// indexChangeReachesSubtrees reports whether a change to dirs can have changed the panel's
// subdirectory trees without their rows showing it: anything (nil dirs), or a directory under the
// panel's own. A change only in the panel's directory (a file deleted there) leaves the drift
// results of its subdirectories standing (panel.State.carryIndexDrift). A tag listing is changed by
// a change anywhere.
func (a *App) indexChangeReachesSubtrees(p *panel.State, dirs []string) bool {
	if dirs == nil || showsTagListing(p) {
		return true
	}
	shown := a.fileIndex.ShownDir(p.Path)
	return slices.ContainsFunc(dirs, func(d string) bool { return d != shown })
}

// refreshIndexViews re-reads what shows index data after a change anywhere in the index.
func (a *App) refreshIndexViews() { a.refreshIndexViewsIn(nil) }

// refreshIndexViewsIn re-reads the panels showing the index whose directory dirs affect (browsing
// with fileindex, or showing the index itself, fileindex://, whose listing follows the changes jobs
// make on disk through the fschange sink), and those panels' fileindex meta columns, so index state
// and those columns follow an index change. A listing in flight may have read the index before the
// change, so the reload replaces it (it leaves a navigation alone). UI goroutine.
func (a *App) refreshIndexViewsIn(dirs []string) {
	for _, id := range []int{ui.PrimaryPanel, ui.SecondaryPanel} {
		p := a.panelByID(id)
		if !a.indexChangeAffects(p, dirs) {
			continue
		}
		if p.ShowsIndex() {
			if a.indexChangeReachesSubtrees(p, dirs) {
				p.ForgetIndexDrift()
				_ = p.Refresh(a.panelViewportRows(id))
			} else {
				// A change in the panel's own directory: the delete or rename that caused it
				// reloaded the panel already, so this one only lands a difference (a ghost row).
				_ = p.RefreshIfChanged(a.panelViewportRows(id))
			}
		}
		a.metaCtrl.RefreshProviders(id)
	}
}

// indexDriftScheduler runs fileindex.Index.DirDrift on its own goroutine for panelID. Requests
// for the panel's current directory share one context; a request for another directory cancels
// the old one.
func (a *App) indexDriftScheduler(panelID int) panel.IndexDriftScheduler {
	inst := a.panelInst(panelID) // captured: the goroutine below never touches the registry
	return func(req panel.IndexDriftRequest) bool {
		a.armIndexDriftReveal(panelID, req.Seq)
		st := &inst.drift
		st.mu.Lock()
		if st.cancel == nil || !st.dir.Equal(req.Dir) {
			if st.cancel != nil {
				st.cancel()
			}
			st.ctx, st.cancel = context.WithCancel(context.Background())
			st.dir = req.Dir
		}
		ctx := st.ctx
		st.mu.Unlock()
		go func() {
			post := func(p indexDriftPayload) {
				p.panelID, p.dir, p.seq, p.explicit = panelID, req.Dir, req.Seq, req.Explicit
				if asyncWakes(a).indexDrift.push(p) {
					postGuaranteedWake(a.screen, indexDriftPayload{})
				}
			}
			if host, err := fileindex.IndexPath(req.Dir.String()); err == nil {
				// A failed or cancelled pass keeps what it reported; the end below settles the rest.
				_ = a.fileIndex.DirDrift(ctx, pathloc.Clean(host), req.Subdirs, req.MaxDepth, func(name, status string) {
					post(indexDriftPayload{dirs: map[string]string{name: status}})
				})
			}
			post(indexDriftPayload{done: true})
		}()
		return true
	}
}

// armIndexDriftReveal wakes the UI once [panels].pending_marker_delay_ms has passed for a drift
// pass, so a pass still running then paints its checking icon (panel.State.IndexDriftPending).
// Zero and -1 need no wake: the icon shows at once or never. UI goroutine.
func (a *App) armIndexDriftReveal(panelID int, seq uint64) {
	delay := a.config.Panels.PendingMarkerDelayMS
	if delay <= 0 || a.screen == nil {
		return
	}
	time.AfterFunc(time.Duration(delay)*time.Millisecond, func() {
		select {
		case <-a.jobStopCh:
			return
		default:
		}
		postGuaranteedWake(a.screen, indexDriftRevealPayload{panelID: panelID, seq: seq})
	})
}

// applyIndexDrift applies the queued drift progress on the UI goroutine, merged per panel so a
// batch walks each listing once. Results for panels that left the directory or no longer browse
// with fileindex are dropped; the end of a pass ends the wait on its rows regardless.
func (a *App) applyIndexDrift(p indexDriftPayload) bool {
	items := asyncWakes(a).indexDrift.drain()
	if len(items) == 0 {
		items = []indexDriftPayload{p}
	}
	changed := false
	results := map[int]map[string]string{}
	finished := map[int]map[string]uint64{}
	for _, it := range items {
		pan := a.panelByID(it.panelID)
		if pan == nil {
			continue
		}
		if it.done && pan.FinishIndexDrift(it.seq) {
			changed = true
		}
		if it.dirs == nil || !pan.WithIndex || !pan.Path.Equal(it.dir) {
			continue
		}
		ex := a.explicitDriftFor(it.panelID)
		res := it.dirs
		if it.explicit {
			for n := range res {
				ex.done[n] = true
			}
		} else {
			res = make(map[string]string, len(it.dirs))
			for n, st := range it.dirs {
				if !ex.done[n] {
					res[n] = st
				}
			}
		}
		if results[it.panelID] == nil {
			results[it.panelID], finished[it.panelID] = map[string]string{}, map[string]uint64{}
		}
		maps.Copy(results[it.panelID], res)
		for n := range it.dirs {
			finished[it.panelID][n] = max(finished[it.panelID][n], it.seq)
		}
		changed = true
	}
	for id, res := range results {
		pan := a.panelByID(id)
		pan.ApplyIndexDrift(res)
		pan.FinishIndexDriftDirs(finished[id])
	}
	return changed
}

// handleIndexOverlayPayload handles the browse-with-fileindex wake payloads; ok is false for any
// other payload.
func (a *App) handleIndexOverlayPayload(data any) (eventOutcome, bool) {
	switch d := data.(type) {
	case indexDriftPayload:
		if a.applyIndexDrift(d) {
			a.render()
			return eventOutcome{didRender: true}, true
		}
		return eventOutcome{}, true
	case indexDriftRevealPayload:
		if pan := a.panelByID(d.panelID); pan != nil && pan.IndexDriftRunning(d.seq) {
			a.render()
			return eventOutcome{didRender: true}, true
		}
		return eventOutcome{}, true
	case indexChangedPayload:
		a.refreshIndexViewsIn(d.dirs)
		if d.shown != nil {
			d.shown()
		}
		return eventOutcome{}, true
	case indexScanWakePayload:
		a.handleIndexScanWake()
		return eventOutcome{}, true
	}
	return eventOutcome{}, false
}

// reconcileIndexAutoScan asks the fileindex handler for an automatic scan of the local directory
// panelID shows with Browse with fileindex on, once per visit, when its listing differs from the
// index ([fileindex].auto_scan). It waits while a job works in the directory's tree or the index
// has yet to follow pc's own changes there (fileindex.Index.ApplyPending): those differences are
// not changes made outside pc. Idempotent; called from reconcileAfterEvent.
func (a *App) reconcileIndexAutoScan(panelID int) {
	inst := a.panelInst(panelID)
	if inst == nil {
		return
	}
	p := inst.state
	if !p.Path.Equal(inst.autoScanDir) {
		inst.autoScanDir = pathloc.Path{}
	}
	if !a.config.FileIndex.AutoScan || !p.WithIndex || !p.Path.IsLocal() || p.Loading.Pending() ||
		!inst.autoScanDir.IsZero() || !autoScanWanted(p.Entries) {
		return
	}
	dir := p.Path.String()
	if m, ok := ui.EntryPathJobMark(dir, a.model.JobPathMarks, false); ok &&
		jobs.Type(m.Type) == jobs.TypeTask && jobs.Status(m.Status).IsActive() {
		return
	}
	// pc's own change in progress: the listing differs only until the job ends and the index has
	// followed it, and the reload that follows decides again.
	if ui.DirTouchedByJobs(p.Path, a.model.JobPathMarks) || a.fileIndex.ApplyPending(a.fileIndex.ShownDir(p.Path)) {
		return
	}
	inst.autoScanDir = p.Path // set first: a mismatch that survives the scan must not loop
	a.fileindexCtrl.AutoScan(panelID, p.Path)
}

// autoScanWanted reports whether a listing of an indexed directory differs from the index: some
// row has an index state and some row is new, changed, missing or differs. A directory the index
// never saw (all new or excluded) is not wanted.
func autoScanWanted(entries []localfs.Entry) bool {
	var indexed, mismatch bool
	for _, e := range entries {
		switch e.IndexStatus {
		case localfs.IndexStatusIndexed, localfs.IndexStatusUnhashed, localfs.IndexStatusSampled, localfs.IndexStatusTagged, localfs.IndexStatusUnchecked:
			indexed = true
		case localfs.IndexStatusChanged, localfs.IndexStatusMissing, localfs.IndexStatusDiffers:
			indexed, mismatch = true, true // such rows exist only in an indexed directory
		case localfs.IndexStatusNew:
			mismatch = true
		}
	}
	return indexed && mismatch
}
