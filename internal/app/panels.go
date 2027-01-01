package app

import (
	"errors"
	"fmt"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
	"github.com/paranoidi/paras-commander/internal/ui"
)

func scrollModeFromConfig(scrollMode string) panel.ScrollMode {
	m, err := panel.ParseScrollMode(scrollMode)
	if err != nil {
		return panel.ScrollModeEdge
	}
	return panel.EffectiveScrollMode(m)
}

func (a *App) syncScrollFromConfig() {
	mode := scrollModeFromConfig(a.config.UI.Scroll.Mode)
	margin := a.config.UI.Scroll.EdgeMargin
	a.model.Primary.ScrollMode = mode
	a.model.Secondary.ScrollMode = mode
	a.model.Primary.ScrollEdgeMargin = margin
	a.model.Secondary.ScrollEdgeMargin = margin
	ui.SetListScroll(mode, margin) // Jobs, Messages, Compare and Dedup lists
	if !a.config.UI.ViMotion {
		a.model.ViMotionMode = false
	}
}

// switchPanel moves the focus to the other panel, showing it when it was hidden.
func (a *App) switchPanel() {
	if a.model.ActiveSubFocus == ui.SubFocusSelectedStrip {
		a.activeBrowserPanel().CancelStripFilter(0)
	}
	a.model.Inactive.Hidden = false
	a.model.ActivePanel = ui.OtherPanel(a.model.ActivePanel)
	a.model.ActiveSubFocus = ui.SubFocusFileList
	a.reconcileQuickViewDisplay()
}

// switchPanelOrPreviewFocus is panel.switch from the file list and the selected strip: an open file
// preview takes the focus, except quick view's, where the focus goes to the other panel.
func (a *App) switchPanelOrPreviewFocus() {
	if !a.model.QuickViewDisplayActive() && a.previewCtrl.FilePreviewOpen() {
		a.previewCtrl.CycleSubFocusForTabWithPreview()
		return
	}
	a.switchPanel()
}

// toggleHideInactivePanel hides or shows the inactive twin panel (browser only). Quick view and
// sync stay on while it is hidden.
func (a *App) toggleHideInactivePanel() {
	if a.model.ViewMode != ui.ViewBrowser {
		return
	}
	hide := func(hidden bool) {
		a.updateInactivePanel(func(s *ui.InactivePanelState) { s.Hidden = hidden })
	}
	switch {
	case a.model.Inactive.Hidden:
		hide(false)
		if a.carouselAutohideInactivePanel() {
			a.setCarouselAutohideOverride(true)
		}
		a.setTransientMessage("Inactive panel shown", ui.MessageUrgencyInfo)
	case a.narrowAutohideInactivePanel():
		a.setTransientMessage("Inactive panel hidden: too narrow to show file names", ui.MessageUrgencyInfo)
	case a.carouselAutohideInactivePanel():
		a.setCarouselAutohideOverride(true)
		a.setTransientMessage("Inactive panel shown", ui.MessageUrgencyInfo)
	default:
		msg := "Inactive panel hidden"
		switch {
		case a.model.QuickViewDisplayActive():
			msg += " — quick view paused"
		case a.model.Inactive.Syncs(a.model.ActivePanel):
			msg += " — sync paused"
		}
		if a.carouselAutohideOverride && a.carouselAutohideWanted() {
			a.setCarouselAutohideOverride(false)
		} else {
			hide(true)
		}
		a.setTransientMessage(msg, ui.MessageUrgencyInfo)
	}
}

// updateInactivePanel changes what the inactive column is used for, and starts or ends the preview
// and the pending sync work to match.
func (a *App) updateInactivePanel(change func(*ui.InactivePanelState)) {
	synced := a.model.Inactive.Sync
	change(&a.model.Inactive)
	if synced {
		a.clearPanelSyncFollowNavCoalesce()
	}
	a.reconcileQuickViewDisplay()
}

// setQuickView turns the active panel's quick view on or off. Turning it on ends sync, which wants
// the same column, and shows the column.
func (a *App) setQuickView(on bool) {
	a.updateInactivePanel(func(s *ui.InactivePanelState) {
		s.QuickView[a.model.ActivePanel] = on
		if on {
			s.Sync, s.Hidden = false, false
		}
	})
}

// reconcileQuickViewDisplay closes the preview when its panel no longer shows one and opens it for
// the panel that now does, whatever moved the focus or changed the column.
func (a *App) reconcileQuickViewDisplay() {
	driver := -1
	if a.model.QuickViewDisplayActive() {
		driver = a.model.ActivePanel
	}
	if driver == a.quickViewShownFrom {
		return
	}
	if a.quickViewShownFrom >= 0 {
		a.previewCtrl.PauseQuickViewDisplay()
	}
	a.quickViewShownFrom = driver
	if driver >= 0 {
		a.previewCtrl.ResumeQuickViewDisplay()
	}
}

// toggleCarousel flips carousel mode on one panel. menu is true for the menu path, which makes
// the panel active when turning on and labels the toast with the panel name.
func (a *App) toggleCarousel(panelID int, menu bool) {
	p := a.panelByID(panelID)
	p.CarouselMode = !p.CarouselMode
	if p.CarouselMode {
		p.SetListLayout(panel.ListLayoutFlat, a.panelViewportRows(panelID))
		if menu {
			a.model.ActivePanel = panelID
		}
	} else {
		a.previewCtrl.ClearCarouselPreviewNavCoalesce()
		a.previewCtrl.CloseCarouselFilePreview()
		if !a.model.Primary.CarouselMode && !a.model.Secondary.CarouselMode {
			a.setCarouselAutohideOverride(false)
		}
	}
	onOff := "off"
	if p.CarouselMode {
		onOff = "on"
	}
	msg := fmt.Sprintf("Carousel view: %s", onOff)
	if menu {
		msg = fmt.Sprintf("%s carousel view: %s", a.panelLabel(panelID), onOff)
	}
	a.setTransientMessage(msg, ui.MessageUrgencyInfo)
}

func (a *App) reloadActive(successMessage string) {
	a.userRefreshPanel(a.focusedPanelID(), successMessage)
}

// userRefreshPanel is the panel.refresh entry point: reloads the listing and recalculates
// meta columns, bypassing their result cache. It also clears the directory's new-file marks.
func (a *App) userRefreshPanel(panelID int, successMessage string) {
	a.panelByID(panelID).ClearNewFileMarks()
	if a.reloadPanel(panelID, successMessage) && ui.IsBrowserPanel(panelID) {
		a.metaCtrl.RefreshPanel(panelID)
	}
}

// reloadPanel refreshes the given panel and shows successMessage. Returns false on error.
func (a *App) reloadPanel(panelID int, successMessage string) bool {
	other := ui.OtherPanel(panelID)
	if err := a.panelByID(panelID).Refresh(a.panelViewportRows(panelID)); err != nil {
		a.setErrorMessage("Refresh failed", err)
		return false
	}
	a.requestVolumeSpaceRefreshAsync(other)
	a.dialogCtrl.SyncOpenPathInputsAfterFSChange()
	a.setTransientMessage(successMessage, ui.MessageUrgencyInfo)
	return true
}

