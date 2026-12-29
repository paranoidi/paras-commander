package panel

import (
	"github.com/paranoidi/paras-commander/internal/gitstatus"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/treeflat"
)

// TreeChildLoadRequest describes an async fetch of a directory's immediate children, dispatched
// by setTreeNodeExpanded the first time a tree-mode row is expanded.
type TreeChildLoadRequest struct {
	DirID string // node ID (absolute path) being expanded
	Loc   pathloc.Path
}

// TreeChildLoadScheduler starts an asynchronous child listing for req. The result is applied via
// ApplyTreeChildLoad on the main event thread. Return false to fall back to loading synchronously
// (nil scheduler convention — e.g. in tests — matching AsyncLoadScheduler).
type TreeChildLoadScheduler func(req TreeChildLoadRequest) bool

// ApplyTreeChildLoad applies the result of an async child fetch dispatched via
// ScheduleTreeChildLoad; call on the main thread. The expand intent (TreeExpanded[dirID]) was
// recorded at dispatch: a success attaches the children and leaves the folder expanded or
// collapsed as the user last set it, a failure clears the intent. Returns false if the result is
// stale (the node no longer exists — e.g. ApplyListing re-rooted TreeRoots on navigation — or is
// no longer marked Loading, e.g. a superseded duplicate callback, or because abandonTreeChildLoads
// cleared it on a whole-tree collapse/re-root/mode switch) and was silently dropped, or when the
// apply is part of an ExpandAllTreeShallow coalesce (other loads of its batch in treeExpandAwait) that
// should not rebuild/redraw yet. A same-directory reload does not drop a load in flight: it
// re-dispatches the folder (ApplyListing -> restoreTreeExpansions), so the result applied here
// comes from the re-dispatched fetch. Returns true when the visible tree was rebuilt and the UI
// should redraw.
func (s *State) ApplyTreeChildLoad(dirID string, entries []localfs.Entry, err error, viewportRows int) bool {
	node := findTreeNode(s.TreeRoots, dirID)
	if node == nil || !node.Value.Loading {
		return false
	}
	node.Value.Loading = false
	if err != nil {
		node.Value.LoadErr = err
		delete(s.TreeExpanded, dirID)
		s.TreeExpandGen++
		return s.finishTreeChildLoadApply(dirID, viewportRows)
	}
	node.Value.LoadErr = nil
	s.attachTreeChildren(node, entries)
	s.TreeExpandGen++
	// Cascades any remembered-but-not-yet-restored expansion nested under the directory that just
	// finished loading (e.g. a recalled snapshot with several levels deep on an SFTP panel, where
	// each level's children only become available after its own async load). Scoped to just
	// node.Children rather than the whole tree (s.restoreTreeExpansions(), used instead on the
	// once-per-navigation re-root path in ApplyListing): this call runs once per single directory
	// completion, potentially thousands of times over one ExpandAllTreeFully cascade level, so
	// walking the *entire* already-loaded tree on every single completion turned an O(tree size)
	// cascade into O(tree size) squared and stalled the UI for seconds on a large tree. Nothing
	// outside node.Children needs revisiting here — any remembered expansion elsewhere was already
	// cascaded when its own parent loaded.
	//
	// ponytail: depth restarts at 0 for this scoped walk rather than threading node's real absolute
	// depth through from findTreeNode — maxTreeExpandDepth is a runaway/symlink-cycle safety net,
	// not a user-facing limit, so undercounting it here by node's own depth is an acceptable
	// simplification. Thread real depth through if a deeply-nested SFTP snapshot ever needs the
	// exact global cap enforced mid-cascade.
	if s.TreeExpanded[dirID] { // collapsed during the load: keep the children, start no nested loads
		s.restoreTreeExpansionsIn(node.Children, 0)
	}
	return s.finishTreeChildLoadApply(dirID, viewportRows)
}

// attachTreeChildren installs entries as node's children: sorts them, indexes them in treeByPath
// (so selection size/bytes resolve tree rows from memory), counts newly-indexed selected files
// into the selection bytes, and schedules their git status. Shared by the async apply, the
// synchronous fallback and prefetched child listings.
func (s *State) attachTreeChildren(node *treeflat.Node[TreeEntry], entries []localfs.Entry) {
	s.TreeChildrenGen++
	// useDiskPrimary is forced false here (unlike ApplySort's s.primarySortUsesDiskTotals()):
	// disk-usage idle-primary sort stays off for tree children regardless of the panel's
	// current flat-mode sort state — an original Phase 1 design decision, not new scope.
	SortEntries(entries, s.Sort, s.DiskSorter, false, s.MetaValue)
	node.Children = treeRootsFromEntries(entries)
	if s.treeByPath == nil {
		s.treeByPath = make(map[string]localfs.Entry, len(entries))
	}
	for _, e := range entries {
		if _, seen := s.treeByPath[e.Path]; seen {
			continue
		}
		s.treeByPath[e.Path] = e
		if s.SelectedPaths[e.Path] && e.Type != localfs.EntryDirectory {
			s.selectionListedBytes += e.Size
		}
	}
	s.scheduleTreeChildGitStatus(node.ID, entries)
	if prior, ok := s.treePriorChildren[node.ID]; ok {
		delete(s.treePriorChildren, node.ID)
		if dirLoc, err := pathloc.Parse(node.ID); err == nil {
			s.AddNewFileMarks(dirLoc, newlyAppearedNames(prior, entries))
		}
	}
}

