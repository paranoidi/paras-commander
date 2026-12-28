package dialog

import (
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// FilterDialogView is the Filter dialog's widget spec; the layout and the shared body come from
// patternSpec (the Select group dialog's twin, GroupSelectView). The layout picks the width at
// which the live preview still fits beside the Pattern label, the theme supplies its icons.
func FilterDialogView(s FilterDialogState, layout Layout, styles *theme.Theme) dlg.Spec {
	hint := filterPatternHintText(s)
	return patternSpec(patternView{
		Title: "Filter", LayoutWidth: layout.Width, MarkerWidth: dlg.MarkerWidth(styles),
		Mode: s.PatternMode, Types: s.Types, Scope: s.Scope, CaseSensitive: s.CaseSensitive,
		ShowScope: FilterShowsScope(s), ShowInvert: true, Invert: s.Invert, ShowClear: s.FilterActive,
		ShowDirOnly: FilterShowsScope(s), DirOnly: s.DirOnly, TreeLeaves: s.TreeLeaves,
		MetaCount: s.MetaColumnCount, IncludeMeta: s.IncludeMetaColumns, OnlyMeta: s.OnlyMetaColumns,
		Text: s.Text, Cursor: s.TextCursor, Scroll: s.TextScroll, Placeholder: s.PrefillPending,
		Invalid: filterPatternInvalid(s), Hint: hint,
		ScopeCount: scopeCountText(s.PreviewShow && FilterShowsScope(s), s.Preview, styles),
		Preview:    patternPreviewText(s.PreviewShow && !FilterShowsScope(s), s.Preview.Files, 0, styles),
	})
}

// toggles exposes the shared option fields to patternToggles.
func (s *FilterDialogState) toggles() patternToggles {
	return patternToggles{
		Mode: &s.PatternMode, Types: &s.Types, Scope: &s.Scope, Case: &s.CaseSensitive,
		Invert: &s.Invert, IncludeMeta: &s.IncludeMetaColumns, OnlyMeta: &s.OnlyMetaColumns,
		DirOnly: &s.DirOnly, TreeLeaves: &s.TreeLeaves,
	}
}

// Apply folds an activation from dlg.HandleKey into the state: a radio selects its
// pattern mode, a checkbox toggles. It reports whether anything changed (the caller then
// recomputes the live preview). OK, Cancel and the pattern input are the caller's.
func (s *FilterDialogState) Apply(ev dlg.Event) bool { return s.toggles().apply(ev.ID) }
