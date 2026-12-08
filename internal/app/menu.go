package app

import (
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/menu"
)

func firstSelectableMenuItem(menuDefinition menu.Definition) int {
	for index, item := range menuDefinition.Items {
		if !item.Separator {
			return index
		}
	}
	return 0
}

func wrap(value, count int) int {
	if count <= 0 {
		return 0
	}
	value %= count
	if value < 0 {
		value += count
	}
	return value
}

func (a *App) handleMenuKey(event *tcell.EventKey) bool {
	switch event.Key() {
	case tcell.KeyEsc, tcell.KeyCtrlLeftSq:
		if a.model.Menu.PulldownOpen {
			a.model.Menu.PulldownOpen = false
		} else {
			a.closeMenu()
		}
	case tcell.KeyF9:
		a.closeMenu()
	case tcell.KeyLeft:
		a.moveMenu(-1)
	case tcell.KeyRight:
		a.moveMenu(1)
	case tcell.KeyUp:
		if a.model.Menu.PulldownOpen {
			// Up from first selectable item closes pulldown, stays on same menu.
			menus := menu.ActiveDefinitions(a.model.MenuDefinitions)
			if a.model.Menu.ActiveMenu >= 0 && a.model.Menu.ActiveMenu < len(menus) {
				firstIdx := firstSelectableMenuItem(menus[a.model.Menu.ActiveMenu])
				if a.model.Menu.SelectedItem == firstIdx {
					a.model.Menu.PulldownOpen = false
					break
				}
			}
			a.moveMenuItem(-1)
		}
	case tcell.KeyDown:
		if a.model.Menu.PulldownOpen {
			a.moveMenuItem(1)
		} else {
			a.model.Menu.PulldownOpen = true
			a.model.Menu.SelectedItem = firstSelectableMenuItem(menu.ActiveDefinitions(a.model.MenuDefinitions)[a.model.Menu.ActiveMenu])
		}
	case tcell.KeyEnter:
		if a.model.Menu.PulldownOpen {
			return a.activateMenuItem()
		}
		a.model.Menu.PulldownOpen = true
		a.model.Menu.SelectedItem = firstSelectableMenuItem(menu.ActiveDefinitions(a.model.MenuDefinitions)[a.model.Menu.ActiveMenu])
	case tcell.KeyRune:
		if event.Modifiers() == tcell.ModNone && tcellshim.EventRune(event) == '\x1b' {
			if a.model.Menu.PulldownOpen {
				a.model.Menu.PulldownOpen = false
			} else {
				a.closeMenu()
			}
			break
		}
		if keymap.AltLetterModifiers(event.Modifiers()) {
			if a.selectTopMenuShortcut(tcellshim.EventRune(event)) {
				a.model.Menu.PulldownOpen = true
				break
			}
		}
		if a.model.Menu.PulldownOpen {
			// Pulldown open: plain letters activate pulldown item shortcuts only.
			if a.selectMenuShortcut(tcellshim.EventRune(event)) {
				return a.activateMenuItem()
			}
		} else {
			// Menu bar active (no pulldown): plain letters open the matching
			// top menu's pulldown. Pulldown item shortcuts are not active here.
			if a.openMenuByMenuBarLetter(tcellshim.EventRune(event)) {
				a.model.Menu.PulldownOpen = true
			}
		}
	}
	return false
}

func (a *App) openMenu() {
	if a.model.ViewMode == ui.ViewFilePreview {
		return
	}
	menus := menu.ActiveDefinitions(a.model.MenuDefinitions)
	if a.model.Menu.ActiveMenu < 0 || a.model.Menu.ActiveMenu >= len(menus) {
		a.model.Menu.ActiveMenu = menu.DefaultIndex()
	}
	a.model.Menu.Open = true
	a.model.Menu.PulldownOpen = false
	a.model.Menu.SelectedItem = 0
}

// openMenuByShortcut opens the top menu whose Alt+letter shortcut matches.
func (a *App) openMenuByShortcut(shortcut rune) bool {
	return a.openTopMenuByShortcut(shortcut, true)
}

// openMenuByMenuBarLetter opens the top menu whose letter matches while the menu bar is active.
func (a *App) openMenuByMenuBarLetter(shortcut rune) bool {
	return a.openTopMenuByShortcut(shortcut, false)
}

func (a *App) openTopMenuByShortcut(shortcut rune, alt bool) bool {
	if a.model.ViewMode == ui.ViewFilePreview {
		return false
	}
	menus := menu.ActiveDefinitions(a.model.MenuDefinitions)
	for index, def := range menus {
		if topMenuShortcutMatches(def, shortcut, alt) {
			a.openMenuAt(index)
			return true
		}
	}
	return false
}

