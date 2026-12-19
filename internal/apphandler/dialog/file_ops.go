package dialog

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/paranoidi/paras-commander/internal/filenameenc"
	"github.com/paranoidi/paras-commander/internal/fsbackend"
	"github.com/paranoidi/paras-commander/internal/jobbridge"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// CloseFileDialog closes the file dialog and clears its disk-usage scan reconcile cache.
// Closing FileDialogDuplicate, FileDialogExtract or FileDialogRsync also clears its destination-target panel markers.
// Closing FileDialogSFTPPassword also releases the SFTP password waiter.
func (h *Handler) CloseFileDialog() {
	wasSFTPPassword := h.model.FileDialog.Open && h.model.FileDialog.DialogType == dialog.FileDialogSFTPPassword
	wasTargetMarking := h.model.FileDialog.Open && dialog.FileDialogMarksDestinationPanel(h.model.FileDialog.DialogType)
	massRenameApplied := h.model.FileDialog.Open && h.model.FileDialog.DialogType == dialog.FileDialogMassRename && h.model.FileDialog.MassRenameApplied
	h.ClearDeleteDialogReconcileCache()
	h.model.FileDialog = dialog.FileDialogState{}
	if wasTargetMarking {
		h.model.DestinationTargetPrimary = false
		h.model.DestinationTargetSecondary = false
	}
	if massRenameApplied {
		h.actionTargetPanel().ClearSelection()
	}
	if wasSFTPPassword {
		h.host.CancelSFTPPassword()
	}
}

// TryDispatchFileOps handles file-operation dialog openers and copy/move/duplicate actions. An
// action that takes the focused panel's selection waits first (see deferForSelectionResolve) when
// the panel has no entry for some selected path, so no handler stats on the UI goroutine.
func (h *Handler) TryDispatchFileOps(actionID string) bool {
	h.selectionResolveGen++ // a newer dispatch supersedes a pending resolve
	if h.deferForSelectionResolve(actionID) {
		return true
	}
	return h.dispatchFileOp(actionID)
}

// dispatchFileOp runs the file-operation action: the single switch behind TryDispatchFileOps.
func (h *Handler) dispatchFileOp(actionID string) bool {
	activePanel := h.host.FocusedPanel()
	switch actionID {
	case keymap.ActionFileRename:
		h.OpenRenameDialog(activePanel)
	case keymap.ActionFileDelete:
		h.OpenDeleteDialog(h.model.FocusedPanelID())
	case keymap.ActionFileMkdir:
		h.OpenMkdirDialog(false)
	case keymap.ActionFileMkdirOpenInOther:
		h.OpenMkdirDialog(true)
	case keymap.ActionFileChmod:
		h.openChmodDialog(activePanel)
	case keymap.ActionFileChown:
		h.openChownDialog(activePanel)
	case keymap.ActionFileSymlink:
		h.openSymlinkDialog(activePanel)
	case keymap.ActionFileHardlink:
		h.openHardlinkDialog(activePanel)
	case keymap.ActionFileExtract:
		h.OpenExtractDialog(activePanel)
	case keymap.ActionFileRsync:
		h.OpenRsyncDialog(activePanel)
	case keymap.ActionFileFlatten:
		h.OpenFlattenDialog()
	case keymap.ActionFileUnflatten:
		h.RunUnflatten()
	case keymap.ActionCopy:
		h.OpenCopyDialog()
	case keymap.ActionFileDuplicate:
		h.activateDuplicateAction()
	case keymap.ActionMove:
		h.OpenMoveDialog()
	case keymap.ActionFileRunForEach:
		if h.model.ViewMode == ui.ViewBrowser {
			h.commands.OpenRunForEachDialog()
		}
	default:
		return false
	}
	return true
}

// RefreshBothPanels re-lists both panels (and the views' embedded panels while open, see
// Host.RefreshEmbeddedPanels), walking up when their directory vanished (e.g. a completed job removed the
// active panel's cwd), then applies any pending post-transfer focus
// (see ReconcilePendingPanelFocus) and refreshes the quick-view preview.
// When reloads are async, ApplyQuickViewPreviewImmediately also runs from each panel's OnApplied
// so the overlay tracks the post-reload cursor rather than the stale pre-refresh listing.
func (h *Handler) RefreshBothPanels() {
	viewportRows := h.host.FocusedViewportRows()
	onApplied := func() {
		h.applyPendingPanelFocus()
		h.preview.ApplyQuickViewPreviewImmediately()
	}
	_ = h.model.Primary.RefreshWithHook(viewportRows, onApplied)
	_ = h.model.Secondary.RefreshWithHook(viewportRows, onApplied)
	h.host.RefreshEmbeddedPanels(func(int) func() { return nil })
	h.host.PruneVanished()
	// Immediate attempt for the (still common) case where nothing is actually async — e.g. no
	// scheduler wired. When the reload above is async, this attempt is a harmless no-op (entries
	// are still stale) and OnApplied / ReconcilePendingPanelFocus retries once the reload lands.
	h.applyPendingPanelFocus()
	h.preview.ApplyQuickViewPreviewImmediately()
}

