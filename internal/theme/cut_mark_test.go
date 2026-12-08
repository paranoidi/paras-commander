package theme

import (
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

func TestCutMarkStyleSwapsAnsiShades(t *testing.T) {
	for _, tc := range []struct{ in, want tcell.Color }{
		{color.Navy, color.Blue}, // blue -> bright_blue
		{color.Blue, color.Navy}, // bright_blue -> blue
		{color.Black, tcell.PaletteColor(8)},
		{color.White, color.Silver},
	} {
		fg, _, _ := tcellshim.StyleParts(CutMarkStyle(tcell.StyleDefault.Foreground(tc.in)))
		if fg != tc.want {
			t.Fatalf("%v -> %v, want %v", tc.in, fg, tc.want)
		}
	}
}

func TestCutMarkStyleBoldAnsiDropsToNormalIntensity(t *testing.T) {
	// Bold blue already shows as bright blue on bold-is-bright terminals.
	for _, in := range []tcell.Color{color.Navy, color.Blue} {
		fg, _, attrs := tcellshim.StyleParts(CutMarkStyle(tcell.StyleDefault.Foreground(in).Bold(true)))
		if fg != color.Navy || attrs&tcell.AttrBold != 0 {
			t.Fatalf("bold %v -> %v bold=%v, want navy without bold", in, fg, attrs&tcell.AttrBold != 0)
		}
	}
}

func TestCutMarkStyleShadesRGB(t *testing.T) {
	dark := tcell.NewRGBColor(20, 40, 120)
	fg, _, _ := tcellshim.StyleParts(CutMarkStyle(tcell.StyleDefault.Foreground(dark)))
	if r, g, b := fg.RGB(); r <= 20 || g <= 40 || b <= 120 {
		t.Fatalf("dark colour not lightened: %d %d %d", r, g, b)
	}
	light := tcell.NewRGBColor(230, 220, 200)
	fg, _, _ = tcellshim.StyleParts(CutMarkStyle(tcell.StyleDefault.Foreground(light)))
	if r, g, b := fg.RGB(); r >= 230 || g >= 220 || b >= 200 {
		t.Fatalf("light colour not darkened: %d %d %d", r, g, b)
	}
}

func TestCutMarkStyleDefaultForegroundTogglesBold(t *testing.T) {
	_, _, attrs := tcellshim.StyleParts(CutMarkStyle(tcell.StyleDefault))
	if attrs&tcell.AttrBold == 0 {
		t.Fatal("default foreground should turn bold")
	}
	_, _, attrs = tcellshim.StyleParts(CutMarkStyle(tcell.StyleDefault.Bold(true)))
	if attrs&tcell.AttrBold != 0 {
		t.Fatal("bold default foreground should drop bold")
	}
}

func TestCutMarkStyleKeepsContrastWithRowBackground(t *testing.T) {
	// Dark text on a mid-grey cursor row: lightening by the plain shade lands on the row colour.
	ink, row := tcell.NewRGBColor(0x11, 0x11, 0x1b), tcell.NewRGBColor(0x6c, 0x70, 0x86)
	fg, _, _ := tcellshim.StyleParts(CutMarkStyle(tcell.StyleDefault.Foreground(ink).Background(row)))
	if got := contrastRatio(fg, row); got < cutMarkMinBG {
		t.Fatalf("mark %v vs row contrast %.2f, want >= %.1f", fg, got, cutMarkMinBG)
	}
	if got := contrastRatio(fg, ink); got < cutMarkMinFG {
		t.Fatalf("mark %v vs text contrast %.2f, want >= %.1f", fg, got, cutMarkMinFG)
	}
}
