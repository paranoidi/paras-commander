package app

import (
	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/menu"
)

func (a *App) toggleMessagesView() {
	if a.model.ViewMode == ui.ViewMessages {
		a.closeMessagesView()
		return
	}
	a.openMessagesView()
}

func (a *App) openMessagesView() {
	a.model.ViewMode = ui.ViewMessages
	a.model.ActiveSubFocus = ui.SubFocusFileList
	a.model.MenuDefinitions = menu.MessagesDefinitions(a.keys.Global, a.keys.Messages)
	a.model.Menu.ActiveMenu = menu.DefaultIndexMessages()
	a.model.MessagesView.Selected = 0
	a.model.MessagesView.ListScroll = 0
	a.ensureMessagesViewSelectionVisible()
}

func (a *App) clearMessageLog() {
	a.model.MessageLog = nil
	a.model.MessagesView = ui.MessagesViewState{}
	a.clearTransientMessage()
}

func (a *App) closeMessagesView() {
	a.model.ViewMode = ui.ViewBrowser
	a.model.ActiveSubFocus = ui.SubFocusFileList
	a.model.MenuDefinitions = a.browserMenuDefinitions()
	a.model.Menu.ActiveMenu = menu.DefaultIndex()
	a.model.MessagesView = ui.MessagesViewState{}
}

func (a *App) ensureMessagesViewSelectionVisible() {
	n := len(a.model.MessageLog)
	width, height := a.screen.Size()
	layout := a.layoutForTerminalSize(width, height)
	if layout.TooSmall {
		a.model.MessagesView.EnsureSelectionVisible(n, 0)
		return
	}
	rect := ui.MergeTwinPanelRects(layout.Primary, layout.Secondary, a.effectivePaneSplitOrientation())
	visible := ui.PanelListRows(rect)
	a.model.MessagesView.EnsureSelectionVisible(n, visible)
}

func (a *App) tryDispatchMessages(actionID string) bool {
	switch actionID {
	case keymap.ActionMessagesOpen:
		a.toggleMessagesView()
		return true
	case keymap.ActionMessagesClose:
		if a.model.ViewMode == ui.ViewMessages {
			a.closeMessagesView()
		}
		return true
	case keymap.ActionMessagesClear:
		a.clearMessageLog()
		return true
	case keymap.ActionMessagesCopy:
		if a.model.ViewMode == ui.ViewMessages {
			a.copySelectedMessage()
		}
		return true
	default:
		return false
	}
}

// moveMessagesSelection moves the Messages-list cursor by steps logical messages (negative
// moves up), skipping continuation rows via ui.AdjacentMessageLogIndex. Shared by the raw
// arrow-key handling below and by help-dialog activation.
func (a *App) moveMessagesSelection(steps int) {
	log := a.model.MessageLog
	dir, n := 1, steps
	if steps < 0 {
		dir, n = -1, -steps
	}
	sel := a.model.MessagesView.Selected
	for range n {
		next := ui.AdjacentMessageLogIndex(log, sel, dir)
		if next == sel {
			break
		}
		sel = next
	}
	a.model.MessagesView.Selected = sel
	a.ensureMessagesViewSelectionVisible()
}

// selectMessage moves the Messages-list cursor to the logical message at idx.
func (a *App) selectMessage(idx int) {
	a.model.MessagesView.Selected = idx
	a.ensureMessagesViewSelectionVisible()
}

// copySelectedMessage copies the selected message's whole text to the clipboard
// (messages.copy). The selection stays on that message although the toast is logged above it
// (appendMessageLogLines would otherwise move a top selection onto the toast).
func (a *App) copySelectedMessage() {
	idx := a.model.MessagesView.Selected
	if idx < 0 || idx >= len(a.model.MessageLog) {
		return
	}
	text := a.model.MessageLog[idx].Full
	if text == "" {
		text = a.model.MessageLog[idx].Text
	}
	a.setClipboard(text, "Copied message to clipboard")
	shift := ui.AdjacentMessageLogIndex(a.model.MessageLog, 0, 1) // rows of the one logged toast
	a.selectMessage(min(idx+shift, len(a.model.MessageLog)-1))
}

// selectMessagesEdge moves the Messages-list cursor to the first (toEnd=false) or last
// (toEnd=true) logical message.
func (a *App) selectMessagesEdge(toEnd bool) {
	log := a.model.MessageLog
	if toEnd {
		if len(log) > 0 {
			a.model.MessagesView.Selected = len(log) - 1
		}
	} else {
		a.model.MessagesView.Selected = 0
	}
	a.ensureMessagesViewSelectionVisible()
}

func (a *App) handleMessagesViewKey(event *tcell.EventKey) bool {
	if a.viMotionToggleKey(event) {
		return false
	}
	if a.model.ViMotionMode {
		event = keymap.RemapViMotionKey(event)
	}
	switch event.Key() {
	case tcell.KeyEsc:
		a.closeMessagesView()
		return false
	}

	nextAction := a.actionFromKeyEvent(event)
	if result, handled := a.dispatchAuxiliaryViewCommonKeys(event, nextAction); handled {
		return result
	}
	if nextAction != "" && a.tryDispatchMessages(nextAction) {
		return false
	}
	if nextAction != "" && a.tryDispatchAuxiliaryScreens(nextAction) {
		return false
	}

	switch event.Key() {
	case tcell.KeyUp:
		a.moveMessagesSelection(-1)
	case tcell.KeyDown:
		a.moveMessagesSelection(1)
	case tcell.KeyPgUp:
		a.moveMessagesSelection(-5)
	case tcell.KeyPgDn:
		a.moveMessagesSelection(5)
	case tcell.KeyHome:
		a.selectMessagesEdge(false)
	case tcell.KeyEnd:
		a.selectMessagesEdge(true)
	}
	return false
}
