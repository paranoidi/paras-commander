package commands

import (
	"syscall"

	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/menu"
)

// AppendEntry appends entry to CommandsList and returns its index. Used both internally
// (run-for-each batches) and by run_executable.go/user_menu.go in internal/app for
// file-execute and user-menu command rows.
func (h *Handler) AppendEntry(entry ui.CommandRunEntry) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	idx := len(h.model.CommandsList)
	h.model.CommandsList = append(h.model.CommandsList, entry)
	return idx
}

// PatchEntry mutates the CommandsList row at idx under lock. No-op when idx is out of range.
func (h *Handler) PatchEntry(idx int, fn func(*ui.CommandRunEntry)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if idx < 0 || idx >= len(h.model.CommandsList) {
		return
	}
	fn(&h.model.CommandsList[idx])
}

func (h *Handler) markCommandsCanceled(fromIdx, count int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	list := h.model.CommandsList
	for j := 0; j < count && fromIdx+j < len(list); j++ {
		e := &list[fromIdx+j]
		if e.Phase == ui.CommandRunDone {
			continue
		}
		e.Phase = ui.CommandRunDone
		e.ExitCode = -1
		if e.ErrorMsg == "" {
			e.ErrorMsg = "Canceled"
		}
	}
}

// Len returns the number of CommandsList rows.
func (h *Handler) Len() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.model.CommandsList)
}

// ToggleView opens the Commands view, or closes it if already active.
func (h *Handler) ToggleView() {
	if h.model.ViewMode == ui.ViewCommands {
		h.CloseView()
		return
	}
	h.OpenView()
}

// OpenView switches to the Commands view.
func (h *Handler) OpenView() {
	if h.model.ViewMode != ui.ViewCommands {
		h.model.CommandsView.Selected = max(0, h.Len()-1) // newest run, top of the list
	}
	h.model.ViewMode = ui.ViewCommands
	h.model.ActiveSubFocus = ui.SubFocusFileList
	h.model.MenuDefinitions = menu.CommandsDefinitions(h.keys, h.keysCommands)
	h.model.Menu.ActiveMenu = menu.DefaultIndexCommands()
	if h.model.CommandsView.FocusPane < 0 || h.model.CommandsView.FocusPane > 2 {
		h.model.CommandsView.FocusPane = 0
	}
	h.EnsureSelectionVisible()
}

// OpenViewAt switches to the Commands view with row idx selected, focused, and scrolled into
// view (used when a new command row starts running and should come into focus).
func (h *Handler) OpenViewAt(idx int) {
	h.OpenView()
	h.model.CommandsView.Selected = idx
	h.model.CommandsView.FocusPane = 0
	h.model.CommandsView.ListScroll = 0
	h.resetStreamScroll()
	h.EnsureSelectionVisible()
}

// resetStreamScroll returns both stream panes to following the tail.
func (h *Handler) resetStreamScroll() {
	cv := &h.model.CommandsView
	cv.StdoutScroll, cv.StderrScroll = 0, 0
	cv.StdoutDetached, cv.StderrDetached = false, false
}

// CloseView switches back to the browser view.
func (h *Handler) CloseView() {
	h.model.ViewMode = ui.ViewBrowser
	h.model.ActiveSubFocus = ui.SubFocusFileList
	h.model.MenuDefinitions = h.host.BrowserMenuDefinitions()
	h.model.Menu.ActiveMenu = menu.DefaultIndex()
	h.model.CommandsView = ui.CommandsViewState{}
}

