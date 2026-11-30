package app

import (
	"fmt"

	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/app/helpkeys"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/menu"
)

func (a *App) openLeaderMenu(kind ui.LeaderMenuKind, items []ui.LeaderMenuItem) {
	a.model.LeaderMenu = ui.LeaderMenuState{Open: true, Kind: kind, Items: items}
}

// leaderMenuDirectKey is the chord hint for a leader-menu row, or "" while hints are off. It reads
// the map that handles the key in the current context (the Find dialog's or the view's overlay,
// then the global map), so a view-only action shows the chord that really fires it.
func (a *App) leaderMenuDirectKey(actionID string) string {
	if !a.config.UI.LeaderMenuShowDirectKeys || a.keys == nil {
		return ""
	}
	overlay := a.viewOverlayKeys()
	if a.model.FindDialog.Open {
		overlay = a.keys.FindDialog
	}
	return keymap.MenuBindingLabelPreferOverlay(a.keys.Global, overlay, actionID)
}

func (a *App) refreshLeaderMenuDirectKeys() {
	st := &a.model.LeaderMenu
	if st.Kind == ui.LeaderMenuUser || st.Kind == ui.LeaderMenuCopy || len(st.Items) == 0 {
		return
	}
	actionIdx := 0
	for i := range st.Items {
		if st.Items[i].GroupTitle != "" {
			continue
		}
		directKey := ""
		if actionIdx < len(a.leaderMenuActions) {
			directKey = a.leaderMenuDirectKey(a.leaderMenuActions[actionIdx])
		}
		st.Items[i].DirectKey = directKey
		actionIdx++
	}
}

func (a *App) toggleLeaderMenuDirectKeys() {
	a.config.UI.LeaderMenuShowDirectKeys = !a.config.UI.LeaderMenuShowDirectKeys
	a.refreshLeaderMenuDirectKeys()
	msg := "Function menu: chord hints on"
	urgency := ui.MessageUrgencyInfo
	if !a.config.UI.LeaderMenuShowDirectKeys {
		msg = "Function menu: chord hints off"
	} else {
		w, h := a.screen.Size()
		if !ui.LeaderMenuShowDirectKeys(a.layoutForTerminalSize(w, h), a.model.LeaderMenu.Items) {
			msg += " (no room at this terminal size)"
		}
	}
	if err := a.persistPartial(map[string]interface{}{
		"ui": map[string]interface{}{
			"leader_menu_show_direct_keys": a.config.UI.LeaderMenuShowDirectKeys,
		},
	}); err != nil {
		msg = fmt.Sprintf("%s (config save failed: %v)", msg, err)
		urgency = ui.MessageUrgencyWarn
	}
	a.setTransientMessage(msg, urgency)
}

// openLeaderMenuStrip opens the bottom function menu when items fit; cancels an active quick filter first.
func (a *App) openLeaderMenuStrip(items []ui.LeaderMenuItem, kind ui.LeaderMenuKind, prefix string, onActivate func(int) bool) bool {
	if a.inQuickFilterUI() {
		a.cancelActiveQuickFilter()
	}
	w, h := a.screen.Size()
	layout := a.layoutForTerminalSize(w, h)
	if len(ui.LeaderMenuVisibleItems(layout, items)) == 0 {
		a.setTransientMessage(prefix+": terminal too small", ui.MessageUrgencyWarn)
		return false
	}
	a.leaderMenuOnActivate = onActivate
	a.openLeaderMenu(kind, items)
	a.leaderMenuHiddenWarning(items, prefix)
	a.clearTransientMessage()
	return true
}

// openLeaderMenuDispatch wires action IDs parallel to non-group menu rows and opens the strip.
// activate runs the chosen action; the browser's builtin/copy menus pass
// dispatchActionLikeKeyboardShortcut, while per-view menus (openViewLeaderMenu) pass
// activateHelpAction so the action runs through that view's own controller.
func (a *App) openLeaderMenuDispatch(items []ui.LeaderMenuItem, actions []string, kind ui.LeaderMenuKind, prefix string, activate func(actionID string) bool) {
	if len(actions) == 0 {
		a.setTransientMessage(prefix+": no entries configured", ui.MessageUrgencyWarn)
		return
	}
	a.leaderMenuActions = actions
	a.openLeaderMenuStrip(items, kind, prefix, func(i int) bool {
		if i < 0 || i >= len(actions) {
			return false
		}
		return activate(actions[i])
	})
}

// leaderMenuOpen reports whether the strip is open showing kind.
func (a *App) leaderMenuOpen(kind ui.LeaderMenuKind) bool {
	st := a.model.LeaderMenu
	return st.Open && st.Kind == kind
}

