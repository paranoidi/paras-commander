package jobs

import (
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/jobbridge"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/oplog"
	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/menu"
)

func New(d Deps) *Handler {
	return &Handler{
		host:     d.Host,
		screen:   d.Screen,
		model:    d.Model,
		state:    d.State,
		config:   d.Config,
		keys:     d.Keys,
		keysJobs: d.KeysJobs,
	}
}

func (h *Handler) ToggleJobsView() {
	if h.model.ViewMode == ui.ViewJobs {
		h.closeJobsView()
		return
	}
	h.OpenJobsView()
}

// OpenJobsView switches to the jobs screen.
func (h *Handler) OpenJobsView() {
	h.model.ViewMode = ui.ViewJobs
	h.model.ActiveSubFocus = ui.SubFocusFileList
	h.model.MenuDefinitions = menu.JobsDefinitions(h.keys, h.keysJobs)
	h.model.Menu.ActiveMenu = menu.DefaultIndexJobs()
	h.model.JobsView = ui.JobsViewState{}
	if h.listStale {
		h.SyncJobsList()
	} else if len(h.model.JobsList) == 0 {
		h.SyncJobsList()
	}
	h.focusJobsViewOnFirstPendingBlocker()
}

func (h *Handler) focusJobsViewOnFirstPendingBlocker() {
	if idx := ui.FirstJobEntryWaitingDecisionIndex(h.model.JobsList); idx >= 0 {
		h.model.JobsView.Selected, h.model.JobsView.SelectedSub = idx, 0
		h.model.JobsView.FocusPane = 1
		h.model.JobsView.ConflictButtonFocus = 0
		h.model.JobsView.DetailScroll = 0
		h.model.JobsView.MessagesScroll, h.model.JobsView.MessagesSelected = 0, 0
		h.model.JobsView.OpsScroll = 0
	}
	h.ensureJobsViewSelectionVisible()
}

func (h *Handler) closeJobsView() {
	h.model.ViewMode = ui.ViewBrowser
	h.model.ActiveSubFocus = ui.SubFocusFileList
	h.model.MenuDefinitions = menu.BrowserDefinitions(h.keys, h.host.DevMode())
	h.model.Menu.ActiveMenu = menu.DefaultIndex()
	h.model.JobsView = ui.JobsViewState{}
	h.model.JobsResultFilterDialog = dialog.JobsResultFilterDialogState{}
	h.stopOpsWork()
}

// ReconcileJobsViewExit runs once the jobs view has been left: it marks finished jobs seen and
// wakes the handler for a panel re-list held while the view covered the file lists
// (ApplyRefreshes). It is a reconciler hook rather than part of closeJobsView because other
// views assign ViewMode directly, leaving the jobs view without calling closeJobsView.
// Idempotent and cheap.
func (h *Handler) ReconcileJobsViewExit() {
	if h.model.ViewMode == ui.ViewJobs {
		h.jobsViewVisited = true
		return
	}
	if h.jobsViewVisited {
		h.jobsViewVisited = false
		h.state.MarkFinishedSeen()
		if h.refreshDestListing || h.refreshSourceListing {
			h.postJobsWakeImmediate()
		}
	}
}

func (h *Handler) applyJobsRetention() {
	h.state.ApplyRetention(jobs.RetentionPolicy{
		ShowFinished: h.config.Jobs.ShowFinished,
		KeepFinished: h.config.Jobs.KeepFinished,
	})
}

// SyncJobsList refreshes the jobs list model from job state.
func (h *Handler) SyncJobsList() {
	h.applyJobsRetention()
	all := h.state.AllJobs()
	now := time.Now()
	queueETAs := jobs.ComputeQueueETAs(all, now)
	h.model.JobsList = ui.JobEntriesFromJobs(all, h.config.Jobs.ThroughputChartEnabled, queueETAs, h.model.JobsView.Expanded)
	h.pruneExpandedJobs()
	h.listStale = false
	h.listVersion++
}

func (h *Handler) SyncJobPathMarks() {
	h.model.JobPathMarks = ui.JobPathMarksFromJobs(h.state.AllJobs())
	h.pathMarksVersion++
}

func (h *Handler) applyNewFileMarksForCompletedJob(job *jobs.Job) {
	ui.ApplyNewFileMarksFromJob(h.host.PrimaryPanel(), job)
	ui.ApplyNewFileMarksFromJob(h.host.SecondaryPanel(), job)
}

// setDanglingDirStop records the active panel's directory on a job that cleans up dangling
// directories, so the cleanup never reaches above the directory the user was looking at.
func (h *Handler) setDanglingDirStop(job *jobs.Job) {
	if !job.PromptDanglingDirs && !job.RemoveDanglingDirs {
		return
	}
	if p := h.host.FocusedPanel(); p != nil {
		job.DanglingDirStop = p.Path
	}
}

// danglingStash is the sources of completed jobs waiting for the dangling-dirs check, with
// the jobs' stop directories (Job.DanglingDirStop).
type danglingStash struct {
	sources []pathloc.Path
	stops   []pathloc.Path
}

func (s *danglingStash) add(job *jobs.Job) {
	s.sources = append(s.sources, job.Sources...)
	if !job.DanglingDirStop.IsZero() {
		s.stops = append(s.stops, job.DanglingDirStop)
	}
}

// stashDanglingSourcesForCompletedJob queues job.Sources for the dangling-dirs check
// (see promptDanglingDirsIfAny) when the just-completed job was enqueued with
// PromptDanglingDirs, or into the no-prompt stash when it has RemoveDanglingDirs. No
// filesystem I/O here — this runs on the event-batch path.
func (h *Handler) stashDanglingSourcesForCompletedJob(job *jobs.Job) {
	if job.PromptDanglingDirs {
		h.pendingDanglingSources.add(job)
	}
	if job.RemoveDanglingDirs {
		h.pendingRemoveDanglingSources.add(job)
	}
}

// promptDanglingDirsIfAny checks the sources stashed by completed jobs for directories
// left empty and, if any are found, asks the host to open the delete-confirm prompt.
// Best-effort: filesystem errors are swallowed (skip the prompt) since this cleanup is
// a convenience, not part of the job itself. Must only run from ApplyRefreshes.
func (h *Handler) promptDanglingDirsIfAny() {
	if paths := danglingPaths(&h.pendingRemoveDanglingSources); len(paths) > 0 {
		h.EnqueueEmptyDirsDeleteJob(paths)
	}
	if paths := danglingPaths(&h.pendingDanglingSources); len(paths) > 0 {
		h.host.PromptDanglingDirDelete(paths)
	}
}

// danglingPaths takes the stashed sources and returns the directories they left empty.
func danglingPaths(stash *danglingStash) []string {
	st := *stash
	*stash = danglingStash{}
	if len(st.sources) == 0 {
		return nil
	}
	dirs, err := ops.DanglingDirsAfter(context.Background(), st.sources, st.stops)
	if err != nil {
		return nil
	}
	paths := make([]string, len(dirs))
	for i, d := range dirs {
		paths[i] = d.String()
	}
	return paths
}

func (h *Handler) ensureJobsViewSelectionVisible() {
	h.scrollToSelection(h.model.JobsView.JobsListRows(h.model.JobsList))
}

// scrollToSelection clamps the Queue cursor and scroll over rows, the current JobsListRows
// (callers that already built them pass them on instead of rebuilding).
func (h *Handler) scrollToSelection(rows []ui.JobsListRow) {
	width, height := h.screen.Size()
	layout := h.host.LayoutForTerminalSize(width, height)
	visible := 0
	if !layout.TooSmall {
		visible = ui.PanelListRows(h.jobsViewRects(layout).List)
	}
	h.model.JobsView.EnsureSelectionVisible(rows, visible)
}

// pruneExpandedJobs forgets expanded jobs that left the list or no longer have sub-rows, so
// the expanded set stays bounded by the list.
func (h *Handler) pruneExpandedJobs() {
	exp := h.model.JobsView.Expanded
	if len(exp) == 0 {
		return
	}
	keep := make(map[string]bool, len(exp))
	for _, e := range h.model.JobsList {
		if h.model.JobsView.JobExpanded(e) {
			keep[e.ID] = true
		}
	}
	h.model.JobsView.Expanded = keep
}

