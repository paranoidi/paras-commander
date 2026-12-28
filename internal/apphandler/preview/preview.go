package preview

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/gitignore"
	"github.com/paranoidi/paras-commander/internal/gitstatus"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	previewrun "github.com/paranoidi/paras-commander/internal/preview"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/previewpanel"
)

func (h *Handler) patchPreviewState(target previewTarget, fn func(*ui.FilePreviewState)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch target {
	case previewTargetFullscreen:
		fn(&h.model.FullscreenFilePreview)
	case previewTargetCarousel:
		fn(&h.model.CarouselFilePreview)
	default:
		fn(&h.model.FilePreview)
	}
}

func (h *Handler) previewRunGenFor(target previewTarget) *atomic.Uint64 {
	switch target {
	case previewTargetCarousel:
		return &h.carouselFilePreviewRunGen
	case previewTargetFullscreen:
		return &h.fullscreenFilePreviewRunGen
	default:
		return &h.filePreviewRunGen
	}
}

// beginPreviewRun advances target's run generation, cancels any previous run for
// that target, and returns a child context the new run must honor. Gen is bumped
// before cancel so a stale cancel cannot write into the newer state.
func (h *Handler) beginPreviewRun(target previewTarget) (context.Context, uint64) {
	gen := h.previewRunGenFor(target).Add(1)
	h.previewRunMu.Lock()
	if c := h.previewRunCancel[target]; c != nil {
		c()
	}
	ctx, cancel := context.WithCancel(h.ctx)
	h.previewRunCancel[target] = cancel
	h.previewRunMu.Unlock()
	return ctx, gen
}

// cancelPreviewRun invalidates in-flight work for target without starting a
// replacement (close, empty-file message). Gen is bumped before cancel.
func (h *Handler) cancelPreviewRun(target previewTarget) {
	h.previewRunGenFor(target).Add(1)
	h.previewRunMu.Lock()
	if c := h.previewRunCancel[target]; c != nil {
		c()
		h.previewRunCancel[target] = nil
	}
	h.previewRunMu.Unlock()
}

// patchFilePreviewPending resets target's preview state to the "opening path" placeholder: title
// and phase paint synchronously so quick view and the carousel child preview never sit blank while
// the (possibly slow — ffprobe/ffmpeg for video, a preview.commands rule, etc.) body loads,
// regardless of whether that body arrives moments later or only after a nav debounce elapses.
// Shared by both targets so the open-transition placeholder is identical for each.
func (h *Handler) patchFilePreviewPending(target previewTarget, path string, isDir bool) {
	h.captureFilePreviewHold(target)
	h.patchPreviewState(target, func(st *ui.FilePreviewState) {
		st.Open = true
		st.Phase = ui.FilePreviewPhasePending
		st.Path = path
		st.TitleBase = filepath.Base(path)
		st.IsDir = isDir
		st.CombinedText = ""
		st.SetHighlightedCells(nil)
		st.Source = ui.PreviewSourceExternalANSI
		st.Scroll = 0
		st.ExitCode = 0
		st.ErrorMsg = ""
		st.IsDiff = false
		st.DiffHunkLines = nil
		st.GitStatusText = ""
		st.GitStatusThemeKey = ""
	})
	h.postRenderWake()
}

// CloseFilePreview closes the inactive-column (quick view) preview.
func (h *Handler) CloseFilePreview() {
	h.cancelPreviewRun(previewTargetInactive)
	h.mu.Lock()
	h.model.FilePreview = ui.FilePreviewState{}
	h.mu.Unlock()
	h.clearFilePreviewHold(previewTargetInactive)
	if h.model.ActiveSubFocus == ui.SubFocusInactivePreview {
		h.model.ActiveSubFocus = ui.SubFocusFileList
	}
}

// FilePreviewOpen reports whether the inactive-column preview is open.
func (h *Handler) FilePreviewOpen() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.model.FilePreview.Open
}

// inactivePanelPreviewLayoutMetrics returns inner text width and preview body row count for the
// inactive column. filePreviewOpenForLayout should match whether preview is treated as open for
// panel zoom (true = even split when zoom would otherwise apply). ok is false when layout.TooSmall.
func (h *Handler) inactivePanelPreviewLayoutMetrics(filePreviewOpenForLayout bool) (textW, contentH int, ok bool) {
	w, ht := h.screen.Size()
	lay := h.host.LayoutForTerminalSizePreview(w, ht, filePreviewOpenForLayout)
	if lay.TooSmall {
		return 1, 0, false
	}
	inactiveID := h.host.OtherBrowserPanelID()
	col := lay.Primary
	p := &h.model.Primary
	if inactiveID == ui.SecondaryPanel {
		col = lay.Secondary
		p = &h.model.Secondary
	}
	stripN := ui.SelectedStripLayoutItemCount(p, inactiveID, h.model.ActivePanel)
	fileCol, _ := ui.SplitPanelForSelected(col, ui.SelectedStripSplitParams{
		StripItemCount:     stripN,
		MaxRows:            h.model.SelectedPanelMaxRows,
		ActivePercent:      h.model.SelectedPanelActivePercent,
		StripFocused:       false, // inactive column never focuses the strip
		Orientation:        h.model.SplitOrientation,
		MinFileContentRows: ui.MinFileListContentRows,
	})
	tw := fileCol.Width - 4
	if tw < 1 {
		tw = 1
	}
	return tw, ui.JobsPanelContentRows(fileCol), true
}

func (h *Handler) filePreviewScrollMetrics() (textW, contentH, lineCount int) {
	tw, ch, layOK := h.inactivePanelPreviewLayoutMetrics(h.FilePreviewOpen())
	if !layOK {
		return tw, ch, 0
	}
	textW, contentH = tw, ch
	h.mu.RLock()
	ph := h.model.FilePreview.Phase
	em := h.model.FilePreview.ErrorMsg
	h.mu.RUnlock()
	switch ph {
	case ui.FilePreviewPhasePending, ui.FilePreviewPhaseRunning:
		lineCount = 1
	case ui.FilePreviewPhaseDone:
		if strings.TrimSpace(em) != "" {
			lineCount = 1
			break
		}
		lineCount = h.filePreviewLineCount(textW)
		if lineCount < 1 {
			lineCount = 1
		}
	default:
		lineCount = 1
	}
	return textW, contentH, lineCount
}

func (h *Handler) clampFilePreviewScroll() {
	_, ch, lc := h.filePreviewScrollMetrics()
	maxStart := max(0, lc-ch)
	h.patchFilePreview(func(st *ui.FilePreviewState) {
		if st.Scroll < 0 {
			st.Scroll = 0
		}
		if st.Scroll > maxStart {
			st.Scroll = maxStart
		}
	})
}

func (h *Handler) previewScrollBy(delta int) {
	_, ch, lc := h.filePreviewScrollMetrics()
	maxStart := max(0, lc-ch)
	h.patchFilePreview(func(st *ui.FilePreviewState) {
		st.Scroll += delta
		if st.Scroll < 0 {
			st.Scroll = 0
		}
		if st.Scroll > maxStart {
			st.Scroll = maxStart
		}
	})
}

func (h *Handler) previewScrollTo(scroll int) {
	_, ch, lc := h.filePreviewScrollMetrics()
	maxStart := max(0, lc-ch)
	h.patchFilePreview(func(st *ui.FilePreviewState) {
		st.Scroll = scroll
		if st.Scroll < 0 {
			st.Scroll = 0
		}
		if st.Scroll > maxStart {
			st.Scroll = maxStart
		}
	})
}

// CycleSubFocusForTabWithPreview advances Tab focus among file list, selected strip (if any),
// and preview pane. Tab from preview returns to the active panel's file list (see TryDispatchFilePreviewFocus).
func (h *Handler) CycleSubFocusForTabWithPreview() {
	switch h.model.ActiveSubFocus {
	case ui.SubFocusFileList:
		if h.host.FocusedPanel().SelectedStripCount() > 0 {
			h.model.ActiveSubFocus = ui.SubFocusSelectedStrip
			h.host.FocusedPanel().EnsureSelectedStripCursorVisible(h.host.SelectedStripViewportRows(h.model.ActivePanel))
			return
		}
		h.model.ActiveSubFocus = ui.SubFocusInactivePreview
	case ui.SubFocusSelectedStrip:
		h.model.ActiveSubFocus = ui.SubFocusInactivePreview
	case ui.SubFocusInactivePreview:
		// Defensive: Tab from preview is handled in TryDispatchFilePreviewFocus before dispatch reaches here.
		h.model.ActiveSubFocus = ui.SubFocusFileList
	}
}

