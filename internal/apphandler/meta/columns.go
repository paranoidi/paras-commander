package meta

import (
	"fmt"
	"slices"
	"strings"

	"github.com/paranoidi/paras-commander/internal/columnprofile"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/metacmds"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/ui"
)

// columnSnapshot is what a panel showed before an index view's profile applied.
type columnSnapshot struct {
	profile string
	columns panel.ColumnSet
}

// ApplyProfile switches the panel to a profile's file and meta columns. It is the path of the
// profile cycle, the Columns dialog and startup; every change of a panel's columns ends in
// applyColumns.
func (h *Handler) ApplyProfile(panelID int, profile columnprofile.Profile) {
	h.applyColumns(panelID, h.profileColumns(profile), profile.Name, profile.Meta)
}

// profileColumns is the profile's file columns, warning about names no column has.
func (h *Handler) profileColumns(profile columnprofile.Profile) panel.ColumnSet {
	set, unknown := profile.Set()
	if len(unknown) > 0 {
		h.host.SetTransientMessage(fmt.Sprintf("Profile %s: unknown columns %s", profile.Name, strings.Join(unknown, ", ")), ui.MessageUrgencyWarn)
	}
	return set
}

// syncPanelColumns copies src's columns to the other panel and to every stored tab of both
// panels while the dialog's "Same columns in both panels" is on.
func (h *Handler) syncPanelColumns(src int) {
	p := h.host.PanelByID(src)
	if !h.syncColumns || p == nil {
		return
	}
	names := h.activeEntries[src]
	h.applyColumns(1-src, p.Columns, p.ColumnProfile, names)
	h.host.SyncStoredTabColumns(p.Columns, p.ColumnProfile, names)
}

// dropMetaSort falls back to Name at once, like an explicit Sort dialog apply, rather than leaving
// the panel sorted by a column that just vanished from the header.
func (h *Handler) dropMetaSort(panelID int, p *panel.State) {
	p.Sort.Mode = panel.SortName
	p.Sort.MetaColumn = ""
	h.host.ResortPanel(panelID)
}

// applyColumns sets the panel's file columns and profile name and switches its meta columns,
// re-running nothing when they stay the same. A user change of columns: the panel no longer
// follows the index default.
func (h *Handler) applyColumns(panelID int, set panel.ColumnSet, profile string, metaNames []string) {
	p := h.host.PanelByID(panelID)
	if p == nil {
		return
	}
	h.autoColumns[panelID] = nil
	h.setFileColumns(panelID, p, set, profile)
	h.switchMeta(panelID, p, metaNames)
}

// setFileColumns stores the file columns; turning on Created reloads the listing, which only
// fetches birth times while that column is shown.
func (h *Handler) setFileColumns(panelID int, p *panel.State, set panel.ColumnSet, profile string) {
	needsReload := set.Has(panel.ColumnCreated) && !p.Columns.Has(panel.ColumnCreated)
	p.Columns = set
	p.ColumnProfile = profile
	if needsReload && !p.Path.IsZero() {
		h.host.ReloadPanelListing(panelID)
	}
}

// switchMeta makes names the panel's meta columns. A meta sort on a column that goes away falls
// back to Name at once.
func (h *Handler) switchMeta(panelID int, p *panel.State, names []string) {
	prev := h.activeEntries[panelID]
	if len(names) == 0 {
		if len(prev) > 0 {
			h.deactivate(panelID)
		}
		return
	}
	names = h.limitActiveNames(names)
	if slices.Equal(prev, names) {
		return
	}
	if p.Sort.Mode == panel.SortMeta && !slices.Contains(names, p.Sort.MetaColumn) {
		h.dropMetaSort(panelID, p)
	}
	wasActive := make(map[string]bool, len(prev))
	for _, n := range prev {
		wasActive[n] = true
	}
	h.sortCheck[panelID] = wasActive
	h.activate(panelID, names)
}

// sortOnActivation applies the first newly active column's sort_on_activation, once per column
// change, now that the load has told which entries ask for it.
func (h *Handler) sortOnActivation(p *panel.State, panelID int, sorted []metacmds.MetaEntry) {
	wasActive := h.sortCheck[panelID]
	if wasActive == nil {
		return
	}
	h.sortCheck[panelID] = nil
	for _, name := range h.activeEntries[panelID] {
		if wasActive[name] {
			continue
		}
		for _, e := range sorted {
			if e.Name == name && e.SortOnActivation {
				p.Sort.Mode = panel.SortMeta
				p.Sort.MetaColumn = name
				p.Sort.Reverse = e.SortReverse
				h.host.ResortPanel(panelID)
				return
			}
		}
	}
}