// setJobExpanded expands or collapses the selected job's source sub-rows (list pane only).
// Collapsing from a sub-row moves the cursor to its job row.
func (h *Handler) setJobExpanded(expand bool) {
	st := &h.model.JobsView
	if st.FocusPane != 0 {
		return
	}
	sel := h.selectedJobEntry()
	if !ui.JobEntryHasSources(sel) || st.Expanded[sel.ID] == expand {
		return
	}
	if expand {
		if st.Expanded == nil {
			st.Expanded = map[string]bool{}
		}
		st.Expanded[sel.ID] = true
		h.SyncJobsList() // collapsed entries carry no per-source data: fetch it now
	} else {
		delete(st.Expanded, sel.ID)
		h.setSelection(st.JobsListRows(h.model.JobsList), ui.JobsListRow{Job: st.Selected, Source: oplog.NoSource})
		return
	}
	h.ensureJobsViewSelectionVisible()
}

// TryDispatch handles jobs.* actions. It returns true if actionID is a jobs-domain
// action (consumed here, including deliberate no-ops outside the jobs view).
func (h *Handler) TryDispatch(actionID string) bool {
	switch actionID {
	case keymap.ActionJobsAnswerBlocker:
		// The raw-key path answers blockers pre-dispatch (input.go); this covers
		// menu/help activation. No-op when nothing is waiting for a decision.
		h.HandleAnswerBlockerKey()
		return true
	case keymap.ActionJobsOpen:
		h.ToggleJobsView()
		return true
	case keymap.ActionJobsClose:
		if h.model.ViewMode == ui.ViewJobs {
			h.closeJobsView()
		}
		return true
	case keymap.ActionJobsMaximizePane:
		if h.model.ViewMode != ui.ViewJobs {
			return true
		}
		if h.operationsFocused() || h.messagesFocused() {
			h.model.JobsView.Maximized = true
			return true
		}
		return false // let Enter reach the blocker pane's buttons
	case keymap.ActionJobsClearFinished:
		if h.model.ViewMode != ui.ViewJobs {
			return true
		}
		h.clearFinishedJobs()
		return true
	case keymap.ActionJobsQueueUp, keymap.ActionJobsQueueDown,
		keymap.ActionJobsCancel, keymap.ActionJobsSoftStop,
		keymap.ActionJobsPause, keymap.ActionJobsResume:
		if h.model.ViewMode != ui.ViewJobs {
			return true
		}
		switch actionID {
		case keymap.ActionJobsQueueUp:
			h.moveJobInQueue(-1)
		case keymap.ActionJobsQueueDown:
			h.moveJobInQueue(1)
		case keymap.ActionJobsCancel:
			h.cancelSelectedJob()
		case keymap.ActionJobsSoftStop:
			h.softStopSelectedJob()
		case keymap.ActionJobsPause:
			h.pauseSelectedQueuedJob()
		case keymap.ActionJobsResume:
			h.resumeOrRetrySelectedJob()
		}
		return true
	case keymap.ActionJobsRateLimitIncrease, keymap.ActionJobsRateLimitDecrease:
		if h.model.ViewMode == ui.ViewJobs && h.DetailFocused() {
			return false // let the key reach the Details pane's tickrate keys
		}
		if h.model.ViewMode != ui.ViewJobs || h.model.JobsView.FocusPane != 0 {
			return true
		}
		h.adjustRateLimit(actionID == keymap.ActionJobsRateLimitIncrease)
		return true
	case keymap.ActionJobsResultFilter:
		if h.model.ViewMode == ui.ViewJobs {
			h.OpenResultFilterDialog()
		}
		return true
	case keymap.ActionJobsResetFilter:
		if h.model.ViewMode == ui.ViewJobs {
			h.ResetOperationsFilter()
		}
		return true
	case keymap.ActionJobsExpand, keymap.ActionJobsCollapse:
		if h.model.ViewMode == ui.ViewJobs {
			h.setJobExpanded(actionID == keymap.ActionJobsExpand)
		}
		return true
	case keymap.ActionJobsUndo:
		if h.model.ViewMode == ui.ViewJobs {
			h.undoSelectedJob()
		}
		return true
	case keymap.ActionJobsShowResults:
		if h.model.ViewMode == ui.ViewJobs {
			h.showSelectedResults()
		}
		return true
	case keymap.ActionJobsRateLimitClear:
		if h.model.ViewMode != ui.ViewJobs {
			return true
		}
		h.state.SetTransferRateLimit(0)
		return true
	case keymap.ActionJobsCopyMessage:
		if h.model.ViewMode == ui.ViewJobs {
			h.copySelectedMessage()
		}
		return true
	case keymap.ActionJobsToggleOperationsLayout:
		if h.model.ViewMode == ui.ViewJobs {
			h.toggleOperationsLayout()
		}
		return true
	default:
		return false
	}
}