// TryDispatchFilePreviewFocus handles keys while keyboard focus is on the inactive preview pane.
func (h *Handler) TryDispatchFilePreviewFocus(actionID string) bool {
	if h.model.ViewMode != ui.ViewBrowser || h.model.ActiveSubFocus != ui.SubFocusInactivePreview {
		return false
	}
	if !h.FilePreviewOpen() {
		h.model.ActiveSubFocus = ui.SubFocusFileList
		return false
	}
	_, ch, _ := h.filePreviewScrollMetrics()
	step := ch
	if step < 1 {
		step = 1
	}
	switch actionID {
	case keymap.ActionNavUp:
		h.previewScrollBy(-1)
		return true
	case keymap.ActionNavDown:
		h.previewScrollBy(1)
		return true
	case keymap.ActionNavPageUp:
		h.previewScrollBy(-step)
		return true
	case keymap.ActionNavPageDown:
		h.previewScrollBy(step)
		return true
	case keymap.ActionNavTop:
		h.previewScrollTo(0)
		return true
	case keymap.ActionNavBottom:
		_, ch2, lc := h.filePreviewScrollMetrics()
		h.previewScrollTo(max(0, lc-ch2))
		return true
	case keymap.ActionPanelSwitch:
		if h.model.QuickViewEnabled {
			h.host.SwitchPanel()
		} else {
			h.model.ActiveSubFocus = ui.SubFocusFileList
		}
		return true
	case keymap.ActionNavOpen, keymap.ActionNavOpenCurrent:
		return true
	case keymap.ActionPanelFocusSelected:
		if !h.host.FocusSelectedStrip() {
			h.model.ActiveSubFocus = ui.SubFocusFileList
		}
		return true
	default:
		return false
	}
}

// quickViewFilePreviewScrollable reports whether quick view is painting scrollable file preview text.
func (h *Handler) quickViewFilePreviewScrollable() bool {
	if !h.model.QuickViewDisplayActive() || h.model.QuickViewDirOverlayActive {
		return false
	}
	return h.filePreviewBodyScrollable()
}

// filePreviewBodyScrollable reports whether the inactive-column preview holds finished content.
func (h *Handler) filePreviewBodyScrollable() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	st := h.model.FilePreview
	if !st.Open || st.Phase != ui.FilePreviewPhaseDone {
		return false
	}
	if strings.TrimSpace(st.ErrorMsg) != "" {
		return false
	}
	if st.Source == ui.PreviewSourceInternalHighlighted {
		return len(st.HighlightedCells) > 0
	}
	return strings.TrimSpace(st.CombinedText) != ""
}

// ScrollInactiveColumnPreview moves what the inactive column previews by delta rows: the quick-view
// directory overlay's cursor or the file preview's scroll offset. The driver's highlight stays put.
// It reports false when the column holds nothing to scroll (a pending or failed preview).
func (h *Handler) ScrollInactiveColumnPreview(delta int) bool {
	if h.model.QuickViewDisplayActive() && h.model.QuickViewDirOverlayActive {
		viewportRows := h.host.PanelViewportRows(h.model.QuickViewDirOverlayPanelID)
		h.model.QuickViewDirOverlay.Move(delta, max(1, viewportRows))
		return true
	}
	if !h.filePreviewBodyScrollable() {
		return false
	}
	h.previewScrollBy(delta)
	return true
}

// TryDispatchQuickViewPreviewScroll handles Ctrl+J/Ctrl+K preview page keys.
// Scrolls carousel child file preview, carousel child directory-listing preview, inactive
// quick-view file preview, or the quick-view directory overlay when available; otherwise pages
// the active file list while quick view is latched.
func (h *Handler) TryDispatchQuickViewPreviewScroll(actionID string) bool {
	var pageDir int
	switch actionID {
	case keymap.ActionFileQuickViewPreviewPageUp:
		pageDir = -1
	case keymap.ActionFileQuickViewPreviewPageDown:
		pageDir = 1
	default:
		return false
	}
	if h.model.ViewMode != ui.ViewBrowser {
		return false
	}
	if h.carouselFilePreviewScrollable() {
		_, ch, _ := h.carouselFilePreviewScrollMetrics()
		step := ch
		if step < 1 {
			step = 1
		}
		h.carouselPreviewScrollBy(pageDir * step)
		return true
	}
	if h.carouselChildListingScrollable() {
		h.pageCarouselChildListing(pageDir)
		return true
	}
	if !h.model.QuickViewEnabled {
		return false
	}
	if h.quickViewFilePreviewScrollable() {
		_, ch, _ := h.filePreviewScrollMetrics()
		step := ch
		if step < 1 {
			step = 1
		}
		h.previewScrollBy(pageDir * step)
		return true
	}
	if h.model.QuickViewDirOverlayActive {
		panelID := h.model.QuickViewDirOverlayPanelID
		viewportRows := h.host.PanelViewportRows(panelID)
		if viewportRows < 1 {
			viewportRows = 1
		}
		h.model.QuickViewDirOverlay.Page(pageDir, viewportRows)
		return true
	}
	viewportRows := h.host.FocusedViewportRows()
	h.EnsureCarouselChildCacheBeforeListNav()
	h.BeginCarouselPreviewNavCoalesce()
	h.host.FocusedPanel().Page(pageDir, viewportRows)
	h.host.ArmPanelSyncFollowNavCoalesceAfterListNav()
	h.ArmQuickViewNavCoalesceAfterListNav()
	h.ArmCarouselPreviewNavCoalesceAfterListNav()
	h.host.ArmCursorNameHintNavCoalesceAfterListNav()
	return true
}

// TryDispatchFileView handles file-preview/quick-view/diff-hunk-navigation actions.
func (h *Handler) TryDispatchFileView(actionID string) bool {
	switch actionID {
	case keymap.ActionFileView:
		h.OpenFilePreviewFullscreen()
	case keymap.ActionPreviewThemePicker:
		h.toggleFilePreviewThemePicker()
	case keymap.ActionPreviewToggleRaw:
		h.toggleFilePreviewRaw()
	case keymap.ActionPreviewDiffNextHunk:
		h.hunkNavigate(previewTargetInactive, 1)
	case keymap.ActionPreviewDiffPrevHunk:
		h.hunkNavigate(previewTargetInactive, -1)
	case keymap.ActionFileQuickView:
		h.HandleQuickViewToggle()
	case keymap.ActionFileEdit:
		if h.model.ViewMode == ui.ViewFilePreview && h.model.FullscreenFilePreview.Open {
			h.host.EditFullscreenPreviewFile()
		} else {
			h.host.EditActiveFile()
		}
	default:
		return false
	}
	return true
}

func (h *Handler) patchFilePreview(fn func(*ui.FilePreviewState)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	fn(&h.model.FilePreview)
}

// HandleQuickViewToggle toggles inactive-column quick view (Shift+F3 / Left or Right menu).
func (h *Handler) HandleQuickViewToggle() {
	if h.model.ViewMode != ui.ViewBrowser {
		return
	}
	if h.model.Menu.Open || h.model.ModalDialogOpen() {
		return
	}
	if h.host.InQuickFilterUI() {
		return
	}
	active := h.model.ActivePanel
	if h.model.QuickViewEnabled && h.model.QuickViewPanel == active {
		h.model.QuickViewEnabled = false
		h.model.QuickViewPanel = -1
		h.ResetQuickViewFingerprint()
		h.CloseFilePreview()
		h.ClearQuickViewDirOverlay()
		h.host.SetTransientMessage("Quick view off", ui.MessageUrgencyInfo)
		return
	}
	h.model.QuickViewEnabled = true
	h.model.QuickViewPanel = active
	hadSync := h.model.SyncFollowEnabled
	if hadSync {
		h.model.SyncFollowEnabled = false
		h.host.ClearPanelSyncFollowNavCoalesce()
	}
	hadHidden := h.model.HideInactivePanel
	if hadHidden {
		h.model.HideInactivePanel = false
	}
	switch {
	case hadSync && hadHidden:
		h.host.SetTransientMessage("Quick view on — sync disabled, panel shown", ui.MessageUrgencyWarn)
	case hadSync:
		h.host.SetTransientMessage("Quick view on — sync disabled", ui.MessageUrgencyWarn)
	case hadHidden:
		h.host.SetTransientMessage("Quick view on — panel shown", ui.MessageUrgencyInfo)
	default:
		h.host.SetTransientMessage("Quick view on", ui.MessageUrgencyInfo)
	}
	h.ClearCarouselPreviewNavCoalesce()
	h.CloseCarouselFilePreview()
	h.ApplyQuickViewPreviewImmediately()
}