// RefreshBothPanelsWithFocus is RefreshBothPanels, except the panel matching panelID reloads via
// RefreshWithHook so onApplied runs once, right after that panel's own reload lands (sync or async) — used by rename/mkdir, whose target already exists on disk by
// the time this runs, so the very next reload of that specific panel is guaranteed to contain it.
// Unlike RefreshBothPanels this does not touch pendingPanelFocus/applyPendingPanelFocus — that
// mechanism is reserved for post-job focus (duplicate / transfer-to-other-panel; see
// ReconcilePendingPanelFocus).
func (h *Handler) RefreshBothPanelsWithFocus(panelID int, onApplied func()) {
	viewportRows := h.host.FocusedViewportRows()
	wrap := func() {
		if onApplied != nil {
			onApplied()
		}
		h.preview.ApplyQuickViewPreviewImmediately()
	}
	plain := func() { h.preview.ApplyQuickViewPreviewImmediately() }
	// An unknown panelID (a view panel closed under the dialog) falls back to Secondary so
	// onApplied still runs.
	target := panelID
	if target != ui.PrimaryPanel && !h.host.IsEmbeddedPanel(target) {
		target = ui.SecondaryPanel
	}
	// hook is the reload hook of panel id: wrap on the target panel, otherwise.
	hook := func(id int, otherwise func()) func() {
		if id == target {
			return wrap
		}
		return otherwise
	}
	noop := func() {}
	_ = h.model.Primary.RefreshWithHook(viewportRows, hook(ui.PrimaryPanel, plain))
	_ = h.model.Secondary.RefreshWithHook(viewportRows, hook(ui.SecondaryPanel, plain))
	h.host.RefreshEmbeddedPanels(func(id int) func() { return hook(id, noop) })
	h.host.PruneVanished()
	h.preview.ApplyQuickViewPreviewImmediately()
}

// ReconcilePendingPanelFocus retries a deferred select scheduled after a transfer job enqueue
// (duplicate focus-after, or copy/move into the other panel): the target may not exist yet at
// enqueue time (AddTransferJob only queues an async job), so the focus can't be tied to a
// specific reload the way rename/mkdir's can — it lands later, off of the job's own
// terminal-event refresh. Called from App.reconcileAfterEvent after every event (including that
// later refresh), matching that chokepoint's idempotent, retry-until-it-holds design.
func (h *Handler) ReconcilePendingPanelFocus() {
	h.applyPendingPanelFocus()
}

// OpenRenameDialog opens the mass-rename dialog when p has a selection, otherwise the
// single-entry rename dialog.
func (h *Handler) OpenRenameDialog(p *panel.State) {
	if len(p.SelectedPaths) > 0 {
		h.OpenMassRenameDialog(p)
		return
	}
	entry, err := ops.ResolveSourceSingle(p)
	if err != nil {
		h.host.SetErrorMessage("Rename", err)
		return
	}
	h.openRenameDialogForEntry(entry, h.indexOnlyNote(p, renameIndexNote))
}

// OpenRenameDialogForPath opens the single-entry rename dialog for the file at path (Compare
// cursor row), whatever the panel's selection or cursor.
func (h *Handler) OpenRenameDialogForPath(path string) {
	entry, err := localfs.EntryFromPath(path)
	if err != nil {
		h.host.SetErrorMessage("Rename", err)
		return
	}
	h.openRenameDialogForEntry(entry, "")
}

func (h *Handler) openRenameDialogForEntry(entry localfs.Entry, note string) {
	name := entry.Name
	nameRunes := len([]rune(name))
	encCands := filenameenc.DetectCandidates(name)
	renameEnc := make([]dialog.RenameEncodingCandidate, 0, len(encCands))
	for _, c := range encCands {
		renameEnc = append(renameEnc, dialog.RenameEncodingCandidate{Label: c.Label, UTF8: c.UTF8})
	}
	fields := []dialog.FileDialogField{
		{Label: "Name", Value: name, Prefill: name, Cursor: nameRunes, PrefillPending: true},
	}
	h.model.FileDialog = dialog.FileDialogState{
		Open:                     true,
		DialogType:               dialog.FileDialogRename,
		Fields:                   fields,
		RenameSource:             entry.Path,
		RenamePhase:              dialog.RenamePhaseMain,
		RenameSlugifySep:         dialog.RenameSlugifyDot,
		RenameFocusAfter:         h.host.Config().Operations.RenameFocusAfter,
		RenameSourceIsDir:        entry.ResolvesToDir(),
		RenameEncodingCandidates: renameEnc,
		RenameEncodingSelected:   0,
		Note:                     note,
	}
}

// OpenMkdirDialog opens the mkdir dialog. openInInactive requests navigating the inactive
// panel to the newly created directory on success.
func (h *Handler) OpenMkdirDialog(openInInactive bool) {
	p := h.host.FocusedPanel()
	name := ""
	if entry, ok := p.CurrentEntry(); ok {
		name = mkdirPrefillName(entry)
	}
	cursor := 0
	if name != "" {
		cursor = len([]rune(name))
	}
	pending := name != ""
	fields := []dialog.FileDialogField{
		{Label: "Directory name", Value: name, Prefill: name, Cursor: cursor, PrefillPending: pending},
	}
	h.model.FileDialog = dialog.FileDialogState{
		Open:                true,
		DialogType:          dialog.FileDialogMkdir,
		Fields:              fields,
		MkdirShowActions:    len(p.SelectedPaths) > 0,
		MkdirAction:         dialog.MkdirActionCreate,
		MkdirOpenInInactive: openInInactive,
	}
}

