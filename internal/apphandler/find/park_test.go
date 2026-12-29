package find

import (
	"testing"

	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/ui"
)

// Parking hides Find with its state kept; restoring shows it as it
// was, the panel reports the parked find meanwhile.
func TestFindParkKeepsStateAndReopens(t *testing.T) {
	t.Parallel()
	model := editTestModel(1)
	model.FindDialog.Query = "lantern"
	h := newTestFindHandler(&fakeFindHost{}, model)
	screen := tcelltest.NewScreen(t, 80, 25)
	h.screen = screen
	h.Park()
	if model.FindDialog.Vis.Open() || !h.Hidden() || !h.live() || !model.FindParkedOn(ui.PrimaryPanel) {
		t.Fatalf("park: open=%v hidden=%v live=%v", model.FindDialog.Vis.Open(), h.Hidden(), h.live())
	}
	h.RestoreParked()
	st := model.FindDialog
	if !st.Vis.Open() || st.Query != "lantern" || st.Selected != 1 || len(st.Entries) != 2 {
		t.Fatalf("reopen lost state: %+v", st)
	}
}

func TestFindIsParkKey(t *testing.T) {
	t.Parallel()
	for id, want := range map[string]bool{
		keymap.ActionPanelFindDialog: true,
		keymap.ActionFileIndexFind:   true,
		keymap.ActionPanelJumpDialog: false,
	} {
		if got := IsParkKey(id); got != want {
			t.Errorf("IsParkKey(%s) = %v, want %v", id, got, want)
		}
	}
}
