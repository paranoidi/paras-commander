package app

import (
	"os"
	"sort"

	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

// panelTargetPaths returns sorted selected paths, or the focused entry path.
// The parent (..) row yields nothing.
func panelTargetPaths(p *panel.State) []string {
	if len(p.SelectedPaths) > 0 {
		paths := make([]string, 0, len(p.SelectedPaths))
		for sel := range p.SelectedPaths {
			if s := pathloc.Canonical(sel); s != "" {
				paths = append(paths, s)
			}
		}
		sort.Strings(paths)
		return paths
	}
	entry, ok := p.CurrentEntry()
	if !ok || entry.Name == ".." {
		return nil
	}
	if s := pathloc.Canonical(entry.Path); s != "" {
		return []string{s}
	}
	return nil
}

// panelTargetEntries returns the selected entries in sorted path order, or the focused entry.
// resolved is false when the panel has no entry for some selected path: callers wait on the
// selection gate first (copyToClipboard), so that is a caller that skipped it and must not act.
func panelTargetEntries(p *panel.State) (entries []localfs.Entry, resolved bool) {
	if len(p.SelectedPaths) > 0 {
		entries, unresolved := p.SelectedEntriesKnown()
		return entries, len(unresolved) == 0
	}
	entry, ok := p.CurrentEntry()
	if !ok || entry.Name == ".." {
		return nil, true
	}
	return []localfs.Entry{entry}, true
}

// existingHostDir returns dir, or its nearest existing ancestor directory when dir (an indexed
// path) is gone from disk; "" when none exists.
func existingHostDir(dir string) string {
	for {
		if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
			return dir
		}
		parent := pathloc.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}
