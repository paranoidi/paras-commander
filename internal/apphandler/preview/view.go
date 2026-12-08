package preview

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	previewrun "github.com/paranoidi/paras-commander/internal/preview"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/menu"
)

// toggleFilePreviewRaw flips the fullscreen preview between the file as it is and its git diff
// or rendered markdown, per preview.toggle-raw. No-op when FilePreviewToggleRawHint is empty.
func (h *Handler) toggleFilePreviewRaw() {
	if h.FilePreviewToggleRawHint() == "" {
		return
	}
	h.mu.RLock()
	isDiff := h.model.FullscreenFilePreview.IsDiff
	h.mu.RUnlock()
	h.model.FullscreenFilePreviewRaw = !h.model.FullscreenFilePreviewRaw
	h.model.FullscreenFilePreviewRawFromDiff = h.model.FullscreenFilePreviewRaw && isDiff
	h.captureRawToggleScroll()
	h.refreshFullscreenFilePreview()
	h.patchFullscreenFilePreview(func(fp *ui.FilePreviewState) {
		if fp.Search.Active {
			fp.RecomputeSearch()
		}
	})
}

// rawToggleAnchor is where the fullscreen preview was when preview.toggle-raw ran. Rows of a diff,
// the raw file and rendered markdown don't line up, so it holds the text on screen to locate in
// the new body, plus how far through the scroll range the view was. That fraction picks among
// repeated lines and stands in when none of the text survives.
type rawToggleAnchor struct {
	texts    []string
	fraction float64
}

// captureRawToggleScroll records the view's anchor. A toggle made before the last one landed keeps
// the anchor it already holds, since the body on screen is still the one it came from.
func (h *Handler) captureRawToggleScroll() {
	if h.rawToggleScroll != nil {
		return
	}
	tw, ch, lc := h.fullscreenFilePreviewScrollMetrics()
	h.mu.RLock()
	st := h.model.FullscreenFilePreview
	h.mu.RUnlock()
	maxStart := lc - ch
	if maxStart <= 0 || st.Scroll <= 0 {
		return
	}
	scroll := min(st.Scroll, maxStart)
	base := ui.FilePreviewBodyStyle(h.host.Styles(), h.model.PanelsChromeBlocked())
	h.rawToggleScroll = &rawToggleAnchor{
		texts:    st.ScrollAnchors(scroll, ch, tw, base),
		fraction: float64(scroll) / float64(maxStart),
	}
}

// restoreRawToggleScroll puts the anchor's line at the top of the fullscreen preview's final body.
func (h *Handler) restoreRawToggleScroll() {
	h.mu.RLock()
	st := h.model.FullscreenFilePreview
	h.mu.RUnlock()
	anchor := h.rawToggleScroll
	if anchor == nil || st.Phase == ui.FilePreviewPhasePending || st.Phase == ui.FilePreviewPhaseRunning {
		return
	}
	h.rawToggleScroll = nil
	tw, ch, lc := h.fullscreenFilePreviewScrollMetrics()
	scroll := int(math.Round(anchor.fraction * float64(max(0, lc-ch))))
	base := ui.FilePreviewBodyStyle(h.host.Styles(), h.model.PanelsChromeBlocked())
	if row, ok := st.LocateAnchor(anchor.texts, scroll, tw, base); ok {
		scroll = row
	}
	h.patchFullscreenFilePreview(func(fp *ui.FilePreviewState) {
		fp.Scroll = scroll
	})
}

// FilePreviewToggleRawHint names what preview.toggle-raw would switch the fullscreen preview to:
// "Raw" from a git diff or rendered markdown, "Diff" or "Render" back from raw. Empty when the
// toggle has nothing to switch between.
func (h *Handler) FilePreviewToggleRawHint() string {
	h.mu.RLock()
	st := h.model.FullscreenFilePreview
	h.mu.RUnlock()
	switch {
	case !st.Open || st.Path == "":
		return ""
	case h.model.FullscreenFilePreviewRawFromDiff:
		return "Diff"
	case h.model.FullscreenFilePreviewRaw:
		return "Render"
	case st.IsDiff || previewrun.IsMarkdownPath(st.Path):
		return "Raw"
	}
	return ""
}

