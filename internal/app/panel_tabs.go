package app

import (
	"fmt"
	"slices"
	"strings"

	dialogctrl "github.com/paranoidi/paras-commander/internal/apphandler/dialog"
	"github.com/paranoidi/paras-commander/internal/apphandler/meta"
	"github.com/paranoidi/paras-commander/internal/config"
	fi "github.com/paranoidi/paras-commander/internal/fileindex"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/ui"
)

// panelTab is a tab that is not shown: the whole panel.State of the slot, the meta columns it
// showed and the directory to load on return (resume) when that is not the state's own: the target
// of a navigation still loading as the tab was left, or the ancestor of a deleted directory.
// The shown tab's state lives in panelInstance.state, never here.
type panelTab struct {
	state   panel.State
	columns meta.TabColumns
	resume  pathloc.Path
	// resumeName is the entry the resume navigation puts the cursor on ("" for none).
	resumeName string
	// resumeGhost: resume came from a ghost row (panel.State.NavigateToRow).
	resumeGhost bool
}

// location is the directory the tab shows when it is entered.
func (t *panelTab) location() pathloc.Path {
	if !t.resume.IsZero() {
		return t.resume
	}
	return t.state.Path
}

// noOtherTabMessage is the toast of closing a panel's only tab.
const noOtherTabMessage = "No other tab"

// noFreeTabMessage is the toast of moving a tab to a panel whose slots are all in use.
const noFreeTabMessage = "No free tab in the other panel"

// browserTabInst is panelID's instance when tabs apply to it (a browser panel while the browser
// view shows), nil otherwise.
func (a *App) browserTabInst(panelID int) *panelInstance {
	inst := a.panelInst(panelID)
	if inst == nil || !ui.IsBrowserPanel(panelID) || a.model.ViewMode != ui.ViewBrowser {
		return nil
	}
	return inst
}

// selectTab switches panelID to slot: a used slot is shown, an empty one is opened as a copy of
// the current tab, the current slot is a no-op. Tabs exist in the browser only.
func (a *App) selectTab(panelID, slot int) {
	inst := a.browserTabInst(panelID)
	if inst == nil || slot < 1 || slot > config.TabSlots || slot == inst.activeTab {
		return
	}
	a.swapTab(panelID, slot, true)
}

// closeTabSlot is the slot shown once inst's active tab goes: the nearest lower used slot, else the
// next higher one, 0 when the active tab is the only one.
func closeTabSlot(inst *panelInstance) int {
	for i := inst.activeTab - 2; i >= 0; i-- {
		if inst.tabs[i] != nil {
			return i + 1
		}
	}
	for i := inst.activeTab; i < config.TabSlots; i++ {
		if inst.tabs[i] != nil {
			return i + 1
		}
	}
	return 0
}

// cycleTabSlot is the next used slot after inst's active tab in direction dir (+1 or -1), wrapping
// over 1..config.TabSlots, 0 when the active tab is the only one.
func cycleTabSlot(inst *panelInstance, dir int) int {
	for n := 1; n < config.TabSlots; n++ {
		i := ((inst.activeTab-1+dir*n)%config.TabSlots + config.TabSlots) % config.TabSlots
		if inst.tabs[i] != nil {
			return i + 1
		}
	}
	return 0
}

// cycleTab shows the next (dir 1) or previous (dir -1) used tab of panelID, wrapping around.
func (a *App) cycleTab(panelID, dir int) {
	inst := a.browserTabInst(panelID)
	if inst == nil {
		return
	}
	slot := cycleTabSlot(inst, dir)
	if slot == 0 {
		a.setTransientMessage(noOtherTabMessage, ui.MessageUrgencyInfo)
		return
	}
	a.selectTab(panelID, slot)
}

// freeTabSlots are the 1-based slots of inst that hold no tab, neither stored nor shown.
func freeTabSlots(inst *panelInstance) []int {
	var free []int
	for i := range inst.tabs {
		if inst.tabs[i] == nil && i+1 != inst.activeTab {
			free = append(free, i+1)
		}
	}
	return free
}

