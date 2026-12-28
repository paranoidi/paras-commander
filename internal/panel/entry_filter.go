package panel

import (
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/search"
)

// EntryFilter narrows which entries are visible in a panel's file list/tree
// view. Subsystems plug in by constructing one and calling SetEntryFilter.
type EntryFilter struct {
	ID    string // stable id, e.g. "git-staged"
	Label string // bottom-border indicator text, e.g. "Filter: staged"
	Match func(entry localfs.Entry, s *State) bool
	// Applicable reports whether the filter still makes sense for the current listing (e.g. a
	// git-status filter outside a git work tree). Nil means always applicable. Checked whenever
	// the filter is set and after every listing load; when it returns false the filter clears
	// itself instead of leaving the panel showing zero entries.
	Applicable func(s *State) bool
	// Source is opaque data the filter's creator attaches to recognise its own filter later (the
	// Filter dialog stores the settings that built it); nil for other filters.
	Source any
	// DirOnly binds the filter to the directory it was set in: it is suspended while the panel
	// shows another directory and in effect again on return.
	DirOnly bool
	// TreeLeaves (DirOnly filters) also narrows the contents of folders expanded in tree view;
	// without it only the directory's own entries are filtered.
	TreeLeaves bool
}

// topLevelOnly reports whether f leaves the contents of expanded tree folders unfiltered.
func (f *EntryFilter) topLevelOnly() bool { return f != nil && f.DirOnly && !f.TreeLeaves }

// SetEntryFilter replaces the filter in effect with f and rebuilds the visible-entry index. A
// DirOnly filter is remembered for the current directory, any other applies panel-wide. nil
// removes the filter in effect; when that was the directory's own, a panel-wide one takes over.
func (s *State) SetEntryFilter(f *EntryFilter) {
	if f != nil && f.Applicable != nil && !f.Applicable(s) {
		f = nil
	}
	s.dropEntryFilterInEffect()
	switch {
	case f == nil:
	case f.DirOnly:
		if s.dirFilters == nil {
			s.dirFilters = make(map[string]*EntryFilter)
		}
		s.dirFilters[s.dirFilterKey()] = f
	default:
		s.panelFilter = f
	}
	s.ActiveEntryFilter = s.entryFilterHere()
	s.rebuildFilter()
	// The visible count can shrink below ScrollOffset (a scrolled-down, expanded tree); clamping
	// only the cursor would paint rows past the end, i.e. an empty panel.
	s.EnsureCursorInViewport(0)
}

// dirFilterKey is the current directory's key in dirFilters.
func (s *State) dirFilterKey() string { return pathloc.Canonical(s.Path.String()) }

// entryFilterHere is the filter that belongs to the current directory: its own, else the
// panel-wide one.
func (s *State) entryFilterHere() *EntryFilter {
	if f := s.dirFilters[s.dirFilterKey()]; f != nil {
		return f
	}
	return s.panelFilter
}

// dropEntryFilterInEffect forgets the filter entryFilterHere returns.
func (s *State) dropEntryFilterInEffect() {
	if key := s.dirFilterKey(); s.dirFilters[key] != nil {
		delete(s.dirFilters, key)
		return
	}
	s.panelFilter = nil
}

// ClearEntryFilter removes the entry filter in effect.
func (s *State) ClearEntryFilter() {
	s.SetEntryFilter(nil)
}

// RefreshEntryFilter re-evaluates the active filter, e.g. after async git status data merges in.
func (s *State) RefreshEntryFilter() {
	if s.ActiveEntryFilter == nil {
		return
	}
	s.rebuildFilter()
	s.EnsureCursorInViewport(0)
}

// NoteTreeChildGitStatusApplied decrements the in-flight tree-child git-status counter and
// reports whether it just reached zero. Tree-mode directory expansion (notably Ctrl+Alt+Right's
// expand-all-shallow) can dispatch one git-status fetch per newly-loaded directory, all
// completing independently over a short span; calling the full RefreshEntryFilter (which
// recomputes filteredIdx and, in tree mode, filteredTreeShape — both O(visible tree size)) on
// every single one of those arrivals, plus the render each triggers, is what made expand-all
// visibly flicker and slow down while a filter was active. Callers should call
// RefreshEntryFilter only when this returns true, coalescing N arrivals into one refresh.
func (s *State) NoteTreeChildGitStatusApplied() bool {
	if s.gitStatusChildPending > 0 {
		s.gitStatusChildPending--
	}
	return s.gitStatusChildPending == 0
}

// syncEntryFilterToPath puts the filter that belongs to the current directory in effect after a
// listing load. A filter whose Applicable check fails for the listing (e.g. a git-status filter
// outside a git work tree) is removed — otherwise the panel would render as empty.
func (s *State) syncEntryFilterToPath() {
	f := s.entryFilterHere()
	if f != nil && f.Applicable != nil && !f.Applicable(s) {
		s.dropEntryFilterInEffect()
		f = s.entryFilterHere()
	}
	if f == s.ActiveEntryFilter {
		return
	}
	s.ActiveEntryFilter = f
	s.rebuildEntryFilter()
}