// focusedPanelID is the panel keys and file operations act on (ui.Model.FocusedPanelID): the
// active browser column, or a view's embedded panel while that view gives it focus.
func (a *App) focusedPanelID() int {
	return a.model.FocusedPanelID()
}

// focusedPanel is the panel.State of focusedPanelID.
func (a *App) focusedPanel() *panel.State {
	return a.panelByID(a.focusedPanelID())
}

// activeBrowserPanel is the active browser column (Model.ActivePanel), whatever has focus: what
// layout, zoom, carousel and the other browser-pair features read.
func (a *App) activeBrowserPanel() *panel.State {
	return a.panelByID(a.model.ActivePanel)
}

// fileListFocused reports whether a file-list panel has focus (ui.Model.FileListFocused): gates
// for file-list behaviour use it, gates for browser layout and chrome check ui.ViewBrowser.
func (a *App) fileListFocused() bool {
	return a.model.FileListFocused()
}

// panelByID returns the panel.State registered under panelID, or nil when the ID is closed or
// unknown. Callers that may see a stale ID (async results, overlay panels) must check
// panelInst(panelID) != nil first.
func (a *App) panelByID(panelID int) *panel.State {
	if inst := a.panelInst(panelID); inst != nil {
		return inst.state
	}
	return nil
}

func (a *App) focusedViewportRows() int {
	return a.panelViewportRows(a.focusedPanelID())
}

func (a *App) panelViewportRows(panelID int) int {
	width, height := a.screen.Size()
	layout := a.layoutForTerminalSize(width, height)
	if layout.TooSmall {
		return 0
	}
	if inst := a.panelInst(panelID); inst != nil && inst.rows != nil {
		return inst.rows(layout)
	}
	col := layout.Primary
	p := &a.model.Primary
	if panelID == ui.SecondaryPanel {
		col = layout.Secondary
		p = &a.model.Secondary
	}
	return ui.FileListViewportRows(col, p, panelID, a.model.ActivePanel, a.selectedStripSplitParams(panelID, 0))
}

func (a *App) wireFileListViewportRows() {
	a.model.Primary.FileListViewportRows = func() int { return a.panelViewportRows(ui.PrimaryPanel) }
	a.model.Secondary.FileListViewportRows = func() int { return a.panelViewportRows(ui.SecondaryPanel) }
}

// wireMetaValueLookup wires each panel's MetaValue to read live meta-column results from
// a.model.MetaResults, so Sort.Mode == SortMeta always sees the latest command output rather
// than a stale snapshot. The returned values map still holds Pending-marker cells for in-flight
// commands; callers treat a cell equal to the returned pending marker as missing, same as no
// value at all.
func (a *App) wireMetaValueLookup() {
	a.model.Primary.MetaValue = a.metaValueFor(ui.PrimaryPanel)
	a.model.Secondary.MetaValue = a.metaValueFor(ui.SecondaryPanel)
}

func (a *App) metaValueFor(panelID int) func(column string) (map[string]string, string, bool) {
	return func(column string) (map[string]string, string, bool) {
		col, ok := ui.MetaColumnByName(a.model.MetaResults[panelID], column)
		if !ok {
			return nil, "", false
		}
		return col.Results, col.Pending, true
	}
}

func (a *App) selectedStripSplitParams(panelID, stripN int) ui.SelectedStripSplitParams {
	return ui.SelectedStripSplitParams{
		StripItemCount:     stripN,
		MaxRows:            a.model.SelectedPanelMaxRows,
		ActivePercent:      a.model.SelectedPanelActivePercent,
		StripFocused:       a.model.ActivePanel == panelID && a.model.ActiveSubFocus == ui.SubFocusSelectedStrip,
		Orientation:        a.model.SplitOrientation,
		MinFileContentRows: ui.MinFileListContentRows,
	}
}

func (a *App) selectedStripViewportRows(panelID int) int {
	width, height := a.screen.Size()
	layout := a.layoutForTerminalSize(width, height)
	if layout.TooSmall {
		return 0
	}
	col := layout.Primary
	p := &a.model.Primary
	if panelID == ui.SecondaryPanel {
		col = layout.Secondary
		p = &a.model.Secondary
	}
	stripN := ui.SelectedStripLayoutItemCount(p, panelID, a.model.ActivePanel)
	params := a.selectedStripSplitParams(panelID, stripN)
	_, stripCol := ui.SplitPanelForSelected(col, params)
	return ui.SelectedStripListRows(stripCol)
}

func (a *App) toggleSelectedStripFocus() {
	if a.model.ViewMode != ui.ViewBrowser {
		return // the Selected strip is drawn in browser columns only
	}
	if a.model.ActiveSubFocus == ui.SubFocusSelectedStrip {
		a.focusedPanel().CancelStripFilter(a.selectedStripViewportRows(a.model.ActivePanel))
		a.model.ActiveSubFocus = ui.SubFocusFileList
		return
	}
	a.focusSelectedStrip()
}

// focusSelectedStrip focuses the active panel's strip, forcing it visible when all
// selections are in the current directory. Warns and returns false with no selection.
func (a *App) focusSelectedStrip() bool {
	p := a.focusedPanel()
	if p.SelectedStripCount() == 0 {
		if len(p.SelectedPaths) == 0 {
			a.setTransientMessage("No selected items", ui.MessageUrgencyWarn)
			return false
		}
		p.SetStripForced(true)
	}
	a.model.ActiveSubFocus = ui.SubFocusSelectedStrip
	p.RestoreStripCursor()
	p.EnsureSelectedStripCursorVisible(a.selectedStripViewportRows(a.model.ActivePanel))
	return true
}

// reconcileSelectedStripFocus also clears StripForced on every panel that does not
// currently hold strip focus. It drops strip focus back to the file list whenever the
// active panel's strip has become empty (every selection now lives inside the panel's
// current directory, so the strip itself is no longer rendered — see
// buildSelectedStripPaths). Any selection mutation can cause this (select-parent-dirs
// collapsing to an in-place directory, navigation making a previously off-listing
// selection local again, Insert/Delete removing the last strip entry, …), so this is
// checked centrally on every reconcile pass rather than re-derived at each mutation
// site: focus must never point at an invisible, empty strip, or key routing (arrows,
// Enter, F-keys) silently misfires against it instead of the file list.
func (a *App) reconcileSelectedStripFocus() {
	focused := a.model.ActiveSubFocus == ui.SubFocusSelectedStrip && a.model.ViewMode == ui.ViewBrowser
	for id := range 2 {
		if !focused || id != a.model.ActivePanel {
			a.panelByID(id).SetStripForced(false)
		}
	}
	if a.model.ActiveSubFocus != ui.SubFocusSelectedStrip {
		return
	}
	p := a.activeBrowserPanel()
	if p.SelectedStripCount() > 0 {
		p.RememberStripCursor()
		return
	}
	p.CancelStripFilter(0)
	a.model.ActiveSubFocus = ui.SubFocusFileList
}

