// Package dedup owns the full-screen "find duplicates within a single directory" view.
package dedup

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/quickfilter"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/apphandler/hashwalk"
	"github.com/paranoidi/paras-commander/internal/apphandler/host"
	comparepkg "github.com/paranoidi/paras-commander/internal/compare"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/diskusage"
	"github.com/paranoidi/paras-commander/internal/fileindex"
	"github.com/paranoidi/paras-commander/internal/fsbackend"
	"github.com/paranoidi/paras-commander/internal/gitignore"
	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/sched"
	"github.com/paranoidi/paras-commander/internal/selstrip"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/menu"
)

// Deps wires the dedup handler at app construction.
type Deps struct {
	Host       Host
	Screen     tcell.Screen
	Model      *ui.Model
	Config     config.Config
	Gitignore  *gitignore.Cache
	DiskIgnore diskusage.ShouldIgnoreFolder
	FileIndex  *fileindex.Index
}

// Host is the app shell surface dedup needs.
type Host interface {
	host.PanelNavigationHost
	EnqueueDeleteJob(paths []string, removeEmptyDirs bool, emptyDirStops []pathloc.Path)
	// AddTaskJob queues a task job working on sources.
	AddTaskJob(task *jobs.Task, sources []pathloc.Path)
	SetTransientMessage(text string, urgency ui.MessageUrgency)
	DedupMenuDefinitions() []menu.Definition
	BrowserMenuDefinitions() []menu.Definition
	// Config returns the App's live config; filter case/cycle settings can change at runtime.
	Config() config.Config
}

// WakePayload wakes PollEvent when the dedup session updates.
type WakePayload struct{}

// NavFlushPayload wakes PollEvent when the held-nav hold releases.
type NavFlushPayload struct{}

// Handler owns the dedup full-screen view.
type Handler struct {
	host       Host
	screen     tcell.Screen
	model      *ui.Model
	config     config.Config
	gitignore  *gitignore.Cache
	diskIgnore diskusage.ShouldIgnoreFolder
	fileIndex  *fileindex.Index

	session *comparepkg.DedupSession
	// outsideOf is the host dir whose copies elsewhere in the index the view lists
	// (OpenOutside); "" = plain scan. Close keeps it so Refresh and ReopenPreservingState
	// stay in the mode; every plain scan clears it (openPlain).
	outsideOf string
	// indexCheck is the disk check of the latest scan's index query (nil: a disk scan).
	indexCheck *indexCheck
	wake       host.WakeCoalescer
	pending    *dedupPendingState
	// pendingKeep is the directory keep the Keep Directory dialog is asking about.
	pendingKeep *pendingDirKeep
	// hashedRoot is the scan root of a finished HashPotential job, set from its goroutine:
	// PollUpdates reopens the results if they still show that root.
	hashedRoot atomic.Pointer[pathloc.Path]

	// nav, while held, defers the copies pane / group hint rebuild (and, via the app, the
	// browse-panel reload) until the cursor key is released; DedupView.SourceStale marks a
	// pending rebuild. navRepeat is true when the current key arrived while nav was already
	// held (a key repeat); the first press is applied immediately.
	nav       sched.Hold
	navRepeat bool

	verifyMu   sync.Mutex
	verifyGen  int
	verifyProg atomic.Int64    // files checked by the running verify
	verifyDone map[string]bool // missing paths from the latest finished verify; nil = none ready
}

// indexCheck is written by the index query goroutine of one scan.
type indexCheck struct {
	// percent is how much of the files is checked, plus one (0: not started); leftOut is how many the
	// check kept out of the results.
	percent, leftOut atomic.Int64
}

// dedupPendingState carries marks/keeps/tree state across a rescan so returning
// from a compare-directories detour restores the view for paths still present.
type dedupPendingState struct {
	marked, kept                        map[string]bool
	mainCollapsed, copiesCollapsed      map[string]bool
	treeDirs, sortByWasted, ignoreEmpty bool
	groupFilter                         func(comparepkg.DedupGroup) bool
	nameFilterLabel                     string
	prevExpandable                      []string
	mainRowID, mainRowAbsKey            string
	focusCopies                         bool
	copiesRowID, copiesRowAbsKey        string
}

// New constructs a dedup handler.
func New(d Deps) *Handler {
	return &Handler{
		host:       d.Host,
		screen:     d.Screen,
		model:      d.Model,
		config:     d.Config,
		gitignore:  d.Gitignore,
		diskIgnore: d.DiskIgnore,
		fileIndex:  d.FileIndex,
	}
}

func (h *Handler) postWake() {
	h.wake.Post(h.screen, WakePayload{})
}

func (h *Handler) activePanelPath() pathloc.Path {
	return h.model.BrowserPanel(h.model.ActivePanel).Path
}

// Open brings back the kept results (via the Show/Rescan dialog) only when the
// active panel is exactly the scan's root; any other directory starts a fresh
// scan there, replacing the kept results.
//
// With directories selected in the active (local) panel it first asks whether to
// scan the current directory or only the selected directories.
func (h *Handler) Open() {
	if ui.IsAuxiliaryView(h.model.ViewMode) && h.model.ViewMode != ui.ViewDedup {
		return
	}
	path := h.activePanelPath()
	p := h.model.BrowserPanel(h.model.ActivePanel)
	if len(p.SelectedDirPaths) > 0 && (path.IsLocal() || path.Scheme() == pathloc.SchemeFileIndex) {
		dirs := slices.Sorted(maps.Keys(p.SelectedDirPaths))
		h.model.DedupReturnDialog = dialog.DedupReturnDialogState{Open: true, Dir: path.String(), ScopeDirs: dirs}
		return
	}
	h.openCurrent()
}

// openCurrent scans the active panel's directory, or offers the kept results when
// they are for exactly that directory. The list of a flat tag view has no directory to scan.
func (h *Handler) openCurrent() {
	path := h.activePanelPath()
	if host.RefuseTagList(h.host, path) {
		return
	}
	// Outside-mode results answer a different question, even at the index root.
	if h.outsideOf != "" || !h.HasResults() || !path.Equal(h.model.DedupSnapshot.Root) {
		h.openPlain(path, nil)
		return
	}
	h.model.DedupReturnDialog = dialog.DedupReturnDialogState{Open: true}
}

// openPlain starts a plain scan of root, leaving copies-outside mode.
func (h *Handler) openPlain(root pathloc.Path, only []string) {
	h.outsideOf = ""
	h.openRoot(root, only)
}

// OpenOutside opens the results view over the files under dir (a host path) that also have a
// copy elsewhere in the index; the scan is rooted at the index root.
func (h *Handler) OpenOutside(dir string) {
	if ui.IsAuxiliaryView(h.model.ViewMode) && h.model.ViewMode != ui.ViewDedup {
		return
	}
	root, err := pathloc.FileIndex("/")
	if err != nil {
		h.host.SetTransientMessage(err.Error(), ui.MessageUrgencyError)
		return
	}
	h.outsideOf = dir
	h.openRoot(root, nil)
}

// OpenIndexed opens the results view over the indexed files under dir (a host path), whatever
// the active panel is: always a fresh index query, never a disk walk.
// ponytail: directories selected in a local panel are ignored (a fileindex:// panel still gets the
// scope dialog via Open); upgrade path is mapping the selection to `only`.
func (h *Handler) OpenIndexed(dir string) {
	if ui.IsAuxiliaryView(h.model.ViewMode) && h.model.ViewMode != ui.ViewDedup {
		return
	}
	if h.activePanelPath().Scheme() == pathloc.SchemeFileIndex {
		h.Open()
		return
	}
	root, err := pathloc.FileIndex(dir)
	if err != nil {
		h.host.SetTransientMessage(err.Error(), ui.MessageUrgencyError)
		return
	}
	h.openPlain(root, nil)
}

// HasResults reports whether a finished scan's results are kept in memory.
func (h *Handler) HasResults() bool {
	return h.session == nil && h.model.DedupSnapshot.Phase == comparepkg.DedupDone
}

// ShowKept switches to the dedup view over the kept results; no-op without any.
func (h *Handler) ShowKept() {
	if !h.HasResults() {
		return
	}
	h.model.ViewMode = ui.ViewDedup
	h.model.MenuDefinitions = h.host.DedupMenuDefinitions()
	h.model.Menu.ActiveMenu = menu.DefaultIndexDedup()
}

// VerifyAndShowKept shows the kept results at once and re-stats every file in
// the background; PollUpdates shows progress in the title and, when the check
// finishes, drops vanished files. Index results are queried and checked again instead: the index
// still lists vanished files.
func (h *Handler) VerifyAndShowKept() {
	if !h.HasResults() {
		return
	}
	if h.model.DedupSnapshot.Root.Scheme() == pathloc.SchemeFileIndex {
		h.ReopenPreservingState()
		return
	}
	h.ShowKept()
	var paths []pathloc.Path
	for _, g := range h.model.DedupSnapshot.Groups {
		for _, f := range g.Files {
			paths = append(paths, f.Abs)
		}
	}
	h.verifyMu.Lock()
	h.verifyGen++
	gen := h.verifyGen
	h.verifyDone = nil
	h.verifyMu.Unlock()
	h.verifyProg.Store(0)
	h.model.DedupView.RecheckDone, h.model.DedupView.RecheckTotal = 0, len(paths)
	h.syncDedupList()
	h.ensureSelectionVisible(0)
	go func() {
		missing := map[string]bool{}
		last := time.Now()
		for i, p := range paths {
			if _, err := fsbackend.Default().Stat(context.Background(), p); err != nil {
				missing[p.String()] = true
			}
			h.verifyProg.Store(int64(i + 1))
			if time.Since(last) >= 50*time.Millisecond {
				last = time.Now()
				h.postWake()
			}
		}
		h.verifyMu.Lock()
		if h.verifyGen == gen {
			h.verifyDone = missing
		}
		h.verifyMu.Unlock()
		h.postWake()
	}()
}