// closeOrQuitFilePreview closes the fullscreen preview back to the browser, or quits the
// app instead when it was launched directly via `pc <file>` (no browser to fall back to).
func (h *Handler) closeOrQuitFilePreview() bool {
	if h.host.LaunchedAsFileViewer() {
		return h.host.HandleQuit()
	}
	h.CloseFilePreviewFullscreen()
	return false
}

// CloseFilePreviewFullscreen exits the F3 fullscreen preview view back to the browser.
func (h *Handler) CloseFilePreviewFullscreen() {
	h.cancelPreviewRun(previewTargetFullscreen)
	h.mu.Lock()
	h.model.FullscreenFilePreview = ui.FilePreviewState{}
	h.model.FullscreenFilePreviewSearchField = dialog.FileDialogField{}
	h.mu.Unlock()
	h.closeFilePreviewThemePicker(false)
	h.clearFilePreviewHold(previewTargetFullscreen)
	h.model.ViewMode = ui.ViewBrowser
	h.model.MenuDefinitions = h.host.BrowserMenuDefinitions()
	if h.fullscreenReturnView != ui.ViewBrowser && h.fullscreenReturnMenus != nil {
		h.model.ViewMode = h.fullscreenReturnView
		h.model.MenuDefinitions = h.fullscreenReturnMenus
	}
	h.fullscreenReturnView, h.fullscreenReturnMenus = ui.ViewBrowser, nil
	h.model.Menu.ActiveMenu = menu.DefaultIndex()
	h.host.FilePreviewFullscreenClosed()
}

func (h *Handler) fullscreenFilePreviewScrollMetrics() (textW, contentH, lineCount int) {
	tw, ch, layOK := h.fullscreenFilePreviewLayoutMetrics()
	if !layOK {
		return tw, ch, 0
	}
	textW, contentH = tw, ch
	h.mu.RLock()
	ph := h.model.FullscreenFilePreview.Phase
	em := h.model.FullscreenFilePreview.ErrorMsg
	h.mu.RUnlock()
	switch ph {
	case ui.FilePreviewPhasePending, ui.FilePreviewPhaseRunning:
		lineCount = 1
	case ui.FilePreviewPhaseDone:
		if strings.TrimSpace(em) != "" {
			lineCount = 1
			break
		}
		lineCount = h.fullscreenFilePreviewLineCount(textW)
		if lineCount < 1 {
			lineCount = 1
		}
	default:
		lineCount = 1
	}
	return textW, contentH, lineCount
}

// ClampFullscreenFilePreviewScroll clamps the F3 fullscreen preview scroll to the valid range,
// e.g. after a resize changes the visible content height. No-op while content is (re)rendering.
func (h *Handler) ClampFullscreenFilePreviewScroll() {
	h.mu.RLock()
	ph := h.model.FullscreenFilePreview.Phase
	h.mu.RUnlock()
	if ph == ui.FilePreviewPhasePending || ph == ui.FilePreviewPhaseRunning {
		// Content is being (re)rendered (e.g. theme switch in progress) and its
		// line count is a placeholder — clamping now would zero a valid scroll
		// position before the real content lands.
		return
	}
	_, ch, lc := h.fullscreenFilePreviewScrollMetrics()
	maxStart := max(0, lc-ch)
	h.patchFullscreenFilePreview(func(st *ui.FilePreviewState) {
		if st.Scroll < 0 {
			st.Scroll = 0
		}
		if st.Scroll > maxStart {
			st.Scroll = maxStart
		}
	})
}

func (h *Handler) fullscreenPreviewScrollBy(delta int) {
	_, ch, lc := h.fullscreenFilePreviewScrollMetrics()
	maxStart := max(0, lc-ch)
	h.patchFullscreenFilePreview(func(st *ui.FilePreviewState) {
		st.Scroll += delta
		if st.Scroll < 0 {
			st.Scroll = 0
		}
		if st.Scroll > maxStart {
			st.Scroll = maxStart
		}
	})
}

