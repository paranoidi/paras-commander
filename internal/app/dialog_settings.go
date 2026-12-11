package app

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"
	dialogctrl "github.com/paranoidi/paras-commander/internal/apphandler/dialog"
	findctrl "github.com/paranoidi/paras-commander/internal/apphandler/find"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/panelcarousel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/scrollquery"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
	"github.com/paranoidi/paras-commander/internal/uiscrollbar"
)

// Sort dialog handlers

func (a *App) openSortDialog() {
	a.openSortDialogForPanel(a.focusedPanelID())
}

func (a *App) openSortDialogForPanel(panelID int) {
	target := a.panelByID(panelID)
	cols := a.model.PanelMetaResults(panelID)
	n := min(len(cols), len(panel.SortDialogRadios()))
	metaRadios := make([]dialog.SortDialogMetaRadio, n)
	metaNames := make([]string, n)
	for i := 0; i < n; i++ {
		metaRadios[i] = dialog.SortDialogMetaRadio{Title: cols[i].ColumnTitle, Name: cols[i].EntryName}
		metaNames[i] = cols[i].EntryName
	}
	sortMode := target.Sort.Mode
	metaColumn := target.Sort.MetaColumn
	if sortMode == panel.SortMeta && !slices.Contains(metaNames, metaColumn) {
		// The panel's current meta sort column isn't among the (capped) dialog list — fall
		// back to Name rather than show a radio selection with nothing checked.
		sortMode = panel.SortName
		metaColumn = ""
	}
	a.model.SortDialog = dialog.SortDialogState{
		Open:                  true,
		SortMode:              sortMode,
		SortReverse:           target.Sort.Reverse,
		DirectoriesFirst:      target.Sort.DirectoriesFirst,
		DiskUsageIdleSizeSort: target.Sort.DiskUsageIdleSizeSort,
		MetaRadios:            metaRadios,
		MetaColumn:            metaColumn,
		PanelID:               panelID,
	}
}

func (a *App) closeSortDialog() {
	a.model.SortDialog.Open = false
}

func (a *App) applySortDialog() {
	a.applyPanelSort(a.model.SortDialog.PanelID, panel.SortState{
		Mode:                  a.model.SortDialog.SortMode,
		Reverse:               a.model.SortDialog.SortReverse,
		DirectoriesFirst:      a.model.SortDialog.DirectoriesFirst,
		DiskUsageIdleSizeSort: a.model.SortDialog.DiskUsageIdleSizeSort,
		MetaColumn:            a.model.SortDialog.MetaColumn,
	})
	a.closeSortDialog()
}

// applyPanelSort is the one entry point that applies an explicit sort to a panel (the sort
// dialog and header column clicks).
func (a *App) applyPanelSort(panelID int, sort panel.SortState) {
	target := a.panelByID(panelID)
	target.ApplySortFromDialog(sort, a.panelViewportRows(panelID))
	// An explicit apply always sorts immediately; any meta idle-resort timer left over from
	// before this apply (same or different column, resolved or not) is now stale.
	a.invalidateMetaIdleSortPanel(panelID)
	a.setTransientMessage(fmt.Sprintf("Sort: %s", target.Sort.Mode.String()), ui.MessageUrgencyInfo)
}

func (a *App) handleSortDialogKey(event *tcell.EventKey) {
	st := &a.model.SortDialog
	if ev, ok := dlg.HandleKey(dialog.SortDialogView(*st), &st.Focus, event); ok {
		a.applySortDialogEvent(ev)
	}
}

// applySortDialogEvent acts on a widget event of the sort dialog (key or click).
func (a *App) applySortDialogEvent(ev dlg.Event) {
	st := &a.model.SortDialog
	switch ev.ID {
	case dlg.OK:
		a.applySortDialog()
	case dlg.Cancel:
		a.closeSortDialog()
	default:
		st.Apply(ev)
	}
}