// OpenDeleteDialog opens the delete confirmation for panelID's resolved source (selection or cursor entry).
func (h *Handler) OpenDeleteDialog(panelID int) {
	p := h.host.PanelByID(panelID)
	source, err := ops.ResolveSource(p)
	if err != nil {
		h.host.SetErrorMessage("Delete", err)
		return
	}
	panelPath := p.PathString()
	homeDir := h.model.UserHomeDir
	entries := make([]dialog.DeleteListEntry, len(source.Entries))
	for i, e := range source.Entries {
		entries[i] = dialog.DeleteListEntry{
			Name: dialog.DeleteListEntryName(panelPath, homeDir, e.Path, e.Name),
			Path: e.Path,
			Type: e.Type,
		}
	}
	if !h.host.Config().Operations.ConfirmDelete {
		h.model.FileDialog = dialog.FileDialogState{
			DialogType:    dialog.FileDialogDelete,
			DeleteEntries: entries,
		}
		h.ExecuteDelete()
		return
	}
	pruned := panel.PruneNestedPaths(ops.SourcePaths(source))
	h.ClearDeleteDialogReconcileCache()
	h.invalidateDeleteDialogDiskCache(p, pruned)
	h.deleteDialogSelGen = p.SelectionDerivedGen()
	h.deleteDialogPanelPath = panelPath
	h.deleteDialogPanelID = panelID
	h.deleteDialogPrunedPaths = pruned
	fd := dialog.FileDialogState{
		Open:          true,
		DialogType:    dialog.FileDialogDelete,
		DeleteSummary: h.DeleteDialogSummary(p, source),
		DeleteEntries: entries,
		Focus:         dlg.Cancel, // No is the safe default
		Note:          h.deleteNote(p, ops.SourcePaths(source)),
	}
	fd.DeleteLayoutMinWidth = dialog.ComputeDeleteDialogLayoutMinWidth(fd, ui.DialogListIconLeadingWidth(h.model.UseNerdfontIcons))
	h.model.FileDialog = fd
	h.ReconcileDeleteDialogScans()
}

// OpenDeleteDialogForPath shows the delete confirm dialog for the single entry at path
// (fullscreen viewer, Compare cursor row), never a panel selection. name is the list label.
func (h *Handler) OpenDeleteDialogForPath(path, name string) {
	if path == "" {
		return
	}
	entry, err := localfs.EntryFromPath(pathloc.DiskPath(path)) // a fileindex path's file
	if err != nil {
		h.host.SetErrorMessage("Delete", err)
		return
	}
	note, listed := "", entry.Path
	if loc, err := pathloc.Parse(path); err == nil && fsbackend.Default().IsIndexOnly(loc) {
		note, listed = deleteIndexNote, path
	}
	entries := []dialog.DeleteListEntry{{
		Name: name,
		Path: listed,
		Type: entry.Type,
	}}
	fd := dialog.FileDialogState{
		Open:          true,
		DialogType:    dialog.FileDialogDelete,
		DeleteSummary: ui.FormatDeleteImpactSummary(1, entry.Size, false, ""),
		DeleteEntries: entries,
		Note:          note,
		Focus:         dlg.Cancel, // No is the safe default
	}
	fd.DeleteLayoutMinWidth = dialog.ComputeDeleteDialogLayoutMinWidth(fd, ui.DialogListIconLeadingWidth(h.model.UseNerdfontIcons))
	h.ClearDeleteDialogReconcileCache()
	h.deleteDialogPanelID = deleteDialogNoPanel
	h.model.FileDialog = fd
}

// PromptDanglingDirDelete is the jobsctrl.Host.PromptDanglingDirDelete implementation: it opens
// the delete confirmation for directories a completed move/delete job left empty, unless
// another modal already owns the screen — in that case the dirs simply stay visible in the
// panel and a transient message is surfaced instead of clobbering whatever the user has open.
func (h *Handler) PromptDanglingDirDelete(dirs []string) {
	if len(dirs) == 0 {
		return
	}
	if h.model.AnyModalOpen() {
		h.host.SetTransientMessage(fmt.Sprintf("%d empty %s left behind", len(dirs), jobbridge.Plural(len(dirs), "directory", "directories")), ui.MessageUrgencyInfo)
		return
	}
	h.openDanglingDirsDeleteDialog(dirs)
}

// openDanglingDirsDeleteDialog opens the standard delete confirmation for directories left
// empty by a completed move/delete job, reusing the browser dialog (list + summary + Yes/No).
// Modeled on the dedup empty-dirs confirm; defaults to Yes (index 0) — removing already-empty
// directories is low-risk, same rationale as dedup.
func (h *Handler) openDanglingDirsDeleteDialog(dirs []string) {
	entries := make([]dialog.DeleteListEntry, len(dirs))
	for i, d := range dirs {
		entries[i] = dialog.DeleteListEntry{Name: d, Path: d, Type: localfs.EntryDirectory}
	}
	fd := dialog.FileDialogState{
		Open:               true,
		DialogType:         dialog.FileDialogDelete,
		DeleteSummary:      fmt.Sprintf("%d %s left empty", len(dirs), jobbridge.Plural(len(dirs), "directory", "directories")),
		DeleteEntries:      entries,
		Focus:              dlg.OK, // Yes default: removing already-empty directories is low risk
		DeleteDanglingDirs: true,
	}
	fd.DeleteLayoutMinWidth = dialog.ComputeDeleteDialogLayoutMinWidth(fd, ui.DialogListIconLeadingWidth(h.model.UseNerdfontIcons))
	h.model.FileDialog = fd
}

func (h *Handler) openChmodDialog(p *panel.State) {
	if !p.Path.IsLocal() {
		h.host.SetTransientMessage(pathloc.Unavailable("Chmod", p.Path), ui.MessageUrgencyWarn)
		return
	}
	_, err := ops.ResolveSource(p)
	if err != nil {
		h.host.SetErrorMessage("Chmod", err)
		return
	}
	fields := []dialog.FileDialogField{
		{Label: "Mode", Value: ""},
	}
	h.model.FileDialog = dialog.FileDialogState{
		Open:       true,
		DialogType: dialog.FileDialogChmod,
		Fields:     fields,
	}
	h.model.FileDialog.Fields[0].Cursor = 0
}

