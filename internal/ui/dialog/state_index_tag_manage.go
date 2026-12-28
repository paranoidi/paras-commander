package dialog

import (
	"slices"
	"unicode/utf8"

	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// IndexTagManageMode is the layer Manage tags shows.
type IndexTagManageMode int

const (
	IndexTagManageList    IndexTagManageMode = iota
	IndexTagManageActions                    // what to do with the tag under the cursor
	IndexTagManageRename
	IndexTagManageDelete
)

// IndexTagManageDialogState is Manage tags: the list of every tag with type-to-jump, and for the tag
// under its cursor the actions, then the rename prompt or the delete confirmation. Each layer takes
// the place of the one before it.
type IndexTagManageDialogState struct {
	Open bool
	IndexTagGrid
	Mode        IndexTagManageMode
	Input       string
	InputCursor int
	InputScroll int
	Focus       dlg.ID
}

// NewIndexTagManageDialog opens Manage tags over tags, focus on the list.
func NewIndexTagManageDialog(tags []IndexTag) IndexTagManageDialogState {
	st := IndexTagManageDialogState{Open: true, Focus: IndexTagManageRows, IndexTagGrid: IndexTagGrid{OneColumn: true}}
	st.SetTags(tags, "")
	return st
}

// Current is the tag under the list's cursor (zero with no tags).
func (st *IndexTagManageDialogState) Current() IndexTag {
	if st.Cursor < 0 || st.Cursor >= len(st.Tags) {
		return IndexTag{}
	}
	return st.Tags[st.Cursor]
}

// Has reports whether a tag called name is listed.
func (st *IndexTagManageDialogState) Has(name string) bool {
	return slices.ContainsFunc(st.Tags, func(r IndexTag) bool { return r.Name == name })
}

// SetTags replaces the tags after an edit, with the cursor on the tag called name, else on the row
// that took its place.
func (st *IndexTagManageDialogState) SetTags(tags []IndexTag, name string) {
	st.Tags = tags
	st.ClearJump()
	if i := slices.IndexFunc(tags, func(r IndexTag) bool { return r.Name == name }); i >= 0 {
		st.Cursor = i
	}
	st.Cursor = max(min(st.Cursor, len(tags)-1), 0)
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