func (a *App) openConfigDialog() {
	a.clearTransientMessage()
	sm, _ := panel.ParseScrollMode(a.config.UI.Scroll.Mode)
	sb, _ := uiscrollbar.ParseStyle(a.config.UI.Scroll.Scrollbar)
	a.model.ConfigDialog = dialog.ConfigDialogState{
		Open:                     true,
		UseNerdfontIcons:         a.config.UI.UseNerdfontIcons,
		ZoomActivePanel:          a.config.UI.Zoom.ActivePanel,
		PaneSplitStacked:         a.config.UI.Zoom.Orientation == config.PaneSplitStacked,
		ScrollMode:               panel.EffectiveScrollMode(sm),
		PanelScrollbar:           uiscrollbar.EffectiveStyle(sb),
		PanelScrollbarInactive:   a.config.UI.Scroll.ScrollbarInactive,
		Mouse:                    a.config.UI.Mouse,
		PanelEntryCounts:         a.config.UI.PanelEntryCounts,
		QuickFilterHideUnmatched: a.config.Filter.HideUnmatched,
		PreferFunctionKeys:       a.config.UI.PreferFunctionKeys,
	}
	def := config.DefaultCarouselSplit()
	for i := range a.model.ConfigDialog.Split {
		v := a.config.Carousel.Split[i]
		a.model.ConfigDialog.Split[i] = dialog.FileDialogField{Value: v, Prefill: def[i], Cursor: utf8.RuneCountInString(v)}
	}
}

// setPreferFunctionKeys applies [ui].prefer_function_keys to every key hint now (the footer reads
// the flag on each render; the browser's pulldown labels are resolved once, so they are rebuilt).
// The caller persists it.
func (a *App) setPreferFunctionKeys(on bool) {
	a.config.UI.PreferFunctionKeys = on
	keymap.SetPreferFunctionKeys(on)
	if a.model.ViewMode == ui.ViewBrowser {
		a.model.MenuDefinitions = a.browserMenuDefinitions()
	}
}

func (a *App) closeConfigDialog() {
	a.model.ConfigDialog.Open = false
}

func (a *App) applyConfigDialog() {
	split := make([]string, len(a.model.ConfigDialog.Split))
	for i, f := range a.model.ConfigDialog.Split {
		split[i] = strings.TrimSpace(f.Value)
	}
	if _, err := panelcarousel.ParseLayout(split, a.config.Carousel.ShowSize); err != nil {
		for i, tok := range split {
			if !panelcarousel.ValidSplitToken(tok, i) {
				a.model.ConfigDialog.Focus = dialog.ConfigSplitID(i)
				break
			}
		}
		a.setErrorMessage("Carousel split", err)
		return
	}
	a.zoomActivePanelOverride = nil
	a.paneSplitOrientationOverride = nil
	val := a.model.ConfigDialog.UseNerdfontIcons
	zoom := a.model.ConfigDialog.ZoomActivePanel
	paneSplit := config.PaneSplitSideBySide
	if a.model.ConfigDialog.PaneSplitStacked {
		paneSplit = config.PaneSplitStacked
	}
	scrollMode := panel.ScrollModeTOMLValue(a.model.ConfigDialog.ScrollMode)
	sb := uiscrollbar.TOMLValue(a.model.ConfigDialog.PanelScrollbar)
	a.config.UI.UseNerdfontIcons = val
	a.setStyles(&a.styles)
	a.config.UI.Zoom.ActivePanel = zoom
	a.config.UI.Zoom.Orientation = paneSplit
	a.config.UI.Scroll.Mode = scrollMode
	a.config.UI.Scroll.Scrollbar = sb
	a.config.UI.Mouse = a.model.ConfigDialog.Mouse
	a.config.UI.PanelEntryCounts = a.model.ConfigDialog.PanelEntryCounts
	a.model.PanelEntryCounts = a.config.UI.PanelEntryCounts
	a.config.Filter.HideUnmatched = a.model.ConfigDialog.QuickFilterHideUnmatched
	a.applyMouseConfig()
	a.setPreferFunctionKeys(a.model.ConfigDialog.PreferFunctionKeys)
	a.config.Carousel.Split = split
	a.model.CarouselLayout = carouselLayoutFromConfig(a.config.Carousel)
	a.model.UseNerdfontIcons = val
	a.model.PanelScrollbar = uiscrollbar.EffectiveStyle(a.model.ConfigDialog.PanelScrollbar)
	a.syncScrollFromConfig()
	a.closeConfigDialog()
	msg := "Configuration saved"
	patch := map[string]any{
		"ui": map[string]any{
			"use_nerdfont_icons":   val,
			"mouse":                a.config.UI.Mouse,
			"panel_entry_counts":   a.config.UI.PanelEntryCounts,
			"prefer_function_keys": a.config.UI.PreferFunctionKeys,
			"zoom": map[string]any{
				"active_panel": zoom,
				"orientation":  paneSplit,
			},
			"scroll": map[string]any{
				"mode":      scrollMode,
				"scrollbar": sb,
			},
		},
		"filter":   map[string]any{"hide_unmatched": a.config.Filter.HideUnmatched},
		"carousel": map[string]any{"split": split},
	}
	if err := a.persistPartial(patch); err != nil {
		msg = fmt.Sprintf("Configuration saved (could not write config: %v)", err)
	}
	a.setTransientMessage(msg, ui.MessageUrgencyInfo)
	a.ensurePanelsVisible()
}