// applyVerified publishes check progress and consumes a finished result; true
// when the view changed.
func (h *Handler) applyVerified() bool {
	st := &h.model.DedupView
	h.verifyMu.Lock()
	missing := h.verifyDone
	h.verifyDone = nil
	h.verifyMu.Unlock()
	if missing == nil {
		if st.RecheckTotal > 0 && h.HasResults() {
			st.RecheckDone = int(h.verifyProg.Load())
			return true
		}
		return false
	}
	st.RecheckDone, st.RecheckTotal = 0, 0
	if !h.HasResults() {
		return false
	}
	for abs := range missing {
		h.setKept(abs, false)
	}
	h.model.DedupSnapshot = h.model.DedupSnapshot.WithoutPaths(missing)
	if len(h.model.DedupSnapshot.Groups) == 0 {
		h.Close()
		h.host.SetTransientMessage("Duplicates: all files gone", ui.MessageUrgencyInfo)
		return true
	}
	// Re-apply marks for survivors only (WithoutPaths drops whole groups too).
	oldMarked := st.Marked
	h.resetMarked()
	for _, g := range h.model.DedupSnapshot.Groups {
		for _, f := range g.Files {
			if abs := f.Abs.String(); oldMarked[abs] {
				h.setMark(abs, g.Size, true)
			}
		}
	}
	h.syncDedupList()
	h.ensureSelectionVisible(0)
	return true
}

// Leave returns to the browser but keeps the results for Open/ShowKept.
func (h *Handler) Leave() {
	if h.model.ViewMode == ui.ViewDedup {
		h.model.ViewMode = ui.ViewBrowser
		h.model.MenuDefinitions = h.host.BrowserMenuDefinitions()
		h.model.Menu.ActiveMenu = menu.DefaultIndex()
	}
}

// startDedup is a test seam for capturing the options openRoot builds.
var startDedup = comparepkg.StartDedup

// openRoot cancels any previous scan and starts a new one on root. Walk options
// (hidden files, volume gate) still come from the active panel — panels cannot
// navigate while the dedup or compare view is open.
// openRoot starts a scan of root; a non-empty only limits it to those subtrees
// (slash paths relative to root, see compare.WalkOptions.Only).
func (h *Handler) openRoot(root pathloc.Path, only []string) {
	h.Close()

	p := h.model.BrowserPanel(h.model.ActivePanel)
	if root.IsZero() {
		h.host.SetTransientMessage("Find duplicates: panel needs a path", ui.MessageUrgencyError)
		return
	}
	indexed := root.Scheme() == pathloc.SchemeFileIndex
	h.indexCheck = nil
	if !root.IsLocal() && !indexed {
		h.host.SetTransientMessage(pathloc.Unavailable("Find duplicates", root), ui.MessageUrgencyError)
		return
	}

	h.model.DedupView = ui.DedupViewState{
		Marked:                map[string]bool{},
		Kept:                  map[string]bool{},
		Cache:                 &ui.DedupCache{},
		IgnoreEmpty:           true,
		TreeDirs:              true,
		DirsCollapsePending:   true,
		GroupsCollapsePending: true,
		OutsideOf:             h.outsideOf,
	}
	h.model.DedupProgressDialog = dialog.DedupProgressDialogState{Open: true}

	volGate := diskusage.ListingVolumeGate{}
	if h.config.Compare.StayOnVolumeDefault {
		volGate = diskusage.ListingVolumeGate{
			Enabled: p.ListingDeviceValid,
			RefDev:  p.ListingDevice,
			Valid:   p.ListingDeviceValid,
		}
	}
	hs := hashwalk.FromCompareConfig(h.config.Compare, h.diskIgnore, volGate)

	opts := comparepkg.DedupOptions{
		Walk: comparepkg.WalkOptions{
			ShowHidden:    p.ShowHidden,
			Gitignore:     h.gitignore,
			ShouldSkipDir: hs.ShouldSkip,
			Only:          only,
		},
		ReadWorkers:       h.config.AdaptiveIO.Params(),
		ReadBufferBytes:   hs.ReadBufferBytes,
		ConfirmHashBytes:  h.config.Dedup.HashConfirmBytes,
		FileProgressBytes: h.config.Dedup.FileProgressBytes,
		ChunkBytes:        hs.ChunkBytes,
		FirstChunkBytes:   hs.FirstChunkBytes,
		CacheFile:         comparepkg.DefaultHashCachePath(),
		OnUpdate:          func(_ comparepkg.DedupSnapshot) { h.postWake() },
	}
	if indexed {
		opts.CacheFile, opts.ConfirmHashBytes = "", 0
		check := &indexCheck{}
		h.indexCheck = check
		progress := func(done, total int) {
			if pct := int64(done*100/total) + 1; check.percent.Swap(pct) != pct {
				h.postWake()
			}
		}
		query := func(ctx context.Context) ([]comparepkg.FileRecord, map[string][32]byte, int, error) {
			return h.fileIndex.DedupFiles(ctx, root, only, progress)
		}
		if outside := h.outsideOf; outside != "" {
			opts.IndexedPartial = true
			query = func(ctx context.Context) ([]comparepkg.FileRecord, map[string][32]byte, int, error) {
				return h.fileIndex.DedupOutside(ctx, outside, progress)
			}
		}
		opts.Indexed = func(ctx context.Context) ([]comparepkg.FileRecord, map[string][32]byte, error) {
			files, hashes, leftOut, err := query(ctx)
			check.leftOut.Store(int64(leftOut))
			return files, hashes, err
		}
	}
	h.session = startDedup(context.Background(), root, opts)
	h.model.DedupSnapshot = h.session.Snapshot()
}

// Close cancels the scan and returns to the browser.
func (h *Handler) Close() {
	h.pending = nil
	h.verifyMu.Lock()
	h.verifyGen++
	h.verifyDone = nil
	h.verifyMu.Unlock()
	if h.session != nil {
		h.session.Close()
		h.session = nil
	}
	if h.model.ViewMode == ui.ViewDedup {
		h.model.ViewMode = ui.ViewBrowser
		h.model.MenuDefinitions = h.host.BrowserMenuDefinitions()
		h.model.Menu.ActiveMenu = menu.DefaultIndex()
	}
	h.model.DedupProgressDialog = dialog.DedupProgressDialogState{}
	h.model.DedupReturnDialog = dialog.DedupReturnDialogState{}
	h.model.DedupView = ui.DedupViewState{}
	h.model.DedupSnapshot = comparepkg.DedupSnapshot{}
	h.model.DedupList = nil
	h.model.DedupCopiesList = nil
}

// PollUpdates applies the latest session snapshot. Returns true when the UI should repaint.
func (h *Handler) PollUpdates(_ WakePayload) bool {
	_ = h.wake.Take()
	if root := h.hashedRoot.Swap(nil); root != nil && h.session == nil &&
		h.model.ViewMode == ui.ViewDedup && h.model.DedupSnapshot.Root.Equal(*root) {
		h.ReopenPreservingState()
		return true
	}
	if h.applyVerified() {
		return true
	}
	if h.session == nil {
		return false
	}
	snap := h.session.Snapshot()
	h.model.DedupSnapshot = snap
	if h.indexCheck != nil {
		if pct := h.indexCheck.percent.Load(); pct > 0 {
			h.model.DedupProgressDialog.Query = fmt.Sprintf("Checking files on disk%s %d%%", string(primitive.Ellipsis), pct-1)
		}
	}

	switch snap.Phase {
	case comparepkg.DedupDone:
		h.enterResultsView()
		return true
	case comparepkg.DedupError:
		msg := snap.Err
		if msg == "" {
			msg = "Find duplicates failed"
		}
		h.finishScan(msg, ui.MessageUrgencyError)
		return true
	case comparepkg.DedupCanceled:
		h.finishScan("", ui.MessageUrgencyInfo)
		return true
	default:
		return true
	}
}

func (h *Handler) enterResultsView() {
	h.session = nil
	snap := h.model.DedupSnapshot.WithTrimmedDisplayRoot()
	h.model.DedupSnapshot = snap
	if snap.DisplayRootTrimmed() {
		h.host.SetTransientMessage("Duplicates view re-rooted", ui.MessageUrgencyInfo)
	}
	h.model.DedupProgressDialog = dialog.DedupProgressDialogState{}
	h.ShowKept()
	h.applyPending(snap)
	h.syncDedupList()
	h.restorePendingCursor()
	h.ensureSelectionVisible(0)
	if h.indexCheck == nil {
		return
	}
	if n := h.indexCheck.leftOut.Load(); n > 0 {
		files, why := "1 file", "gone from disk or changed since the last scan"
		if n > 1 {
			files = fmt.Sprintf("%d files", n)
		}
		if h.outsideOf != "" {
			why = "no copy found on disk"
		}
		h.host.SetTransientMessage(files+" left out: "+why, ui.MessageUrgencyWarn)
	}
}

// applyPending restores tree toggles, collapse maps, and marks/keeps captured by
// ReopenPreservingState, pruning entries no longer present in the new snapshot.
// No-op when no rescan-with-state is pending.
func (h *Handler) applyPending(snap comparepkg.DedupSnapshot) {
	p := h.pending
	if p == nil {
		return
	}
	st := &h.model.DedupView
	st.TreeDirs = p.treeDirs
	st.SortByWasted = p.sortByWasted
	st.IgnoreEmpty = p.ignoreEmpty
	st.GroupFilter, st.NameFilterLabel = p.groupFilter, p.nameFilterLabel
	st.GroupFilterRev++
	st.Main.Collapsed = p.mainCollapsed
	st.Copies.Collapsed = p.copiesCollapsed
	// Only the restored mode keeps its collapse state; the other mode still gets
	// its collapse-all first build. Nodes new in the rescan come up collapsed.
	if p.treeDirs {
		st.DirsCollapsePending = false
	} else {
		st.GroupsCollapsePending = false
	}
	ui.DedupCollapseNewIDs(&st.Main, p.prevExpandable, ui.DedupExpandableIDs(snap, *st))
	for _, g := range snap.Groups {
		for _, f := range g.Files {
			abs := f.Abs.String()
			if p.marked[abs] {
				h.setMark(abs, g.Size, true)
			}
			if p.kept[abs] {
				h.setKept(abs, true)
			}
		}
	}
}

