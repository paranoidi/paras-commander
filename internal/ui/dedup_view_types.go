package ui

import (
	"cmp"
	"fmt"
	"github.com/paranoidi/paras-commander/internal/quickfilter"
	"github.com/paranoidi/paras-commander/internal/selstrip"
	"iter"
	"path"
	"slices"
	"strings"

	comparepkg "github.com/paranoidi/paras-commander/internal/compare"
	"github.com/paranoidi/paras-commander/internal/treeflat"
)

// DedupRowKind distinguishes markable file rows from directory nodes (dirs mode).
type DedupRowKind int

const (
	DedupRowFile DedupRowKind = iota
	DedupRowDir
)

// DedupRowData is the payload of one visible dedup tree row. In groups mode the
// group's first file doubles as the expandable group header row.
type DedupRowData struct {
	Kind        DedupRowKind
	File        comparepkg.DedupFile // file rows only
	AbsKey      string               // file rows: mark-map key
	DirRel      string               // dir rows: slash-separated rel path under scan root
	GroupIdx    int                  // file rows: index into snapshot Groups; -1 for dirs
	Size        int64                // file rows: group content size (mark accounting)
	Copies      int
	Potential   bool                    // file rows: the group is a potential duplicate set
	Renamed     bool                    // file rows: the group's copies do not all share one base name
	DirDup      comparepkg.DedupDirKind // dir rows: whole directory duplicates another (exact or content-only)
	DirHidden   bool                    // dir rows: DirDup member holds entries the scan skipped
	DupCount    int                     // dir rows: duplicate files in the subtree
	WastedBytes int64                   // dir rows: reclaimable bytes in the subtree (keep-one-survivor rule)
	ShowSize    bool                    // paint the "size ×N" column on this row
	Display     string                  // row text (rel path in groups mode, base name in dirs mode)
}

// DedupRow is one visible row of the dedup results tree.
type DedupRow = treeflat.Row[*DedupRowData]

// DedupPane is one tree pane's cursor/scroll/collapse state (main results pane
// and the copies pane each own one).
type DedupPane struct {
	Selected   int
	ListScroll int
	Collapsed  map[string]bool    // collapsed node IDs (absent = expanded)
	Filter     quickfilter.Filter // type-to-jump quick filter over this pane's rows
}

// DedupCollapsedSet builds a collapse map with every listed node ID collapsed.
func DedupCollapsedSet(ids []string) map[string]bool {
	if len(ids) == 0 {
		return nil
	}
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out
}

// SetCollapsed marks/unmarks a node ID as collapsed, allocating the map lazily.
func (p *DedupPane) SetCollapsed(id string, collapsed bool) {
	if collapsed {
		if p.Collapsed == nil {
			p.Collapsed = map[string]bool{}
		}
		p.Collapsed[id] = true
		return
	}
	delete(p.Collapsed, id)
}

// DedupCollapseNewIDs marks expandable IDs that appear only in newIDs as
// collapsed, preserving collapse/expand state for IDs that existed in prevIDs.
func DedupCollapseNewIDs(pane *DedupPane, prevIDs, newIDs []string) {
	prev := make(map[string]struct{}, len(prevIDs))
	for _, id := range prevIDs {
		prev[id] = struct{}{}
	}
	for _, id := range newIDs {
		if _, ok := prev[id]; ok {
			continue
		}
		pane.SetCollapsed(id, true)
	}
}

