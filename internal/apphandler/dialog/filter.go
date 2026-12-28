package dialog

import (
	"fmt"
	"path"

	comparepkg "github.com/paranoidi/paras-commander/internal/compare"
	"github.com/paranoidi/paras-commander/internal/filterpattern"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/scrollquery"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// OpenFilterDialog opens the Filter modal. With a filter from this dialog still active on the
// target it opens with that filter's settings; otherwise with a ghost "*.ext" pattern from the
// cursor row (empty when it has none). The target is the active panel, or the Compare / Find
// duplicates rows when that view is showing.
func (h *Handler) OpenFilterDialog() {
	metaCount := len(h.model.PanelMetaResults(h.model.FocusedPanelID()))
	target := dialog.FilterTargetPanel
	switch {
	case h.model.EmbeddedPanelFocused():
	case h.model.ViewMode == ui.ViewCompare:
		target = dialog.FilterTargetCompare
	case h.model.ViewMode == ui.ViewDedup:
		target = dialog.FilterTargetDedup
	}
	if target != dialog.FilterTargetPanel {
		metaCount = 0 // compare and dedup rows have no meta columns
	}
	h.model.FilterDialog = dialog.FilterDialogState{
		Open:               true,
		Target:             target,
		FilterActive:       h.targetHasFilter(target),
		PatternMode:        panel.GroupPatternSimple,
		Scope:              panel.ScopeBoth,
		MetaColumnCount:    metaCount,
		IncludeMetaColumns: metaCount > 0,
		Focus:              dialog.PatternInput,
	}
	if p, ok := h.activeFilterPattern(target); ok {
		if target == dialog.FilterTargetPanel {
			f := h.host.FocusedPanel().ActiveEntryFilter
			h.model.FilterDialog.DirOnly, h.model.FilterDialog.TreeLeaves = f.DirOnly, f.TreeLeaves
		}
		h.filterSavedBinding().load(p)
		return
	}
	if name, isDir, ok := h.host.FilterCursorEntry(target); ok {
		if ghost := dialog.GhostExtPattern(name, isDir); ghost != "" {
			fd := &h.model.FilterDialog
			fd.Text, fd.TextCursor, fd.PrefillPending = ghost, len([]rune(ghost)), true
		}
	}
}

// CloseFilterDialog closes the Filter modal without changing the panel's active filter.
func (h *Handler) CloseFilterDialog() {
	h.model.FilterDialog.Open = false
	h.model.FilterDialog.Text = ""
	h.model.FilterDialog.PrefillPending = false
	h.model.FilterDialog.PreviewShow = false
}

// updateFilterDialogPreview recomputes the Filter dialog's live match-count preview from the
// current pattern and options. No-op when the dialog is closed; hides the preview when the
// pattern is empty or fails to compile.
func (h *Handler) updateFilterDialogPreview() {
	fd := &h.model.FilterDialog
	if !fd.Open {
		fd.PreviewShow = false
		return
	}
	// The live preview counts every scope at once, so emptiness is judged at the Both scope.
	spec := h.filterSpecAt(panel.ScopeBoth)
	if spec.Empty() {
		fd.PreviewShow = false
		return
	}
	if fd.Target != dialog.FilterTargetPanel {
		var n int
		var err error
		if fd.Target == dialog.FilterTargetDedup {
			n, err = h.dedupMatchCount(spec)
		} else {
			n, err = h.compareMatchCount(spec)
		}
		fd.PreviewShow = err == nil
		fd.Preview = dialog.ScopeCounts{Files: n}
		return
	}
	meta := ui.MetaMatchData(h.model.PanelMetaResults(h.model.FocusedPanelID()), fd.IncludeMetaColumns, fd.OnlyMetaColumns)
	counts, err := dialog.CountScopes(func(scope panel.PatternScope) (int, int, error) {
		return h.host.FocusedPanel().CountPatternMatches(h.filterSpecAt(scope), meta)
	})
	fd.Preview, fd.PreviewShow = counts, err == nil
}

// compareMatchCount counts the compare rows (after the category / empty-file filters) whose
// basename matches spec. Compare rows are all files.
func (h *Handler) compareMatchCount(spec panel.FilterSpec) (int, error) {
	match, err := spec.MatchFunc()
	if err != nil {
		return 0, err
	}
	v := h.model.CompareView
	return len(comparepkg.FilteredRows(h.model.CompareSnapshot, v.Filter, v.IgnoreEmpty, compareNameMatcher(match))), nil
}

func compareNameMatcher(match func(localfs.Entry, panel.GroupSelectMeta) bool) func(string) bool {
	return func(name string) bool { return match(localfs.Entry{Name: name}, panel.GroupSelectMeta{}) }
}

// dedupGroupFilter builds the Find duplicates predicate: a group is kept when any copy's
// basename matches spec, with Invert applied at group level (no copy matches).
func dedupGroupFilter(spec panel.FilterSpec) (func(comparepkg.DedupGroup) bool, error) {
	invert := spec.Invert
	spec.Invert = false
	match, err := spec.MatchFunc()
	if err != nil {
		return nil, err
	}
	name := compareNameMatcher(match)
	return func(g comparepkg.DedupGroup) bool {
		for _, f := range g.Files {
			if name(path.Base(f.Abs.String())) {
				return !invert
			}
		}
		return invert
	}, nil
}

// dedupMatchCount counts the files in the groups the view would show under spec.
func (h *Handler) dedupMatchCount(spec panel.FilterSpec) (int, error) {
	fn, err := dedupGroupFilter(spec)
	if err != nil {
		return 0, err
	}
	view := h.model.DedupView
	view.GroupFilter = fn
	view.Cache = nil // a probe copy: its filter must not reach the shared cache
	n := 0
	for _, g := range ui.DedupActiveGroups(h.model.DedupSnapshot, view) {
		n += len(g.Files)
	}
	return n, nil
}

// executeDedupFilterDialog applies the dialog to the Find duplicates groups; an empty spec
// clears the filter.
func (h *Handler) executeDedupFilterDialog(spec panel.FilterSpec) {
	if spec.Empty() {
		h.removeTargetFilter()
		h.CloseFilterDialog()
		return
	}
	fn, err := dedupGroupFilter(spec)
	if err != nil {
		h.host.SetTransientMessage(err.Error(), ui.MessageUrgencyCritical)
		return
	}
	n, _ := h.dedupMatchCount(spec)
	h.dedup.SetGroupFilter(fn, spec.Label())
	h.dedupFilter = h.model.FilterDialog.SavedPattern("", "")
	h.CloseFilterDialog()
	if n == 0 {
		h.host.SetTransientMessage("No matches", ui.MessageUrgencyWarn)
		return
	}
	h.host.SetTransientMessage(fmt.Sprintf("Filtered: %d files", n), ui.MessageUrgencyInfo)
}

// executeCompareFilterDialog applies the dialog to the Compare view's rows; an empty spec clears
// the name filter.
func (h *Handler) executeCompareFilterDialog(spec panel.FilterSpec) {
	v := &h.model.CompareView
	if spec.Empty() {
		h.removeTargetFilter()
		h.CloseFilterDialog()
		return
	}
	match, err := spec.MatchFunc()
	if err != nil {
		h.host.SetTransientMessage(err.Error(), ui.MessageUrgencyCritical)
		return
	}
	n, _ := h.compareMatchCount(spec)
	v.NameFilter, v.NameFilterLabel = compareNameMatcher(match), spec.Label()
	v.Selected, v.ListScroll = 0, 0
	h.compareFilter = h.model.FilterDialog.SavedPattern("", "")
	h.CloseFilterDialog()
	if n == 0 {
		h.host.SetTransientMessage("No matches", ui.MessageUrgencyWarn)
		return
	}
	h.host.SetTransientMessage(fmt.Sprintf("Filtered: %d files", n), ui.MessageUrgencyInfo)
}

// filterSpec builds the panel.FilterSpec for the dialog's current state. Where the scope row is
// hidden (Compare / dedup rows are all files) the scope is the default, Both.
func (h *Handler) filterSpec() panel.FilterSpec { return h.filterSpecAt(h.model.FilterDialog.Scope) }

// filterSpecAt is filterSpec for scope instead of the dialog's own (ignored where the dialog has
// no scope radios), used to count every scope for the live preview.
func (h *Handler) filterSpecAt(scope panel.PatternScope) panel.FilterSpec {
	fd := &h.model.FilterDialog
	spec := panel.FilterSpec{
		Pattern: fd.Text, Mode: fd.PatternMode, CaseSensitive: fd.CaseSensitive, Invert: fd.Invert,
	}
	if dialog.FilterShowsScope(*fd) {
		spec.Scope = scope
		spec.DirOnly, spec.TreeLeaves = fd.DirOnly, fd.DirOnly && fd.TreeLeaves
	}
	spec.Types, spec.TypeLabel = dialog.FilterTypesRegexp(spec.Scope, fd.Types, h.host.Config().Filter.Types)
	return spec
}

// FilterDialogView is the Filter dialog's widget spec for the current terminal size.
func (h *Handler) FilterDialogView() dlg.Spec {
	termW, termH := h.screen.Size()
	return dialog.FilterDialogView(h.model.FilterDialog, dialog.Layout{Width: termW, Height: termH}, h.host.Styles())
}

func (h *Handler) filterDialogQueryWidth() int {
	termW, termH := h.screen.Size()
	return max(dlg.InputTextWidth(termW, termH, h.FilterDialogView(), dialog.PatternInput), 1)
}

// tryRejectFilterDialogOK reports whether OK should be rejected because the (non-empty) pattern
// fails to compile, showing a transient error message when so.
func (h *Handler) tryRejectFilterDialogOK() bool {
	fd := &h.model.FilterDialog
	if fd.Text == "" {
		return false
	}
	_, err := panel.NewGroupMatcher(fd.Text, fd.PatternMode, fd.CaseSensitive)
	if err == nil {
		return false
	}
	h.host.SetTransientMessage(err.Error(), ui.MessageUrgencyCritical)
	return true
}

// executeFilterDialog applies the Filter dialog's OK action. An empty pattern clears the
// active filter (like the "Clear filter" button); a non-empty pattern installs a
// panel.PatternFilter, replacing whatever filter (e.g. a git-status filter) was active before.
func (h *Handler) executeFilterDialog() {
	fd := &h.model.FilterDialog
	spec := h.filterSpec()
	if !spec.Empty() {
		if h.tryRejectFilterDialogOK() {
			return
		}
		recordPatternHistory(h.filterSavedBinding())
	}
	switch fd.Target {
	case dialog.FilterTargetCompare:
		h.executeCompareFilterDialog(spec)
		return
	case dialog.FilterTargetDedup:
		h.executeDedupFilterDialog(spec)
		return
	}
	p := h.host.FocusedPanel()
	panelID := h.model.FocusedPanelID()
	if spec.Empty() {
		h.removeTargetFilter()
		h.CloseFilterDialog()
		return
	}
	var metaFn func() panel.GroupSelectMeta
	if fd.IncludeMetaColumns {
		only := fd.OnlyMetaColumns
		// Closure re-reads live MetaResults on every filter rebuild rather than snapshotting: meta
		// results arrive asynchronously and the underlying maps are replaced on a directory change.
		metaFn = func() panel.GroupSelectMeta {
			return ui.MetaMatchData(h.model.PanelMetaResults(panelID), true, only)
		}
	}
	filter, err := panel.PatternFilter(spec, metaFn)
	if err != nil {
		h.host.SetTransientMessage(err.Error(), ui.MessageUrgencyCritical)
		return
	}
	meta := ui.MetaMatchData(h.model.PanelMetaResults(panelID), fd.IncludeMetaColumns, fd.OnlyMetaColumns)
	files, dirs, _ := p.CountPatternMatches(spec, meta)
	filter.Source = fd.SavedPattern("", "")
	p.SetEntryFilter(filter)
	h.CloseFilterDialog()
	if files == 0 && dirs == 0 {
		h.host.SetTransientMessage("No matches", ui.MessageUrgencyWarn)
		return
	}
	h.host.SetTransientMessage(fmt.Sprintf("Filtered: %d files, %d folders", files, dirs), ui.MessageUrgencyInfo)
}

// confirmFilterDialogFromInput applies the pattern row then runs OK (Enter / Alt+O).
func (h *Handler) confirmFilterDialogFromInput() {
	fd := &h.model.FilterDialog
	if fd.Focus == dialog.PatternInput {
		e := scrollquery.NewEdit(&fd.Text, &fd.TextCursor, &fd.TextScroll, h.filterDialogQueryWidth(), nil)
		e.Apply()
	}
	if h.tryRejectFilterDialogOK() {
		return
	}
	h.executeFilterDialog()
}

// FilterPatternKeys binds the Filter dialog's main screen to the shared pattern dialog handling.
func (h *Handler) FilterPatternKeys() PatternKeys {
	fd := &h.model.FilterDialog
	return PatternKeys{
		Spec: h.FilterDialogView(), Focus: &fd.Focus,
		Text: &fd.Text, Cursor: &fd.TextCursor, Scroll: &fd.TextScroll, QueryWidth: h.filterDialogQueryWidth,
		Keys: h.keysDialogInput, OnEdit: h.updateFilterDialogPreview,
		PrefillPending: &fd.PrefillPending,
		Confirm:        h.confirmFilterDialogFromInput, Cancel: h.CloseFilterDialog, Clear: h.ClearFilterDialog,
		Apply: func(ev dlg.Event) {
			if fd.Apply(ev) {
				h.updateFilterDialogPreview()
			}
		},
	}
}

// activeFilterPattern returns the settings of the filter this dialog applied to target, while that
// filter is still active (not cleared, reset by a rescan or replaced, e.g. by a git filter).
func (h *Handler) activeFilterPattern(target dialog.FilterTarget) (filterpattern.Pattern, bool) {
	switch target {
	case dialog.FilterTargetCompare:
		return h.compareFilter, h.targetHasFilter(target)
	case dialog.FilterTargetDedup:
		return h.dedupFilter, h.targetHasFilter(target)
	}
	f := h.host.FocusedPanel().ActiveEntryFilter
	if f == nil {
		return filterpattern.Pattern{}, false
	}
	p, ok := f.Source.(filterpattern.Pattern)
	return p, ok
}

// targetHasFilter reports whether target has a filter the Clear button would remove.
func (h *Handler) targetHasFilter(target dialog.FilterTarget) bool {
	switch target {
	case dialog.FilterTargetCompare:
		return h.model.CompareView.NameFilter != nil
	case dialog.FilterTargetDedup:
		return h.model.DedupView.GroupFilter != nil
	}
	return h.host.FocusedPanel().ActiveEntryFilter != nil
}

// removeTargetFilter removes the filter in effect on the dialog's target: the panel's entry filter
// (whichever kind; a panel-wide one takes over from a directory's own), or the Compare / Find duplicates name filter.
func (h *Handler) removeTargetFilter() {
	switch h.model.FilterDialog.Target {
	case dialog.FilterTargetCompare:
		v := &h.model.CompareView
		v.NameFilter, v.NameFilterLabel = nil, ""
	case dialog.FilterTargetDedup:
		h.dedup.SetGroupFilter(nil, "")
	default:
		h.host.FocusedPanel().SetEntryFilter(nil)
	}
}

// ClearFilterDialog is the Clear button: it removes the target's filter and closes the dialog.
func (h *Handler) ClearFilterDialog() {
	h.removeTargetFilter()
	h.CloseFilterDialog()
	h.host.SetTransientMessage("Filter cleared", ui.MessageUrgencyInfo)
}