// navigateToSelectedRoot moves the active panel to the deepest common ancestor of its
// selected paths — the directory copy/move is permitted from when selections span
// multiple parent directories.
func (a *App) navigateToSelectedRoot() {
	root, _, ok := a.focusedPanel().SelectedCommonRoot()
	if !ok {
		a.setTransientMessage("No selections", ui.MessageUrgencyInfo)
		return
	}
	if a.focusedPanel().Path.Equal(root) {
		a.setTransientMessage("Already at selected root", ui.MessageUrgencyInfo)
		return
	}
	if err := a.navigatePanelToDirectory(a.focusedPanelID(), root.String(), ""); err != nil {
		a.setErrorMessage("Navigate failed", err)
	}
}

// selectParentDirs replaces the active panel's whole selection with the unique
// immediate parent directories of every currently-selected path.
func (a *App) selectParentDirs() {
	p := a.focusedPanel()
	if p.SelectedPathCount() == 0 {
		a.setTransientMessage("No selections", ui.MessageUrgencyInfo)
		return
	}
	dirs := p.SelectedParentDirs()
	if len(dirs) == 0 {
		// Every selected path's parent is the panel's own current directory —
		// there's nothing to select (see ParentDirsExcludingSelf).
		a.setTransientMessage("Already in the containing directory", ui.MessageUrgencyInfo)
		return
	}
	p.ClearSelection()
	message, conflicts := p.SelectDirs(dirs)
	// The new selection may now sit entirely inside the panel's current directory
	// (e.g. it collapsed to a single directory that's a listed sibling here), which
	// hides the strip. Drop strip focus in that case — same as ActionPanelClearSelection
	// and the strip's own Insert/Delete handling — so ActiveSubFocus is correct
	// immediately, not just after the next reconcile pass.
	if p.SelectedStripCount() == 0 {
		p.CancelStripFilter(0)
		a.model.ActiveSubFocus = ui.SubFocusFileList
	}
	if conflicts {
		a.setTransientMessage("Removed conflicting selections", ui.MessageUrgencyWarn)
		return
	}
	a.setTransientMessage(message, ui.MessageUrgencyInfo)
}

// toggleSelectedStripTree switches the session-wide Selected strip tree mode (shared with the
// find-duplicates strip), keeping the cursor on the same row when it still exists.
func (a *App) toggleSelectedStripTree() {
	p := a.focusedPanel()
	p.RememberStripCursor()
	a.model.SetSelectedStripTree(!a.model.SelectedStripTree())
	p.RestoreStripCursor()
	p.EnsureSelectedStripCursorVisible(a.selectedStripViewportRows(a.model.ActivePanel))
}

// navigateFromSelectedStrip opens the directory containing the highlighted strip path in the
// active panel, puts the cursor on that entry (file or directory) and focuses the file list. A
// tree-mode folder row opens that folder itself.
func (a *App) navigateFromSelectedStrip() {
	p := a.focusedPanel()
	dirLoc, name, ok := a.selectedStripOpenTarget()
	if !ok {
		return
	}
	vr := a.focusedViewportRows()
	if err := p.NavigateToPath(dirLoc, name, vr); err != nil {
		a.setErrorMessage("Open failed", err)
		return
	}
	p.EnsureCursorInViewport(vr)
	a.model.ActiveSubFocus = ui.SubFocusFileList
}

// openSelectedStripInInactive opens the highlighted strip row in the inactive panel the way
// navigateFromSelectedStrip opens it in the active one; the active panel and strip focus stay.
func (a *App) openSelectedStripInInactive() {
	if dirLoc, name, ok := a.selectedStripOpenTarget(); ok {
		a.openPathInInactivePanel(dirLoc, name, "Open failed")
	}
}

// selectedStripOpenTarget is where opening the highlighted strip row lands: a folder row's own
// directory, else the row path's parent with the cursor on it. ok is false (after a message) when
// there is no row or it cannot be opened.
func (a *App) selectedStripOpenTarget() (dir pathloc.Path, name string, ok bool) {
	p := a.focusedPanel()
	selPath, ok := p.SelectedPathAtStripIndex(p.Strip.Cursor)
	if !ok {
		return pathloc.Path{}, "", false
	}
	loc, err := pathloc.Parse(selPath)
	if err != nil {
		a.setErrorMessage("Cannot open path", err)
		return pathloc.Path{}, "", false
	}
	if p.SelectedStripRows()[p.Strip.Cursor].Group {
		return loc, "", true
	}
	dir = loc.Up()
	if dir.Equal(loc) || dir.IsZero() {
		a.setTransientMessage("Cannot open parent of root", ui.MessageUrgencyWarn)
		return pathloc.Path{}, "", false
	}
	return dir, panel.SelectName(dir, loc.String(), loc.Base()), true
}

// navigatePanelToDirectory loads dirPath into panelID's listing and navigation history.
func (a *App) navigatePanelToDirectory(panelID int, dirPath, selectedName string) error {
	p := a.panelByID(panelID)
	vr := a.panelViewportRows(panelID)
	loc, err := pathloc.Parse(dirPath)
	if err != nil {
		return err
	}
	return p.NavigateToPath(loc, selectedName, vr)
}

// openPathInInactivePanel navigates the inactive panel to loc with the cursor on selectedName,
// reporting a failure under errTitle and turning latched sync off. When that panel already shows
// loc it is left untouched so its cursor (preselected row) does not move. ok is false on failure.
func (a *App) openPathInInactivePanel(loc pathloc.Path, selectedName, errTitle string) (ok bool) {
	return a.openInInactivePanel(loc, errTitle, func(p *panel.State, rows int) error {
		return p.NavigateToPath(loc, selectedName, rows)
	})
}

// openRowInInactivePanel is openPathInInactivePanel for a directory row of the active panel; ghost
// is as in panel.State.NavigateToRow.
func (a *App) openRowInInactivePanel(loc pathloc.Path, ghost bool, errTitle string) (ok bool) {
	if ghost && a.panelByID(a.otherBrowserPanelID()).Path.Equal(loc.Local()) {
		loc = loc.Local() // the real directory is shown already
	}
	return a.openInInactivePanel(loc, errTitle, func(p *panel.State, rows int) error {
		return p.NavigateToRow(loc, ghost, rows)
	})
}

func (a *App) openInInactivePanel(loc pathloc.Path, errTitle string, navigate func(p *panel.State, rows int) error) (ok bool) {
	id := a.otherBrowserPanelID()
	if p := a.panelByID(id); !p.Path.Equal(loc) {
		if err := navigate(p, a.panelViewportRows(id)); err != nil {
			a.setErrorMessage(errTitle, err)
			return false
		}
	}
	if a.disableSyncFollowIfEnabled() {
		a.setTransientMessage("Open in other panel — sync disabled", ui.MessageUrgencyWarn)
	}
	return true
}

