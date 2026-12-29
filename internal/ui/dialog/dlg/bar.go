package dlg

import (
	"github.com/gdamore/tcell/v3"
	"github.com/mattn/go-runewidth"
	"github.com/paranoidi/paras-commander/internal/theme"
)

// BarFilledCols is how many of width cells a meter at frac fills: rounded, clamped, and at least
// one once started (frac > 0) so a running bar is never completely empty.
func BarFilledCols(width int, frac float64) int {
	if width <= 0 || frac <= 0 {
		return 0
	}
	filled := int(min(frac, 1)*float64(width) + 0.5)
	return min(max(filled, 1), width)
}

// drawBar paints a KindBar: fill / track carried by the cell background with the already fitted
// label overlaid (blank label cells stay plain bar).
func drawBar(screen tcell.Screen, r Rect, label string, frac float64, styles *theme.Theme) {
	filled := BarFilledCols(r.Width, frac)
	for col := 0; col < r.Width; col++ {
		st := styles.DialogProgressTrack
		if col < filled {
			st = styles.DialogProgressFill
		}
		screen.SetContent(r.X+col, r.Y, ' ', nil, st)
	}
	col := 0
	for _, ch := range label {
		w := max(1, runewidth.RuneWidth(ch))
		if col+w > r.Width {
			break
		}
		if ch != ' ' {
			screen.SetContent(r.X+col, r.Y, ch, nil, styles.DialogProgressLabelOnBar(col < filled))
		}
		col += w
	}
}
