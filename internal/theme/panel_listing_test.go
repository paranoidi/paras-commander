package theme

import (
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

func TestPanelListingCursorStyleInheritsBaseWhenFGUnset(t *testing.T) {
	th := Theme{
		PanelCursorInactive: tcell.StyleDefault.Background(color.Black),
		PanelCursorActive:   tcell.StyleDefault.Foreground(color.Black).Background(color.Teal),
	}
	base := tcell.StyleDefault.Foreground(color.Blue).Bold(true)

	got := th.PanelListingCursorStyle(base, PanelListingCursorOpts{})
	fg, bg, attrs := tcellshim.StyleParts(got)
	if fg != color.Blue || bg != color.Black || attrs&tcell.AttrBold == 0 {
		t.Fatalf("inactive cursor = fg %v bg %v attrs %v, want base fg blue bold on cursor bg black", fg, bg, attrs)
	}

	got = th.PanelListingCursorStyle(base, PanelListingCursorOpts{FileListActive: true})
	fg, bg, _ = tcellshim.StyleParts(got)
	if fg != color.Black || bg != color.Teal {
		t.Fatalf("active cursor = fg %v bg %v, want theme cursor style unchanged", fg, bg)
	}
}

func TestPanelListingInfoStyleKeepsRowBackground(t *testing.T) {
	th := Theme{
		PanelRowInfo: tcell.StyleDefault.Foreground(color.Gray),
		PanelRowFile: tcell.StyleDefault.Foreground(color.White),
	}
	row := tcell.StyleDefault.Foreground(color.White).Background(color.Teal)
	got := th.PanelListingInfoStyle(row, "", tcell.Style{})
	fg, bg, _ := tcellshim.StyleParts(got)
	if fg != color.Gray || bg != color.Teal {
		t.Fatalf("info style = fg %v bg %v, want gray on teal", fg, bg)
	}
}

func TestPanelListingInfoStyleKeepsUnderline(t *testing.T) {
	th := Theme{PanelRowInfo: tcell.StyleDefault.Foreground(color.Gray).Underline(true)}
	row := tcell.StyleDefault.Background(color.Teal)
	got := th.PanelListingInfoStyle(row, "", tcell.Style{})
	fg, bg, _ := tcellshim.StyleParts(got)
	if !got.HasUnderline() || fg != color.Gray || bg != color.Teal {
		t.Fatalf("info style = fg %v bg %v underline %v, want underlined gray on teal", fg, bg, got.HasUnderline())
	}
}

// On a selected cursor row the info columns take the unselected cursor style, never the selected color.
func TestPanelListingInfoStyleOnSelectedCursorRowIsNotSelectedColor(t *testing.T) {
	th := Theme{
		PanelRowInfo:              tcell.StyleDefault.Foreground(color.Gray),
		PanelCursorActive:         tcell.StyleDefault.Foreground(color.Black).Background(color.Teal),
		PanelActiveCursorSelected: tcell.StyleDefault.Foreground(color.Yellow).Background(color.Teal).Bold(true),
	}
	opts := PanelListingCursorOpts{FileListActive: true, Selected: true}
	row := th.PanelListingCursorStyle(tcell.StyleDefault, opts)
	info := th.PanelListingCursorInfoStyle(tcell.StyleDefault, opts)
	got := th.PanelListingInfoStyle(row, "panel.active.row.cursor.selected", info)
	if got != th.PanelCursorActive {
		t.Fatalf("selected cursor-row info style = %v, want the unselected cursor style %v", got, th.PanelCursorActive)
	}
}

// The inactive panel's cursor bar sets only a background: its info columns keep panel.row.info,
// not the entry-type color (a directory's blue).
func TestPanelListingInfoStyleOnInactiveCursorRowKeepsInfoColor(t *testing.T) {
	th := Theme{
		PanelRowInfo:        tcell.StyleDefault.Foreground(color.Gray),
		PanelCursorInactive: tcell.StyleDefault.Background(color.Black),
	}
	dir := tcell.StyleDefault.Foreground(color.Blue).Bold(true)
	opts := PanelListingCursorOpts{}
	row := th.PanelListingCursorStyle(dir, opts)
	got := th.PanelListingInfoStyle(row, "panel.inactive.row.cursor", th.PanelListingCursorInfoStyle(dir, opts))
	want := tcell.StyleDefault.Foreground(color.Gray).Background(color.Black)
	if got != want {
		t.Fatalf("inactive cursor-row info style = %v, want %v", got, want)
	}
}
