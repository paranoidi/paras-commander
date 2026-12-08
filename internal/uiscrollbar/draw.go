package uiscrollbar

import (
	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/theme"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

// DrawParams configures vertical scrollbar painting on a list column edge.
type DrawParams struct {
	Screen     tcell.Screen
	X          int
	ListTopY   int
	Visible    int
	Metrics    Metrics
	Style      Style
	Active     bool
	Blocked    bool
	FrameStyle tcell.Style
	Theme      *theme.Theme
	// Marks flags visible rows (index = row) to paint with the scrollbar.match icon in MarkStyle's
	// foreground; may be nil/short.
	Marks     []bool
	MarkStyle tcell.Style
}

// Draw paints a vertical scroll indicator on column x for rows [listTopY, listTopY+visible).
func Draw(p DrawParams) {
	style := EffectiveStyle(p.Style)
	if style == StyleNone {
		return
	}
	track, thumb := p.Theme.PanelScrollbarStyles(p.Active, p.Blocked)
	// The indicator always sits on the rail/border column, so its background must match the
	// rail's, not the theme's (unset) scrollbar background — otherwise it shows the terminal
	// default against a themed rail (file list, carousel, dialog, preview all share this rail).
	_, railBG, _ := tcellshim.StyleParts(p.FrameStyle)
	track = track.Background(railBG)
	thumb = thumb.Background(railBG)
	markFG, _, _ := tcellshim.StyleParts(p.MarkStyle)
	mark := func(s tcell.Style) tcell.Style { return s.Foreground(markFG).Background(railBG) }
	switch style {
	case StyleThumb:
		drawThumb(p, thumb, p.FrameStyle, mark(p.FrameStyle))
	case StyleBar:
		drawBar(p, track, thumb, mark(track))
	}
}

func drawThumb(p DrawParams, thumbStyle, frameStyle, markStyle tcell.Style) {
	m := p.Metrics
	thumbRow := m.ThumbDotRow
	if thumbRow < 0 {
		thumbRow = 0
	}
	if thumbRow >= p.Visible {
		thumbRow = p.Visible - 1
	}
	for row := 0; row < p.Visible; row++ {
		y := p.ListTopY + row
		if row == thumbRow {
			p.Screen.SetContent(p.X, y, p.Theme.IconScrollbarThumb(), nil, thumbStyle)
		} else {
			if row < len(p.Marks) && p.Marks[row] {
				p.Screen.SetContent(p.X, y, p.Theme.IconScrollbarMatch(), nil, markStyle)
			} else {
				p.Screen.SetContent(p.X, y, '│', nil, frameStyle)
			}
		}
	}
}

func drawBar(p DrawParams, trackStyle, thumbStyle, markStyle tcell.Style) {
	m := p.Metrics
	thumbEnd := m.ThumbStart + m.ThumbSize
	for row := 0; row < p.Visible; row++ {
		y := p.ListTopY + row
		if row >= m.ThumbStart && row < thumbEnd {
			p.Screen.SetContent(p.X, y, '█', nil, thumbStyle)
		} else {
			if row < len(p.Marks) && p.Marks[row] {
				p.Screen.SetContent(p.X, y, p.Theme.IconScrollbarMatch(), nil, markStyle)
			} else {
				p.Screen.SetContent(p.X, y, '░', nil, trackStyle)
			}
		}
	}
}
