package ui

// InactivePanelState is what the inactive browser column is used for: previewing the active
// panel's highlighted entry (quick view) or listing its highlighted directory (latched sync), and
// whether it is on screen at all. App.updateInactivePanel changes it, since it also starts and
// ends what the change affects; only App.switchPanel clears Hidden itself, along with the focus move.
type InactivePanelState struct {
	// QuickView has quick view on per panel (PrimaryPanel, SecondaryPanel): while that panel is
	// active, the other column previews its highlighted entry. Never on together with Sync.
	QuickView [2]bool
	// Sync is latched panel sync, driven by SyncDriver, which stays the driver when the other
	// panel becomes active.
	Sync       bool
	SyncDriver int
	// Hidden gives the active panel the full width. Quick view and sync stay on and wait until
	// the column is back. A render snapshot also has Hidden while something else hides the
	// column (App.effectiveHideInactivePanel).
	Hidden bool
}

// Previews reports whether the other column previews panelID's highlighted entry whenever panelID
// is active: its quick view is on and the column is not hidden.
func (s InactivePanelState) Previews(panelID int) bool {
	return IsBrowserPanel(panelID) && s.QuickView[panelID] && !s.Hidden
}

// Syncs is Previews for latched sync: the other column lists panelID's highlighted directory.
func (s InactivePanelState) Syncs(panelID int) bool {
	return s.Sync && s.SyncDriver == panelID && !s.Hidden
}