// configDialogScreen is the Configuration dialog's screen on top.
func (a *App) configDialogScreen() dialog.DialogScreen {
	return a.model.ConfigDialog.Screen()
}

func (a *App) handleConfigDialogKey(event *tcell.EventKey) {
	st := &a.model.ConfigDialog
	confirm := st.EditStubConfirm || st.ResetDefaultsConfirm
	if !confirm && a.keys.ConfigDialog != nil {
		if id, ok := a.keys.ConfigDialog.Lookup(event); ok && id == keymap.ActionEditConfig {
			a.editConfigTOMLFromDialog()
			return
		}
	}
	if !confirm && event.Key() == tcell.KeyF8 && a.configFileExists() {
		st.ResetDefaultsConfirm = true
		st.ResetDefaultsConfirmFocus = dialog.ConfigConfirmYes
		return
	}
	s := a.configDialogScreen()
	if ev, handled := dlg.HandleKey(s.Spec, s.Focus, event); handled {
		a.applyConfigDialogEvent(ev)
		return
	}
	if confirm {
		return
	}
	// The engine declined: text keys go to the focused carousel split input.
	if i, ok := dialog.ConfigSplitIndex(dlg.Focused(s.Spec, st.Focus)); ok {
		dialog.HandleFileDialogFieldKey(event, &st.Split[i], a.keys.DialogInput, nil)
	}
}

// applyConfigDialogEvent acts on a widget event of the Configuration dialog (key or click),
// including its Yes/No sub-confirms.
func (a *App) applyConfigDialogEvent(ev dlg.Event) {
	st := &a.model.ConfigDialog
	switch {
	case st.EditStubConfirm:
		a.applyConfigEditStubConfirmEvent(ev)
	case st.ResetDefaultsConfirm:
		a.applyConfigResetDefaultsConfirmEvent(ev)
	case ev.Kind == dlg.EventCaret:
		if i, ok := dialog.ConfigSplitIndex(ev.ID); ok {
			st.Split[i].SetCursor(ev.Index)
		}
	case ev.ID == dlg.OK:
		a.applyConfigDialog()
	case ev.ID == dlg.Cancel:
		a.closeConfigDialog()
	case ev.ID != "":
		if _, isInput := dialog.ConfigSplitIndex(ev.ID); isInput {
			a.applyConfigDialog() // Enter in a split input confirms
		} else {
			st.Apply(ev)
		}
	}
}

func (a *App) applyConfigEditStubConfirmEvent(ev dlg.Event) {
	st := &a.model.ConfigDialog
	if ev.ID == "" {
		return
	}
	st.EditStubConfirm = false
	if ev.ID == dialog.ConfigConfirmYes {
		a.createAndEditConfigStub()
	}
}

func (a *App) applyConfigResetDefaultsConfirmEvent(ev dlg.Event) {
	st := &a.model.ConfigDialog
	if ev.ID == "" {
		return
	}
	st.ResetDefaultsConfirm = false
	if ev.ID == dialog.ConfigConfirmYes {
		a.resetConfigToDefaults()
	}
}

// configFileExists reports whether config.toml currently exists on disk.
func (a *App) configFileExists() bool {
	if a.paths.ConfigFile == "" {
		return false
	}
	_, err := os.Stat(a.paths.ConfigFile)
	return err == nil
}

// resetConfigToDefaults deletes config.toml and reloads the (now default) configuration,
// then rebuilds the Configuration dialog to reflect it.
func (a *App) resetConfigToDefaults() {
	path := a.paths.ConfigFile
	if path == "" {
		a.setErrorMessage("Reset to defaults", fmt.Errorf("config.toml location is unknown"))
		return
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		a.setErrorMessage("Reset to defaults", err)
		return
	}
	cfg, err := config.LoadFromPaths(a.paths)
	if err != nil {
		a.openConfigDialog()
		a.setErrorMessage("Reset to defaults", err)
		return
	}
	restart := a.applyLoadedConfig(cfg)
	a.openConfigDialog()
	a.setReloadedMessage("Configuration reset to defaults", restart)
}

