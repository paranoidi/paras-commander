package dialog

import (
	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/ui"
)

// selectionActions are the file-operation actions that resolve the focused panel's selection
// (ops.ResolveSource): title heads the error toast of a failed resolve; localOnly actions refuse
// a remote panel before they resolve its selection, so a remote panel has nothing to wait for.
var selectionActions = map[string]struct {
	title     string
	localOnly bool
}{
	keymap.ActionFileRename:           {"Mass rename", true},
	keymap.ActionFileDelete:           {"Delete", false},
	keymap.ActionFileMkdir:            {"Mkdir", false},
	keymap.ActionFileChmod:            {"Chmod", true},
	keymap.ActionFileChown:            {"Chown", true},
	keymap.ActionFileExtract:          {"Extract", false},
	keymap.ActionFileRsync:            {"Rsync", false},
	keymap.ActionFileFlatten:          {"Flatten", false},
	keymap.ActionFileUnflatten:        {"Unflatten", false},
	keymap.ActionCopy:                 {"Copy", false},
	keymap.ActionMove:                 {"Move", false},
	keymap.ActionFileDuplicate:        {"Duplicate", false},
	keymap.ActionFileRunForEach:       {"Run for each", true},
	keymap.ActionFileMkdirOpenInOther: {"Mkdir", false},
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
	Anyway   bool   // run Then whatever panel is focused and even when no selection is left
	Meta     map[string]localfs.Entry
	Vanished []string
	Err      error // first failure other than "no longer exists"
}

// deferForSelectionResolve reports whether actionID was set aside by AwaitSelectionResolve: it
// takes the focused panel's selection and the panel does not know all of it.
func (h *Handler) deferForSelectionResolve(actionID string) bool {
	act, ok := selectionActions[actionID]
	if !ok {
		return false
	}
	if _, ownFiles := h.viewSource(); ownFiles {
		return false // a view lists its own files: the panel's selection is not the source
	}
	if act.localOnly && !h.host.FocusedPanel().Path.IsLocal() {
		return false
	}
	return h.AwaitSelectionResolve(act.title, func() { h.dispatchFileOp(actionID) })
}

// AwaitSelectionResolve reports whether then was set aside: the focused panel has no entry for
// some selected path (not in its listing, nor its off-listing metadata). The paths are stat-ed on
// a worker (ops.StatSelectedPath, any scheme); ApplySelectionResolve stores the entries in the
// panel and runs then, which may therefore call ops.ResolveSource (it never stats). title
// heads the error toast of a failed stat. False means the panel knows its whole selection:
// the caller carries on at once.
func (h *Handler) AwaitSelectionResolve(title string, then func()) bool {
	return h.AwaitPanelSelectionResolve(h.model.FocusedPanelID(), title, then)
}

// AwaitPanelSelectionResolve is AwaitSelectionResolve for the panel with panelID: the Compare view
// acts on the focused column's panel, which is not the focused panel.
func (h *Handler) AwaitPanelSelectionResolve(panelID int, title string, then func()) bool {
	return h.awaitPanelSelection(panelID, title, then, false)
}

// AwaitPanelSelectionKnown is AwaitPanelSelectionResolve for a consumer that only reads the
// selection (Find's selected directories, the folder colour menu): then also runs when panelID is
// not the focused panel (a panel menu acts on its own panel) and when every selected path turned
// out to be gone, since it then falls back to the cursor entry or the panel directory by itself.
func (h *Handler) AwaitPanelSelectionKnown(panelID int, title string, then func()) bool {
	return h.awaitPanelSelection(panelID, title, then, true)
}

// RunWithResolvedSelection runs fn at once when the panel with panelID knows its whole selection,
// else after the worker stat (AwaitPanelSelectionResolve); title heads the error toast of a failed
// stat.
func (h *Handler) RunWithResolvedSelection(panelID int, title string, fn func()) {
	if !h.AwaitPanelSelectionResolve(panelID, title, fn) {
		fn()
	}
}

func (h *Handler) awaitPanelSelection(panelID int, title string, then func(), anyway bool) bool {
	p := h.host.PanelByID(panelID)
	if p == nil || len(p.SelectedPaths) == 0 {
		return false
	}
	paths := p.UnresolvedSelectedPaths()
	if len(paths) == 0 {
		return false
	}
	h.selectionResolveGen++
	h.selectionPendingGen = h.selectionResolveGen
	st := SelectionResolvePayload{
		Gen: h.selectionResolveGen, SelGen: p.SelectionDerivedGen(),
		PanelID: panelID, Panel: p, Title: title, Then: then, Anyway: anyway,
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
	h.selectionPendingGen = 0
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
	if r.Anyway {
		r.Then()
		return
	}
	// Only a selection that survived: with none left the action would turn to the cursor entry.
	if h.actionTargetPanelID() != r.PanelID || len(p.SelectedPaths) == 0 {
		return
	}
	r.Then()
}