// restorePendingCursor re-locates the main cursor by its pre-rescan row ID (mark
// key fallback) and drops the pending state. Runs after syncDedupList.
func (h *Handler) restorePendingCursor() {
	p := h.pending
	if p == nil {
		return
	}
	h.pending = nil
	st := &h.model.DedupView
	if i := ui.DedupRowIndexByID(h.model.DedupList, p.mainRowID); i >= 0 {
		st.Main.Selected = i
	} else if i := ui.DedupRowIndexByID(h.model.DedupList, p.mainRowAbsKey); i >= 0 {
		st.Main.Selected = i
	}
	h.syncCopies()
	if i := ui.DedupRowIndexByID(h.model.DedupCopiesList, p.copiesRowID); i >= 0 {
		st.Copies.Selected = i
	} else if i := ui.DedupRowIndexByID(h.model.DedupCopiesList, p.copiesRowAbsKey); i >= 0 {
		st.Copies.Selected = i
	}
	if p.focusCopies && len(h.model.DedupCopiesList) > 0 {
		st.FocusCopies = true
	}
}

func (h *Handler) finishScan(message string, urgency ui.MessageUrgency) {
	h.Close()
	if message != "" {
		h.host.SetTransientMessage(message, urgency)
	}
}

// Confirm resumes hashing after the hash-bytes confirmation pause.
func (h *Handler) Confirm() {
	if h.session != nil {
		h.session.Confirm()
	}
}

// Refresh re-runs the scan on the view's root.
func (h *Handler) Refresh() {
	if h.model.ViewMode != ui.ViewDedup {
		return
	}
	h.openRoot(h.model.DedupSnapshot.Root, h.model.DedupSnapshot.Scope)
}

// HashPotential queues a job fully hashing the fast-hashed files of the potential duplicate
// groups the view shows (so the Filter dialog narrows it). The results reopen when it ends.
func (h *Handler) HashPotential() {
	if h.session != nil || h.fileIndex == nil {
		return
	}
	snap := h.model.DedupSnapshot
	var paths []string
	for _, g := range ui.DedupActiveGroups(snap, h.model.DedupView) {
		if !g.Potential {
			continue
		}
		for _, f := range g.Files {
			if p, err := pathloc.IndexHostPath(f.Abs); err == nil {
				paths = append(paths, p)
			}
		}
	}
	if len(paths) == 0 {
		h.host.SetTransientMessage("No potential duplicates to hash", ui.MessageUrgencyInfo)
		return
	}
	root := snap.Root
	task := h.fileIndex.HashPotentialTask(paths, func() {
		h.hashedRoot.Store(&root)
		h.postWake()
	})
	var sources []pathloc.Path
	if host, err := pathloc.IndexHostPath(root); err == nil {
		if loc, err := pathloc.Parse(host); err == nil {
			sources = append(sources, loc)
		}
	}
	h.host.AddTaskJob(task, sources)
	h.host.SetTransientMessage("Hashing potential duplicates queued", ui.MessageUrgencyInfo)
}

// ReopenPreservingState re-scans the previous snapshot root and, once the new
// scan completes, restores marks, keeps, collapse state, and the cursor for
// entries still present in the new results. Used as the return hook when
// compare-directories was opened from this view.
func (h *Handler) ReopenPreservingState() {
	root := h.model.DedupSnapshot.Root
	if root.IsZero() {
		h.Open()
		return
	}
	st := h.model.DedupView
	p := dedupPendingState{
		marked:          st.Marked,
		kept:            st.Kept,
		mainCollapsed:   st.Main.Collapsed,
		copiesCollapsed: st.Copies.Collapsed,
		treeDirs:        st.TreeDirs,
		sortByWasted:    st.SortByWasted,
		ignoreEmpty:     st.IgnoreEmpty,
		groupFilter:     st.GroupFilter,
		nameFilterLabel: st.NameFilterLabel,
		prevExpandable:  ui.DedupExpandableIDs(h.model.DedupSnapshot, st),
	}
	if row, ok := h.paneRow(&h.model.DedupView.Main, h.model.DedupList); ok {
		p.mainRowID, p.mainRowAbsKey = row.ID, row.Value.AbsKey
	}
	p.focusCopies = st.FocusCopies
	if row, ok := h.paneRow(&st.Copies, h.model.DedupCopiesList); ok {
		p.copiesRowID, p.copiesRowAbsKey = row.ID, row.Value.AbsKey
	}
	// Capture above happens before openRoot (its Close prelude wipes the model);
	// pending is set after (the same prelude clears h.pending).
	h.openRoot(root, h.model.DedupSnapshot.Scope)
	if h.session == nil {
		return // openRoot refused; message already shown
	}
	h.pending = &p
}

// CompareDirsFromSelection resolves the directory pair for compare-directories:
// primary = the main-pane selected file's directory, secondary = the directory
// under the copies-pane cursor (dir row → scan root + rel, file row → parent).
// Emits a transient message and returns ok=false when no pair can be formed.
func (h *Handler) CompareDirsFromSelection() (primary, secondary pathloc.Path, ok bool) {
	st := &h.model.DedupView
	mainRow, okMain := h.paneRow(&st.Main, h.model.DedupList)
	if !okMain || mainRow.Value.Kind != ui.DedupRowFile {
		h.host.SetTransientMessage("Compare: select a duplicate file first", ui.MessageUrgencyInfo)
		return pathloc.Path{}, pathloc.Path{}, false
	}
	copyRow, okCopy := h.paneRow(&st.Copies, h.model.DedupCopiesList)
	if !okCopy {
		h.host.SetTransientMessage("Compare: no copies to compare against", ui.MessageUrgencyInfo)
		return pathloc.Path{}, pathloc.Path{}, false
	}
	primary = mainRow.Value.File.Abs.Parent()
	if copyRow.Value.Kind == ui.DedupRowDir {
		dir, err := comparepkg.JoinRel(h.model.DedupSnapshot.EffectiveDisplayRoot(), copyRow.Value.DirRel)
		if err != nil {
			h.host.SetTransientMessage(err.Error(), ui.MessageUrgencyError)
			return pathloc.Path{}, pathloc.Path{}, false
		}
		secondary = dir
	} else {
		secondary = copyRow.Value.File.Abs.Parent()
	}
	return primary, secondary, true
}

// EnsureSelectionVisible scrolls the focused pane's cursor row into view for visibleRows height.
func (h *Handler) EnsureSelectionVisible(visibleRows int) {
	h.ensureSelectionVisible(visibleRows)
}

// applyDedupCollapsePending collapses every expandable node the first time each tree
// mode's results are built. Uses SetCollapsed so switching modes preserves the other
// mode's collapse map entries.
func (h *Handler) applyDedupCollapsePending() {
	st := &h.model.DedupView
	if h.model.DedupSnapshot.Phase != comparepkg.DedupDone {
		return
	}
	if st.TreeDirs && st.DirsCollapsePending {
		for _, id := range ui.DedupExpandableIDs(h.model.DedupSnapshot, *st) {
			st.Main.SetCollapsed(id, true)
		}
		st.DirsCollapsePending = false
	} else if !st.TreeDirs && st.GroupsCollapsePending {
		for _, id := range ui.DedupExpandableIDs(h.model.DedupSnapshot, *st) {
			st.Main.SetCollapsed(id, true)
		}
		st.GroupsCollapsePending = false
	}
}

// syncDedupList rebuilds the main tree rows and, from the main selection, the
// copies pane rows.
func (h *Handler) syncDedupList() {
	st := &h.model.DedupView
	h.applyDedupCollapsePending()
	h.model.DedupList, st.IgnoredEmptyCount = ui.DedupRowsFromSnapshot(h.model.DedupSnapshot, *st)
	h.refilterPane(&st.Main, h.model.DedupList)
	h.syncCopies()
	// Every dedup menu build reads HasPotential, so a rebuild is needed only when it flips.
	if has := ui.DedupHasPotential(h.model.DedupSnapshot, *st); has != st.HasPotential {
		st.HasPotential = has
		if h.model.ViewMode == ui.ViewDedup {
			h.model.MenuDefinitions = h.host.DedupMenuDefinitions() // dims Hash potential duplicates
		}
	}
}

// ArmNavHold (re)starts the held-nav window. The first press applies at once (leading edge);
// presses arriving while the window is still armed are key repeats and defer the
// copies/hints/browse-panel follow until release.
func (h *Handler) ArmNavHold() {
	ms := h.host.Config().UI.KeyRepeatDebounceMS
	if ms <= 0 {
		h.navRepeat = false
		return
	}
	h.navRepeat = h.nav.Held()
	h.nav.Arm(time.Duration(ms)*time.Millisecond, func() {
		_ = tcellshim.Wake(h.screen, NavFlushPayload{})
	})
}

// NavHeld reports whether a repeated nav key is deferring follow-up rebuilds.
func (h *Handler) NavHeld() bool { return h.navRepeat }

// ReleaseNavHold drops the hold now and applies any deferred copies rebuild.
func (h *Handler) ReleaseNavHold() {
	h.nav.Clear()
	h.navRepeat = false
	h.flushCopies()
}

// ApplyNavFlush runs when the hold timer fires; true when deferred work was applied (false
// when a newer key re-armed it or the hold never deferred anything).
func (h *Handler) ApplyNavFlush() bool {
	if h.nav.Held() {
		return false
	}
	deferred := h.navRepeat
	h.navRepeat = false
	h.flushCopies()
	return deferred
}

func (h *Handler) flushCopies() {
	if h.model.DedupView.SourceStale {
		h.syncCopies()
	}
}

// followMainCursor refreshes the copies pane after a main-pane cursor move, or marks it stale
// while a nav key is held.
func (h *Handler) followMainCursor() {
	if h.model.DedupView.FocusCopies {
		return
	}
	if h.navRepeat {
		h.model.DedupView.SourceStale = true
		return
	}
	h.syncCopies()
}

