package panel

import (
	"context"
	"fmt"
	"maps"
	"sort"
	"sync/atomic"
	"time"

	"github.com/paranoidi/paras-commander/internal/quickfilter"

	"github.com/paranoidi/paras-commander/internal/fsbackend"
	"github.com/paranoidi/paras-commander/internal/gitignore"
	"github.com/paranoidi/paras-commander/internal/gitstatus"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/search"
	"github.com/paranoidi/paras-commander/internal/selstrip"
	"github.com/paranoidi/paras-commander/internal/treeflat"
	"github.com/paranoidi/paras-commander/internal/ui/geom"
)

// LoadingIndicatorDelay is how long background work behind a row (a navigation load, a quick-view
// preview or directory overlay) must be pending before that row gets the icons.working indicator.
// The single source for every "slow" row indicator; not exposed via config.toml.
const LoadingIndicatorDelay = 500 * time.Millisecond

const maxNavHistory = 200

// historyVisitSeq hands out recordVisit tokens. It is global, not per State, so a superseded
// navigation's revert can never match a visit recorded in another panel tab.
var historyVisitSeq atomic.Uint64

// noIndexCursorFallback is passed to load as indexFallback to keep cursor at 0 when the
// preserve-by-name step cannot resolve (directory changes, initial load).
const noIndexCursorFallback = -1

// historyCursorSnapshot stores the highlighted row when leaving a directory so re-entry can restore it.
type historyCursorSnapshot struct {
	EntryName string
	Index     int
	// CursorPath is the highlighted entry's absolute path, used to disambiguate tree-mode
	// recall where Index/EntryName alone can't identify a nested descendant row.
	CursorPath string
	// TreeExpanded is the expanded node-ID set when leaving in tree mode; nil otherwise.
	TreeExpanded map[string]bool
	// TreeExpandAllDepth is the ExpandAllTreeShallow deepen counter when leaving in tree mode.
	TreeExpandAllDepth int
}

// Hooks are the func hooks the app wires on a panel. They belong to the panel, not to the tab:
// a tab moved between panels takes the destination's (State.AdoptPanelSettings), and several resolve
// the panel by ID. A new hook goes here.
type Hooks struct {
	// FilterOptions supplies the live quick-filter settings on every rank/cycle; nil means zero Options.
	FilterOptions func() quickfilter.Options
	// DiskSorter returns cached subtree or file aggregates for Disk usage sorting; absent cache ranks last until known.
	DiskSorter func(absPath string) (int64, bool)
	// DiskExcluded reports directories the disk-usage scan is known to skip (mount points, ignore
	// rules), so ListingFullyDiskCached doesn't wait on a total that never arrives. nil means none.
	DiskExcluded func(absPath string) bool
	// MetaValue resolves column to its raw per-path results map and pending marker, and false
	// when the column itself is missing. Used only when Sort.Mode == SortMeta, and resolved once
	// per sort rather than per comparison (see SortEntries).
	MetaValue func(column string) (values map[string]string, pending string, ok bool)
	// PreviewDirRule reports whether a [[preview.commands]] rule should preview dirPath in the
	// carousel child column instead of its directory listing. nil means never.
	PreviewDirRule func(dirPath string) bool
	// OnDirectoryChange is called after every successful directory load (Enter, Parent,
	// HistoryBackward/Forward, Refresh, SetShowHidden, etc.). The app uses this to check whether disk-usage idle sorting
	// can be applied immediately or needs to be deferred.
	OnDirectoryChange func()
	// FileListViewportRows, when set by the app, returns the live file-list viewport row count
	// (after selected-strip layout for the current path). ApplyListing uses it when applying scroll
	// so Parent/Enter stay aligned with paint even when strip height changes on chdir.
	FileListViewportRows func() int
	// SuppressHeavyPathProbes, when set, skips statfs and device lookup in load() for paths
	// where those syscalls would contend with active background job I/O on the same volume.
	SuppressHeavyPathProbes func(pathloc.Path) bool
	// ScheduleAsyncLoad runs a directory listing off the UI thread (set by app; nil = synchronous,
	// used by tests that construct a bare State). Not remote-only: a local path can be just as
	// slow as a remote one (network mount, autofs trigger), and Go cannot cancel a goroutine
	// blocked inside a real blocking syscall — running it off-thread is what keeps the UI
	// responsive even when the underlying Stat/ReadDir never returns.
	ScheduleAsyncLoad AsyncLoadScheduler
	// OnAsyncLoadPending is called once whenever ListingPending transitions to true (set by the
	// app; nil = no-op). Same pattern as OnDirectoryChange.
	OnAsyncLoadPending func()
	// ScheduleGitStatus runs git status for the current listing off the UI thread (set by app).
	ScheduleGitStatus GitStatusScheduler
	// IndexOverlay merges the index into a WithIndex listing during the fetch (set by app).
	IndexOverlay IndexOverlayFunc
	// ScheduleIndexDrift runs a directory-drift pass (set by app): the automatic one after a WithIndex
	// listing and the explicit one from RequestIndexDrift.
	ScheduleIndexDrift IndexDriftScheduler
	// ScheduleTreeChildLoad runs a tree-mode directory's first-expand child listing off the UI
	// thread (set by app; nil = synchronous fallback, see setTreeNodeExpanded).
	ScheduleTreeChildLoad TreeChildLoadScheduler
	// CancelTreeChildLoads cancels every in-flight child fetch previously dispatched via
	// ScheduleTreeChildLoad (set by app; nil-safe, same convention as ScheduleTreeChildLoad — nil
	// in tests). Called by abandonTreeChildLoads.
	CancelTreeChildLoads func()
}

