package app

import (
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

// armDirLoadingIndicatorTimer (re)starts the working-indicator delay for panelID's listing load
// just begun. The payload names the load, so a wake that arrives after it landed or was
// superseded marks nothing (panel.ListingLoad.MarkSlow).
func (a *App) armDirLoadingIndicatorTimer(panelID int) {
	inst := a.panelInst(panelID)
	req := inst.state.Loading.Request()
	inst.dirLoadSlow.Arm(panel.LoadingIndicatorDelay, func() {
		_ = tcellshim.Wake(a.screen, dirLoadingIndicatorPayload{PanelID: panelID, Load: req})
	})
}

// applyDirLoadingIndicator shows the working indicator when that load is still in flight, and
// reports whether it repainted.
func (a *App) applyDirLoadingIndicator(p dirLoadingIndicatorPayload) bool {
	if !a.panelByID(p.PanelID).Loading.MarkSlow(p.Load) {
		return false
	}
	a.render()
	return true
}