// HandlePanelDirChanged disables quick view when the non-driver (inactive) panel navigates to
// a new directory, since quick view would otherwise overlay the freshly opened listing with a
// stale preview. Invoked from App.reconcileAfterEvent for both panels every Run-loop iteration.
// Idempotent: no-ops when the flag is off, quick view isn't latched, or the path is unchanged.
func (h *Handler) HandlePanelDirChanged(panelID int) {
	if !h.host.Config().Preview.QuickViewDisableOnInactiveNav {
		return
	}
	cur := pathloc.Clean(h.host.PanelByID(panelID).PathString())
	prev := h.quickViewDirNavPath[panelID]
	h.quickViewDirNavPath[panelID] = cur
	if prev == "" || prev == cur {
		return // no previously observed path (first sight) or unchanged — nothing to react to.
	}
	if !h.model.QuickViewEnabled || h.model.QuickViewPanel == panelID {
		return
	}
	h.model.QuickViewEnabled = false
	h.model.QuickViewPanel = -1
	h.ResetQuickViewFingerprint()
	h.CloseFilePreview()
	h.ClearQuickViewDirOverlay()
	h.host.SetTransientMessage("Quick view off — panel navigated", ui.MessageUrgencyInfo)
}

// PauseQuickViewDisplay hides inactive-column preview while quick view stays latched on the driver panel.
func (h *Handler) PauseQuickViewDisplay() {
	h.ResetQuickViewFingerprint()
	h.CloseFilePreview()
	h.ClearQuickViewDirOverlay()
	if h.model.ActiveSubFocus == ui.SubFocusInactivePreview {
		h.model.ActiveSubFocus = ui.SubFocusFileList
	}
}

// ResumeQuickViewDisplay restores inactive-column preview after returning to the quick-view driver panel.
func (h *Handler) ResumeQuickViewDisplay() {
	h.ClearCarouselPreviewNavCoalesce()
	h.CloseCarouselFilePreview()
	h.ApplyQuickViewPreviewImmediately()
}

// ResetQuickViewFingerprint clears any pending quick-view debounce and forgets the last applied
// fingerprint, so the next reconcile always reapplies the preview from scratch.
func (h *Handler) ResetQuickViewFingerprint() {
	h.clearQuickViewDebounce()
	h.quickViewLastFingerprint = ""
}

// DisableQuickViewDisplay tears down the inactive-column preview and its directory overlay
// (used when quick view is displaced by another exclusive panel feature, e.g. hiding the
// inactive panel or enabling latched panel sync).
func (h *Handler) DisableQuickViewDisplay() {
	h.clearQuickViewDebounce()
	h.CloseFilePreview()
	h.ClearQuickViewDirOverlay()
	h.quickViewLastFingerprint = ""
}

func (h *Handler) patchColumnPreviewMessage(titleBase, msg string) {
	h.patchFilePreview(func(st *ui.FilePreviewState) {
		st.Open = true
		st.Phase = ui.FilePreviewPhaseDone
		st.Path = ""
		st.TitleBase = titleBase
		st.CombinedText = ""
		st.SetHighlightedCells(nil)
		st.Source = ui.PreviewSourceExternalANSI
		st.Scroll = 0
		st.ExitCode = 0
		st.ErrorMsg = msg
		st.ImagePayload = ""
		st.ImagePxW = 0
		st.ImagePxH = 0
		st.ImageProtocol = 0
		st.ImageUnicodePlaceholder = false
		st.ImageInTmux = false
		st.ImageCapabilityUncertain = false
		st.ImageFirst = false
	})
	h.postRenderWake()
	h.clampFilePreviewScroll()
}

// quickViewFingerprint identifies the current quick-view highlight for debouncing.
func (h *Handler) quickViewFingerprint() string {
	path, _, mode := h.quickViewWantFile()
	switch mode {
	case quickViewWantNone:
		return "none"
	case quickViewWantFile:
		return "f:" + path
	case quickViewWantEmpty:
		return "z:" + path
	case quickViewWantDir:
		if path, ok := h.host.SyncFollowTargetPath(h.host.FocusedPanel()); ok {
			return "d:" + path
		}
		return "d:none"
	case quickViewWantStatErr:
		return "e:stat"
	}
	return "none"
}

type quickViewWantMode int

const (
	quickViewWantNone quickViewWantMode = iota
	quickViewWantFile
	quickViewWantEmpty
	quickViewWantDir
	quickViewWantStatErr
)

// stripStat is the stat used when the selected-strip highlight has no listing
// metadata. Tests replace this with a blocking fake to prove quickViewWantFile
// does not call it on the UI goroutine.
var stripStat = os.Stat

// quickViewWantFile returns the disk path of the file to preview when mode == quickViewWantFile
// or quickViewWantEmpty. Empty (0-byte) files are skipped by inactive-column quick view but
// remain valid targets for explicit F3 / file.view.
func (h *Handler) quickViewWantFile() (path string, workDir string, mode quickViewWantMode) {
	path, mode = h.quickViewWantEntry()
	if path != "" {
		path = pathloc.DiskPath(path)
	}
	return path, previewWorkDir(h.host.FocusedPanel()), mode
}

// previewWorkDir is the directory a panel's previews run in: the panel's own on disk, or the cursor
// row's in the list of a flat tag view, which has none.
func previewWorkDir(p *panel.State) string {
	if p.Path.IsTagList() {
		return pathloc.DiskPath(p.CursorDir().String())
	}
	return pathloc.DiskPath(p.PathString())
}

// quickViewWantEntry is quickViewWantFile with the path as the panel lists it, which on an index
// panel names the record rather than the file.
func (h *Handler) quickViewWantEntry() (path string, mode quickViewWantMode) {
	p := h.host.FocusedPanel()
	if h.model.ViewMode == ui.ViewBrowser && h.model.ActiveSubFocus == ui.SubFocusSelectedStrip && p.SelectedStripCount() > 0 {
		selPath, ok := p.SelectedPathAtStripIndex(p.Strip.Cursor)
		if !ok {
			return "", quickViewWantNone
		}
		selPath = pathloc.Clean(selPath)
		if selPath == "" || selPath == "." {
			return "", quickViewWantNone
		}
		if p.SelectedDirPaths[selPath] {
			return "", quickViewWantDir
		}
		for _, e := range p.Entries {
			if e.Path != selPath {
				continue
			}
			if e.Type == localfs.EntryDirectory {
				return "", quickViewWantDir
			}
			if e.Size == 0 {
				return selPath, quickViewWantEmpty
			}
			return selPath, quickViewWantFile
		}
		// Off-listing strip row: do not Stat on the UI goroutine. Missing or
		// unreadable paths are reported by the async preview gate.
		return selPath, quickViewWantFile
	}
	entry, ok := p.CurrentEntry()
	if !ok {
		return "", quickViewWantNone
	}
	if entry.Type == localfs.EntryDirectory {
		return "", quickViewWantDir
	}
	path = pathloc.Clean(entry.Path)
	if path == "" || path == "." {
		return "", quickViewWantNone
	}
	if entry.Size == 0 {
		return path, quickViewWantEmpty
	}
	return path, quickViewWantFile
}

// ClearQuickViewDirOverlay clears the inactive-column directory overlay state.
func (h *Handler) ClearQuickViewDirOverlay() {
	if h.model.QuickViewDirOverlayID != 0 {
		h.host.ClosePanel(h.model.QuickViewDirOverlayID)
		h.model.QuickViewDirOverlayID = 0
	}
	h.model.QuickViewDirOverlay = panel.State{}
	h.model.QuickViewDirOverlayActive = false
	h.model.QuickViewDirOverlayPanelID = -1
}