func topMenuShortcutMatches(def menu.Definition, shortcut rune, alt bool) bool {
	if def.Shortcut == 0 || (alt && def.MenuBarOnly) {
		return false
	}
	return unicode.ToLower(def.Shortcut) == unicode.ToLower(shortcut)
}

// openMenuAt opens top menu index with its pulldown, on its first selectable item.
func (a *App) openMenuAt(index int) {
	menus := menu.ActiveDefinitions(a.model.MenuDefinitions)
	if index < 0 || index >= len(menus) {
		return
	}
	a.model.Menu.ActiveMenu = index
	a.model.Menu.Open = true
	a.model.Menu.PulldownOpen = true
	a.model.Menu.SelectedItem = firstSelectableMenuItem(menus[index])
}

func (a *App) closeMenu() {
	a.model.Menu.Open = false
	a.model.Menu.PulldownOpen = false
	a.model.Menu.SelectedItem = 0
}

func (a *App) moveMenu(delta int) {
	menus := menu.ActiveDefinitions(a.model.MenuDefinitions)
	if len(menus) == 0 {
		return
	}
	a.model.Menu.ActiveMenu = wrap(a.model.Menu.ActiveMenu+delta, len(menus))
	if a.model.Menu.PulldownOpen {
		a.model.Menu.SelectedItem = firstSelectableMenuItem(menus[a.model.Menu.ActiveMenu])
	} else {
		a.model.Menu.SelectedItem = 0
	}
}

func (a *App) moveMenuItem(delta int) {
	menus := menu.ActiveDefinitions(a.model.MenuDefinitions)
	if a.model.Menu.ActiveMenu < 0 || a.model.Menu.ActiveMenu >= len(menus) {
		return
	}
	count := len(menus[a.model.Menu.ActiveMenu].Items)
	if count == 0 {
		a.model.Menu.SelectedItem = 0
		return
	}
	next := a.model.Menu.SelectedItem
	for range count {
		next = wrap(next+delta, count)
		if !menus[a.model.Menu.ActiveMenu].Items[next].Separator {
			a.model.Menu.SelectedItem = next
			return
		}
	}
	a.model.Menu.SelectedItem = 0
}

func (a *App) activateMenuItem() bool {
	menus := menu.ActiveDefinitions(a.model.MenuDefinitions)
	if a.model.Menu.ActiveMenu < 0 || a.model.Menu.ActiveMenu >= len(menus) {
		a.closeMenu()
		return false
	}
	mbar := menus[a.model.Menu.ActiveMenu]
	items := mbar.Items
	if a.model.Menu.SelectedItem < 0 || a.model.Menu.SelectedItem >= len(items) || items[a.model.Menu.SelectedItem].Separator {
		a.closeMenu()
		return false
	}
	quit := a.activateMenuSelection(mbar, items[a.model.Menu.SelectedItem])
	a.closeMenu()
	return quit
}

func (a *App) activateMenuSelection(def menu.Definition, item menu.Item) bool {
	if def.PanelScope != menu.PanelScopeNone {
		a.activateScopedPanelMenu(a.visualPanelScope(def.PanelScope), item)
		return false
	}
	switch def.ID {
	case menu.TopCommand, menu.TopDisplay, menu.TopDev:
		a.dispatch(item.Action)
	case menu.TopFile:
		switch item.Action {
		case keymap.ActionAppQuit:
			return a.handleQuit()
		case keymap.ActionAppQuitImmediate:
			return a.handleQuitImmediate()
		case keymap.ActionPanelSelectRange:
			a.dispatch(item.Action)
		case keymap.ActionPanelSelectGroup:
			a.openGroupSelect("select", "panel")
		case keymap.ActionPanelUnselectGroup:
			a.openGroupSelect("unselect", "panel")
		case keymap.ActionPanelInvertSelection:
			a.focusedPanel().InvertSelection()
			a.setTransientMessage("Selection inverted", ui.MessageUrgencyInfo)
		case keymap.ActionCopy:
			a.dialogCtrl.ActivateCopyAction()
			return false
		case keymap.ActionMove:
			a.dialogCtrl.ActivateMoveAction()
			return false
		case keymap.ActionFileFlatten:
			a.dialogCtrl.TryDispatchFileOps(keymap.ActionFileFlatten)
			return false
		default:
			a.dispatchFileMenuItem(item)
		}
	case menu.TopOptions:
		if !a.runOptionsAction(item.Action) {
			a.setUnsupportedMessage(item.Label)
		}
	case menu.TopJobs, menu.TopCommands, menu.TopMessages, menu.TopCompare, menu.TopDedup, menu.TopUnique, menu.TopCopies:
		a.dispatch(item.Action)
	default:
		a.setUnsupportedMessage(item.Label)
	}
	return false
}

