package tcellshim

import "github.com/gdamore/tcell/v2"

// StyleParts returns the foreground, background and attributes of s. It is the
// only place that decomposes a tcell.Style; in tcell v3 it becomes the
// GetForeground, GetBackground and GetAttributes getters.
func StyleParts(s tcell.Style) (fg, bg tcell.Color, attr tcell.AttrMask) {
	return s.Decompose()
}