// leaderMenuToggleAction is the action that opens each menu kind; pressing it again closes it.
var leaderMenuToggleAction = map[ui.LeaderMenuKind]string{
	ui.LeaderMenuBuiltin:     keymap.ActionAppLeaderMenu,
	ui.LeaderMenuUser:        keymap.ActionAppUserMenu,
	ui.LeaderMenuCopy:        keymap.ActionAppCopyMenu,
	ui.LeaderMenuPreview:     keymap.ActionPreviewMenu,
	ui.LeaderMenuGitFilter:   keymap.ActionPanelGitFilterMenu,
	ui.LeaderMenuFolderColor: keymap.ActionPanelFolderColorMenu,
	ui.LeaderMenuFileIndex:   keymap.ActionFileIndexMenu,
}

func (a *App) toggleBuiltinLeaderMenu() {
	if a.leaderMenuOpen(ui.LeaderMenuBuiltin) {
		a.closeLeaderMenu()
		return
	}
	if a.model.ViewMode == ui.ViewBrowser {
		a.openBuiltinLeaderMenu()
		return
	}
	a.openViewLeaderMenu()
}

func (a *App) openBuiltinLeaderMenu() {
	if a.model.ViewMode != ui.ViewBrowser {
		return
	}
	if a.keys == nil {
		return
	}
	prefix := "Function menu"
	entries := a.keys.LeaderMenuEntries()
	if a.stripFilterFocused() {
		prefix = "Selected menu"
		entries = a.keys.LeaderMenuEntriesForView(keymap.HelpSelectedStrip)
	}
	if len(entries) == 0 {
		a.setTransientMessage(prefix+": no entries configured", ui.MessageUrgencyWarn)
		return
	}
	items, actions := a.buildLeaderMenuItems(entries)
	a.openLeaderMenuDispatch(items, actions, ui.LeaderMenuBuiltin, prefix, a.dispatchActionLikeKeyboardShortcut)
}

// openFindLeaderMenu opens the `:` leader menu scoped to the find dialog.
func (a *App) openFindLeaderMenu() {
	if a.keys == nil {
		return
	}
	entries := a.keys.LeaderMenuEntriesForView(keymap.HelpFindDialog)
	if len(entries) == 0 {
		a.setTransientMessage("Find menu: no entries configured", ui.MessageUrgencyWarn)
		return
	}
	items, actions := a.buildLeaderMenuItems(entries)
	a.openLeaderMenuDispatch(items, actions, ui.LeaderMenuBuiltin, "Find menu", func(id string) bool {
		if a.findCtrl.RunAction(id) {
			return false
		}
		return a.dispatchActionLikeKeyboardShortcut(id)
	})
}

// openViewLeaderMenu opens the `:` leader menu scoped to the current auxiliary view's own
// actions (Compare, Dedup, Jobs, Commands, Messages), built from
// keymap.Bundle.LeaderMenuEntriesForView. Activation reuses activateHelpAction — the same
// per-view dispatch the F1 help dialog uses — so entries run through that view's own
// controller instead of the browser-only dispatchActionLikeKeyboardShortcut.
func (a *App) openViewLeaderMenu() {
	if a.keys == nil {
		return
	}
	hc := a.helpContextFor(a.model.ViewMode)
	prefix := hc.menuTitle
	if prefix == "" {
		return
	}
	vm := helpkeys.ViewMask(a.model.ViewMode)
	entries := a.keys.LeaderMenuEntriesForView(vm)
	if len(entries) == 0 {
		a.setTransientMessage(prefix+": no entries configured", ui.MessageUrgencyWarn)
		return
	}
	items, actions := a.buildLeaderMenuItems(entries)
	if a.model.ViewMode == ui.ViewJobs {
		applyJobActionsToLeaderMenu(items, actions, a.jobsCtrl.SelectedJobActions())
	}
	if a.model.ViewMode == ui.ViewDedup && !a.model.DedupView.HasPotential {
		dimLeaderMenuAction(items, actions, keymap.ActionDedupHashPotential)
	}
	if a.model.ViewMode == ui.ViewUnique && len(a.model.UniqueView.ToHash) == 0 {
		dimLeaderMenuAction(items, actions, keymap.ActionUniqueHashUnverified)
	}
	a.openLeaderMenuDispatch(items, actions, ui.LeaderMenuBuiltin, prefix, a.activateHelpAction)
}