// DedupViewState tracks the two tree panes (main results + copies of the
// selected file), focus, marks, and display toggles for the find-duplicates
// screen.
type DedupViewState struct {
	Main                  DedupPane
	SourceRow             int  // main-pane row index the Copies pane and group hints reflect; frozen while a held nav key defers the copies rebuild
	SourceStale           bool // cursor moved off SourceRow during a held nav key; group hints are hidden until the rebuild
	Copies                DedupPane
	FocusCopies           bool            // Tab focus: false = main pane, true = copies pane
	FocusPanel            bool            // Tab focus is in the browse panel (FocusCopies keeps the source pane)
	FocusSelected         bool            // Tab focus is in the Selected strip listing the marked files
	Strip                 selstrip.State  // Selected strip cursor, scroll and quick filter
	Marked                map[string]bool // absolute paths marked for deletion
	MarkedCount           int
	HasPotential          bool   // a shown group is a potential duplicate set: dedup.hash-potential has work (menus dim it otherwise)
	RangeAnchor           string // focused pane's file AbsKey marked as the pending range-select start ("" when none); cleared on pane switch
	MarkedReclaimBytes    int64
	Kept                  map[string]bool                    // absolute paths designated as survivors
	SortByWasted          bool                               // groups mode: false = order by path; true = most space wasted first
	IgnoreEmpty           bool                               // hide zero-byte duplicate groups (default true, set on Open)
	IgnoredEmptyCount     int                                // files hidden by IgnoreEmpty, for the title
	GroupFilter           func(g comparepkg.DedupGroup) bool // set by the Filter dialog; nil = every group
	NameFilterLabel       string                             // border label of GroupFilter
	TreeDirs              bool                               // true = directory hierarchy tree (default); false = duplicate groups tree
	DirsCollapsePending   bool                               // dirs mode: collapse all folders on first DedupDone list build
	GroupsCollapsePending bool                               // groups mode: collapse all group headers on first DedupDone list build
	RecheckDone           int                                // kept results being re-stat'ed on return: files checked so far
	RecheckTotal          int                                // files to re-check; 0 = no check running
	OutsideOf             string                             // host dir whose copies elsewhere in the index the view lists; "" = plain scan
	GroupFilterRev        int                                // bumped on every GroupFilter assignment (a func cannot be compared); a DedupCache key
	MarksRev              int                                // bumped on every change to Marked or Kept; a DedupCache key
	Cache                 *DedupCache                        // shared by value copies; nil = compute directly
}

// RecheckPercent is the re-check progress for the title, or -1 when no check runs.
func (v DedupViewState) RecheckPercent() int {
	if v.RecheckTotal <= 0 {
		return -1
	}
	return v.RecheckDone * 100 / v.RecheckTotal
}

func dedupGroupID(g comparepkg.DedupGroup) string { return fmt.Sprintf("g:%x", g.Hash) }

// groupVisible is the single visibility rule: ignore-empty and the dialog's group filter.
func (v DedupViewState) groupVisible(g comparepkg.DedupGroup) bool {
	if v.IgnoreEmpty && g.Size == 0 {
		return false
	}
	return v.GroupFilter == nil || v.GroupFilter(g)
}

// DedupHasPotential reports whether a group the view shows is a potential duplicate set.
func DedupHasPotential(snap comparepkg.DedupSnapshot, view DedupViewState) bool {
	for _, g := range snap.Groups {
		if g.Potential && view.groupVisible(g) {
			return true
		}
	}
	return false
}

// DedupActiveGroups returns the snapshot groups the view shows (ignore-empty and group
// filter applied).
func DedupActiveGroups(snap comparepkg.DedupSnapshot, view DedupViewState) []comparepkg.DedupGroup {
	out := make([]comparepkg.DedupGroup, 0, len(snap.Groups))
	for _, g := range snap.Groups {
		if view.groupVisible(g) {
			out = append(out, g)
		}
	}
	return out
}

// DedupRowsFromSnapshot builds the visible tree rows from a done-phase snapshot,
// honoring the view's tree mode, sort order, ignore-empty filter, and collapse
// state. Returns nil when the results list is not shown (walking, hashing, etc.).
// ignoredEmpty is the number of files dropped by the ignore-empty filter.
func DedupRowsFromSnapshot(snap comparepkg.DedupSnapshot, view DedupViewState) (rows []DedupRow, ignoredEmpty int) {
	if snap.Phase != comparepkg.DedupDone {
		return nil, 0
	}
	t := dedupTreeFor(snap, view)
	return treeflat.Flatten(t.roots, dedupExpandedFn(view.Main.Collapsed)), t.ignoredEmpty
}