// State contains all panel data needed by the App and renderer.
type State struct {
	Hooks
	Path pathloc.Path
	// RangeAnchor is the path marked as the start of a pending range select ("" when none).
	RangeAnchor string
	// RangeUnselect marks the pending range as one that unselects its rows (a right-button drag).
	RangeUnselect bool
	// VolumeAvailBytes / VolumeTotalBytes describe the file system backing Path after the last successful load.
	VolumeSpaceOK    bool
	VolumeAvailBytes uint64
	VolumeTotalBytes uint64
	// ListingDevice is st_dev for Path after the last successful directory load (Unix). Valid false when unknown (e.g. Windows or Stat error).
	ListingDevice      uint64
	ListingDeviceValid bool
	Entries            []localfs.Entry
	Cursor             int
	ScrollOffset       int
	// History lists visited directories (most recent first). HistoryIndex is the timeline offset:
	// 0 = newest/current slot in the list (matches Path after navigation).
	History      []string
	HistoryIndex int
	// historyVisitToken identifies each recordVisit (tokens come from historyVisitSeq) so a
	// superseded async navigation can remove that visit even when it is no longer History[0].
	historyVisitToken map[string]uint64
	// HistoryCursorByPath maps canonical directory paths to the last highlighted entry when leaving.
	HistoryCursorByPath map[string]historyCursorSnapshot
	SelectedPaths       map[string]bool
	// SelectedDirPaths tracks selected directory paths for O(1) selectionHasDirs and fast conflict checks.
	SelectedDirPaths map[string]bool
	// listingByPath maps entry.Path to listing index; rebuilt when Entries change.
	listingByPath map[string]localfs.Entry
	// matchNamesRowsGen / matchNames back NamesDirectlyIn (see match_names.go); the cache pointer
	// is allocated by newState so State copies share it.
	matchNamesRowsGen uint64
	matchNames        *matchNamesCache
	// hashCounts backs ContentHashCounts and is keyed by matchNamesRowsGen as well.
	hashCounts *hashCountsCache
	// entryCounts backs EntryCounts and is keyed by matchNamesRowsGen as well.
	entryCounts *entryCountsCache
	// treeByPath indexes loaded tree-mode children by path (filled by attachTreeChildren, reset
	// whenever TreeRoots is re-rooted or dropped) so selection lookups never stat tree rows.
	treeByPath map[string]localfs.Entry
	// treePriorChildren snapshots the pre-reload children of each loaded tree dir (by node ID)
	// across a same-directory re-root, so attachTreeChildren can mark names that newly appeared.
	treePriorChildren map[string][]localfs.Entry
	// treeRefreshRR is the round-robin cursor into the off-screen expanded dirs (TreeRefreshPlan).
	treeRefreshRR int
	// offListingMeta holds background-Lstat metadata for selected paths outside the listing.
	offListingMeta map[string]localfs.Entry
	// treePrefetch is the transient prefetched child listings consumed by setTreeNodeExpanded
	// during ApplyListingPrefetched.
	treePrefetch map[string]TreePrefetchResult
	// selectionListedBytes sums file sizes for selected paths present in the current listing.
	selectionListedBytes int64
	// selectionDerivedGen bumps on selection mutations; selDerivedCache is rebuilt lazily per cwd.
	selectionDerivedGen uint64
	selDerivedCache     selectionDerivedCache
	// selectionHasDirs is true when any selected path is a directory (avoids stat scans on bulk file sets).
	selectionHasDirs bool
	// Strip is the selected strip's cursor, scroll and quick filter. Strip.CursorPath is the
	// last focused row path (restores the cursor on re-focus); cleared by ClearSelection and
	// carried by the stash (SelectionStashStripCursorPath).
	Strip selstrip.State
	// SelectionStashPaths holds stashed selection paths (empty/nil = no stash).
	SelectionStashPaths []string
	// SelectionStashStripCursorPath is Strip.CursorPath at stash time.
	SelectionStashStripCursorPath string
	ShowHidden                    bool
	// DirIcon makes listings read each directory's .directory Icon= (config panels.dolphin_folder_colors).
	DirIcon bool
	// Gitignore is a shared cache for .gitignore filtering when ShowHidden is false; nil disables.
	Gitignore *gitignore.Cache
	// GitignoreActive is true when the current listing applies Git ignore rules (inside a work tree).
	GitignoreActive bool
	// DotfilesHiddenActive is true when dotfiles are hidden and the current directory has dot-prefixed names.
	DotfilesHiddenActive bool
	// entriesShowHidden is the ShowHidden value in effect when Entries was last populated. Used to
	// skip the newly-appeared-file diff when a same-dir reload is really a visibility filter toggle
	// (SetShowHidden) rather than external filesystem changes — otherwise files that were always on
	// disk but newly revealed by the filter would get marked as new.
	entriesShowHidden bool
	// listingApplied is false until ApplyListing has populated Entries at least once; see
	// hadPriorListing in ApplyListing.
	listingApplied bool
	// GitColumnActive is true when the listing path is inside a Git work tree with valid metadata (local panels only).
	GitColumnActive bool
	// GitPending is true while async git status is in flight for this listing.
	GitPending bool
	// GitByPath maps absolute entry paths to eza-style staged/unstaged cells; nil until loaded.
	GitByPath map[string]gitstatus.Cell
	// gitWorkRoot caches the work-tree root prepareGitColumn resolved for the current cwd
	// listing (valid only while GitColumnActive), so tree-mode child-directory git-status
	// fetches (scheduleTreeChildGitStatus) can reuse it instead of recomputing
	// gitignore.ValidWorkTreeRoot per subdirectory.
	gitWorkRoot string
	// gitStatusChildPending counts tree-child git-status fetches dispatched by
	// scheduleTreeChildGitStatus that haven't completed yet — see NoteTreeChildGitStatusApplied.
	gitStatusChildPending int
	Filter                quickfilter.Filter
	// StripForced keeps the selected strip visible although every selection is in the
	// current directory (explicit C-s). Use SetStripForced so the derived cache refreshes.
	StripForced bool
	// ActiveEntryFilter is the filter in effect in the current directory (e.g. git-status
	// filtering); nil means unfiltered. Change it through SetEntryFilter.
	ActiveEntryFilter *EntryFilter
	// panelFilter follows the panel everywhere; dirFilters holds the DirOnly filters by canonical
	// directory path and wins over it there. ActiveEntryFilter is picked from these two.
	panelFilter *EntryFilter
	dirFilters  map[string]*EntryFilter
	// narrowed is true while filteredIdx narrows the listing: an entry filter is active, or the
	// quick filter hides unmatched rows. Set by rebuildEntryFilter.
	narrowed bool
	// filteredIdx holds raw (unfiltered) entry indices passing the entry filter and the hiding quick
	// filter, in display order.
	filteredIdx []int
	// quickRestorePending marks a cancelled hiding quick filter whose narrowing is still frozen
	// (narrowed/filteredIdx left as typed) so a navigation started by the cancelling key does not
	// flash the unfiltered old directory. SettleQuickFilter rebuilds once no navigation is
	// pending; any rebuild (rebuildEntryFilter) restores the cursor to its entry and clears it.
	quickRestorePending bool
	// filteredTreeShape holds recomputed tree-connector shapes (LastChild/AncestorHasNext),
	// parallel to filteredIdx, for tree mode with a filter active — see
	// recomputeFilteredTreeConnectors. nil outside tree mode or when no filter is active.
	filteredTreeShape []treeConnectorShape
	Sort              SortState
	// Columns is the file columns the panel shows after the name and meta columns.
	Columns ColumnSet
	// ColumnProfile names the column profile last applied, "" after a dialog change that matches
	// none. It is tracked rather than derived, because a profile whose meta columns the current
	// directory does not offer would never compare equal to what the panel shows.
	ColumnProfile string
	// ScrollMode mirrors [ui.scroll].mode: minimal, center, or edge scroll policy.
	ScrollMode ScrollMode
	// ScrollEdgeMargin mirrors [ui.scroll].edge_margin for edge mode.
	ScrollEdgeMargin int
	// CarouselMode shows a three-column parent | current | child preview inside this panel.
	CarouselMode bool
	// CarouselChildPreviewCoalesce skips child-directory reads during scroll and reuses CarouselSideCache.Child.
	CarouselChildPreviewCoalesce bool
	// CursorNameHintCoalesce holds the previous bottom-border full-name overlay during file-list
	// nav debounce (paint uses CursorNameHintPinned until the debounce timer fires).
	CursorNameHintCoalesce bool
	// CursorNameHintPinned is the last full-name overlay text painted when not coalescing.
	// During CursorNameHintCoalesce it keeps the prior name visible until debounce settles.
	CursorNameHintPinned string
	// CarouselSideCache holds the last-built parent/child listing snapshots for carousel side columns.
	CarouselSideCache struct {
		Parent   ListingSnapshot
		ParentOK bool
		// ParentSourceDir is the center panel's directory (State.Path) when Parent was cached;
		// used to reject a stale parent preview after the center directory changes.
		ParentSourceDir string
		Child           ListingSnapshot
		ChildOK         bool
		// ChildCursorDir is the absolute path of the directory entry under the center cursor when
		// Child was cached; used to reject stale previews during nav coalesce.
		ChildCursorDir string
	}
	// IdleDiskTotalsSort is set after a user-initiated disk-usage analysis completes and idle-sort delay elapses
	// (DiskUsageIdleSizeSort). Selection-size background scans must not set this.
	IdleDiskTotalsSort bool
	// DiskUsageIdleSortEligible is set by the app when DiskUsageShown is true (user started disk-usage analysis).
	// Without it, a fully populated size cache (e.g. from selection-size scans) must not activate IdleDiskTotalsSort.
	DiskUsageIdleSortEligible bool
	// DiskUsageIdleSortActivated mirrors the disk-usage sort checkbox lifecycle (config/dialog apply).
	// Idle-sort scheduling keys off Sort.DiskUsageIdleSizeSort; this flag stays in sync for UI/state parity.
	DiskUsageIdleSortActivated bool

	// NewFileMarksByDir maps listing directory paths to latest/previous new-file marks
	// after completed copy/move/flatten into that directory. Marks are dropped when leaving the directory.
	NewFileMarksByDir map[string]*dirNewFileMarks

	// RenameMarksByDir maps listing directory paths to sets of base names that were renamed
	// in that directory. Marks are dropped when leaving the directory.
	RenameMarksByDir map[string]map[string]struct{}

	// ListingPending is true while an asynchronous listing is in flight.
	ListingPending bool
	// ListingPendingPath is the path being loaded while ListingPending is true. Path/Entries
	// still hold the pre-navigation listing until the load applies, so this is how a renderer
	// identifies which row in that old listing the in-flight load corresponds to.
	ListingPendingPath string
	// ListingEpoch increments on every in-memory listing mutation (ApplyListing, rename/insert
	// via RenameEntry/InsertEntry/InsertEntries). Async and periodic applies that started
	// against an older epoch are dropped so a pre-mutation ReadDir cannot overwrite newer rows.
	ListingEpoch uint64
	// ShowLoadingIcon is set by the app once a pending load has been in flight longer than
	// LoadingIndicatorDelay; render checks this (not just ListingPending) so nothing is drawn
	// before that threshold.
	ShowLoadingIcon bool
	// WithIndex is "browse with fileindex": the local listing carries the fileindex overlay
	// (IndexStatus per row, ghost rows) and the git strip shows index states instead of git
	// status. It persists across navigation and clears when the listing is not local.
	WithIndex bool
	// SkipIndexDrift holds back the drift pass while a running scan's progress listing lands: the
	// pass walks the disk, and the scan's end triggers one anyway (set by app around the apply).
	SkipIndexDrift bool
	// indexDriftPending maps the path of a directory awaiting a drift pass to that pass's Seq, the
	// newest asked for it (numbered by indexDriftSeq), and its start time; FinishIndexDrift removes it.
	indexDriftPending map[string]indexDriftMark
	// IndexPendingMarkerDelayMS is [panels].pending_marker_delay_ms for the checking icon of a
	// pending drift pass (set by app): -1 never shows it, 0 at once, N after N ms.
	IndexPendingMarkerDelayMS int
	// indexListed holds each drift-candidate directory of the listing by name, as the overlay
	// listed it (before any drift pass): carryIndexDrift compares the next same-directory listing
	// with it. ForgetIndexDrift drops it.
	indexListed map[string]indexListedDir
	// IndexAutoDriftDepth is the depth of the automatic drift pass after a WithIndex listing:
	// levels to check, 0 unlimited, negative off (set by app from [fileindex].browser_scan_max_depth).
	IndexAutoDriftDepth int
	// climbToExistingAncestor is set for the duration of refresh
	// so ListingRefreshSnapshot can ask FetchListing to Stat-climb on the worker goroutine.
	climbToExistingAncestor bool
	// ancestorClimbOrigin is the path refresh started from.
	// ApplyListing uses it to highlight the first missing child after a climb.
	ancestorClimbOrigin pathloc.Path

	// ListLayout selects flat rows (default) or an expand/collapse tree for this panel's file list.
	ListLayout ListLayout
	// TreeRoots holds the tree built for tree-layout rendering. Depth-0 nodes mirror Entries;
	// deeper nodes are loaded lazily on first expand (see ToggleTreeExpand).
	TreeRoots []treeflat.Node[TreeEntry]
	// TreeExpanded tracks the expand intent by node ID (absolute path); default collapsed, so a
	// path absent from the map means collapsed. Set when an expand is accepted, also while the
	// folder's children are still loading.
	TreeExpanded map[string]bool
	// TreeExpandGen increments on every change to TreeExpanded outside a re-root (which bumps
	// ListingEpoch instead), so a caller can notice changes to the expanded set in O(1); collapsing
	// flips an entry to false without changing len(TreeExpanded).
	TreeExpandGen uint64
	// TreeChildrenGen increments each time attachTreeChildren installs a node's children (async
	// apply, synchronous load, prefetch). Meta runs compare it to learn that new tree rows exist
	// without walking the tree on every event.
	TreeChildrenGen uint64
	// treeRows caches the last treeflat.Flatten(TreeRoots, ...) output.
	treeRows []treeflat.Row[TreeEntry]
	// treeCursorID tracks the node ID the cursor should reattach to after a tree rebuild
	// (expand/collapse, or an async ApplyTreeChildLoad completing).
	treeCursorID string
	// treeCursorFallback lists row IDs to land on, in order, when treeCursorID is gone (its row
	// was deleted): the rows that followed it, then the rows before it nearest first. Set by a
	// same-directory reload, cleared by any user cursor move.
	treeCursorFallback []string
	// treeExpandAwait holds the node IDs of the in-flight async child loads coalesced by
	// ExpandAllTreeShallow: ApplyTreeChildLoad updates node state but skips rebuild/redraw
	// until the last of them lands, then reattaches the cursor to treeCursorID once. Loads
	// outside the batch (a single-row expand) are not in it and never complete it.
	treeExpandAwait map[string]bool
	// treeExpandAllDepth is how many successful ExpandAllTreeShallow presses have deepened
	// this panel's tree (0 = none yet). Caps at MaxExpandAllShallowDepth; CollapseAllTree
	// decrements it one level at a time. Snapshotted per directory in HistoryCursorByPath and
	// restored on return; reset when re-entering tree mode.
	treeExpandAllDepth int
	// treeExpandAllAuto is true while an ExpandAllTreeFully cascade is in progress: each level's
	// async loads (see treeExpandAwait) complete on their own schedule, and
	// finishTreeChildLoadApply re-drives the next level automatically until MaxExpandAllShallowDepth
	// is reached. Reset alongside treeExpandAllDepth wherever that gets reset, so a cascade orphaned
	// by mid-flight navigation can never misfire on a later, unrelated single-row expand.
	treeExpandAllAuto bool
}

// GitStatusRequest describes one async git status fetch for the current listing.
type GitStatusRequest struct {
	WorkRoot string
	ListDir  string
	Paths    []gitstatus.ListingPaths
	// SessionEpoch is State.ListingEpoch when this fetch was dispatched. Tree-child results
	// whose epoch no longer matches are dropped so a pre-refresh child cannot merge over
	// newer CWD data. Concurrent children of the same listing share one epoch.
	SessionEpoch uint64
}

// GitStatusScheduler returns true when a background git status fetch was started.
type GitStatusScheduler func(req GitStatusRequest) bool

// PathString returns the canonical path string (history, status bar, host APIs).
func (s *State) PathString() string {
	return s.Path.String()
}

// New loads a panel rooted at path.
func New(path string) (State, error) {
	return NewWithOptions(path, localfs.DefaultListOptions(), nil)
}

// NewWithOptions loads a panel rooted at path with configured listing defaults.
// gitignoreCache is optional; when set it is used for the initial listing (and later reloads).
func NewWithOptions(path string, opts localfs.ListOptions, gitignoreCache *gitignore.Cache) (State, error) {
	state := newState(opts, gitignoreCache)
	if err := state.Load(path); err != nil {
		return State{}, err
	}
	return state, nil
}

// NewDeferred builds a panel rooted at path *without* reading the directory: it only parses the
// path and applies the listing defaults. The caller must call Load once ScheduleAsyncLoad is
// wired, so the very first listing runs off the UI thread like every later one. Reading it here
// instead would block startup inside a blocking ReadDir before the first frame is ever drawn —
// on a slow network mount the terminal stays blank for as long as the listing takes.
func NewDeferred(path string, opts localfs.ListOptions, gitignoreCache *gitignore.Cache) (State, error) {
	state := newState(opts, gitignoreCache)
	loc, err := pathloc.Parse(path)
	if err != nil {
		return State{}, err
	}
	state.Path = loc
	return state, nil
}

func newState(opts localfs.ListOptions, gitignoreCache *gitignore.Cache) State {
	return State{
		Cursor:       0,
		ScrollOffset: 0,
		ShowHidden:   opts.ShowHidden,
		DirIcon:      opts.DirIcon,
		Gitignore:    gitignoreCache,
		matchNames:   &matchNamesCache{},
		hashCounts:   &hashCountsCache{},
		entryCounts:  &entryCountsCache{},
		Columns:      ColumnsModified,
		Sort: SortState{
			Mode:             SortName,
			Reverse:          false,
			DirectoriesFirst: true,
		},
	}
}

// Load replaces the panel contents with a fresh directory snapshot.
func (s *State) Load(path string) error {
	return s.loadPathString(path, "", 0, noIndexCursorFallback, asyncLoadOpts{})
}

// Refresh reloads the current path. When the entry under the cursor still exists, it is re-selected by name;
// otherwise the prior row index is restored (clamped), matching MC-style behavior after moves/deletes.
// When the current path vanished (a job removed it), it walks up to the nearest existing ancestor
// in one step instead, highlighting the first missing child name.
// A no-op while a load is already in flight to a *different* directory (ListingPendingPath != Path):
// Path still holds the pre-navigation directory until that load lands, so scheduling a same-dir
// refresh here would race it on the shared generation counter and could clobber a real navigation.
// An in-flight *same-directory* load is superseded (generation bump drops the stale result) so a
// post-mutation refresh is not dropped behind an older periodic/Refresh ReadDir.
func (s *State) Refresh(viewportRows int) error {
	return s.RefreshWithHook(viewportRows, nil)
}

// RefreshWithHook is Refresh, running onApplied once after the reload (or ancestor climb) lands
// (sync or async). When a same-directory load is already pending, a new load is scheduled
// (superseding the old one); onApplied from the superseded request is dropped with its generation.
// When a cross-directory navigation is pending, this is a no-op and onApplied is not queued.
func (s *State) RefreshWithHook(viewportRows int, onApplied func()) error {
	return s.refresh(viewportRows, asyncLoadOpts{onApplied: onApplied})
}