func (h *Handler) openChownDialog(p *panel.State) {
	if !p.Path.IsLocal() {
		h.host.SetTransientMessage(pathloc.Unavailable("Chown", p.Path), ui.MessageUrgencyWarn)
		return
	}
	_, err := ops.ResolveSource(p)
	if err != nil {
		h.host.SetErrorMessage("Chown", err)
		return
	}
	fields := []dialog.FileDialogField{
		{Label: "User", Value: ""},
		{Label: "Group", Value: ""},
	}
	h.model.FileDialog = dialog.FileDialogState{
		Open:       true,
		DialogType: dialog.FileDialogChown,
		Fields:     fields,
	}
}

// linkDefaultPath is the default path of a new link called name: in the destination panel's real
// directory (a fileindex:// panel's host path), or in src's when the destination has none (SFTP,
// the list of a flat tag view).
func (h *Handler) linkDefaultPath(src *panel.State, name string) string {
	dst := h.host.DestinationPanel().Path
	dir, ok := dst.HostPath()
	if !ok || dst.IsTagList() {
		dir = src.PathString()
	}
	return pathloc.Join(dir, name)
}

func (h *Handler) openSymlinkDialog(p *panel.State) {
	if !p.Path.IsLocal() {
		h.host.SetTransientMessage(pathloc.Unavailable("Symlink", p.Path), ui.MessageUrgencyWarn)
		return
	}
	entry, err := ops.ResolveSourceSingle(p)
	if err != nil {
		h.host.SetErrorMessage("Symlink", err)
		return
	}
	targetPath := entry.Path
	defaultLink := h.linkDefaultPath(p, entry.Name)
	fields := []dialog.FileDialogField{
		{Label: "Target", Value: targetPath, Cursor: len([]rune(targetPath)), PathPicker: true},
		{Label: "Link path", Value: defaultLink, Cursor: len([]rune(defaultLink)), PathPicker: true},
	}
	h.model.FileDialog = dialog.FileDialogState{
		Open:       true,
		DialogType: dialog.FileDialogSymlink,
		Fields:     fields,
	}
	h.SyncFocusedFileDialogPathFieldCompletion()
}

func (h *Handler) openHardlinkDialog(p *panel.State) {
	if !p.Path.IsLocal() {
		h.host.SetTransientMessage(pathloc.Unavailable("Hardlink", p.Path), ui.MessageUrgencyWarn)
		return
	}
	entry, err := ops.ResolveSourceSingle(p)
	if err != nil {
		h.host.SetErrorMessage("Hardlink", err)
		return
	}
	sourcePath := entry.Path
	defaultDest := h.linkDefaultPath(p, entry.Name)
	fields := []dialog.FileDialogField{
		{Label: "Source", Value: sourcePath, Cursor: len([]rune(sourcePath)), PathPicker: true},
		{Label: "New path", Value: defaultDest, Cursor: len([]rune(defaultDest)), PathPicker: true},
	}
	h.model.FileDialog = dialog.FileDialogState{
		Open:       true,
		DialogType: dialog.FileDialogHardlink,
		Fields:     fields,
	}
	h.SyncFocusedFileDialogPathFieldCompletion()
}

func (h *Handler) ExecuteFileDialog() {
	switch h.model.FileDialog.DialogType {
	case dialog.FileDialogRunForEach:
		h.commands.ExecuteRunForEach()
	case dialog.FileDialogMassRename:
		h.ExecuteMassRename()
	case dialog.FileDialogRename:
		h.executeRename()
	case dialog.FileDialogDuplicate:
		h.executeDuplicate()
	case dialog.FileDialogMkdir:
		h.executeMkdir()
	case dialog.FileDialogDelete:
		h.ExecuteDelete()
	case dialog.FileDialogChmod:
		h.executeChmod()
	case dialog.FileDialogChown:
		h.executeChown()
	case dialog.FileDialogSymlink:
		h.executeSymlink()
	case dialog.FileDialogHardlink:
		h.executeHardlink()
	case dialog.FileDialogExtract:
		h.ExecuteExtract()
	case dialog.FileDialogRsync:
		h.ExecuteRsync()
	case dialog.FileDialogAddBookmark:
		h.ExecuteAddBookmark()
	case dialog.FileDialogSFTPPassword:
		h.host.ExecuteSFTPPassword()
	case dialog.FileDialogIndexInit:
		h.host.ExecuteIndexInit()
	case dialog.FileDialogNavigateTo:
		h.executeNavigateTo()
	default:
		h.CloseFileDialog()
	}
}

// actionTargetPanelID is the one source of the panel a selection-taking dialog action (rename,
// delete confirm, the selection-resolve gate and its continuation) acts on: the focused column's panel in Compare (which need
// not be the active panel), otherwise the focused panel.
func (h *Handler) actionTargetPanelID() int {
	if h.model.ViewMode == ui.ViewCompare {
		return h.model.CompareView.FocusedPanelID()
	}
	return h.model.FocusedPanelID()
}

func (h *Handler) actionTargetPanel() *panel.State {
	return h.host.PanelByID(h.actionTargetPanelID())
}