// populateQuickViewDirOverlay fills the inactive-column directory overlay. When driver or
// follower already lists the target directory, the live cursor is mirrored synchronously.
// Otherwise the listing is always loaded asynchronously through panel.State.Load (same
// non-blocking, timeout-guarded path a real panel uses when navigating), with the cursor to
// restore computed up front via panel.PreviewCursorRecall so the async load lands on the right
// entry instead of jumping after the fact. Nothing here touches the filesystem on the UI goroutine.
func (h *Handler) populateQuickViewDirOverlay(ov *panel.State, driver, follower *panel.State, dir string, panelID int) error {
	canonical := pathloc.Canonical(dir)
	if canonical == "" {
		return errors.New("empty directory path")
	}
	h.initQuickViewDirOverlayFromFollower(ov, driver, follower, panelID)
	if follower != nil && follower.ListingAtPath(canonical) {
		ov.CloneListingFrom(follower)
		return nil
	}
	if driver != nil && driver.ListingAtPath(canonical) {
		ov.CloneListingFrom(driver)
		return nil
	}
	vr := h.host.PanelViewportRows(panelID)
	name, idx := panel.PreviewCursorRecall(canonical, driver, follower)
	return ov.LoadWithViewport(canonical, name, vr, idx)
}

// initQuickViewDirOverlayFromFollower prepares QuickViewDirOverlay for a directory preview load.
// The real inactive panel path, cursor, and selection are not modified. Async listing/git-status
// requests the overlay dispatches are scheduled and applied through the same per-panel-ID
// machinery as the two real panels, via a registry ID opened with the overlay and kept until it
// is cleared (Model.QuickViewDirOverlayID) — followerID
// (the real inactive panel this overlay stands in for) is only used for viewport-row sizing,
// which must keep following the real follower panel's layout slot, not the overlay's.
func (h *Handler) initQuickViewDirOverlayFromFollower(ov *panel.State, driver, follower *panel.State, followerID int) {
	prev := *ov
	*ov = panel.NewSideListing(driver, follower)
	if h.model.QuickViewDirOverlayID == 0 {
		h.model.QuickViewDirOverlayID = h.host.OpenPanel(ov)
	}
	ov.ScheduleAsyncLoad = h.host.AsyncLoadScheduler(h.model.QuickViewDirOverlayID)
	ov.ScheduleGitStatus = h.host.GitStatusScheduler(h.model.QuickViewDirOverlayID)
	ov.FileListViewportRows = func() int { return h.host.PanelViewportRows(followerID) }
	// Stale-while-revalidate: keep the previous overlay's rows painted until the new directory's
	// async listing lands (or the slow indicator fires and clears them), instead of flashing an
	// empty column on every directory-to-directory highlight move.
	if len(prev.Entries) > 0 {
		ov.CloneListingFrom(&prev)
	}
}

// quickViewFollowDirectory loads the highlighted directory into the inactive-column overlay
// (same target-path rules and Load semantics as latched panel sync; real panel unchanged).
func (h *Handler) quickViewFollowDirectory() {
	driver := h.host.FocusedPanel()
	targetPath, ok := h.host.SyncFollowTargetPath(driver)
	if !ok {
		h.ClearQuickViewDirOverlay()
		h.patchColumnPreviewMessage("", "Quick view: select a folder")
		return
	}
	h.CloseFilePreview()
	followerID := h.host.OtherBrowserPanelID()
	follower := h.host.PanelByID(followerID)
	targetPath = pathloc.Canonical(targetPath)
	if targetPath == "" {
		return
	}
	ov := &h.model.QuickViewDirOverlay
	h.model.QuickViewDirOverlayPanelID = followerID
	if err := h.populateQuickViewDirOverlay(ov, driver, follower, targetPath, followerID); err != nil {
		// populateQuickViewDirOverlay resets *ov before its fetch, so a failure here (e.g. the
		// target directory vanished between selection and populate) must not leave ov active with
		// a blanked-out Path — clear it the same way the "no target" branch above does.
		h.ClearQuickViewDirOverlay()
		h.patchColumnPreviewMessage("", "Quick view: cannot read selection")
		return
	}
	h.model.QuickViewDirOverlayActive = true
	if ov.ListingPending {
		h.armQuickViewSlowIndicator(targetPath)
	} else {
		h.clearQuickViewSlowIndicator()
	}
}

// armQuickViewSlowIndicator (re)starts the slow-preview timer for path, the driver row whose
// quick-view preview was just dispatched. Any previous target's pending timer is superseded.
func (h *Handler) armQuickViewSlowIndicator(path string) {
	h.model.QuickViewSlowPath = ""
	h.quickViewSlow.Arm(panel.LoadingIndicatorDelay, func() {
		_ = tcellshim.Wake(h.screen, QuickViewSlowPayload{Path: path})
	})
}

// clearQuickViewSlowIndicator cancels a pending slow-preview timer and drops the indicator, for
// quick-view outcomes that complete synchronously (cloned listing, message, empty file).
func (h *Handler) clearQuickViewSlowIndicator() {
	h.quickViewSlow.Invalidate()
	h.model.QuickViewSlowPath = ""
}

// ApplyQuickViewSlow marks the driver row for p.path with the working indicator when its
// quick-view preview is still loading. For a directory overlay the held stale listing is cleared
// at the same time, so a genuinely slow directory shows an empty column plus the indicator rather
// than the previous directory's rows. Returns true when a repaint is needed.
func (h *Handler) ApplyQuickViewSlow(p QuickViewSlowPayload) bool {
	if !h.model.QuickViewDisplayActive() {
		return false
	}
	if h.model.QuickViewDirOverlayActive {
		ov := &h.model.QuickViewDirOverlay
		if !ov.ListingPending || ov.ListingPendingPath != p.Path {
			return false
		}
		ov.ClearEntries()
		h.model.QuickViewSlowPath = p.Path
		return true
	}
	h.mu.RLock()
	st := h.model.FilePreview
	h.mu.RUnlock()
	if !st.Open || st.Path != p.Path || st.Phase == ui.FilePreviewPhaseDone {
		return false
	}
	h.model.QuickViewSlowPath = p.Path
	return true
}

// activeDirRuleTarget reports the active panel's synced directory when a [[preview.commands]]
// rule could match it, so callers can route it through a rule preview instead of the built-in
// directory-listing overlay.
func (h *Handler) activeDirRuleTarget() (string, bool) {
	dirPath, ok := h.host.SyncFollowTargetPath(h.host.FocusedPanel())
	dirPath = pathloc.DiskPath(dirPath)
	if !ok || !previewrun.MatchAnyCommandRule(h.host.Config().Preview, dirPath, localfs.EntryDirectory, pathloc.Dir(dirPath)) {
		return "", false
	}
	return dirPath, true
}

// dispatchQuickViewDirPreview shows a directory via a matching [[preview.commands]] rule instead
// of the built-in directory-listing overlay (see quickViewFollowDirectory). Only called after
// previewrun.MatchAnyCommandRule confirms a rule could match; runDirPreviewRules falls back to
// the overlay via DirRuleDeclinedPayload if every matching rule declines.
func (h *Handler) dispatchQuickViewDirPreview(dirPath string) {
	h.ClearQuickViewDirOverlay()
	tw, contentH, layOK := h.inactivePanelPreviewLayoutMetrics(true)
	if !layOK {
		tw = 1
	}
	h.patchFilePreviewPending(previewTargetInactive, dirPath, true)
	ctx, gen := h.beginPreviewRun(previewTargetInactive)
	// WorkDir is dirPath itself, so a rule command like "eza --tree ." works without needing %f.
	req := h.previewRequest(dirPath, tw, contentH, dirPath, h.model.PanelsChromeBlocked(), nil, previewTargetInactive, true)
	h.armQuickViewSlowIndicator(dirPath)
	go h.runDirPreviewRules(ctx, req, previewTargetInactive, gen)
}

// runDirPreviewRules runs previewrun.RunRules for a directory preview off the UI goroutine. A
// match applies normally via applyPreviewResult; when every matching rule declines, it posts
// DirRuleDeclinedPayload so the main goroutine falls back to the built-in directory listing.
func (h *Handler) runDirPreviewRules(ctx context.Context, req previewrun.Request, target previewTarget, gen uint64) {
	genPtr := h.previewRunGenFor(target)
	if gen != genPtr.Load() {
		return
	}
	if res, matched := previewrun.RunRules(ctx, req); matched {
		h.applyPreviewResult(req, target, gen, res)
		return
	}
	if gen != genPtr.Load() {
		return
	}
	_ = tcellshim.Wake(h.screen, DirRuleDeclinedPayload{gen: gen, target: target, path: req.Path})
}