// editConfigTOMLFromDialog handles ui.edit-config in the Configuration dialog: opens config.toml in the
// external editor, or prompts to generate a default stub first when it doesn't exist yet.
func (a *App) editConfigTOMLFromDialog() {
	st := &a.model.ConfigDialog
	if !st.Open {
		return
	}
	path := a.paths.ConfigFile
	if path == "" {
		a.setErrorMessage("Edit config", fmt.Errorf("config.toml location is unknown"))
		return
	}
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			st.EditStubConfirm = true
			st.EditStubConfirmFocus = dialog.ConfigConfirmYes
			return
		}
		a.setErrorMessage("Edit config", err)
		return
	}
	a.openConfigTOMLInEditor(path)
}

// createAndEditConfigStub writes the default config.toml stub (creating the config directory
// if needed, e.g. on a first run) and opens it in the external editor.
func (a *App) createAndEditConfigStub() {
	path := a.paths.ConfigFile
	if err := os.MkdirAll(pathloc.Dir(path), 0o755); err != nil {
		a.setErrorMessage("Edit config", err)
		return
	}
	if err := config.WriteDefaultStub(path); err != nil {
		a.setErrorMessage("Edit config", err)
		return
	}
	a.openConfigTOMLInEditor(path)
}

// openConfigTOMLInEditor launches the external editor on config.toml, then reloads the config
// from disk and rebuilds the Configuration dialog so any manual edits take effect immediately.
func (a *App) openConfigTOMLInEditor(path string) {
	if err := a.openFileInExternalEditor(path); err != nil {
		a.setErrorMessage("Edit config", err)
		return
	}
	cfg, err := config.LoadFromPaths(a.paths)
	if err != nil {
		a.openConfigDialog()
		a.setErrorMessage("Edit config", err)
		return
	}
	restart := a.applyLoadedConfig(cfg)
	a.openConfigDialog()
	a.setReloadedMessage("config.toml reloaded", restart)
}

// Group selection dialog handlers

func (a *App) openGroupSelect(mode string, context string) {
	if context == "" {
		context = "panel"
	}
	metaCount := 0
	if context == "panel" {
		metaCount = len(a.model.PanelMetaResults(a.focusedPanelID()))
	}
	a.model.GroupSelect = dialog.GroupSelectState{
		Open:               true,
		Text:               "",
		Mode:               mode,
		Context:            context,
		PatternMode:        panel.GroupPatternSimple,
		Scope:              panel.ScopeBoth,
		CaseSensitive:      false,
		FullPath:           false,
		MetaColumnCount:    metaCount,
		IncludeMetaColumns: metaCount > 0,
		Focus:              dialog.PatternInput,
	}
	if name, isDir, ok := a.groupSelectCursorEntry(context); ok {
		if ghost := dialog.GhostExtPattern(name, isDir); ghost != "" {
			gs := &a.model.GroupSelect
			gs.Text, gs.TextCursor, gs.PrefillPending = ghost, len([]rune(ghost)), true
		}
	}
	a.groupSelectPreviewKey = groupSelectPreviewKey{}
}

// filterCursorEntry is the basename and kind of the row under the cursor of the Filter dialog's
// target: the active panel entry, the Compare row (focused column's side, else the other), or the
// focused Find duplicates pane row.
func (a *App) filterCursorEntry(target dialog.FilterTarget) (name string, isDir, ok bool) {
	switch target {
	case dialog.FilterTargetCompare:
		rows, sel := a.compareCtrl.FilteredRows(), a.model.CompareView.Selected
		if sel < 0 || sel >= len(rows) {
			return "", false, false
		}
		rel, other := rows[sel].PrimaryRel, rows[sel].SecondaryRel
		if a.model.CompareView.FocusColumn == ui.CompareColumnSecondary {
			rel, other = other, rel
		}
		if rel == "" {
			rel = other
		}
		return filepath.Base(rel), false, rel != ""
	case dialog.FilterTargetDedup:
		pane, rows := &a.model.DedupView.Main, a.model.DedupList
		if a.model.DedupView.FocusCopies {
			pane, rows = &a.model.DedupView.Copies, a.model.DedupCopiesList
		}
		if pane.Selected < 0 || pane.Selected >= len(rows) {
			return "", false, false
		}
		v := rows[pane.Selected].Value
		if v.Kind == ui.DedupRowDir {
			return path.Base(v.DirRel), true, true
		}
		return filepath.Base(v.File.Rel), false, true
	}
	return a.groupSelectCursorEntry("panel")
}