func (h *Handler) executeRename() {
	panelID := h.actionTargetPanelID()
	p := h.host.PanelByID(panelID)
	d := &h.model.FileDialog
	if len(d.Fields) == 0 {
		h.CloseFileDialog()
		return
	}
	newName := d.Fields[0].Value
	sourcePath := d.RenameSource
	if sourcePath == "" {
		h.CloseFileDialog()
		return
	}
	focusAfter := d.RenameFocusAfter
	openInOther := d.RenameOpenInOther && d.RenameSourceIsDir
	panelPath := p.PathString()
	if h.useRemoteFileOp(sourcePath, panelPath) {
		entry := localfs.Entry{Name: sourcePath, Path: sourcePath}
		if loc, err := pathloc.Parse(sourcePath); err == nil {
			entry.Name = loc.Base()
		}
		if d.RenameSourceIsDir {
			entry.Type = localfs.EntryDirectory
		}
		h.startRemoteRename(renameApply{
			entry: entry, focusAfter: focusAfter, openInOther: openInOther, panelID: panelID,
		}, newName, panelPath)
		return
	}
	retry := renameApply{focusAfter: focusAfter, openInOther: openInOther, panelID: panelID}
	entry, err := localfs.EntryFromPath(sourcePath)
	if err != nil {
		h.host.SetErrorMessage("Rename source", err)
		h.CloseFileDialog()
		return
	}
	plan, err := ops.PlanRename(entry, newName, panelPath)
	if err != nil {
		h.host.SetErrorMessage("Rename", err)
		h.CloseFileDialog()
		return
	}
	if err := ops.ExecuteRename(h.fsCtx(), plan); err != nil {
		if h.canElevate(err) {
			retry.entry = entry
			h.startElevatedRename(retry, newName, panelPath)
			return
		}
		h.host.SetErrorMessage("Rename failed", err)
		h.CloseFileDialog()
		return
	}
	h.CloseFileDialog()
	h.applyRenameSuccess(renameApply{
		plan: plan, entry: entry, focusAfter: focusAfter, openInOther: openInOther, panelID: panelID,
	})
}

// addRenameMarks records each renamed row under its own parent directory (tree rows can be nested).
func (h *Handler) addRenameMarks(p *panel.State, newPaths []string) {
	for _, np := range newPaths {
		if loc, err := pathloc.Parse(np); err == nil {
			p.AddRenameMarks(loc.Parent(), []string{loc.Base()})
		}
	}
}

// renameStep is the undo step for one rename of from to to; empty when either path is unparsable.
func renameStep(from, to string, isDir bool) []ops.UndoStep {
	f, err1 := pathloc.Parse(from)
	t, err2 := pathloc.Parse(to)
	if err1 != nil || err2 != nil {
		return nil
	}
	return []ops.UndoStep{{Kind: ops.UndoMoveBack, Path: t, From: f, IsDir: isDir}}
}

// refreshCompareAfterRename rescans the open Compare view: a new name changes how a row classifies
// (an equal pair turns relocated or one-sided), so its rows cannot simply be patched.
func (h *Handler) refreshCompareAfterRename() {
	if h.model.ViewMode == ui.ViewCompare {
		h.host.RefreshCompare()
	}
}

// recordRename shows a finished rename in the jobs view (nil-safe for tests without a jobs handler).
func (h *Handler) recordRename(steps []ops.UndoStep) {
	if h.jobs != nil {
		h.jobs.RecordRename(steps)
	}
}

func (h *Handler) applyRenameSuccess(st renameApply) {
	p := h.host.PanelByID(st.panelID)
	if !st.asJob {
		h.recordRename(renameStep(st.entry.Path, st.plan.NewPath, st.entry.Type == localfs.EntryDirectory))
	}
	p.RenameEntry(st.entry.Path, st.plan.NewName, h.host.PanelViewportRows(st.panelID))
	// RenameEntry only carries the selection of a listed entry; a Compare row can be nested.
	if p.IsSelectedPath(st.entry.Path) {
		p.TogglePathSelection(st.entry.Path)
		p.AddSelection(st.plan.NewPath)
	}
	if st.focusAfter {
		h.RefreshBothPanelsWithFocus(st.panelID, func() {
			h.host.PanelByID(st.panelID).SelectVisibleEntryPathCentered(st.plan.NewPath, h.host.PanelViewportRows(st.panelID))
		})
	} else {
		h.RefreshBothPanels()
	}
	h.addRenameMarks(p, []string{st.plan.NewPath})
	h.refreshCompareAfterRename()
	if st.openInOther {
		if err := h.host.NavigatePanelToPath(h.host.DestinationPanelID(), st.plan.NewPath, ""); err != nil {
			h.host.SetErrorMessage("Rename", err)
			return
		}
	}
	h.host.SetTransientMessage(fmt.Sprintf("Renamed to %s", st.plan.NewName), ui.MessageUrgencyInfo)
}