// syncCopies rebuilds the copies pane from the main pane's selected row,
// preserving the copies cursor by row ID when possible.
func (h *Handler) syncCopies() {
	st := &h.model.DedupView
	var prevID string
	if row, ok := h.paneRow(&st.Copies, h.model.DedupCopiesList); ok {
		prevID = row.ID
	}
	st.SourceRow, st.SourceStale = st.Main.Selected, false
	sel, _ := h.paneRow(&st.Main, h.model.DedupList)
	h.model.DedupCopiesList = ui.DedupCopyRows(h.model.DedupSnapshot, sel, st.Copies.Collapsed, st.Cache)
	h.refilterPane(&st.Copies, h.model.DedupCopiesList)
	if i := ui.DedupRowIndexByID(h.model.DedupCopiesList, prevID); i >= 0 {
		st.Copies.Selected = i
	} else {
		st.Copies.Selected = 0
		st.Copies.ListScroll = 0
	}
	if len(h.model.DedupCopiesList) == 0 {
		st.FocusCopies = false
	}
}

func (h *Handler) paneRow(p *ui.DedupPane, rows []ui.DedupRow) (ui.DedupRow, bool) {
	if p.Selected < 0 || p.Selected >= len(rows) {
		return ui.DedupRow{Value: &ui.DedupRowData{}}, false
	}
	return rows[p.Selected], true
}

// focusedPane returns the pane the cursor keys act on plus its rows.
func (h *Handler) focusedPane() (*ui.DedupPane, []ui.DedupRow) {
	st := &h.model.DedupView
	if st.FocusCopies {
		return &st.Copies, h.model.DedupCopiesList
	}
	return &st.Main, h.model.DedupList
}

// selectedRow returns the focused pane's row under the cursor.
func (h *Handler) selectedRow() (ui.DedupRow, bool) {
	pane, rows := h.focusedPane()
	return h.paneRow(pane, rows)
}

// MoveToAdjacentDir moves the focused pane's cursor to the previous (delta -1)
// or next (delta +1) visible directory row. File rows are skipped. When no such
// directory exists the cursor stays put (no wrap).
func (h *Handler) MoveToAdjacentDir(delta int) {
	if delta != -1 && delta != 1 {
		return
	}
	pane, rows := h.focusedPane()
	if len(rows) == 0 {
		return
	}
	for i := pane.Selected + delta; i >= 0 && i < len(rows); i += delta {
		if rows[i].Value.Kind == ui.DedupRowDir {
			pane.Selected = i
			h.followMainCursor()
			return
		}
	}
}

// MoveSelection moves the focused pane's cursor by delta rows (clamped). Main
// pane moves refresh the copies pane.
func (h *Handler) MoveSelection(delta int) {
	if st, rows := h.strip(); st != nil {
		st.Move(delta, len(rows), 0)
		return
	}
	pane, rows := h.focusedPane()
	if len(rows) == 0 {
		return
	}
	pane.Selected = min(max(pane.Selected+delta, 0), len(rows)-1)
	h.followMainCursor()
}

// FocusedFilter returns a copy of the focused pane's quick filter state.
func (h *Handler) FocusedFilter() quickfilter.Filter {
	if st, _ := h.strip(); st != nil {
		return st.Filter
	}
	pane, _ := h.focusedPane()
	return pane.Filter
}

// applyFilter sets the focused pane's query and jumps its cursor to the best match.
// A main-pane jump refreshes the copies pane.
func (h *Handler) applyFilter(query string) {
	pane, rows := h.focusedPane()
	if cur, ok := pane.Filter.Apply(query, dedupRowNames(rows), h.filterOptions()); ok {
		h.setSelected(pane, cur)
	}
}

// refilterPane re-ranks an open filter after pane's rows were rebuilt, since
// match results hold row indices.
func (h *Handler) refilterPane(pane *ui.DedupPane, rows []ui.DedupRow) {
	if pane.Filter.Query != "" {
		pane.Filter.Rebuild(dedupRowNames(rows), h.filterOptions())
	}
}

func dedupRowNames(rows []ui.DedupRow) []string {
	names := make([]string, len(rows))
	for i, r := range rows {
		names[i] = r.Value.Display
	}
	return names
}

// setSelected moves pane's cursor; a main-pane move refreshes the copies pane.
func (h *Handler) setSelected(pane *ui.DedupPane, index int) {
	pane.Selected = index
	if !h.model.DedupView.FocusCopies {
		h.syncCopies()
	}
}

// AppendFilterRune types r into the focused pane's quick filter.
func (h *Handler) AppendFilterRune(r rune) {
	if st, rows := h.strip(); st != nil {
		st.AppendFilterRune(r, selstrip.RowNames(rows), h.filterOptions(), 0)
		return
	}
	pane, _ := h.focusedPane()
	h.applyFilter(pane.Filter.InsertRune(r))
}

// BackspaceFilter deletes the rune before the filter caret.
func (h *Handler) BackspaceFilter() {
	if st, rows := h.strip(); st != nil {
		st.BackspaceFilter(selstrip.RowNames(rows), h.filterOptions(), 0)
		return
	}
	pane, _ := h.focusedPane()
	if next, changed := pane.Filter.Backspace(); changed {
		h.applyFilter(next)
	}
}

// ClearFilter empties the query while the filter stays open.
func (h *Handler) ClearFilter() {
	if st, rows := h.strip(); st != nil {
		st.ClearFilter(selstrip.RowNames(rows), h.filterOptions(), 0)
		return
	}
	h.applyFilter("")
}

// CancelFilter closes the focused pane's quick filter.
func (h *Handler) CancelFilter() {
	if st, rows := h.strip(); st != nil {
		st.CancelFilter(selstrip.RowNames(rows), h.filterOptions(), 0)
		return
	}
	pane, _ := h.focusedPane()
	pane.Filter = quickfilter.Filter{}
}

// CycleFilterMatch steps the focused pane's cursor through filter matches, or
// moves plainly when nothing matches.
func (h *Handler) CycleFilterMatch(delta int) {
	if st, rows := h.strip(); st != nil {
		st.CycleFilterMatch(delta, len(rows), 0, h.filterOptions())
		return
	}
	pane, _ := h.focusedPane()
	if cur, ok := pane.Filter.Cycle(pane.Selected, delta, h.filterOptions()); ok {
		h.setSelected(pane, cur)
		return
	}
	h.MoveSelection(delta)
}

// SelectEdge moves the focused pane's cursor to the first or last row.
func (h *Handler) SelectEdge(last bool) {
	if st, rows := h.strip(); st != nil {
		if last {
			st.Bottom(len(rows), 0)
		} else {
			st.Top(len(rows), 0)
		}
		return
	}
	pane, rows := h.focusedPane()
	if len(rows) == 0 {
		return
	}
	if last {
		pane.Selected = len(rows) - 1
	} else {
		pane.Selected = 0
	}
	h.followMainCursor()
}

// FocusBrowsePanel focuses the browse panel (a mouse click), as cycling to it does.
func (h *Handler) FocusBrowsePanel() { h.focusPane(dedupPaneBrowse) }

// FocusPaneRow focuses the Copies pane (copies) or the main tree and moves that pane's cursor to
// row (a mouse click). A main-pane move refreshes the copies pane.
func (h *Handler) FocusPaneRow(copies bool, row int) {
	if copies {
		h.focusPane(dedupPaneCopies)
	} else {
		h.focusPane(dedupPaneMain)
	}
	pane, rows := h.focusedPane()
	if row < 0 || row >= len(rows) {
		return
	}
	pane.Selected = row
	h.followMainCursor()
}

// SwitchPane cycles focus (Tab): main tree -> copies pane (if non-empty) -> browse panel (Dirs
// view, results ready) -> main tree. FocusCopies keeps naming the source pane while the browse
// panel is focused.
func (h *Handler) SwitchPane() { h.cyclePane(1) }

// SwitchPanePrev cycles focus in reverse: browse panel → copies → main tree → browse panel.
func (h *Handler) SwitchPanePrev() { h.cyclePane(-1) }

// cyclePane moves focus dir steps through main tree (0), copies (1), browse panel (2) and the
// Selected strip (3), skipping an empty copies pane and the browse panel when it is not shown. The
// strip is never a stop here: it is reached only through panel.focus-selected.
func (h *Handler) cyclePane(dir int) {
	avail := [dedupPaneCount]bool{
		true,
		len(h.model.DedupCopiesList) > 0,
		h.model.DedupSnapshot.Phase == comparepkg.DedupDone,
		false, // the Selected strip is reached only through panel.focus-selected
	}
	next := (h.focusedSlot() + dir + dedupPaneCount) % dedupPaneCount
	for !avail[next] {
		next = (next + dir + dedupPaneCount) % dedupPaneCount
	}
	h.dropPaneFilters()
	h.focusPane(next)
}

// dropPaneFilters clears the tree panes' and strip's quick filters and the range anchor on a focus change.
func (h *Handler) dropPaneFilters() {
	st := &h.model.DedupView
	st.Main.Filter, st.Copies.Filter, st.Strip.Filter = quickfilter.Filter{}, quickfilter.Filter{}, quickfilter.Filter{}
	st.RangeAnchor = ""
}

// focusedSlot is the focused pane as a dedupPane* slot.
func (h *Handler) focusedSlot() int {
	switch st := &h.model.DedupView; {
	case st.FocusSelected:
		return dedupPaneSelected
	case st.FocusPanel:
		return dedupPaneBrowse
	case st.FocusCopies:
		return dedupPaneCopies
	}
	return dedupPaneMain
}

// Focus slots cyclePane and focusPane step through.
const (
	dedupPaneMain = iota
	dedupPaneCopies
	dedupPaneBrowse
	dedupPaneSelected
	dedupPaneCount
)

// focusPane focuses pane (a dedupPane* slot). Moving to another pane drops the quick filters and
// the range anchor, as cycling does.
func (h *Handler) focusPane(pane int) {
	if h.focusedSlot() != pane {
		h.dropPaneFilters()
	}
	st := &h.model.DedupView
	st.FocusCopies, st.FocusPanel, st.FocusSelected = pane == dedupPaneCopies, pane == dedupPaneBrowse, pane == dedupPaneSelected
}