// navigatePanelToAncestor loads the directory depth levels above panelID's path, with the cursor
// on the child it came from (as nav.parent does for one level).
func (a *App) navigatePanelToAncestor(panelID, depth int) error {
	p := a.panelByID(panelID)
	child, loc := p.Path, p.Path
	for range depth {
		child, loc = loc, loc.Up()
	}
	if loc.IsZero() || loc.Equal(child) {
		return nil
	}
	return p.NavigateToPath(loc, panel.SelectName(loc, child.String(), child.Base()), a.panelViewportRows(panelID))
}

// disableSyncFollowIfEnabled turns off latched panel sync; returns whether it was on.
func (a *App) disableSyncFollowIfEnabled() bool {
	if !a.model.Inactive.Sync {
		return false
	}
	a.updateInactivePanel(func(s *ui.InactivePanelState) { s.Sync = false })
	return true
}

// toggleSyncFollow flips latched panel sync on the active panel with mutual exclusion:
// if the active panel already drives a visible follower, sync is disabled; otherwise quick view
// ends in both panels, the inactive column is shown and the active panel becomes the driver.
// Enabling fires one immediate sync hop so the follower lands on the highlighted folder right away.
func (a *App) toggleSyncFollow() {
	if a.model.ViewMode != ui.ViewBrowser {
		return
	}
	active := a.model.ActivePanel
	if a.model.Inactive.Syncs(active) {
		a.disableSyncFollowIfEnabled()
		a.setTransientMessage("Sync disabled", ui.MessageUrgencyInfo)
		return
	}
	prev := a.model.Inactive
	a.updateInactivePanel(func(s *ui.InactivePanelState) {
		*s = ui.InactivePanelState{Sync: true, SyncDriver: active}
	})
	arrow, driver, follower := a.syncFollowToastParts(active)
	msg, urgency := fmt.Sprintf("Sync: %s %s %s", driver, arrow, follower), ui.MessageUrgencyInfo
	switch {
	case prev.QuickView != [2]bool{}:
		msg, urgency = msg+" — quick view disabled", ui.MessageUrgencyWarn
	case prev.Hidden:
		msg += " — panel shown"
	}
	a.setTransientMessage(msg, urgency)
	a.syncFollowFromActive()
}

// reconcileQuickFilterRestore completes quick-filter restores that CancelFilter deferred, for the
// browser panels and the focused panel (an embedded view panel).
func (a *App) reconcileQuickFilterRestore() {
	for _, id := range []int{ui.PrimaryPanel, ui.SecondaryPanel} {
		if p := a.panelByID(id); p != nil {
			p.SettleQuickFilter(a.panelViewportRows(id))
		}
	}
	if p := a.focusedPanel(); p != nil {
		p.SettleQuickFilter(a.focusedViewportRows())
	}
}

// reconcileAfterEvent runs after each input event in Run(). It re-establishes derived
// UI invariants. Each invariant must be idempotent (a no-op when state is already
// consistent). New invariants belong here, not sprinkled at call sites: any code path
// that mutates panel state automatically triggers them via the Run-loop chokepoint.
func (a *App) reconcileAfterEvent() {
	a.reconcileQuickFilterRestore()
	a.reconcileQuickViewDisplay()
	a.reconcileTerminalStripScroll()
	a.reconcileSelectedStripFocus()
	a.jobsCtrl.ReconcileJobsViewExit()
	a.reconcileSelectionSizeScans(ui.PrimaryPanel)
	a.reconcileSelectionSizeScans(ui.SecondaryPanel)
	a.dialogCtrl.ReconcileDeleteDialogScans()
	a.dialogCtrl.ReconcilePendingPanelFocus()
	a.reconcileFindDialogSelectionSizeScans()
	a.updateGroupSelectPreview()
	a.handlePanelDirChanged(ui.PrimaryPanel)
	a.handlePanelDirChanged(ui.SecondaryPanel)
	a.handleMetaIdleSortPanelDirChanged(ui.PrimaryPanel)
	a.handleMetaIdleSortPanelDirChanged(ui.SecondaryPanel)
	a.metaCtrl.HandlePanelDirChanged(ui.PrimaryPanel)
	a.metaCtrl.HandlePanelDirChanged(ui.SecondaryPanel)
	a.metaCtrl.ReconcileForPanel(ui.PrimaryPanel)
	a.metaCtrl.ReconcileForPanel(ui.SecondaryPanel)
	a.reconcileIndexAutoScan(ui.PrimaryPanel)
	a.reconcileIndexAutoScan(ui.SecondaryPanel)
	a.fileindexCtrl.ReconcileCopiesTooltip()
	// Panel sync reads the driver's highlight after idle-sort / meta hooks may adjust cursors.
	if !a.syncFollowNav.Held() {
		a.syncFollowFromActive()
	}
	a.previewCtrl.SchedulePrefetchFromActivePanel()
	a.reconcileDedupPanel()
	a.reconcileCopiesPanel()
	a.dedupCtrl.ReconcileStripFocus()
	if a.model.ViewMode == ui.ViewDedup {
		// Marks resize the Selected strip and with it the tree: keep the focused pane's cursor in its rect.
		a.dedupCtrl.EnsureSelectionVisible(a.dedupVisibleRows())
	}
	a.previewCtrl.ReconcileQuickViewPreview()
	a.previewCtrl.ReconcileCarouselFilePreview()
	a.previewCtrl.ReconcileCarouselSidePreview(ui.PrimaryPanel)
	a.previewCtrl.ReconcileCarouselSidePreview(ui.SecondaryPanel)
	a.reconcileTabRowScroll()
	a.reconcilePathFieldTabs()
	a.reconcileDirWatch()
}

// reconcilePathFieldTabs checks the stored tabs once when a dialog's path field gains focus, where
// the tab keys type their paths: the watcher misses a renamed parent and remote changes.
func (a *App) reconcilePathFieldTabs() {
	focused := a.dialogCtrl.PathPickerHostFooterEligible()
	if focused && !a.pathFieldFocused {
		a.pruneVanished()
	}
	a.pathFieldFocused = focused
}

// reconcileTabRowScroll re-clamps panel scroll when a tab row appears or goes, as when quick view
// is switched on or off, so the cursor stays visible.
func (a *App) reconcileTabRowScroll() {
	primary, secondary := a.model.TabRows()
	if rows := [2]bool{primary, secondary}; rows != a.lastTabRows {
		a.lastTabRows = rows
		a.ensurePanelsVisible()
	}
}

// reconcileTerminalStripScroll re-clamps panel scroll when the terminal strip changes
// height (open, close, grow, shrink, run-for-each wake), so the cursor stays visible.
func (a *App) reconcileTerminalStripScroll() {
	if rows := a.terminalLayoutRows(); rows != a.lastTerminalRows {
		a.lastTerminalRows = rows
		a.ensurePanelsVisible()
	}
}