func (h *Handler) fullscreenPreviewScrollTo(scroll int) {
	_, ch, lc := h.fullscreenFilePreviewScrollMetrics()
	maxStart := max(0, lc-ch)
	h.patchFullscreenFilePreview(func(st *ui.FilePreviewState) {
		st.Scroll = scroll
		if st.Scroll < 0 {
			st.Scroll = 0
		}
		if st.Scroll > maxStart {
			st.Scroll = maxStart
		}
	})
}

func (h *Handler) fullscreenPreviewScrollToEnd() {
	_, ch, lc := h.fullscreenFilePreviewScrollMetrics()
	h.fullscreenPreviewScrollTo(max(0, lc-ch))
}

func (h *Handler) patchFullscreenFilePreview(fn func(*ui.FilePreviewState)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	fn(&h.model.FullscreenFilePreview)
}

// fullscreenFilePreviewKeyboardDispatchAllowed lists actions that may reach dispatch() while
// the fullscreen file view is active. Preview-local bindings (scroll, search, edit, etc.) are
// handled in HandleFilePreviewViewKey; only auxiliary full-screen views may fall through here.
func fullscreenFilePreviewKeyboardDispatchAllowed(id string) bool {
	switch id {
	case keymap.ActionPanelExternalBrowser,
		keymap.ActionJobsOpen,
		keymap.ActionCommandsOpen,
		keymap.ActionMessagesOpen,
		keymap.ActionPreviewSettingsDialog:
		return true
	default:
		return false
	}
}

// HandleFilePreviewViewKey handles keys while ViewFilePreview is active (not blocked by transfer menu).
func (h *Handler) HandleFilePreviewViewKey(event *tcell.EventKey) (quit bool) {
	if h.model.FullscreenFilePreview.Search.Editing {
		return h.handleFilePreviewSearchTypingKey(event)
	}
	if h.model.ViMotionMode {
		event = keymap.RemapViMotionKey(event)
	}
	nextAction := h.host.ActionFromKeyEvent(event)
	if quit, handled := h.tryFilePreviewAction(nextAction); handled {
		return quit
	}
	if h.model.FilePreviewThemePicker.Open {
		if h.handleFilePreviewThemePickerKey(event) {
			return false
		}
	}
	if nextAction == keymap.ActionPanelViMotionToggle {
		h.host.Dispatch(nextAction)
		return false
	}

	switch event.Key() {
	case tcell.KeyEsc:
		if h.model.FullscreenFilePreview.Search.Active {
			h.clearFilePreviewSearchField()
			h.patchFullscreenFilePreview(func(st *ui.FilePreviewState) { st.CancelSearch() })
			return false
		}
		return h.closeOrQuitFilePreview()
	case tcell.KeyLeft:
		// Left also exits the view (Esc is the primary key); modified Left falls through to chord bindings.
		if event.Modifiers() == tcell.ModNone {
			return h.closeOrQuitFilePreview()
		}
	}

	// Scroll using raw keys before action resolution. Up/Down (etc.) are normally bound to
	// nav.* and would otherwise dispatch to the file list behind the fullscreen view.
	if h.handleFilePreviewScrollKey(event) {
		return false
	}

	nextAction = h.host.ActionFromKeyEvent(event)
	if nextAction == keymap.ActionAppQuit {
		return h.host.HandleQuit()
	}
	if nextAction == keymap.ActionAppQuitImmediate {
		return h.host.HandleQuitImmediate()
	}
	if nextAction != "" {
		if nextAction == keymap.ActionFileView || nextAction == keymap.ActionFileQuickView {
			return false
		}
		if !fullscreenFilePreviewKeyboardDispatchAllowed(nextAction) {
			return false
		}
		h.host.Dispatch(nextAction)
		return false
	}
	if h.model.ViMotionMode && keymap.IsPlainPrintableRune(event) {
		if id, ok := h.host.ActionForPreviewMenuKey(tcellshim.EventRune(event)); ok {
			return h.TryFilePreviewMenuAction(id)
		}
	}
	return false
}