// CycleProfile moves the panel to the next profile of the cycle.
func (h *Handler) CycleProfile(panelID int) {
	p := h.host.PanelByID(panelID)
	if p == nil {
		return
	}
	next := columnprofile.Next(h.profiles, p.ColumnProfile)
	h.ApplyProfile(panelID, next)
	h.syncPanelColumns(panelID)
	h.host.SetTransientMessage("Columns: "+next.Name, ui.MessageUrgencyInfo)
}

// ActivateStartupMeta switches on the startup profile's meta columns on both panels; the panels
// were constructed with its file columns.
func (h *Handler) ActivateStartupMeta(names []string) {
	if len(names) == 0 {
		return
	}
	for panelID := range h.activeEntries {
		if p := h.host.PanelByID(panelID); p != nil {
			h.switchMeta(panelID, p, names)
		}
	}
}

// indexProfileName is the profile an index view of p applies: [fileindex].default_profile, or in
// a flat tag view the tag-list profile; "" when the default is none (a flat view applies none either).
func (h *Handler) indexProfileName(p *panel.State) string {
	name := h.config.FileIndex.DefaultProfile
	if q, ok := p.Path.TagQuery(); ok && q.Flat && name != "" {
		return config.ColumnProfileTagList
	}
	return name
}

// applyIndexProfile applies the index view's profile (indexProfileName), remembering what to
// restore (what an earlier application remembered, when switching); false when there is none to apply.
func (h *Handler) applyIndexProfile(panelID int, p *panel.State) bool {
	name := h.indexProfileName(p)
	if name == "" {
		return false
	}
	profile, ok := columnprofile.Find(h.profiles, name)
	if !ok {
		h.host.SetTransientMessage(fmt.Sprintf("Unknown column profile %q", name), ui.MessageUrgencyWarn)
		return false
	}
	snapshot := h.autoColumns[panelID]
	if snapshot == nil {
		snapshot = &columnSnapshot{profile: p.ColumnProfile, columns: p.Columns}
	}
	h.ApplyProfile(panelID, profile)
	h.autoColumns[panelID] = snapshot
	return true
}

// restoreAutoColumns undoes applyIndexProfile on leaving the index views.
func (h *Handler) restoreAutoColumns(panelID int, p *panel.State) {
	snapshot := h.autoColumns[panelID]
	h.autoColumns[panelID] = nil
	h.setFileColumns(panelID, p, snapshot.columns, snapshot.profile)
	h.deactivate(panelID)
}

// matchingProfile names the first profile showing exactly these columns, "" when none does.
func (h *Handler) matchingProfile(set panel.ColumnSet, metaNames []string) string {
	want := slices.Sorted(slices.Values(metaNames))
	for _, profile := range columnprofile.All(h.profiles) {
		if s, _ := profile.Set(); s == set && slices.Equal(slices.Sorted(slices.Values(profile.Meta)), want) {
			return profile.Name
		}
	}
	return ""
}

// TabColumns is the meta part of a panel's tab: the active meta column names and the index-view
// bookkeeping that decides how default columns switch. The file columns, profile name and sort
// live in panel.State and travel with the tab on their own.
type TabColumns struct {
	names       []string
	inIndexView bool
	autoColumns *columnSnapshot
}

// WithMeta is t showing the meta columns names, as after a user change of columns.
func (t TabColumns) WithMeta(names []string) TabColumns {
	return TabColumns{names: slices.Clone(names)}
}

// TabColumns snapshots panelID's meta columns for the tab being left.
func (h *Handler) TabColumns(panelID int) TabColumns {
	return TabColumns{
		names:       slices.Clone(h.activeEntries[panelID]),
		inIndexView: h.inIndexView[panelID],
		autoColumns: h.autoColumns[panelID],
	}
}

// RestoreTabColumns makes t the panel's meta columns on entering a tab. Equal names are left
// running; otherwise the columns are switched like switchMeta does, but without arming
// sort_on_activation: a tab switch restores what the tab showed, it is no new activation.
func (h *Handler) RestoreTabColumns(panelID int, t TabColumns) {
	h.inIndexView[panelID] = t.inIndexView
	h.autoColumns[panelID] = t.autoColumns
	h.sortCheck[panelID] = nil
	if slices.Equal(h.activeEntries[panelID], t.names) {
		return
	}
	if len(t.names) == 0 {
		h.deactivate(panelID)
		return
	}
	h.activate(panelID, t.names)
}