// translateVisibleIndex maps a display-space index (0..VisibleEntryCount()-1) to the raw backing
// index (s.Entries in flat mode, s.treeRows in tree mode), honoring the active entry filter. ok
// is false when index is out of range. VisibleEntry and TreeRowShape both go through this so a
// filtered display position never gets used to index the raw backing slice directly.
func (s State) translateVisibleIndex(index int) (int, bool) {
	if !s.narrowed {
		return index, index >= 0
	}
	if index < 0 || index >= len(s.filteredIdx) {
		return 0, false
	}
	return s.filteredIdx[index], true
}

// rawIndexForCursor returns the raw backing index (s.Entries in flat mode, s.treeRows in tree
// mode) for the cursor's current display position. Tree-mode cursor operations (expand/collapse/
// sibling-jump) need this instead of using s.Cursor directly against s.treeRows, since s.Cursor is
// a filtered display position once a filter is active.
func (s State) rawIndexForCursor() (int, bool) {
	return s.translateVisibleIndex(s.Cursor)
}

// cursorForRawIndex returns the display-position cursor value for backing index rawIdx, honoring
// the active entry filter. ok is false when rawIdx is currently filtered out (not visible).
func (s State) cursorForRawIndex(rawIdx int) (int, bool) {
	if !s.narrowed {
		return rawIdx, true
	}
	for i, v := range s.filteredIdx {
		if v == rawIdx {
			return i, true
		}
	}
	return 0, false
}

// rebuildEntryFilter recomputes filteredIdx from the current unfiltered entry space: rows must
// pass the entry filter (if any) and, when the quick filter hides unmatched rows, its query.
// Must run before rebuildFilter's own logic, which ranks through VisibleEntryCount/VisibleEntry
// and therefore needs filteredIdx already up to date.
func (s *State) rebuildEntryFilter() {
	if !s.quickRestorePending {
		s.buildEntryFilter()
		return
	}
	// Completing a deferred quick-filter restore: keep the cursor on its entry across the rebuild.
	rawIdx, hadRaw := s.rawIndexForCursor()
	s.quickRestorePending = false
	s.buildEntryFilter()
	if hadRaw {
		if cur, ok := s.cursorForRawIndex(rawIdx); ok {
			s.Cursor = cur
		}
	}
}

func (s *State) buildEntryFilter() {
	s.bumpMatchNamesGen()
	opts := s.filterOptions()
	var quick search.Query
	hide := false
	if opts.Hide {
		quick = search.Parse(s.Filter.Query)
		hide = !quick.Empty()
	}
	s.narrowed = s.ActiveEntryFilter != nil || hide
	if !s.narrowed {
		s.filteredIdx = nil
		s.filteredTreeShape = nil
		return
	}
	searchOpts := search.Options{CaseInsensitive: opts.CaseInsensitive}
	passesFilter := func(entry localfs.Entry) bool {
		return s.ActiveEntryFilter == nil || s.ActiveEntryFilter.Match(entry, s)
	}
	passesQuick := func(entry localfs.Entry) bool {
		return !hide || quick.Match(entry.Name, searchOpts).Matched
	}
	if s.ListLayout == ListLayoutTree {
		// A passing row makes its ancestor directories visible too, so a match deep in the tree
		// keeps its path. treeRows is pre-order, so ancestors[d] is the open row at depth d.
		visible := make([]bool, len(s.treeRows))
		var ancestors []int
		// Under a top-level-only filter a nested row shares the verdict of its top-level folder.
		topOnly, filterOK := s.ActiveEntryFilter.topLevelOnly(), false
		for i := range s.treeRows {
			ancestors = append(ancestors[:min(s.treeRows[i].Depth, len(ancestors))], i)
			if !topOnly || s.treeRows[i].Depth == 0 {
				filterOK = passesFilter(s.treeRows[i].Value.Entry)
			}
			if !filterOK || !passesQuick(s.treeRows[i].Value.Entry) {
				continue
			}
			for j := len(ancestors) - 1; j >= 0 && !visible[ancestors[j]]; j-- {
				visible[ancestors[j]] = true
			}
		}
		s.filteredIdx = make([]int, 0, len(s.treeRows))
		for i, v := range visible {
			if v {
				s.filteredIdx = append(s.filteredIdx, i)
			}
		}
		s.recomputeFilteredTreeConnectors()
		return
	}
	s.filteredIdx = make([]int, 0, len(s.Entries))
	for i := range s.Entries {
		if passesFilter(s.Entries[i]) && passesQuick(s.Entries[i]) {
			s.filteredIdx = append(s.filteredIdx, i)
		}
	}
	s.filteredTreeShape = nil
}