// RefreshIfChanged is Refresh that applies the reload only when the listing differs from the rows
// shown (ListingUnchanged): for a reload that usually confirms what a refresh already showed.
func (s *State) RefreshIfChanged(viewportRows int) error {
	return s.refresh(viewportRows, asyncLoadOpts{skipUnchanged: true})
}

// ListingUnchanged reports whether a listing of loc equals the flat listing shown. A tree reload
// also re-expands its children, so it never counts as unchanged.
func (s *State) ListingUnchanged(loc pathloc.Path, entries []fsbackend.Entry) bool {
	return s.ListLayout != ListLayoutTree && loc.Equal(s.Path) && fsbackend.EntriesListingEqual(entries, BackendEntriesFromPanel(s.Entries))
}

// NavigationPending reports a listing load in flight to another directory than Path: the
// rows shown are not that load's. A same-directory reload does not count.
func (s *State) NavigationPending() bool {
	return s.ListingPending && s.ListingPendingPath != "" && s.ListingPendingPath != s.Path.String()
}

// refresh reloads the current path with opts (see Refresh).
//
// The existence climb is part of the listing fetch (ListingRefreshSnapshot.ClimbToExistingAncestor),
// not a Stat walk on this goroutine. Path stays on the vanished directory until the listing
// applies; ApplyListing then highlights the first missing child when the fetch landed on an ancestor.
func (s *State) refresh(viewportRows int, opts asyncLoadOpts) error {
	if s.NavigationPending() {
		return nil
	}
	selectedName := s.cursorSelectName()
	s.climbToExistingAncestor = true
	s.ancestorClimbOrigin = s.Path
	err := s.load(s.Path, selectedName, viewportRows, s.Cursor, opts)
	s.climbToExistingAncestor = false
	if err != nil {
		s.ancestorClimbOrigin = pathloc.Path{}
	}
	return err
}

// ApplyPeriodicRefresh commits a same-directory listing when content changed. prefetch carries
// already-fetched child listings for the remembered tree expansions (see TreePrefetchIDs) so the
// tree re-expands in the same apply instead of cascading one async load per directory.
// force applies even when the root listing is unchanged (a nested tree directory changed).
// Selection is restored by name (else prior index). Scroll centers when the restore would move the viewport.
func (s *State) ApplyPeriodicRefresh(listingLoc pathloc.Path, backendEntries []fsbackend.Entry, viewportRows int, probes *PathProbes, prefetch map[string]TreePrefetchResult, force bool) (bool, error) {
	if !force && fsbackend.EntriesListingEqual(backendEntries, BackendEntriesFromPanel(s.Entries)) {
		return false, nil
	}
	priorCursor := s.Cursor
	selectedName := s.cursorSelectName()
	if _, err := s.ApplyListingPrefetched(listingLoc, backendEntries, selectedName, viewportRows, priorCursor, false, probes, prefetch, false); err != nil {
		return false, err
	}
	return true, nil
}

// SetShowHidden applies hidden-file visibility and reloads the current directory using the
// same cursor rules as Refresh. No-op when the value is unchanged. Visibility is a global
// app setting; the app assigns the same value to every panel so they can never diverge.
func (s *State) SetShowHidden(shown bool, viewportRows int) error {
	if s.ShowHidden == shown {
		return nil
	}
	priorCursor := s.Cursor
	selectedName := s.cursorSelectName()
	s.ShowHidden = shown
	return s.load(s.Path, selectedName, viewportRows, priorCursor, asyncLoadOpts{})
}

// Move changes the cursor by delta and keeps it visible.
func (s *State) Move(delta int, viewportRows int) {
	s.Cursor += delta
	s.clampCursor()
	s.EnsureCursorInViewport(viewportRows)
	s.syncTreeCursorIDToCursor()
}

// Page moves the cursor by a viewport-sized delta.
func (s *State) Page(delta int, viewportRows int) {
	rows := viewportRows
	if rows < 1 {
		rows = 1
	}
	s.Move(delta*rows, viewportRows)
}

// Top moves the cursor to the first entry.
func (s *State) Top(viewportRows int) {
	s.Cursor = 0
	s.EnsureCursorInViewport(viewportRows)
	s.syncTreeCursorIDToCursor()
}

// Bottom moves the cursor to the last entry.
func (s *State) Bottom(viewportRows int) {
	if s.VisibleEntryCount() == 0 {
		s.Cursor = 0
		s.ScrollOffset = 0
		return
	}
	s.Cursor = s.VisibleEntryCount() - 1
	s.EnsureCursorInViewport(viewportRows)
	s.syncTreeCursorIDToCursor()
}

// CurrentEntry returns the entry under the cursor.
func (s State) CurrentEntry() (localfs.Entry, bool) {
	entry, _, ok := s.VisibleEntry(s.Cursor)
	return entry, ok
}

// EntryDir is the directory containing entry as listed: its parent in tree layout (rows can live
// in expanded subdirectories) and in the list of a flat tag view (rows come from many
// directories), else s.Path.
func (s *State) EntryDir(entry localfs.Entry) pathloc.Path {
	if (s.ListLayout == ListLayoutTree || s.Path.IsTagList()) && entry.Path != "" && entry.Name != ".." {
		if p, err := pathloc.Parse(entry.Path); err == nil {
			return p.Parent()
		}
	}
	return s.Path
}

// CursorDir is EntryDir of the cursor row, or s.Path when there is none.
func (s *State) CursorDir() pathloc.Path {
	if entry, ok := s.CurrentEntry(); ok {
		return s.EntryDir(entry)
	}
	return s.Path
}

// VisibleEntryCount returns the number of entries currently visible in the panel.
func (s State) VisibleEntryCount() int {
	if s.narrowed {
		return len(s.filteredIdx)
	}
	if s.ListLayout == ListLayoutTree {
		return len(s.treeRows)
	}
	return len(s.Entries)
}

// VisibleEntry returns the visible entry and its backing index (Entries index in flat mode,
// treeRows index in tree mode — every caller today discards this second value).
func (s State) VisibleEntry(index int) (localfs.Entry, int, bool) {
	rawIdx, ok := s.translateVisibleIndex(index)
	if !ok {
		return localfs.Entry{}, 0, false
	}
	if s.ListLayout == ListLayoutTree {
		return s.treeVisibleEntry(rawIdx)
	}
	return s.flatVisibleEntry(rawIdx)
}

// flatVisibleEntry is VisibleEntry's original body, extracted unchanged. Bounds-checks directly
// against len(s.Entries) rather than VisibleEntryCount(): index here is a raw Entries index (once
// an active filter has already remapped it through filteredIdx in VisibleEntry), not a filtered
// display index, so it must not be checked against the filtered count.
func (s State) flatVisibleEntry(index int) (localfs.Entry, int, bool) {
	if index < 0 || index >= len(s.Entries) {
		return localfs.Entry{}, 0, false
	}
	return s.Entries[index], index, true
}

func (s State) treeVisibleEntry(index int) (localfs.Entry, int, bool) {
	if index < 0 || index >= len(s.treeRows) {
		return localfs.Entry{}, 0, false
	}
	return s.treeRows[index].Value.Entry, index, true
}

// FilterUniqueMatch reports whether the active quick filter has exactly one file-name match.
func (s State) FilterUniqueMatch() bool {
	return s.Filter.Active && s.Filter.MatchCount() == 1
}

// MatchRanges returns highlighted rune ranges for the visible entry.
func (s State) MatchRanges(index int) []search.Range {
	if !s.Filter.Active || index < 0 || index >= s.VisibleEntryCount() {
		return nil
	}
	return s.Filter.Ranges(index)
}

// AddSelection marks path as selected without changing the file-list cursor.
// Returns true if conflicting selections were removed before adding path.
func (s *State) AddSelection(path string) bool {
	path = pathloc.Canonical(path)
	if path == "" {
		return false
	}
	if s.SelectedPaths != nil && s.SelectedPaths[path] {
		return false
	}
	isDir := s.selectedPathIsDirectory(path)
	conflicts := s.resolveSelectionConflicts(path, isDir)
	if s.SelectedPaths == nil {
		s.SelectedPaths = make(map[string]bool)
	}
	s.applySelectionAdd(path, isDir)
	return conflicts
}

// TogglePathSelection toggles selection for an absolute path not required to be listed.
func (s *State) TogglePathSelection(path string) (selected bool, conflictsRemoved bool) {
	path = pathloc.Canonical(path)
	if path == "" {
		return false, false
	}
	if s.SelectedPaths[path] {
		s.applySelectionRemove(path)
		s.normalizeSelectedStripCursor()
		return false, false
	}
	isDir := s.selectedPathIsDirectory(path)
	conflictsRemoved = s.resolveSelectionConflicts(path, isDir)
	if s.SelectedPaths == nil {
		s.SelectedPaths = make(map[string]bool)
	}
	s.applySelectionAdd(path, isDir)
	return true, conflictsRemoved
}

// ToggleSelection toggles the current entry in the panel-local selection set.
// The first bool is true when the entry is selected after the call; the second reports conflict removals.
func (s *State) ToggleSelection() (selected bool, conflictsRemoved bool) {
	entry, ok := s.CurrentEntry()
	if !ok {
		return false, false
	}
	if s.SelectedPaths == nil {
		s.SelectedPaths = make(map[string]bool)
	}
	if s.SelectedPaths[entry.Path] {
		s.applySelectionRemove(entry.Path)
		s.normalizeSelectedStripCursor()
		return false, false
	}
	conflictsRemoved = s.resolveSelectionConflicts(entry.Path, entry.IsDir())
	if s.SelectedPaths == nil {
		s.SelectedPaths = make(map[string]bool)
	}
	s.applySelectionAdd(entry.Path, entry.IsDir())
	return true, conflictsRemoved
}

// ToggleSelectionAndAdvance toggles the current entry, then moves to the next row when possible.
// The first bool is true when toggle ran; the second reports conflict removals.
func (s *State) ToggleSelectionAndAdvance(viewportRows int) (bool, bool) {
	if _, ok := s.CurrentEntry(); !ok {
		return false, false
	}
	_, conflictsRemoved := s.ToggleSelection()
	if s.Cursor < s.VisibleEntryCount()-1 {
		s.Move(1, viewportRows)
	}
	return true, conflictsRemoved
}

// RowSpan is an inclusive range of visible entry indexes; the zero value contains nothing.
type RowSpan struct {
	Lo, Hi int
	Active bool
	// Unselect marks a span that unselects its rows rather than selecting them.
	Unselect bool
}

// Contains reports whether the visible entry at index lies in the span.
func (r RowSpan) Contains(index int) bool {
	return r.Active && index >= r.Lo && index <= r.Hi
}

// PendingRange is the span a pending range select covers: the visible entries between RangeAnchor
// and the cursor. It is inactive with no anchor or when the anchor is no longer visible. It walks
// the listing, so a draw calls it once rather than per row.
func (s State) PendingRange() RowSpan {
	ai := primitive.RangeAnchorIndex(s.VisibleEntryCount(), s.RangeAnchor, func(i int) string {
		e, _, _ := s.VisibleEntry(i)
		return e.Path
	})
	if ai < 0 {
		return RowSpan{}
	}
	return RowSpan{Lo: min(ai, s.Cursor), Hi: max(ai, s.Cursor), Active: true, Unselect: s.RangeUnselect}
}

// ClearPendingRange drops the pending range select without changing the selection.
func (s *State) ClearPendingRange() {
	s.RangeAnchor, s.RangeUnselect = "", false
}

// UnselectPendingRange removes every entry of the pending range from the selection, clears the
// range and returns how many entries were selected.
func (s *State) UnselectPendingRange() (removed int) {
	span := s.PendingRange()
	s.ClearPendingRange()
	if !span.Active {
		return 0
	}
	var paths []string
	for i := span.Lo; i <= span.Hi; i++ {
		if e, _, ok := s.VisibleEntry(i); ok {
			paths = append(paths, e.Path)
		}
	}
	return s.RemoveSelections(paths)
}

// MarkRange sets RangeAnchor to the current entry and advances the cursor like
// ToggleSelectionAndAdvance, or, when an anchor is set and still visible,
// adds every visible entry between anchor and cursor to the selection and clears the anchor.
// anchored is false only when there is no current entry; added counts newly selected entries.
func (s *State) MarkRange(viewportRows int) (anchored bool, added int, conflicts bool) {
	cur, ok := s.CurrentEntry()
	if !ok {
		return false, 0, false
	}
	span := s.PendingRange()
	if !span.Active {
		s.RangeAnchor = cur.Path
		if s.Cursor < s.VisibleEntryCount()-1 {
			s.Move(1, viewportRows)
		}
		return true, 0, false
	}
	var paths []string
	for i := span.Lo; i <= span.Hi; i++ {
		e, _, ok := s.VisibleEntry(i)
		if !ok || e.Name == ".." || s.IsSelectedPath(e.Path) {
			continue
		}
		paths = append(paths, e.Path)
	}
	s.RangeAnchor = ""
	// nil isDir: range entries resolve from the listing, and existing selections keep their
	// directory status for the conflict rules.
	conflicts = s.BulkAddSelections(paths, nil)
	return true, len(paths), conflicts
}

