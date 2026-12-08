package theme

import (
	"github.com/gdamore/tcell/v3"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

// PanelScrollbarStyles returns track and thumb styles for a panel list scrollbar.
// Inactive or blocked panels use muted foreground colors.
func (t *Theme) PanelScrollbarStyles(fileListActive, chromeBlocked bool) (track, thumb tcell.Style) {
	track = t.PanelScrollbarTrack
	thumb = t.PanelScrollbarThumb
	if chromeBlocked {
		fg, bg, _ := tcellshim.StyleParts(t.PanelBlockedText)
		return track.Foreground(fg).Background(bg),
			thumb.Foreground(fg).Background(bg)
	}
	if !fileListActive {
		fg, bg, _ := tcellshim.StyleParts(t.PanelInactiveTitle)
		return track.Foreground(fg).Background(bg),
			thumb.Foreground(fg).Background(bg)
	}
	return track, thumb
}