func dedupExpandedFn(collapsed map[string]bool) func(string) bool {
	return func(id string) bool { return !collapsed[id] }
}

// DedupCopyRows builds the copies-pane rows for the main pane's selected row:
// the directory tree of where the selected file's other copies live, or, for a
// fully duplicate directory, its twin directories with their contents. Returns
// nil for any other directory row.
func DedupCopyRows(snap comparepkg.DedupSnapshot, sel DedupRow, collapsed map[string]bool, cache *DedupCache) []DedupRow {
	roots := dedupCopyRoots(snap, sel, cache)
	if roots == nil {
		return nil
	}
	return treeflat.Flatten(roots, dedupExpandedFn(collapsed))
}

// DedupCopyExpandableIDs lists collapsible node IDs of the copies pane (collapse-all).
func DedupCopyExpandableIDs(snap comparepkg.DedupSnapshot, sel DedupRow, cache *DedupCache) []string {
	return treeflat.ExpandableIDs(dedupCopyRoots(snap, sel, cache))
}

func dedupCopyRoots(snap comparepkg.DedupSnapshot, sel DedupRow, cache *DedupCache) []treeflat.Node[*DedupRowData] {
	d := sel.Value
	idx := dedupIndexFor(snap, cache)
	if d.Kind == DedupRowDir {
		twins := DedupTwinDirs(snap, d.DirRel, cache)
		if len(twins) == 0 {
			return nil
		}
		return dedupDirRoots(snap, idx.marks, idx.filesUnder(snap, twins))
	}
	if d.GroupIdx < 0 || d.GroupIdx >= len(snap.Groups) {
		return nil
	}
	return dedupDirRoots(snap, idx.marks, func(yield func(int, comparepkg.DedupFile) bool) {
		for _, f := range snap.Groups[d.GroupIdx].Files {
			if f.Abs.String() != d.AbsKey && !yield(d.GroupIdx, f) {
				return
			}
		}
	})
}

// DedupTwinDirs returns the other members of dirRel's duplicate-directory group
// (an exact group wins over a content group), or nil when dirRel is not a
// fully duplicate directory. cache may be nil.
func DedupTwinDirs(snap comparepkg.DedupSnapshot, dirRel string, cache *DedupCache) []string {
	m, ok := dedupIndexFor(snap, cache).marks[dirRel]
	if !ok {
		return nil
	}
	rels := snap.DirGroups[m.group].Rels
	out := make([]string, 0, len(rels)-1)
	for _, r := range rels {
		if r != dirRel {
			out = append(out, r)
		}
	}
	return out
}

// DedupExpandableIDs returns every collapsible node ID for the view's current
// tree mode, ignoring current collapse state (collapse-all). The slice is shared
// with the cache: callers must not modify it.
func DedupExpandableIDs(snap comparepkg.DedupSnapshot, view DedupViewState) []string {
	if snap.Phase != comparepkg.DedupDone {
		return nil
	}
	return dedupTreeFor(snap, view).expandableIDs()
}

// DedupExpandableDepths is the row depth of each DedupExpandableIDs entry (parallel
// slice). Shared with the cache: callers must not modify it.
func DedupExpandableDepths(snap comparepkg.DedupSnapshot, view DedupViewState) []int {
	if snap.Phase != comparepkg.DedupDone {
		return nil
	}
	t := dedupTreeFor(snap, view)
	t.walkOnce()
	return t.idDepths
}

// DedupDepthCounts is the number of tree nodes at each depth (index = depth),
// expanded or not. Shared with the cache: callers must not modify it.
func DedupDepthCounts(snap comparepkg.DedupSnapshot, view DedupViewState) []int {
	if snap.Phase != comparepkg.DedupDone {
		return nil
	}
	t := dedupTreeFor(snap, view)
	t.walkOnce()
	return t.depthCounts
}