// closeTab closes panelID's active tab and shows the nearest lower used slot, else the next
// higher one. Slots are not renumbered, except that a lone tab goes back to slot 1 (syncTabBar).
func (a *App) closeTab(panelID int) {
	inst := a.browserTabInst(panelID)
	if inst == nil {
		return
	}
	slot := closeTabSlot(inst)
	if slot == 0 {
		a.setTransientMessage(noOtherTabMessage, ui.MessageUrgencyInfo)
		return
	}
	a.swapTab(panelID, slot, false)
}

// movedUpMessage is the toast of a tab that went up to the directory to because gone was deleted.
// It names gone by its base: the banner shows one line only, which two full paths would overflow.
func movedUpMessage(gone, to pathloc.Path) string {
	return fmt.Sprintf("%s no longer exists, moved up to %s", gone.Base(), to)
}

// vanishedTab is a stored tab whose directory was found missing: the pointer identifies the tab
// the stat pass saw, so a tab entered or replaced since is left alone.
type vanishedTab struct {
	panelID, slot int
	tab           *panelTab
	path          pathloc.Path
	// ancestor is the nearest existing directory above path, set by the stat pass.
	ancestor pathloc.Path
}

// vanishedPayload carries the existence pass of pruneVanished to the UI thread: the tabs whose
// directory is gone and the existence of every path checked (PathsMissing: pins are looked up in it).
type vanishedPayload struct {
	gone    []vanishedTab
	missing map[string]bool
}

// pruneVanished moves the stored tabs (both browser panels) whose directory no longer exists up to
// the nearest existing one and unpins the pinned items whose path no longer exists: the paths are
// checked off the UI thread and the missing ones come back as vanishedPayload.
func (a *App) pruneVanished() {
	var tabs []vanishedTab
	for _, id := range []int{ui.PrimaryPanel, ui.SecondaryPanel} {
		inst := a.panelInst(id)
		for i, t := range inst.tabs {
			if t == nil {
				continue
			}
			path := t.location()
			// ponytail: local only, SFTP tabs are not checked
			if path.IsLocal() {
				tabs = append(tabs, vanishedTab{panelID: id, slot: i + 1, tab: t, path: path})
			}
		}
	}
	paths := make([]string, 0, len(a.model.PinnedItems)+len(tabs))
	for _, it := range a.model.PinnedItems {
		paths = append(paths, it.Path)
	}
	for _, t := range tabs {
		paths = append(paths, t.path.String())
	}
	// A stalled stat (hung mount) must not pile up a goroutine per refresh: one pass at a time.
	if len(paths) == 0 || !a.pruneVanishedRunning.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer a.pruneVanishedRunning.Store(false)
		missing := dialogctrl.PathsMissing("", "", paths)
		if !slices.ContainsFunc(paths, func(p string) bool { return missing[p] }) {
			return
		}
		p := vanishedPayload{missing: missing}
		for _, t := range tabs {
			if missing[t.path.String()] {
				ancestor, err := pathloc.File(existingHostDir(t.path.String()))
				if err != nil {
					continue
				}
				t.ancestor = ancestor
				p.gone = append(p.gone, t)
			}
		}
		postGuaranteedWake(a.screen, p)
	}()
}