// tryFilePreviewAction dispatches actions handled directly by the fullscreen file preview
// (theme picker, raw-markdown toggle, diff hunk nav, search, edit/delete, quick-view paging,
// and the two quit actions). handled is true when the caller must return immediately from
// HandleFilePreviewViewKey with quit as its return value.
func (h *Handler) tryFilePreviewAction(nextAction string) (quit bool, handled bool) {
	switch nextAction {
	case keymap.ActionAppQuit:
		return h.host.HandleQuit(), true
	case keymap.ActionAppQuitImmediate:
		return h.host.HandleQuitImmediate(), true
	case keymap.ActionPreviewClose:
		return h.closeOrQuitFilePreview(), true
	case keymap.ActionPreviewMenu:
		h.host.OpenPreviewLeaderMenu()
		return false, true
	case keymap.ActionAppCopyMenu:
		h.host.OpenPreviewCopyMenu()
		return false, true
	case keymap.ActionPreviewThemePicker:
		h.toggleFilePreviewThemePicker()
		return false, true
	case keymap.ActionPreviewToggleRaw:
		h.toggleFilePreviewRaw()
		return false, true
	case keymap.ActionPreviewReload:
		h.refreshFullscreenFilePreview()
		return false, true
	case keymap.ActionPreviewDiffNextHunk:
		h.hunkNavigate(previewTargetFullscreen, 1)
		return false, true
	case keymap.ActionPreviewDiffPrevHunk:
		h.hunkNavigate(previewTargetFullscreen, -1)
		return false, true
	case keymap.ActionPreviewSearchStart:
		h.startFilePreviewSearch()
		return false, true
	case keymap.ActionPreviewSearchNext:
		h.filePreviewSearchNav(1)
		return false, true
	case keymap.ActionPreviewSearchPrev:
		h.filePreviewSearchNav(-1)
		return false, true
	case keymap.ActionFileEdit:
		h.host.EditFullscreenPreviewFile()
		return false, true
	case keymap.ActionFileDelete:
		if h.model.FullscreenFilePreview.Path != "" {
			h.host.OpenDeleteDialogForPreviewedFile()
		}
		return false, true
	case keymap.ActionFileQuickViewPreviewPageUp, keymap.ActionFileQuickViewPreviewPageDown,
		keymap.ActionPreviewPageUp, keymap.ActionPreviewPageDown:
		_, ch, _ := h.fullscreenFilePreviewScrollMetrics()
		step := max(1, ch)
		if nextAction == keymap.ActionFileQuickViewPreviewPageUp || nextAction == keymap.ActionPreviewPageUp {
			step = -step
		}
		h.fullscreenPreviewScrollBy(step)
		return false, true
	case keymap.ActionPreviewScrollDown:
		h.fullscreenPreviewScrollBy(1)
		return false, true
	case keymap.ActionPreviewScrollUp:
		h.fullscreenPreviewScrollBy(-1)
		return false, true
	case keymap.ActionPreviewHalfPageDown, keymap.ActionPreviewHalfPageUp:
		_, ch, _ := h.fullscreenFilePreviewScrollMetrics()
		step := max(1, ch/2)
		if nextAction == keymap.ActionPreviewHalfPageUp {
			step = -step
		}
		h.fullscreenPreviewScrollBy(step)
		return false, true
	case keymap.ActionPreviewTop:
		h.fullscreenPreviewScrollTo(0)
		return false, true
	case keymap.ActionPreviewBottom:
		h.fullscreenPreviewScrollToEnd()
		return false, true
	default:
		return false, false
	}
}

// TryFilePreviewMenuAction dispatches actionID (one of the `:` preview-menu entries) through
// tryFilePreviewAction, the same path used by fullscreen preview's own direct keys. This is
// deliberately not the generic action dispatcher: that path targets the inactive-column preview
// for diff-hunk navigation and doesn't handle Reload/Search-start at all, which would silently
// misbehave for a menu scoped to the fullscreen view. Returns the quit signal for callers wired
// like a leader-menu onActivate callback.
func (h *Handler) TryFilePreviewMenuAction(actionID string) bool {
	quit, _ := h.tryFilePreviewAction(actionID)
	return quit
}