func (h *Handler) executeMkdir() {
	p := h.host.FocusedPanel()
	d := &h.model.FileDialog
	if len(d.Fields) == 0 {
		h.CloseFileDialog()
		return
	}
	input := d.Fields[0].Value
	action := dialog.MkdirActionCreate
	if d.MkdirShowActions {
		action = d.MkdirAction
	}
	openInInactive := d.MkdirOpenInInactive
	priorEntryPath := ""
	if entry, ok := p.CurrentEntry(); ok {
		priorEntryPath = entry.Path
	}
	panelPath := p.CursorDir().String()
	panelID := h.model.FocusedPanelID()

	// For copy/move post-actions, resolve sources up-front so a missing/empty
	// selection fails fast without leaving an empty directory behind. Remote
	// panels use the listing snapshot (no Stat) so reauth cannot deadlock the loop.
	var sources []string
	if action == dialog.MkdirActionCreateCopySelect || action == dialog.MkdirActionCreateMoveSelect {
		if !p.Path.IsLocal() {
			sources = selectedPanelSources(p)
			if len(sources) == 0 {
				h.host.SetErrorMessage("Mkdir", &ops.Error{Op: "mkdir", Text: "no files selected for transfer"})
				h.CloseFileDialog()
				return
			}
		} else {
			src, srcErr := ops.ResolveSource(p)
			if srcErr != nil {
				h.host.SetErrorMessage("Mkdir source", srcErr)
				h.CloseFileDialog()
				return
			}
			if src.Kind != ops.SourceSelected {
				h.host.SetErrorMessage("Mkdir", &ops.Error{Op: "mkdir", Text: "no files selected for transfer"})
				h.CloseFileDialog()
				return
			}
			sources = ops.SourcePaths(src)
			// A ghost row has no file to transfer: refuse as F5/F6 do, before the directory exists.
			if msg := panel.GhostRefusal(p.GhostSources(sources...)); msg != "" {
				h.host.SetTransientMessage(msg, ui.MessageUrgencyWarn)
				h.CloseFileDialog()
				return
			}
		}
	}

	st := mkdirApply{
		plan:           ops.MkdirPlan{Name: input},
		action:         action,
		sources:        sources,
		openInInactive: openInInactive,
		priorEntryPath: priorEntryPath,
		dir:            panelPath,
		panelID:        panelID,
	}
	if h.useRemoteFileOp(panelPath, input) {
		h.startRemoteMkdir(st)
		return
	}

	plan, err := ops.PlanMkdir(input, panelPath)
	if err != nil {
		h.host.SetErrorMessage("Mkdir", err)
		h.CloseFileDialog()
		return
	}
	if err := ops.ExecuteMkdir(h.fsCtx(), plan); err != nil {
		if h.canElevate(err) {
			h.startElevatedMkdir(st)
			return
		}
		h.host.SetErrorMessage("Mkdir failed", err)
		h.CloseFileDialog()
		return
	}
	st.plan = plan
	h.CloseFileDialog()
	h.applyMkdirSuccess(st)
}

func (h *Handler) applyMkdirSuccess(st mkdirApply) {
	plan := st.plan
	createdName := plan.Name
	if loc, err := pathloc.Parse(plan.Path); err == nil {
		createdName = loc.Base()
	}
	active := h.host.FocusedPanel()
	viewportRows := h.host.FocusedViewportRows()
	active.InsertEntry(localfs.Entry{
		Name: createdName,
		Path: plan.Path,
		Type: localfs.EntryDirectory,
		Mode: 0o755,
	}, viewportRows)
	focusPath := ""
	if st.openInInactive {
		if st.priorEntryPath != "" && st.priorEntryPath != plan.Path {
			focusPath = st.priorEntryPath
		}
		// The createdName-under-cursor fallback (step off the just-created directory before
		// reload) still runs synchronously below on the panel's pre-reload cursor state — no
		// specific target name to defer, so there is nothing to schedule here.
	} else {
		focusPath = plan.Path
	}
	if focusPath != "" {
		h.RefreshBothPanelsWithFocus(st.panelID, func() {
			h.host.PanelByID(st.panelID).SelectVisibleEntryPathInViewport(focusPath, h.host.PanelViewportRows(st.panelID))
		})
	} else {
		h.RefreshBothPanels()
	}
	if st.openInInactive {
		if entry, ok := active.CurrentEntry(); ok && entry.Name == createdName {
			if !active.SelectVisibleEntry("..") {
				for i := 0; i < active.VisibleEntryCount(); i++ {
					e, _, ok := active.VisibleEntry(i)
					if ok && e.Name != createdName {
						active.Cursor = i
						break
					}
				}
			}
		}
		active.EnsureCursorInViewport(viewportRows)
		if err := h.host.NavigatePanelToPath(h.host.DestinationPanelID(), plan.Path, ""); err != nil {
			h.host.SetErrorMessage("Mkdir", err)
			return
		}
	}

	switch st.action {
	case dialog.MkdirActionCreate:
		h.host.SetTransientMessage(fmt.Sprintf("Created directory %s", plan.Name), ui.MessageUrgencyInfo)
	case dialog.MkdirActionCreateCopySelect:
		if !h.AddTransferJob(jobs.TypeCopy, st.sources, plan.Path, false, h.TransferPreserveFromConfig(), true) {
			return // refused (shown)
		}
		h.host.FocusedPanel().ClearSelection()
		h.host.SetTransientMessage(fmt.Sprintf("Created %s; copy queued (%d %s)", plan.Name, len(st.sources), jobbridge.Plural(len(st.sources), "file", "files")), ui.MessageUrgencyInfo)
	case dialog.MkdirActionCreateMoveSelect:
		if !h.AddTransferJob(jobs.TypeMove, st.sources, plan.Path, false, h.TransferPreserveFromConfig(), true) {
			return // refused (shown)
		}
		h.host.FocusedPanel().ClearSelection()
		h.host.SetTransientMessage(fmt.Sprintf("Created %s; move queued (%d %s)", plan.Name, len(st.sources), jobbridge.Plural(len(st.sources), "file", "files")), ui.MessageUrgencyInfo)
	}
}

// deleteEntryPaths are the paths the open delete dialog lists.
func (h *Handler) deleteEntryPaths() []string {
	paths := make([]string, len(h.model.FileDialog.DeleteEntries))
	for i, e := range h.model.FileDialog.DeleteEntries {
		paths[i] = e.Path
	}
	return paths
}

