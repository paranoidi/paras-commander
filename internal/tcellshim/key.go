package tcellshim

import (
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"
)

// EventRune returns the rune typed for a KeyRune event: the first rune of
// EventKey.Str(), or 0 when the event carries no text.
func EventRune(ev *tcell.EventKey) rune {
	r, n := utf8.DecodeRuneInString(ev.Str())
	if n == 0 {
		return 0
	}
	return r
}