// resyncPreservingCursor rebuilds the visible rows and re-locates the main
// cursor by node ID (with the row's mark key as fallback across tree-mode
// switches).
func (h *Handler) resyncPreservingCursor() {
	st := &h.model.DedupView
	var id, absKey string
	if row, ok := h.paneRow(&st.Main, h.model.DedupList); ok {
		id, absKey = row.ID, row.Value.AbsKey
	}
	h.applyDedupCollapsePending()
	h.model.DedupList, st.IgnoredEmptyCount = ui.DedupRowsFromSnapshot(h.model.DedupSnapshot, *st)
	if i := ui.DedupRowIndexByID(h.model.DedupList, id); i >= 0 {
		st.Main.Selected = i
	} else if i := ui.DedupRowIndexByID(h.model.DedupList, absKey); i >= 0 {
		st.Main.Selected = i
	}
	h.syncCopies()
	h.ensureSelectionVisible(0)
}

// ToggleSortOrder flips between order-by-path and most-space-wasted (groups tree).
func (h *Handler) ToggleSortOrder() {
	if h.model.ViewMode != ui.ViewDedup {
		return
	}
	h.model.DedupView.SortByWasted = !h.model.DedupView.SortByWasted
	h.resyncPreservingCursor()
}

// ToggleTreeMode switches between the duplicate-groups tree and the directory
// hierarchy tree. Marks and collapse state are keyed by stable IDs and survive.
func (h *Handler) ToggleTreeMode() {
	if h.model.ViewMode != ui.ViewDedup {
		return
	}
	h.model.DedupView.TreeDirs = !h.model.DedupView.TreeDirs
	h.resyncPreservingCursor()
}

// resyncFocused rebuilds the focused pane after a collapse-state change: the
// copies pane rebuilds alone; the main pane rebuilds everything.
func (h *Handler) resyncFocused() {
	st := &h.model.DedupView
	if st.FocusCopies {
		sel, _ := h.paneRow(&st.Main, h.model.DedupList)
		prev, _ := h.paneRow(&st.Copies, h.model.DedupCopiesList)
		h.model.DedupCopiesList = ui.DedupCopyRows(h.model.DedupSnapshot, sel, st.Copies.Collapsed, st.Cache)
		if i := ui.DedupRowIndexByID(h.model.DedupCopiesList, prev.ID); i >= 0 {
			st.Copies.Selected = i
		}
		h.ensureSelectionVisible(0)
		return
	}
	h.resyncPreservingCursor()
}

// DescendFromSelection handles Right on tree rows. Collapsed directory rows
// expand in place and keep the cursor on the folder; expanded directory rows
// descend into the subtree and land on the first file row in depth-first order,
// expanding collapsed folders along the way without collapsing expanded ones.
// Group headers (file rows with child copies) still toggle expand/collapse.
func (h *Handler) DescendFromSelection() {
	row, ok := h.selectedRow()
	if !ok || !row.HasChildren {
		return
	}
	if row.Value.Kind == ui.DedupRowDir {
		h.descendIntoDir()
		return
	}
	h.toggleExpandableNode()
}

func (h *Handler) toggleExpandableNode() {
	row, ok := h.selectedRow()
	if !ok || !row.HasChildren {
		return
	}
	pane, _ := h.focusedPane()
	expanding := pane.Collapsed[row.ID]
	pane.SetCollapsed(row.ID, !expanding)
	h.resyncFocused()
}

// descendIntoDir expands a collapsed selected directory in place, or when the
// directory is already expanded moves the cursor to the first file descendant
// in flattened tree order. Collapsed intermediate directories on the path are
// expanded; already-expanded directories are left open. When no file exists
// under the directory, the cursor moves to the first direct child row.
func (h *Handler) descendIntoDir() {
	pane, rows := h.focusedPane()
	row, ok := h.paneRow(pane, rows)
	if !ok || row.Value.Kind != ui.DedupRowDir || !row.HasChildren {
		return
	}
	if pane.Collapsed[row.ID] {
		pane.SetCollapsed(row.ID, false)
		h.resyncFocused()
		return
	}
	for {
		dirIdx := pane.Selected
		row, ok = h.paneRow(pane, rows)
		if !ok || row.Value.Kind != ui.DedupRowDir {
			break
		}
		depth := row.Depth
		end := ui.DedupSubtreeEndIndex(rows, dirIdx)
		expandedChild := false
		for i := dirIdx + 1; i < end; i++ {
			child := rows[i]
			if child.Value.Kind == ui.DedupRowFile {
				pane.Selected = i
				if !h.model.DedupView.FocusCopies {
					h.syncCopies()
				}
				return
			}
			if child.Value.Kind == ui.DedupRowDir && child.HasChildren && pane.Collapsed[child.ID] {
				pane.SetCollapsed(child.ID, false)
				h.resyncFocused()
				pane, rows = h.focusedPane()
				expandedChild = true
				break
			}
		}
		if expandedChild {
			continue
		}
		if dirIdx+1 < end && rows[dirIdx+1].Depth == depth+1 {
			pane.Selected = dirIdx + 1
			if !h.model.DedupView.FocusCopies {
				h.syncCopies()
			}
		}
		return
	}
}

// CollapseOrParent collapses the expanded node under the cursor, or moves the
// cursor to the row's parent when it is a leaf or already collapsed.
func (h *Handler) CollapseOrParent() {
	row, ok := h.selectedRow()
	if !ok {
		return
	}
	pane, rows := h.focusedPane()
	if row.HasChildren && row.Expanded {
		pane.SetCollapsed(row.ID, true)
		h.resyncFocused()
		return
	}
	for i := pane.Selected - 1; i >= 0; i-- {
		if rows[i].Depth < row.Depth {
			pane.Selected = i
			break
		}
	}
	h.ensureSelectionVisible(0)
}

// CollapseAll collapses every expandable node in the focused pane; the cursor
// lands on the nearest top-level ancestor of the previously selected row.
func (h *Handler) CollapseAll() {
	st := &h.model.DedupView
	pane, rows := h.focusedPane()
	ancestorID := ""
	if row, ok := h.paneRow(pane, rows); ok {
		ancestorID = row.ID
		if row.Depth > 0 {
			for i := pane.Selected - 1; i >= 0; i-- {
				if rows[i].Depth == 0 {
					ancestorID = rows[i].ID
					break
				}
			}
		}
	}
	var ids []string
	if st.FocusCopies {
		sel, _ := h.paneRow(&st.Main, h.model.DedupList)
		ids = ui.DedupCopyExpandableIDs(h.model.DedupSnapshot, sel, st.Cache)
	} else {
		ids = ui.DedupExpandableIDs(h.model.DedupSnapshot, *st)
	}
	pane.Collapsed = make(map[string]bool, len(ids))
	for _, id := range ids {
		pane.Collapsed[id] = true
	}
	h.resyncFocused()
	pane, rows = h.focusedPane()
	if i := ui.DedupRowIndexByID(rows, ancestorID); i >= 0 {
		pane.Selected = i
	}
	h.ensureSelectionVisible(0)
}

// ExpandAll expands the focused pane like the main file list's full expand-all:
// down to panel.MaxExpandAllShallowDepth levels, and fewer when the result would
// exceed panel.MaxExpandAllTotalRows rows. Nodes at the cutoff stay collapsed.
func (h *Handler) ExpandAll() {
	st := &h.model.DedupView
	pane, _ := h.focusedPane()
	var counts []int // nodes per depth
	var ids []string // expandable nodes, with their depths
	var depths []int
	if st.FocusCopies {
		sel, _ := h.paneRow(&st.Main, h.model.DedupList)
		for _, r := range ui.DedupCopyRows(h.model.DedupSnapshot, sel, nil, st.Cache) {
			for r.Depth >= len(counts) {
				counts = append(counts, 0)
			}
			counts[r.Depth]++
			if r.HasChildren {
				ids, depths = append(ids, r.ID), append(depths, r.Depth)
			}
		}
	} else {
		counts = ui.DedupDepthCounts(h.model.DedupSnapshot, *st)
		ids = ui.DedupExpandableIDs(h.model.DedupSnapshot, *st)
		depths = ui.DedupExpandableDepths(h.model.DedupSnapshot, *st)
	}
	limit := panel.MaxExpandAllShallowDepth
	for ; limit > 0; limit-- {
		n := 0
		for d := 0; d <= limit && d < len(counts); d++ {
			n += counts[d]
		}
		if n <= panel.MaxExpandAllTotalRows {
			break
		}
	}
	collapsed := 0
	for _, d := range depths {
		if d >= limit {
			collapsed++
		}
	}
	pane.Collapsed = nil
	if collapsed > 0 {
		pane.Collapsed = make(map[string]bool, collapsed)
		for i, id := range ids {
			if depths[i] >= limit {
				pane.Collapsed[id] = true
			}
		}
	}
	switch {
	case limit < panel.MaxExpandAllShallowDepth:
		h.host.SetTransientMessage(fmt.Sprintf("Expand all stopped: too many entries (limit %d)", panel.MaxExpandAllTotalRows), ui.MessageUrgencyInfo)
	case pane.Collapsed != nil:
		h.toastExpandDepthLimit()
	}
	h.resyncFocused()
}

// SetCopiesCollapsed expands (collapsed=false) every collapsed folder holding a
// related copy of the main cursor row, or collapses them again (collapsed=true),
// sparing the cursor row's own folders. Dirs mode only; the cursor stays on its row.
func (h *Handler) SetCopiesCollapsed(collapsed bool) {
	st := &h.model.DedupView
	if h.model.ViewMode != ui.ViewDedup || !st.TreeDirs {
		return
	}
	hint, _ := ui.DedupCursorHintDirs(h.model.DedupSnapshot, *st, h.model.DedupList)
	var own string // cursor row's rel path: its ancestors (and itself) stay open
	if row, ok := h.paneRow(&st.Main, h.model.DedupList); ok {
		own = row.Value.DirRel
		if row.Value.Kind == ui.DedupRowFile {
			own = row.Value.File.Rel
		}
	}
	changed := false
	for rel := range hint {
		id := "d:" + rel
		if st.Main.Collapsed[id] == collapsed || (collapsed && (own == rel || strings.HasPrefix(own, rel+"/"))) {
			continue
		}
		st.Main.SetCollapsed(id, collapsed)
		changed = true
	}
	if changed {
		h.resyncPreservingCursor()
	}
}

