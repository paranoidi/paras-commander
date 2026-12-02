package app

import (
	"testing"

	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/ui"
)

func TestPanelPlaceFollowsSwapAndStack(t *testing.T) {
	a := &App{config: config.Default()}
	if got := a.panelPlace(ui.PrimaryPanel) + "/" + a.panelPlace(ui.SecondaryPanel); got != "left/right" {
		t.Fatalf("default = %s", got)
	}
	a.model.SwapPanes = true
	if got := a.panelPlace(ui.PrimaryPanel) + "/" + a.panelPlace(ui.SecondaryPanel); got != "right/left" {
		t.Fatalf("swapped = %s", got)
	}
	stacked := ui.SplitVertical
	a.paneSplitOrientationOverride = &stacked
	if got := a.panelPlace(ui.PrimaryPanel) + "/" + a.panelPlace(ui.SecondaryPanel); got != "bottom/top" {
		t.Fatalf("swapped stacked = %s", got)
	}
}
