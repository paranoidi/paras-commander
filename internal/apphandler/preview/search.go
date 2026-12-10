package preview

import (
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/geom"
)

// startFilePreviewSearch begins an incremental "/" search in the fullscreen preview.
func (h *Handler) startFilePreviewSearch() {
	if !h.model.FullscreenFilePreview.Open {
		return
	}
	if h.model.FullscreenFilePreview.ImagePayload != "" {
		return
	}
	h.clearFilePreviewSearchField()
	h.patchFullscreenFilePreview(func(st *ui.FilePreviewState) {
		st.StartSearch()
		st.Search.MatchStyle = h.host.Styles().FuzzyHighlight
		st.Search.CurrentStyle = h.host.Styles().FuzzyHighlightCursor
	})
}

func (h *Handler) clearFilePreviewSearchField() {
	h.mu.Lock()
	h.model.FullscreenFilePreviewSearchField = dialog.FileDialogField{}
	h.mu.Unlock()
}

func (h *Handler) applyFilePreviewSearchFieldEdit(field dialog.FileDialogField) {
	h.mu.Lock()
	h.model.FullscreenFilePreviewSearchField = field
	query := field.Value
	h.mu.Unlock()
	h.patchFullscreenFilePreview(func(st *ui.FilePreviewState) {
		st.Search.Query = query
		st.RecomputeSearch()
	})
	h.mu.RLock()
	current := h.model.FullscreenFilePreview.Search.Current
	h.mu.RUnlock()
	h.scrollFilePreviewToSearchMatch(current)
}

// handleFilePreviewSearchTypingKey captures keystrokes while a preview search query is
// being edited (Search.Editing). All runes, including ones that would otherwise be bound
// to actions like "n"/"N", are literal query text here.
func (h *Handler) handleFilePreviewSearchTypingKey(event *tcell.EventKey) (quit bool) {
	if h.handleFilePreviewSearchNavKey(event) {
		return false
	}
	switch event.Key() {
	case tcell.KeyEsc:
		h.clearFilePreviewSearchField()
		h.patchFullscreenFilePreview(func(st *ui.FilePreviewState) { st.CancelSearch() })
		return false
	case tcell.KeyEnter:
		h.mu.RLock()
		query := h.model.FullscreenFilePreviewSearchField.Value
		h.mu.RUnlock()
		h.clearFilePreviewSearchField()
		h.patchFullscreenFilePreview(func(st *ui.FilePreviewState) {
			st.Search.Query = query
			st.AcceptSearch()
		})
		return false
	}

	h.mu.RLock()
	field := h.model.FullscreenFilePreviewSearchField
	h.mu.RUnlock()

	if h.host.HandleFileDialogFieldKey(event, &field, func() {
		h.applyFilePreviewSearchFieldEdit(field)
	}) {
		return false
	}
	return false
}

// filePreviewSearchNav moves to the next (dir>0) or previous (dir<0) search match and scrolls the
// preview to reveal it. At the first/last match it stays put and shows a warning toast; that still
// counts as handled. A held key repeats the boundary hit: the toast is shown once per press, where
// a press is a boundary hit in the same direction less than MediaPreviewDebounceMS (calibrated
// from the worst key-repeat delay) after the previous one. Terminals report no key release. It reports false only when there is no active search or no matches.
func (h *Handler) filePreviewSearchNav(dir int) bool {
	h.mu.RLock()
	st := h.model.FullscreenFilePreview
	h.mu.RUnlock()
	if !st.Search.Active || len(st.Search.Matches) == 0 {
		return false
	}
	next := st.Search.Current + dir
	if next < 0 || next >= len(st.Search.Matches) {
		now := time.Now()
		held := dir == h.searchEdgeDir && now.Sub(h.searchEdgeAt) < h.debounceDelay(true)
		h.searchEdgeDir, h.searchEdgeAt = dir, now
		if held {
			return true
		}
		msg := "Search: no more matches below"
		if dir < 0 {
			msg = "Search: no more matches above"
		}
		h.host.SetTransientMessage(msg, ui.MessageUrgencyWarn)
		return true
	}
	h.searchEdgeDir = 0
	h.patchFullscreenFilePreview(func(fp *ui.FilePreviewState) { fp.Search.Current = next })
	h.scrollFilePreviewToSearchMatch(next)
	return true
}

// handleFilePreviewSearchNavKey jumps between matches for [preview_search] chords while the query
// is being typed. It reports false when the key isn't bound there or the query has no matches, so
// the key falls through to line editing in the search field.
func (h *Handler) handleFilePreviewSearchNavKey(event *tcell.EventKey) bool {
	id, _ := h.keysFilePreviewSearch.Lookup(event)
	switch id {
	case keymap.ActionPreviewSearchNext:
		return h.filePreviewSearchNav(1)
	case keymap.ActionPreviewSearchPrev:
		return h.filePreviewSearchNav(-1)
	}
	return false
}

// scrollFilePreviewToSearchMatch scrolls the fullscreen preview so search match idx is centered
// in the viewport when possible (clamped at the start/end of the file).
func (h *Handler) scrollFilePreviewToSearchMatch(idx int) {
	h.mu.RLock()
	st := h.model.FullscreenFilePreview
	h.mu.RUnlock()
	if idx < 0 || idx >= len(st.Search.Matches) {
		return
	}
	tw, ch, lc := h.fullscreenFilePreviewScrollMetrics()
	if tw < 1 || ch < 1 {
		return
	}
	matchLine := st.SourceLineToScrollOffset(st.Search.Matches[idx].Line, tw, tcell.StyleDefault)
	offset := geom.ScrollOffset(matchLine, ch, lc)
	h.hunkScrollTo(previewTargetFullscreen, offset)
}