func (h *Handler) toastExpandDepthLimit() {
	h.host.SetTransientMessage(fmt.Sprintf("Expand all is limited to depth %d", panel.MaxExpandAllShallowDepth), ui.MessageUrgencyInfo)
}

// CollapseLevel collapses the focused pane by one level like the main list's
// panel.tree-collapse-all: every expanded node with no expanded descendant (the
// deepest open point of its branch) is collapsed. The cursor stays on its row,
// or moves to its nearest surviving ancestor.
func (h *Handler) CollapseLevel() {
	pane, rows := h.focusedPane()
	var keep []string
	if row, ok := h.paneRow(pane, rows); ok {
		keep = append(keep, row.ID)
		for i, d := pane.Selected-1, row.Depth; i >= 0 && d > 0; i-- {
			if rows[i].Depth < d {
				keep = append(keep, rows[i].ID)
				d = rows[i].Depth
			}
		}
	}
	changed := false
	for i, r := range rows {
		if !r.HasChildren || !r.Expanded {
			continue
		}
		frontier := true
		for _, c := range rows[i+1:] {
			if c.Depth <= r.Depth {
				break
			}
			if c.HasChildren && c.Expanded {
				frontier = false
				break
			}
		}
		if frontier {
			pane.SetCollapsed(r.ID, true)
			changed = true
		}
	}
	if !changed {
		return
	}
	h.resyncFocused()
	pane, rows = h.focusedPane()
	for _, id := range keep {
		if i := ui.DedupRowIndexByID(rows, id); i >= 0 {
			pane.Selected = i
			break
		}
	}
	h.ensureSelectionVisible(0)
}

// ExpandLevel expands the focused pane by one level like the main list's
// panel.tree-expand-all-shallow: every collapsed node at the shallowest depth
// that has one. Stops at panel.MaxExpandAllShallowDepth with an info toast.
func (h *Handler) ExpandLevel() {
	pane, rows := h.focusedPane()
	depth := -1
	for _, r := range rows {
		if r.HasChildren && !r.Expanded && (depth < 0 || r.Depth < depth) {
			depth = r.Depth
		}
	}
	if depth < 0 {
		return
	}
	if depth >= panel.MaxExpandAllShallowDepth {
		h.toastExpandDepthLimit()
		return
	}
	for _, r := range rows {
		if r.HasChildren && !r.Expanded && r.Depth == depth {
			pane.SetCollapsed(r.ID, false)
		}
	}
	h.resyncFocused()
}

// ToggleIgnoreEmpty flips whether zero-byte duplicate groups are hidden.
func (h *Handler) ToggleIgnoreEmpty() {
	if h.model.ViewMode != ui.ViewDedup {
		return
	}
	st := &h.model.DedupView
	prevIDs := ui.DedupExpandableIDs(h.model.DedupSnapshot, *st)
	st.IgnoreEmpty = !st.IgnoreEmpty
	ui.DedupCollapseNewIDs(&st.Main, prevIDs, ui.DedupExpandableIDs(h.model.DedupSnapshot, *st))
	h.model.MenuDefinitions = h.host.DedupMenuDefinitions()
	h.syncDedupList()
	h.ensureSelectionVisible(0)
}

// SetGroupFilter sets (or, with nil, clears) the Filter dialog's group predicate and its
// border label.
func (h *Handler) SetGroupFilter(fn func(g comparepkg.DedupGroup) bool, label string) {
	if h.model.ViewMode != ui.ViewDedup {
		return
	}
	st := &h.model.DedupView
	prevIDs := ui.DedupExpandableIDs(h.model.DedupSnapshot, *st)
	st.GroupFilter, st.NameFilterLabel = fn, label
	st.GroupFilterRev++
	ui.DedupCollapseNewIDs(&st.Main, prevIDs, ui.DedupExpandableIDs(h.model.DedupSnapshot, *st))
	h.syncDedupList()
	h.ensureSelectionVisible(0)
}

// ensureSelectionVisible scrolls the focused pane by visibleRows (the caller measured that
// pane's own rect); the other pane only clamps, since its height differs.
func (h *Handler) ensureSelectionVisible(visibleRows int) {
	st := &h.model.DedupView
	mainRows, copiesRows, stripRows := visibleRows, 0, 0
	switch {
	case st.FocusSelected:
		mainRows, stripRows = 0, visibleRows
	case st.FocusCopies:
		mainRows, copiesRows = 0, visibleRows
	}
	st.Strip.Clamp(len(h.stripRows()), stripRows)
	st.Main.EnsureSelectionVisible(len(h.model.DedupList), mainRows)
	st.Copies.EnsureSelectionVisible(len(h.model.DedupCopiesList), copiesRows)
}

// setMark adds/removes one file's delete mark, keeping count and reclaim bytes in sync.
func (h *Handler) setMark(absKey string, size int64, on bool) {
	st := &h.model.DedupView
	if st.Marked == nil {
		st.Marked = map[string]bool{}
	}
	switch {
	case on && !st.Marked[absKey]:
		st.Marked[absKey] = true
		st.MarkedCount++
		st.MarkedReclaimBytes += size
		st.NoteMarkChange(h.model.DedupSnapshot, absKey, false, true)
	case !on && st.Marked[absKey]:
		delete(st.Marked, absKey)
		st.MarkedCount--
		st.MarkedReclaimBytes -= size
		st.NoteMarkChange(h.model.DedupSnapshot, absKey, false, false)
	}
}

// setKept adds/removes one file's keep designation. Every change to Kept goes
// through here (or resetMarks) so the cached dir counters follow or recount.
func (h *Handler) setKept(absKey string, on bool) {
	st := &h.model.DedupView
	if st.Kept[absKey] == on {
		return
	}
	if on {
		if st.Kept == nil {
			st.Kept = map[string]bool{}
		}
		st.Kept[absKey] = true
	} else {
		delete(st.Kept, absKey)
	}
	st.NoteMarkChange(h.model.DedupSnapshot, absKey, true, on)
}

// resetMarked drops every delete mark (not the keeps) and their totals.
func (h *Handler) resetMarked() {
	st := &h.model.DedupView
	st.Marked, st.MarkedCount, st.MarkedReclaimBytes = map[string]bool{}, 0, 0
	st.MarksRev++
}

// resetMarks drops every delete mark and keep designation.
func (h *Handler) resetMarks() {
	h.resetMarked()
	h.model.DedupView.Kept = map[string]bool{}
}

// ToggleMark flips the delete mark on the selected file. Directory rows use
// SelectToggleAndAdvance (Insert) for folder bulk mark in both panes.
func (h *Handler) ToggleMark() {
	row, ok := h.selectedRow()
	if !ok || row.Value.Kind != ui.DedupRowFile {
		return
	}
	st := h.model.DedupView
	h.setMark(row.Value.AbsKey, row.Value.Size, !st.Marked[row.Value.AbsKey])
}

// SelectToggleAndAdvance toggles delete marks on the focused row and moves the
// cursor. In the file-tree pane, directory rows recursively mark or clear all
// duplicate files under the folder, then skip to the next directory row. The
// copies pane uses the same folder behavior for copy files under the folder.
func (h *Handler) SelectToggleAndAdvance() {
	row, ok := h.selectedRow()
	if !ok {
		return
	}
	st := &h.model.DedupView
	if row.Value.Kind == ui.DedupRowDir {
		if st.FocusCopies && h.copiesFollowFile() {
			h.toggleCopiesFolderMarks(row)
		} else {
			h.toggleMainFolderMarks(row) // main pane, or twin-directory copies: every duplicate under the folder
		}
		pane, rows := h.focusedPane()
		h.setSelected(pane, min(ui.DedupNextDirRowIndex(rows, pane.Selected), len(rows)-1))
		return
	}
	if row.Value.Kind != ui.DedupRowFile {
		return
	}
	if st.Kept[row.Value.AbsKey] {
		h.host.SetTransientMessage("Kept file can not be selected", ui.MessageUrgencyWarn)
		return
	}
	h.setMark(row.Value.AbsKey, row.Value.Size, !st.Marked[row.Value.AbsKey])
	h.MoveSelection(1)
}

// SelectRange is panel.select-range over the focused pane's visible rows. The first press
// anchors the cursor's file row (RangeStarted) and moves the cursor down; the next press marks
// every unkept file row between anchor and cursor and clears the anchor (RangeDone). A kept
// file warns like Insert; directory rows and the browse panel are ignored. If the anchor row is
// no longer visible the press re-anchors.
func (h *Handler) SelectRange() (res primitive.RangeResult, added int) {
	st := &h.model.DedupView
	row, ok := h.selectedRow()
	if st.FocusPanel || !ok || row.Value.Kind != ui.DedupRowFile {
		return primitive.RangeNone, 0
	}
	if st.Kept[row.Value.AbsKey] {
		h.host.SetTransientMessage("Kept file can not be selected", ui.MessageUrgencyWarn)
		return primitive.RangeNone, 0
	}
	pane, rows := h.focusedPane()
	ai := primitive.RangeAnchorIndex(len(rows), st.RangeAnchor, func(i int) string { return rows[i].Value.AbsKey })
	if ai < 0 {
		st.RangeAnchor = row.Value.AbsKey
		h.MoveSelection(1)
		return primitive.RangeStarted, 0
	}
	for i := min(ai, pane.Selected); i <= max(ai, pane.Selected); i++ {
		d := rows[i].Value
		if d.Kind != ui.DedupRowFile || st.Kept[d.AbsKey] {
			continue
		}
		if !st.Marked[d.AbsKey] {
			added++
		}
		h.setMark(d.AbsKey, d.Size, true)
	}
	st.RangeAnchor = ""
	return primitive.RangeDone, added
}

