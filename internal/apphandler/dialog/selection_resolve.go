package dialog

import (
	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/ui"
)

// selectionActionTitles are the file-operation actions that resolve the focused panel's selection
// (ops.ResolveSource), with the title of the error toast a failed resolve shows.
var selectionActionTitles = map[string]string{
	keymap.ActionFileRename:           "Mass rename",
	keymap.ActionFileDelete:           "Delete",
	keymap.ActionFileMkdir:            "Mkdir",
	keymap.ActionFileChmod:            "Chmod",
	keymap.ActionFileChown:            "Chown",
	keymap.ActionFileExtract:          "Extract",
	keymap.ActionFileRsync:            "Rsync",
	keymap.ActionFileFlatten:          "Flatten",
	keymap.ActionFileUnflatten:        "Unflatten",
	keymap.ActionCopy:                 "Copy",
	keymap.ActionMove:                 "Move",
	keymap.ActionFileDuplicate:        "Duplicate",
	keymap.ActionFileRunForEach:       "Run for each",
	keymap.ActionFileMkdirOpenInOther: "Mkdir",
}

// localOnlySelectionActions refuse a remote panel before they resolve its selection, so a remote
// panel has nothing to wait for.
var localOnlySelectionActions = map[string]bool{
	keymap.ActionFileRename:     true,
	keymap.ActionFileChmod:      true,
	keymap.ActionFileChown:      true,
	keymap.ActionFileRunForEach: true,
}

// SelectionResolvePayload carries the worker's stat results for a selection kept after navigating
// away back to the event loop. Gen identifies the dispatch that started it, SelGen the panel's
// SelectionDerivedGen() then; ApplySelectionResolve drops a result either has outgrown.
type SelectionResolvePayload struct {
	Gen      uint64
	SelGen   uint64
	PanelID  int
	Panel    *panel.State
	Title    string // of the error toast
	Then     func() // runs once the panel knows every selected path
	Meta     map[string]localfs.Entry
	Vanished []string
	Err      error // first failure other than "no longer exists"
}

// deferForSelectionResolve reports whether actionID was set aside by AwaitSelectionResolve: it
// takes the focused panel's selection and the panel does not know all of it.
func (h *Handler) deferForSelectionResolve(actionID string) bool {
	title, ok := selectionActionTitles[actionID]
	if !ok {
		return false
	}
	if _, ownFiles := h.viewSource(); ownFiles {
		return false // a view lists its own files: the panel's selection is not the source
	}
	if localOnlySelectionActions[actionID] && !h.host.FocusedPanel().Path.IsLocal() {
		return false
	}
	return h.AwaitSelectionResolve(title, func() { h.dispatchFileOp(actionID) })
}

// AwaitSelectionResolve reports whether then was set aside: the focused panel has no entry for
// some selected path (not in its listing, nor its off-listing metadata). The paths are stat-ed on
// a worker (ops.StatSelectedPath, any scheme); ApplySelectionResolve stores the entries in the
// panel and runs then, which may therefore call ops.ResolveSource without an inline stat. title
// heads the error toast of a failed stat. False means the panel knows its whole selection:
// the caller carries on at once.
func (h *Handler) AwaitSelectionResolve(title string, then func()) bool {
	p := h.host.FocusedPanel()
	if p == nil || len(p.SelectedPaths) == 0 {
		return false
	}
	paths := p.UnresolvedSelectedPaths()
	if len(paths) == 0 {
		return false
	}
	h.selectionResolveGen++
	h.selectionPending = true
	st := SelectionResolvePayload{
		Gen: h.selectionResolveGen, SelGen: p.SelectionDerivedGen(),
		PanelID: h.model.FocusedPanelID(), Panel: p, Title: title, Then: then,
	}
	screen := h.screen
	stat := ops.StatSelectedPath
	go func() {
		for _, path := range paths {
			e, err := stat(path)
			switch {
			case err == nil:
				if st.Meta == nil {
					st.Meta = make(map[string]localfs.Entry, len(paths))
				}
				st.Meta[path] = e
			case remoteIsNotExist(err):
				st.Vanished = append(st.Vanished, path)
			case st.Err == nil:
				st.Err = err
			}
		}
		if screen == nil {
			return
		}
		_ = screen.PostEvent(tcell.NewEventInterrupt(st))
	}()
	return true
}

// ApplySelectionResolve applies a worker's selection stat results: the entries go into the
// panel's off-listing metadata, paths found deleted leave the selection (with a toast), another
// failure shows its error, and otherwise the deferred continuation runs. A result for a
// superseded dispatch, or a selection that changed meanwhile, is dropped silently.
func (h *Handler) ApplySelectionResolve(r SelectionResolvePayload) {
	if r.Gen != h.selectionResolveGen {
		return
	}
	h.selectionPending = false
	p := h.host.PanelByID(r.PanelID)
	if p != r.Panel || p.SelectionDerivedGen() != r.SelGen {
		return
	}
	p.MergeOffListingMeta(r.Meta)
	if n := p.RemoveSelections(r.Vanished); n > 0 {
		h.host.SetTransientMessage(ui.VanishedSelectionMessage(n), ui.MessageUrgencyWarn)
	}
	if r.Err != nil {
		h.host.SetErrorMessage(r.Title, r.Err)
		return
	}
	// Only a selection that survived: with none left the action would turn to the cursor entry.
	if h.host.FocusedPanel() != p || len(p.SelectedPaths) == 0 {
		return
	}
	r.Then()
}