// applyJobActionsToLeaderMenu dims the jobs leader-menu entries whose action does not apply to
// the selected job (the same menu.JobActions the footer filters by) and relabels Resume as Retry
// on a retryable job. Dimmed entries stay activatable; their handlers explain why they did nothing.
// actions is parallel to the non-group rows of items, as buildLeaderMenuItems returns them.
func applyJobActionsToLeaderMenu(items []ui.LeaderMenuItem, actions []string, avail menu.JobActions) {
	ai := 0
	for i := range items {
		if items[i].GroupTitle != "" {
			continue
		}
		id := actions[ai]
		ai++
		items[i].Disabled = !avail.Allows(id)
		if id == keymap.ActionJobsResume && avail.Retry {
			items[i].Label = "Retry job"
		}
	}
}

// dimLeaderMenuAction dims the entry for action id (still activatable). actions is parallel to
// the non-group rows of items, as buildLeaderMenuItems returns them.
func dimLeaderMenuAction(items []ui.LeaderMenuItem, actions []string, id string) {
	ai := 0
	for i := range items {
		if items[i].GroupTitle != "" {
			continue
		}
		if actions[ai] == id {
			items[i].Disabled = true
		}
		ai++
	}
}

// buildLeaderMenuItems converts leader-menu entries into UI items plus their parallel action-ID
// slice, resolving each non-group entry's direct-key hint. Shared by
// openBuiltinLeaderMenu and openViewLeaderMenu, which differ only in their entries source.
func (a *App) buildLeaderMenuItems(entries []keymap.LeaderMenuEntry) ([]ui.LeaderMenuItem, []string) {
	var items []ui.LeaderMenuItem
	var actions []string
	for _, e := range entries {
		if e.GroupTitle != "" {
			items = append(items, ui.LeaderMenuItem{GroupTitle: e.GroupTitle, GroupColumn: e.GroupColumn})
			continue
		}
		label := e.Label
		if icon := a.styles.IconLeaderMenuScreen(); e.Bottom && icon != 0 {
			label += " " + string(icon)
		}
		items = append(items, ui.LeaderMenuItem{
			Key:         e.Key,
			Label:       label,
			GroupColumn: e.GroupColumn,
			Bottom:      e.Bottom,
			DirectKey:   a.leaderMenuDirectKey(e.ActionID),
		})
		actions = append(actions, e.ActionID)
	}
	return items, actions
}

// dispatchLeaderLetterDirectFire fires the current auxiliary view's own leader-menu action bound
// to event's rune directly, without opening the `:` menu, when vi-motion mode is on — the same
// mechanism the browser already uses (see input.go's InputModeNormal handling), scoped per view
// via keymap.Bundle.ActionForLeaderKeyInView so cross-view letter reuse (e.g. Compare's `c` =
// Close vs. Dedup's `c` = Collapse) stays unambiguous. Returns false (no-op) when vi-motion mode
// is off, event isn't a plain letter, or no action in this view's leader menu is bound to it.
func (a *App) dispatchLeaderLetterDirectFire(event *tcell.EventKey) bool {
	if !a.model.ViMotionMode || !keymap.IsPlainPrintableRune(event) {
		return false
	}
	actionID, ok := a.keys.ActionForLeaderKeyInView(event.Rune(), helpkeys.ViewMask(a.model.ViewMode))
	if !ok {
		return false
	}
	a.activateHelpAction(actionID)
	return true
}

// viMotionToggleKey flips vi-motion when event is [main]'s panel.vi-motion-toggle key and
// [ui] vi_motion is on. Views call it before their own key dispatch so the global toggle works there.
func (a *App) viMotionToggleKey(event *tcell.EventKey) bool {
	if !a.config.UI.ViMotion {
		return false
	}
	if id, ok := a.keys.Global.Lookup(event); !ok || id != keymap.ActionPanelViMotionToggle {
		return false
	}
	a.toggleViMotion()
	return true
}

// toggleViMotion flips vi-motion mode; a no-op when [ui] vi_motion is off.
func (a *App) toggleViMotion() {
	if a.config.UI.ViMotion {
		a.model.ViMotionMode = !a.model.ViMotionMode
	}
}

