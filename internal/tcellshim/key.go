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

// KeyboardProtocol is the keyboard protocol pc forces on every tcell screen (no negotiation).
// XTermKeyboard makes tcell write modifyOtherKeys (`CSI > 4 ; 2 m`) at engage/resume and
// disable it (`CSI > 4 ; 0 m`) at disengage/suspend, so terminals report keys such as M-Enter and
// C-1 that the legacy encoding cannot express. The screen constructors and the tests that run
// tcell's real parser all read it from here.
const KeyboardProtocol = tcell.XTermKeyboard