// ToggleCopiesPaneSelectAll marks every copy-pane file for the current main
// selection, or clears those marks when they are all already marked. No-op when
// the copies pane is not focused or has no rows.
func (h *Handler) ToggleCopiesPaneSelectAll() {
	st := &h.model.DedupView
	if !st.FocusCopies || len(h.model.DedupCopiesList) == 0 {
		return
	}
	mainSel, ok := h.paneRow(&st.Main, h.model.DedupList)
	if !ok {
		return
	}
	files := ui.DedupCopyPaneFiles(h.model.DedupSnapshot, mainSel)
	if len(files) == 0 {
		return
	}
	unmark := true
	for _, f := range files {
		if !st.Marked[f.Abs.String()] {
			unmark = false
			break
		}
	}
	gi := mainSel.Value.GroupIdx
	size := int64(0)
	if gi >= 0 && gi < len(h.model.DedupSnapshot.Groups) {
		size = h.model.DedupSnapshot.Groups[gi].Size
	}
	for _, f := range files {
		abs := f.Abs.String()
		if !unmark && st.Kept[abs] {
			continue
		}
		h.setMark(abs, size, !unmark)
	}
}

func (h *Handler) toggleMainFolderMarks(dirRow ui.DedupRow) {
	byGroup := ui.DedupSnapshotFilesUnderDir(h.model.DedupSnapshot, h.model.DedupView, dirRow.Value.DirRel)
	if len(byGroup) == 0 {
		return
	}
	st := h.model.DedupView
	clear := false
	for _, files := range byGroup {
		for _, f := range files {
			if st.Marked[f.Abs.String()] {
				clear = true
				break
			}
		}
		if clear {
			break
		}
	}
	for gi, files := range byGroup {
		size := h.model.DedupSnapshot.Groups[gi].Size
		for _, f := range files {
			abs := f.Abs.String()
			if !clear && st.Kept[abs] {
				continue
			}
			h.setMark(abs, size, !clear)
		}
	}
}

func (h *Handler) toggleCopiesFolderMarks(dirRow ui.DedupRow) {
	mainSel, ok := h.paneRow(&h.model.DedupView.Main, h.model.DedupList)
	if !ok {
		return
	}
	files := ui.DedupCopyFilesUnderDir(h.model.DedupSnapshot, mainSel, dirRow.Value.DirRel)
	if len(files) == 0 {
		return
	}
	st := h.model.DedupView
	clear := false
	for _, f := range files {
		if st.Marked[f.Abs.String()] {
			clear = true
			break
		}
	}
	gi := mainSel.Value.GroupIdx
	size := int64(0)
	if gi >= 0 && gi < len(h.model.DedupSnapshot.Groups) {
		size = h.model.DedupSnapshot.Groups[gi].Size
	}
	for _, f := range files {
		abs := f.Abs.String()
		if !clear && st.Kept[abs] {
			continue
		}
		h.setMark(abs, size, !clear)
	}
}

func keepAbsSetFromFiles(files []comparepkg.DedupFile) map[string]bool {
	out := make(map[string]bool, len(files))
	for _, f := range files {
		out[f.Abs.String()] = true
	}
	return out
}

func dedupKeepSetsEqual(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

// applyGroupKeep designates keepAbs files as survivors in group gi and marks
// every other group member for deletion. When the group's current keep set
// already equals keepAbs, clears keep and deletion marks for the whole group.
// The second return value is true when an existing keep designation was replaced
// by a different keep set (not toggle-off).
func (h *Handler) applyGroupKeep(gi int, keepAbs map[string]bool) (applied bool, replacedKeep bool) {
	if gi < 0 || gi >= len(h.model.DedupSnapshot.Groups) || len(keepAbs) == 0 {
		return false, false
	}
	g := h.model.DedupSnapshot.Groups[gi]
	st := &h.model.DedupView
	currentKeep := map[string]bool{}
	for _, f := range g.Files {
		if st.Kept[f.Abs.String()] {
			currentKeep[f.Abs.String()] = true
		}
	}
	if dedupKeepSetsEqual(currentKeep, keepAbs) {
		for _, f := range g.Files {
			abs := f.Abs.String()
			h.setKept(abs, false)
			h.setMark(abs, g.Size, false)
		}
		return true, false
	}
	replacedKeep = len(currentKeep) > 0
	for _, f := range g.Files {
		abs := f.Abs.String()
		if keepAbs[abs] {
			h.setKept(abs, true)
			h.setMark(abs, g.Size, false)
		} else {
			h.setKept(abs, false)
			h.setMark(abs, g.Size, true)
		}
	}
	return true, replacedKeep
}

// copiesFollowFile reports whether the copies pane lists one file's duplicate
// group (main selection is a file) rather than a duplicate directory's twins.
func (h *Handler) copiesFollowFile() bool {
	sel, ok := h.paneRow(&h.model.DedupView.Main, h.model.DedupList)
	return ok && sel.Value.Kind == ui.DedupRowFile
}

func (h *Handler) notifyDuplicateKeep(replaced bool) {
	if replaced {
		h.host.SetTransientMessage("Duplicate keep", ui.MessageUrgencyInfo)
	}
}

// pendingDirKeep is a directory keep waiting for the Keep Directory dialog's answer: the keep
// set of every affected group, the groups whose existing keep it would drop, and the pane it
// came from (the cursor step after the answer depends on it).
type pendingDirKeep struct {
	keeps     map[int]map[string]bool
	conflicts map[int]bool
	copies    bool
}

// dirKeepConflicts returns the groups in keeps whose current keep set holds a file outside the
// new one: applying would silently drop that keep. A current keep equal to the new set (toggle
// off) or inside it is no conflict.
func (h *Handler) dirKeepConflicts(keeps map[int]map[string]bool) map[int]bool {
	var out map[int]bool
	for gi, keepAbs := range keeps {
		for _, f := range h.model.DedupSnapshot.Groups[gi].Files {
			if abs := f.Abs.String(); h.model.DedupView.Kept[abs] && !keepAbs[abs] {
				if out == nil {
					out = map[int]bool{}
				}
				out[gi] = true
				break
			}
		}
	}
	return out
}

// applyDirKeeps applies every group's keep set except the skipped groups, and reports whether an
// existing keep was replaced.
func (h *Handler) applyDirKeeps(keeps map[int]map[string]bool, skip map[int]bool) (replaced bool) {
	for gi, keepAbs := range keeps {
		if skip[gi] {
			continue
		}
		if _, r := h.applyGroupKeep(gi, keepAbs); r {
			replaced = true
		}
	}
	return replaced
}

// advanceAfterDirKeep moves the cursor past the folder just kept: the next folder row in the
// copies pane, else past the folder's subtree in the focused pane (its rows are kept now too).
func (h *Handler) advanceAfterDirKeep(copies bool) {
	st := &h.model.DedupView
	pane, rows := h.focusedPane()
	if copies {
		next := ui.DedupNextDirRowIndex(rows, st.Copies.Selected)
		if next >= len(rows) {
			next = len(rows) - 1
		}
		st.Copies.Selected = next
		return
	}
	if next := ui.DedupSubtreeEndIndex(rows, pane.Selected); next < len(rows) {
		pane.Selected = next
		h.followMainCursor()
	}
}

// startDirKeep keeps a directory: applied at once when it drops no existing keep, otherwise the
// Keep Directory dialog asks first and the answer applies it (ResolveDirKeep).
func (h *Handler) startDirKeep(keeps map[int]map[string]bool, copies bool, dirRel string) {
	for gi, keepAbs := range keeps {
		if gi < 0 || gi >= len(h.model.DedupSnapshot.Groups) || len(keepAbs) == 0 {
			delete(keeps, gi)
		}
	}
	conflicts := h.dirKeepConflicts(keeps)
	if len(conflicts) == 0 {
		h.notifyDuplicateKeep(h.applyDirKeeps(keeps, nil))
		h.advanceAfterDirKeep(copies)
		return
	}
	h.pendingKeep = &pendingDirKeep{keeps: keeps, conflicts: conflicts, copies: copies}
	st := dialog.DedupKeepConfirmState{Open: true, Focus: dialog.DedupKeepPrevious, Dir: dirRel, Groups: len(conflicts)}
	for _, gi := range slices.Sorted(maps.Keys(conflicts)) {
		for _, f := range h.model.DedupSnapshot.Groups[gi].Files {
			if abs := f.Abs.String(); h.model.DedupView.Kept[abs] && !keeps[gi][abs] {
				st.Kept = append(st.Kept, f.Rel)
			}
		}
	}
	h.model.DedupKeepConfirm = st
}

// ResolveDirKeep answers the Keep Directory dialog: replace applies the directory keep to every
// group, dropping the old keeps; otherwise the conflicting groups stay as they are. Without a
// pending keep it does nothing.
func (h *Handler) ResolveDirKeep(replace bool) {
	p := h.pendingKeep
	if p == nil {
		return
	}
	h.pendingKeep = nil
	var skip map[int]bool
	if !replace {
		skip = p.conflicts
	}
	h.notifyDuplicateKeep(h.applyDirKeeps(p.keeps, skip))
	h.advanceAfterDirKeep(p.copies)
}

// CancelDirKeep drops the pending directory keep, leaving marks and cursor as they were.
func (h *Handler) CancelDirKeep() { h.pendingKeep = nil }

// KeepSelection marks the focused file or folder contents as survivors (green)
// and marks every other copy in the affected duplicate group(s) for deletion. A folder keep
// that would drop an existing keep elsewhere asks first.
func (h *Handler) KeepSelection() {
	row, ok := h.selectedRow()
	if !ok {
		return
	}
	st := &h.model.DedupView
	if st.FocusCopies && row.Value.Kind == ui.DedupRowDir && h.copiesFollowFile() {
		keeps := map[int]map[string]bool{}
		if mainSel, ok := h.paneRow(&st.Main, h.model.DedupList); ok {
			if files := ui.DedupCopyFilesUnderDir(h.model.DedupSnapshot, mainSel, row.Value.DirRel); len(files) > 0 {
				keeps[mainSel.Value.GroupIdx] = keepAbsSetFromFiles(files)
			}
		}
		h.startDirKeep(keeps, true, row.Value.DirRel)
		return
	}
	if row.Value.Kind == ui.DedupRowDir {
		keeps := map[int]map[string]bool{}
		for gi, files := range ui.DedupSnapshotFilesUnderDir(h.model.DedupSnapshot, h.model.DedupView, row.Value.DirRel) {
			keeps[gi] = keepAbsSetFromFiles(files)
		}
		h.startDirKeep(keeps, false, row.Value.DirRel)
		return
	}
	if row.Value.Kind != ui.DedupRowFile {
		return
	}
	_, replaced := h.applyGroupKeep(row.Value.GroupIdx, map[string]bool{row.Value.AbsKey: true})
	h.notifyDuplicateKeep(replaced)
	h.MoveSelection(1)
}

// dirAbs returns the absolute directory of a directory row, or the parent of a file row.
func (h *Handler) dirAbs(row ui.DedupRow) string {
	if row.Value.Kind == ui.DedupRowDir {
		root := strings.TrimSuffix(h.model.DedupSnapshot.EffectiveDisplayRoot().String(), "/")
		return root + "/" + row.Value.DirRel
	}
	return row.Value.File.Abs.Parent().String()
}

// selectedDirAbs returns the absolute directory for navigation from the focused row.
func (h *Handler) selectedDirAbs() string {
	row, ok := h.selectedRow()
	if !ok {
		return ""
	}
	return h.dirAbs(row)
}

// OpenInPanel points the given panel at path (a directory, or a file's parent with the file
// selected) and leaves the view open. Single entry point for the tree panes and the browse panel.
func (h *Handler) OpenInPanel(panelID int, path string, isDir bool) {
	name, err := host.NavigatePanelToEntry(h.host, panelID, path, isDir)
	if err != nil {
		h.host.SetTransientMessage("Open: "+err.Error(), ui.MessageUrgencyWarn)
		return
	}
	host.ReportOpenedInPanel(h.host, name, panelID)
}

// SelectedPinTarget is PaneTarget for the focused pane.
func (h *Handler) SelectedPinTarget() (path string, isDir bool, ok bool) {
	return h.PaneTarget(h.model.DedupView.FocusCopies)
}

// PaneTarget returns the absolute path and directory-ness of the named pane's cursor row
// (copies or main), for pinning and the browse panel. Dir rows give their directory, file rows
// their own path. False when the pane has no row or the row is neither a file nor a directory.
func (h *Handler) PaneTarget(copies bool) (path string, isDir bool, ok bool) {
	st := &h.model.DedupView
	pane, rows := &st.Main, h.model.DedupList
	if copies {
		pane, rows = &st.Copies, h.model.DedupCopiesList
	}
	row, rowOK := h.paneRow(pane, rows)
	if !rowOK {
		return "", false, false
	}
	switch row.Value.Kind {
	case ui.DedupRowDir:
		return h.dirAbs(row), true, true
	case ui.DedupRowFile:
		return row.Value.File.Abs.String(), false, true
	default:
		return "", false, false
	}
}

// PaneOpenableFile returns the focused-pane file row's path when it is a plain file; group
// headers (file rows with children) and directories report false.
func (h *Handler) PaneOpenableFile(copies bool) (string, bool) {
	st := &h.model.DedupView
	pane, rows := &st.Main, h.model.DedupList
	if copies {
		pane, rows = &st.Copies, h.model.DedupCopiesList
	}
	row, ok := h.paneRow(pane, rows)
	if !ok || row.HasChildren || row.Value.Kind != ui.DedupRowFile {
		return "", false
	}
	return pathloc.DiskPath(row.Value.File.Abs.String()), true
}

// ClearMarks unmarks every file and clears keep designations, reusing the
// file-list clear-selection binding.
func (h *Handler) ClearMarks() {
	st := &h.model.DedupView
	if st.MarkedCount == 0 && len(st.Kept) == 0 {
		return
	}
	h.resetMarks()
}

// MarkedFiles returns marked files that still exist in the current snapshot, in
// group order. Iterates every snapshot group (not visible rows) so marks inside
// collapsed nodes or groups hidden by the filters are still included.
func (h *Handler) MarkedFiles() []comparepkg.DedupFile {
	st := h.model.DedupView
	out := make([]comparepkg.DedupFile, 0, len(st.Marked))
	for _, g := range h.model.DedupSnapshot.Groups {
		for _, f := range g.Files {
			if st.Marked[f.Abs.String()] {
				out = append(out, f)
			}
		}
	}
	return out
}

// MarkedHasPotential reports whether a marked file is in a potential duplicate group.
func (h *Handler) MarkedHasPotential() bool {
	for _, g := range h.model.DedupSnapshot.Groups {
		if g.Potential && slices.ContainsFunc(g.Files, func(f comparepkg.DedupFile) bool {
			return h.model.DedupView.Marked[f.Abs.String()]
		}) {
			return true
		}
	}
	return false
}

// MarkedPaths returns marked file paths that still exist in the current snapshot.
func (h *Handler) MarkedPaths() []string {
	files := h.MarkedFiles()
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, f.Abs.String())
	}
	return out
}

