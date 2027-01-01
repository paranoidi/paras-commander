package app

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/fsbackend"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
	"github.com/paranoidi/paras-commander/internal/ui"
)

// fetchListingForPanelRefresh is panel.FetchListing behind a package-level seam so tests can
// substitute a fake (e.g. one that blocks) without touching the real filesystem.
var fetchListingForPanelRefresh = panel.FetchListing

type panelRefreshTickPayload struct{}

type panelRefreshApplyPayload struct {
	PanelID              int
	Path                 pathloc.Path
	Entries              []fsbackend.Entry
	GitignoreActive      bool
	DotfilesHiddenActive bool
	ListingEpoch         uint64
	Probes               *panel.PathProbes
	// TreeChildren is every loaded dir's children (baseline overlaid with fresh results);
	// TreeFetched is only the freshly listed subset (the ones worth a disk scan).
	TreeChildren map[string]panel.TreePrefetchResult
	TreeFetched  map[string]panel.TreePrefetchResult
	// TreeChanged: the root listing is unchanged but a prefetched nested directory differs.
	TreeChanged bool
	// SkipIndexDrift holds back the drift pass while the listing applies: a re-list for a running
	// fileindex scan's results, or any re-list while a task job (a scan) works on the volume. The
	// task's end reloads the panel and the pass runs then.
	SkipIndexDrift bool
}

// treeChildrenChanged reports whether any fetched child listing differs from its baseline.
// Ids absent from children (missed the budget) count as unchanged.
func treeChildrenChanged(children map[string]panel.TreePrefetchResult, baseline map[string][]localfs.Entry) bool {
	for id, res := range children {
		old, ok := baseline[id]
		if res.Err != nil {
			if ok {
				return true
			}
			continue
		}
		if !ok || !fsbackend.EntriesListingEqual(panel.BackendEntriesFromPanel(res.Entries), panel.BackendEntriesFromPanel(old)) {
			return true
		}
	}
	return false
}

func (a *App) runPanelRefreshTicker(interval time.Duration, stop <-chan struct{}) {
	if interval <= 0 {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			_ = tcellshim.Wake(a.screen, panelRefreshTickPayload{})
		}
	}
}

func (a *App) handlePanelRefreshTick() {
	if a.model.ViewMode != ui.ViewBrowser || a.model.ModalDialogOpen() {
		return
	}
	a.schedulePanelListingRefresh(ui.PrimaryPanel)
	a.schedulePanelListingRefresh(ui.SecondaryPanel)
}

// schedulePanelListingRefresh re-reads the panel's directory off the UI thread and applies the
// result only when it differs. treeIDs are expanded tree directories that must be re-listed this
// time (a directory watch saw them change) on top of the periodic plan. It reports retry=true when
// it skipped for a transient reason (a pending load, the slow-refresh deadline, a read already in
// flight), so a caller that must not lose the request can ask again shortly; a contended volume
// is not transient (job reloads and the next tick cover it).
func (a *App) schedulePanelListingRefresh(panelID int, treeIDs ...string) (retry bool) {
	return a.scheduleListingRefresh(panelID, listingRefreshOpts{treeIDs: treeIDs})
}

// listingRefreshOpts tunes scheduleListingRefresh. indexProgress is a re-list for a running
// fileindex scan's results: it is rate limited and mostly reads the index, so no contention gate
// holds it back, not even a transfer's; the walk of a drift pass waits for the scan's end.
type listingRefreshOpts struct {
	treeIDs       []string
	indexProgress bool
}