// dedupGroupRenamed reports whether the group's copies do not all share one
// base name.
func dedupGroupRenamed(g comparepkg.DedupGroup) bool {
	if len(g.Files) == 0 {
		return false
	}
	base := path.Base(g.Files[0].Rel)
	for _, f := range g.Files[1:] {
		if path.Base(f.Rel) != base {
			return true
		}
	}
	return false
}

// dedupGroupRoots builds one root node per duplicate group; the group's first
// file is the header row and the remaining copies are its children.
func dedupGroupRoots(snap comparepkg.DedupSnapshot, idxs []int, sortByWasted bool) []treeflat.Node[*DedupRowData] {
	idxs = slices.Clone(idxs)
	if sortByWasted {
		slices.SortFunc(idxs, func(a, b int) int {
			return comparepkg.DedupGroupBySize(snap.Groups[a], snap.Groups[b])
		})
	} else {
		slices.SortFunc(idxs, func(a, b int) int {
			return cmp.Compare(snap.Groups[a].Files[0].Rel, snap.Groups[b].Files[0].Rel)
		})
	}
	roots := make([]treeflat.Node[*DedupRowData], 0, len(idxs))
	for _, gi := range idxs {
		g := snap.Groups[gi]
		renamed := dedupGroupRenamed(g)
		root := treeflat.Node[*DedupRowData]{
			ID: dedupGroupID(g),
			Value: &DedupRowData{
				Kind:      DedupRowFile,
				File:      g.Files[0],
				AbsKey:    g.Files[0].Abs.String(),
				GroupIdx:  gi,
				Size:      g.Size,
				Copies:    len(g.Files),
				Potential: g.Potential,
				Renamed:   renamed,
				ShowSize:  true,
				Display:   g.Files[0].Rel,
			},
		}
		for _, f := range g.Files[1:] {
			root.Children = append(root.Children, treeflat.Node[*DedupRowData]{
				ID: f.Abs.String(),
				Value: &DedupRowData{
					Kind:      DedupRowFile,
					File:      f,
					AbsKey:    f.Abs.String(),
					GroupIdx:  gi,
					Size:      g.Size,
					Copies:    len(g.Files),
					Potential: g.Potential,
					Renamed:   renamed,
					Display:   f.Rel,
				},
			})
		}
		roots = append(roots, root)
	}
	return roots
}

// dedupDirBuild is the intermediate mutable trie used to assemble the dirs-mode tree.
type dedupDirBuild struct {
	sub   map[string]*dedupDirBuild
	files []treeflat.Node[*DedupRowData]
}

// dedupDirRoots builds the directory-hierarchy tree from the files each yields
// (with their group index): only directories containing those files appear;
// leaves are the files themselves. marks is dedupIndex.marks.
func dedupDirRoots(snap comparepkg.DedupSnapshot, marks map[string]dedupDirMark, files iter.Seq2[int, comparepkg.DedupFile]) []treeflat.Node[*DedupRowData] {
	root := &dedupDirBuild{}
	renamedByGroup := map[int]bool{}
	for gi, f := range files {
		g := snap.Groups[gi]
		renamed, seen := renamedByGroup[gi]
		if !seen {
			renamed = dedupGroupRenamed(g)
			renamedByGroup[gi] = renamed
		}
		parts := strings.Split(f.Rel, "/")
		cur := root
		for _, part := range parts[:len(parts)-1] {
			if cur.sub == nil {
				cur.sub = map[string]*dedupDirBuild{}
			}
			next := cur.sub[part]
			if next == nil {
				next = &dedupDirBuild{}
				cur.sub[part] = next
			}
			cur = next
		}
		cur.files = append(cur.files, treeflat.Node[*DedupRowData]{
			ID: f.Abs.String(),
			Value: &DedupRowData{
				Kind:      DedupRowFile,
				File:      f,
				AbsKey:    f.Abs.String(),
				GroupIdx:  gi,
				Size:      g.Size,
				Copies:    len(g.Files),
				Potential: g.Potential,
				Renamed:   renamed,
				ShowSize:  true,
				Display:   parts[len(parts)-1],
			},
		})
	}
	nodes, _ := dedupDirNodes(root, "", snap, marks)
	return nodes
}