// groupSelectCursorEntry is the basename and kind of the entry under the cursor of the list the
// group select dialog acts on (context as in openGroupSelect); its extension seeds the ghost pattern.
func (a *App) groupSelectCursorEntry(context string) (name string, isDir, ok bool) {
	switch context {
	case "panel":
		if e, found := a.focusedPanel().CurrentEntry(); found {
			return e.Name, e.IsDir(), true
		}
	case "find":
		st := &a.model.FindDialog
		if st.Selected >= 0 && st.Selected < len(st.Ranked) {
			if e, found := st.FindEntryAt(st.Ranked[st.Selected]); found {
				return filepath.Base(e.AbsPath(st.RootPath)), e.IsDir, true
			}
		}
	case "index-find":
		st := &a.model.IndexFindDialog
		if st.Selected >= 0 && st.Selected < len(st.Results) {
			r := st.Results[st.Selected]
			return filepath.Base(r.Path), r.IsDir, true
		}
	case "dedup":
		return a.filterCursorEntry(dialog.FilterTargetDedup)
	case "output":
		st := &a.model.CommandOutputDialog
		if st.PathCursor >= 0 && st.PathCursor < len(st.Paths) {
			m := st.Paths[st.PathCursor]
			return filepath.Base(m.Path), m.IsDir, true
		}
	}
	return "", false, false
}

func (a *App) closeGroupSelect() {
	a.findCtrl.StopGroupCount()
	a.model.GroupSelect.Open = false
	a.model.GroupSelect.Text = ""
	a.model.GroupSelect.PrefillPending = false
	a.model.GroupSelect.PatternCompileHint = ""
	a.model.GroupSelect.PreviewShow = false
	a.groupSelectPreviewKey = groupSelectPreviewKey{}
}

// groupSelectPreviewKey is the comparable subset of dialog.GroupSelectState that determines
// the find-context live preview count, used by updateGroupSelectPreview to skip re-arming the
// async count debounce when nothing that affects matching has changed (e.g. cursor movement).
type groupSelectPreviewKey struct {
	Text          string
	Mode          string
	PatternMode   panel.GroupPatternMode
	CaseSensitive bool
	FullPath      bool
	Types         [dialog.FilterTypeCount]bool
}

// groupSelectMeta builds the meta-column match data for the panel-context group-select dialog
// from its current include/only-meta checkboxes. Shared by executeGroupSelect and
// updateGroupSelectPreview so the two stay in sync.
func (a *App) groupSelectMeta(gs *dialog.GroupSelectState) panel.GroupSelectMeta {
	return ui.MetaMatchData(a.model.PanelMetaResults(a.focusedPanelID()), gs.IncludeMetaColumns, gs.OnlyMetaColumns)
}

// groupSelectSpec is the panel.FilterSpec for the dialog's current state at scope (Invert
// unused). Callers pass gs.Scope, or a fixed scope for the live preview's per-scope counts.
func (a *App) groupSelectSpec(gs *dialog.GroupSelectState, scope panel.PatternScope) panel.FilterSpec {
	spec := panel.FilterSpec{
		Pattern: gs.Text, Mode: gs.PatternMode, CaseSensitive: gs.CaseSensitive,
		Scope: scope,
	}
	spec.Types, spec.TypeLabel = dialog.FilterTypesRegexp(scope, gs.Types, a.config.Filter.Types)
	return spec
}

// groupSelectRequest is the find/output-context request for the dialog's current state at scope.
func (a *App) groupSelectRequest(gs *dialog.GroupSelectState, scope panel.PatternScope) findctrl.GroupSelectRequest {
	spec := a.groupSelectSpec(gs, scope)
	return findctrl.GroupSelectRequest{
		Mode:          findctrl.GroupSelectMode(gs.Mode),
		Pattern:       gs.Text,
		Scope:         scope,
		CaseSensitive: gs.CaseSensitive,
		FullPath:      gs.FullPath,
		PatternMode:   gs.PatternMode,
		Types:         spec.Types,
		TypeLabel:     spec.TypeLabel,
	}
}