// ApplyDirRuleDeclined falls back to the built-in directory listing after every
// [[preview.commands]] rule matching the previewed directory declined: the quick-view overlay,
// or the carousel child listing. Returns true when a repaint is needed.
func (h *Handler) ApplyDirRuleDeclined(p DirRuleDeclinedPayload) bool {
	if p.gen != h.previewRunGenFor(p.target).Load() {
		return false
	}
	if p.target == previewTargetCarousel {
		h.carouselDirRuleDeclined = p.path
		h.CloseCarouselFilePreview()
		return true
	}
	h.CloseFilePreview()
	h.quickViewFollowDirectory()
	return true
}

// ApplyQuickViewPreviewImmediately applies the current quick-view target without debouncing.
func (h *Handler) ApplyQuickViewPreviewImmediately() {
	if !h.model.QuickViewDisplayActive() || h.model.ViewMode != ui.ViewBrowser {
		return
	}
	if h.model.Menu.Open || h.model.ModalDialogOpen() || h.host.InQuickFilterUI() {
		return
	}
	h.applyQuickViewPreviewNow()
	h.quickViewLastFingerprint = h.quickViewFingerprint()
}

func (h *Handler) applyQuickViewPreviewNow() {
	if !h.model.QuickViewDisplayActive() || h.model.ViewMode != ui.ViewBrowser {
		return
	}
	if h.model.Menu.Open || h.model.ModalDialogOpen() {
		return
	}
	path, workDir, mode := h.quickViewWantFile()
	switch mode {
	case quickViewWantNone:
		h.ClearQuickViewDirOverlay()
		h.clearQuickViewSlowIndicator()
		h.patchColumnPreviewMessage("", "Quick view: no file")
	case quickViewWantEmpty:
		// Invalidate any in-flight quick-view subprocess so a late completion cannot
		// overwrite the empty-file message.
		h.cancelPreviewRun(previewTargetInactive)
		h.ClearQuickViewDirOverlay()
		h.clearQuickViewSlowIndicator()
		h.patchColumnPreviewMessage("", "Quick view: empty file")
	case quickViewWantDir:
		if dirPath, ok := h.activeDirRuleTarget(); ok {
			h.dispatchQuickViewDirPreview(dirPath)
		} else {
			h.quickViewFollowDirectory()
		}
	case quickViewWantStatErr:
		h.ClearQuickViewDirOverlay()
		h.clearQuickViewSlowIndicator()
		h.patchColumnPreviewMessage("", "Quick view: cannot read selection")
	case quickViewWantFile:
		h.ClearQuickViewDirOverlay()
		tw, contentH, layOK := h.inactivePanelPreviewLayoutMetrics(true)
		if !layOK {
			tw = 1
		}
		// Keep ImagePayload* so the previous image stays on screen until the new encode
		// finishes (stale-while-revalidate); patchFilePreviewPending doesn't touch it.
		h.patchFilePreviewPending(previewTargetInactive, path, false)
		ctx, gen := h.beginPreviewRun(previewTargetInactive)
		req := h.previewRequest(path, tw, contentH, workDir, h.model.PanelsChromeBlocked(), h.gitStatusForPath(path), previewTargetInactive, false)
		h.armQuickViewSlowIndicator(path)
		go h.dispatchQuickViewFilePreview(ctx, path, req, gen)
	}
}

// dispatchQuickViewFilePreview is dispatchFilePreviewCheck for the inactive-column quick view.
func (h *Handler) dispatchQuickViewFilePreview(ctx context.Context, path string, req previewrun.Request, gen uint64) {
	h.dispatchFilePreviewCheck(ctx, path, req, previewTargetInactive, gen,
		"Quick view: not a text file", "Quick view: not a file", h.patchColumnPreviewMessage)
}

// dispatchFilePreviewCheck runs CheckFilePreviewable (a stat/open/read that can block for a long
// time on a slow filesystem such as a network mount) off the UI goroutine for target, so
// highlighting a new file never blocks input handling — only the "Pending" placeholder state is
// set synchronously by the caller. gen guards against a superseded dispatch (the user already
// moved on to another file) clobbering fresher preview content once its slow I/O finally
// completes. notTextMsg/notFileMsg are target's wording for the two not-previewable cases.
func (h *Handler) dispatchFilePreviewCheck(ctx context.Context, path string, req previewrun.Request, target previewTarget, gen uint64, notTextMsg, notFileMsg string, patchMessage func(titleBase, msg string)) {
	err := localfs.CheckFilePreviewable(path)
	if gen != h.previewRunGenFor(target).Load() {
		return
	}
	isImage := errors.Is(err, localfs.ErrFilePreviewImage)
	isAudioVideo := errors.Is(err, localfs.ErrFilePreviewAudioVideo)
	isArchive := errors.Is(err, localfs.ErrFilePreviewArchive)
	if err != nil && !isImage && !isAudioVideo && !isArchive {
		switch {
		case errors.Is(err, localfs.ErrFilePreviewBinary):
			patchMessage(filepath.Base(path), notTextMsg)
		case errors.Is(err, localfs.ErrFilePreviewIsDir):
			patchMessage("", notFileMsg)
		default:
			patchMessage(filepath.Base(path), err.Error())
		}
		return
	}
	h.runPreview(ctx, req, target, gen)
}

// refreshInactiveFilePreview re-runs the current inactive-column (quick view) preview at its
// current path, e.g. after a terminal resize changes the inactive column's text width. Scroll is
// left untouched (unlike applyQuickViewPreviewNow, which is for opening/switching files).
func (h *Handler) refreshInactiveFilePreview() {
	h.mu.RLock()
	st := h.model.FilePreview
	h.mu.RUnlock()
	if !st.Open || st.Path == "" {
		return
	}
	if st.IsDir {
		// No standalone "re-run rules at the new width" path for directories: re-open
		// through dispatchQuickViewDirPreview, which handles both the match and the
		// decline-to-overlay-fallback outcomes.
		h.dispatchQuickViewDirPreview(st.Path)
		return
	}
	tw, contentH, ok := h.inactivePanelPreviewLayoutMetrics(true)
	if !ok {
		return
	}
	workDir := previewWorkDir(h.host.FocusedPanel())
	req := h.previewRequest(st.Path, tw, contentH, workDir, h.model.PanelsChromeBlocked(), h.gitStatusForPath(st.Path), previewTargetInactive, false)
	ctx, gen := h.beginPreviewRun(previewTargetInactive)
	h.postRenderWake()
	go h.runPreview(ctx, req, previewTargetInactive, gen)
}

// RefreshPreviewsAfterResize re-runs any open preview target whose current computed text width
// differs from the width its content was last requested at. Markdown word-wrap and table layout
// (internal/preview/mdformat) are baked into the emitted cells at request time, so a plain re-wrap
// at the new width (the downstream character-wrap cache) is not enough after a terminal resize.
func (h *Handler) RefreshPreviewsAfterResize() {
	h.refreshPreviewTargetAfterResize(previewTargetInactive)
	h.refreshPreviewTargetAfterResize(previewTargetFullscreen)
	h.refreshPreviewTargetAfterResize(previewTargetCarousel)
}