// IsSelected reports whether entry is selected in this panel.
func (s *State) IsSelected(entry localfs.Entry) bool {
	return s.IsSelectedPath(entry.Path)
}

// IsSelectedPath reports whether an absolute path is selected.
func (s *State) IsSelectedPath(path string) bool {
	path = pathloc.Canonical(path)
	return path != "" && s.SelectedPaths != nil && s.SelectedPaths[path]
}

// HasSelectionInSubtree reports whether some selected path is a strict descendant of dirPath.
func (s *State) HasSelectionInSubtree(dirPath string) bool {
	if s.SelectedPaths == nil {
		return false
	}
	dir := pathloc.Canonical(dirPath)
	if dir == "" {
		return false
	}
	s.ensureSelectionDerived()
	return s.selDerivedCache.subtreeAncestors[dir] > 0
}

// IsStrictPathDescendant reports whether child is a strict descendant of parent (different paths, child under parent).
func IsStrictPathDescendant(parent, child string) bool {
	return isStrictPathDescendant(pathloc.Canonical(parent), pathloc.Canonical(child))
}

func isStrictPathDescendant(parent, child string) bool {
	p, err1 := pathloc.Parse(parent)
	c, err2 := pathloc.Parse(child)
	if err1 != nil || err2 != nil || p.Scheme() != c.Scheme() {
		return false
	}
	if p.Equal(c) {
		return false
	}
	return c.HasPrefix(p)
}

// SelectedDirectoryPaths returns absolute paths of the selected directories the panel has an entry
// for (SelectedEntriesKnown; none is stat-ed) in stable sorted order, and the selected paths it has
// no entry for (unresolved), whose kind is unknown.
func (s State) SelectedDirectoryPaths() (dirs, unresolved []string) {
	entries, unresolved := s.SelectedEntriesKnown()
	if len(entries) == 0 {
		return nil, unresolved
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.Type == localfs.EntryDirectory {
			out = append(out, e.Path)
		}
	}
	if len(out) == 0 {
		return nil, unresolved
	}
	return out, unresolved
}

