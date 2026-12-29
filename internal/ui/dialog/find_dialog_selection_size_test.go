package dialog

import (
	"testing"

	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/internal/draw"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

func TestDrawFindDialogSelectionSizeOnSeparator(t *testing.T) {
	screen := tcelltest.NewScreen(t, 80, 24)

	layout := Layout{Width: 80, Height: 24}
	state := FindDialogState{Vis: VisOpen}
	styles := theme.Default()
	selectionLabel := "2 items (1 KiB)"

	DrawFindDialog(screen, layout, state, DialogRenderContext{Styles: styles}, nil, selectionLabel, nil)

	width, height, listH, ok := FindDialogMetrics(layout, &FindDialogState{})
	if !ok {
		t.Fatal("FindDialogMetrics: want ok")
	}
	rect := draw.CenteredDialogRect(layout, width, height)
	checkboxRows := 1
	sepAfterCheckbox := rect.Y + 5 + checkboxRows
	listTop := sepAfterCheckbox + 1
	buttonY := rect.Y + height - 2
	sepY := listTop + listH
	if sepY >= buttonY {
		sepY = buttonY - 1
	}
	innerLeft := rect.X + 1

	wantStyle := styles.DialogStatusSelectionSizeStyle()
	_, wantBG, _ := tcellshim.StyleParts(wantStyle)
	found := false
	for x := innerLeft; x < rect.X+rect.Width-1; x++ {
		ch, st, _ := screen.Get(x, sepY)
		if ch == "2" {
			found = true
			_, bg, _ := tcellshim.StyleParts(st)
			if bg != wantBG {
				t.Fatalf("label bg = %v, want dialog.surface bg %v", bg, wantBG)
			}
			if st != wantStyle {
				t.Fatalf("label style = %v, want %v", st, wantStyle)
			}
			break
		}
	}
	if !found {
		t.Fatal("expected selection size label on separator above buttons")
	}
}