// dedupDirMark is a member directory's duplicate-directory marker; group is its
// index in snap.DirGroups.
type dedupDirMark struct {
	kind   comparepkg.DedupDirKind
	hidden bool
	group  int
}

// dedupDirNodes converts a build trie level to sorted tree nodes: directories
// first (by name), then files (by name). It also aggregates per-group copy
// counts bottom-up so every directory row carries its details column values:
// DupCount (duplicate files in the subtree) and WastedBytes (reclaimable bytes
// under the keep-one-survivor rule — all k copies count when the group also
// lives outside the subtree, k-1 when it lives entirely inside).
func dedupDirNodes(b *dedupDirBuild, rel string, snap comparepkg.DedupSnapshot, marks map[string]dedupDirMark) ([]treeflat.Node[*DedupRowData], map[int]int) {
	names := make([]string, 0, len(b.sub))
	for name := range b.sub {
		names = append(names, name)
	}
	slices.Sort(names)
	// ponytail: per-level map merge is O(files×depth); fine for dedup result sizes.
	counts := map[int]int{}
	for _, f := range b.files {
		counts[f.Value.GroupIdx]++
	}
	out := make([]treeflat.Node[*DedupRowData], 0, len(names)+len(b.files))
	for _, name := range names {
		childRel := name
		if rel != "" {
			childRel = rel + "/" + name
		}
		children, childCounts := dedupDirNodes(b.sub[name], childRel, snap, marks)
		dupCount := 0
		var wasted int64
		for gi, k := range childCounts {
			counts[gi] += k
			dupCount += k
			g := snap.Groups[gi]
			if k == len(g.Files) {
				k--
			}
			wasted += int64(k) * g.Size
		}
		out = append(out, dedupCompactDir(treeflat.Node[*DedupRowData]{
			ID: "d:" + childRel,
			Value: &DedupRowData{
				Kind:        DedupRowDir,
				DirRel:      childRel,
				GroupIdx:    -1,
				DupCount:    dupCount,
				WastedBytes: wasted,
				DirDup:      marks[childRel].kind,
				DirHidden:   marks[childRel].hidden,
				// No trailing slash: FitPathForWidth would strip it anyway, and the
				// expander icon already marks the row as a directory.
				Display: name,
			},
			Children: children,
		}))
	}
	files := slices.Clone(b.files)
	slices.SortFunc(files, func(a, b treeflat.Node[*DedupRowData]) int {
		return cmp.Compare(a.Value.Display, b.Value.Display)
	})
	return append(out, files...), counts
}

// dedupCompactDir folds a directory holding only one directory into that child,
// so the row reads "a/b" and stands for b. A directory with a duplicate-directory
// mark stays its own row: the mark and its twins belong to that exact path.
func dedupCompactDir(n treeflat.Node[*DedupRowData]) treeflat.Node[*DedupRowData] {
	if n.Value.DirDup != comparepkg.DirNone || len(n.Children) != 1 ||
		n.Children[0].Value.Kind != DedupRowDir {
		return n
	}
	child := n.Children[0]
	child.Value.Display = n.Value.Display + "/" + child.Value.Display
	return child
}

// DedupRowIndexByID returns the row index with the given node ID, or -1.
func DedupRowIndexByID(rows []DedupRow, id string) int {
	if id == "" {
		return -1
	}
	for i, r := range rows {
		if r.ID == id {
			return i
		}
	}
	return -1
}

// dedupFileRelUnderDirRel reports whether fileRel is dirRel itself or lies
// under it (directly or in a nested subdirectory). The empty dirRel (the scan
// root) contains everything.
func dedupFileRelUnderDirRel(fileRel, dirRel string) bool {
	if dirRel == "" || fileRel == dirRel {
		return true
	}
	return len(fileRel) > len(dirRel) && fileRel[len(dirRel)] == '/' && strings.HasPrefix(fileRel, dirRel)
}