// EmptyDirsAfterDelete previews the directories that deleting the currently
// marked files would leave empty (dry run, no filesystem changes), as paths
// relative to the dedup root. Returns nil when nothing would be removed, so
// callers can skip the "remove empty directories?" confirmation entirely.
func (h *Handler) EmptyDirsAfterDelete() []string {
	files := h.MarkedFiles()
	if len(files) == 0 {
		return nil
	}
	removed := make(map[string]bool, len(files))
	var parents []pathloc.Path
	seen := map[string]bool{}
	for _, f := range files {
		removed[f.Abs.String()] = true
		parent := f.Abs.Parent()
		if key := parent.String(); !seen[key] {
			seen[key] = true
			parents = append(parents, parent)
		}
	}
	ctx := context.Background()
	roots, err := ops.EmptyDirRoots(ctx, parents, h.emptyDirStops(), removed)
	if err != nil {
		return nil
	}
	dirs, err := ops.PreviewEmptyDirsUnder(ctx, roots, removed)
	if err != nil || len(dirs) == 0 {
		return nil
	}
	rootFP, err := h.model.DedupSnapshot.EffectiveDisplayRoot().Local().FilePath()
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(dirs))
	for _, d := range dirs {
		dfp, err := d.FilePath()
		if err != nil {
			continue
		}
		rel, err := pathloc.Rel(rootFP, dfp)
		if err != nil || rel == ".." || strings.HasPrefix(rel, "../") { // above a trimmed display root
			rel = dfp
		}
		out = append(out, filepath.ToSlash(rel))
	}
	return out
}

// emptyDirStops are the directories this scan covers, which the empty-directories cleanup climbs
// up to: the selected directories of a scoped scan, the directory of a copies-outside view (its
// copies elsewhere were not scanned, so their directories do not climb), else the scan root.
func (h *Handler) emptyDirStops() []pathloc.Path {
	snap := h.model.DedupSnapshot
	if h.outsideOf != "" {
		loc, err := pathloc.Parse(h.outsideOf)
		if err != nil {
			return nil
		}
		return []pathloc.Path{loc}
	}
	if len(snap.Scope) == 0 {
		return []pathloc.Path{snap.Root}
	}
	stops := make([]pathloc.Path, 0, len(snap.Scope))
	for _, rel := range snap.Scope {
		if loc, err := snap.Root.Join(rel); err == nil {
			stops = append(stops, loc)
		}
	}
	return stops
}

// DeleteMarked enqueues a delete job for marked files and optimistically prunes them
// from the view.
func (h *Handler) DeleteMarked(removeEmptyDirs bool) {
	st := &h.model.DedupView
	paths := h.MarkedPaths()
	if len(paths) == 0 {
		return
	}
	h.host.EnqueueDeleteJob(paths, removeEmptyDirs, h.emptyDirStops())
	noun := "files"
	if len(paths) == 1 {
		noun = "file"
	}
	h.host.SetTransientMessage(fmt.Sprintf("Delete queued (%d %s)", len(paths), noun), ui.MessageUrgencyInfo)
	// Optimistically drop the deleted files; groups under two members disappear.
	// ponytail: no re-walk — if a delete fails the row just vanishes; reopen to rescan.
	oldRows, oldSel := h.model.DedupList, st.Main.Selected
	h.model.DedupSnapshot = h.model.DedupSnapshot.WithoutPaths(st.Marked)
	h.resetMarks()
	st.FocusCopies = false
	h.syncDedupList()
	// Keep the cursor on the same row, else the nearest surviving one (next, then previous).
	st.Main.Selected = 0
	for _, i := range dedupNearestOrder(oldSel, len(oldRows)) {
		if j := ui.DedupRowIndexByID(h.model.DedupList, oldRows[i].ID); j >= 0 {
			st.Main.Selected = j
			break
		}
	}
	h.syncCopies()
	h.ensureSelectionVisible(0)
}

// dedupNearestOrder lists indexes [0,n) as sel, sel+1..n-1, then sel-1..0.
func dedupNearestOrder(sel, n int) []int {
	sel = min(max(sel, 0), n)
	out := make([]int, 0, n)
	for i := sel; i < n; i++ {
		out = append(out, i)
	}
	for i := sel - 1; i >= 0; i-- {
		out = append(out, i)
	}
	return out
}

// NavigateFromSelection opens the selected file's directory (or the selected
// dirs-mode directory itself) in the active panel.
func (h *Handler) NavigateFromSelection() {
	row, ok := h.selectedRow()
	if !ok {
		return
	}
	if row.Value.Kind == ui.DedupRowDir {
		_ = h.host.NavigatePanelToPath(h.model.ActivePanel, h.selectedDirAbs(), "")
		return
	}
	f := row.Value.File
	selectName := filepath.Base(filepath.FromSlash(f.Rel))
	_ = h.host.NavigatePanelToPath(h.model.ActivePanel, f.Abs.Parent().String(), selectName)
}

func (h *Handler) filterOptions() quickfilter.Options {
	f := h.host.Config().Filter
	return quickfilter.OptionsFrom(f.CaseInsensitive, f.CycleMatches, false)
}

// SetConfig replaces the handler's configuration snapshot (configuration reload). Called on the
// UI goroutine; work already started keeps the values it read.
func (h *Handler) SetConfig(cfg config.Config) {
	h.config = cfg
}