// handleFilePreviewScrollKey handles raw scroll keys (arrows, PgUp/PgDn, space, Home/End) for
// the fullscreen file preview. Returns true if the key was consumed, in which case the caller
// must return false immediately (these keys would otherwise resolve via nav.* actions and
// dispatch to the file list behind the fullscreen view).
func (h *Handler) handleFilePreviewScrollKey(event *tcell.EventKey) bool {
	_, ch, _ := h.fullscreenFilePreviewScrollMetrics()
	step := ch
	if step < 1 {
		step = 1
	}
	switch event.Key() {
	case tcell.KeyUp:
		h.fullscreenPreviewScrollBy(-1)
		return true
	case tcell.KeyDown:
		h.fullscreenPreviewScrollBy(1)
		return true
	case tcell.KeyPgUp:
		h.fullscreenPreviewScrollBy(-step)
		return true
	case tcell.KeyPgDn:
		h.fullscreenPreviewScrollBy(step)
		return true
	case tcell.KeyRune:
		if tcellshim.EventRune(event) == ' ' && event.Modifiers()&tcell.ModCtrl == 0 {
			h.fullscreenPreviewScrollBy(step)
			return true
		}
	case tcell.KeyHome:
		h.fullscreenPreviewScrollTo(0)
		return true
	case tcell.KeyEnd:
		h.fullscreenPreviewScrollToEnd()
		return true
	case tcell.KeyRight:
		// Default binding maps Right to nav.open-current; consume the unmodified arrow so chord
		// bindings (e.g. history forward) still resolve below when modifiers are set.
		if event.Modifiers() == tcell.ModNone {
			return true
		}
	}
	return false
}

// OpenFilePreviewFullscreen opens the full-screen file view (F3 / file.view) for the active selection.
// When the selected strip has keyboard focus, the highlighted strip row is the target
// (same resolution as quick view / EditActiveFile).
func (h *Handler) OpenFilePreviewFullscreen() {
	if !h.model.FileListFocused() {
		return
	}
	if h.model.Menu.Open || h.model.ModalDialogOpen() {
		return
	}
	if h.host.InQuickFilterUI() {
		return
	}
	path, mode := h.quickViewWantEntry()
	if mode == quickViewWantDir {
		if dirPath, ok := h.activeDirRuleTarget(); ok {
			// ponytail: unlike quick view, fullscreen has no directory-overlay fallback. If
			// every matching rule declines, this falls through into the internal preview path
			// below and errors reading the directory as a file (EISDIR) — shown as a plain
			// error message in the pane. Add a proper fallback if that proves annoying in practice.
			if err := h.OpenFullscreenFilePreviewAt(dirPath, true); err != nil {
				h.host.SetTransientMessage("View: "+err.Error(), ui.MessageUrgencyWarn)
			}
			return
		}
		h.host.SetTransientMessage("View: select a file", ui.MessageUrgencyWarn)
		return
	}
	if mode != quickViewWantFile && mode != quickViewWantEmpty {
		h.host.SetTransientMessage("View: select a file", ui.MessageUrgencyWarn)
		return
	}
	if msg := panel.GhostRefusal(h.host.FocusedPanel().GhostSources(path)); msg != "" {
		h.host.SetTransientMessage(msg, ui.MessageUrgencyWarn)
		return
	}
	if err := h.OpenFullscreenFilePreviewAt(path, false); err != nil {
		h.host.SetTransientMessage("View: "+err.Error(), ui.MessageUrgencyWarn)
	}
}

