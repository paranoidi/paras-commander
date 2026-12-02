package panel

import (
	"sort"

	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

// selectedPathsCanonical returns the canonical selected paths in map order.
func (s *State) selectedPathsCanonical() []string {
	paths := make([]string, 0, len(s.SelectedPaths))
	for path, on := range s.SelectedPaths {
		if !on {
			continue
		}
		path = pathloc.Canonical(path)
		if path == "" {
			continue
		}
		paths = append(paths, path)
	}
	return paths
}

// selectedPathsSorted returns the canonical selected paths in sorted order.
func (s *State) selectedPathsSorted() []string {
	paths := s.selectedPathsCanonical()
	sort.Strings(paths)
	return paths
}

// knownEntry is the entry the panel already holds for path without touching the filesystem: its
// listing (flat or tree rows), else the off-listing metadata (OffListingMetaAt).
func (s *State) knownEntry(path string) (localfs.Entry, bool) {
	if e, ok := s.listingEntry(path); ok {
		return e, true
	}
	return s.OffListingMetaAt(path)
}

// selectedEntriesSplit is the one pass behind the selection readers: it canonicalises and sorts
// the selected paths once and looks each up once, returning the entries the panel knows and the
// paths (sorted) it has no entry for: found neither in the listing nor in the off-listing metadata.
func (s *State) selectedEntriesSplit() (entries []localfs.Entry, unresolved []string) {
	if len(s.SelectedPaths) == 0 {
		return nil, nil
	}
	paths := s.selectedPathsSorted()
	entries = make([]localfs.Entry, 0, len(paths))
	for _, path := range paths {
		if e, ok := s.knownEntry(path); ok {
			entries = append(entries, e)
		} else {
			unresolved = append(unresolved, path)
		}
	}
	return entries, unresolved
}

// SelectedEntriesKnown returns both halves of the selection in one pass: the entries of the
// selected paths the panel knows (see SelectedEntries) and the paths it does not (see
// UnresolvedSelectedPaths).
func (s *State) SelectedEntriesKnown() (entries []localfs.Entry, unresolved []string) {
	return s.selectedEntriesSplit()
}

// UnresolvedSelectedPaths lists the selected paths (sorted) the panel has no entry for: found
// neither in the listing nor in the off-listing metadata. A background stat fills them in (see
// MergeOffListingMeta); SelectedEntries leaves them out until then.
func (s *State) UnresolvedSelectedPaths() []string {
	_, unresolved := s.selectedEntriesSplit()
	return unresolved
}

// SelectedEntries returns the entries of the selected paths in stable sorted path order, from the
// listing, then the off-listing metadata. It never touches the filesystem: a selected path the
// panel has no entry for (see UnresolvedSelectedPaths) is left out, so a caller that needs the
// whole selection resolves those first, through the file-operation gate
// (dialogctrl.Handler.AwaitSelectionResolve).
func (s *State) SelectedEntries() []localfs.Entry {
	entries, _ := s.selectedEntriesSplit()
	return entries
}

// CommandTags returns the tagged paths a command's %t (%T for the other panel) expands to, and
// the `t t` condition tests: the tags directly in the panel directory, plus, in a tree layout,
// the ones in any expanded folder under it. A fileindex:// tag (a ghost row, or a row of an
// index panel) belongs when its host path is there, and stays a fileindex:// value, so callers
// can refuse it. Tags elsewhere (another directory) are not included. The order is unspecified.
func (s *State) CommandTags() []string {
	isTag := s.commandTagTest()
	var out []string
	for p, on := range s.SelectedPaths {
		if on && isTag(p) {
			out = append(out, p)
		}
	}
	return out
}

// HasCommandTags reports whether CommandTags would be non-empty, stopping at the first tag.
func (s *State) HasCommandTags() bool {
	if len(s.SelectedPaths) == 0 {
		return false
	}
	isTag := s.commandTagTest()
	for p, on := range s.SelectedPaths {
		if on && isTag(p) {
			return true
		}
	}
	return false
}

// commandTagTest returns the membership test CommandTags and HasCommandTags share, for a path
// that is selected.
func (s *State) commandTagTest() func(p string) bool {
	root := s.PathString()
	tree := s.ListLayout == ListLayoutTree
	// inScope reports whether path sits directly in root, or in a tree layout under it. The direct
	// test cleans both sides alike, which keeps sftp:// roots and paths comparable.
	inScope := func(root, path string) bool {
		return pathloc.Dir(path) == pathloc.Clean(root) || tree && IsStrictPathDescendant(root, path)
	}
	// indexRoot is the host directory a fileindex:// tag is compared with.
	indexRoot, _ := s.Path.HostPath()
	return func(p string) bool {
		if _, _, isIndex := pathloc.CutIndexPrefix(p); !isIndex {
			return inScope(root, p)
		}
		loc, err := pathloc.Parse(p)
		if err != nil {
			return false
		}
		if s.Path.IsTagList() { // rows of a flat tag view come from many host directories
			return loc.Up().Equal(s.Path) || tree && loc.HasPrefix(s.Path)
		}
		if indexRoot == "" {
			return false
		}
		host, ok := loc.HostPath()
		return ok && inScope(indexRoot, host)
	}
}
