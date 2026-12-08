package previewpanel

import (
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

func TestAnsiStyledCellsBoldRed(t *testing.T) {
	base := tcell.StyleDefault.Background(color.Black).Foreground(color.Silver)
	cells := AnsiStyledCells("\x1b[1;31mX\x1b[0m", base)
	if len(cells) != 1 || cells[0].R != 'X' {
		t.Fatalf("cells = %#v", cells)
	}
	fg, _, _ := tcellshim.StyleParts(cells[0].St)
	if fg != ansi16(1, false) {
		t.Fatalf("fg = %v want ansi16 red", fg)
	}
}

func TestAnsi256Color(t *testing.T) {
	const colorIndex = 196
	base := tcell.StyleDefault
	cells := AnsiStyledCells("\x1b[38;5;196mZ\x1b[0m", base)
	if len(cells) != 1 || cells[0].R != 'Z' {
		t.Fatalf("cells = %#v", cells)
	}
	fg, _, _ := tcellshim.StyleParts(cells[0].St)
	if fg != tcell.PaletteColor(colorIndex) {
		t.Fatalf("fg = %v want palette %d", fg, colorIndex)
	}
}

func TestWrapAnsiCellsBreaksWidth(t *testing.T) {
	base := tcell.StyleDefault
	s := "abcd"
	var cells []AnsiCell
	for _, r := range s {
		cells = append(cells, AnsiCell{R: r, St: base})
	}
	lines := WrapAnsiCells(cells, 2)
	if len(lines) != 2 {
		t.Fatalf("len(lines)=%d want 2: %#v", len(lines), lines)
	}
}
