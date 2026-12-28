package dialog

import (
	"slices"
	"unicode/utf8"

	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// IndexTagRow is one tag of Manage tags with how many indexed files and directories carry it.
type IndexTagRow struct {
	Name        string
	Files, Dirs int
}

// IndexTagManageMode is the layer Manage tags shows.
type IndexTagManageMode int

const (
	IndexTagManageList IndexTagManageMode = iota
	IndexTagManageActions // what to do with the tag under the cursor
	IndexTagManageRename
	IndexTagManageDelete
)

// IndexTagManageDialogState is Manage tags: the list of every tag with type-to-jump, and for the tag
// under its cursor the actions, then the rename prompt or the delete confirmation. Each layer takes
// the place of the one before it. Tags are the names of Rows, for the jump.
type IndexTagManageDialogState struct {
	Open bool
	IndexTagGrid
	Mode        IndexTagManageMode
	Rows        []IndexTagRow
	Input       string
	InputCursor int
	InputScroll int
	Focus       dlg.ID
}

// NewIndexTagManageDialog opens Manage tags over rows, focus on the list.
func NewIndexTagManageDialog(rows []IndexTagRow) IndexTagManageDialogState {
	st := IndexTagManageDialogState{Open: true, Focus: IndexTagManageRows, IndexTagGrid: IndexTagGrid{OneColumn: true}}
	st.SetRows(rows, "")
	return st
}

// Current is the tag under the list's cursor (zero with no rows).
func (st *IndexTagManageDialogState) Current() IndexTagRow {
	if st.Cursor < 0 || st.Cursor >= len(st.Rows) {
		return IndexTagRow{}
	}
	return st.Rows[st.Cursor]
}

// Has reports whether a tag called name is listed.
func (st *IndexTagManageDialogState) Has(name string) bool {
	return slices.ContainsFunc(st.Rows, func(r IndexTagRow) bool { return r.Name == name })
}

// SetRows replaces the rows after an edit, with the cursor on the tag called name, else on the row
// that took its place.
func (st *IndexTagManageDialogState) SetRows(rows []IndexTagRow, name string) {
	st.Rows, st.Tags = rows, make([]IndexTag, len(rows))
	for i, r := range rows {
		st.Tags[i].Name = r.Name
	}
	st.ClearJump()
	if i := slices.IndexFunc(rows, func(r IndexTagRow) bool { return r.Name == name }); i >= 0 {
		st.Cursor = i
	}
	st.Cursor = max(min(st.Cursor, len(rows)-1), 0)
}

// ShowActions shows the actions of the tag under the cursor.
func (st *IndexTagManageDialogState) ShowActions() {
	st.ClearJump()
	st.Mode, st.Focus = IndexTagManageActions, IndexTagManageRenameBtn
}

// StartRename shows the rename prompt of the tag under the cursor, prefilled with its name.
func (st *IndexTagManageDialogState) StartRename() {
	st.Mode, st.Focus = IndexTagManageRename, IndexTagManageInput
	st.Input = st.Current().Name
	st.InputCursor, st.InputScroll = utf8.RuneCountInString(st.Input), 0
}

// StartDelete shows the delete confirmation of the tag under the cursor.
func (st *IndexTagManageDialogState) StartDelete() {
	st.Mode, st.Focus = IndexTagManageDelete, IndexTagManageNo
}

// ShowList goes back to the list.
func (st *IndexTagManageDialogState) ShowList() {
	st.Mode, st.Focus = IndexTagManageList, IndexTagManageRows
}