// ExecuteDelete runs the delete confirmation dialog's Yes action: dangling-dirs cleanup,
// dedup-view delete, fullscreen-preview delete, or the standard panel-selection delete,
// depending on which context the dialog was opened from.
func (h *Handler) ExecuteDelete() {
	// Dangling-dirs cleanup: the dialog lists directories a completed move/delete
	// job left empty, not a fresh panel/preview selection. Must run before the
	// ViewMode branches below, which re-resolve sources from panel state.
	if h.model.FileDialog.DeleteDanglingDirs {
		paths := h.deleteEntryPaths()
		h.CloseFileDialog()
		h.jobs.EnqueueEmptyDirsDeleteJob(paths)
		h.host.SetTransientMessage(fmt.Sprintf("Delete queued (%d %s)", len(paths), jobbridge.Plural(len(paths), "directory", "directories")), ui.MessageUrgencyInfo)
		return
	}
	// Dedup delete: the dialog overlays the dedup view; route to the handler
	// which enqueues the job and prunes the marked rows.
	if h.model.ViewMode == ui.ViewDedup && !h.model.EmbeddedPanelFocused() {
		h.CloseFileDialog()
		h.openDedupEmptyDirsConfirm()
		return
	}
	if h.model.ViewMode == ui.ViewUnique && !h.model.EmbeddedPanelFocused() {
		paths := h.deleteEntryPaths()
		h.CloseFileDialog()
		if dirs := h.unique.BeginDelete(paths); len(dirs) > 0 {
			h.model.DedupEmptyDirsConfirm = dialog.DedupEmptyDirsConfirmState{Open: true, Focus: dialog.DedupEmptyDirsYes, Dirs: dirs}
		}
		return
	}
	// Other copies delete: the standard delete job, then the copies leave the list.
	if v, ok := h.viewSource(); ok && h.model.ViewMode == ui.ViewCopies {
		paths := h.deleteEntryPaths()
		h.CloseFileDialog()
		h.jobs.EnqueueDeleteJob(paths, false, true)
		v.FilesQueued(paths, true)
		h.host.SetTransientMessage(fmt.Sprintf("Delete queued (%d %s)", len(paths), jobbridge.Plural(len(paths), "file", "files")), ui.MessageUrgencyInfo)
		return
	}
	if h.model.ViewMode == ui.ViewFilePreview {
		path := h.model.FullscreenFilePreview.ListedPath()
		h.CloseFileDialog()
		h.jobs.EnqueueDeleteJob([]string{path}, false, true)
		h.preview.CloseFilePreviewFullscreen()
		h.host.SetTransientMessage("Delete queued (1 item)", ui.MessageUrgencyInfo)
		return
	}
	p := h.actionTargetPanel()
	listed := h.model.FileDialog.DeleteEntries
	if len(listed) == 0 {
		h.host.SetErrorMessage("Delete source", ops.SourceError("no entries to delete"))
		h.CloseFileDialog()
		return
	}
	opsEntries := make([]localfs.Entry, len(listed))
	sources := make([]string, len(listed))
	for i, e := range listed {
		opsEntries[i] = localfs.Entry{Name: e.Name, Path: e.Path, Type: e.Type}
		sources[i] = e.Path
	}
	source := ops.Source{Kind: ops.SourceCursor, Entries: opsEntries}
	cfg := h.host.Config()
	_, err := ops.PlanDelete(source, cfg.Operations.ConfirmDelete)
	if err != nil {
		h.host.SetErrorMessage("Delete", err)
		h.CloseFileDialog()
		return
	}
	p.ClearSelection()
	h.CloseFileDialog()
	h.jobs.EnqueueDeleteJob(sources, false, true)
	if h.model.ViewMode == ui.ViewCompare {
		h.host.ForgetComparePaths(sources)
	}
	n := len(sources)
	delNoun := "items"
	if n == 1 {
		delNoun = "item"
	}
	h.host.SetTransientMessage(fmt.Sprintf("Delete queued (%d %s)", n, delNoun), ui.MessageUrgencyInfo)
}

// attrOpTestHook, when set, runs immediately before ExecuteChmod/ExecuteChown so tests
// can block the batch or remove a path after planning.
var attrOpTestHook func()

type attrOpApply struct {
	title      string
	successMsg string
	// exec reruns the operation; applyAttrOp queues it as an elevated job when the first run
	// failed with a permission error. Nil on the job's own result.
	exec func(ctx context.Context) error
}

// startAttrOp runs exec off the UI goroutine. A permission failure is rerun as a job whose
// permission blocker offers the retry as root (applyAttrOp).
func (h *Handler) startAttrOp(title, successMsg string, exec func(ctx context.Context) error) {
	gen := h.nextRemoteFileOpGen()
	h.CloseFileDialog()
	screen := h.screen
	ctx := h.fsCtx()
	hook := attrOpTestHook
	go func() {
		if hook != nil {
			hook()
		}
		err := exec(ctx)
		if screen == nil {
			return
		}
		_ = tcellshim.Wake(screen, RemoteFileOpPayload{
			Gen: gen, Kind: RemoteFileOpAttr, Err: err,
			attr: attrOpApply{title: title, successMsg: successMsg, exec: exec},
		})
	}()
}

func (h *Handler) applyAttrOp(p RemoteFileOpPayload) {
	h.RefreshBothPanels()
	if p.attr.exec != nil && h.canElevate(p.Err) {
		done := p.attr
		done.exec = nil
		h.startElevatedJob(done.title, p.attr.exec, func(err error) RemoteFileOpPayload {
			return RemoteFileOpPayload{Gen: p.Gen, Kind: RemoteFileOpAttr, Err: err, attr: done}
		})
		return
	}
	if ops.IsSkipOrCancel(p.Err) {
		return
	}
	if p.Err != nil {
		h.host.SetErrorMessage(p.attr.title+" failed", p.Err)
		return
	}
	h.host.SetTransientMessage(p.attr.successMsg, ui.MessageUrgencyInfo)
}

// attrResult is the payload builder of an elevated job whose result applyAttrOp reports.
func (h *Handler) attrResult(title, successMsg string) func(err error) RemoteFileOpPayload {
	gen := h.nextRemoteFileOpGen()
	return func(err error) RemoteFileOpPayload {
		return RemoteFileOpPayload{Gen: gen, Kind: RemoteFileOpAttr, Err: err, attr: attrOpApply{title: title, successMsg: successMsg}}
	}
}