// EnsureSelectionVisible scrolls the Commands-view list so the selected row is on-screen.
func (h *Handler) EnsureSelectionVisible() {
	width, height := h.screen.Size()
	layout := h.host.LayoutForTerminalSize(width, height)
	visible := 0
	if !layout.TooSmall {
		visible = ui.JobsPanelContentRows(layout.Primary) // must match drawCommandsListPanel
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	h.model.CommandsView.EnsureSelectionVisible(h.model.CommandsList, visible)
}

// TryDispatch handles Commands-view action IDs. Returns true when actionID was consumed.
func (h *Handler) TryDispatch(actionID string) bool {
	switch actionID {
	case keymap.ActionCommandsOpen:
		h.ToggleView()
		return true
	case keymap.ActionCommandsClose:
		if h.model.ViewMode == ui.ViewCommands {
			h.CloseView()
		}
		return true
	case keymap.ActionCommandsTerminate:
		if h.model.ViewMode == ui.ViewCommands {
			h.terminateSelectedCommand()
		}
		return true
	case keymap.ActionCommandsKill:
		if h.model.ViewMode == ui.ViewCommands {
			h.killSelectedCommand()
		}
		return true
	default:
		return false
	}
}

func (h *Handler) selectedRunningCommandRow() (int, bool) {
	idx := h.model.CommandsView.Selected
	h.mu.RLock()
	defer h.mu.RUnlock()
	if idx < 0 || idx >= len(h.model.CommandsList) {
		return 0, false
	}
	if h.model.CommandsList[idx].Phase != ui.CommandRunRunning {
		return 0, false
	}
	return idx, true
}

func (h *Handler) terminateSelectedCommand() {
	idx, ok := h.selectedRunningCommandRow()
	if !ok {
		h.host.SetTransientMessage("Could not terminate command", ui.MessageUrgencyWarn)
		return
	}
	if h.closeSelectedPTYRow(idx) {
		return
	}
	if !h.signalCommandRow(idx, syscall.SIGTERM) {
		h.host.SetTransientMessage("Could not terminate command", ui.MessageUrgencyWarn)
	}
}

func (h *Handler) killSelectedCommand() {
	idx, ok := h.selectedRunningCommandRow()
	if !ok {
		h.host.SetTransientMessage("Could not kill command", ui.MessageUrgencyWarn)
		return
	}
	if h.closeSelectedPTYRow(idx) {
		return
	}
	if !h.signalCommandRow(idx, syscall.SIGKILL) {
		h.host.SetTransientMessage("Could not kill command", ui.MessageUrgencyWarn)
	}
}

// closeSelectedPTYRow closes the live PTY session for row idx, when it is the one currently
// running interactively. Subshell.Close sends SIGHUP then SIGKILL after a short grace, same
// terminate-vs-kill collapsing the embedded shell panel already relies on. Returns false when
// idx isn't a live PTY row, so callers fall back to the ordinary os.Process signal path.
func (h *Handler) closeSelectedPTYRow(idx int) bool {
	sess := h.entryPTYByIndex(idx)
	if sess == nil {
		return false
	}
	_ = sess.sub.Close()
	return true
}

// MoveSelection moves the Commands-list cursor by delta rows on screen (negative = up, toward
// newer runs; clamped), scrolling into view and resetting stream panes to follow the tail
// when the row actually changes. Shared by raw arrow-key handling and help-dialog activation.
func (h *Handler) MoveSelection(delta int) {
	n := h.Len()
	if n == 0 {
		h.setSelection(0)
		return
	}
	row := max(0, min(n-1, ui.CommandsDisplayIndex(n, h.model.CommandsView.Selected)+delta))
	h.setSelection(ui.CommandsDisplayIndex(n, row))
}

// SelectEdge moves the Commands-list cursor to the top (toEnd=false) or bottom (toEnd=true)
// row on screen.
func (h *Handler) SelectEdge(toEnd bool) {
	n := h.Len()
	row := 0
	if toEnd {
		row = max(0, n-1)
	}
	h.setSelection(ui.CommandsDisplayIndex(n, row))
}

// FocusListRow focuses the Commands list and moves its cursor to entry sel (a mouse click).
func (h *Handler) FocusListRow(sel int) {
	h.model.CommandsView.FocusPane = 0
	h.setSelection(sel)
}

func (h *Handler) setSelection(sel int) {
	beforeSel := h.model.CommandsView.Selected
	h.model.CommandsView.Selected = sel
	if beforeSel != sel {
		h.resetStreamScroll()
	}
	h.EnsureSelectionVisible()
}

// HandleViewKey handles key events while the Commands view is active. The bool return mirrors
// input.go's quit convention for view key handlers.
func (h *Handler) HandleViewKey(event *tcell.EventKey) bool {
	h.clampFocusPane()
	switch event.Key() {
	case tcell.KeyEsc:
		h.CloseView()
		return false
	case tcell.KeyTab:
		n := h.focusPaneCount()
		h.model.CommandsView.FocusPane = (h.model.CommandsView.FocusPane + 1) % n
		return false
	case tcell.KeyBacktab:
		n := h.focusPaneCount()
		h.model.CommandsView.FocusPane = (h.model.CommandsView.FocusPane + n - 1) % n
		return false
	}

	if h.model.ViMotionMode {
		event = keymap.RemapViMotionKey(event)
	}

	nextAction := h.host.ActionFromKeyEvent(event)
	if nextAction == keymap.ActionAppQuit {
		return h.host.HandleQuit()
	}
	if nextAction == keymap.ActionAppQuitImmediate {
		return h.host.HandleQuitImmediate()
	}
	if nextAction == keymap.ActionAppOpenMenu {
		h.host.OpenMenu()
		return false
	}
	if nextAction == keymap.ActionAppLeaderMenu {
		h.host.ToggleLeaderMenu()
		return false
	}
	// Note: 'k' is Kill's leader letter (ActionCommandsKill), but with vi-motion mode on, the
	// remap above already turned a bare 'k' into KeyUp before this point, so it never reaches
	// DispatchLeaderLetter as a rune — Kill stays reachable via the `:` menu, F9 menu, and its
	// S-F8 chord.
	if h.host.DispatchLeaderLetter(event) {
		return false
	}
	if event.Key() == tcell.KeyRune && keymap.AltLetterModifiers(event.Modifiers()) {
		if h.host.OpenMenuByShortcut(tcellshim.EventRune(event)) {
			return false
		}
	}
	if nextAction != "" && h.TryDispatch(nextAction) {
		return false
	}
	if nextAction != "" && h.host.TryDispatchAuxiliaryScreens(nextAction) {
		return false
	}
	if nextAction == keymap.ActionPanelExternalBrowser || nextAction == keymap.ActionPanelViMotionToggle {
		h.host.Dispatch(nextAction)
		return false
	}
	if nextAction == "" && h.model.CommandsView.FocusPane == 0 && keymap.IsPlainPrintableRune(event) {
		h.AppendFilterRune(tcellshim.EventRune(event))
		return false
	}

	fp := h.model.CommandsView.FocusPane
	switch fp {
	case 0:
		switch event.Key() {
		case tcell.KeyUp:
			h.MoveSelection(-1)
		case tcell.KeyDown:
			h.MoveSelection(1)
		case tcell.KeyPgUp:
			h.MoveSelection(-5)
		case tcell.KeyPgDn:
			h.MoveSelection(5)
		case tcell.KeyHome:
			h.SelectEdge(false)
		case tcell.KeyEnd:
			h.SelectEdge(true)
		}
	case 1:
		maxOut, _ := h.maxStreamScroll()
		cv := &h.model.CommandsView
		h.scrollPane(&cv.StdoutScroll, &cv.StdoutDetached, maxOut, event.Key())
	case 2:
		_, maxErr := h.maxStreamScroll()
		cv := &h.model.CommandsView
		h.scrollPane(&cv.StderrScroll, &cv.StderrDetached, maxErr, event.Key())
	}
	return false
}

// scrollPane applies an Up/Down/PgUp/PgDn/Home/End key to a scroll offset clamped to
// [0, maxScroll], collapsing the identical stdout/stderr pane scroll switches in HandleViewKey.
// A followed pane (not detached) starts from the bottom; ending at the bottom re-follows.
func (h *Handler) scrollPane(scroll *int, detached *bool, maxScroll int, key tcell.Key) {
	if !*detached {
		*scroll = maxScroll
	}
	*scroll = min(*scroll, maxScroll)
	switch key {
	case tcell.KeyUp:
		*scroll = max(0, *scroll-1)
	case tcell.KeyDown:
		*scroll = min(maxScroll, *scroll+1)
	case tcell.KeyPgUp:
		*scroll = max(0, *scroll-5)
	case tcell.KeyPgDn:
		*scroll = min(maxScroll, *scroll+5)
	case tcell.KeyHome:
		*scroll = 0
	case tcell.KeyEnd:
		*scroll = maxScroll
	default:
		return
	}
	*detached = *scroll < maxScroll
}

func (h *Handler) clampFocusPane() {
	maxP := h.focusPaneCount() - 1
	if h.model.CommandsView.FocusPane > maxP {
		h.model.CommandsView.FocusPane = maxP
	}
}

func (h *Handler) focusPaneCount() int {
	width, height := h.screen.Size()
	layout := h.host.LayoutForTerminalSize(width, height)
	if layout.TooSmall {
		return 2
	}
	_, stderrRect := ui.SplitJobsSecondaryColumnFlexTop(layout.Secondary, 8)
	if stderrRect.Height == 0 {
		return 2
	}
	return 3
}

func (h *Handler) selectedCommandEntry() ui.CommandRunEntry {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.model.CommandsView.Selected >= 0 && h.model.CommandsView.Selected < len(h.model.CommandsList) {
		return h.model.CommandsList[h.model.CommandsView.Selected]
	}
	return ui.CommandRunEntry{}
}

// maxStreamScroll returns the max scroll of the stdout and stderr panes of the selected row.
func (h *Handler) maxStreamScroll() (stdoutMax, stderrMax int) {
	width, height := h.screen.Size()
	layout := h.host.LayoutForTerminalSize(width, height)
	if layout.TooSmall {
		return 0, 0
	}
	return ui.CommandsStreamMaxScroll(layout.Secondary, h.selectedCommandEntry())
}