// applyVanished points the stored tabs of p that are still the ones the pass saw at the nearest
// existing directory, which they load when entered, and unpins the vanished pinned paths. The shown
// tab is not checked: every trigger re-lists it, and the refresh climbs. One toast names the moved
// tabs and the unpinned items.
func (a *App) applyVanished(p vanishedPayload) {
	var moved []vanishedTab
	touched := map[int]bool{}
	for _, g := range p.gone {
		inst := a.panelInst(g.panelID)
		if inst == nil || inst.tabs[g.slot-1] != g.tab || !g.tab.location().Equal(g.path) {
			continue
		}
		g.tab.resume, g.tab.resumeName = g.ancestor, ""
		touched[g.panelID] = true
		moved = append(moved, g)
	}
	for id := range touched {
		a.syncTabBar(id)
	}
	var msgs []string
	urgency := ui.MessageUrgencyInfo
	if len(moved) > 0 {
		urgency = ui.MessageUrgencyWarn
		msg := fmt.Sprintf("%d tabs moved up: directories no longer exist", len(moved))
		if len(moved) == 1 {
			msg = fmt.Sprintf("Tab %d: %s", moved[0].slot, movedUpMessage(moved[0].path, moved[0].ancestor))
		}
		msgs = append(msgs, msg)
	}
	switch unpinned := a.pinCtrl.RemovePaths(p.missing); len(unpinned) {
	case 0:
	case 1:
		msgs = append(msgs, fmt.Sprintf("Unpinned %s (deleted)", pathloc.Base(unpinned[0])))
	default:
		msgs = append(msgs, fmt.Sprintf("Unpinned %d deleted items", len(unpinned)))
	}
	if len(msgs) > 0 {
		a.setTransientMessage(strings.Join(msgs, "; "), urgency)
	}
}

// moveTabToOtherPanel takes the active panel's active tab out of its panel (which shows the tab
// closeTab would) and puts it in slot target of the other browser panel, which then shows it and
// takes focus. A tab already in that slot, stored or shown, moves to the lowest free slot; when
// the other panel has none, nothing changes.
func (a *App) moveTabToOtherPanel(target int) {
	src, dst := a.model.ActivePanel, a.otherBrowserPanelID()
	si, di := a.panelInst(src), a.panelInst(dst)
	if si == nil || di == nil || !ui.IsBrowserPanel(src) || a.model.ViewMode != ui.ViewBrowser ||
		target < 1 || target > config.TabSlots {
		return
	}
	slot := closeTabSlot(si)
	if slot == 0 {
		a.setTransientMessage(noOtherTabMessage, ui.MessageUrgencyInfo)
		return
	}
	displaced := di.tabs[target-1] != nil || di.activeTab == target
	var free int
	if displaced {
		slots := freeTabSlots(di)
		if len(slots) == 0 {
			a.setTransientMessage(noFreeTabMessage, ui.MessageUrgencyWarn)
			return
		}
		free = slots[0]
	}

	moved := a.swapTab(src, slot, false)
	shown := di.activeTab == target
	if displaced && !shown {
		di.tabs[free-1] = di.tabs[target-1]
	}
	di.tabs[target-1] = moved
	a.swapTab(dst, target, true)
	if shown {
		// swapTab kept the tab it left in target; it goes to the free slot.
		di.tabs[free-1], di.tabs[target-1] = di.tabs[target-1], nil
		a.syncTabBar(dst)
	}
	a.switchPanel()
	if displaced {
		a.setTransientMessage(fmt.Sprintf("Tab %d moved to slot %d", target, free), ui.MessageUrgencyInfo)
	}
}

