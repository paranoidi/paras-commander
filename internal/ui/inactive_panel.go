package ui

// InactiveMode is what the inactive browser column is used for. One at a time: turning a mode on
// ends the one before it.
type InactiveMode int

const (
	// InactiveShown lists the other panel's own directory.
	InactiveShown InactiveMode = iota
	// InactiveQuickView previews the driver panel's highlighted entry, while the driver is active.
	InactiveQuickView
	// InactiveSync lists the directory highlighted in the driver panel (latched sync).
	InactiveSync
	// InactiveHidden gives the active panel the full width.
	InactiveHidden
)

// InactivePanelState is the mode of the inactive column. App.setInactiveMode is the one place that
// changes it, since it also ends what the previous mode left running. A render snapshot also has
// InactiveHidden while something else hides the column (App.effectiveHideInactivePanel).
type InactivePanelState struct {
	Mode InactiveMode
	// Driver is the panel (PrimaryPanel or SecondaryPanel) quick view or sync was turned on from;
	// it stays the driver when the other panel becomes active. Unused in the other modes.
	Driver int
}

// QuickView reports that quick view is on, also while its driver panel is not the active one.
func (s InactivePanelState) QuickView() bool { return s.Mode == InactiveQuickView }

// Sync reports that latched panel sync is on.
func (s InactivePanelState) Sync() bool { return s.Mode == InactiveSync }

// Hidden reports that the inactive column is hidden.
func (s InactivePanelState) Hidden() bool { return s.Mode == InactiveHidden }

// DrivenBy reports that mode is on with panelID as its driver.
func (s InactivePanelState) DrivenBy(mode InactiveMode, panelID int) bool {
	return s.Mode == mode && s.Driver == panelID
}