// syncFollowTargetPath returns the absolute directory path the follower should mirror when
// the driver panel is active. When keyboard focus is on the selected strip, the strip row
// wins so sync matches what the user is steering; otherwise the file-list cursor row is used.
func (a *App) syncFollowTargetPath(driver *panel.State) (string, bool) {
	if a.model.ActiveSubFocus == ui.SubFocusSelectedStrip && driver.SelectedStripCount() > 0 {
		p, ok := driver.SelectedPathAtStripIndex(driver.Strip.Cursor)
		if !ok {
			return "", false
		}
		p = pathloc.Canonical(p)
		if p == "" {
			return "", false
		}
		dirLoc, _, err := driver.StripNavTarget(p)
		if err != nil {
			return "", false
		}
		target := pathloc.Canonical(dirLoc.String())
		if target == "" {
			return "", false
		}
		return target, true
	}
	entry, ok := driver.CurrentEntry()
	if !ok || entry.Type != localfs.EntryDirectory {
		return "", false
	}
	return pathloc.Canonical(entry.Path), true
}

// syncFollowFromActive mirrors the active panel's highlighted directory into the inactive panel
// when the active panel drives latched sync. Uses panel.State.Load (no NavigateTo) so the
// follower's directory history is left intact. Non-directory cursor entries are silent no-ops.
// Idempotent: when the follower already sits at the target path it returns without work.
func (a *App) syncFollowFromActive() {
	if a.model.ViewMode != ui.ViewBrowser {
		return
	}
	a.commandsMu.RLock()
	previewOpen := a.model.FilePreview.Open || a.model.QuickViewDisplayActive()
	a.commandsMu.RUnlock()
	if previewOpen {
		return
	}
	if !a.model.Inactive.Syncs(a.model.ActivePanel) {
		return
	}
	driver := a.activeBrowserPanel()
	targetPath, ok := a.syncFollowTargetPath(driver)
	if !ok {
		return
	}
	followerID := a.otherBrowserPanelID()
	follower := a.panelByID(followerID)
	if pathloc.Canonical(follower.PathString()) == targetPath {
		return
	}
	// A load to targetPath already in flight is left alone: re-issuing it every reconcile pass
	// would bump the async-load generation and drop each result before it lands, so a slow
	// follower listing could never complete while any other event kept the loop busy.
	if follower.Loading.Pending() && pathloc.Canonical(follower.Loading.Path()) == targetPath {
		return
	}
	if a.pathVolumeContendsWithActiveJob(targetPath) {
		return
	}
	if err := follower.Load(targetPath); err != nil {
		return
	}
	follower.EnsureCursorInViewport(a.panelViewportRows(followerID))
}

func listNavAction(actionID string) bool {
	switch actionID {
	case keymap.ActionNavUp, keymap.ActionNavDown,
		keymap.ActionNavPageUp, keymap.ActionNavPageDown,
		keymap.ActionNavTop, keymap.ActionNavBottom:
		return true
	default:
		return false
	}
}

// browserFolderChangeNavAction reports whether actionID changes the active panel's current
// directory (as opposed to just moving the cursor within it). Kept separate from
// listNavAction, which also drives the held-nav debounces (sync-follow, dedup view) — a distinct
// concern that folder-change actions should not affect.
func browserFolderChangeNavAction(actionID string) bool {
	switch actionID {
	case keymap.ActionNavOpen, keymap.ActionNavOpenCurrent, keymap.ActionNavParent:
		return true
	default:
		return false
	}
}

// panelSyncFollowNavCoalesceContext is true when latched sync should mirror the file-list cursor
// (not the selected strip) from the active driver panel.
func (a *App) panelSyncFollowNavCoalesceContext() bool {
	return a.model.ViewMode == ui.ViewBrowser &&
		a.model.Inactive.Syncs(a.model.ActivePanel) &&
		a.model.ActiveSubFocus == ui.SubFocusFileList &&
		!a.inQuickFilterUI()
}

// panelSyncFollowHeldListNav is true when this key event will move the file-list cursor via
// the normal browser dispatch path (used to extend debounced sync vs clearing it).
func (a *App) panelSyncFollowHeldListNav(resolvedAction string, event *tcell.EventKey) bool {
	if !listNavAction(resolvedAction) {
		return false
	}
	if a.inputMode() != InputModeNormal {
		return false
	}
	if a.model.ViewMode != ui.ViewBrowser || a.model.ActiveSubFocus != ui.SubFocusFileList {
		return false
	}
	if a.inQuickFilterUI() {
		return false
	}
	if a.shouldStartFilter(event) {
		return false
	}
	return true
}

// clearPanelSyncFollowNavCoalesce stops pending follower sync and allows reconcile to mirror again.
func (a *App) clearPanelSyncFollowNavCoalesce() {
	a.syncFollowNav.Clear()
}

func (a *App) armPanelSyncFollowNavCoalesceAfterListNav() {
	if a.config.UI.KeyRepeatDebounceMS <= 0 {
		return
	}
	if !a.panelSyncFollowNavCoalesceContext() {
		return
	}
	delay := time.Duration(a.config.UI.KeyRepeatDebounceMS) * time.Millisecond
	a.syncFollowNav.Arm(delay, func() {
		_ = tcellshim.Wake(a.screen, syncFollowNavFlushPayload{})
	})
}

// applyPanelSyncFollowNavFlush runs after the nav debounce elapses; returns whether a repaint is needed.
func (a *App) applyPanelSyncFollowNavFlush() bool {
	if a.syncFollowNav.Held() {
		return false // re-armed after this flush was posted
	}
	a.syncFollowFromActive()
	return true
}