// dispatchAuxiliaryViewCommonKeys handles the key/action set shared by every auxiliary view's key
// handler (Compare, Dedup, Messages): app quit, quit-immediate, F9 menu, leader-menu toggle,
// vi-motion leader-letter direct-fire, and F-key menu shortcuts. Returns handled=true when event
// was fully handled here, in which case the caller should return result immediately; otherwise the
// caller continues with its own view-specific dispatch.
func (a *App) dispatchAuxiliaryViewCommonKeys(event *tcell.EventKey, nextAction string) (result, handled bool) {
	if nextAction == keymap.ActionAppQuit {
		return a.handleQuit(), true
	}
	if nextAction == keymap.ActionAppQuitImmediate {
		return a.handleQuitImmediate(), true
	}
	if nextAction == keymap.ActionAppOpenMenu {
		a.openMenu()
		return false, true
	}
	if nextAction == keymap.ActionAppLeaderMenu {
		a.toggleBuiltinLeaderMenu()
		return false, true
	}
	if nextAction == keymap.ActionAppCopyMenu {
		a.toggleCopyMenu()
		return false, true
	}
	if a.dispatchLeaderLetterDirectFire(event) {
		return false, true
	}
	// A view-overlay binding (e.g. compare.filter-dialog on M-f) beats the Alt+letter menu
	// mnemonic, just as any bound action does in the browser view.
	if globalID, _ := a.keys.Global.Lookup(event); nextAction == globalID && a.tryOpenMenuByShortcut(event) {
		return false, true
	}
	return false, false
}

// closeLeaderMenu dismisses the strip of any kind, including the user menu's submenu stack.
func (a *App) closeLeaderMenu() {
	a.userMenuStack = nil
	a.resetLeaderMenu()
}

// resetLeaderMenu clears the strip but keeps userMenuStack, so an activation can push a submenu.
func (a *App) resetLeaderMenu() {
	a.model.LeaderMenu = ui.LeaderMenuState{}
	a.leaderMenuOnActivate = nil
	a.leaderMenuActions = nil
}

func (a *App) activateLeaderMenu(i int) bool {
	onActivate := a.leaderMenuOnActivate
	a.resetLeaderMenu()
	if onActivate != nil {
		return onActivate(i)
	}
	return false
}

func (a *App) handleLeaderMenuKey(event *tcell.EventKey) bool {
	if a.model.LeaderMenu.Kind == ui.LeaderMenuUser && a.keys.UserMenu != nil {
		if id, ok := a.keys.UserMenu.Lookup(event); ok && id == keymap.ActionEditConfig {
			a.editUserMenuConfigFromDialog()
			return false
		}
	}
	st := &a.model.LeaderMenu
	if len(st.Items) == 0 {
		a.closeLeaderMenu()
		return false
	}

	backNav := st.Kind == ui.LeaderMenuUser || st.Kind == ui.LeaderMenuCopy
	if backNav && a.model.ViMotionMode {
		// An entry bound to h/j/k/l keeps its key; otherwise h acts as Left (usermenu.back).
		if _, isEntry := ui.LeaderMenuIndexForKey(st.Items, event.Rune()); !isEntry {
			event = keymap.RemapViMotionKey(event)
		}
	}

	// usermenu.back returns from the copy git submenu to the copy menu and closes the copy menu itself.
	if backNav && a.keys.UserMenu != nil {
		if id, ok := a.keys.UserMenu.Lookup(event); ok && id == keymap.ActionUserMenuBack {
			if st.CopyGit {
				a.toggleCopyMenu()
				return false
			}
			n := len(a.userMenuStack)
			if n == 0 || st.Kind == ui.LeaderMenuCopy {
				a.closeLeaderMenu()
				return false
			}
			parent := a.userMenuStack[n-1]
			a.userMenuStack = a.userMenuStack[:n-1]
			a.openUserMenuLevel(parent)
			return false
		}
	}

	switch event.Key() {
	case tcell.KeyEsc:
		a.closeLeaderMenu()
		return false
	case tcell.KeyF3:
		if st.Kind != ui.LeaderMenuUser && st.Kind != ui.LeaderMenuCopy {
			a.toggleLeaderMenuDirectKeys()
		}
		return false
	case tcell.KeyRune:
		if event.Modifiers()&(tcell.ModAlt|tcell.ModCtrl|tcell.ModMeta) == 0 {
			if i, ok := ui.LeaderMenuIndexForKey(st.Items, event.Rune()); ok {
				return a.activateLeaderMenu(i)
			}
		}
		return false
	default:
		return false
	}
}

func (a *App) leaderMenuHiddenWarning(items []ui.LeaderMenuItem, prefix string) {
	w, h := a.screen.Size()
	layout := a.layoutForTerminalSize(w, h)
	if hidden := ui.LeaderMenuHiddenActionCount(layout, items); hidden > 0 {
		a.setTransientMessage(fmt.Sprintf("%s: %d entries hidden (terminal too small)", prefix, hidden), ui.MessageUrgencyWarn)
	}
}