// visualPanelScope maps Left/Right pulldown scope to the panel identity in that visual slot.
func (a *App) visualPanelScope(scope int) int {
	switch scope {
	case menu.PanelScopePrimary:
		return a.model.FirstSlotPanel()
	case menu.PanelScopeSecondary:
		return a.model.SecondSlotPanel()
	default:
		return scope
	}
}

func (a *App) activateScopedPanelMenu(panelScope int, item menu.Item) {
	label := a.panelLabel(panelScope)
	switch item.Action {
	case keymap.ActionPanelSortDialog:
		a.openSortDialogForPanel(panelScope)
	case keymap.ActionPanelToggleHidden:
		if err := a.toggleHiddenGlobal(); err != nil {
			a.setErrorMessage(label+" toggle hidden failed", err)
			return
		}
	case keymap.ActionPanelRefresh:
		a.userRefreshPanel(panelScope, label+" refreshed")
	case keymap.ActionPanelDiskUsageScan:
		a.requestDiskUsageScanForPanel(panelScope)
	case keymap.ActionPanelHistoryDialog:
		a.openHistoryDialog(panelScope)
	case keymap.ActionPanelFindDialog:
		a.openFindDialog(panelScope)
	case keymap.ActionPanelJumpDialog:
		a.openJumpDialog(panelScope)
	case keymap.ActionPanelComparePanels:
		a.openComparePanels()
	case keymap.ActionPanelFindDuplicates:
		a.openFindDuplicates()
	case keymap.ActionPanelExternalBrowser:
		a.openPanelPathInExternalBrowser(panelScope)
	case keymap.ActionPanelToggleCarousel:
		a.toggleCarousel(panelScope, true)
	case keymap.ActionPanelFolderColorMenu:
		a.openFolderColorMenu(panelScope)
	case keymap.ActionPanelToggleTree:
		p := a.panelByID(panelScope)
		if a.toggleTreeForPanel(p, a.panelViewportRows(panelScope)) {
			a.setTransientMessage(a.panelLabel(panelScope)+" tree view is not available in carousel view", ui.MessageUrgencyInfo)
		}
	case keymap.ActionPanelColumns:
		a.metaCtrl.OpenDialog(panelScope)
	case keymap.ActionFileQuickView:
		a.previewCtrl.HandleQuickViewToggle()
	case keymap.ActionRemoteSFTPLink:
		a.openSFTPConnectDialogForPanel(panelScope)
	default:
		a.setUnsupportedMessage(item.Label)
	}
}

func (a *App) selectTopMenuShortcut(shortcut rune) bool {
	menus := menu.ActiveDefinitions(a.model.MenuDefinitions)
	for index, def := range menus {
		if topMenuShortcutMatches(def, shortcut, true) && index != a.model.Menu.ActiveMenu {
			a.model.Menu.ActiveMenu = index
			a.model.Menu.SelectedItem = firstSelectableMenuItem(menus[index])
			return true
		}
	}
	return false
}

func (a *App) selectMenuShortcut(shortcut rune) bool {
	menus := menu.ActiveDefinitions(a.model.MenuDefinitions)
	if a.model.Menu.ActiveMenu < 0 || a.model.Menu.ActiveMenu >= len(menus) {
		return false
	}
	var caseInsensitive = -1
	for index, item := range menus[a.model.Menu.ActiveMenu].Items {
		if item.Separator || item.Shortcut == 0 {
			continue
		}
		if item.Shortcut == shortcut {
			a.model.Menu.SelectedItem = index
			return true
		}
		if caseInsensitive < 0 && unicode.ToLower(item.Shortcut) == unicode.ToLower(shortcut) {
			caseInsensitive = index
		}
	}
	if caseInsensitive >= 0 {
		a.model.Menu.SelectedItem = caseInsensitive
		return true
	}
	return false
}

// runOptionsAction runs an Options pulldown action (also reachable through a key binding) and
// reports whether actionID is one.
func (a *App) runOptionsAction(actionID string) bool {
	switch actionID {
	case keymap.ActionUIOpenTheme:
		a.openThemeDialog()
	case keymap.ActionUIOpenConfig:
		a.openConfigDialog()
	case keymap.ActionPreviewSettingsDialog:
		a.openPreviewSettingsDialog()
	case keymap.ActionUIWelcome:
		a.openWelcomeDialog()
	case keymap.ActionUICalibrateDebounce:
		a.openDebounceCalibrateDialog()
	case keymap.ActionUITestKeyboard:
		a.openKeyTestDialog()
	case keymap.ActionUIReloadConfig:
		a.reloadConfiguration()
	default:
		return false
	}
	return true
}