// DedupCopyPaneFiles returns every copy-pane file for mainSel's duplicate group,
// excluding the main-selected file itself. Snapshot-backed so collapsed subtree
// files are included.
func DedupCopyPaneFiles(snap comparepkg.DedupSnapshot, mainSel DedupRow) []comparepkg.DedupFile {
	return DedupCopyFilesUnderDir(snap, mainSel, "")
}

// DedupCopyFilesUnderDir returns copy-pane files under dirRel for the duplicate
// group of mainSel, excluding the main-selected file itself. Uses snapshot data
// so collapsed subtree files are included.
func DedupCopyFilesUnderDir(snap comparepkg.DedupSnapshot, mainSel DedupRow, dirRel string) []comparepkg.DedupFile {
	d := mainSel.Value
	if d.Kind != DedupRowFile || d.GroupIdx < 0 || d.GroupIdx >= len(snap.Groups) {
		return nil
	}
	excludeAbs := d.AbsKey
	g := snap.Groups[d.GroupIdx]
	out := make([]comparepkg.DedupFile, 0, len(g.Files))
	for _, f := range g.Files {
		if f.Abs.String() == excludeAbs {
			continue
		}
		if dedupFileRelUnderDirRel(f.Rel, dirRel) {
			out = append(out, f)
		}
	}
	return out
}

// DedupSubtreeEndIndex returns the first row index after the subtree rooted at
// from, or len(rows) when from is the last row.
func DedupSubtreeEndIndex(rows []DedupRow, from int) int {
	if from < 0 || from >= len(rows) {
		return len(rows)
	}
	depth := rows[from].Depth
	for i := from + 1; i < len(rows); i++ {
		if rows[i].Depth <= depth {
			return i
		}
	}
	return len(rows)
}

// DedupNextDirRowIndex skips the subtree at from and returns the next directory
// row index, or the subtree end when no directory row remains.
func DedupNextDirRowIndex(rows []DedupRow, from int) int {
	end := DedupSubtreeEndIndex(rows, from)
	for i := end; i < len(rows); i++ {
		if rows[i].Value.Kind == DedupRowDir {
			return i
		}
	}
	return end
}

// MoveBy moves the cursor by delta rows of total, clamped.
func (p *DedupPane) MoveBy(delta, total int) {
	if total > 0 {
		p.Selected = min(max(p.Selected+delta, 0), total-1)
	}
}

// SelectEdge moves the cursor to the first row, or the last of total.
func (p *DedupPane) SelectEdge(last bool, total int) {
	p.Selected = 0
	if last {
		p.Selected = max(total-1, 0)
	}
}

// ApplyFilter sets the quick filter's query over names and jumps the cursor to its match.
func (p *DedupPane) ApplyFilter(query string, names []string, opts quickfilter.Options) {
	if cur, ok := p.Filter.Apply(query, names, opts); ok {
		p.Selected = cur
	}
}

// AppendFilterRune types r into the quick filter over names.
func (p *DedupPane) AppendFilterRune(r rune, names []string, opts quickfilter.Options) {
	p.ApplyFilter(p.Filter.InsertRune(r), names, opts)
}

// BackspaceFilter deletes the rune before the quick filter's caret.
func (p *DedupPane) BackspaceFilter(names []string, opts quickfilter.Options) {
	if next, changed := p.Filter.Backspace(); changed {
		p.ApplyFilter(next, names, opts)
	}
}

// CycleFilterMatch steps the cursor through the filter's matches, or moves plainly over total rows
// when nothing matches.
func (p *DedupPane) CycleFilterMatch(delta, total int, opts quickfilter.Options) {
	if cur, ok := p.Filter.Cycle(p.Selected, delta, opts); ok {
		p.Selected = cur
		return
	}
	p.MoveBy(delta, total)
}

// EnsureSelectionVisible clamps the pane's selected row and scroll offset.
func (p *DedupPane) EnsureSelectionVisible(total int, visibleRows int) {
	ensureSelectionVisible(&p.Selected, &p.ListScroll, total, visibleRows)
}