func (h *Handler) executeChmod() {
	p := h.host.FocusedPanel()
	if len(h.model.FileDialog.Fields) == 0 {
		h.CloseFileDialog()
		return
	}
	field := &h.model.FileDialog.Fields[0]
	source, err := ops.ResolveSource(p)
	if err != nil {
		h.host.SetErrorMessage("Chmod source", err)
		h.CloseFileDialog()
		return
	}
	plan, err := ops.PlanChmod(source, field.Value)
	if err != nil {
		h.host.SetErrorMessage("Chmod", err)
		h.CloseFileDialog()
		return
	}
	h.startAttrOp("Chmod", fmt.Sprintf("Changed mode to %s on %d item(s)", plan.ModeStr, len(plan.Entries)), func(ctx context.Context) error {
		return ops.ExecuteChmod(ctx, plan)
	})
}

func (h *Handler) executeChown() {
	p := h.host.FocusedPanel()
	if len(h.model.FileDialog.Fields) < 2 {
		h.CloseFileDialog()
		return
	}
	user := h.model.FileDialog.Fields[0].Value
	group := h.model.FileDialog.Fields[1].Value
	source, err := ops.ResolveSource(p)
	if err != nil {
		h.host.SetErrorMessage("Chown source", err)
		h.CloseFileDialog()
		return
	}
	plan, err := ops.PlanChown(source, user, group)
	if err != nil {
		h.host.SetErrorMessage("Chown", err)
		h.CloseFileDialog()
		return
	}
	h.startAttrOp("Chown", fmt.Sprintf("Changed owner on %d item(s)", len(plan.Entries)), func(ctx context.Context) error {
		return ops.ExecuteChown(ctx, plan)
	})
}

func (h *Handler) executeSymlink() {
	p := h.host.FocusedPanel()
	if len(h.model.FileDialog.Fields) < 2 {
		h.CloseFileDialog()
		return
	}
	target := h.model.FileDialog.Fields[0].Value
	linkPath := h.model.FileDialog.Fields[1].Value
	plan, err := ops.PlanSymlink(target, linkPath, p.PathString(), h.host.DestinationPanel().PathString())
	if err != nil {
		h.host.SetErrorMessage("Symlink", err)
		h.CloseFileDialog()
		return
	}
	if err := ops.ExecuteSymlink(h.fsCtx(), plan); err != nil {
		if h.canElevate(err) {
			h.startElevatedJob("Create symlink", func(ctx context.Context) error {
				return ops.ExecuteSymlink(ctx, plan)
			}, h.attrResult("Symlink", fmt.Sprintf("Created symlink: %s -> %s", filepath.Base(plan.LinkPath), plan.TargetSrc)))
			h.CloseFileDialog()
			return
		}
		h.host.SetErrorMessage("Symlink failed", err)
		h.CloseFileDialog()
		return
	}
	h.CloseFileDialog()
	h.RefreshBothPanels()
	h.host.SetTransientMessage(fmt.Sprintf("Created symlink: %s -> %s", filepath.Base(plan.LinkPath), plan.TargetSrc), ui.MessageUrgencyInfo)
}

func (h *Handler) executeHardlink() {
	p := h.host.FocusedPanel()
	if len(h.model.FileDialog.Fields) < 2 {
		h.CloseFileDialog()
		return
	}
	source := h.model.FileDialog.Fields[0].Value
	newPath := h.model.FileDialog.Fields[1].Value
	plan, err := ops.PlanHardlink(source, newPath, p.PathString(), h.host.DestinationPanel().PathString())
	if err != nil {
		h.host.SetErrorMessage("Hardlink", err)
		h.CloseFileDialog()
		return
	}
	if err := ops.ExecuteHardlink(h.fsCtx(), plan); err != nil {
		if h.canElevate(err) {
			h.startElevatedJob("Create hardlink", func(ctx context.Context) error {
				return ops.ExecuteHardlink(ctx, plan)
			}, h.attrResult("Hardlink", fmt.Sprintf("Created hardlink: %s", filepath.Base(plan.NewPath))))
			h.CloseFileDialog()
			return
		}
		h.host.SetErrorMessage("Hardlink failed", err)
		h.CloseFileDialog()
		return
	}
	h.CloseFileDialog()
	h.RefreshBothPanels()
	h.host.SetTransientMessage(fmt.Sprintf("Created hardlink: %s", filepath.Base(plan.NewPath)), ui.MessageUrgencyInfo)
}

// Notes for the rename and delete dialogs on an index-only panel (fsbackend.IndexOnly), whose
// wording otherwise assumes the disk changes.
const (
	renameIndexNote = "Renames in the fileindex only; files on disk are not touched."
	deleteIndexNote = "Removes from the fileindex only; files on disk are not touched."
)

// deleteGhostNote is the delete dialog note when some rows exist only in the index (ghost rows).
const deleteGhostNote = "Rows only in the fileindex are removed from the index; everything else is deleted from disk."

// deleteNote is the delete dialog note: the index-only one on a fileindex:// panel, the ghost one
// when a local panel's selection includes ghost rows. The dedup view builds its own delete dialog
// (App.openDedupDeleteDialog) and never reaches this.
func (h *Handler) deleteNote(p *panel.State, paths []string) string {
	if len(p.GhostSources(paths...)) > 0 {
		return deleteGhostNote
	}
	return h.indexOnlyNote(p, deleteIndexNote)
}

// indexOnlyNote returns note when p's backend is index-only, else "".
func (h *Handler) indexOnlyNote(p *panel.State, note string) string {
	if fsbackend.Default().IsIndexOnly(p.Path) {
		return note
	}
	return ""
}