// PruneNestedPaths drops paths that are strict descendants of another path in the slice.
// O(n log n) via sorted single-pass; out maintains no nested pairs.
func PruneNestedPaths(paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	if len(paths) == 1 {
		if p := pathloc.Canonical(paths[0]); p != "" {
			return []string{p}
		}
		return nil
	}
	sorted := make([]string, 0, len(paths))
	for _, p := range paths {
		if p = pathloc.Canonical(p); p != "" {
			sorted = append(sorted, p)
		}
	}
	if len(sorted) == 0 {
		return nil
	}
	sort.Strings(sorted)
	out := make([]string, 0, len(sorted))
	for _, p := range sorted {
		if len(out) > 0 && isStrictPathDescendant(out[len(out)-1], p) {
			continue
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// Enter opens the selected directory. Regular files are intentionally inert.
func (s *State) Enter(viewportRows int) (bool, error) {
	entry, ok := s.CurrentEntry()
	if !ok || !entry.ResolvesToDir() {
		return false, nil
	}
	if err := s.NavigateTo(entry.Path, "", viewportRows); err != nil {
		return false, err
	}
	return true, nil
}

// Parent opens the directory above (pathloc.Path.Up) and selects the entry just exited.
// At a root (nothing above) it is a no-op, leaving the listing and cursor untouched.
func (s *State) Parent(viewportRows int) error {
	if s.Path.IsZero() {
		return nil
	}
	current := s.Path
	parent := current.Up()
	if parent.IsZero() || parent.Equal(current) {
		return nil
	}
	return s.NavigateToPath(parent, SelectName(parent, current.String(), current.Base()), viewportRows)
}

// cursorSelectName is SelectName of the cursor row, "" when there is none.
func (s *State) cursorSelectName() string {
	entry, ok := s.CurrentEntry()
	if !ok {
		return ""
	}
	return SelectName(s.Path, entry.Path, entry.Name)
}

// SelectName is the name SelectVisibleEntry takes to put the cursor on the row of the listing at
// dir that has the given full path and base name: the base name, or in the list of a flat tag
// view, where rows of equal names live in different directories, the full path.
func SelectName(dir pathloc.Path, rowPath, base string) string {
	if dir.IsTagList() {
		return rowPath
	}
	return base
}

// NavigateTo loads path after recording it in navigation history (MRU timeline).
func (s *State) NavigateTo(path string, selectedName string, viewportRows int) error {
	loc, err := pathloc.Parse(path)
	if err != nil {
		return err
	}
	return s.NavigateToPath(loc, selectedName, viewportRows)
}

// NavigateToPath loads loc after recording it in navigation history (MRU timeline).
func (s *State) NavigateToPath(loc pathloc.Path, selectedName string, viewportRows int) error {
	return s.NavigateToPathWithHook(loc, selectedName, viewportRows, nil)
}

// NavigateToPathWithHook is NavigateToPath, running onApplied once after the reload lands (sync or async).
func (s *State) NavigateToPathWithHook(loc pathloc.Path, selectedName string, viewportRows int, onApplied func()) error {
	target := loc.String()
	token := s.recordVisit(target)
	if err := s.load(loc, selectedName, viewportRows, noIndexCursorFallback, asyncLoadOpts{
		rollback:        func() { s.revertHistoryVisit(target, token) },
		onApplied:       onApplied,
		syncHistoryHead: true,
		historyVisit:    token,
		historyPath:     target,
	}); err != nil {
		return err
	}
	if !s.ListingPending && s.HistoryIndex == 0 && len(s.History) > 0 {
		s.History[0] = pathloc.Canonical(s.Path.String())
	}
	return nil
}

// HistoryBackward moves to an older, still-existing entry in the timeline (larger HistoryIndex),
// skipping past entries whose directory no longer exists locally.
func (s *State) HistoryBackward(viewportRows int) (bool, string, error) {
	return s.historyNavigate(viewportRows, 1)
}

// HistoryForward moves to a newer, still-existing entry (smaller HistoryIndex), same skip behavior.
func (s *State) HistoryForward(viewportRows int) (bool, string, error) {
	return s.historyNavigate(viewportRows, -1)
}

func (s *State) historyNavigate(viewportRows int, step int) (bool, string, error) {
	idx := s.HistoryIndex
	var skipped []string
	for {
		if step > 0 {
			if len(s.History) == 0 || idx >= len(s.History)-1 {
				break
			}
		} else if idx <= 0 {
			break
		}
		idx += step
		target := pathloc.Canonical(s.History[idx])
		if target == "" {
			continue
		}
		if loc, err := pathloc.Parse(target); err == nil && loc.IsLocal() && !DirectoryExists(loc) {
			skipped = append(skipped, target)
			continue
		}
		prevIdx := s.HistoryIndex
		s.HistoryIndex = idx
		if err := s.loadPathString(target, "", viewportRows, noIndexCursorFallback, asyncLoadOpts{
			rollback: func() { s.HistoryIndex = prevIdx },
		}); err != nil {
			s.HistoryIndex = prevIdx
			return false, "", err
		}
		if !s.ListingPending && s.HistoryIndex >= 0 && s.HistoryIndex < len(s.History) {
			s.History[s.HistoryIndex] = pathloc.Canonical(s.Path.String())
		}
		return true, historySkipWarning(skipped), nil
	}
	return false, historySkipWarning(skipped), nil
}

func historySkipWarning(skipped []string) string {
	switch len(skipped) {
	case 0:
		return ""
	case 1:
		return fmt.Sprintf("Skipped missing directory %q", skipped[0])
	default:
		return fmt.Sprintf("Skipped %d missing directories, starting with %q", len(skipped), skipped[0])
	}
}

func (s *State) recordVisit(target string) uint64 {
	target = pathloc.Canonical(target)
	if target == "" {
		return 0
	}
	cur := pathloc.Canonical(s.Path.String())
	if target == cur {
		return 0
	}
	var base []string
	if len(s.History) > 0 && s.HistoryIndex < len(s.History) {
		// Drop the forward branch when navigating after history-back/forward.
		base = append([]string(nil), s.History[s.HistoryIndex:]...)
	}
	base = removePathFromSlice(base, target)
	hist := append([]string{target}, base...)
	if len(hist) > maxNavHistory {
		hist = hist[:maxNavHistory]
	}
	s.History = hist
	s.HistoryIndex = 0
	token := historyVisitSeq.Add(1)
	if s.historyVisitToken == nil {
		s.historyVisitToken = make(map[string]uint64)
	}
	s.historyVisitToken[target] = token
	s.pruneHistoryCursors()
	return token
}

func (s *State) rememberCursorForPath(dir string) {
	dir = pathloc.Canonical(dir)
	if dir == "" {
		return
	}
	name := ""
	path := ""
	if entry, ok := s.CurrentEntry(); ok {
		name = s.cursorSelectName()
		path = entry.Path
	}
	if s.HistoryCursorByPath == nil {
		s.HistoryCursorByPath = make(map[string]historyCursorSnapshot)
	}
	snap := historyCursorSnapshot{EntryName: name, Index: s.Cursor, CursorPath: path}
	if s.ListLayout == ListLayoutTree {
		snap.TreeExpanded = maps.Clone(s.TreeExpanded)
		snap.TreeExpandAllDepth = s.treeExpandAllDepth
	}
	s.HistoryCursorByPath[dir] = snap
}

func (s *State) recalledCursorFor(dir string) (selectedName string, indexFallback int, recalled bool) {
	dir = pathloc.Canonical(dir)
	if dir == "" {
		return "", noIndexCursorFallback, false
	}
	snap, ok := s.HistoryCursorByPath[dir]
	if !ok {
		return "", noIndexCursorFallback, false
	}
	return snap.EntryName, snap.Index, true
}

// RecalledCursorFor returns the saved highlight for dir from this panel's visit history.
func (s State) RecalledCursorFor(dir string) (entryName string, index int, ok bool) {
	return s.recalledCursorFor(dir)
}

// MergeNavigationHistories combines passive-first then active navigation histories,
// deduplicating by cleaned path and skipping empty paths.
func MergeNavigationHistories(passive, active []string) []string {
	seen := make(map[string]struct{})
	var out []string
	add := func(p string) {
		if p == "" || p == "." {
			return
		}
		cp := pathloc.Canonical(p)
		if cp == "" {
			return
		}
		if _, ok := seen[cp]; ok {
			return
		}
		seen[cp] = struct{}{}
		out = append(out, cp)
	}
	for _, p := range passive {
		add(p)
	}
	for _, p := range active {
		add(p)
	}
	return out
}

// BestRecalledCursor returns the best saved highlight for dir across panels. A non-empty
// entry name wins over index-only snapshots (e.g. cursor left on ".." when exiting once).
func BestRecalledCursor(dir string, states ...*State) (entryName string, index int, ok bool) {
	dir = pathloc.Canonical(dir)
	if dir == "" {
		return "", noIndexCursorFallback, false
	}
	var indexOnlyIdx int
	var indexOnly bool
	for _, st := range states {
		if st == nil {
			continue
		}
		n, i, found := st.recalledCursorFor(dir)
		if !found {
			continue
		}
		if n != "" {
			return n, i, true
		}
		if !indexOnly {
			indexOnlyIdx = i
			indexOnly = true
		}
	}
	if indexOnly {
		return "", indexOnlyIdx, true
	}
	return "", noIndexCursorFallback, false
}

// MergeHistoryCursorByPath merges cursor-recall maps. Entries in primary override secondary
// for the same directory key unless primary has an empty name and secondary does not.
func MergeHistoryCursorByPath(secondary, primary map[string]historyCursorSnapshot) map[string]historyCursorSnapshot {
	if len(secondary) == 0 && len(primary) == 0 {
		return nil
	}
	out := make(map[string]historyCursorSnapshot, len(secondary)+len(primary))
	for k, v := range secondary {
		out[k] = v
	}
	for k, v := range primary {
		if existing, exists := out[k]; exists && existing.EntryName != "" && v.EntryName == "" {
			continue
		}
		out[k] = v
	}
	return out
}

// NoIndexCursorFallback is the indexFallback value for load that means "use recall or row 0".
const NoIndexCursorFallback = noIndexCursorFallback

// LoadWithViewport loads path and restores selectedName, indexFallback, or HistoryCursorByPath recall.
func (s *State) LoadWithViewport(path string, selectedName string, viewportRows int, indexFallback int) error {
	return s.loadPathString(path, selectedName, viewportRows, indexFallback, asyncLoadOpts{})
}

func (s *State) resolveLoadCursor(loc pathloc.Path, selectedName string, indexFallback int) (string, int, bool) {
	if selectedName != "" || indexFallback != noIndexCursorFallback {
		return selectedName, indexFallback, false
	}
	sn, idx, ok := s.recalledCursorFor(loc.String())
	return sn, idx, ok
}

func (s *State) pruneHistoryCursors() {
	if len(s.HistoryCursorByPath) <= maxNavHistory {
		return
	}
	keep := make(map[string]struct{}, len(s.History))
	for _, p := range s.History {
		if cp := pathloc.Canonical(p); cp != "" {
			keep[cp] = struct{}{}
		}
	}
	for dir := range s.HistoryCursorByPath {
		if _, ok := keep[dir]; !ok {
			delete(s.HistoryCursorByPath, dir)
		}
	}
}

func removePathFromSlice(slice []string, target string) []string {
	want := pathloc.Canonical(target)
	if want == "" {
		return slice
	}
	out := slice[:0]
	for _, p := range slice {
		if pathloc.Canonical(p) != want {
			out = append(out, p)
		}
	}
	return out
}

// shouldCenterCursorOnListing reports whether ApplyListing should center the cursor after
// restoring a highlight. Recall and explicit selections (e.g. Parent) center on chdir;
// same-directory reloads (Refresh, SetShowHidden) keep minimal scroll.
func shouldCenterCursorOnListing(previousPath, listingLoc pathloc.Path, centerRecalled bool, selectedName string, indexFallback int) bool {
	if previousPath.Equal(listingLoc) {
		return false
	}
	return centerRecalled || selectedName != "" || indexFallback >= 0
}

// cursorAppearsCentered reports whether the highlight row sits in the viewport position produced by EnsureCursorCentered.
// A cursor pinned to the last row does not count: it may simply have been scrolled there.
func (s *State) cursorAppearsCentered(viewportRows int) bool {
	n := s.VisibleEntryCount()
	if viewportRows <= 0 || n == 0 {
		return false
	}
	row := s.Cursor - s.ScrollOffset
	if row == viewportRows/2 {
		return true
	}
	return n <= viewportRows && row == 0
}

// cursorAppearsEdged reports whether the highlight row sits at the edge-margin viewport position.
func (s *State) cursorAppearsEdged(viewportRows int) bool {
	n := s.VisibleEntryCount()
	if viewportRows <= 0 || n == 0 || EffectiveScrollMode(s.ScrollMode) != ScrollModeEdge {
		return false
	}
	eff := geom.EffectiveEdgeMargin(viewportRows, s.ScrollEdgeMargin)
	pos := s.Cursor - s.ScrollOffset
	topMargin := pos
	bottomMargin := viewportRows - 1 - pos
	if n <= viewportRows {
		return true
	}
	maxOffset := n - viewportRows
	if s.ScrollOffset == 0 && topMargin < eff {
		return true
	}
	if s.ScrollOffset == maxOffset && bottomMargin < eff {
		return true
	}
	return topMargin >= eff && bottomMargin >= eff
}

// applyHighlightScroll is the single scroll policy after the highlight row is chosen (by name, path, or index).
// When centerOnHighlight is true, the row is centered when possible (Parent, rename recall, history re-entry).
// fallbackViewportRows may be stale (e.g. captured before chdir); FileListViewportRows is consulted when set.
func (s *State) applyHighlightScroll(fallbackViewportRows int, centerOnHighlight bool) {
	vr := s.effectiveFileListViewportRows(fallbackViewportRows)
	s.clampCursor()
	if centerOnHighlight {
		s.EnsureCursorCentered(vr)
		return
	}
	switch EffectiveScrollMode(s.ScrollMode) {
	case ScrollModeCenter:
		s.EnsureCursorCentered(vr)
	case ScrollModeEdge:
		s.EnsureCursorEdge(vr)
	default:
		s.EnsureCursorVisible(vr)
	}
}

func (s *State) effectiveFileListViewportRows(fallback int) int {
	if s.FileListViewportRows != nil {
		if vr := s.FileListViewportRows(); vr > 0 {
			return vr
		}
	}
	return fallback
}

// clampScrollKeepingCursorVisible returns a scroll offset that prefers preferredScroll while keeping cursor visible.
func clampScrollKeepingCursorVisible(preferredScroll, cursor, viewportRows, entryCount int) int {
	if viewportRows <= 0 || entryCount == 0 {
		return 0
	}
	scroll := preferredScroll
	maxOffset := entryCount - viewportRows
	if maxOffset < 0 {
		maxOffset = 0
	}
	if scroll > maxOffset {
		scroll = maxOffset
	}
	if scroll < 0 {
		scroll = 0
	}
	if cursor < scroll {
		scroll = cursor
	}
	if cursor >= scroll+viewportRows {
		scroll = cursor - viewportRows + 1
	}
	return scroll
}

// survivingNameFromCursor returns the name of the cursor entry if it is still present in
// fresh, otherwise of the first entry below it (in the current visible order) that is, or ""
// when none is. Used on a same-directory reload so the highlight stays on its entry, and a
// deleted cursor entry hands it to its next neighbour rather than to whatever now sits at the
// old row index.
func (s *State) survivingNameFromCursor(fresh []localfs.Entry) string {
	names := make(map[string]struct{}, len(fresh))
	for i := range fresh {
		names[SelectName(s.Path, fresh[i].Path, fresh[i].Name)] = struct{}{}
	}
	for i := s.Cursor; i < s.VisibleEntryCount(); i++ {
		entry, _, ok := s.VisibleEntry(i)
		if !ok {
			continue
		}
		name := SelectName(s.Path, entry.Path, entry.Name)
		if _, ok := names[name]; ok {
			return name
		}
	}
	return ""
}

// finishSameDirectoryReloadScroll applies scroll policy after a same-directory listing reload.
func (s *State) finishSameDirectoryReloadScroll(priorCursor, priorScroll, viewportRows int, wasCentered bool) {
	vr := s.effectiveFileListViewportRows(viewportRows)
	s.clampCursor()
	n := s.VisibleEntryCount()

	if s.ScrollMode == ScrollModeCenter {
		s.applyHighlightScroll(viewportRows, true)
		return
	}
	if wasCentered {
		s.applyHighlightScroll(viewportRows, true)
		return
	}
	// Keep the highlight on the same viewport row it occupied before the reload, even when
	// its index shifted (entries above it removed/added), so a delete doesn't jump the view.
	s.ScrollOffset = clampScrollKeepingCursorVisible(s.Cursor-(priorCursor-priorScroll), s.Cursor, vr, n)
}

// EnsureCursorVisible updates ScrollOffset so Cursor is in the viewport.
func (s *State) EnsureCursorVisible(viewportRows int) {
	s.clampCursor()
	if viewportRows <= 0 || s.VisibleEntryCount() == 0 {
		s.ScrollOffset = 0
		return
	}

	maxOffset := s.VisibleEntryCount() - viewportRows
	if maxOffset < 0 {
		maxOffset = 0
	}
	if s.ScrollOffset > maxOffset {
		s.ScrollOffset = maxOffset
	}
	if s.ScrollOffset < 0 {
		s.ScrollOffset = 0
	}
	if s.Cursor < s.ScrollOffset {
		s.ScrollOffset = s.Cursor
	}
	if s.Cursor >= s.ScrollOffset+viewportRows {
		s.ScrollOffset = s.Cursor - viewportRows + 1
	}
}

// EnsureCursorCentered sets ScrollOffset so the cursor row is near the middle of the viewport.
func (s *State) EnsureCursorCentered(viewportRows int) {
	s.clampCursor()
	n := s.VisibleEntryCount()
	if viewportRows <= 0 || n == 0 {
		s.ScrollOffset = 0
		return
	}
	if n <= viewportRows {
		s.ScrollOffset = 0
		return
	}
	maxOffset := n - viewportRows
	half := viewportRows / 2
	target := s.Cursor - half
	if target < 0 {
		target = 0
	}
	if target > maxOffset {
		target = maxOffset
	}
	s.ScrollOffset = target
}

// EnsureCursorEdge updates ScrollOffset only when the cursor is within [ui.scroll].edge_margin rows of the viewport edge.
func (s *State) EnsureCursorEdge(viewportRows int) {
	s.clampCursor()
	n := s.VisibleEntryCount()
	if viewportRows <= 0 || n == 0 {
		s.ScrollOffset = 0
		return
	}
	s.ScrollOffset = geom.ScrollOffsetEdge(s.Cursor, s.ScrollOffset, viewportRows, n, s.ScrollEdgeMargin)
}

// EnsureCursorInViewport scrolls according to ScrollMode.
func (s *State) EnsureCursorInViewport(fallbackViewportRows int) {
	vr := s.effectiveFileListViewportRows(fallbackViewportRows)
	switch EffectiveScrollMode(s.ScrollMode) {
	case ScrollModeCenter:
		s.EnsureCursorCentered(vr)
	case ScrollModeEdge:
		s.EnsureCursorEdge(vr)
	default:
		s.EnsureCursorVisible(vr)
	}
}

// OpenFilter starts editing the panel-local quick filter.
func (s *State) OpenFilter(viewportRows int) {
	s.Filter.Editing = true
	s.rebuildFilter()
	s.clampCursor()
	s.EnsureCursorInViewport(viewportRows)
}

// AcceptFilter exits editing while keeping the current filtered view.
func (s *State) AcceptFilter(viewportRows int) {
	s.Filter.Editing = false
	s.Filter.Active = s.Filter.Query != ""
	if !s.Filter.Active {
		s.Filter.ClearResults()
	}
	s.clampCursor()
	s.EnsureCursorInViewport(viewportRows)
}

// CancelFilter exits editing and restores the unfiltered panel view. While the hiding quick filter
// narrows the listing the restore is deferred (quickRestorePending): the narrowed rows stay, so the
// cursor still names the same entry for the action that follows and a navigation does not flash
// the old directory unfiltered. SettleQuickFilter completes the restore.
func (s *State) CancelFilter(viewportRows int) {
	s.Filter.Editing = false
	if s.filterOptions().Hide && !search.Parse(s.Filter.Query).Empty() {
		s.Filter.Query, s.Filter.Cursor, s.Filter.Active = "", 0, false
		s.Filter.ClearResults()
		s.quickRestorePending = true
		return
	}
	s.applyFilterQuery("", viewportRows)
}

// SettleQuickFilter completes a deferred quick-filter restore (see CancelFilter) unless a
// navigation is pending: then the narrowed rows stay until the new listing applies and its
// rebuild clears the flag.
func (s *State) SettleQuickFilter(viewportRows int) {
	if !s.quickRestorePending || s.NavigationPending() {
		return
	}
	s.rebuildFilter()
	s.clampCursor()
	s.EnsureCursorInViewport(viewportRows)
}

// ClearFilter removes the query and restores all entries while preserving edit mode.
func (s *State) ClearFilter(viewportRows int) {
	editing := s.Filter.Editing
	s.applyFilterQuery("", viewportRows)
	s.Filter.Editing = editing
}

// AppendFilterRune inserts a printable rune at the caret.
func (s *State) AppendFilterRune(value rune, viewportRows int) {
	s.applyFilterQuery(s.Filter.InsertRune(value), viewportRows)
}

// BackspaceFilter removes the rune before the caret.
func (s *State) BackspaceFilter(viewportRows int) {
	if next, changed := s.Filter.Backspace(); changed {
		s.applyFilterQuery(next, viewportRows)
	}
}

// MoveFilterCursorHome moves the filter caret to the start of the query.
func (s *State) MoveFilterCursorHome() {
	s.Filter.Cursor = 0
}

// MoveFilterCursorEnd moves the filter caret to the end of the query.
func (s *State) MoveFilterCursorEnd() {
	s.Filter.Cursor = len([]rune(s.Filter.Query))
}

// CycleFilterMatch moves the cursor through fuzzy matches in an order controlled by
// Filter.CycleRanked ("visual" = row order, "ranked" = score order).
// If nothing matches the current filter query, delta is applied as a normal cursor step (see Move).
// Movement wraps at the first and last matched rows.
func (s *State) CycleFilterMatch(delta int, viewportRows int) {
	cur, ok := s.Filter.Cycle(s.Cursor, delta, s.filterOptions())
	if !ok {
		s.Move(delta, viewportRows)
		return
	}
	s.Cursor = cur
	s.clampCursor()
	s.EnsureCursorInViewport(viewportRows)
}

func (s *State) loadPathString(path string, selectedName string, viewportRows int, indexFallback int, remote asyncLoadOpts) error {
	loc, err := pathloc.Parse(path)
	if err != nil {
		return err
	}
	return s.load(loc, selectedName, viewportRows, indexFallback, remote)
}

func (s *State) load(loc pathloc.Path, selectedName string, viewportRows int, indexFallback int, remote asyncLoadOpts) error {
	if !s.climbToExistingAncestor {
		s.ancestorClimbOrigin = pathloc.Path{}
	}
	if !loc.Equal(s.Path) {
		s.rememberCursorForPath(s.Path.String())
		s.dropNewFileMarks(s.Path.String())
		s.dropRenameMarks(s.Path.String())
	}
	selectedName, indexFallback, centerRecalled := s.resolveLoadCursor(loc, selectedName, indexFallback)
	if s.ScheduleAsyncLoad != nil {
		if s.ScheduleAsyncLoad(AsyncLoadRequest{
			Loc:                  loc,
			SelectedName:         selectedName,
			ViewportRows:         viewportRows,
			IndexFallback:        indexFallback,
			CenterRecalledCursor: centerRecalled,
			Rollback:             remote.rollback,
			OnApplied:            remote.onApplied,
			SkipUnchanged:        remote.skipUnchanged,
			SyncHistoryHead:      remote.syncHistoryHead,
			ListingEpoch:         s.ListingEpoch,
			TreePrefetch:         s.TreePrefetchIDs(loc),
			HistoryVisit:         remote.historyVisit,
			HistoryPath:          remote.historyPath,
		}) {
			s.ListingPending = true
			s.ListingPendingPath = loc.String()
			if s.OnAsyncLoadPending != nil {
				s.OnAsyncLoadPending()
			}
			return nil
		}
	}
	backendEntries, listingLoc, gitignoreActive, dotfilesHiddenActive, err := s.fetchBackendEntries(loc)
	if err != nil {
		return err
	}
	s.GitignoreActive = gitignoreActive
	s.DotfilesHiddenActive = dotfilesHiddenActive
	if remote.skipUnchanged && s.ListingUnchanged(listingLoc, backendEntries) {
		return nil
	}
	if err := s.ApplyListing(listingLoc, backendEntries, selectedName, viewportRows, indexFallback, centerRecalled); err != nil {
		return err
	}
	if remote.onApplied != nil {
		remote.onApplied()
	}
	return nil
}

func (s *State) fetchBackendEntries(loc pathloc.Path) ([]fsbackend.Entry, pathloc.Path, bool, bool, error) {
	return FetchListing(context.Background(), s.ListingRefreshSnapshot(loc, 0))
}

// DirectoryExists reports whether loc is an existing directory on the backing VFS.
func DirectoryExists(loc pathloc.Path) bool {
	if loc.IsZero() {
		return false
	}
	entry, err := fsbackend.Default().Stat(context.Background(), loc)
	if err != nil {
		return false
	}
	return entry.Type == fsbackend.EntryDirectory
}

// ApplyListing commits backend entries into panel state (used after sync or async remote list).
func (s *State) ApplyListing(listingLoc pathloc.Path, backendEntries []fsbackend.Entry, selectedName string, viewportRows int, indexFallback int, centerRecalled bool) error {
	return s.ApplyListingWithProbes(listingLoc, backendEntries, selectedName, viewportRows, indexFallback, centerRecalled, nil)
}

// ApplyListingWithProbes is ApplyListing with the directory's filesystem probes (volume space,
// device id, git work-tree root) supplied by the caller — normally computed off the UI goroutine
// by ProbeListingPath right after the listing fetch. A nil probes runs them synchronously here.
func (s *State) ApplyListingWithProbes(listingLoc pathloc.Path, backendEntries []fsbackend.Entry, selectedName string, viewportRows int, indexFallback int, centerRecalled bool, probes *PathProbes) error {
	_, err := s.ApplyListingPrefetched(listingLoc, backendEntries, selectedName, viewportRows, indexFallback, centerRecalled, probes, nil, false)
	return err
}

// ApplyListingPrefetched is ApplyListingWithProbes plus already-fetched child listings
// (AsyncLoadRequest.TreePrefetch results) that the tree re-expansion consumes synchronously
// instead of dispatching one async load per remembered directory.
//
// collapseMissing (navigation only) drops, instead of loading asynchronously, every remembered
// expanded folder (TreePrefetchIDs of the recalled snapshot) that is absent from prefetch, plus
// every remembered folder beneath one. reverted is the number of dropped folders that were
// expected in prefetch; a same-directory reload ignores collapseMissing.
func (s *State) ApplyListingPrefetched(listingLoc pathloc.Path, backendEntries []fsbackend.Entry, selectedName string, viewportRows int, indexFallback int, centerRecalled bool, probes *PathProbes, prefetch map[string]TreePrefetchResult, collapseMissing bool) (reverted int, err error) {
	s.treePrefetch = prefetch
	defer func() { s.treePrefetch = nil }()
	localEntries, err := fsbackend.ToPanelEntries(backendEntries)
	if err != nil {
		return 0, err
	}

	s.ListingEpoch++

	previousPath := s.Path
	climbOrigin := s.ancestorClimbOrigin
	s.ancestorClimbOrigin = pathloc.Path{}
	if !climbOrigin.IsZero() && previousPath.Equal(climbOrigin) && !listingLoc.Equal(climbOrigin) && climbOrigin.HasPrefix(listingLoc) {
		if name := firstMissingChildName(listingLoc, climbOrigin); name != "" {
			selectedName = name
		}
		// indexFallback is the cursor inside the vanished dir, meaningless here. Fall back to
		// where the cursor sat when we last left this ancestor: with the missing child gone
		// that index lands on the entry after it.
		indexFallback = noIndexCursorFallback
		if _, idx, ok := s.recalledCursorFor(listingLoc.String()); ok {
			indexFallback = idx
		}
	}
	sameDirReload := previousPath.Equal(listingLoc)
	priorCursor := s.Cursor
	priorTreeCursorID := ""
	var priorTreeFallback []string
	if s.ListLayout == ListLayoutTree && sameDirReload {
		if rawIdx, ok := s.rawIndexForCursor(); ok && rawIdx >= 0 && rawIdx < len(s.treeRows) {
			priorTreeCursorID = s.treeRows[rawIdx].ID
			priorTreeFallback = treeNeighbourIDs(s.treeRows, rawIdx)
		}
	}
	priorScroll := s.ScrollOffset
	wasCentered := false
	var nextSurvivor string
	// A tree reload, or a tree history recall, reselects by full row path (treeCursorFallback for
	// a deleted row) — never by name, which could land on a same-named row in another branch.
	recalledTreeCursor := ""
	if s.ListLayout == ListLayoutTree && !sameDirReload && centerRecalled {
		recalledTreeCursor = s.HistoryCursorByPath[pathloc.Canonical(listingLoc.String())].CursorPath
	}
	treeReselect := priorTreeCursorID != "" || recalledTreeCursor != ""
	if sameDirReload {
		wasCentered = s.cursorAppearsCentered(s.effectiveFileListViewportRows(viewportRows))
		if indexFallback < 0 {
			// No caller index: a cursor entry deleted with nothing below it lands on the new last row.
			indexFallback = priorCursor
		}
		if !treeReselect {
			nextSurvivor = s.survivingNameFromCursor(localEntries)
		}
	}
	var newlyAppeared []string
	// hadPriorListing is false only before the very first listing lands on a panel built by
	// NewDeferred (Path already set, Entries still empty), where the diff below would otherwise
	// mark every file in the startup directory as new. A State that already carries entries
	// (constructed in place, or reloaded after showing another directory) always counts as
	// having one, and once a listing has been applied an empty directory gaining files still
	// diffs normally.
	hadPriorListing := s.listingApplied || len(s.Entries) > 0
	diffListing := sameDirReload && hadPriorListing && s.entriesShowHidden == s.ShowHidden
	// Rows of a flat tag view come from many directories, so a name diff would mark by the wrong one.
	if diffListing && !listingLoc.IsTagList() {
		newlyAppeared = newlyAppearedNames(s.Entries, localEntries)
	}
	s.entriesShowHidden = s.ShowHidden
	s.listingApplied = true
	s.Path = listingLoc
	if !listingLoc.IsLocal() {
		s.WithIndex = false
		s.GitignoreActive = false
		s.GitColumnActive = false
		s.GitPending = false
		s.GitByPath = nil
		s.VolumeSpaceOK = false
		s.VolumeAvailBytes = 0
		s.VolumeTotalBytes = 0
		s.ListingDeviceValid = false
	} else {
		heavy := s.SuppressHeavyPathProbes == nil || !s.SuppressHeavyPathProbes(listingLoc)
		if probes == nil {
			pr := ProbeListingPath(listingLoc, heavy)
			probes = &pr
		}
		if heavy {
			s.VolumeSpaceOK = probes.VolumeOK
			s.VolumeAvailBytes, s.VolumeTotalBytes = 0, 0
			if probes.VolumeOK {
				s.VolumeAvailBytes, s.VolumeTotalBytes = probes.VolumeAvail, probes.VolumeTotal
			}
			s.ListingDevice = probes.Device
			s.ListingDeviceValid = probes.DeviceOK
		} else {
			s.ListingDeviceValid = false
		}
	}
	s.prepareGitColumn(listingLoc, localEntries, probes, sameDirReload)
	s.syncEntryFilterToPath()
	driftCarried := s.carryIndexDrift(sameDirReload, localEntries)
	s.Entries = localEntries
	if len(newlyAppeared) > 0 {
		s.AddNewFileMarks(listingLoc, newlyAppeared)
	}
	s.treeByPath = nil
	s.rebuildListingByPath()
	s.recomputeSelectionListedBytes()
	s.Cursor = 0
	s.ScrollOffset = 0
	// The cursor restarts, so a frozen quick-filter narrowing has no raw row left to restore to.
	s.quickRestorePending = false
	if !previousPath.Equal(listingLoc) {
		s.invalidateCarouselChildCache()
		s.notifyChdir(previousPath, listingLoc)
	}
	// Activate disk-total primary sort before ApplySort so the first paint matches MC-style
	// disk ordering when a user-initiated analysis has run and cache already covers this listing
	// (no idle timer / reconcile delay). Selection-size cache alone must not enable this.
	s.activateDiskTotalsSortIfCached()
	s.ApplySort()
	if s.ListLayout == ListLayoutTree {
		// TreeRoots is always re-rooted fresh from the just-fetched listing — cached subtree
		// content is never reused — but the *set* of which dirs were expanded carries over: from
		// the live in-memory state on a same-directory refresh, or from the per-path recall
		// snapshot on navigation. restoreTreeExpansions re-fetches each remembered dir's children
		// via setTreeNodeExpanded (async when a child scheduler is wired). Reseeded after ApplySort (not
		// before) so depth-0 tree rows reflect the panel's sort setting instead of raw backend
		// order.
		var keep map[string]bool
		if sameDirReload {
			keep = s.TreeExpanded
		} else if snap, ok := s.HistoryCursorByPath[pathloc.Canonical(listingLoc.String())]; ok {
			keep = maps.Clone(snap.TreeExpanded)
			s.treeExpandAllDepth = snap.TreeExpandAllDepth
			s.treeExpandAllAuto = false
			if collapseMissing {
				// Evaluated against keep (the recalled snapshot) and listingLoc, not s.Path:
				// s.Path already equals listingLoc here, so TreePrefetchIDs would read the live set.
				if reverted = dropUnfetchedTreeFolders(listingLoc, keep, prefetch); reverted > 0 {
					s.treeExpandAllDepth = 0 // the recalled depth no longer describes the tree
				}
			}
		} else {
			s.treeExpandAllDepth = 0
			s.treeExpandAllAuto = false
		}
		// Every location change (and same-dir refresh) discards the old TreeRoots and re-fetches
		// remembered dirs, so anything still in flight is dead work.
		s.abandonTreeChildLoads(false)
		s.treePriorChildren = nil
		if diffListing {
			s.treePriorChildren = make(map[string][]localfs.Entry)
			snapshotTreeChildren(s.TreeRoots, s.treePriorChildren)
		}
		s.TreeRoots = treeRootsFromEntries(s.Entries)
		s.treeByPath = nil
		s.TreeExpanded = keep
		s.restoreTreeExpansions()
		s.rebuildTreeRows()
		if s.treeExpandAllAuto && len(s.treeExpandAwait) == 0 {
			// A mid-cascade reload re-fetched the in-flight level synchronously (prefetch), so no
			// ApplyTreeChildLoad is left to drive the next level.
			_ = s.driveExpandAllTreeAuto(viewportRows)
		}
	}
	s.rebuildFilter()
	found := false
	if selectedName != "" && !treeReselect {
		found = s.SelectVisibleEntry(selectedName)
	}
	if !found && nextSurvivor != "" {
		found = s.SelectVisibleEntry(nextSurvivor)
	}
	if !found && indexFallback >= 0 && len(s.Entries) > 0 {
		if indexFallback >= len(s.Entries) {
			s.Cursor = len(s.Entries) - 1
		} else {
			s.Cursor = indexFallback
		}
	}
	if s.ListLayout == ListLayoutTree {
		s.treeCursorFallback = nil
		switch {
		case sameDirReload && priorTreeCursorID != "":
			s.treeCursorID = priorTreeCursorID
			s.treeCursorFallback = priorTreeFallback
			s.selectTreeCursorRow()
		case recalledTreeCursor != "":
			s.selectVisibleEntryByPath(recalledTreeCursor)
			s.treeCursorID = recalledTreeCursor
		}
	}
	if sameDirReload {
		s.finishSameDirectoryReloadScroll(priorCursor, priorScroll, viewportRows, wasCentered)
	} else {
		centerOnHighlight := s.ScrollMode == ScrollModeCenter || shouldCenterCursorOnListing(previousPath, listingLoc, centerRecalled, selectedName, indexFallback)
		s.applyHighlightScroll(viewportRows, centerOnHighlight)
	}
	if len(s.History) == 0 {
		cp := pathloc.Canonical(listingLoc.String())
		if cp != "" {
			s.History = []string{cp}
			s.HistoryIndex = 0
		}
	}
	if !s.SkipIndexDrift {
		s.scheduleIndexDrift(driftCarried)
	}
	if s.OnDirectoryChange != nil {
		s.OnDirectoryChange()
	}
	return reverted, nil
}

// probes, when non-nil, supplies the already-resolved work-tree root (see PathProbes); nil
// resolves it here. keepCells (a same-directory reload) keeps the previous GitByPath cells while
// the new status is fetched, as long as the work-tree root is unchanged; the result merges over
// them.
func (s *State) prepareGitColumn(listingLoc pathloc.Path, entries []localfs.Entry, probes *PathProbes, keepCells bool) {
	// Any tree-child git-status fetches still in flight belong to the directory being left; their
	// eventual arrival will be rejected by applyGitStatusLoad's isWithinDir/GitColumnActive checks
	// anyway, so stop waiting on them rather than leaving the counter stuck non-zero forever.
	s.gitStatusChildPending = 0
	if !listingLoc.IsLocal() {
		return
	}
	host, err := listingLoc.FilePath()
	if err != nil {
		s.GitColumnActive = false
		s.GitPending = false
		s.GitByPath = nil
		return
	}
	if s.WithIndex { // the strip shows index states, so no git query
		s.GitColumnActive = false
		s.GitPending = false
		s.GitByPath = nil
		return
	}
	workRoot := ""
	if probes != nil {
		workRoot = probes.WorkRoot
	} else {
		workRoot = gitignore.ValidWorkTreeRoot(host)
	}
	s.GitColumnActive = workRoot != ""
	if !keepCells || workRoot == "" || workRoot != s.gitWorkRoot {
		s.GitByPath = nil
	}
	s.gitWorkRoot = workRoot
	if !s.GitColumnActive {
		s.GitPending = false
		return
	}
	if s.ScheduleGitStatus == nil {
		s.GitPending = false
		return
	}
	s.GitPending = true
	paths := make([]gitstatus.ListingPaths, len(entries))
	for i, e := range entries {
		paths[i] = gitstatus.ListingPaths{
			AbsPath: pathloc.Clean(e.Path),
			IsDir:   e.Type == localfs.EntryDirectory,
		}
	}
	if !s.ScheduleGitStatus(GitStatusRequest{
		WorkRoot: workRoot,
		ListDir:  host,
		Paths:    paths,
	}) {
		s.GitPending = false
	}
}

// RescheduleGitStatusIfNeeded schedules an async git status fetch when the panel is inside a
// git work tree but no data has been loaded yet. Call this after wiring ScheduleGitStatus
// if the initial load ran before the scheduler was available.
func (s *State) RescheduleGitStatusIfNeeded() {
	if !s.GitColumnActive || s.GitPending || s.GitByPath != nil || s.ScheduleGitStatus == nil {
		return
	}
	if !s.Path.IsLocal() {
		return
	}
	host, err := s.Path.FilePath()
	if err != nil {
		return
	}
	workRoot := gitignore.ValidWorkTreeRoot(host)
	if workRoot == "" {
		return
	}
	s.GitPending = true
	paths := make([]gitstatus.ListingPaths, len(s.Entries))
	for i, e := range s.Entries {
		paths[i] = gitstatus.ListingPaths{
			AbsPath: pathloc.Clean(e.Path),
			IsDir:   e.Type == localfs.EntryDirectory,
		}
	}
	if !s.ScheduleGitStatus(GitStatusRequest{
		WorkRoot: workRoot,
		ListDir:  host,
		Paths:    paths,
	}) {
		s.GitPending = false
	}
}

func (s *State) notifyChdir(oldPath, newPath pathloc.Path) {
	oldC := pathloc.Canonical(oldPath.String())
	newC := pathloc.Canonical(newPath.String())
	if oldC == newC {
		return
	}
	s.IdleDiskTotalsSort = false
	s.normalizeSelectedStripCursor()
}

// SelectedStripPaths returns all selected paths shown in the selections sub-pane.
// Empty when every selection lives in the current directory (strip hidden).
func (s *State) SelectedStripPaths() []string {
	s.ensureSelectionDerived()
	return s.selDerivedCache.stripPaths
}

// SelectedStripRows returns the selections sub-pane rows: one per selected path, or the folded
// directory tree of them when Strip.Tree is set. The slice is cached; do not modify it.
func (s *State) SelectedStripRows() []selstrip.Row {
	s.ensureSelectionDerived()
	c := &s.selDerivedCache
	if !c.stripRowsBuilt || c.stripRowsTree != s.Strip.Tree || c.stripRowsRev != s.Strip.CollapsedRev {
		if s.Strip.Tree {
			c.stripRows = selstrip.TreeRows(s.SelectedStripTreeNodes(), s.Strip.Collapsed)
		} else {
			c.stripRows = selstrip.FlatRows(c.stripPaths)
		}
		c.stripRowsBuilt, c.stripRowsTree, c.stripRowsRev = true, s.Strip.Tree, s.Strip.CollapsedRev
	}
	return c.stripRows
}

// SelectedStripTreeNodes returns the full label tree of the strip paths (every folder open),
// cached until the paths change; folding re-flattens it without relabelling. Shared: read only.
func (s *State) SelectedStripTreeNodes() []treeflat.Node[treeflat.PathNode] {
	s.ensureSelectionDerived()
	c := &s.selDerivedCache
	if c.stripTree == nil {
		c.stripTree = selstrip.NewTree(c.stripPaths, s.Path.String())
	}
	return c.stripTree.Nodes()
}

// SelectedStripCount is the number of rows in the selections sub-pane for the current directory.
func (s *State) SelectedStripCount() int {
	return len(s.SelectedStripRows())
}

// MoveSelectedStrip moves the selected-strip cursor by delta and keeps it visible.
func (s *State) MoveSelectedStrip(delta int, stripViewportRows int) {
	s.Strip.Move(delta, s.SelectedStripCount(), stripViewportRows)
}

// RememberStripCursor records the path under the strip cursor.
func (s *State) RememberStripCursor() {
	s.Strip.Remember(s.SelectedStripRows())
}

// RestoreStripCursor moves the strip cursor back to Strip.CursorPath when it is still in the strip.
func (s *State) RestoreStripCursor() {
	s.Strip.Restore(s.SelectedStripRows())
}

// SelectedStripTop moves the selected-strip cursor to the first row.
func (s *State) SelectedStripTop(stripViewportRows int) {
	s.Strip.Top(s.SelectedStripCount(), stripViewportRows)
}

// SelectedStripBottom moves the selected-strip cursor to the last row.
func (s *State) SelectedStripBottom(stripViewportRows int) {
	s.Strip.Bottom(s.SelectedStripCount(), stripViewportRows)
}

func (s *State) normalizeSelectedStripCursor() {
	s.EnsureSelectedStripCursorVisible(0)
}

// EnsureSelectedStripCursorVisible clamps the selected-strip cursor and scroll to the viewport.
func (s *State) EnsureSelectedStripCursorVisible(stripViewportRows int) {
	s.Strip.Clamp(s.SelectedStripCount(), stripViewportRows)
}

// SelectedPathAtStripIndex returns the absolute path at the given strip row index, or "", false.
// A tree-mode folder row yields the folder's directory path.
func (s *State) SelectedPathAtStripIndex(index int) (string, bool) {
	rows := s.SelectedStripRows()
	if index < 0 || index >= len(rows) {
		return "", false
	}
	return rows[index].Path, true
}

// ToggleOrRemoveStripSelection deselects the strip row at the cursor; a tree-mode folder row
// deselects everything under that folder.
func (s *State) ToggleOrRemoveStripSelection() bool {
	rows := s.SelectedStripRows()
	if s.Strip.Cursor < 0 || s.Strip.Cursor >= len(rows) {
		return false
	}
	if row := rows[s.Strip.Cursor]; row.Group {
		s.UnselectUnder(row.Path)
	} else {
		s.applySelectionRemove(row.Path)
		s.normalizeSelectedStripCursor()
	}
	return true
}

// UnselectUnder deselects every selected path below dir.
func (s *State) UnselectUnder(dir string) {
	var under []string
	for p, on := range s.SelectedPaths {
		if on && isStrictPathDescendant(dir, p) {
			under = append(under, p)
		}
	}
	s.RemoveSelections(under)
}

// SelectVisibleEntry moves the cursor onto the row named name in this panel's directory. A name
// that is a fileindex path (SelectName in a flat tag view) selects that row by path. In tree
// mode the name is resolved to its full path under Path and matched exactly, so a same-named row
// in another branch can never be selected; nested rows are selected by path
// (selectVisibleEntryByPath).
func (s *State) SelectVisibleEntry(name string) bool {
	if _, _, ok := pathloc.CutIndexPrefix(name); ok { // a listing name never holds a "/"
		return s.selectVisibleEntryByPath(name)
	}
	if s.ListLayout == ListLayoutTree {
		target, err := s.Path.Join(name)
		if err != nil {
			return false
		}
		return s.selectVisibleEntryByPath(target.String())
	}
	for i := 0; i < s.VisibleEntryCount(); i++ {
		entry, _, ok := s.VisibleEntry(i)
		if ok && entry.Name == name {
			s.Cursor = i
			return true
		}
	}
	return false
}

// SelectVisibleEntryInViewport selects by visible name and scrolls according to ScrollMode.
func (s *State) SelectVisibleEntryInViewport(name string, viewportRows int) bool {
	if !s.SelectVisibleEntry(name) {
		return false
	}
	s.EnsureCursorInViewport(viewportRows)
	return true
}

// SelectVisibleEntryPathInViewport selects the row at absPath (any tree depth) and scrolls according to ScrollMode.
func (s *State) SelectVisibleEntryPathInViewport(absPath string, viewportRows int) bool {
	if !s.selectPathOrArmTreeCursor(absPath) {
		return false
	}
	s.EnsureCursorInViewport(viewportRows)
	return true
}

// SelectVisibleEntryCentered selects by visible name and scrolls to center the row when possible.
// Used after in-place operations (rename) so scroll matches explicit navigation recall, independent of ScrollMode.
func (s *State) SelectVisibleEntryCentered(name string, viewportRows int) bool {
	if !s.SelectVisibleEntry(name) {
		return false
	}
	s.applyHighlightScroll(viewportRows, true)
	return true
}

// SelectVisibleEntryPathCentered selects the row at absPath (any tree depth) and centers it.
func (s *State) SelectVisibleEntryPathCentered(absPath string, viewportRows int) bool {
	if !s.selectPathOrArmTreeCursor(absPath) {
		return false
	}
	s.applyHighlightScroll(viewportRows, true)
	return true
}

// selectPathOrArmTreeCursor selects absPath, or in tree layout, when its row is not loaded yet
// (a reload re-fetches expanded subdirectories asynchronously), arms treeCursorID so the cursor
// lands on it once the child load applies.
func (s *State) selectPathOrArmTreeCursor(absPath string) bool {
	if s.selectVisibleEntryByPath(absPath) {
		return true
	}
	if s.ListLayout == ListLayoutTree && absPath != "" {
		s.treeCursorID = pathloc.Canonical(absPath)
		s.treeCursorFallback = nil
	}
	return false
}

func (s *State) selectVisibleEntryByPath(absPath string) bool {
	if absPath == "" {
		return false
	}
	want := pathloc.Canonical(absPath)
	if want == "" {
		return false
	}
	for i := 0; i < s.VisibleEntryCount(); i++ {
		entry, _, ok := s.VisibleEntry(i)
		if !ok {
			continue
		}
		// Cheap string compare first; Canonical only for rows it does not settle.
		if entry.Path == want || pathloc.Canonical(entry.Path) == want {
			s.Cursor = i
			return true
		}
	}
	return false
}

func (s *State) clampCursor() {
	count := s.VisibleEntryCount()
	if count == 0 {
		s.Cursor = 0
		s.ScrollOffset = 0
		return
	}
	if s.Cursor < 0 {
		s.Cursor = 0
	}
	if s.Cursor >= count {
		s.Cursor = count - 1
	}
}

func (s *State) applyFilterQuery(query string, viewportRows int) {
	// Hiding reshuffles display positions; keep the cursor on its entry across the rebuild.
	rawIdx, hadRaw := 0, false
	if s.filterOptions().Hide {
		rawIdx, hadRaw = s.rawIndexForCursor()
	}
	s.Filter.Query = query
	s.rebuildEntryFilter()
	if hadRaw {
		if cur, ok := s.cursorForRawIndex(rawIdx); ok {
			s.Cursor = cur
		}
	}
	if cur, ok := s.Filter.Apply(query, s.filterNames(), s.filterOptions()); ok {
		s.Cursor = cur
	}
	s.clampCursor()
	s.EnsureCursorInViewport(viewportRows)
}

func (s *State) filterNames() []string {
	count := s.VisibleEntryCount()
	names := make([]string, count)
	for i := 0; i < count; i++ {
		entry, _, _ := s.VisibleEntry(i)
		names[i] = entry.Name
	}
	return names
}

func (s *State) rebuildFilter() {
	s.rebuildEntryFilter()
	s.Filter.Rebuild(s.filterNames(), s.filterOptions())
}

// InvertSelection toggles selection for all visible entries.
func (s *State) InvertSelection() {
	count := s.VisibleEntryCount()
	if count == 0 {
		return
	}
	listingSet := make(map[string]bool, count)
	newSel := make(map[string]bool, count)
	hasDirs := false
	for i := 0; i < count; i++ {
		entry, _, ok := s.VisibleEntry(i)
		if !ok {
			continue
		}
		listingSet[entry.Path] = true
		wasSelected := s.SelectedPaths != nil && s.SelectedPaths[entry.Path]
		if wasSelected {
			continue
		}
		newSel[entry.Path] = true
		if entry.IsDir() {
			hasDirs = true
		}
	}
	// Keep off-listing selections that were not inverted.
	if s.SelectedPaths != nil {
		for p, on := range s.SelectedPaths {
			if !on || listingSet[p] {
				continue
			}
			newSel[p] = true
			if s.SelectedDirPaths != nil && s.SelectedDirPaths[p] {
				hasDirs = true
			} else if s.selectedPathIsDirectory(p) {
				hasDirs = true
			}
		}
	}
	if len(newSel) == 0 {
		s.clearSelectionState()
	} else {
		s.SelectedPaths = newSel
		s.selectionHasDirs = hasDirs
		if hasDirs {
			s.rebuildSelectedDirPaths()
		} else {
			s.SelectedDirPaths = nil
		}
		s.recomputeSelectionListedBytes()
	}
	s.invalidateSelectionDerived()
	s.normalizeSelectedStripCursor()
}

// ClearSelection removes all tagged paths on this panel (any directory).
func (s *State) ClearSelection() {
	s.clearSelectionState()
	s.Strip.CursorPath = ""
	s.invalidateSelectionDerived()
	s.normalizeSelectedStripCursor()
}

// SelectGroup selects entries matching spec (pattern against basename or meta values, AND the
// checked file types, with the files/dirs-only switches; Invert is ignored).
// meta: optional meta column data; when Cols is non-empty, values are also matched; OnlyMeta skips filename.
// The returned bool reports whether the pattern matched any entry.
func (s *State) SelectGroup(spec FilterSpec, meta GroupSelectMeta) (bool, error) {
	paths, isDir, err := s.groupMatchedPaths(spec, meta)
	if err != nil {
		return false, err
	}
	if len(paths) == 0 {
		return false, nil
	}
	s.BulkAddSelections(paths, func(path string) bool { return isDir[path] })
	return true, nil
}

// groupMatchedPaths returns the visible entries (paths and dir flags) matching spec (Invert is
// ignored). An empty spec matches nothing. Shared matching pipeline for SelectGroup,
// UnselectGroup, and CountGroupMatches.
func (s *State) groupMatchedPaths(spec FilterSpec, meta GroupSelectMeta) ([]string, map[string]bool, error) {
	match, err := spec.MatchFunc()
	if err != nil {
		return nil, nil, err
	}
	paths := make([]string, 0)
	isDir := make(map[string]bool)
	if spec.Empty() {
		return paths, isDir, nil
	}
	for i := 0; i < s.VisibleEntryCount(); i++ {
		entry, _, ok := s.VisibleEntry(i)
		if ok && match(entry, meta) {
			paths = append(paths, entry.Path)
			isDir[entry.Path] = entry.IsDir()
		}
	}
	return paths, isDir, nil
}

// CountGroupMatches reports how many visible entries matching spec have selection state
// equal to selected — i.e. how many entries SelectGroup (selected=false) or UnselectGroup
// (selected=true) would actually change — split into files and directories, for the
// group-select dialog's live result preview.
func (s *State) CountGroupMatches(spec FilterSpec, meta GroupSelectMeta, selected bool) (files, dirs int, err error) {
	paths, isDir, err := s.groupMatchedPaths(spec, meta)
	if err != nil {
		return 0, 0, err
	}
	for _, p := range paths {
		if s.SelectedPaths[p] != selected {
			continue
		}
		if isDir[p] {
			dirs++
		} else {
			files++
		}
	}
	return files, dirs, nil
}

// CountPatternMatches reports how many listed entries match spec, ignoring the active entry
// filter (the Filter dialog replaces it) and skipping nested tree rows spec does not reach, split into files and directories — a plain total count
// (unlike CountGroupMatches, which counts only matches whose selection state would flip). Used by
// the Filter dialog's live preview and apply message. meta: optional meta column data; when Cols
// is non-empty, values are also matched; OnlyMeta skips filename matching.
func (s *State) CountPatternMatches(spec FilterSpec, meta GroupSelectMeta) (files, dirs int, err error) {
	match, err := spec.MatchFunc()
	if err != nil {
		return 0, 0, err
	}
	unfiltered := *s
	unfiltered.ActiveEntryFilter, unfiltered.narrowed = nil, false
	topOnly := s.ListLayout == ListLayoutTree && (&EntryFilter{DirOnly: spec.DirOnly, TreeLeaves: spec.TreeLeaves}).topLevelOnly()
	for i := 0; i < unfiltered.VisibleEntryCount(); i++ {
		if topOnly && s.treeRows[i].Depth > 0 {
			continue
		}
		entry, _, ok := unfiltered.VisibleEntry(i)
		if !ok || !match(entry, meta) {
			continue
		}
		if entry.IsDir() {
			dirs++
		} else {
			files++
		}
	}
	return files, dirs, nil
}

// UnselectGroup unselects entries whose basename (or any meta column value) matches the pattern.
// meta: optional meta column data; when Cols is non-empty, values are also matched; OnlyMeta skips filename.
// The returned bool reports whether the pattern matched any entry (regardless of prior selection state).
func (s *State) UnselectGroup(spec FilterSpec, meta GroupSelectMeta) (bool, error) {
	paths, _, err := s.groupMatchedPaths(spec, meta)
	if err != nil {
		return false, err
	}
	if len(paths) == 0 {
		return false, nil
	}
	s.RemoveSelections(paths)
	return true, nil
}

// RefreshDiskUsageOrdering reapplies cached disk-total ordering when subtree sizes update while staying in one directory, keeping the highlighted row by path. It holds the current order while any directory's total is missing (the delete dialog drops and rescans the totals it reports on), since uncached rows sort last and the row under the cursor would jump to the tail and back.
func (s *State) RefreshDiskUsageOrdering(viewportRows int) {
	if len(s.Entries) == 0 || !s.Sort.DiskUsageIdleSizeSort || !s.IdleDiskTotalsSort || !s.ListingFullyDiskCached() {
		return
	}
	entry, ok := s.CurrentEntry()
	selectedPath := ""
	if ok {
		selectedPath = entry.Path
	}
	liveVR := s.effectiveFileListViewportRows(viewportRows)
	wasCentered := s.cursorAppearsCentered(liveVR)
	wasEdged := s.cursorAppearsEdged(liveVR)
	s.ApplySort()
	s.rebuildFilter()
	if selectedPath != "" {
		s.selectVisibleEntryByPath(selectedPath)
	}
	switch {
	case s.ScrollMode == ScrollModeCenter || wasCentered:
		s.applyHighlightScroll(viewportRows, true)
	case s.ScrollMode == ScrollModeEdge && wasEdged:
		s.EnsureCursorEdge(liveVR)
	default:
		s.applyHighlightScroll(viewportRows, false)
	}
}

// ApplySortFromDialog assigns panel SortState from the modal while preserving idle-disk-sort flags sensibly.
func (s *State) ApplySortFromDialog(sort SortState, viewportRows int) {
	prev := s.Sort
	s.Sort = sort
	if prev.Mode != sort.Mode || prev.Reverse != sort.Reverse || prev.DirectoriesFirst != sort.DirectoriesFirst {
		s.IdleDiskTotalsSort = false
	}
	if !sort.DiskUsageIdleSizeSort {
		s.IdleDiskTotalsSort = false
		s.DiskUsageIdleSortActivated = false
	} else {
		s.DiskUsageIdleSortActivated = true
		// Enabling (or keeping) the toggle over an already-analysed, fully cached listing
		// orders by disk totals now instead of waiting for the next directory load.
		s.activateDiskTotalsSortIfCached()
	}
	entry, ok := s.CurrentEntry()
	s.ApplySort()
	s.rebuildFilter()
	if ok {
		s.selectVisibleEntryByPath(entry.Path)
	}
	s.clampCursor()
	s.EnsureCursorInViewport(viewportRows)
}

// activateDiskTotalsSortIfCached latches disk-total primary ordering when the disk-usage sort
// toggle is on, a user-initiated analysis has run (DiskUsageIdleSortEligible) and the cache
// already covers the listing. Selection-size cache alone must not enable this.
func (s *State) activateDiskTotalsSortIfCached() {
	if s.Sort.DiskUsageIdleSizeSort && s.DiskUsageIdleSortEligible && len(s.Entries) > 0 && s.ListingFullyDiskCached() {
		s.DiskUsageIdleSortActivated = true
		s.IdleDiskTotalsSort = true
	}
}

// ListingFullyDiskCached reports whether every listed entry has a disk-usage sort key: a cached
// total in DiskSorter, or for non-directories their listed size (see diskSortSize). Directories
// the scan is known to skip (DiskExcluded) don't block it; they sort last. Otherwise one broken
// symlink, mount point, or file created after the scan would hold off the disk-usage sort forever.
// At least one entry must actually be cached, so a never-scanned files-only listing stays out.
func (s *State) ListingFullyDiskCached() bool {
	if s.DiskSorter == nil || len(s.Entries) == 0 {
		return false
	}
	anyCached := false
	for _, e := range s.Entries {
		key := e.Path
		if _, ok := s.DiskSorter(key); ok {
			anyCached = true
			continue
		}
		if e.Type != localfs.EntryDirectory {
			continue
		}
		if s.DiskExcluded != nil && s.DiskExcluded(key) {
			continue
		}
		return false
	}
	return anyCached
}

// SetSortMode changes the sort mode, applies it, and preserves the cursor by path.
func (s *State) SetSortMode(mode SortMode, reverse bool, dirsFirst bool, viewportRows int) {
	s.IdleDiskTotalsSort = false
	entry, ok := s.CurrentEntry()
	s.Sort.Mode = mode
	s.Sort.Reverse = reverse
	s.Sort.DirectoriesFirst = dirsFirst
	s.ApplySort()
	s.rebuildFilter()
	if ok {
		s.selectVisibleEntryByPath(entry.Path)
	}
	s.clampCursor()
	s.EnsureCursorInViewport(viewportRows)
}

// CycleSort cycles through sort modes (name → extension → size → mtime → name).
func (s *State) CycleSort(viewportRows int) {
	modes := IterateSortModes()
	next := 0
	for i, m := range modes {
		if m == s.Sort.Mode {
			next = (i + 1) % len(modes)
			break
		}
	}
	s.SetSortMode(modes[next], s.Sort.Reverse, s.Sort.DirectoriesFirst, viewportRows)
}

// ToggleSortReverse flips the reverse flag and re-sorts.
func (s *State) ToggleSortReverse(viewportRows int) {
	s.SetSortMode(s.Sort.Mode, !s.Sort.Reverse, s.Sort.DirectoriesFirst, viewportRows)
}

func (s *State) filterOptions() quickfilter.Options {
	if s.FilterOptions == nil {
		return quickfilter.Options{}
	}
	return s.FilterOptions()
}