func (a *App) scheduleListingRefresh(panelID int, opts listingRefreshOpts) (retry bool) {
	treeIDs := opts.treeIDs
	p := a.panelByID(panelID)
	if p == nil || p.Path.IsZero() {
		return false
	}
	if p.Loading.Pending() {
		return true
	}
	if panelID < 0 || panelID > ui.SecondaryPanel {
		return false
	}
	if !opts.indexProgress && a.pathVolumeContendsWithTransfer(p.PathString()) && !ui.PanelListsJobRemovedSources(p.PathString(), a.model.JobPathMarks) {
		// A job is already saturating this volume; the next tick retries. The one exception is a
		// directory the job is removing rows from, which must not keep listing what is gone.
		return false
	}
	// A prior slow refresh for this panel set a start-to-start deadline; skipped ticks must
	// never flip the in-flight flag, since nothing will clear it for them.
	inst := a.panelInst(panelID) // captured: the refresh goroutine never touches the registry
	if time.Now().UnixNano() < inst.panelRefreshNotBefore.Load() {
		return true
	}
	if !inst.panelRefreshInFlight.CompareAndSwap(false, true) {
		return true
	}
	timeout := time.Duration(a.config.SFTP.ListTimeoutSecs) * time.Second
	snap := p.ListingRefreshSnapshot(p.Path, timeout)
	plan := p.TreeRefreshPlan(a.panelViewportRows(panelID), config.DefaultTreeRefreshOffscreenDirsPerTick)
	// Directories the watcher saw change join the plan (the plan alone only guarantees the caret,
	// the viewport and a round-robin slice), at the visible tier so they are not starved.
	for _, id := range treeIDs {
		if !slices.ContainsFunc(plan, func(r panel.TreeRefreshReq) bool { return r.ID == id }) {
			plan = append(plan, panel.TreeRefreshReq{ID: id, Tier: panel.TreeRefreshVisible})
		}
	}
	skipDrift := opts.indexProgress || a.pathVolumeContendsWithWorkingJob(p.PathString())
	path := p.Path
	epoch := p.ListingEpoch
	baseline := panel.BackendEntriesFromPanel(p.Entries)
	childBaseline := p.LoadedTreeChildren()
	fetch := fetchListingForPanelRefresh // read the seam here, not in the goroutine (tests swap it)
	go func(panelID int, snap panel.ListingRefreshSnapshot, path pathloc.Path, epoch uint64, baseline []fsbackend.Entry) {
		start := time.Now()
		defer func() {
			// Record the earliest next start (start-to-start, not gap-to-gap) before clearing
			// in-flight, so a tick that fires the instant this goroutine finishes still sees the
			// deadline. A newly navigated directory deliberately inherits this deadline rather
			// than resetting it: the directory was just explicitly listed by the navigation
			// itself, and resetting here would race this deferred write.
			elapsed := time.Since(start)
			inst.panelRefreshNotBefore.Store(start.Add(time.Duration(config.DefaultPanelRefreshSlowBackoffFactor) * elapsed).UnixNano())
			inst.panelRefreshInFlight.Store(false)
		}()
		entries, listingLoc, gitignoreActive, dotfilesHiddenActive, err := fetch(context.Background(), snap)
		if err != nil {
			if path.IsLocal() && localfs.NotExist(err) {
				_ = tcellshim.Wake(a.screen, panelDirGonePayload{PanelID: panelID, Path: path})
			}
			return
		}
		rootChanged := !fsbackend.EntriesListingEqual(entries, baseline)
		if !rootChanged && len(plan) == 0 {
			return
		}
		// The apply re-roots the tree, so fetch the planned expansions now (same budget rule as
		// raceAsyncListingFetch) and the refreshed tree lands in one paint.
		var fetched map[string]panel.TreePrefetchResult
		if len(plan) > 0 {
			if wait := (timeout - time.Since(start)) / treePrefetchBudgetDivisor; wait > 0 {
				reqs := make([]treeListReq, len(plan))
				for i, r := range plan {
					reqs[i] = treeListReq{id: r.ID, prio: treeRefreshPrio(r.Tier)}
				}
				fetched = a.prefetchTreeChildren(snap, reqs, wait)
			}
		}
		// Off-screen expanded dirs are refreshed round-robin, one per tick, unless the directory
		// watcher (panel_dir_watch.go) names them; without a watcher (SFTP, non-Linux, watching
		// off) an off-screen change can take a while to show.
		treeChanged := !rootChanged && treeChildrenChanged(fetched, childBaseline)
		if !rootChanged && !treeChanged {
			return
		}
		// The re-root reattaches every expanded dir from memory: baseline for dirs not re-listed
		// this tick, fresh results on top. Baseline-filled dirs diff equal, so they get no marks.
		children := make(map[string]panel.TreePrefetchResult, len(childBaseline)+len(fetched))
		for id, es := range childBaseline {
			children[id] = panel.TreePrefetchResult{Entries: es}
		}
		maps.Copy(children, fetched)
		probes := a.probeListingPath(listingLoc)
		_ = tcellshim.Wake(a.screen, panelRefreshApplyPayload{
			PanelID:              panelID,
			Path:                 listingLoc,
			Entries:              entries,
			GitignoreActive:      gitignoreActive,
			DotfilesHiddenActive: dotfilesHiddenActive,
			ListingEpoch:         epoch,
			Probes:               probes,
			TreeChildren:         children,
			TreeFetched:          fetched,
			TreeChanged:          treeChanged,
			SkipIndexDrift:       skipDrift,
		})
	}(panelID, snap, path, epoch, baseline)
	return false
}

// panelDirGonePayload reports that a background re-list found the panel's own directory missing.
type panelDirGonePayload struct {
	PanelID int
	Path    pathloc.Path
}

// applyPanelDirGone moves the panel up from a directory another program deleted: a full refresh
// lists it once more and climbs to the nearest existing ancestor (applyOnePanelAsyncLoad toasts).
// Under the gate of the periodic tick, which asks again if it drops this one.
func (a *App) applyPanelDirGone(p panelDirGonePayload) {
	pan := a.panelByID(p.PanelID)
	if pan == nil || !pan.Path.Equal(p.Path) || pan.Loading.Pending() ||
		a.model.ViewMode != ui.ViewBrowser || a.model.ModalDialogOpen() {
		return
	}
	if err := pan.Refresh(a.panelViewportRows(p.PanelID)); err != nil {
		a.setErrorMessage("List failed", err)
	}
}

func (a *App) applyPanelListingRefresh(p panelRefreshApplyPayload) bool {
	pan := a.panelByID(p.PanelID)
	if pan == nil {
		return false
	}
	if !pan.Path.Equal(p.Path) {
		return false
	}
	// A pending load is newer than this read. Applying this one would bump the epoch and get
	// that load's result dropped as stale, leaving rows that are already gone.
	if pan.Loading.Pending() {
		return false
	}
	if p.ListingEpoch != pan.ListingEpoch {
		return false
	}
	if !p.TreeChanged && fsbackend.EntriesListingEqual(p.Entries, panel.BackendEntriesFromPanel(pan.Entries)) {
		return false
	}
	pan.GitignoreActive = p.GitignoreActive
	pan.DotfilesHiddenActive = p.DotfilesHiddenActive
	pan.SkipIndexDrift = p.SkipIndexDrift
	dirty, err := pan.ApplyPeriodicRefresh(p.Path, p.Entries, a.panelViewportRows(p.PanelID), p.Probes, p.TreeChildren, p.TreeChanged)
	pan.SkipIndexDrift = false
	if err != nil {
		return false
	}
	a.startPrefetchedTreeDiskScans(p.PanelID, p.TreeFetched)
	return dirty
}
