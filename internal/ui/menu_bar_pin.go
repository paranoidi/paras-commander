package ui

import (
	"strconv"

	"github.com/gdamore/tcell/v3"
	"github.com/mattn/go-runewidth"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/theme"
)

// drawMenuBarPinBadge paints "<icon> <count> " (styles.MenuBarAccent) at the start of the
// menu-bar jobs gap when at least one item is pinned, clipped to maxWidth. Returns the
// consumed cell width so the caller can shrink the jobs-gap span before painting it.
func drawMenuBarPinBadge(screen tcell.Screen, y, x, maxWidth, count int, styles *theme.Theme) int {
	text, w := menuBarPinBadge(maxWidth, count, styles)
	if w > 0 {
		primitive.Text(screen, x, y, w, text, styles.MenuBarAccent)
	}
	return w
}

// menuBarPinBadge is the pin badge's text and the columns it takes, 0 when it is not drawn.
func menuBarPinBadge(maxWidth, count int, styles *theme.Theme) (text string, width int) {
	if count <= 0 || maxWidth <= 0 {
		return "", 0
	}
	text = styles.IconPin() + " " + strconv.Itoa(count) + " "
	return text, min(runewidth.StringWidth(text), maxWidth)
}