// snapshotTreeChildren records, for every loaded node under nodes, its children's entries by node ID.
func snapshotTreeChildren(nodes []treeflat.Node[TreeEntry], out map[string][]localfs.Entry) {
	for _, n := range nodes {
		if n.Children == nil {
			continue
		}
		es := make([]localfs.Entry, len(n.Children))
		for i, c := range n.Children {
			es[i] = c.Value.Entry
		}
		out[n.ID] = es
		snapshotTreeChildren(n.Children, out)
	}
}

// LoadedTreeChildren returns every loaded tree node's children by node ID, or nil outside tree layout.
func (s *State) LoadedTreeChildren() map[string][]localfs.Entry {
	if s.ListLayout != ListLayoutTree {
		return nil
	}
	out := make(map[string][]localfs.Entry)
	snapshotTreeChildren(s.TreeRoots, out)
	return out
}

// finishTreeChildLoadApply coalesces ExpandAllTreeShallow async applies: while other
// loads of the batch (treeExpandAwait) are in flight, node state is already updated but treeRows/cursor/redraw wait for the last
// in-flight load. Single-row expands rebuild immediately, also beside a
// batch, and do not count toward it. Cursor reattaches to
// treeCursorID when set (expand-all anchor, or the row ExpandTreeCursorRow/ToggleTreeExpand
// targeted); otherwise falls back to dirID. When treeExpandAllAuto is armed (an ExpandAllTreeFully
// cascade in progress), the last load of each level re-invokes driveExpandAllTreeAuto to dispatch
// the next level instead of rebuilding/redrawing immediately.
func (s *State) finishTreeChildLoadApply(dirID string, viewportRows int) bool {
	awaited := s.treeExpandAwait[dirID]
	delete(s.treeExpandAwait, dirID)
	if awaited && len(s.treeExpandAwait) > 0 {
		return false
	}
	if s.treeExpandAllAuto && len(s.treeExpandAwait) == 0 {
		// Rebuild treeRows now, before deciding whether to dispatch another level: the level that
		// just fully landed has real children in TreeRoots already (ApplyTreeChildLoad sets them
		// per-node as each fetch arrives), but treeRows is a flatten cache that's otherwise only
		// refreshed lazily — without this, driveExpandAllTreeAuto's MaxExpandAllTotalRows check
		// reads a stale, undercounted len(s.treeRows) and never stops the cascade in time.
		s.rebuildTreeRows()
		_ = s.driveExpandAllTreeAuto(viewportRows)
		if len(s.treeExpandAwait) > 0 {
			// The next cascade level was just dispatched and is itself async: ExpandAllTreeShallow
			// already rebuilt treeRows again with the new level's Loading icons, so report a state
			// change to trigger a render instead of swallowing it. That rebuild can insert new rows
			// above/below the cursor's numeric position (other branches expanding), so reattach by
			// treeCursorID here too — otherwise the cursor visibly sits on whatever row shifted into
			// its old slot for the brief window until the next progress repaint or level settle
			// corrects it.
			s.reattachTreeCursorByID(s.treeCursorID, viewportRows)
			return true
		}
	}
	if s.treeCursorID == "" {
		s.treeCursorID = dirID
	}
	s.rebuildTreeRows()
	s.reattachTreeCursorByID(s.treeCursorID, viewportRows)
	return true
}

// scheduleTreeChildGitStatus lazily fetches git status for a tree-mode directory's newly-loaded
// children (mirrors prepareGitColumn's guards exactly: skip remote, skip when the git column
// isn't active, skip when no scheduler is wired). GitByPath is a global path-keyed cache, so
// rendering already looks up tree-child rows correctly once populated — this is the only piece
// that was missing. A freshly-loaded tree directory is necessarily under the same work tree as
// the cwd listing that put the panel in an active-git-column state, so this reuses the work-tree
// root prepareGitColumn already resolved (s.gitWorkRoot) instead of recomputing it per directory.
func (s *State) scheduleTreeChildGitStatus(dirID string, entries []localfs.Entry) {
	if !s.Path.IsLocal() || !s.GitColumnActive || s.ScheduleGitStatus == nil || len(entries) == 0 {
		return
	}
	paths := make([]gitstatus.ListingPaths, len(entries))
	for i, e := range entries {
		paths[i] = gitstatus.ListingPaths{
			AbsPath: pathloc.Clean(e.Path),
			IsDir:   e.Type == localfs.EntryDirectory,
		}
	}
	if s.ScheduleGitStatus(GitStatusRequest{
		WorkRoot:     s.gitWorkRoot,
		ListDir:      dirID,
		Paths:        paths,
		SessionEpoch: s.ListingEpoch,
	}) {
		s.gitStatusChildPending++
	}
}
