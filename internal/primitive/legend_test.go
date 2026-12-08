package primitive

import (
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

func TestLegendItemIconStyleKeepsUnderline(t *testing.T) {
	it := LegendItem{Style: tcell.StyleDefault.Foreground(color.Red).Background(color.Blue).Underline(true)}
	got := it.IconStyle(color.Teal)
	fg, bg, _ := tcellshim.StyleParts(got)
	if !got.HasUnderline() || fg != color.Red || bg != color.Teal {
		t.Fatalf("icon style = fg %v bg %v underline %v, want underlined red on teal", fg, bg, got.HasUnderline())
	}
}
