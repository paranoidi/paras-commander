package tcellshim

import (
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"
)

// StyleParts returns the foreground, background and attributes of s. It is the
// only place that decomposes a tcell.Style.
func StyleParts(s tcell.Style) (fg, bg color.Color, attr tcell.AttrMask) {
	return s.GetForeground(), s.GetBackground(), s.GetAttributes()
}
