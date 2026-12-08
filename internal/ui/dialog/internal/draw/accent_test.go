package draw

import (
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

func TestAccentIconStyleUsesAccentForegroundAndBaseBackground(t *testing.T) {
	base := tcell.StyleDefault.
		Foreground(tcell.NewRGBColor(1, 2, 3)).
		Background(tcell.NewRGBColor(4, 5, 6))
	accent := tcell.StyleDefault.
		Foreground(tcell.NewRGBColor(7, 8, 9)).
		Background(tcell.NewRGBColor(10, 11, 12)).
		Bold(true)

	out := AccentIconStyle(base, accent)
	oFg, oBg, attrs := tcellshim.StyleParts(out)
	if oFg != tcell.NewRGBColor(7, 8, 9) {
		t.Fatalf("foreground = %v, want accent fg", oFg)
	}
	if oBg != tcell.NewRGBColor(4, 5, 6) {
		t.Fatalf("background = %v, want base bg (accent bg ignored)", oBg)
	}
	if attrs&tcell.AttrBold == 0 {
		t.Fatal("want bold from accent")
	}
}

func TestAccentIconStyleBoldFollowsAccentNotBase(t *testing.T) {
	base := tcell.StyleDefault.Background(tcell.NewRGBColor(1, 1, 1)).Bold(true)
	accent := tcell.StyleDefault.Foreground(tcell.NewRGBColor(2, 2, 2)).Bold(false)

	out := AccentIconStyle(base, accent)
	_, _, attrs := tcellshim.StyleParts(out)
	if attrs&tcell.AttrBold != 0 {
		t.Fatal("accent not bold: result must not be bold")
	}
}