// tryDispatchSelectedStrip handles actions while the selected strip has keyboard focus.
func (a *App) tryDispatchSelectedStrip(actionID string) bool {
	if a.model.ViewMode != ui.ViewBrowser || a.model.ActiveSubFocus != ui.SubFocusSelectedStrip {
		return false
	}
	vr := a.selectedStripViewportRows(a.model.ActivePanel)
	p := a.focusedPanel()
	switch actionID {
	case keymap.ActionNavUp:
		p.MoveSelectedStrip(-1, vr)
	case keymap.ActionNavDown:
		p.MoveSelectedStrip(1, vr)
	case keymap.ActionNavPageUp:
		step := vr
		if step < 1 {
			step = 1
		}
		p.MoveSelectedStrip(-step, vr)
	case keymap.ActionNavPageDown:
		step := vr
		if step < 1 {
			step = 1
		}
		p.MoveSelectedStrip(step, vr)
	case keymap.ActionNavTop:
		p.SelectedStripTop(vr)
	case keymap.ActionNavBottom:
		p.SelectedStripBottom(vr)
	case keymap.ActionPanelSelectToggle:
		p.ToggleOrRemoveStripSelection()
		if p.SelectedStripCount() == 0 {
			p.CancelStripFilter(0)
			a.model.ActiveSubFocus = ui.SubFocusFileList
		}
	case keymap.ActionPanelFocusSelected:
		a.toggleSelectedStripFocus()
	case keymap.ActionPanelSwitch:
		a.switchPanelOrPreviewFocus()
	case keymap.ActionPanelClearSelection:
		p.CancelStripFilter(0)
		p.ClearSelection()
		a.model.ActiveSubFocus = ui.SubFocusFileList
		a.setTransientMessage("Selection cleared", ui.MessageUrgencyInfo)
	case keymap.ActionNavOpen, keymap.ActionNavOpenCurrent:
		a.navigateFromSelectedStrip()
	case keymap.ActionOpenInPrimary, keymap.ActionOpenInSecondary:
		if a.openInPanelID(actionID) == a.model.ActivePanel {
			a.navigateFromSelectedStrip()
		} else {
			a.openSelectedStripInInactive()
		}
	case keymap.ActionPanelSelectedToggleTree:
		a.toggleSelectedStripTree()
	case keymap.ActionPanelTreeExpand:
		p.Strip.Expand(p.SelectedStripRows())
		p.EnsureSelectedStripCursorVisible(vr)
	case keymap.ActionPanelTreeCollapse:
		p.Strip.Collapse(p.SelectedStripRows())
		p.EnsureSelectedStripCursorVisible(vr)
	case keymap.ActionPanelTreeCollapseAll, keymap.ActionPanelTreeCollapseAllFull,
		keymap.ActionPanelTreeExpandAllShallow, keymap.ActionPanelTreeExpandAllFull:
		switch rows := p.SelectedStripRows(); actionID {
		case keymap.ActionPanelTreeCollapseAll:
			p.Strip.CollapseLevel(rows)
		case keymap.ActionPanelTreeCollapseAllFull:
			p.Strip.CollapseAll(p.SelectedStripTreeNodes, rows)
		case keymap.ActionPanelTreeExpandAllShallow:
			p.Strip.ExpandLevel(rows)
		default:
			p.Strip.ExpandAll(rows)
		}
		p.RestoreStripCursor()
		p.EnsureSelectedStripCursorVisible(vr)
	case keymap.ActionPanelToggleSync:
		return false
	case keymap.ActionAppLeaderMenu, keymap.ActionPanelSelectParentDirs, keymap.ActionPanelOpenSelectedRoot,
		keymap.ActionFileDelete, keymap.ActionFileFlatten, keymap.ActionFileUnflatten, keymap.ActionFileRunForEach:
		// Handled by dispatch(); they act on the panel selection, which is non-empty here.
		return false
	case keymap.ActionPanelViMotionToggle:
		// panel.vi-motion-toggle must still flip vi-motion mode while the strip is focused,
		// same as the file list.
		return false
	case keymap.ActionFileView, keymap.ActionFileEdit:
		// Same handlers as the file list (OpenFilePreviewFullscreen / EditActiveFile),
		// targeting the highlighted strip row via ActiveSubFocus resolution.
		return false
	default:
		if actionID != "" {
			return true
		}
		return false
	}
	return true
}

func (a *App) ensurePanelsVisible() {
	if a.model.ViewMode == ui.ViewMessages {
		a.ensureMessagesViewSelectionVisible()
		return
	}
	width, height := a.screen.Size()
	layout := a.layoutForTerminalSize(width, height)
	if layout.TooSmall {
		a.model.Primary.EnsureCursorInViewport(0)
		a.model.Secondary.EnsureCursorInViewport(0)
		return
	}
	a.model.Primary.EnsureCursorInViewport(a.panelViewportRows(ui.PrimaryPanel))
	a.model.Secondary.EnsureCursorInViewport(a.panelViewportRows(ui.SecondaryPanel))
}

// otherBrowserPanelID is the browser column that is not active: the twin-panel pairing latched
// sync, swap, compare, quick view, carousel, hide-inactive and layout use.
func (a *App) otherBrowserPanelID() int {
	return ui.OtherPanel(a.model.ActivePanel)
}

// otherBrowserPanel is the panel.State of otherBrowserPanelID.
func (a *App) otherBrowserPanel() *panel.State {
	return a.panelByID(a.otherBrowserPanelID())
}

// tryDispatchNavigation handles list-navigation and directory-navigation actions.
// handled reports whether actionID was consumed; quit reports whether the app should exit
// (only ActionNavOpen and ActionNavOpenCurrent can request this, via handleNavOpen/handleChooserOpen).
func (a *App) tryDispatchNavigation(actionID string) (handled, quit bool) {
	viewportRows := a.focusedViewportRows()
	activePanel := a.focusedPanel()
	switch actionID {
	case keymap.ActionNavUp:
		a.doListNav(func() { activePanel.Move(-1, viewportRows) })
	case keymap.ActionNavDown:
		a.doListNav(func() { activePanel.Move(1, viewportRows) })
	case keymap.ActionNavPageUp:
		a.doListNav(func() { activePanel.Page(-1, viewportRows) })
	case keymap.ActionNavPageDown:
		a.doListNav(func() { activePanel.Page(1, viewportRows) })
	case keymap.ActionNavTop:
		a.doListNav(func() { activePanel.Top(viewportRows) })
	case keymap.ActionNavBottom:
		a.doListNav(func() { activePanel.Bottom(viewportRows) })
	case keymap.ActionNavOpen:
		return true, a.handleNavOpen(activePanel, viewportRows, true)
	case keymap.ActionNavOpenCurrent:
		return true, a.handleNavOpen(activePanel, viewportRows, false)
	case keymap.ActionOpenInPrimary, keymap.ActionOpenInSecondary,
		keymap.ActionPanelOpenDirInOther, keymap.ActionPanelOpenDirInOtherFocus, keymap.ActionPanelOpenDirInOtherNewTab:
		if a.model.ViewMode != ui.ViewBrowser {
			break
		}
		// Slot-based variants follow on-screen position: pointing at the active panel's own slot is a no-op.
		if (actionID == keymap.ActionOpenInPrimary || actionID == keymap.ActionOpenInSecondary) &&
			a.openInPanelID(actionID) == a.model.ActivePanel {
			break
		}
		entry, ok := activePanel.CurrentEntry()
		if !ok || !entry.ResolvesToDir() {
			break
		}
		loc, err := pathloc.Parse(entry.Path)
		if err != nil {
			a.setErrorMessage("Open in other panel failed", err)
			break
		}
		ghost := activePanel.IsGhostPath(entry.Path)
		if actionID == keymap.ActionPanelOpenDirInOtherNewTab {
			if !a.openInNewTabOfInactivePanel(loc, ghost) {
				break
			}
		} else if !a.openRowInInactivePanel(loc, ghost, "Open in other panel failed") {
			break
		}
		if actionID == keymap.ActionPanelOpenDirInOtherFocus {
			a.switchPanel()
		} else {
			activePanel.CycleFilterMatch(1, viewportRows)
		}
	case keymap.ActionPanelOpenActivePathInOther:
		if a.model.ViewMode != ui.ViewBrowser {
			break
		}
		a.openPathInInactivePanel(activePanel.Path, "", "Open current path in other panel failed")
	case keymap.ActionPanelOpenActivePathInOtherNewTab:
		if a.model.ViewMode != ui.ViewBrowser {
			break
		}
		a.openInNewTabOfInactivePanel(activePanel.Path, false)
	case keymap.ActionPanelOpenParentInOther:
		cur := activePanel.Path
		parent := cur.Up()
		if a.model.ViewMode != ui.ViewBrowser || cur.IsZero() || parent.IsZero() || parent.Equal(cur) {
			break
		}
		a.openPathInInactivePanel(parent, panel.SelectName(parent, cur.String(), cur.Base()), "Open parent in other panel failed")
	case keymap.ActionNavParent:
		if err := activePanel.Parent(viewportRows); err != nil {
			a.setErrorMessage("Parent failed", err)
		}
	case keymap.ActionNavHome:
		if a.model.UserHomeDir == "" {
			break
		}
		if err := a.navigatePanelToDirectory(a.focusedPanelID(), a.model.UserHomeDir, ""); err != nil {
			a.setErrorMessage("Navigate to home failed", err)
		}
	case keymap.ActionNavForward, keymap.ActionNavBackward:
		a.stepPanelHistory(activePanel, actionID, viewportRows)
	default:
		return false, false
	}
	return true, false
}

