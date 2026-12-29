package draw

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/theme"
)

// Dialog text advances two cells per wide glyph, so no glyph hides its neighbour.
func TestDialogTextKeepsWideGlyphs(t *testing.T) {
	const name = "静かな森の朝"
	const width = 30
	st := tcell.StyleDefault
	rect := Rect{Width: width, Height: 1}
	for what, paint := range map[string]func(tcell.Screen){
		"title":     func(s tcell.Screen) { DrawCenteredDialogTitle(s, rect, name, st, st) },
		"separator": func(s tcell.Screen) { DrawDialogHSeparatorWithCenteredLabel(s, rect, 0, st, st, name) },
		"input":     func(s tcell.Screen) { DrawSimpleDialogInput(s, 0, 0, width, name, 6, true, false, theme.Default()) },
		"item":      func(s tcell.Screen) { drawDialogItem(s, 0, 0, name, 0, st, st) },
	} {
		screen := tcelltest.NewScreen(t, width, 1)
		paint(screen)
		if got := tcelltest.TextAt(screen, 0, 0, width); !strings.Contains(got, name) {
			t.Errorf("%s: row = %q, want %q in it", what, got, name)
		}
	}
}