func (h *Handler) refreshPreviewTargetAfterResize(target previewTarget) {
	h.mu.RLock()
	var open bool
	var path string
	switch target {
	case previewTargetFullscreen:
		open = h.model.FullscreenFilePreview.Open
		path = h.model.FullscreenFilePreview.Path
	case previewTargetCarousel:
		open = h.model.CarouselFilePreview.Open
		path = h.model.CarouselFilePreview.Path
	default:
		open = h.model.FilePreview.Open
		path = h.model.FilePreview.Path
	}
	h.mu.RUnlock()
	if !open {
		return
	}

	var tw int
	var ok bool
	switch target {
	case previewTargetFullscreen:
		tw, ok = h.fullscreenPreviewTextWidth()
	case previewTargetCarousel:
		tw, _, ok = h.carouselChildPreviewLayoutMetrics()
	default:
		tw, _, ok = h.inactivePanelPreviewLayoutMetrics(true)
	}
	isImageOrMedia := localfs.IsMediaPath(path)
	// tmux frees every natively-stored Sixel image on any pane resize unconditionally
	// (screen_resize_cursor -> image_free_all in tmux's screen.c). Skip the eager
	// re-decode/re-encode here — the overlay marks the cached payload lost and retransmits
	// it once (resetImageOverlayForResize / reconcileImageBeforeShow) if placement is
	// still valid.
	skipNativeSixelResizeRefresh := isImageOrMedia && previewrun.TmuxSupportsNativeSixel(os.Getenv)
	// Image/media pixel budget depends on height too; bypass the width-equality skip.
	if !ok || (tw == h.previewLastWidth[target] && !isImageOrMedia) || skipNativeSixelResizeRefresh {
		return
	}
	if h.previewReflowsAtDraw(target) {
		h.previewLastWidth[target] = tw
		h.clampPreviewScroll(target)
		return
	}

	if isImageOrMedia {
		// The stale payload (and any held copy of it) was encoded for the pre-resize pixel
		// budget; drawing it at the newly computed placement would show a wrong-size image
		// until the re-encode lands. Clear both so Draw() renders blank/pending instead,
		// matching the first-open state.
		h.clearFilePreviewHold(target)
		h.patchPreviewState(target, func(st *ui.FilePreviewState) {
			st.Phase = ui.FilePreviewPhasePending
			st.ImagePayload = ""
			st.ImagePxW = 0
			st.ImagePxH = 0
			st.ImageProtocol = 0
			st.ImageUnicodePlaceholder = false
			st.ImageInTmux = false
			st.ImageCapabilityUncertain = false
			st.ImageFirst = false
		})
	}

	switch target {
	case previewTargetFullscreen:
		h.refreshFullscreenFilePreview()
	case previewTargetCarousel:
		h.refreshCarouselFilePreview()
	default:
		h.refreshInactiveFilePreview()
	}
}

// previewReflowsAtDraw reports whether target shows a Chroma body, whose cells do not depend on
// width: the wrap layout reflows it on the next frame with no new run.
func (h *Handler) previewReflowsAtDraw(target previewTarget) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	switch target {
	case previewTargetFullscreen:
		return h.model.FullscreenFilePreview.ReflowsAtDraw()
	case previewTargetCarousel:
		return h.model.CarouselFilePreview.ReflowsAtDraw()
	default:
		return h.model.FilePreview.ReflowsAtDraw()
	}
}

func (h *Handler) clearQuickViewDebounce() {
	h.quickViewDebounce.Stop()
	h.quickViewDebounceGen.Add(1)
	h.quickViewNavSkipReconcile.Store(false)
}

// QuickViewNavSkipReconcile reports whether file-list nav coalesce is holding a pending quick
// view preview flush (render.go skips the inactive-column repaint while this is true).
func (h *Handler) QuickViewNavSkipReconcile() bool {
	return h.quickViewNavSkipReconcile.Load()
}

// quickViewNavCoalesceContext is true when file-list nav should coalesce quick view preview updates.
func (h *Handler) quickViewNavCoalesceContext() bool {
	return h.model.ViewMode == ui.ViewBrowser &&
		h.model.QuickViewDisplayActive() &&
		h.model.ActiveSubFocus == ui.SubFocusFileList &&
		!h.model.Menu.Open &&
		!h.model.ModalDialogOpen() &&
		!h.host.InQuickFilterUI()
}

// ClearQuickViewNavCoalesce stops pending file-list nav coalesce and allows reconcile to preview again.
func (h *Handler) ClearQuickViewNavCoalesce() {
	h.clearQuickViewDebounce()
}

// ClearNavCoalesces stops both pending quick-view and carousel side-preview nav coalesce debounces
// unconditionally (used on terminal resize and the global-quit-shortcut cleanup path).
func (h *Handler) ClearNavCoalesces() {
	h.clearQuickViewDebounce()
	h.clearCarouselPreviewDebounce()
}

// debounceDelay returns the coalesce delay. preview is true when the coalesced target is a heavy
// file preview (images/media, a [[preview.commands]] rule match, a style-picker re-highlight) and
// false for a directory listing, a plain message, or a text file: heavy previews spawn
// subprocesses or re-emit sixel/Kitty payloads, so they wait MediaPreviewDebounceMS instead of the
// faster KeyRepeatDebounceMS. Text is highlighted in-process by Chroma and always gets the
// key-repeat delay, even under mode="external" — the external command is expected to be fast.
//
// ponytail: this only picks the delay — KeyRepeatDebounceMS <= 0 still short-circuits the whole
// coalesce machinery at the call sites, so previews are not debounced either in that case.
// Making the preview delay fully independent means reworking those early-outs (notably
// BeginCarouselPreviewNavCoalesce, which would otherwise arm nothing and strand the preview).
func (h *Handler) debounceDelay(preview bool) time.Duration {
	cfg := h.host.Config().UI
	ms := cfg.KeyRepeatDebounceMS
	if preview {
		ms = cfg.MediaPreviewDebounceMS
	}
	return time.Duration(ms) * time.Millisecond
}

// mediaPreviewDebounce reports whether path takes the slower MediaPreviewDebounceMS gate:
// images/media re-emit terminal graphics, and a matching [[preview.commands]] rule spawns a
// subprocess. An image or video that prefetch has ready to send needs only the re-emit, so it takes
// the key-repeat delay, which still coalesces a held key. Text (internal Chroma highlighting, or an external `command` like bat) takes the
// faster key-repeat delay instead.
func (h *Handler) mediaPreviewDebounce(path string, typ localfs.EntryType, panelDir string) bool {
	if previewrun.MatchAnyCommandRule(h.host.Config().Preview, path, typ, panelDir) {
		return true
	}
	return localfs.IsMediaPath(path) && !h.prefetchWarm(path)
}

// prefetchWarm reports whether path's preview is ready to send, per the last warm-map snapshot.
func (h *Handler) prefetchWarm(path string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	_, warm := h.model.PreviewPrefetchWarm[path]
	return warm
}

// quickViewDebounceDelay classifies the current quick-view target for debounceDelay from the
// listing entry type alone — no stat on the UI goroutine.
func (h *Handler) quickViewDebounceDelay() time.Duration {
	path, workDir, mode := h.quickViewWantFile()
	switch mode {
	case quickViewWantFile:
		// The strip path can point at an off-listing selection, so CurrentEntry (the file-list
		// cursor's entry) is only trustworthy as the type source outside strip focus.
		entryType := localfs.EntryFile
		if h.model.ActiveSubFocus != ui.SubFocusSelectedStrip {
			if entry, ok := h.host.FocusedPanel().CurrentEntry(); ok {
				entryType = entry.Type
			}
		}
		return h.debounceDelay(h.mediaPreviewDebounce(path, entryType, workDir))
	case quickViewWantDir:
		_, rule := h.activeDirRuleTarget()
		return h.debounceDelay(rule)
	default:
		return h.debounceDelay(false)
	}
}

func (h *Handler) scheduleQuickViewDebounceTimer(gen uint64) {
	delay := h.quickViewDebounceDelay()
	h.quickViewDebounce.Arm(delay, func() {
		_ = tcellshim.Wake(h.screen, QuickViewFlushPayload{gen: gen})
	})
}

// ArmQuickViewNavCoalesceAfterListNav arms the quick-view preview coalesce debounce after a
// file-list cursor move, when currently in quick-view nav-coalesce context.
func (h *Handler) ArmQuickViewNavCoalesceAfterListNav() {
	if h.host.Config().UI.KeyRepeatDebounceMS <= 0 {
		return
	}
	if !h.quickViewNavCoalesceContext() {
		return
	}
	gen := h.quickViewDebounceGen.Add(1)
	h.quickViewNavSkipReconcile.Store(true)
	h.scheduleQuickViewDebounceTimer(gen)
}

func (h *Handler) armQuickViewPreviewDebounce() {
	if h.host.Config().UI.KeyRepeatDebounceMS <= 0 {
		h.applyQuickViewPreviewNow()
		h.quickViewLastFingerprint = h.quickViewFingerprint()
		return
	}
	gen := h.quickViewDebounceGen.Add(1)
	h.scheduleQuickViewDebounceTimer(gen)
}

