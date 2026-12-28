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
	IndexTagManageRename
	IndexTagManageDelete
)

// IndexTagManageDialogState is Manage tags: the list of every tag, and the rename prompt and delete
// confirmation of the tag under its cursor, which take the list's place while open.
type IndexTagManageDialogState struct {
	Open           bool
	Mode           IndexTagManageMode
	Rows           []IndexTagRow
	Cursor, Offset int
	Input          string
	InputCursor    int
	InputScroll    int
	Focus          dlg.ID
}

// NewIndexTagManageDialog opens Manage tags over rows, focus on the list.
func NewIndexTagManageDialog(rows []IndexTagRow) IndexTagManageDialogState {
	return IndexTagManageDialogState{Open: true, Rows: rows, Focus: IndexTagManageRows}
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
	st.Rows = rows
	if i := slices.IndexFunc(rows, func(r IndexTagRow) bool { return r.Name == name }); i >= 0 {
		st.Cursor = i
	}
	st.Cursor = max(min(st.Cursor, len(rows)-1), 0)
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