// groupSelectEmpty reports whether the dialog restricts nothing (no pattern, no types), in
// which case there is nothing to apply.
func (a *App) groupSelectEmpty() bool {
	gs := &a.model.GroupSelect
	return a.groupSelectSpec(gs, gs.Scope).Empty()
}

// updateGroupSelectPreview recomputes the group-select dialog's live result preview (matched
// file/folder counts that would actually change selection state) from the current pattern and
// options. No-op when the dialog is closed; hides the preview when the pattern is empty or
// fails to compile.
func (a *App) updateGroupSelectPreview() {
	gs := &a.model.GroupSelect
	if !gs.Open {
		return
	}
	// The live preview counts every scope at once, so emptiness is judged at the Both scope
	// and a types-only pattern still shows its counts on the radios.
	both := a.groupSelectSpec(gs, panel.ScopeBoth)
	if both.Empty() {
		gs.PreviewShow = false
		a.groupSelectPreviewKey = groupSelectPreviewKey{}
		return
	}
	if gs.Text != "" {
		if _, err := panel.NewGroupMatcher(gs.Text, gs.PatternMode, gs.CaseSensitive); err != nil {
			gs.PreviewShow = false
			a.groupSelectPreviewKey = groupSelectPreviewKey{}
			return
		}
	}
	selectMode := gs.Mode == "select"
	context := gs.Context
	if context == "" {
		context = "panel"
	}
	if context == "output" {
		var err error
		gs.Preview, err = dialog.CountScopes(func(scope panel.PatternScope) (files, dirs int, err error) {
			matches, err := a.outputGroupMatches(gs, scope)
			for _, m := range matches {
				if m.IsDir {
					dirs++
				} else {
					files++
				}
			}
			return files, dirs, err
		})
		gs.PreviewShow = err == nil
		return
	}
	if context == "dedup" {
		// Dedup rows are all files: the Both scope's matcher counts them.
		match, err := a.dedupGroupMatcher(gs, panel.ScopeBoth)
		gs.Preview, gs.PreviewShow = dialog.ScopeCounts{}, err == nil
		if err == nil {
			gs.Preview.Files = a.dedupCtrl.GroupSelectCount(match, selectMode)
		}
		return
	}
	if context == "index-find" {
		gs.Preview, _ = dialog.CountScopes(func(scope panel.PatternScope) (int, int, error) {
			files, dirs := a.fileindexCtrl.CountGroupMatches(a.groupSelectRequest(gs, scope), !selectMode)
			return files, dirs, nil
		})
		gs.PreviewShow = true
		return
	}
	if context == "find" {
		key := groupSelectPreviewKey{
			Text:          gs.Text,
			Mode:          gs.Mode,
			PatternMode:   gs.PatternMode,
			CaseSensitive: gs.CaseSensitive,
			FullPath:      gs.FullPath,
			Types:         gs.Types,
		}
		if key == a.groupSelectPreviewKey {
			if counts, changed := a.findCtrl.ExtendGroupCount(); changed {
				gs.Preview = counts
				gs.PreviewShow = true
			}
			return
		}
		a.groupSelectPreviewKey = key
		gs.PreviewShow = false
		a.findCtrl.StartGroupCount(a.groupSelectRequest(gs, panel.ScopeBoth), !selectMode)
		return
	}
	p := a.focusedPanel()
	meta := a.groupSelectMeta(gs)
	counts, err := dialog.CountScopes(func(scope panel.PatternScope) (int, int, error) {
		spec := both
		if scope != panel.ScopeBoth {
			spec = a.groupSelectSpec(gs, scope)
		}
		return p.CountGroupMatches(spec, meta, !selectMode)
	})
	gs.Preview, gs.PreviewShow = counts, err == nil
}

