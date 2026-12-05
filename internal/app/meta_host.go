package app

import (
	"errors"
	"slices"

	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/search"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// metaHost implements apphandler/meta.Host for *App.
type metaHost struct {
	appShellHost
}

func (h metaHost) PanelByID(panelID int) *panel.State { return h.app.panelByID(panelID) }

func (h metaHost) ResortPanel(panelID int) {
	p := h.app.panelByID(panelID)
	p.ApplySortFromDialog(p.Sort, h.app.panelViewportRows(panelID))
	h.app.invalidateMetaIdleSortPanel(panelID)
}

func (h metaHost) NoteMetaColumnResolved(panelID int) {
	h.app.maybeScheduleMetaIdleSort(panelID)
}

func (h metaHost) PanelMetaFit(panelID int) (ui.PanelMetaFit, bool) {
	a := h.app
	if a.model.ViewMode != ui.ViewBrowser {
		return ui.PanelMetaFit{}, false
	}
	w, ht := a.screen.Size()
	layout := a.layoutForTerminalSize(w, ht)
	if layout.TooSmall {
		return ui.PanelMetaFit{}, false
	}
	file, ok := a.panelFileFrame(layout, panelID)
	if !ok {
		return ui.PanelMetaFit{}, false
	}
	return ui.PanelMetaFitAt(file, &a.model, panelID, a.effectiveHideInactivePanel()), true
}

func (h metaHost) IconMetaRunning() string { return h.app.styles.IconMetaRunning() }
func (h metaHost) DialogMarkerWidth() int  { return dlg.MarkerWidth(&h.app.styles) }

func (h metaHost) OpenFileInExternalEditor(path string) error {
	return h.app.openFileInExternalEditor(path)
}

func (h metaHost) SaveDefaultProfile(name string) error {
	if !h.app.paths.CanPersist() {
		return errors.New("config.toml location is unknown; cannot save")
	}
	patch := map[string]interface{}{"panels": map[string]interface{}{"default_column_profile": name}}
	if err := h.app.persistPartial(patch); err != nil {
		return err
	}
	h.app.config.Panels.DefaultColumnProfile = name
	return nil
}

func (h metaHost) ReloadPanelListing(panelID int) {
	if err := h.app.panelByID(panelID).Refresh(h.app.panelViewportRows(panelID)); err != nil {
		h.app.setErrorMessage("Refresh failed", err)
	}
}

func (h metaHost) SyncStoredTabColumns(set panel.ColumnSet, profile string, names []string) {
	for _, id := range []int{0, 1} {
		inst := h.app.panelInst(id)
		if inst == nil {
			continue
		}
		for _, t := range inst.tabs {
			if t == nil {
				continue
			}
			t.state.Columns, t.state.ColumnProfile = set, profile
			t.columns = t.columns.WithMeta(names)
			if s := &t.state.Sort; s.Mode == panel.SortMeta && !slices.Contains(names, s.MetaColumn) {
				s.Mode, s.MetaColumn = panel.SortName, ""
			}
		}
	}
}

func (h metaHost) SyncFilteredListRanks(lines []string, query string, matchRangeSlots int, caseInsensitive bool) (ranked []int, matchRanges [][]search.Range) {
	return syncFilteredListRanks(lines, query, matchRangeSlots, caseInsensitive)
}

func (h metaHost) ClampFilteredListSelection(selected *int, rankedLen int) {
	clampFilteredListSelection(selected, rankedLen)
}

func (h metaHost) PickerSearchIcon() string { return h.app.styles.IconSearchIcon() }

func (h metaHost) MessageLogWrapCols() int { return h.app.messageLogWrapCols() }

func (h metaHost) AppendTransientMessageLines(banner string, lines []string, urgency ui.MessageUrgency) {
	h.app.appendTransientMessageLines(banner, lines, urgency)
}

func (h metaHost) ClearTransientMessage() { h.app.clearTransientMessage() }