// swapTab is the one entry of every tab change (select, close, mouse): it leaves the live tab,
// keeping it in its slot when keep is set, and shows the tab stored in slot; an empty slot gets a
// new tab, a copy of the tab being left. It returns the tab it left (stored in its slot when keep
// is set).
//
// Panel IDs 0 and 1 are assumed everywhere to be &model.Primary / &model.Secondary, and the
// closures wired on panel.State resolve the panel by ID, so the swap replaces the State value in
// place instead of re-pointing anything.
func (a *App) swapTab(panelID, slot int, keep bool) (left *panelTab) {
	inst := a.panelInst(panelID)
	live := inst.state
	prevSlot := inst.activeTab
	next := inst.tabs[slot-1]
	inst.tabs[slot-1] = nil

	// Leave. The pending load is rolled back while the state is still the live one: its Rollback
	// closure captures the State pointer, which only means this tab until the value is replaced.
	resume := a.leaveTab(panelID)
	live.Park()
	left = &panelTab{state: *live, columns: a.metaCtrl.TabColumns(panelID), resume: resume}
	if next == nil {
		next = &panelTab{state: left.state.Duplicate(), columns: left.columns}
	}
	a.supersedeTabPanel(panelID, inst)

	// Enter. Settings that belong to the panel, not to the tab, follow the live state (hidden-file
	// visibility is applied by the load below).
	entered := next.state
	entered.AdoptPanelSettings(&left.state)
	entered.BumpGenerationsPast(&left.state)
	if keep {
		inst.tabs[prevSlot-1] = left
	}
	*live = entered
	inst.activeTab = slot
	a.syncTabBar(panelID)
	a.metaCtrl.RestoreTabColumns(panelID, next.columns)
	a.ensurePanelsVisible() // the entered tab was scrolled for the viewport it was left with

	// Old rows stay on screen until the load lands (the listing is stale by however long the tab
	// was hidden anyway); it also restarts the tree loads the switch cancelled.
	rows := a.panelViewportRows(panelID)
	var err error
	shown := left.state.ShowHidden // hidden-file visibility is global, not per tab
	switch {
	case next.resumeGhost:
		live.ShowHidden = shown
		err = live.NavigateToRow(next.resume, true, rows)
	case !next.resume.IsZero():
		live.ShowHidden = shown
		err = live.NavigateToPath(next.resume, next.resumeName, rows)
	case live.ShowHidden != shown:
		// A visibility change reloads like the toggle does, so files it reveals are not marked new.
		err = live.SetShowHidden(shown, rows)
	default:
		err = live.Refresh(rows)
	}
	if err != nil {
		a.setErrorMessage("List failed", err)
	}
	live.RescheduleGitStatusIfNeeded()
	return left
}

// leaveTab undoes what only the shown tab can hold: the quick filters, a drag, the hover and
// navigation holds, and a navigation still loading (rolled back; the returned resume is its
// target, zero when the load was no navigation).
func (a *App) leaveTab(panelID int) (resume pathloc.Path) {
	inst := a.panelInst(panelID)
	pan := inst.state
	if pan.Filter.Active || pan.Filter.Editing {
		pan.CancelFilter(a.panelViewportRows(panelID))
	}
	if pan.Strip.Filter.Active || pan.Strip.Filter.Editing {
		pan.CancelStripFilter(a.selectedStripViewportRows(panelID))
	}
	if a.model.ActivePanel == panelID {
		a.model.ActiveSubFocus = ui.SubFocusFileList
	}
	a.cancelPanelDrag()
	a.clearPanelTitleHover()
	a.clearPanelSyncFollowNavCoalesce()
	a.previewCtrl.ClearCarouselPreviewNavCoalesce()
	a.previewCtrl.CloseCarouselFilePreview()
	if req := pan.Loading.Request(); req != nil {
		if req.Rollback != nil {
			req.Rollback()
		}
		if req.HistoryVisit != 0 {
			pan.RevertHistoryVisit(req.HistoryPath, req.HistoryVisit)
		}
		if !req.Loc.Equal(pan.Path) {
			resume = req.Loc
		}
	}
	pan.Loading.Finish()
	return resume
}

// supersedeTabPanel drops every result still on its way for the tab being left, so none lands in
// the tab entered: listings and git status (generations), carousel side columns, drift passes,
// idle re-sorts, the selection-size scan and the working indicator. Results guarded by the listing
// epoch or the selection generation are dropped by swapTab raising both, tree-child results by the cancelled
// context Park leaves behind.
func (a *App) supersedeTabPanel(panelID int, inst *panelInstance) {
	inst.supersede()
	inst.carouselParentSnapshotGen.Add(1)
	inst.carouselChildSnapshotGen.Add(1)
	a.clearCarouselPaintDefer(panelID)
	a.idleSortInvalidate(a.diskIdleSortSpec(), panelID)
	a.idleSortInvalidate(a.metaIdleSortSpec(), panelID)
	inst.selectionSizeScanFP, inst.selectionSizeScanGen, inst.selectionSizeScanPath = "", 0, ""
	inst.selectionSizeScanDebounce.Invalidate()
	inst.dirLoadSlow.Invalidate()
}