// outputGroupMatches returns the output dialog's detected paths (deduped) that gs matches and
// whose selection state in the active panel would flip (select: not yet selected; unselect:
// selected). In-memory only: IsDir was captured at detection.
func (a *App) outputGroupMatches(gs *dialog.GroupSelectState, scope panel.PatternScope) ([]dialog.OutputPathMatch, error) {
	req := a.groupSelectRequest(gs, scope)
	match, err := findctrl.NewPathMatcher(req)
	if err != nil {
		return nil, err
	}
	p := a.focusedPanel()
	selectMode := req.Mode == findctrl.GroupSelectModeSelect
	var out []dialog.OutputPathMatch
	for _, m := range a.model.CommandOutputDialog.UniquePaths() {
		if !scope.Targets(m.IsDir) ||
			p.IsSelectedPath(m.Path) == selectMode || !match(m.Path, m.IsDir) {
			continue
		}
		out = append(out, m)
	}
	return out, nil
}

// dedupGroupMatcher is the dedup-context predicate on a file's absolute path. Dedup rows to
// (un)mark are all files, so the Dirs scope matches nothing.
func (a *App) dedupGroupMatcher(gs *dialog.GroupSelectState, scope panel.PatternScope) (func(string) bool, error) {
	if !scope.Targets(false) {
		return func(string) bool { return false }, nil
	}
	match, err := findctrl.NewPathMatcher(a.groupSelectRequest(gs, scope))
	if err != nil {
		return nil, err
	}
	return func(path string) bool { return match(path, false) }, nil
}

// applyDedupGroupSelect marks or unmarks the matching Find duplicates files and reports the result.
func (a *App) applyDedupGroupSelect(gs *dialog.GroupSelectState) {
	match, err := a.dedupGroupMatcher(gs, gs.Scope)
	if err != nil {
		a.setTransientMessage(err.Error(), ui.MessageUrgencyCritical)
		return
	}
	selectMode := gs.Mode == "select"
	n := a.dedupCtrl.GroupSelect(match, selectMode)
	if n == 0 {
		a.setTransientMessage("No matches", ui.MessageUrgencyWarn)
		return
	}
	verb := "Unselected"
	if selectMode {
		verb = "Selected"
	}
	a.setTransientMessage(fmt.Sprintf("%s %d files matching %s", verb, n, a.groupSelectRequest(gs, gs.Scope).Describe()), ui.MessageUrgencyInfo)
}

// applyOutputGroupSelect selects or unselects the matching detected output paths in the active
// panel and reports the result.
func (a *App) applyOutputGroupSelect(gs *dialog.GroupSelectState) {
	matches, err := a.outputGroupMatches(gs, gs.Scope)
	if err != nil {
		a.setTransientMessage(err.Error(), ui.MessageUrgencyCritical)
		return
	}
	if len(matches) == 0 {
		a.setTransientMessage("No matches", ui.MessageUrgencyWarn)
		return
	}
	req := a.groupSelectRequest(gs, gs.Scope)
	p := a.focusedPanel()
	paths := dialog.OutputMatchPaths(matches)
	verb, conflicts := "Unselected", false
	if req.Mode == findctrl.GroupSelectModeSelect {
		verb = "Selected"
		conflicts = p.BulkAddSelections(paths, dialog.OutputMatchIsDir(matches))
	} else {
		p.RemoveSelections(paths)
	}
	a.setTransientMessage(verb+" matching "+req.Describe(), ui.MessageUrgencyInfo)
	if conflicts {
		a.setTransientMessage("Removed conflicting selections", ui.MessageUrgencyWarn)
	}
}

// applyGroupCountPayload applies an async find-context group-select count (StartGroupCount)
// result. Returns false (no redraw needed) when the dialog has since closed, switched away
// from find context, or the payload is stale (superseded by a newer StartGroupCount call).
func (a *App) applyGroupCountPayload(p findctrl.GroupCountPayload) bool {
	gs := &a.model.GroupSelect
	if !gs.Open || gs.Context != "find" {
		return false
	}
	counts, ok := a.findCtrl.HandleGroupCount(p)
	if !ok {
		return false
	}
	gs.Preview = counts
	gs.PreviewShow = true
	return true
}

// groupSelectView is the group select dialog's widget spec for the current terminal size.
func (a *App) groupSelectView() dlg.Spec {
	termW, termH := a.screen.Size()
	return dialog.GroupSelectView(a.model.GroupSelect, dialog.Layout{Width: termW, Height: termH}, &a.styles)
}

func (a *App) tryRejectGroupSelectOK() bool {
	gs := &a.model.GroupSelect
	if gs.Text == "" {
		return false
	}
	_, err := panel.NewGroupMatcher(gs.Text, gs.PatternMode, gs.CaseSensitive)
	if err == nil {
		return false
	}
	msg := err.Error()
	a.setTransientMessage(msg, ui.MessageUrgencyCritical)
	return true
}