// DedupGroupFullyMarked reports whether every file in the group is marked for deletion.
func DedupGroupFullyMarked(g comparepkg.DedupGroup, marked map[string]bool) bool {
	for _, f := range g.Files {
		if !marked[f.Abs.String()] {
			return false
		}
	}
	return len(g.Files) > 0
}

// DedupCopyDirFullyMarked reports whether every copy-pane file under dirRel for
// mainSel's duplicate group is marked for deletion.
func DedupCopyDirFullyMarked(snap comparepkg.DedupSnapshot, mainSel DedupRow, dirRel string, marked map[string]bool) bool {
	files := DedupCopyFilesUnderDir(snap, mainSel, dirRel)
	if len(files) == 0 {
		return false
	}
	for _, f := range files {
		if !marked[f.Abs.String()] {
			return false
		}
	}
	return true
}

type dedupDirMarkStat struct {
	total, marked int
}

func dedupAccumulateDirMarkStats(stats map[string]*dedupDirMarkStat, f comparepkg.DedupFile, marked map[string]bool) {
	isMarked := marked[f.Abs.String()]
	rel := f.Rel
	for {
		i := strings.LastIndexByte(rel, '/')
		if i < 0 {
			break
		}
		rel = rel[:i]
		s := stats[rel]
		if s == nil {
			s = &dedupDirMarkStat{}
			stats[rel] = s
		}
		s.total++
		if isMarked {
			s.marked++
		}
	}
}

