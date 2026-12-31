package dialog

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// IndexTagsDialogState is the fileindex tag editor. Edits stay staged here until OK. The grid's
// Cursor, Col and Offset are its cursor row, cell and first visible row.
type IndexTagsDialogState struct {
	Open bool
	IndexTagGrid
	Targets     []string
	Total       int    // distinct targets
	PanelDir    string // the panel directory as shown, when it is the target
	Input       string
	InputCursor int
	InputScroll int
	HasDir      bool // a target is a directory, so Recursive can apply
	Recursive   bool
	Focus       dlg.ID
}

// NewIndexTagsDialog opens the editor for targets over every tag of the database: a tag is on when
// all of the total targets carry it (counts[name]) and mixed when only some do. Focus starts on the
// grid, or on the new-tags input when the database has no tags. hasDir tells whether any target is a
// directory.
func NewIndexTagsDialog(targetPaths []string, names []string, counts map[string]int, total int, hasDir bool) IndexTagsDialogState {
	st := IndexTagsDialogState{Open: true, Targets: targetPaths, Total: total, HasDir: hasDir, Focus: IndexTagsGrid}
	if len(names) == 0 {
		st.Focus = IndexTagsInput
	}
	for _, name := range names {
		state := dlg.CheckOff
		switch n := counts[name]; {
		case n > 0 && n >= total:
			state = dlg.CheckOn
		case n > 0:
			state = dlg.CheckMixed
		}
		st.Tags = append(st.Tags, IndexTag{Name: name, Initial: state, State: state})
	}
	return st
}

// TargetName is the name of the single target, a directory with a trailing slash; empty when there
// are several.
func (st *IndexTagsDialogState) TargetName() string {
	if st.Total != 1 || len(st.Targets) == 0 {
		return ""
	}
	path := st.Targets[0]
	if host, ok := pathloc.HostOf(path); ok {
		path = host
	}
	name := filepath.Base(path)
	if st.HasDir && name != "/" {
		name += "/"
	}
	return name
}

// targetItem is the label row that says what the edits apply to.
func (st *IndexTagsDialogState) targetItem() dlg.Item {
	it := dlg.Item{Kind: dlg.KindLabel, Fit: dlg.FitMiddle}
	switch name := st.TargetName(); {
	case st.PanelDir != "":
		it.Prefix, it.Label, it.Fit = "Current directory: ", st.PanelDir, dlg.FitPath
	case name == "":
		it.Label = fmt.Sprintf("%d selected entries", st.Total)
	case st.HasDir:
		it.Prefix, it.Label = "Directory: ", name
	default:
		it.Prefix, it.Label = "File: ", name
	}
	return it
}

// AddTags checks names, inserting the ones the database does not have yet in sorted position,
// and moves the grid's cursor to the last one.
func (st *IndexTagsDialogState) AddTags(names []string) {
	for _, name := range names {
		i, found := slices.BinarySearchFunc(st.Tags, name, func(t IndexTag, n string) int { return cmp.Compare(t.Name, n) })
		if found {
			st.Tags[i].State = dlg.CheckOn
		} else {
			st.Tags = slices.Insert(st.Tags, i, IndexTag{Name: name, State: dlg.CheckOn})
		}
	}
	st.ClearJump()
	if len(names) > 0 {
		i, _ := slices.BinarySearchFunc(st.Tags, names[len(names)-1], func(t IndexTag, n string) int { return cmp.Compare(t.Name, n) })
		st.moveTo(i)
	}
}

// Edits are the staged changes: the tags to add to and to remove from the targets. A tag back in
// its opening state is neither.
func (st *IndexTagsDialogState) Edits() (add, remove []string) {
	for _, t := range st.Tags {
		if t.State == t.Initial {
			continue
		}
		switch t.State {
		case dlg.CheckOn:
			add = append(add, t.Name)
		case dlg.CheckOff:
			remove = append(remove, t.Name)
		}
	}
	return add, remove
}
