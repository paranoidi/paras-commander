package ui

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/theme"
)

// Border text and toasts advance two cells per wide glyph, so no glyph hides its neighbour.
func TestBorderTextKeepsWideGlyphs(t *testing.T) {
	const name = "静かな森の朝"
	const width = 40
	st := tcell.StyleDefault
	for what, paint := range map[string]func(tcell.Screen){
		"aux panel title": func(s tcell.Screen) {
			paintAuxPanelTopRow(s, 2, width-2, width-3, 0, " "+name+" ", " sort ", st, st, st)
		},
		"cursor name": func(s tcell.Screen) {
			if !paintPanelBottomCursorNameOverlay(s, 1, width-2, 0, name, st, st) {
				t.Error("cursor name does not fit")
			}
		},
		"cursor name above footer": func(s tcell.Screen) {
			drawScreenCenteredCursorNameHint(s, Rect{Width: width, Height: 1}, name, st)
		},
		"toast": func(s tcell.Screen) {
			drawStatusMessageOverlay(s, Rect{Width: width, Height: 1}, name, MessageUrgencyInfo, theme.Default(), 1)
		},
		"terminal panel": func(s tcell.Screen) {
			// The x cells follow a wide glyph, which covers them.
			d := &stubTerminalDrawer{marker: strings.Join(strings.Split(name, ""), "x")}
			drawTerminalPanel(s, Rect{Width: width, Height: 1}, TerminalPanelState{Drawer: d}, theme.Default())
		},
	} {
		screen := tcelltest.NewScreen(t, width, 1)
		paint(screen)
		if got := tcelltest.TextAt(screen, 0, 0, width); !strings.Contains(got, name) {
			t.Errorf("%s: row = %q, want %q in it", what, got, name)
		}
	}

	if paintPanelBottomCursorNameOverlay(tcelltest.NewScreen(t, width, 1), 1, 11, 0, name, st, st) {
		t.Error("a 12-cell name was painted into 11 cells")
	}
}