func (a *App) executeGroupSelect() {
	gs := &a.model.GroupSelect
	if a.groupSelectEmpty() {
		return
	}
	if a.tryRejectGroupSelectOK() {
		return
	}
	a.dialogCtrl.RecordGroupSelectHistory()
	context := gs.Context
	if context == "" {
		context = "panel"
	}
	switch context {
	case "find":
		a.findCtrl.ApplyGroupSelect(a.groupSelectRequest(gs, gs.Scope))
	case "index-find":
		a.fileindexCtrl.ApplyGroupSelect(a.groupSelectRequest(gs, gs.Scope))
	case "output":
		a.applyOutputGroupSelect(gs)
	case "dedup":
		a.applyDedupGroupSelect(gs)
	default:
		p := a.focusedPanel()
		meta := a.groupSelectMeta(gs)
		spec := a.groupSelectSpec(gs, gs.Scope)
		what := findctrl.GroupSelectRequest{Pattern: gs.Text, TypeLabel: spec.TypeLabel}.Describe()
		var err error
		var matched bool
		if gs.Mode == "select" {
			matched, err = p.SelectGroup(spec, meta)
			if err == nil {
				if matched {
					a.setTransientMessage("Selected matching "+what, ui.MessageUrgencyInfo)
				} else {
					a.setTransientMessage("No matches", ui.MessageUrgencyWarn)
				}
			}
		} else {
			matched, err = p.UnselectGroup(spec, meta)
			if err == nil {
				if matched {
					a.setTransientMessage("Unselected matching "+what, ui.MessageUrgencyInfo)
				} else {
					a.setTransientMessage("No matches", ui.MessageUrgencyWarn)
				}
			}
		}
		if err != nil {
			a.setTransientMessage(err.Error(), ui.MessageUrgencyCritical)
			return
		}
	}
	a.closeGroupSelect() // every caller full-renders next, which also repaints Find under it
}

// confirmGroupSelectFromInput applies the pattern row then runs OK (Enter / Alt+O).
func (a *App) confirmGroupSelectFromInput() {
	gs := &a.model.GroupSelect
	if gs.Focus == dialog.PatternInput {
		e := scrollquery.NewEdit(&gs.Text, &gs.TextCursor, &gs.TextScroll, a.groupSelectQueryWidth(), nil)
		e.Apply()
	}
	if a.tryRejectGroupSelectOK() {
		return
	}
	a.executeGroupSelect()
}

// handleGroupSelectKey routes a key for the open group select dialog's screen: the saved-pattern
// chords and sub-screens first (dialogctrl), then on the main screen the engine owns focus and the
// mnemonics, and the pattern input's text editing runs when the engine declines a key.
func (a *App) handleGroupSelectKey(event *tcell.EventKey) {
	a.dialogCtrl.HandleGroupSelectKey(a.groupSelectHooks(), event)
}

// groupSelectHooks is the group select dialog's main-screen handling, for the shared
// saved-pattern handling to fall back on.
func (a *App) groupSelectHooks() dialogctrl.GroupSelectHooks {
	return dialogctrl.GroupSelectHooks{
		Key:   func(ev *tcell.EventKey) { dialogctrl.HandlePatternDialogKey(a.groupSelectPatternKeys(), ev) },
		Event: func(ev dlg.Event) { dialogctrl.ApplyPatternDialogEvent(a.groupSelectPatternKeys(), ev) },
		OK:    a.confirmGroupSelectFromInput,
		Close: a.closeGroupSelect,
	}
}

// groupSelectPatternKeys binds the open group select dialog to the shared pattern dialog handling.
func (a *App) groupSelectPatternKeys() dialogctrl.PatternKeys {
	gs := &a.model.GroupSelect
	return dialogctrl.PatternKeys{
		Spec: a.groupSelectView(), Focus: &gs.Focus,
		Text: &gs.Text, Cursor: &gs.TextCursor, Scroll: &gs.TextScroll, QueryWidth: a.groupSelectQueryWidth,
		PrefillPending: &gs.PrefillPending,
		Keys:           a.keys.DialogInput,
		Confirm:        a.confirmGroupSelectFromInput, Cancel: a.closeGroupSelect,
		Apply: func(ev dlg.Event) { gs.Apply(ev) },
	}
}
