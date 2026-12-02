package app

import (
	"strings"

	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/ui"
)

// splitOrientationFromConfig maps [ui.zoom].orientation to geom orientation.
func splitOrientationFromConfig(value string) ui.SplitOrientation {
	if strings.EqualFold(strings.TrimSpace(value), config.PaneSplitStacked) {
		return ui.SplitVertical
	}
	return ui.SplitHorizontal
}

func (a *App) savedPaneSplitOrientation() ui.SplitOrientation {
	return splitOrientationFromConfig(a.config.UI.Zoom.Orientation)
}

// viewSplitOrientation is the shown view's own orientation ([ui].other_copies_orientation), nil when
// it uses the file panels'.
func (a *App) viewSplitOrientation() *ui.SplitOrientation {
	if a.model.ViewMode == ui.ViewCopies {
		return a.model.CopiesView.Split
	}
	return nil
}

// effectivePaneSplitOrientation is the shown view's own orientation, else the saved preference plus
// optional session-only override.
func (a *App) effectivePaneSplitOrientation() ui.SplitOrientation {
	if own := a.viewSplitOrientation(); own != nil {
		return *own
	}
	if a.paneSplitOrientationOverride != nil {
		return *a.paneSplitOrientationOverride
	}
	return a.savedPaneSplitOrientation()
}

func paneSplitOrientationLabel(o ui.SplitOrientation) string {
	if o == ui.SplitVertical {
		return "stacked"
	}
	return "side by side"
}

// togglePaneSplitOrientation flips the visible twin-pane layout for this session only, or just the
// shown view's when it has its own.
func (a *App) togglePaneSplitOrientation() {
	current := a.effectivePaneSplitOrientation()
	var next ui.SplitOrientation
	if current == ui.SplitVertical {
		next = ui.SplitHorizontal
	} else {
		next = ui.SplitVertical
	}
	switch {
	case a.viewSplitOrientation() != nil:
		a.model.CopiesView.Split = &next
	case next == a.savedPaneSplitOrientation():
		a.paneSplitOrientationOverride = nil
	default:
		a.paneSplitOrientationOverride = &next
	}
	a.setTransientMessage("Split: "+paneSplitOrientationLabel(next), ui.MessageUrgencyInfo)
}

func (a *App) toggleSwapPanes() {
	if a.model.ViewMode != ui.ViewBrowser {
		return
	}
	a.model.SwapPanes = !a.model.SwapPanes
}

// panelPlace names where panelID is drawn in the browser: "left"/"right" side by side,
// "top"/"bottom" stacked. Messages use it instead of the panel identity, which swap hides.
func (a *App) panelPlace(panelID int) string {
	o := a.savedPaneSplitOrientation()
	if a.paneSplitOrientationOverride != nil {
		o = *a.paneSplitOrientationOverride
	}
	first := panelID == a.model.FirstSlotPanel()
	switch {
	case o == ui.SplitVertical && first:
		return "top"
	case o == ui.SplitVertical:
		return "bottom"
	case first:
		return "left"
	}
	return "right"
}

// syncFollowToastParts is the sync-enable message's arrow (pointing from driver to follower on
// screen) and pane labels ("Left", "Bottom", ...).
func (a *App) syncFollowToastParts(driverPanel int) (arrow, driver, follower string) {
	other := ui.PrimaryPanel + ui.SecondaryPanel - driverPanel
	place := a.panelPlace(driverPanel)
	arrow = map[string]string{"left": "→", "right": "←", "top": "↓", "bottom": "↑"}[place]
	return arrow, titlePlace(place), titlePlace(a.panelPlace(other))
}

// panelLabel is "Left panel", "Bottom panel", ... for messages naming panelID.
func (a *App) panelLabel(panelID int) string { return titlePlace(a.panelPlace(panelID)) + " panel" }

func titlePlace(place string) string { return strings.ToUpper(place[:1]) + place[1:] }
