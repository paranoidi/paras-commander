package draw

import (
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/theme"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

func TestDialogButtonUsesThemeCaps(t *testing.T) {
	th := theme.Default()
	if got := DialogButtonWidth("OK"); got != 6 { // no Nerd Font icons: "[ OK ]"
		t.Fatalf("default width = %d, want 6", got)
	}
	th.UseNerdfontIcons = true
	th.Icons = map[string]string{theme.IconKeyDialogButtonStart: "▎ ", theme.IconKeyDialogButtonEnd: " ▕"}
	th.DialogButtonInactiveCaps.Start = tcell.StyleDefault.Foreground(color.Red)
	SetButtonCaps(th)
	t.Cleanup(func() { SetButtonCaps(theme.Default()) })

	screen := tcelltest.NewScreen(t, 80, 25)
	w := DrawDialogButton(screen, 0, 0, "OK", 'O', false, false, false, th)
	if w != 6 || DialogButtonWidth("OK") != 6 {
		t.Fatalf("drawn %d, measured %d, want 6", w, DialogButtonWidth("OK"))
	}
	row := ""
	for x := range w {
		str, _, _ := screen.Get(x, 0)
		row += str
	}
	if row != "▎ OK ▕" {
		t.Fatalf("row = %q", row)
	}
	_, style, _ := screen.Get(0, 0)
	_, bgBase, _ := tcellshim.StyleParts(th.DialogButtonInactive)
	if fg, bg, _ := tcellshim.StyleParts(style); fg != color.Red || bg != bgBase {
		t.Fatalf("start cap fg/bg = %v/%v, want red over the button bg %v", fg, bg, bgBase)
	}
	if _, style, _ := screen.Get(1, 0); style != th.DialogButtonInactive { // cap space: button face
		t.Fatalf("cap space style = %v, want the button style", style)
	}
}
