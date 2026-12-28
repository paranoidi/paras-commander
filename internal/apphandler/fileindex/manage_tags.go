package fileindex

import (
	"fmt"

	"github.com/gdamore/tcell/v3"
	fi "github.com/paranoidi/paras-commander/internal/fileindex"
	"github.com/paranoidi/paras-commander/internal/jobbridge"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/scrollquery"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// ManageTagsLoadedPayload carries the tags Manage tags opens over.
type ManageTagsLoadedPayload struct {
	Tags []fi.TagCount
	Err  error
}

// ManageTagsPayload carries the outcome of a rename (New set) or a delete of the tag Old, and the
// tags after it. Entries is how many entries a deleted tag was on; ListErr is a failed re-read.
type ManageTagsPayload struct {
	Old, New     string
	Entries      int
	Tags         []fi.TagCount
	Err, ListErr error
}

// OpenManageTags reads the tags and their counts off the UI thread; HandleManageTagsLoaded opens
// Manage tags over them. It works from any panel: tags belong to the whole index.
func (h *Handler) OpenManageTags() {
	go func() {
		tags, err := h.index.TagCounts()
		h.post(ManageTagsLoadedPayload{Tags: tags, Err: err})
	}()
}

// HandleManageTagsLoaded opens Manage tags, unless a dialog opened while the tags loaded.
func (h *Handler) HandleManageTagsLoaded(p ManageTagsLoadedPayload) {
	if p.Err != nil {
		h.host.SetErrorMessage(messageTitle, p.Err)
		return
	}
	if h.model.AnyModalOpen() {
		return
	}
	if len(p.Tags) == 0 {
		h.host.SetTransientMessage("No tags yet", ui.MessageUrgencyWarn)
		return
	}
	h.model.IndexTagManageDialog = dialog.NewIndexTagManageDialog(tagRows(p.Tags))
}

func tagRows(tags []fi.TagCount) []dialog.IndexTagRow {
	rows := make([]dialog.IndexTagRow, len(tags))
	for i, t := range tags {
		rows[i] = dialog.IndexTagRow{Name: t.Name, Files: t.Files, Dirs: t.Dirs}
	}
	return rows
}

// ManageTagsSpec is Manage tags' widget spec for the current screen.
func (h *Handler) ManageTagsSpec() dlg.Spec {
	return dialog.IndexTagManageDialogView(&h.model.IndexTagManageDialog, h.viewContext().Layout)
}

// HandleManageTagsKey handles one key while Manage tags is open: the list's jump keys, the widget
// engine, then text editing in the rename input. Space is no jump text (no tag has one): on the
// list it activates the row.
func (h *Handler) HandleManageTagsKey(ev *tcell.EventKey) {
	st := &h.model.IndexTagManageDialog
	space := keymap.IsPlainPrintableRune(ev) && tcellshim.EventRune(ev) == ' '
	if st.Focus == dialog.IndexTagManageRows && !space && tagJumpKey(&st.IndexTagGrid, ev) {
		return
	}
	if e, ok := dlg.HandleKey(h.ManageTagsSpec(), &st.Focus, ev); ok {
		h.ApplyManageTagsEvent(e)
		if st.Focus != dialog.IndexTagManageRows {
			st.ClearJump()
		}
		return
	}
	if st.Focus == dialog.IndexTagManageInput {
		w, hh := h.screen.Size()
		width := max(dlg.InputTextWidth(w, hh, h.ManageTagsSpec(), dialog.IndexTagManageInput), 1)
		edit := scrollquery.NewEdit(&st.Input, &st.InputCursor, &st.InputScroll, width, nil)
		scrollquery.HandleKey(h.keysDialogInput, ev, true, edit)
	}
}

// ApplyManageTagsEvent applies a key or mouse event of Manage tags.
func (h *Handler) ApplyManageTagsEvent(ev dlg.Event) {
	st := &h.model.IndexTagManageDialog
	switch {
	case ev.Kind == dlg.EventCaret:
		st.InputCursor = ev.Index
	case ev.Kind == dlg.EventListMove:
		st.Cursor, st.Offset = ev.Index, ev.Offset
		st.ClearJump()
	case ev.ID == dialog.IndexTagManageRows:
		st.ShowActions()
	case ev.ID == dialog.IndexTagManageRenameBtn:
		st.StartRename()
	case ev.ID == dialog.IndexTagManageDeleteBtn:
		st.StartDelete()
	case ev.ID == dialog.IndexTagManageInput, ev.ID == dialog.IndexTagManageYes, ev.ID == dlg.OK:
		h.ManageTagsOK()
	case ev.ID == dialog.IndexTagManageNo, ev.ID == dlg.Cancel:
		h.ManageTagsCancel()
	}
}

// ManageTagsOK confirms the rename prompt or the delete confirmation; the list and the actions have
// nothing to confirm.
func (h *Handler) ManageTagsOK() {
	switch h.model.IndexTagManageDialog.Mode {
	case dialog.IndexTagManageRename:
		h.renameTag()
	case dialog.IndexTagManageDelete:
		h.deleteTag()
	}
}

// ManageTagsCancel goes back one layer: from the rename prompt or the delete confirmation to the
// tag's actions, from those to the list, and from the list it closes the dialog.
func (h *Handler) ManageTagsCancel() {
	st := &h.model.IndexTagManageDialog
	switch st.Mode {
	case dialog.IndexTagManageRename, dialog.IndexTagManageDelete:
		st.ShowActions()
	case dialog.IndexTagManageActions:
		st.ShowList()
	default:
		*st = dialog.IndexTagManageDialogState{}
	}
}

// ManageTagsEsc clears the list's jump text, else is ManageTagsCancel.
func (h *Handler) ManageTagsEsc() {
	st := &h.model.IndexTagManageDialog
	if st.JumpQuery != "" {
		st.ClearJump()
		return
	}
	h.ManageTagsCancel()
}

// renameTag renames the tag under the cursor to the typed name off the UI thread. A name that is no
// single tag, or that exists, keeps the prompt open with a warning.
func (h *Handler) renameTag() {
	st := &h.model.IndexTagManageDialog
	oldName, newName := st.Current().Name, st.Input
	switch {
	case newName == oldName:
		st.ShowActions()
		return
	case !fi.ValidTagName(newName):
		h.host.SetTransientMessage("A tag name is one word without commas or spaces", ui.MessageUrgencyWarn)
		return
	case st.Has(newName):
		h.host.SetTransientMessage(fmt.Sprintf("Tag %s already exists", newName), ui.MessageUrgencyWarn)
		return
	}
	st.ShowList()
	go func() {
		p := ManageTagsPayload{Old: oldName, New: newName}
		p.Err = h.index.RenameTag(oldName, newName)
		p.Tags, p.ListErr = h.index.TagCounts()
		h.post(p)
	}()
}

// deleteTag deletes the tag under the cursor off the UI thread.
func (h *Handler) deleteTag() {
	st := &h.model.IndexTagManageDialog
	name := st.Current().Name
	st.ShowList()
	go func() {
		p := ManageTagsPayload{Old: name}
		p.Entries, p.Err = h.index.DeleteTag(name)
		p.Tags, p.ListErr = h.index.TagCounts()
		h.post(p)
	}()
}

// HandleManageTags reports a finished rename or delete, moves panels showing a tag view of the old
// name to the new one, refreshes what shows tags, and updates the dialog when it is still open
// (closing it when no tag is left).
func (h *Handler) HandleManageTags(p ManageTagsPayload) {
	if st := &h.model.IndexTagManageDialog; st.Open && p.ListErr == nil {
		// The list follows the edited tag; a prompt opened meanwhile keeps its own, or closes
		// when that tag is gone, so it never answers for another one.
		follow := p.New
		if st.Mode != dialog.IndexTagManageList && st.Current().Name != p.Old {
			follow = st.Current().Name
		}
		st.SetRows(tagRows(p.Tags), follow)
		if st.Mode != dialog.IndexTagManageList && st.Current().Name != follow {
			st.ShowList()
		}
		if len(p.Tags) == 0 {
			*st = dialog.IndexTagManageDialogState{}
		}
	}
	if p.Err != nil {
		h.host.SetErrorMessage(messageTitle, p.Err)
		return
	}
	msg := fmt.Sprintf("Deleted tag %s from %d %s", p.Old, p.Entries, jobbridge.Plural(p.Entries, "entry", "entries"))
	if p.New != "" {
		msg = fmt.Sprintf("Renamed tag %s to %s", p.Old, p.New)
		h.host.RenameTagInPanels(p.Old, p.New) // before the refresh, which would re-read the old view
	}
	h.host.RefreshMetaColumns()
	h.host.SetTransientMessage(msg, ui.MessageUrgencySuccess)
}
