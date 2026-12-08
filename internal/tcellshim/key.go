package tcellshim

import "github.com/gdamore/tcell/v2"

// EventRune returns the rune typed for a KeyRune event. In tcell v3 this becomes the first rune
// of EventKey.Str().
func EventRune(ev *tcell.EventKey) rune {
	return ev.Rune()
}