// ApplyQuickViewPreviewFlush applies the debounced quick-view preview reload. Returns true when a
// repaint is needed.
func (h *Handler) ApplyQuickViewPreviewFlush(p QuickViewFlushPayload) bool {
	if p.gen != h.quickViewDebounceGen.Load() {
		return false
	}
	h.quickViewNavSkipReconcile.Store(false)
	if !h.model.QuickViewDisplayActive() || h.model.ViewMode != ui.ViewBrowser {
		return false
	}
	if h.model.Menu.Open || h.model.ModalDialogOpen() {
		return false
	}
	h.applyQuickViewPreviewNow()
	h.quickViewLastFingerprint = h.quickViewFingerprint()
	return true
}

// FlushQuickViewPreviewNow applies the currently pending quick-view preview debounce immediately
// (skips waiting for the timer), for callers that need synchronous flush semantics.
func (h *Handler) FlushQuickViewPreviewNow() bool {
	return h.ApplyQuickViewPreviewFlush(QuickViewFlushPayload{gen: h.quickViewDebounceGen.Load()})
}

// ReconcileQuickViewPreview reapplies the inactive-column quick-view preview when its fingerprint
// has changed since the last apply. Called once per event from reconcileAfterEvent.
func (h *Handler) ReconcileQuickViewPreview() {
	if !h.model.QuickViewDisplayActive() || h.model.ViewMode != ui.ViewBrowser {
		h.clearQuickViewDebounce()
		return
	}
	if h.quickViewNavSkipReconcile.Load() {
		return
	}
	if h.model.Menu.Open || h.model.ModalDialogOpen() {
		return
	}
	sig := h.quickViewFingerprint()
	if sig == h.quickViewLastFingerprint {
		return
	}
	h.mu.RLock()
	previewOpen := h.model.FilePreview.Open
	h.mu.RUnlock()
	if !previewOpen {
		// Opening from closed (e.g. moving onto a file from a directory): paint the title
		// synchronously so the column never sits blank for the debounce interval, but still
		// let armQuickViewPreviewDebounce below gate the actual (possibly slow — ffprobe/ffmpeg
		// for video) body load behind the usual nav debounce.
		if path, _, mode := h.quickViewWantFile(); mode == quickViewWantFile {
			h.patchFilePreviewPending(previewTargetInactive, path, false)
		}
	}
	h.armQuickViewPreviewDebounce()
}

func (h *Handler) previewRequest(path string, textW, contentH int, workDir string, chromeBlocked bool, gitStatus *gitstatus.Cell, target previewTarget, isDir bool) previewrun.Request {
	h.previewLastWidth[target] = textW
	reqTheme := *h.host.Styles() // value copy: the request is read by a preview worker while the UI goroutine can switch themes
	req := previewrun.Request{
		Path:         path,
		TextWidth:    textW,
		ViewportRows: contentH,
		WorkDir:      workDir,
		Preview:      h.host.Config().Preview,
		BaseStyle:    ui.FilePreviewBodyStyle(h.host.Styles(), chromeBlocked),
		Theme:        &reqTheme,
		IsDir:        isDir,
	}
	// Computed unconditionally (not just for image/media paths) so a [[preview.commands]] rule
	// can turn a non-graphical extension into a graphics preview and still get a pixel budget.
	cw, ch := previewpanel.CellPixelDims(h.screen)
	req.ImageMaxPxW = textW * cw
	req.ImageMaxPxH = contentH * ch
	req.ImageCellPxH = ch
	req.GitStatus = gitStatus
	isMedia := localfs.IsAudioVideoPath(path)
	if localfs.IsMediaPath(path) {
		req.ImageInTmux = os.Getenv("TMUX") != ""
		if _, ok := h.screen.Tty(); !ok {
			req.ImageProtocol = previewpanel.ImageProtocolNone
		} else if isMedia {
			req.Media = true
			req.ImageProtocol = previewrun.ResolveVideoThumbProtocol(req.Preview.Images, req.Preview, os.Getenv)
		} else {
			req.Image = true
			if !req.Preview.Images {
				req.ImageProtocol = previewpanel.ImageProtocolNone
			} else {
				req.ImageProtocol = previewrun.ResolveImageProtocol(req.Preview, os.Getenv)
			}
		}
		req.ImageUnicodePlaceholder = req.ImageProtocol == previewpanel.ImageProtocolKitty &&
			previewrun.TmuxSupportsKittyUnicodePlaceholders(os.Getenv, req.Preview)
		req.ImageCapabilityUncertain = previewrun.CapabilityUncertain(req.Preview, os.Getenv)
		req.Cache = h.mediaCache()
		return req
	}
	req.GitDiff = gitStatus != nil
	return req
}

// gitCellForPath returns a copy of by[path], or nil if absent.
func gitCellForPath(by map[string]gitstatus.Cell, path string) *gitstatus.Cell {
	if cell, ok := by[path]; ok {
		cellCopy := cell
		return &cellCopy
	}
	return nil
}

// gitStatusForPath returns the git status for path, or nil if unavailable.
// Prefers the active panel's GitByPath map when the async listing fetch has landed, else peeks
// the shared git-status cache for the file's parent directory (a cache miss returns nil rather
// than blocking on git — CLI startup primes GitByPath itself before opening a preview; see
// App.primeGitStatusForCLIPreview).
func (h *Handler) gitStatusForPath(path string) *gitstatus.Cell {
	path = pathloc.Clean(path)
	if p := h.host.FocusedPanel(); p != nil {
		if cell := gitCellForPath(p.GitByPath, path); cell != nil {
			return cell
		}
	}
	listDir := pathloc.Dir(path)
	if listDir == "" || listDir == "." {
		return nil
	}
	workRoot := gitignore.ValidWorkTreeRoot(listDir)
	if workRoot == "" {
		return nil
	}
	paths := []gitstatus.ListingPaths{{AbsPath: path, IsDir: false}}
	byPath, ok := h.host.PeekGitStatus(workRoot, listDir, paths)
	if !ok {
		return nil
	}
	return gitCellForPath(byPath, path)
}

func (h *Handler) runPreview(ctx context.Context, req previewrun.Request, target previewTarget, runGen uint64) {
	gen := h.previewRunGenFor(target)
	path := req.Path
	if runGen != gen.Load() {
		return
	}
	runningApplied := false
	h.patchPreviewState(target, func(st *ui.FilePreviewState) {
		if !st.Open || st.Path != path {
			return
		}
		st.Phase = ui.FilePreviewPhaseRunning
		runningApplied = true
	})
	if runningApplied && runGen == gen.Load() {
		h.postRenderWake()
	}

	select {
	case <-ctx.Done():
		if runGen != gen.Load() {
			return
		}
		canceledApplied := false
		h.patchPreviewState(target, func(st *ui.FilePreviewState) {
			if st.Path != path {
				return
			}
			st.Phase = ui.FilePreviewPhaseDone
			st.ErrorMsg = "Canceled"
			canceledApplied = true
		})
		if canceledApplied && runGen == gen.Load() {
			h.postPreviewClamp(target)
		}
		return
	default:
	}

	if exec := currentPreviewExec(); exec != nil {
		h.applyPreviewResult(req, target, runGen, exec(ctx, req))
		return
	}

	if res, matched := previewrun.RunRules(ctx, req); matched {
		h.applyPreviewResult(req, target, runGen, res)
		return
	}

	if req.Media && localfs.IsTypeScript(path) {
		req.Media = false
		req.GitDiff = req.GitStatus != nil
	}
	if req.Media {
		h.runMediaPreview(ctx, req, target, runGen)
		return
	}

	partialShown := false
	req.OnPartial = func(res previewrun.Result) {
		partialShown = true
		h.applyPreviewPartial(req, target, runGen, res)
	}
	res := previewrun.Run(ctx, req)
	if partialShown {
		h.refinePreviewResult(req, target, runGen, res)
		return
	}
	h.applyPreviewResult(req, target, runGen, res)
}