// syncTabBar publishes panelID's tab slots to the model: the active slot and the directory of
// every other used one (the target it will re-enter while a navigation was pending). Only this
// writes ui.Model.Tabs. Every tab change ends here, so a lone tab is moved back to slot 1 here.
func (a *App) syncTabBar(panelID int) {
	inst := a.panelInst(panelID)
	if len(freeTabSlots(inst)) == config.TabSlots-1 {
		inst.activeTab = 1
	}
	bar := ui.TabBar{Active: inst.activeTab}
	for i, t := range inst.tabs {
		if t == nil {
			continue
		}
		bar.Paths[i] = t.location()
	}
	a.model.Tabs[panelID] = bar
}

// openCopiesInTabs opens each copy as a tab of the inactive browser panel, in its free slots, and
// shows the first one there; the copy's file is the tab's cursor entry and every tab browses with
// fileindex. When the copies do not all
// fit, or a location cannot be built, nothing is opened. Focus stays on the active panel.
func (a *App) openCopiesInTabs(copies []fi.CopyFile) {
	panelID := a.otherBrowserPanelID()
	inst := a.panelInst(panelID)
	if inst == nil || len(copies) == 0 {
		return
	}
	free := freeTabSlots(inst)
	if len(copies) > len(free) {
		a.setTransientMessage(fmt.Sprintf("%d copies, only %d free tabs in the other panel", len(copies), len(free)), ui.MessageUrgencyWarn)
		return
	}
	tabs := make([]*panelTab, len(copies))
	for i, f := range copies {
		dir, name := pathloc.SplitDirBase(f.Path)
		loc, err := pathloc.File(dir)
		if err != nil {
			a.setErrorMessage("Open copies in tabs", err)
			return
		}
		tabs[i] = a.resumeTab(panelID, inst, loc, name)
		tabs[i].state.WithIndex = true
	}
	for i, t := range tabs {
		inst.tabs[free[i]-1] = t
	}
	a.syncTabBar(panelID)
	a.selectTab(panelID, free[0])
}

// resumeTab builds a tab for panelID that copies inst's current state and, once shown, navigates
// to loc with the cursor on name.
func (a *App) resumeTab(panelID int, inst *panelInstance, loc pathloc.Path, name string) *panelTab {
	return &panelTab{state: inst.state.Duplicate(), columns: a.metaCtrl.TabColumns(panelID), resume: loc, resumeName: name}
}

// openInNewTabOfInactivePanel opens loc in the lowest free tab slot of the inactive browser panel
// and shows it there; with no free slot it warns and changes nothing. Latched sync is turned off.
// Focus stays on the active panel. ghost is as in panel.State.NavigateToRow.
func (a *App) openInNewTabOfInactivePanel(loc pathloc.Path, ghost bool) bool {
	id := a.otherBrowserPanelID()
	inst := a.browserTabInst(id)
	if inst == nil {
		return false
	}
	free := freeTabSlots(inst)
	if len(free) == 0 {
		a.setTransientMessage(noFreeTabMessage, ui.MessageUrgencyWarn)
		return false
	}
	tab := a.resumeTab(id, inst, loc, "")
	tab.resumeGhost = ghost
	inst.tabs[free[0]-1] = tab
	a.syncTabBar(id)
	a.selectTab(id, free[0])
	if a.disableSyncFollowIfEnabled() {
		a.setTransientMessage("Open in other panel — sync disabled", ui.MessageUrgencyWarn)
	}
	return true
}
