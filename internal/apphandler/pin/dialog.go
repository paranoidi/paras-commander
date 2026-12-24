package pin

import (
	"fmt"
	"slices"

	"github.com/gdamore/tcell/v3"
	dialogctrl "github.com/paranoidi/paras-commander/internal/apphandler/dialog"
	"github.com/paranoidi/paras-commander/internal/apphandler/host"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/scrollquery"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// listRows returns the list row count for a dialog sized to the terminal, from the fitted spec
// (dialog.PinDialogListRows) so app-side and render-side sizing can't drift.
func (h *Handler) listRows() int {
	termW, termH := h.screen.Size()
	layout := h.host.LayoutForTerminalSize(termW, termH)
	return max(dialog.PinDialogListRows(layout), 1)
}

// DialogView is the Pin dialog's spec for the current terminal size, the one description the
// renderer and the key handler share.
func (h *Handler) DialogView() dlg.Spec {
	termW, termH := h.screen.Size()
	layout := h.host.LayoutForTerminalSize(termW, termH)
	return dialog.PinDialogView(h.model.PinDialog, h.model.PinDialogItems(), layout, h.host.Styles(), h.model.PanelScrollbar)
}

// OpenDialog opens the Pin dialog. Every item's PathMissing starts false; a background scan
// (startMissingScan) fills it in once it lands, so opening never blocks on a stat.
func (h *Handler) OpenDialog() {
	if !h.model.FileListFocused() {
		return
	}
	if h.host.InQuickFilterUI() {
		h.host.CancelActiveQuickFilter()
	}
	if len(h.model.PinnedItems) == 0 {
		h.host.SetTransientMessage("No pinned items", ui.MessageUrgencyInfo)
		return
	}
	for i := range h.model.PinnedItems {
		h.model.PinnedItems[i].PathMissing = false
	}
	h.model.PinDialog = dialog.PinDialogState{Open: true, Focus: dialog.PinFilter}
	h.SyncDialogRanks()
	h.startMissingScan()
}

// CloseDialog closes the Pin dialog.
func (h *Handler) CloseDialog() {
	h.model.PinDialog = dialog.PinDialogState{}
	h.missingGen++
}

// startMissingScan bumps the Pin dialog's missing-scan generation and starts a background scan
// of every pinned item's path, so ApplyMissing can later fill in PathMissing without blocking
// dialog open on stats (see dialogctrl.StartPathsMissingScan).
func (h *Handler) startMissingScan() {
	h.missingGen++
	paths := make([]string, len(h.model.PinnedItems))
	for i, it := range h.model.PinnedItems {
		paths[i] = it.Path
	}
	dialogctrl.StartPathsMissingScan(h.screen, "pin", h.missingGen, "", "", paths)
}

// ApplyMissing applies a background missing-path scan's result to PinnedItems, keyed by path
// so an F8 removal during the scan can't misapply a result to the wrong index. Ignored if the
// dialog has since closed or a newer scan has been started.
func (h *Handler) ApplyMissing(p dialogctrl.PathsMissingPayload) {
	if !h.model.PinDialog.Open || p.Gen != h.missingGen {
		return
	}
	for i := range h.model.PinnedItems {
		h.model.PinnedItems[i].PathMissing = p.Missing[h.model.PinnedItems[i].Path]
	}
}

// SyncDialogRanks re-ranks PinnedItems against the dialog's current Query, clamps Selected,
// and re-syncs list scroll. Called on open, every query edit, and after F8 removes an item
// (a full rebuild, not an index patch — removing an item shifts every Ranked/MatchRanges
// entry keyed above it).
func (h *Handler) SyncDialogRanks() {
	st := &h.model.PinDialog
	if !st.Open {
		return
	}
	lines := make([]string, len(h.model.PinnedItems))
	for i, it := range h.model.PinnedItems {
		lines[i] = it.Path
	}
	st.Ranked, st.MatchRanges = h.host.SyncFilteredListRanks(lines, st.Query, len(h.model.PinnedItems), h.host.Config().Filter.CaseInsensitive)
	h.host.ClampFilteredListSelection(&st.Selected, len(st.Ranked))
	dialog.EnsurePinListScroll(st, h.listRows())
}

func (h *Handler) queryWidth() int {
	termW, termH := h.screen.Size()
	return max(dlg.InputTextWidth(termW, termH, h.DialogView(), dialog.PinFilter), 1)
}

// selectedItem resolves the Pin dialog's current selection to its index into PinnedItems
// and the item itself. False on an out-of-range selection.
func (h *Handler) selectedItem() (idx int, item ui.PinnedItem, ok bool) {
	st := &h.model.PinDialog
	if st.Selected < 0 || st.Selected >= len(st.Ranked) {
		return 0, ui.PinnedItem{}, false
	}
	idx = st.Ranked[st.Selected]
	if idx < 0 || idx >= len(h.model.PinnedItems) {
		return 0, ui.PinnedItem{}, false
	}
	return idx, h.model.PinnedItems[idx], true
}

// OpenSelected points panelID at the selected pin (cd into a directory; cd into a file's
// parent and highlight it), leaving the dialog open — mirrors find's navigateFindEntryToPanel.
// Returns true on success, false on an out-of-range selection or a navigation error (mirrors
// History's error handling: on error, report it and leave the dialog open).
func (h *Handler) OpenSelected(panelID int) bool {
	_, item, ok := h.selectedItem()
	if !ok {
		return false
	}
	name, err := host.NavigatePanelToEntry(h.host, panelID, item.Path, item.IsDir)
	if err != nil {
		h.host.SetErrorMessage("Pin", err)
		return false
	}
	h.host.PanelByID(panelID).EnsureCursorVisible(h.host.PanelViewportRows(panelID))
	host.ReportOpenedInPanel(h.host, name, panelID)
	return true
}

// ActivateSelection opens the selected pin in the currently-active panel (read live at call
// time, not stored at dialog-open time — Pin is opened globally, not per-panel) and closes
// the dialog on success only.
func (h *Handler) ActivateSelection() {
	if h.OpenSelected(h.model.FocusedPanelID()) {
		h.CloseDialog()
	}
}

// ToggleSelectionAndAdvance adds the highlighted pin to the focused panel's selection, or takes it
// out, and moves the cursor down. A missing pin can only be taken out.
func (h *Handler) ToggleSelectionAndAdvance() {
	_, item, ok := h.selectedItem()
	if !ok {
		return
	}
	p := h.host.FocusedPanel()
	switch {
	case p.IsSelectedPath(item.Path):
		p.RemoveSelections([]string{item.Path})
	case item.PathMissing:
		h.host.SetTransientMessage("Selected path no longer exists", ui.MessageUrgencyWarn)
		return
	// The pin knows its type, so nothing is stat-ed here.
	case p.BulkAddSelections([]string{item.Path}, func(string) bool { return item.IsDir }):
		h.host.SetTransientMessage("Removed conflicting selections", ui.MessageUrgencyWarn)
	}
	st := &h.model.PinDialog
	if st.Selected < len(st.Ranked)-1 {
		st.Selected++
		dialog.EnsurePinListScroll(st, h.listRows())
	}
}

// RemoveSelected unpins the selected item (F8).
func (h *Handler) RemoveSelected() {
	idx, removed, ok := h.selectedItem()
	if !ok {
		return
	}
	h.model.PinnedItems = append(h.model.PinnedItems[:idx], h.model.PinnedItems[idx+1:]...)
	h.SyncDialogRanks()
	h.host.SetTransientMessage(fmt.Sprintf("Unpinned %s", pathloc.Base(removed.Path)), ui.MessageUrgencyInfo)
}

// RemovePaths unpins every item whose path is in missing (keyed by path, so pins changed since
// the caller's scan are safe), re-ranks an open dialog and returns the removed paths.
func (h *Handler) RemovePaths(missing map[string]bool) (removed []string) {
	h.model.PinnedItems = slices.DeleteFunc(h.model.PinnedItems, func(it ui.PinnedItem) bool {
		gone := missing[it.Path]
		if gone {
			removed = append(removed, it.Path)
		}
		return gone
	})
	if len(removed) > 0 {
		h.SyncDialogRanks()
	}
	return removed
}

// RemoveAll unpins every item (Shift+F8) and closes the dialog. No-op if there are no pins.
func (h *Handler) RemoveAll() {
	count := len(h.model.PinnedItems)
	if count == 0 {
		return
	}
	h.model.PinnedItems = nil
	h.CloseDialog()
	h.host.SetTransientMessage(fmt.Sprintf("Unpinned all (%d)", count), ui.MessageUrgencyInfo)
}

// ViewSelected opens the highlighted pin in the fullscreen file viewer (F3): a directory
// selection shows a transient warning and leaves the dialog open. On success the Pin dialog
// is hidden (Open = false, not CloseDialog — its Query/Selected/ListScroll are preserved) and
// the fullscreen preview opens directly via h.preview; reopenAfterPreview is armed so
// ReopenAfterPreviewClose reopens the dialog, restored exactly, once the preview later
// closes. If opening the preview itself fails (e.g. terminal too small), there is no preview
// session to close later, so the dialog is restored immediately. Whether item.Path is actually
// previewable as text is checked asynchronously by the preview itself; a non-previewable file
// still opens the viewer, showing the reason inside the pane.
func (h *Handler) ViewSelected() {
	_, item, ok := h.selectedItem()
	if !ok {
		return
	}
	if item.IsDir {
		h.host.SetTransientMessage("View: not a file", ui.MessageUrgencyWarn)
		return
	}
	st := &h.model.PinDialog
	st.Open = false
	if err := h.preview.OpenFullscreenFilePreviewAt(item.Path, false); err != nil {
		st.Open = true
		h.host.SetTransientMessage("View: "+err.Error(), ui.MessageUrgencyWarn)
		return
	}
	h.reopenAfterPreview = true
}

// ReopenAfterPreviewClose reopens the Pin dialog, restored exactly as it was, when the
// just-closed F3 preview was launched from there (ViewSelected); no-op otherwise.
func (h *Handler) ReopenAfterPreviewClose() {
	if !h.reopenAfterPreview {
		return
	}
	h.reopenAfterPreview = false
	h.model.PinDialog.Open = true
	dialog.EnsurePinListScroll(&h.model.PinDialog, h.listRows())
}

func (h *Handler) HandleDialogKey(event *tcell.EventKey) {
	if h.keysPinDialog != nil {
		if id, ok := h.keysPinDialog.Lookup(event); ok {
			switch id {
			case keymap.ActionPinView:
				h.ViewSelected()
				return
			case keymap.ActionOpenInPrimary:
				h.OpenSelected(h.model.FirstSlotPanel())
				return
			case keymap.ActionOpenInSecondary:
				h.OpenSelected(h.model.SecondSlotPanel())
				return
			case keymap.ActionPinRemove:
				h.RemoveSelected()
				return
			case keymap.ActionPinRemoveAll:
				h.RemoveAll()
				return
			}
		}
	}
	st := &h.model.PinDialog
	// Plain space is query text here, even though it is globally bound to select-toggle.
	if id, ok := h.keys.Lookup(event); ok && id == keymap.ActionPanelSelectToggle && !keymap.IsPlainPrintableRune(event) {
		h.ToggleSelectionAndAdvance()
		return
	}
	if ev, ok := dlg.HandleKey(h.DialogView(), &st.Focus, event); ok {
		h.ApplyDialogEvent(ev)
		return
	}
	if st.Focus != dialog.PinFilter {
		return
	}
	edit := scrollquery.NewEdit(&st.Query, &st.QueryCursor, &st.QueryScroll, h.queryWidth(), func() {
		h.SyncDialogRanks()
		st.Selected = 0
		dialog.EnsurePinListScroll(st, h.listRows())
	})
	scrollquery.HandleKey(h.keysDialogInput, event, true, edit)
}

// ApplyDialogEvent acts on a widget event of the Pin dialog (key or click).
func (h *Handler) ApplyDialogEvent(ev dlg.Event) {
	st := &h.model.PinDialog
	switch {
	case ev.Kind == dlg.EventCaret:
		st.QueryCursor = ev.Index
	case ev.Kind == dlg.EventListMove:
		st.Selected, st.ListScroll = ev.Index, ev.Offset
	case ev.ID == dlg.Cancel:
		h.CloseDialog()
	case ev.ID == dlg.OK || ev.ID == dialog.PinFilter: // Enter in the filter opens the selected pin
		h.ActivateSelection()
	}
}