// OpenFullscreenFilePreviewAt opens the full-screen file view for path. isDir is the caller's
// already-known answer to "is this a directory" (a browser F3 on a highlighted directory, vs.
// every other caller passing a regular file) — this function does not stat path itself. Whether
// path is actually previewable as text is checked asynchronously (see dispatchFilePreviewCheck
// below): a binary/unreadable file still opens the view, showing the reason in the pane instead
// of blocking the caller on a synchronous stat+open+read. A fileindex path shows its file on disk
// and stays what a delete from the view acts on (previewpanel.State.ListedPath).
func (h *Handler) OpenFullscreenFilePreviewAt(path string, isDir bool) error {
	indexPath := ""
	if _, _, ok := pathloc.CutIndexPrefix(path); ok {
		indexPath = path
	}
	path = pathloc.DiskPath(path)
	w, ht := h.screen.Size()
	lay := h.host.LayoutForTerminalSize(w, ht)
	if lay.TooSmall {
		return fmt.Errorf("terminal too small")
	}
	union := ui.MergeTwinPanelRects(lay.Primary, lay.Secondary, h.host.EffectivePaneSplitOrientation())
	panelPath := pathloc.Dir(path)
	if active := h.host.FocusedPanel(); active != nil && active.PathString() != "" {
		panelPath = previewWorkDir(active)
	}
	if isDir {
		// So a rule command like "eza --tree ." works without needing %f.
		panelPath = path
	}
	titleBase := filepath.Base(path)
	h.captureFilePreviewHold(previewTargetFullscreen)
	h.model.FilePreviewThemePicker = dialog.FilePreviewThemePickerState{}
	h.model.FullscreenFilePreviewRaw = false
	h.model.FullscreenFilePreviewRawFromDiff = false
	h.rawToggleScroll = nil
	if h.model.ViewMode != ui.ViewFilePreview {
		h.fullscreenReturnView, h.fullscreenReturnMenus = h.model.ViewMode, h.model.MenuDefinitions
	}
	h.model.ViewMode = ui.ViewFilePreview
	h.clearFilePreviewSearchField()
	h.model.Menu.Open = false
	h.model.Menu.PulldownOpen = false
	h.model.MenuDefinitions = h.host.BrowserMenuDefinitions()
	h.model.Menu.ActiveMenu = menu.DefaultIndex()
	h.patchFullscreenFilePreview(func(st *ui.FilePreviewState) {
		st.Open = true
		st.Phase = ui.FilePreviewPhasePending
		st.Path = path
		st.IndexPath = indexPath
		st.TitleBase = titleBase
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
		// Keep ImagePayload* until the new encode finishes (stale-while-revalidate).
		st.CancelSearch()
	})
	tw, contentH, layOK := h.fullscreenFilePreviewLayoutMetrics()
	if !layOK {
		tw = union.Width - 1
		if tw < 1 {
			tw = 1
		}
		contentH = union.Height - 1
		if contentH < 0 {
			contentH = 0
		}
	}
	ctx, gen := h.beginPreviewRun(previewTargetFullscreen)
	h.postRenderWake()
	req := h.previewRequest(path, tw, contentH, panelPath, h.model.PanelsChromeBlocked(), h.gitStatusForPath(path), previewTargetFullscreen, isDir)
	if isDir {
		go h.runPreview(ctx, req, previewTargetFullscreen, gen)
		return nil
	}
	go h.dispatchFilePreviewCheck(ctx, path, req, previewTargetFullscreen, gen,
		"View: not a text file", "View: not a file", h.patchFullscreenPreviewMessage)
	return nil
}

// patchFullscreenPreviewMessage sets the fullscreen preview to a terminal "done" state showing
// msg in place of file content — used by dispatchFilePreviewCheck when path turns out not to be
// previewable as text. Clears the same body/image fields as applyPreviewResult's ErrorMsg branch;
// unlike quick view's patchColumnPreviewMessage it leaves Path alone, since the fullscreen state
// already has Path/TitleBase set from the pending placeholder OpenFullscreenFilePreviewAt painted.
func (h *Handler) patchFullscreenPreviewMessage(titleBase, msg string) {
	h.patchFullscreenFilePreview(func(st *ui.FilePreviewState) {
		st.Phase = ui.FilePreviewPhaseDone
		if titleBase != "" {
			st.TitleBase = titleBase
		}
		st.ErrorMsg = msg
		st.ExitCode = 0
		st.CombinedText = ""
		st.SetHighlightedCells(nil)
		st.IsDiff = false
		st.IsMarkdown = false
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
	})
	h.postRenderWake()
	h.postPreviewClamp(previewTargetFullscreen)
}
