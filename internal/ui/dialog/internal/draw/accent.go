package draw

import (
	"github.com/gdamore/tcell/v3"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

// AccentIconStyle applies menu/dialog shortcut accent styling on top of a base row or label style.
// Theme schema: only the accent entry’s foreground and bold flag affect the highlighted icon;
// background and other attributes come from base.
func AccentIconStyle(base, accent tcell.Style) tcell.Style {
	accFg, _, accAttrs := tcellshim.StyleParts(accent)
	s := base.Foreground(accFg)
	return s.Bold((accAttrs & tcell.AttrBold) != 0)
}
