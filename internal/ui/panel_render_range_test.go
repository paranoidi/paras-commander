package ui

import (
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/theme"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

func TestPanelRowStyleRangeSpan(t *testing.T) {
	styles := theme.Theme{PanelRowFile: tcell.StyleDefault.Foreground(color.White)}
	styles.PanelRowSelected = tcell.StyleDefault.Foreground(color.Yellow)
	styles.PanelRowRange = tcell.StyleDefault.Background(color.Olive)
	state := panel.State{Cursor: 3, Entries: []localfs.Entry{
		{Name: "amber", Path: "/tmp/amber"}, {Name: "birch", Path: "/tmp/birch"},
		{Name: "cedar", Path: "/tmp/cedar"}, {Name: "dune", Path: "/tmp/dune"}, {Name: "ember", Path: "/tmp/ember"},
	}}
	state.RangeAnchor = "/tmp/birch"
	state.AddSelection("/tmp/cedar")
	ctx := PanelContext{RangeSpan: state.PendingRange()}
	bg := func(i int) tcell.Color {
		st, _, _ := panelRowStyle(state.Entries[i], i, state, ctx, &styles)
		_, b, _ := tcellshim.StyleParts(st)
		return b
	}
	for _, i := range []int{1, 2} {
		if bg(i) != color.Olive {
			t.Fatalf("row %d not on the range background", i)
		}
	}
	for _, i := range []int{0, 3, 4} {
		if bg(i) == color.Olive {
			t.Fatalf("row %d must not be on the range background", i)
		}
	}
	st, _, _ := panelRowStyle(state.Entries[2], 2, state, ctx, &styles)
	if fg, _, _ := tcellshim.StyleParts(st); fg != color.Yellow {
		t.Fatalf("selected row in the span lost its foreground: %v", fg)
	}
	styles.PanelRowRangeUnselect = tcell.StyleDefault.Background(color.Maroon)
	ctx.RangeSpan.Unselect = true
	if bg(1) != color.Maroon {
		t.Fatal("an unselecting span must use its own background")
	}
	ctx.RangeSpan.Unselect = false
	ctx.ChromeBlocked = true
	if bg(1) == color.Olive {
		t.Fatal("blocked chrome must not paint the span")
	}
}