func (h *Handler) runMediaPreview(ctx context.Context, req previewrun.Request, target previewTarget, runGen uint64) {
	meta, work := previewrun.RunMediaMeta(ctx, req)
	if meta.ErrorMsg != "" {
		h.applyPreviewResult(req, target, runGen, meta)
		return
	}
	if work != nil {
		if !mediaThumbWarm(req) {
			pending := meta
			pending.CombinedText = previewrun.JoinMediaText(meta.CombinedText, previewrun.GeneratingThumbnailsLabel+" ...")
			// Phase=Done so MergeDrawWithHold does not replace this body with a prior hold.
			h.applyPreviewResult(req, target, runGen, pending)
		}

		select {
		case <-ctx.Done():
			h.applyPreviewResult(req, target, runGen, previewrun.Result{ErrorMsg: "Canceled"})
			return
		default:
		}
		gen := h.previewRunGenFor(target)
		metaText := meta.CombinedText
		onProgress := func(done, total int) {
			if runGen != gen.Load() {
				return
			}
			applied := false
			h.patchPreviewState(target, func(st *ui.FilePreviewState) {
				if !st.Open || st.Path != req.Path {
					return
				}
				st.CombinedText = previewrun.JoinMediaText(metaText, fmt.Sprintf("%s (%d/%d) ...", previewrun.GeneratingThumbnailsLabel, done, total))
				applied = true
			})
			if applied && runGen == gen.Load() {
				h.postRenderWake()
			}
		}
		res := previewrun.RunMediaThumbs(ctx, req, work, onProgress)
		h.applyPreviewResult(req, target, runGen, res)
		return
	}
	h.applyPreviewResult(req, target, runGen, meta)
}

// mediaThumbWarm reports whether the video thumb grid is already in the shared cache
// (memory or disk), so the UI can skip the "Generating thumbnails…" interim line.
func mediaThumbWarm(req previewrun.Request) bool {
	if req.Cache == nil {
		return false
	}
	fi, err := os.Stat(req.Path)
	if err != nil {
		return false
	}
	cols := req.Preview.VideoThumbCols
	rows := req.Preview.VideoThumbRows
	if cols < 1 {
		cols = 2
	}
	if rows < 1 {
		rows = 2
	}
	maxEdge := previewrun.EffectiveVideoThumbMaxEdge(req.Preview, req.ImageProtocol, req.ImageInTmux)
	return req.Cache.HasVideo(req.Path, fi.ModTime().UnixNano(), fi.Size(), maxEdge, cols, rows)
}

func (h *Handler) applyPreviewResult(req previewrun.Request, target previewTarget, runGen uint64, res previewrun.Result) {
	h.applyPreviewBody(req, target, runGen, res, previewBodyFinal)
}

// applyPreviewPartial shows a run's early body, which refinePreviewResult replaces.
func (h *Handler) applyPreviewPartial(req previewrun.Request, target previewTarget, runGen uint64, res previewrun.Result) {
	h.applyPreviewBody(req, target, runGen, res, previewBodyPartial)
}

// refinePreviewResult replaces a run's partial body with its final one. When the flat cells line
// up, offsets into the body stay valid, so the selection and search position survive.
func (h *Handler) refinePreviewResult(req previewrun.Request, target previewTarget, runGen uint64, res previewrun.Result) {
	h.applyPreviewBody(req, target, runGen, res, previewBodyRefine)
}

// previewBodyKind says where a body stands in its run.
type previewBodyKind int

const (
	previewBodyFinal   previewBodyKind = iota // the run's only body
	previewBodyPartial                        // early body, a refine follows
	previewBodyRefine                         // final body replacing a partial one
)

func (h *Handler) applyPreviewBody(req previewrun.Request, target previewTarget, runGen uint64, res previewrun.Result, kind previewBodyKind) {
	gen := h.previewRunGenFor(target)
	path := req.Path
	if runGen != gen.Load() {
		return
	}
	doneApplied := false
	h.patchPreviewState(target, func(st *ui.FilePreviewState) {
		sameOffsets := kind == previewBodyRefine && res.ErrorMsg == "" && st.Source == res.Source &&
			len(st.HighlightedCells) == len(res.HighlightedCells)
		if !sameOffsets {
			st.ClearSelection()
		}
		if !st.Open || st.Path != path {
			return
		}
		st.Phase = ui.FilePreviewPhaseDone
		if res.ErrorMsg != "" {
			st.ErrorMsg = res.ErrorMsg
			st.ExitCode = res.ExitCode
			st.CombinedText = ""
			st.SetHighlightedCells(nil)
			st.IsDiff = res.IsDiff
			st.IsMarkdown = res.IsMarkdown
			st.DiffHunkLines = nil
			st.GitStatusText = ""
			st.GitStatusThemeKey = ""
			st.ImagePayload = ""
			st.ImagePxW = 0
			st.ImagePxH = 0
			st.ImageProtocol = 0
			st.ImageUnicodePlaceholder = false
			st.ImageInTmux = false
			st.ImageCapabilityUncertain = false
			st.ImageFirst = false
			if st.Search.Active {
				st.RecomputeSearch()
			}
			doneApplied = true
			return
		}
		st.Source = res.Source
		st.CombinedText = res.CombinedText
		st.SetHighlightedCells(res.HighlightedCells)
		if res.Source == ui.PreviewSourceInternalHighlighted && !res.IsArchive {
			st.ChromaStyle = req.Preview.Style
		} else {
			st.ChromaStyle = ""
		}
		st.GutterWidth = res.GutterWidth
		st.ExitCode = res.ExitCode
		st.ErrorMsg = ""
		st.IsDiff = res.IsDiff
		st.IsMarkdown = res.IsMarkdown
		st.DiffHunkLines = res.DiffHunkLines
		st.GitStatusText = res.StatusText
		st.GitStatusThemeKey = res.StatusThemeKey
		st.ImagePayload = res.ImagePayload
		st.ImagePxW = res.ImagePxW
		st.ImagePxH = res.ImagePxH
		st.ImageProtocol = res.ImageProtocol
		st.ImageUnicodePlaceholder = res.ImageUnicodePlaceholder
		st.ImageInTmux = res.ImageInTmux
		st.ImageCapabilityUncertain = res.ImageCapabilityUncertain
		st.ImageFirst = res.ImageFirst
		if st.Search.Active && !sameOffsets {
			st.RecomputeSearch()
		}
		doneApplied = true
	})
	if doneApplied && runGen == gen.Load() {
		if kind == previewBodyPartial {
			h.postPreviewPartialClamp(target)
			return
		}
		h.postPreviewClamp(target)
	}
}

func (h *Handler) clampPreviewScroll(target previewTarget) {
	switch target {
	case previewTargetFullscreen:
		h.ClampFullscreenFilePreviewScroll()
	case previewTargetCarousel:
		h.clampCarouselFilePreviewScroll()
	default:
		h.clampFilePreviewScroll()
	}
}

func (h *Handler) previewTextWidth(target previewTarget) (int, bool) {
	switch target {
	case previewTargetFullscreen:
		return h.fullscreenPreviewTextWidth()
	default:
		tw, _, ok := h.inactivePanelPreviewLayoutMetrics(h.FilePreviewOpen())
		return tw, ok
	}
}

func (h *Handler) hunkScrollTo(target previewTarget, scroll int) {
	switch target {
	case previewTargetFullscreen:
		h.fullscreenPreviewScrollTo(scroll)
	default:
		h.previewScrollTo(scroll)
	}
}

// hunkNavigate scrolls the preview for target to the next (dir>0) or previous (dir<0)
// contiguous +/- change chunk (DiffHunkLines).
func (h *Handler) hunkNavigate(target previewTarget, dir int) {
	h.mu.RLock()
	var st ui.FilePreviewState
	switch target {
	case previewTargetFullscreen:
		st = h.model.FullscreenFilePreview
	default:
		st = h.model.FilePreview
	}
	h.mu.RUnlock()

	if !st.IsDiff || st.Phase != ui.FilePreviewPhaseDone {
		return
	}
	tw, ok := h.previewTextWidth(target)
	if !ok || tw < 1 {
		return
	}

	currentScroll := st.Scroll
	var targetOffset int
	found := false

	if dir > 0 {
		for _, hunkLine := range st.DiffHunkLines {
			offset := st.SourceLineToScrollOffset(hunkLine, tw, tcell.StyleDefault)
			if offset > currentScroll {
				targetOffset = offset
				found = true
				break
			}
		}
	} else {
		for _, hunkLine := range st.DiffHunkLines {
			offset := st.SourceLineToScrollOffset(hunkLine, tw, tcell.StyleDefault)
			if offset < currentScroll {
				targetOffset = offset
				found = true
			}
		}
	}

	if !found {
		if dir > 0 {
			h.host.SetTransientMessage("No more changes", ui.MessageUrgencyInfo)
		} else {
			h.host.SetTransientMessage("No previous changes", ui.MessageUrgencyInfo)
		}
		return
	}
	h.hunkScrollTo(target, targetOffset)
}