func (h *Handler) HandleJobsViewKey(event *tcell.EventKey) bool {
	if h.model.JobsResultFilterDialog.Open {
		h.HandleResultFilterDialogKey(event)
		return false
	}
	h.clampJobsFocusPane()
	// An open Operations fuzzy filter takes its editing keys before vi motion, leader letters
	// and the maximized pane's own keys.
	if h.operationsFocused() && h.handleOperationsFilterKey(event) {
		return false
	}
	if h.model.JobsView.Maximized {
		h.handleJobsMaximizedKey(event)
		return false
	}
	// Esc closes this screen only; it must not run the global quit action even if
	// the user binds quit to Esc in keybindings.toml.
	switch event.Key() {
	case tcell.KeyEsc:
		h.closeJobsView()
		return false
	case tcell.KeyTab:
		n := h.jobsViewFocusPaneCount()
		h.model.JobsView.FocusPane = (h.model.JobsView.FocusPane + 1) % n
		h.model.JobsView.ConflictButtonFocus = 0
		return false
	case tcell.KeyBacktab:
		n := h.jobsViewFocusPaneCount()
		h.model.JobsView.FocusPane = (h.model.JobsView.FocusPane + n - 1) % n
		h.model.JobsView.ConflictButtonFocus = 0
		return false
	}

	// vi-motion mode's hjkl-remap and direct-fire leader letters are skipped while the
	// blocker/conflict pane has focus, so a bare letter never fires a queue action while the
	// user is mid-decision on a blocker (Alt+letter blocker-decision shortcuts still work via
	// handleJobsConflictPaneKey below).
	blockerFocused := h.jobsViewConflictVisible() && h.model.JobsView.FocusPane == 1
	if h.model.ViMotionMode && !blockerFocused {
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
	if !blockerFocused && h.host.DispatchLeaderLetter(event) {
		return false
	}
	if event.Key() == tcell.KeyRune && keymap.AltLetterModifiers(event.Modifiers()) {
		if h.host.OpenMenuByShortcut(event.Rune()) {
			return false
		}
	}

	skipJobsClose := nextAction == keymap.ActionJobsClose &&
		event.Key() == tcell.KeyLeft &&
		h.jobsViewConflictVisible() &&
		h.model.JobsView.FocusPane == 1
	if nextAction != "" && !skipJobsClose && h.TryDispatch(nextAction) {
		return false
	}
	if nextAction != "" && h.host.TryDispatchAuxiliaryScreens(nextAction) {
		return false
	}
	if nextAction == keymap.ActionPanelExternalBrowser || nextAction == keymap.ActionPanelViMotionToggle {
		h.host.Dispatch(nextAction)
		return false
	}

	conflictVis := h.jobsViewConflictVisible()
	fp := h.model.JobsView.FocusPane

	if conflictVis && fp == 1 {
		return h.handleJobsConflictPaneKey(event)
	}
	if nextAction == "" && plainRune(event) && h.operationsFocused() {
		h.typeOperationsRune(event.Rune())
		return false
	}

	h.handleJobsPaneScrollKey(event, fp)
	return false
}

// handleJobsConflictPaneKey handles key input while the conflict/blocker pane (FocusPane 1
// when a conflict panel is visible) has focus: Alt+letter decision shortcuts and
// Left/Right/Up/Down/Tab/Backtab/Enter navigation between the blocker dialog's buttons.
func (h *Handler) handleJobsConflictPaneKey(event *tcell.EventKey) bool {
	sel := h.selectedJobEntry()
	maxB := ui.JobsBlockerMaxButtonIndex(sel)
	disk := sel.PendingBlocker != nil && sel.PendingBlocker.Kind == jobs.BlockerKindDiskSpace

	if event.Key() == tcell.KeyRune && keymap.AltLetterModifiers(event.Modifiers()) {
		if disk {
			switch event.Rune() {
			case 'r', 'R':
				h.submitJobsConflictDecision(jobs.DecisionRetry)
				return false
			case 'b', 'B':
				h.submitJobsConflictDecision(jobs.DecisionCancel)
				return false
			}
			return false
		}
		id, ok := ui.JobBlockerPanelMnemonic(sel, event.Rune())
		switch {
		case !ok:
		case id == dialog.ConflictAdvanced:
			h.openAdvancedFromPanel(sel)
		default:
			if d, ok := dialog.ConflictDecisionOf(id); ok {
				h.submitJobsConflictDecision(d)
			}
		}
		return false
	}
	if (event.Key() == tcell.KeyLeft || event.Key() == tcell.KeyRight) && event.Modifiers() != tcell.ModNone {
		return false // modified arrows are other commands (history, expand), not button moves
	}
	switch event.Key() {
	case tcell.KeyLeft, tcell.KeyRight, tcell.KeyUp, tcell.KeyDown, tcell.KeyTab, tcell.KeyBacktab:
		if sel.PendingBlocker == nil {
			return false
		}
		newFocus, handled := ui.JobsBlockerPanelMoveFocus(*sel.PendingBlocker, h.model.JobsView.ConflictButtonFocus, event.Key())
		if handled {
			if newFocus > maxB {
				newFocus = maxB
			}
			h.model.JobsView.ConflictButtonFocus = newFocus
		}
	case tcell.KeyEnter:
		if ui.JobBlockerPanelIsAdvanced(sel, h.model.JobsView.ConflictButtonFocus) {
			h.openAdvancedFromPanel(sel)
			return false
		}
		d := ui.JobBlockerDecisionFromFocus(sel, h.model.JobsView.ConflictButtonFocus)
		h.submitJobsConflictDecision(d)
	}
	return false
}

// handleJobsPaneScrollKey handles Up/Down/PgUp/PgDn/Home/End for whichever pane currently has
// focus (list, Details or Operations). The conflict pane is handled by handleJobsConflictPaneKey.
func (h *Handler) handleJobsPaneScrollKey(event *tcell.EventKey, fp int) {
	order, rects := h.jobsPaneLayout()
	if fp < 0 || fp >= len(order) {
		return
	}
	pane := order[fp]
	if pane == ui.JobsPaneList {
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
		return
	}
	contentH := ui.JobsPanelContentRows(rects[pane])
	switch pane {
	case ui.JobsPaneDetail:
		if h.handleJobsDetailPaneKey(event) {
			return
		}
		scrollPane(event.Key(), &h.model.JobsView.DetailScroll, max(0, h.jobsDetailLineCountForSelection()-contentH))
	case ui.JobsPaneMessages:
		h.moveMessagesCursor(event.Key(), len(h.selectedJobEntry().Warnings), contentH)
	case ui.JobsPaneOperations:
		h.scrollOperations(event.Key(), contentH)
	}
}

// handleJobsDetailPaneKey adjusts the graph tickrate with + / - while Details has focus. It is a
// session-only change (not written to config).
func (h *Handler) handleJobsDetailPaneKey(event *tcell.EventKey) bool {
	if !plainRune(event) {
		return false
	}
	switch event.Rune() {
	case '+', '=':
		h.host.AdjustJobsThroughputChartColumnMS(-config.ThroughputChartColumnMSLiveStep)
	case '-', '_':
		h.host.AdjustJobsThroughputChartColumnMS(config.ThroughputChartColumnMSLiveStep)
	default:
		return false
	}
	return true
}

// moveMessagesCursor applies Up/Down, PgUp/PgDn and Home/End to the Messages pane cursor
// (clamped to [0, n-1]) and scrolls so it stays within the contentH visible rows.
func (h *Handler) moveMessagesCursor(key tcell.Key, n, contentH int) {
	st := &h.model.JobsView
	sel := st.MessagesSelected
	switch key {
	case tcell.KeyHome:
		sel = 0
	case tcell.KeyEnd:
		sel = n - 1
	case tcell.KeyUp:
		sel--
	case tcell.KeyDown:
		sel++
	case tcell.KeyPgUp:
		sel -= 5
	case tcell.KeyPgDn:
		sel += 5
	}
	st.MessagesSelected = max(0, min(sel, n-1))
	if st.MessagesSelected < st.MessagesScroll {
		st.MessagesScroll = st.MessagesSelected
	} else if contentH > 0 && st.MessagesSelected >= st.MessagesScroll+contentH {
		st.MessagesScroll = st.MessagesSelected - contentH + 1
	}
}

// messagesFocused reports whether the Messages pane has focus.
func (h *Handler) messagesFocused() bool {
	order, _ := h.jobsPaneLayout()
	fp := h.model.JobsView.FocusPane
	return fp >= 0 && fp < len(order) && order[fp] == ui.JobsPaneMessages
}

// copySelectedMessage copies the Messages pane's selected warning (full text) to the clipboard.
func (h *Handler) copySelectedMessage() {
	w := h.selectedJobEntry().Warnings
	if !h.messagesFocused() || h.model.JobsView.MessagesSelected >= len(w) {
		return
	}
	h.host.CopyToClipboard(w[h.model.JobsView.MessagesSelected], "Copied message to clipboard")
}

// scrollPane applies Up/Down (one row), PgUp/PgDn (five rows) and Home/End (top/bottom) to
// *scroll, clamped to [0, maxScroll].
func scrollPane(key tcell.Key, scroll *int, maxScroll int) {
	switch key {
	case tcell.KeyHome:
		*scroll = 0
	case tcell.KeyEnd:
		*scroll = maxScroll
	case tcell.KeyUp:
		*scroll = max(0, *scroll-1)
	case tcell.KeyDown:
		*scroll = min(maxScroll, *scroll+1)
	case tcell.KeyPgUp:
		*scroll = max(0, *scroll-5)
	case tcell.KeyPgDn:
		*scroll = min(maxScroll, *scroll+5)
	}
}

// MoveSelection moves the jobs-list cursor by delta rows (jobs and expanded source sub-rows).
func (h *Handler) MoveSelection(delta int) {
	rows := h.model.JobsView.JobsListRows(h.model.JobsList)
	if len(rows) == 0 {
		return
	}
	row := min(max(0, h.model.JobsView.SelectedRow(rows)+delta), len(rows)-1)
	h.setSelection(rows, rows[row])
}

// SelectEdge moves the jobs-list cursor to the first (toEnd=false) or last (toEnd=true) row.
func (h *Handler) SelectEdge(toEnd bool) {
	rows := h.model.JobsView.JobsListRows(h.model.JobsList)
	if len(rows) == 0 {
		return
	}
	row := 0
	if toEnd {
		row = len(rows) - 1
	}
	h.setSelection(rows, rows[row])
}

// FocusListRow focuses the queue list and moves its cursor to row index row of
// JobsListRows (a mouse click).
func (h *Handler) FocusListRow(row int) {
	h.model.JobsView.FocusPane = 0
	rows := h.model.JobsView.JobsListRows(h.model.JobsList)
	if row < 0 || row >= len(rows) {
		return
	}
	h.setSelection(rows, rows[row])
}

// setSelection moves the Queue cursor to r, one of rows (the current JobsListRows).
func (h *Handler) setSelection(rows []ui.JobsListRow, r ui.JobsListRow) {
	st := &h.model.JobsView
	beforeSel, beforeSub := st.Selected, st.SelectedSub
	st.SelectRow(r)
	if beforeSel != st.Selected {
		st.DetailScroll = 0
		st.MessagesScroll, st.MessagesSelected = 0, 0
		st.ConflictButtonFocus = 0
	}
	if beforeSel != st.Selected || beforeSub != st.SelectedSub {
		st.OpsScroll = 0
	}
	h.scrollToSelection(rows)
}

func (h *Handler) jobsViewConflictVisible() bool {
	sel := h.selectedJobEntry()
	return ui.JobEntryShowsConflictPanel(sel)
}

func (h *Handler) selectedJobEntry() ui.JobEntry {
	if h.model.JobsView.Selected >= 0 && h.model.JobsView.Selected < len(h.model.JobsList) {
		return h.model.JobsList[h.model.JobsView.Selected]
	}
	return ui.JobEntry{}
}

func (h *Handler) submitJobsConflictDecision(d jobs.ConflictDecision) {
	id := h.selectedJobEntry().ID
	if id == "" {
		return
	}
	h.state.SubmitBlockerDecision(id, d)
	h.model.JobsView.ConflictButtonFocus = 0
}

func (h *Handler) clampJobsFocusPane() {
	maxPane := h.jobsViewFocusPaneCount() - 1
	if h.model.JobsView.FocusPane > maxPane {
		h.model.JobsView.FocusPane = maxPane
	}
	if h.model.JobsView.Maximized && !h.operationsFocused() && !h.messagesFocused() {
		h.model.JobsView.Maximized = false
	}
}

// handleJobsMaximizedKey handles keys while the Operations or Messages pane is maximized: Esc,
// Enter and Left restore the layout, printable runes type into the Operations fuzzy filter,
// Up/Down/PgUp/PgDn/Home/End scroll Operations by row or move the Messages cursor, the rest is
// swallowed.
func (h *Handler) handleJobsMaximizedKey(event *tcell.EventKey) {
	if event.Key() == tcell.KeyLeft && event.Modifiers() != tcell.ModNone {
		return // modified arrows are other commands (history, expand), not "restore"
	}
	switch event.Key() {
	case tcell.KeyEsc, tcell.KeyEnter, tcell.KeyLeft:
		h.model.JobsView.Maximized = false
		if h.messagesFocused() {
			// Bring the cursor back inside the split pane's shorter window.
			_, rects := h.jobsPaneLayout()
			h.moveMessagesCursor(tcell.KeyNUL, len(h.selectedJobEntry().Warnings), ui.JobsPanelContentRows(rects[ui.JobsPaneMessages]))
		}
		return
	case tcell.KeyRune:
		if plainRune(event) && h.operationsFocused() {
			h.typeOperationsRune(event.Rune())
		}
		return
	}
	width, height := h.screen.Size()
	rect := ui.JobsMaximizedRect(h.host.LayoutForTerminalSize(width, height))
	if h.messagesFocused() {
		warnings := h.selectedJobEntry().Warnings
		h.moveMessagesCursor(event.Key(), len(warnings), 0)
		st := &h.model.JobsView
		st.MessagesScroll = ui.JobsMessagesWrappedScroll(warnings, rect, st.MessagesScroll, st.MessagesSelected)
		return
	}
	h.scrollOperations(event.Key(), ui.JobsPanelContentRows(rect))
}

// ScrollKey reports whether event, a key the jobs view just handled, only moves its Queue
// selection or scrolls a pane, so a held key's paints can be coalesced.
func (h *Handler) ScrollKey(event *tcell.EventKey) bool {
	if h.model.ViMotionMode {
		event = keymap.RemapViMotionKey(event)
	}
	switch event.Key() {
	case tcell.KeyUp, tcell.KeyDown, tcell.KeyPgUp, tcell.KeyPgDn, tcell.KeyHome, tcell.KeyEnd:
		return h.model.ViewMode == ui.ViewJobs && !h.model.JobsResultFilterDialog.Open
	}
	return false
}

// scrollOperations scrolls the Operations pane (contentRows rows tall) by row within the
// current view's display rows. OpsScroll counts from the newest row, so with the newest row at
// the bottom ([jobs].operations_order = "newest_last") the keys move the other way.
func (h *Handler) scrollOperations(key tcell.Key, contentRows int) {
	h.refreshOpsWindow(true)
	if h.model.JobsOpsNewestLast {
		key = opsNewestLastKey(key)
	}
	scrollPane(key, &h.model.JobsView.OpsScroll, ui.JobsOpsMaxScroll(h.model.JobsOpsWindow.DisplayTotal(), contentRows))
}

// opsNewestLastKey maps a scroll key of a bottom-newest Operations pane to its newest-first
// equivalent: Up moves away from the newest row, End returns to it.
func opsNewestLastKey(key tcell.Key) tcell.Key {
	switch key {
	case tcell.KeyUp:
		return tcell.KeyDown
	case tcell.KeyDown:
		return tcell.KeyUp
	case tcell.KeyPgUp:
		return tcell.KeyPgDn
	case tcell.KeyPgDn:
		return tcell.KeyPgUp
	case tcell.KeyHome:
		return tcell.KeyEnd
	case tcell.KeyEnd:
		return tcell.KeyHome
	}
	return key
}

func (h *Handler) jobsDetailLineCountForSelection() int {
	var sel ui.JobEntry
	if h.model.JobsView.Selected >= 0 && h.model.JobsView.Selected < len(h.model.JobsList) {
		sel = h.model.JobsList[h.model.JobsView.Selected]
	}
	return ui.JobDetailLineCount(sel, time.Now(), h.config.Jobs.ThroughputChartEnabled)
}

// jobsPaneLayout returns the focusable panes of the jobs view for the selected job and the
// current terminal size (ui.JobsPaneOrder), with the frame of each scrollable pane. A terminal
// too small for the jobs layout yields only list and Details with empty frames.
func (h *Handler) jobsPaneLayout() ([]ui.JobsPane, map[ui.JobsPane]ui.Rect) {
	width, height := h.screen.Size()
	layout := h.host.LayoutForTerminalSize(width, height)
	if layout.TooSmall {
		return ui.JobsPaneOrder(false, false, false), nil
	}
	r := h.jobsViewRects(layout)
	rects := map[ui.JobsPane]ui.Rect{
		ui.JobsPaneDetail:     r.Detail,
		ui.JobsPaneMessages:   r.Messages,
		ui.JobsPaneOperations: r.Operations,
	}
	return ui.JobsPaneOrder(ui.JobEntryShowsConflictPanel(h.selectedJobEntry()), r.Messages.Height > 0, r.Operations.Height > 0), rects
}

// jobsViewRects returns the jobs view pane frames for the selected job (ui.JobsViewLayout).
func (h *Handler) jobsViewRects(layout ui.Layout) ui.JobsViewRects {
	return ui.JobsViewLayout(layout, h.model.JobsOpsBottom, h.selectedJobEntry(), time.Now(), h.config.Jobs.ThroughputChartEnabled)
}

// toggleOperationsLayout moves the Operations pane between the right column and the full-width
// bottom for this session, then refits the panes to their new frames.
func (h *Handler) toggleOperationsLayout() {
	h.model.JobsOpsBottom = !h.model.JobsOpsBottom
	h.clampJobsFocusPane()
	h.scrollToSelection(h.model.JobsView.JobsListRows(h.model.JobsList))
	h.refreshOpsWindow(true) // clamps the Operations scroll to the new frame
	label := "side"
	if h.model.JobsOpsBottom {
		label = "bottom"
	}
	h.host.SetTransientMessage("Operations: "+label, ui.MessageUrgencyInfo)
}

func (h *Handler) jobsViewFocusPaneCount() int {
	order, _ := h.jobsPaneLayout()
	return len(order)
}

const rateLimitStepBPS int64 = 10 * 1024 * 1024        // 10MB/s (binary MB, matches jobs.FormatThroughput)
const rateLimitNoJobStartBPS int64 = 100 * 1024 * 1024 // 100MB/s fallback when nothing is transferring

// adjustRateLimit steps the global transfer rate limit by one 10MB/s increment.
// Enabling it from Unlimited (0), via either + or -, starts from the active job's
// current speed (rounded to the nearest step), or rateLimitNoJobStartBPS if no job
// is running. Decreasing floors at one step; only ActionJobsRateLimitClear returns
// to Unlimited.
func (h *Handler) adjustRateLimit(increase bool) {
	cur := h.state.TransferRateLimit()
	switch {
	case cur == 0:
		cur = h.startingRateLimit()
	case increase:
		cur += rateLimitStepBPS
	default:
		cur -= rateLimitStepBPS
		if cur < rateLimitStepBPS {
			cur = rateLimitStepBPS
		}
	}
	h.state.SetTransferRateLimit(cur)
}

func (h *Handler) startingRateLimit() int64 {
	active := h.state.ActiveJob()
	if active == nil {
		return rateLimitNoJobStartBPS
	}
	bps := jobs.EffectiveDisplayThroughputBPS(active.Status, active.StartedAt, time.Now(), active.DoneBytes, active.DisplaySpeedBPS)
	if bps <= 0 {
		return rateLimitNoJobStartBPS
	}
	steps := max(int64(math.Round(bps/float64(rateLimitStepBPS))), 1)
	return steps * rateLimitStepBPS
}

func (h *Handler) moveJobInQueue(delta int) {
	q := h.jobQueue()
	qi, ok := h.selectedQueueIndex()
	if !ok {
		return
	}
	nj := qi + delta
	if nj < 0 || nj >= q.Len() || qi == nj {
		return
	}
	if !q.SwapQueued(qi, nj) {
		return
	}
	h.SyncJobsList()
	// Keep selection on the same job row (swap moves the job).
	h.ensureJobsViewSelectionVisible()
}

func (h *Handler) selectedQueueIndex() (qi int, ok bool) {
	row := h.model.JobsView.Selected
	if row < 0 || row >= len(h.model.JobsList) {
		return 0, false
	}
	id := h.model.JobsList[row].ID
	q := h.jobQueue()
	for i, j := range q.AllJobs() {
		if j != nil && j.ID == id {
			if j.Status.IsFinished() {
				return 0, false
			}
			return i, true
		}
	}
	return 0, false
}

func (h *Handler) cancelSelectedJob() {
	n := len(h.model.JobsList)
	if n == 0 {
		return
	}
	sel := h.model.JobsView.Selected
	if sel < 0 || sel >= n {
		return
	}
	id := h.model.JobsList[sel].ID
	if !h.state.CancelJob(id) {
		h.host.SetTransientMessage("Could not cancel job", ui.MessageUrgencyWarn)
		return
	}
	h.SyncJobsList()
	h.SyncJobPathMarks()
	h.ensureJobsViewSelectionVisible()
}

// softStopSelectedJob asks the selected running job to stop once its current file is complete.
func (h *Handler) softStopSelectedJob() {
	sel := h.model.JobsView.Selected
	if sel < 0 || sel >= len(h.model.JobsList) {
		return
	}
	e := h.model.JobsList[sel]
	if st := jobs.Status(e.Status); st != jobs.StatusRunning && st != jobs.StatusWaitingDecision {
		h.host.SetTransientMessage("Only running jobs can soft stop", ui.MessageUrgencyWarn)
		return
	}
	if !jobs.Type(e.Type).SoftStoppable() {
		h.host.SetTransientMessage("Task jobs cannot soft stop", ui.MessageUrgencyWarn)
		return
	}
	if !h.state.SoftStopJob(e.ID) {
		h.host.SetTransientMessage("Could not soft stop job", ui.MessageUrgencyWarn)
		return
	}
	h.host.SetTransientMessage("Stopping after the current file", ui.MessageUrgencyInfo)
	h.SyncJobsList()
}

func (h *Handler) pauseSelectedQueuedJob() {
	n := len(h.model.JobsList)
	if n == 0 {
		return
	}
	sel := h.model.JobsView.Selected
	if sel < 0 || sel >= n {
		return
	}
	if h.model.JobsList[sel].Status != string(jobs.StatusQueued) {
		h.host.SetTransientMessage("Only queued jobs can be paused", ui.MessageUrgencyWarn)
		return
	}
	if !jobs.Type(h.model.JobsList[sel].Type).Pausable() {
		h.host.SetTransientMessage("Task jobs cannot be paused", ui.MessageUrgencyWarn)
		return
	}
	id := h.model.JobsList[sel].ID
	if !h.state.PauseQueuedJob(id) {
		h.host.SetTransientMessage("Could not pause job", ui.MessageUrgencyWarn)
		return
	}
	h.SyncJobsList()
	h.SyncJobPathMarks()
	h.ensureJobsViewSelectionVisible()
}

// resumeOrRetrySelectedJob resumes a paused job or retries a failed or canceled one, whichever
// the selected job is — the same ActionJobsResume key/menu entry doubles as Retry on a failed job.
func (h *Handler) resumeOrRetrySelectedJob() {
	n := len(h.model.JobsList)
	if n == 0 {
		return
	}
	sel := h.model.JobsView.Selected
	if sel < 0 || sel >= n {
		return
	}
	id := h.model.JobsList[sel].ID
	switch jobs.Status(h.model.JobsList[sel].Status) {
	case jobs.StatusPaused:
		if !h.state.ResumeJob(id) {
			h.host.SetTransientMessage("Could not resume job", ui.MessageUrgencyWarn)
			return
		}
	case jobs.StatusFailed, jobs.StatusCanceled:
		if !jobs.Type(h.model.JobsList[sel].Type).Retryable() {
			h.host.SetTransientMessage("This job type cannot be retried", ui.MessageUrgencyWarn)
			return
		}
		if !h.state.RetryJob(id) {
			h.host.SetTransientMessage("Could not retry job", ui.MessageUrgencyWarn)
			return
		}
	default:
		h.host.SetTransientMessage("Selected job is not paused, failed or canceled", ui.MessageUrgencyWarn)
		return
	}
	h.SyncJobsList()
	h.SyncJobPathMarks()
	h.ensureJobsViewSelectionVisible()
}

// showSelectedResults opens the selected job's results (Task.Results), or says it has none.
func (h *Handler) showSelectedResults() {
	if j := h.state.Job(h.selectedJobEntry().ID); j != nil && j.Task != nil && j.Task.Results != nil {
		j.Task.Results.Show()
		return
	}
	h.host.SetTransientMessage("This job has no results", ui.MessageUrgencyWarn)
}

// undoSelectedJob asks to confirm the undo of the selected job, or says why it cannot be undone.
func (h *Handler) undoSelectedJob() {
	id := h.selectedJobEntry().ID
	j := h.state.Job(id)
	if j == nil {
		return
	}
	if !j.Undoable() {
		reason := j.UndoLabel()
		if reason == "" || reason == jobs.UndoAvailable {
			reason = "not available for this job"
		}
		h.host.SetTransientMessage("Cannot undo: "+reason, ui.MessageUrgencyWarn)
		return
	}
	var created, moved int
	for _, s := range j.Undo {
		if s.Kind == ops.UndoMoveBack {
			moved++
		} else {
			created++
		}
	}
	line2 := fmt.Sprintf("Remove %d created %s.", created, jobbridge.Plural(created, "item", "items"))
	if moved > 0 {
		line2 = fmt.Sprintf("Move %d %s back.", moved, jobbridge.Plural(moved, "item", "items"))
	}
	h.model.UndoConfirm = dialog.UndoConfirmState{
		Open:  true,
		Focus: dialog.UndoNo,
		JobID: id,
		Line1: fmt.Sprintf("Undo %s: %d %s", j.Type, len(j.Undo), jobbridge.Plural(len(j.Undo), "step", "steps")),
		Line2: line2,
	}
}

// ConfirmUndo queues the undo job for job id after the user confirmed.
func (h *Handler) ConfirmUndo(id string) {
	if _, ok := h.state.EnqueueUndo(id); !ok {
		h.host.SetTransientMessage("Could not undo job", ui.MessageUrgencyWarn)
		return
	}
	h.SyncJobsList()
	h.SyncJobPathMarks()
	h.ensureJobsViewSelectionVisible()
}

// RecordRename records a finished rename or mass rename (one step per renamed item) as a
// completed job so it shows in the jobs view and can be undone.
func (h *Handler) RecordRename(steps []ops.UndoStep) {
	if len(steps) == 0 {
		return
	}
	sources := make([]pathloc.Path, len(steps))
	for i := range steps {
		sources[i] = steps[i].From
		steps[i].Source = int32(i) // each renamed item is its own source
	}
	h.state.AddFinishedJob(&jobs.Job{
		ID:          jobs.NewJobID(),
		Type:        jobs.TypeRename,
		Sources:     sources,
		Destination: steps[0].Path.Parent(),
		DestIsDir:   true,
		TotalFiles:  len(steps),
		DoneFiles:   len(steps),
		Undo:        steps,
	})
	h.SyncJobsList()
}

// SelectedJobActions reports which state-dependent jobs-view actions apply to the selected job,
// mirroring the guards of the action handlers. Single source for the jobs footer
// (menu.FunctionKeysJobsView) and the leader menu's Resume → Retry relabel.
func (h *Handler) SelectedJobActions() menu.JobActions {
	var a menu.JobActions
	a.Clear = slices.ContainsFunc(h.model.JobsList, func(e ui.JobEntry) bool { return jobs.Status(e.Status).IsFinished() })
	sel := h.model.JobsView.Selected
	if sel < 0 || sel >= len(h.model.JobsList) {
		return a
	}
	e := h.model.JobsList[sel]
	st, typ := jobs.Status(e.Status), jobs.Type(e.Type)
	a.Cancel = !st.IsFinished() && st != jobs.StatusCanceling
	a.SoftStop = (st == jobs.StatusRunning || st == jobs.StatusWaitingDecision) && typ.SoftStoppable() && !e.SoftStop
	a.Pause = st == jobs.StatusQueued && typ.Pausable()
	a.Resume = st == jobs.StatusPaused
	a.Retry = st.IsRetryable() && typ.Retryable()
	if qi, ok := h.selectedQueueIndex(); ok {
		a.MoveUp = qi > 0
		a.MoveDown = qi < h.jobQueue().Len()-1
	}
	a.Undo = e.Undo == jobs.UndoAvailable
	a.Results = e.Results != ""
	return a
}

func (h *Handler) clearFinishedJobs() {
	h.jobQueue().ClearFinished()
	h.state.ClearFinishedArchive()
	h.SyncJobsList()
	h.SyncJobPathMarks()
	if h.model.ViewMode == ui.ViewJobs {
		h.ensureJobsViewSelectionVisible()
	}
}

func (h *Handler) jobQueue() *jobs.Queue {
	return h.state.Queue()
}

func (h *Handler) progressUIWakeDebounce() time.Duration {
	return time.Duration(h.config.Jobs.ProgressUIWakeDebounceMS) * time.Millisecond
}

// OnJobEmitted wakes PollEvent so the main loop can drain jobs.Events().
// Progress emits are throttled by [jobs].progress_ui_wake_debounce_ms: the first one arms a timer
// and later ones within the window ride on it, so a steady stream still wakes the UI once per
// window. Other event types wake immediately.
func (h *Handler) OnJobEmitted(ev jobs.Event) {
	if ev.Type == jobs.EventProgress {
		h.armJobsWakeThrottled()
		return
	}
	h.postJobsWakeImmediate()
}

func (h *Handler) armJobsWakeThrottled() {
	h.wakeMu.Lock()
	defer h.wakeMu.Unlock()
	if h.wakeTimer != nil {
		return
	}
	h.wakeTimer = time.AfterFunc(h.progressUIWakeDebounce(), func() {
		h.wakeMu.Lock()
		h.wakeTimer = nil
		h.wakeMu.Unlock()
		_ = h.screen.PostEvent(tcell.NewEventInterrupt(WakePayload{}))
	})
}

func (h *Handler) postJobsWakeImmediate() {
	h.stopJobsWakeTimer()
	_ = h.screen.PostEvent(tcell.NewEventInterrupt(WakePayload{}))
}

func (h *Handler) stopJobsWakeTimer() {
	h.wakeMu.Lock()
	defer h.wakeMu.Unlock()
	if h.wakeTimer == nil {
		return
	}
	if !h.wakeTimer.Stop() {
		select {
		case <-h.wakeTimer.C:
		default:
		}
	}
	h.wakeTimer = nil
}

func (h *Handler) drainJobEventChannel() []jobs.Event {
	var batch []jobs.Event
	for {
		select {
		case ev := <-h.state.Events():
			batch = append(batch, ev)
		default:
			return jobbridge.CoalesceEventBatch(batch)
		}
	}
}

// MaxProgressEventsDiscardPerDrain bounds how many progress events the browser discards per
// key/drain call so a full channel cannot starve navigation and other PollEvent work.
// MaxProgressEventsDiscardPerDrain bounds progress events discarded per browser key/drain.
const MaxProgressEventsDiscardPerDrain = 64

// drainDiscardProgressEvents pulls progress events from the channel during key handling so the UI
// stays responsive; progress is applied in coalesced batches (see MaxProgressEventsDiscardPerDrain).
// Non-progress events are applied immediately after flushing any pending progress.
func (h *Handler) DrainDiscardProgressEvents() {
	if h.model.ViewMode == ui.ViewJobs {
		return
	}
	var pending []jobs.Event
	var progressBuf []jobs.Event
	for {
		select {
		case ev := <-h.state.Events():
			if ev.Type == jobs.EventProgress {
				progressBuf = append(progressBuf, ev)
				if len(progressBuf) >= MaxProgressEventsDiscardPerDrain {
					h.applyJobEventBatch(jobbridge.CoalesceEventBatch(progressBuf))
					if len(pending) > 0 {
						h.applyJobEventBatch(jobbridge.CoalesceEventBatch(pending))
					}
					return
				}
				continue
			}
			if len(progressBuf) > 0 {
				h.applyJobEventBatch(jobbridge.CoalesceEventBatch(progressBuf))
				progressBuf = progressBuf[:0]
			}
			pending = append(pending, ev)
		default:
			if len(progressBuf) > 0 {
				h.applyJobEventBatch(jobbridge.CoalesceEventBatch(progressBuf))
			}
			if len(pending) > 0 {
				h.applyJobEventBatch(jobbridge.CoalesceEventBatch(pending))
			}
			return
		}
	}
}

// applyJobEventBatch merges worker events into UI model state and sets refresh/repaint flags.
func (h *Handler) applyJobEventBatch(batch []jobs.Event) {
	if len(batch) == 0 {
		return
	}
	viewJobs := h.model.ViewMode == ui.ViewJobs
	flags := h.scanBatchFlags(batch)
	if flags.Terminal {
		h.refreshTerminal = true
		h.refreshProgress = false
		h.refreshDestListing = false
		h.refreshSourceListing = false
	} else {
		if flags.SourceRemoved && !h.refreshTerminal {
			h.refreshSourceListing = true
		}
		if flags.Wrote && !h.refreshTerminal {
			h.refreshProgress = true
		}
		// MarkUpdate (started/resumed/…) and a job reaching a new item both need a dest-panel
		// readdir so newly written names appear in the file list with job icons while the job
		// runs. Byte-only progress re-lists on a slower clock (ApplyRefreshes).
		if (flags.NewItem || flags.MarkUpdate) && !h.refreshTerminal {
			h.refreshDestListing = true
		}
	}
	if flags.MarkUpdate {
		h.SyncJobPathMarks()
	}
	if viewJobs {
		h.SyncJobsList()
		h.ensureJobsViewSelectionVisible()
	} else if flags.Terminal || flags.Blocker || flags.MarkUpdate || flags.Progress {
		h.listStale = true
	}
	h.affectVisible = viewJobs || h.batchAffectsVisible(flags)
	h.lastBatchMenuBarStripOnly = !viewJobs && h.batchIsMenuBarStripOnly(flags)
}

// batchFlags summarizes what categories of event a batch contained, computed by
// scanBatchFlags and consumed by applyJobEventBatch's post-loop bookkeeping.
type batchFlags struct {
	Terminal bool
	Progress bool
	// Wrote is Progress other than conflict verification, which only reads: only it re-lists
	// the job's panels.
	Wrote bool
	// NewItem is progress that moved a job to another item (file count or current path), so
	// a name can have appeared or gone.
	NewItem    bool
	Blocker    bool
	MarkUpdate bool
	// ActiveSource is set when a multi-source job's executor moved to another source: its
	// path marks were updated in place (followActiveSource), without a SyncJobPathMarks rebuild.
	ActiveSource bool
	// SourceRemoved is set when a job reported one of its top-level sources gone from its
	// directory, so panels listing that directory must re-list.
	SourceRemoved bool
}

// scanBatchFlags applies each event in the batch to UI model state (jobs.State, activity log,
// job message) and reports which categories of event it contained, moved out of
// applyJobEventBatch's accumulation loop.
func (h *Handler) scanBatchFlags(batch []jobs.Event) batchFlags {
	var f batchFlags
	var progressed []string
	for _, ev := range batch {
		if ev.Type == jobs.EventProgress && !f.NewItem {
			j := h.state.Job(ev.JobID)
			f.NewItem = j == nil || j.DoneFiles != ev.DoneFiles || j.CurrentPath != ev.CurrentPath
		}
		h.state.ApplyEvent(ev)
		h.updateJobMessage(ev)
		switch ev.Type {
		case jobs.EventCompleted:
			f.Terminal = true
			if job := h.state.Job(ev.JobID); job != nil {
				h.applyNewFileMarksForCompletedJob(job)
				h.stashDanglingSourcesForCompletedJob(job)
			}
		case jobs.EventFailed, jobs.EventCanceled:
			f.Terminal = true
		case jobs.EventProgress, jobs.EventVerifyProgress:
			f.Progress = true
			f.Wrote = f.Wrote || ev.Type == jobs.EventProgress
			f.SourceRemoved = f.SourceRemoved || ui.JobRemovedSourceRoot(h.model.JobPathMarks, ev.JobID, ev.CurrentPath)
			if !slices.Contains(progressed, ev.JobID) {
				progressed = append(progressed, ev.JobID)
			}
		case jobs.EventScanProgress:
			f.Progress = true
			f.Wrote = true
		case jobs.EventJobBlockerRequest:
			f.Blocker = true
		}
		if jobbridge.EventUpdatesMarks(ev.Type) {
			f.MarkUpdate = true
		}
	}
	// Once per job after the whole batch is applied: only its final active source matters.
	for _, id := range progressed {
		if h.followActiveSource(id) {
			f.ActiveSource = true
		}
	}
	return f
}

// followActiveSource moves job id's file-list marks to the source phases its executor reports
// now (O(1) per progress event, the path index is kept) and reports whether they changed.
func (h *Handler) followActiveSource(id string) bool {
	job := h.state.Job(id)
	if job == nil {
		return false
	}
	return ui.SetJobPathMarkSources(h.model.JobPathMarks, id, job.ActiveSource(), job.SourceVersion(), job.SourcePhases)
}

// batchAffectsVisible reports whether the batch requires an immediate visible-area repaint
// (independent of whether the Jobs view itself is open — the caller ORs in viewJobs), moved
// out of applyJobEventBatch's dense affectVisible boolean expression.
func (h *Handler) batchAffectsVisible(f batchFlags) bool {
	return f.Terminal || f.Blocker ||
		((f.MarkUpdate || f.ActiveSource) && (ui.PanelTouchedByJobs(h.model.Primary.PathString(), h.model.JobPathMarks) ||
			ui.PanelTouchedByJobs(h.model.Secondary.PathString(), h.model.JobPathMarks) ||
			h.state.JobsWaitingDecision() > 0)) ||
		(f.Progress && h.model.MenuBarLayoutReserved() && h.state.HasNonFinishedJob())
}

// batchIsMenuBarStripOnly reports whether the batch only needs the menu-bar activity strip
// repainted (progress with a live non-finished job, and nothing terminal/blocker/mark-related),
// moved out of applyJobEventBatch's dense lastBatchMenuBarStripOnly boolean expression.
func (h *Handler) batchIsMenuBarStripOnly(f batchFlags) bool {
	return f.Progress && !f.Terminal && !f.Blocker && !f.MarkUpdate && !f.ActiveSource &&
		h.model.MenuBarLayoutReserved() && h.state.HasNonFinishedJob()
}

// pollJobEvents drains pending worker events into UI model state.
// It returns whether any event was processed (caller should repaint when appropriate).
func (h *Handler) PollEvents() bool {
	h.affectVisible = false
	h.lastBatchMenuBarStripOnly = false
	batch := h.drainJobEventChannel()
	if len(batch) == 0 {
		return false
	}
	h.applyJobEventBatch(batch)
	return true
}

// applyJobRefreshes executes the filesystem I/O side-effects that were deferred
// by pollJobEvents(). It must only be called from the jobsWakePayload handler in
// Run() — never during key-event handling — so that statfs/readdir syscalls never
// block the UI event loop while the user is navigating or making selections.
// The return value is true when both panels were reloaded after a terminal job event.
func (h *Handler) ApplyRefreshes() bool {
	switch {
	case h.refreshTerminal:
		h.refreshTerminal = false
		h.refreshProgress = false
		h.refreshDestListing = false
		h.refreshSourceListing = false
		h.applyJobsRetention()
		h.SyncJobPathMarks()
		h.host.RefreshBothPanels()
		h.promptDanglingDirsIfAny()
		return true
	default:
		didProgress := h.refreshProgress
		h.refreshProgress = false
		now := time.Now()
		if didProgress && h.config.Jobs.FreeSpaceOnProgressWake && now.Sub(h.lastFreeSpace) >= config.JobProgressSlowRefreshInterval {
			h.lastFreeSpace = now
			h.host.RequestBothPanelsVolumeSpaceRefreshAsync()
		}
		if h.model.ViewMode == ui.ViewJobs {
			// The jobs view covers the file lists: hold the re-list until it is left
			// (ReconcileJobsViewExit posts a wake) or the next wake outside it.
			h.refreshDestListing = h.refreshDestListing || didProgress
			return false
		}
		reloadDest := h.refreshDestListing || (didProgress && now.Sub(h.lastDestRelist) >= config.JobProgressSlowRefreshInterval)
		if reloadDest {
			h.lastDestRelist = now
		}
		h.refreshDestListing = false
		reloadSources := h.refreshSourceListing
		h.refreshSourceListing = false
		h.reloadJobPanels(reloadDest, reloadSources)
		return false
	}
}

// reloadJobPanels re-lists panels a non-finished job is changing: with dest, those inside its
// write (destination) tree so names appear as soon as they exist on disk; with sources, those
// listing a source it removes so names leave once they are gone (the periodic refresh mostly
// yields to the job's volume).
// Uses panel.RefreshIfChanged (async when a scheduler is wired; an unchanged listing is not
// re-applied); ApplyRefreshes decides when (a new item at once, byte-only progress at most every
// config.JobProgressSlowRefreshInterval), and same-directory loads supersede in-flight ones.
func (h *Handler) reloadJobPanels(dest, sources bool) {
	marks := h.model.JobPathMarks
	if len(marks) == 0 || (!dest && !sources) {
		return
	}
	for _, pan := range []*panel.State{h.host.PrimaryPanel(), h.host.SecondaryPanel()} {
		if pan == nil {
			continue
		}
		marked := false
		if dest {
			marked, _ = ui.PanelInsideJobWriteTree(pan.PathString(), marks)
		}
		if marked || (sources && ui.PanelListsJobRemovedSources(pan.PathString(), marks)) {
			_ = pan.RefreshIfChanged(0)
		}
	}
}

func (h *Handler) updateJobMessage(ev jobs.Event) {
	switch ev.Type {
	case jobs.EventStarted:
		if !h.reportsOwnOutcome(ev.JobID) {
			h.host.SetTransientMessage("Job started", ui.MessageUrgencyInfo)
		}
	case jobs.EventCompleted:
		if !h.reportsOwnOutcome(ev.JobID) {
			if job := h.state.Job(ev.JobID); job != nil && job.DeleteEmptyDirsOnly {
				if kept := job.Ops.Stats().Skipped; kept > 0 {
					h.host.SetTransientMessage(fmt.Sprintf("%d %s kept: no longer empty or not removable", kept, jobbridge.Plural(kept, "directory", "directories")), ui.MessageUrgencyWarn)
					return
				}
			}
			h.host.SetTransientMessage("Job completed", ui.MessageUrgencySuccess)
		}
	case jobs.EventFailed:
		h.host.SetJobFailedTransientMessage(ev.Err, ev.Error)
	case jobs.EventCanceled:
		h.host.SetTransientMessage("Job canceled", ui.MessageUrgencyInfo)
	}
}

// reportsOwnOutcome reports whether job id is a task that shows its own result (Task.ReportsOwnOutcome).
func (h *Handler) reportsOwnOutcome(id string) bool {
	job := h.state.Job(id)
	return job != nil && job.Task != nil && job.Task.ReportsOwnOutcome
}

func (h *Handler) commitJob(job *jobs.Job) {
	h.state.AddJob(job)
	h.SyncJobsList()
	h.SyncJobPathMarks()
}

// AddTaskJob queues a task job working on sources (see jobs.Task).
func (h *Handler) AddTaskJob(task *jobs.Task, sources []pathloc.Path) {
	h.commitJob(jobs.NewTaskJob(task, sources))
}

// AddRsyncJob queues an rsync job running task: sources are read and dest written, for the path
// marks (see jobs.NewRsyncJob).
func (h *Handler) AddRsyncJob(task *jobs.Task, sources []pathloc.Path, dest pathloc.Path) {
	h.commitJob(jobs.NewRsyncJob(task, sources, dest))
}

// AddTransferJob enqueues a copy or move job after scanning. It reports false, after showing why,
// when no job was queued.
func (h *Handler) AddTransferJob(req TransferJobRequest) bool {
	srcLocs, err := pathloc.ParseAll(req.Sources)
	if err != nil {
		h.host.SetTransientMessage(fmt.Sprintf("Queue job: %v", err), ui.MessageUrgencyError)
		return false
	}
	destLoc, err := pathloc.Parse(req.Dest)
	if err != nil {
		h.host.SetTransientMessage(fmt.Sprintf("Queue job: %v", err), ui.MessageUrgencyError)
		return false
	}
	if msg := indexTransferRefusal(req.Type, srcLocs, destLoc); msg != "" {
		h.host.SetTransientMessage(msg, ui.MessageUrgencyWarn)
		return false
	}
	if req.ExactDest && len(srcLocs) != 1 {
		h.host.SetTransientMessage("Queue job: exact destination needs exactly one source", ui.MessageUrgencyError)
		return false
	}
	// The destination's directory-ness comes from the caller's worker probe, never a Stat here.
	// An exact destination is never a container.
	destIsDir := !req.ExactDest && req.DestIsDir
	job := &jobs.Job{
		ID:                  jobs.NewJobID(),
		Type:                req.Type,
		Status:              jobs.StatusScanning,
		Sources:             srcLocs,
		Destination:         destLoc,
		DestIsDir:           destIsDir,
		ExactDest:           req.ExactDest,
		PausedAfterScan:     req.StartPaused,
		PreservePermissions: req.Preserve.PreservePermissions,
		PreserveTimestamps:  req.Preserve.PreserveTimestamps,
		FlattenIntoDest:     req.Preserve.FlattenIntoDest,
		// DereferenceSymlinks is Copy-only: this is the single place that decides the value
		// written onto the job, and it is unconditionally false for Move regardless of what
		// the dialog/request asked for.
		DereferenceSymlinks: req.Preserve.DereferenceSymlinks && req.Type == jobs.TypeCopy,
		RemoveDanglingDirs:  req.Type == jobs.TypeMove && req.Preserve.RemoveEmptyDirs,
		ConflictRules:       req.Preserve.ConflictRules,
	}
	job.PromptDanglingDirs = req.Type == jobs.TypeMove && !job.RemoveDanglingDirs && h.config.Operations.RemoveDanglingDirs
	h.setDanglingDirStop(job)
	h.applySizeEstimate(job, req.Sources)
	h.commitJob(job)
	return true
}

// indexTransferRefusal explains why a transfer touching a fileindex:// location (browse mode, which
// changes the index only) cannot be queued, or "": the index is read-only for copies into it, a
// copy inside it would have no writable index to land in, and a move across its boundary would
// copy the file and then remove only its index entry. Copying out of it and moving inside it
// are fine.
func indexTransferRefusal(t jobs.Type, sources []pathloc.Path, dest pathloc.Path) string {
	destIndex := dest.Scheme() == pathloc.SchemeFileIndex
	for _, src := range sources {
		srcIndex := src.Scheme() == pathloc.SchemeFileIndex
		switch {
		case destIndex && (!srcIndex || t == jobs.TypeCopy):
			return ops.IndexReadOnlyRefusal
		case srcIndex && !destIndex && t != jobs.TypeCopy:
			return ops.IndexMoveOutRefusal
		}
	}
	return ""
}

// applySizeEstimate seeds a copy or move job's byte total from what the active panel already
// knows about its sources (ui.SourceSizeEstimates: listing sizes and the disk-usage cache, no
// filesystem access). Callers enqueue before clearing the selection so off-listing metadata is
// still there. A copy takes any positive estimate as a floor its counting walk replaces; a move,
// which has no counting walk, takes it only when every source is known, since an unknown source
// would never be credited and stall the byte percent.
func (h *Handler) applySizeEstimate(job *jobs.Job, sources []string) {
	if job.Type != jobs.TypeCopy && job.Type != jobs.TypeMove {
		return
	}
	active := h.host.FocusedPanel()
	if active == nil {
		return
	}
	lookup := func(p string) (localfs.Entry, bool) {
		if e, ok := active.ListingEntryAt(p); ok {
			return e, true
		}
		return active.OffListingMetaAt(p)
	}
	per, total, complete := ui.SourceSizeEstimates(sources, lookup, !active.Path.HasSubtreeSizes(), h.host.DiskUsagePainter())
	if total <= 0 || (job.Type == jobs.TypeMove && !complete) {
		return
	}
	job.EstimatedBytes = total
	job.TotalBytes = total
	if job.Type == jobs.TypeMove {
		job.SourceSizeHints = per
	}
}

// EnqueueDeleteJob queues a delete job. A fileindex:// source is removed from the index only.
// promptDangling requests the post-completion
// "remove directories left empty" prompt for browser-initiated deletes; callers with
// their own empty-dirs confirm (dedup) or that are themselves the dangling-dirs
// cleanup pass false to avoid double-prompting. The [operations].remove_dangling_directories
// gate is applied here, the single place that decides the job field — callers only
// say whether they want prompting at all.
func (h *Handler) EnqueueDeleteJob(sources []string, removeEmptyDirs, promptDangling bool) {
	h.enqueueDeleteJob(sources, removeEmptyDirs, promptDangling, false, nil)
}

// EnqueueDedupDeleteJob queues the dedup view's delete: fileindex:// sources still on disk are
// deleted there (and their records follow), those already gone only lose their record
// (Job.DeleteOnDisk). The view has its own empty-dirs confirm, so there is no dangling prompt.
func (h *Handler) EnqueueDedupDeleteJob(sources []string, removeEmptyDirs bool, emptyDirStops []pathloc.Path) {
	h.enqueueDeleteJob(sources, removeEmptyDirs, false, true, emptyDirStops)
}

// EnqueueEmptyDirsDeleteJob queues the removal of directories found empty earlier: rmdir only, so a
// file that arrived in one since then is safe and that directory stays.
func (h *Handler) EnqueueEmptyDirsDeleteJob(dirs []string) {
	srcLocs, err := pathloc.ParseAll(dirs)
	if err != nil {
		h.host.SetTransientMessage(fmt.Sprintf("Queue delete: %v", err), ui.MessageUrgencyError)
		return
	}
	h.commitJob(&jobs.Job{
		ID:                  jobs.NewJobID(),
		Type:                jobs.TypeDelete,
		Status:              jobs.StatusQueued,
		Sources:             srcLocs,
		TotalFiles:          len(dirs),
		DeleteEmptyDirsOnly: true,
	})
}

func (h *Handler) enqueueDeleteJob(sources []string, removeEmptyDirs, promptDangling, onDisk bool, emptyDirStops []pathloc.Path) {
	srcLocs, err := pathloc.ParseAll(sources)
	if err != nil {
		h.host.SetTransientMessage(fmt.Sprintf("Queue delete: %v", err), ui.MessageUrgencyError)
		return
	}
	job := &jobs.Job{
		ID:                    jobs.NewJobID(),
		Type:                  jobs.TypeDelete,
		Status:                jobs.StatusQueued,
		Sources:               srcLocs,
		TotalFiles:            len(sources),
		DeleteRemoveEmptyDirs: removeEmptyDirs,
		DeleteEmptyDirStops:   emptyDirStops,
		DeleteOnDisk:          onDisk,
		PromptDanglingDirs:    promptDangling && h.config.Operations.RemoveDanglingDirs,
	}
	h.setDanglingDirStop(job)
	h.commitJob(job)
}

func (h *Handler) EnqueueExtractJob(sources []string, dest string, asDirectory bool) {
	srcLocs, err := pathloc.ParseAll(sources)
	if err != nil {
		h.host.SetTransientMessage(fmt.Sprintf("Queue extract: %v", err), ui.MessageUrgencyError)
		return
	}
	destLoc, err := pathloc.Parse(dest)
	if err != nil {
		h.host.SetTransientMessage(fmt.Sprintf("Queue extract: %v", err), ui.MessageUrgencyError)
		return
	}
	job := &jobs.Job{
		ID:          jobs.NewJobID(),
		Type:        jobs.TypeExtract,
		Status:      jobs.StatusQueued,
		Sources:     srcLocs,
		Destination: destLoc,
		// The planner already verified the destination is a directory (local or remote).
		DestIsDir:  true,
		TotalFiles: len(sources),

		ExtractAsDirectory: asDirectory,
	}
	h.commitJob(job)
}

// AddFlattenJob enqueues a flatten (move children + optional empty-dir cleanup) job.
func (h *Handler) AddFlattenJob(req FlattenJobRequest) {
	srcLocs, err := pathloc.ParseAll(req.Roots)
	if err != nil {
		h.host.SetTransientMessage(fmt.Sprintf("Queue job: %v", err), ui.MessageUrgencyError)
		return
	}
	destLoc, err := pathloc.Parse(req.Dest)
	if err != nil {
		h.host.SetTransientMessage(fmt.Sprintf("Queue job: %v", err), ui.MessageUrgencyError)
		return
	}
	job := &jobs.Job{
		ID:                 jobs.NewJobID(),
		Type:               jobs.TypeFlatten,
		Status:             jobs.StatusQueued,
		Sources:            srcLocs,
		Destination:        destLoc,
		DestIsDir:          true, // ExecuteFlatten creates a missing destination directory
		FlattenRemoveEmpty: req.RemoveEmpty,
		FlattenRecursive:   req.Recursive,
	}
	h.commitJob(job)
}

// AddUnflattenJob enqueues an unflatten job (see ops.ExecuteUnflatten).
func (h *Handler) AddUnflattenJob(req UnflattenJobRequest) {
	srcLocs, err := pathloc.ParseAll(req.Sources)
	if err != nil {
		h.host.SetTransientMessage(fmt.Sprintf("Queue job: %v", err), ui.MessageUrgencyError)
		return
	}
	dirLoc, err := pathloc.Parse(req.Dir)
	if err != nil {
		h.host.SetTransientMessage(fmt.Sprintf("Queue job: %v", err), ui.MessageUrgencyError)
		return
	}
	h.commitJob(&jobs.Job{
		ID:          jobs.NewJobID(),
		Type:        jobs.TypeUnflatten,
		Status:      jobs.StatusQueued,
		Sources:     srcLocs,
		Destination: dirLoc,
		DestIsDir:   true,
		TotalFiles:  len(srcLocs),
	})
}

func (h *Handler) AffectVisible() bool             { return h.affectVisible }
func (h *Handler) LastBatchMenuBarStripOnly() bool { return h.lastBatchMenuBarStripOnly }
func (h *Handler) ListStale() bool                 { return h.listStale }
func (h *Handler) SetListStale(v bool)             { h.listStale = v }
func (h *Handler) StopWakeTimer()                  { h.stopJobsWakeTimer() }
