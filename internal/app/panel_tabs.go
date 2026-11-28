package app

import (
	"fmt"

	"github.com/paranoidi/paras-commander/internal/apphandler/meta"
	"github.com/paranoidi/paras-commander/internal/config"
	fi "github.com/paranoidi/paras-commander/internal/fileindex"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/ui"
)

// panelTab is a tab that is not shown: the whole panel.State of the slot, the meta columns it
// showed and, when a navigation was still loading as the tab was left, its target (resume), which
// the tab re-enters on return. The shown tab's state lives in panelInstance.state, never here.
type panelTab struct {
	state   panel.State
	columns meta.TabColumns
	resume  pathloc.Path
	// resumeName is the entry the resume navigation puts the cursor on ("" for none).
	resumeName string
}

// noOtherTabMessage is the toast of closing a panel's only tab.
const noOtherTabMessage = "No other tab"

// noFreeTabMessage is the toast of moving a tab to a panel whose slots are all in use.
const noFreeTabMessage = "No free tab in the other panel"

// selectTab switches panelID to slot: a used slot is shown, an empty one is opened as a copy of
// the current tab, the current slot is a no-op. Tabs exist in the browser only.
func (a *App) selectTab(panelID, slot int) {
	inst := a.panelInst(panelID)
	if inst == nil || !ui.IsBrowserPanel(panelID) || a.model.ViewMode != ui.ViewBrowser ||
		slot < 1 || slot > config.TabSlots || slot == inst.activeTab {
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

// closeTab closes panelID's active tab and shows the nearest lower used slot, else the next
// higher one. Slots are not renumbered.
func (a *App) closeTab(panelID int) {
	inst := a.panelInst(panelID)
	if inst == nil || !ui.IsBrowserPanel(panelID) || a.model.ViewMode != ui.ViewBrowser {
		return
	}
	slot := closeTabSlot(inst)
	if slot == 0 {
		a.setTransientMessage(noOtherTabMessage, ui.MessageUrgencyInfo)
		return
	}
	a.swapTab(panelID, slot, false)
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
	free := 0
	for i := 0; displaced && free == 0 && i < config.TabSlots; i++ {
		if di.tabs[i] == nil && i+1 != di.activeTab && i+1 != target {
			free = i + 1
		}
	}
	if displaced && free == 0 {
		a.setTransientMessage(noFreeTabMessage, ui.MessageUrgencyWarn)
		return
	}

	moved := a.swapTab(src, slot, false)
	switch {
	case !displaced:
		di.tabs[target-1] = moved
		a.selectTab(dst, target)
	case di.activeTab == target:
		// The shown tab keeps the live state: entering moved from free leaves it in slot target,
		// where it is then relabelled to free so moved can own target.
		di.tabs[free-1] = moved
		a.selectTab(dst, free)
		di.tabs[free-1], di.tabs[target-1] = di.tabs[target-1], nil
		di.activeTab = target
		a.syncTabBar(dst)
	default:
		di.tabs[free-1], di.tabs[target-1] = di.tabs[target-1], moved
		a.selectTab(dst, target)
	}
	a.ensurePanelsVisible()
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
	a.ensurePanelsVisible() // the tab row may have appeared or gone

	// Old rows stay on screen until the load lands (the listing is stale by however long the tab
	// was hidden anyway); it also restarts the tree loads the switch cancelled.
	rows := a.panelViewportRows(panelID)
	var err error
	shown := left.state.ShowHidden // hidden-file visibility is global, not per tab
	switch {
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
	if req := inst.pendingReq; req != nil && pan.ListingPending {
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
	inst.pendingReq = nil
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
	a.invalidateDirLoadingIndicator(panelID)
}

// syncTabBar publishes panelID's tab slots to the model: the active slot and the directory of
// every other used one (the target it will re-enter while a navigation was pending). Only this
// writes ui.Model.Tabs.
func (a *App) syncTabBar(panelID int) {
	inst := a.panelInst(panelID)
	bar := ui.TabBar{Active: inst.activeTab}
	for i, t := range inst.tabs {
		if t == nil {
			continue
		}
		bar.Paths[i] = t.state.Path
		if !t.resume.IsZero() {
			bar.Paths[i] = t.resume
		}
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
	var free []int
	for i := range inst.tabs {
		if inst.tabs[i] == nil && i+1 != inst.activeTab {
			free = append(free, i)
		}
	}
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
		st := inst.state.Duplicate()
		st.WithIndex = true
		tabs[i] = &panelTab{state: st, columns: a.metaCtrl.TabColumns(panelID), resume: loc, resumeName: name}
	}
	for i, t := range tabs {
		inst.tabs[free[i]] = t
	}
	a.syncTabBar(panelID)
	a.ensurePanelsVisible()
	a.selectTab(panelID, free[0]+1)
}