// stepPanelHistory moves p one step through its directory history for nav.forward or nav.backward.
func (a *App) stepPanelHistory(p *panel.State, action string, viewportRows int) {
	step, label := p.HistoryBackward, "Backward history failed"
	if action == keymap.ActionNavForward {
		step, label = p.HistoryForward, "Forward history failed"
	}
	if _, warning, err := step(viewportRows); err != nil {
		a.setErrorMessage(label, err)
	} else if warning != "" {
		a.setTransientMessage(warning, ui.MessageUrgencyWarn)
	}
}

// announceRange shows the shared range-select toast for res (nothing for RangeNone).
func (a *App) announceRange(res primitive.RangeResult, added int) {
	key := a.keys.Global.MenuBindingLabel(keymap.ActionPanelSelectRange)
	if msg := primitive.RangeMessage(res, added, key); msg != "" {
		a.setTransientMessage(msg, ui.MessageUrgencyInfo)
	}
}

// tryDispatchSelectionActions handles panel selection actions (toggle/group/invert/clear/stash).
func (a *App) tryDispatchSelectionActions(actionID string) bool {
	viewportRows := a.focusedViewportRows()
	activePanel := a.focusedPanel()
	switch actionID {
	case keymap.ActionPanelSelectToggle:
		_, conflicts := activePanel.ToggleSelectionAndAdvance(viewportRows)
		if conflicts {
			a.setTransientMessage("Removed conflicting selections", ui.MessageUrgencyWarn)
		}
	case keymap.ActionPanelSelectRange:
		anchored, added, conflicts := activePanel.MarkRange(viewportRows)
		switch {
		case anchored && activePanel.RangeAnchor != "":
			a.announceRange(primitive.RangeStarted, 0)
		case anchored:
			a.announceRange(primitive.RangeDone, added)
			if conflicts {
				a.setTransientMessage("Removed conflicting selections", ui.MessageUrgencyWarn)
			}
		}
	case keymap.ActionGitStage:
		a.gitIndexActive(gitStage)
	case keymap.ActionGitUnstage:
		a.gitIndexActive(gitUnstage)
	case keymap.ActionGitUntrack:
		a.gitIndexActive(gitUntrack)
	case keymap.ActionPanelSelectGroup:
		a.openGroupSelect("select", "panel")
	case keymap.ActionPanelUnselectGroup:
		a.openGroupSelect("unselect", "panel")
	case keymap.ActionPanelInvertSelection:
		activePanel.InvertSelection()
		a.setTransientMessage("Selection inverted", ui.MessageUrgencyInfo)
	case keymap.ActionPanelClearSelection:
		activePanel.ClearSelection()
		a.setTransientMessage("Selection cleared", ui.MessageUrgencyInfo)
	case keymap.ActionPanelStashToggle:
		a.togglePanelSelectionStash()
	case keymap.ActionPanelPinToggle:
		a.pinCtrl.ToggleActivePanelCursor()
	default:
		return false
	}
	return true
}

// tryDispatchPanelLayout handles panel sort/column-profile/carousel/zoom/split/hidden-file actions.
func (a *App) tryDispatchPanelLayout(actionID string) bool {
	viewportRows := a.focusedViewportRows()
	activePanel := a.focusedPanel()
	switch actionID {
	case keymap.ActionPanelToggleHideInactive:
		a.toggleHideInactivePanel()
	case keymap.ActionPanelSortDialog:
		a.openSortDialog()
	case keymap.ActionPanelCycleSort:
		activePanel.CycleSort(viewportRows)
		a.setTransientMessage(fmt.Sprintf("Sort: %s", activePanel.Sort.Mode.String()), ui.MessageUrgencyInfo)
	case keymap.ActionPanelCycleColumnProfile:
		if a.model.ViewMode == ui.ViewBrowser { // meta columns are a browser-column feature
			a.metaCtrl.CycleProfile(a.model.ActivePanel)
		}
	case keymap.ActionPanelToggleCarousel:
		if a.model.ViewMode == ui.ViewBrowser { // carousel view is a browser-column feature
			a.toggleCarousel(a.model.ActivePanel, false)
		}
	case keymap.ActionPanelToggleTree:
		if a.toggleTreeForPanel(activePanel, viewportRows) {
			a.setTransientMessage("Tree view is not available in carousel view", ui.MessageUrgencyInfo)
		}
	case keymap.ActionPanelTreeExpand:
		if a.expandTreeForPanel(activePanel, viewportRows) {
			a.setTransientMessage("Tree view is not available in carousel view", ui.MessageUrgencyInfo)
		}
	case keymap.ActionPanelTreeCollapse:
		a.collapseTreeForPanel(activePanel, viewportRows)
	case keymap.ActionPanelTreeCollapseAll:
		a.collapseAllTreeForPanel(activePanel, viewportRows)
	case keymap.ActionPanelTreeCollapseAllFull:
		a.collapseAllTreeFullyForPanel(activePanel, viewportRows)
	case keymap.ActionPanelTreeExpandAllShallow:
		if a.expandAllTreeShallowForPanel(activePanel, viewportRows) {
			a.setTransientMessage("Tree view is not available in carousel view", ui.MessageUrgencyInfo)
		}
	case keymap.ActionPanelTreeExpandAllFull:
		if a.expandAllTreeFullyForPanel(activePanel, viewportRows) {
			a.setTransientMessage("Tree view is not available in carousel view", ui.MessageUrgencyInfo)
		}
	case keymap.ActionPanelTreePrevSiblingDir:
		activePanel.JumpTreeSiblingDir(-1, viewportRows)
	case keymap.ActionPanelTreeNextSiblingDir:
		activePanel.JumpTreeSiblingDir(1, viewportRows)
	case keymap.ActionPanelToggleZoomActivePanel:
		a.toggleZoomActivePanelGuarded()
	case keymap.ActionPanelToggleSplitOrientation:
		a.togglePaneSplitOrientation()
	case keymap.ActionPanelSwapPanes:
		a.toggleSwapPanes()
	case keymap.ActionPanelReverseSort:
		activePanel.ToggleSortReverse(viewportRows)
		direction := "ascending"
		if activePanel.Sort.Reverse {
			direction = "descending"
		}
		a.setTransientMessage(fmt.Sprintf("Sort %s (%s)", direction, activePanel.Sort.Mode.String()), ui.MessageUrgencyInfo)
	case keymap.ActionPanelToggleHidden:
		if err := a.toggleHiddenGlobal(); err != nil {
			a.setErrorMessage("Toggle hidden failed", err)
		}
	case keymap.ActionPanelCloseTab:
		// While a quick filter is open the key stays with it (see quickFilterRetainsKey).
		if !a.inQuickFilterUI() {
			a.closeTab(a.model.ActivePanel)
		}
	case keymap.ActionPanelNextTab:
		a.cycleTab(a.model.ActivePanel, 1)
	case keymap.ActionPanelPrevTab:
		a.cycleTab(a.model.ActivePanel, -1)
	default:
		if slot, ok := keymap.PanelTabSlot(actionID); ok {
			a.selectTab(a.model.ActivePanel, slot)
			return true
		}
		if slot, ok := keymap.PanelMoveTabSlot(actionID); ok {
			a.moveTabToOtherPanel(slot)
			return true
		}
		return false
	}
	return true
}