func dedupFullyMarkedDirSetFromStats(stats map[string]*dedupDirMarkStat) map[string]bool {
	out := map[string]bool{}
	for dirRel, s := range stats {
		if s.total > 0 && s.marked == s.total {
			out[dirRel] = true
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func dedupFullyMarkedDirSetForFiles(files []comparepkg.DedupFile, marked map[string]bool) map[string]bool {
	if len(marked) == 0 || len(files) == 0 {
		return nil
	}
	stats := map[string]*dedupDirMarkStat{}
	for _, f := range files {
		dedupAccumulateDirMarkStats(stats, f, marked)
	}
	return dedupFullyMarkedDirSetFromStats(stats)
}

// dedupCopyPaneFullyMarkedDirSet returns DirRel keys of copies-pane directory
// rows whose entire descendant copy-file subtree is marked for deletion.
func dedupCopyPaneFullyMarkedDirSet(snap comparepkg.DedupSnapshot, view DedupViewState, mainSel DedupRow) map[string]bool {
	marked := view.Marked
	if len(marked) == 0 {
		return nil
	}
	if mainSel.Value.Kind == DedupRowDir {
		var files []comparepkg.DedupFile
		for _, t := range DedupTwinDirs(snap, mainSel.Value.DirRel, view.Cache) {
			for _, fs := range DedupSnapshotFilesUnderDir(snap, view, t) {
				files = append(files, fs...)
			}
		}
		return dedupFullyMarkedDirSetForFiles(files, marked)
	}
	return dedupFullyMarkedDirSetForFiles(DedupCopyPaneFiles(snap, mainSel), marked)
}

// DedupGroupFilesUnderDir returns files in g whose Rel path is under dirRel (nil when none).
func DedupGroupFilesUnderDir(g comparepkg.DedupGroup, dirRel string) []comparepkg.DedupFile {
	var out []comparepkg.DedupFile
	for _, f := range g.Files {
		if dedupFileRelUnderDirRel(f.Rel, dirRel) {
			if out == nil {
				out = make([]comparepkg.DedupFile, 0, len(g.Files))
			}
			out = append(out, f)
		}
	}
	return out
}

// DedupSnapshotFilesUnderDir returns, for each visible group index (groupVisible:
// ignore-empty and group filter), the files in that group whose Rel path is under
// dirRel, in the group's file order. Used for main-pane folder keep/mark, so hidden
// groups are never touched. It reads the contiguous range of the snapshot's Rel-sorted
// file index (cached on view.Cache) instead of scanning every group.
func DedupSnapshotFilesUnderDir(snap comparepkg.DedupSnapshot, view DedupViewState, dirRel string) map[int][]comparepkg.DedupFile {
	out := map[int][]comparepkg.DedupFile{}
	x := dedupIndexFor(snap, view.Cache)
	x.sortFiles(snap)
	seen := map[int]bool{}
	add := func(from int, in func(rel string) bool) {
		for i := from; i < len(x.files) && in(x.files[i].rel); i++ {
			// the group's own scan keeps its file order
			if gi := x.files[i].gi; !seen[gi] {
				seen[gi] = true
				if view.groupVisible(snap.Groups[gi]) {
					out[gi] = DedupGroupFilesUnderDir(snap.Groups[gi], dirRel)
				}
			}
		}
	}
	if dirRel == "" {
		add(0, func(string) bool { return true })
	} else {
		add(x.lowerBound(dirRel), func(rel string) bool { return rel == dirRel })
		prefix := dirRel + "/"
		add(x.lowerBound(prefix), func(rel string) bool { return strings.HasPrefix(rel, prefix) })
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// dedupGroupDirSet returns ancestor dir rel paths (like DedupRowData.DirRel)
// whose subtree contains a file from g, for the collapsed-folder cursor-hint.
// dedupTwinDirSets returns the cursor folder's twin dirs and their strict ancestors
// (the collapsed-folder hint path), or nils when dirRel has no twins.
func dedupTwinDirSets(snap comparepkg.DedupSnapshot, dirRel string, cache *DedupCache) (twins, ancestors map[string]bool) {
	rels := DedupTwinDirs(snap, dirRel, cache)
	if len(rels) == 0 {
		return nil, nil
	}
	twins, ancestors = map[string]bool{}, map[string]bool{}
	for _, rel := range rels {
		twins[rel] = true
		for rel = comparepkg.RelDir(rel); rel != ""; rel = comparepkg.RelDir(rel) {
			ancestors[rel] = true
		}
	}
	return twins, ancestors
}

// settledSource is the source row of list while it is settled: false while a held nav key has
// moved the cursor off it (SourceStale), when every cursor-derived decoration is deferred.
func (s DedupViewState) settledSource(list []DedupRow) (DedupRow, bool) {
	if s.SourceStale {
		return dedupRowAt(nil, -1)
	}
	return dedupRowAt(list, s.SourceRow)
}

// DedupCursorHintDirs returns the dirs (DirRel) holding the cursor row's related
// copies (hint: every ancestor, i.e. the folders to expand to show them) and,
// for a dir cursor, its twin dirs. Dirs mode only; nils otherwise.
func DedupCursorHintDirs(snap comparepkg.DedupSnapshot, view DedupViewState, list []DedupRow) (hint, twins map[string]bool) {
	sel, ok := view.settledSource(list)
	if !view.TreeDirs || !ok {
		return nil, nil
	}
	if g := sel.Value.GroupIdx; g >= 0 && g < len(snap.Groups) {
		hint = dedupGroupDirSet(snap.Groups[g])
	}
	if sel.Value.Kind == DedupRowDir {
		twins, hint = dedupTwinDirSets(snap, sel.Value.DirRel, view.Cache)
	}
	return hint, twins
}

func dedupGroupDirSet(g comparepkg.DedupGroup) map[string]bool {
	out := map[string]bool{}
	for _, f := range g.Files {
		rel := f.Rel
		for {
			i := strings.LastIndexByte(rel, '/')
			if i < 0 {
				break
			}
			rel = rel[:i]
			if out[rel] {
				break
			}
			out[rel] = true
		}
	}
	return out
}

// MarkedSummary returns the end-label text for marked files, or "" when none.
func (s DedupViewState) MarkedSummary() string {
	if s.MarkedCount == 0 {
		return ""
	}
	return fmt.Sprintf("%d marked · %s", s.MarkedCount, formatJobBytes(s.MarkedReclaimBytes))
}