// toggleTreeForPanel enables tree layout on target (seeding it from the current flat listing)
// if not already active, then toggles expand/collapse on the directory under target's cursor —
// so pressing Space on a not-yet-tree panel both switches to tree view and opens that row in
// one step. Returns true when blocked by CarouselMode (single entry point for both the direct
// keybinding dispatch and the scoped Left/Right menu item; see activateScopedPanelMenu).
func (a *App) toggleTreeForPanel(target *panel.State, viewportRows int) (blocked bool) {
	if target.ListLayout != panel.ListLayoutTree {
		if !target.SetListLayout(panel.ListLayoutTree, viewportRows) {
			return true
		}
	}
	if err := target.ToggleTreeExpand(viewportRows); err != nil {
		a.setErrorMessage("Toggle tree failed", err)
	}
	return false
}

// expandTreeForPanel enables tree layout on target if not already active, then expands the
// directory under the cursor. Mirrors toggleTreeForPanel's auto-enable step; see its doc comment.
func (a *App) expandTreeForPanel(target *panel.State, viewportRows int) (blocked bool) {
	if target.ListLayout != panel.ListLayoutTree {
		if !target.SetListLayout(panel.ListLayoutTree, viewportRows) {
			return true
		}
	}
	if err := target.ExpandTreeCursorRow(viewportRows); err != nil {
		a.setErrorMessage("Expand failed", err)
	}
	return false
}

// collapseTreeForPanel collapses the directory under the cursor. Unlike expandTreeForPanel, it
// never auto-enables tree mode: there is nothing to collapse if tree mode was never on.
func (a *App) collapseTreeForPanel(target *panel.State, viewportRows int) {
	if err := target.CollapseTreeCursorRow(viewportRows); err != nil {
		a.setErrorMessage("Collapse failed", err)
	}
}

// collapseAllTreeForPanel collapses one expand-all level on target. Never auto-enables tree mode.
func (a *App) collapseAllTreeForPanel(target *panel.State, viewportRows int) {
	target.CollapseAllTree(viewportRows)
}

// collapseAllTreeFullyForPanel clears all expand state on target. Never auto-enables tree mode.
func (a *App) collapseAllTreeFullyForPanel(target *panel.State, viewportRows int) {
	target.CollapseAllTreeFully(viewportRows)
}

// expandAllTreeShallowForPanel enables tree layout on target if not already active, then deepens
// the whole tree by one level (up to depth 5). Further presses show an info toast.
func (a *App) expandAllTreeShallowForPanel(target *panel.State, viewportRows int) (blocked bool) {
	if target.ListLayout != panel.ListLayoutTree {
		if !target.SetListLayout(panel.ListLayoutTree, viewportRows) {
			return true
		}
	}
	if err := target.ExpandAllTreeShallow(viewportRows); err != nil {
		if errors.Is(err, panel.ErrExpandAllDepthLimit) {
			a.setTransientMessage("Expand all is limited to depth 5", ui.MessageUrgencyInfo)
			return false
		}
		a.setErrorMessage("Expand all failed", err)
		return false
	}
	return false
}

// expandAllTreeFullyForPanel enables tree layout on target if not already active, then expands
// the whole tree straight to the maximum depth (5) in one action — the expand-side mirror of
// collapseAllTreeFullyForPanel.
func (a *App) expandAllTreeFullyForPanel(target *panel.State, viewportRows int) (blocked bool) {
	if target.ListLayout != panel.ListLayoutTree {
		if !target.SetListLayout(panel.ListLayoutTree, viewportRows) {
			return true
		}
	}
	if err := target.ExpandAllTreeFully(viewportRows); err != nil {
		if errors.Is(err, panel.ErrExpandAllDepthLimit) {
			a.setTransientMessage("Expand all is limited to depth 5", ui.MessageUrgencyInfo)
			return false
		}
		if errors.Is(err, panel.ErrExpandAllRowLimit) {
			a.setTransientMessage("Expand all stopped: too many entries (limit 20,000)", ui.MessageUrgencyInfo)
			return false
		}
		a.setErrorMessage("Expand all failed", err)
		return false
	}
	return false
}

// toggleZoomActivePanelGuarded toggles active-panel zoom unless quick view/preview is
// active, carousel mode is on, or the terminal size is below the configured zoom threshold.
func (a *App) toggleZoomActivePanelGuarded() {
	if a.previewCtrl.FilePreviewOpen() || a.model.QuickViewDisplayActive() {
		a.setTransientMessage("Zoom disabled while quick view or preview is active", ui.MessageUrgencyInfo)
		return
	}
	activePanel := a.activeBrowserPanel()
	if activePanel.CarouselMode {
		a.setTransientMessage("Panel zoom is always on in carousel view", ui.MessageUrgencyInfo)
		return
	}
	tw, th := a.screen.Size()
	orientation := a.effectivePaneSplitOrientation()
	if orientation == ui.SplitVertical {
		if a.zoomActivePanelSuppressedByTerminalHeight(th) {
			a.setTransientMessage(fmt.Sprintf(
				"Panel zoom unavailable (terminal height ≥ %d)",
				a.config.UI.Zoom.MaxHeight,
			), ui.MessageUrgencyInfo)
			return
		}
	} else if a.zoomActivePanelSuppressedByNameWidth(tw) {
		a.setTransientMessage("Panel zoom unavailable (file name column wide enough)", ui.MessageUrgencyInfo)
		return
	}
	a.toggleRuntimeZoomActivePanel()
}
