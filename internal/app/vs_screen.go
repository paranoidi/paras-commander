package app

import (
	"slices"

	"github.com/gdamore/tcell/v3"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

// vsStripScreen drops emoji/text variation selectors (U+FE0E/U+FE0F) before tcell sees
// them: tcell (uniseg), go-runewidth and the terminal disagree on the width of
// VS-modified clusters (e.g. ⚪︎ = 1 vs 2 cells), which shifts the rest of the row.
// ponytail: only SetContent is overridden; the only Put callers (panel title hover, dialog hover) pass strings read back through Get, which are already stripped — override Put/PutStr too if other callers appear.
type vsStripScreen struct{ tcell.Screen }

func isVS(r rune) bool { return r == '\uFE0E' || r == '\uFE0F' }

func (s vsStripScreen) SetContent(x, y int, mainc rune, combc []rune, style tcell.Style) {
	if isVS(mainc) {
		mainc = ' ' // lone selector painted as its own cell keeps its one-cell slot
	}
	if slices.ContainsFunc(combc, isVS) {
		combc = slices.DeleteFunc(slices.Clone(combc), isVS)
	}
	s.Screen.SetContent(x, y, mainc, combc, style)
}

// PostEvent, PollEvent and HasPendingEvent forward to the wrapped screen (see frameScreen).
func (s vsStripScreen) PostEvent(ev tcell.Event) error { return tcellshim.Post(s.Screen, ev) }
func (s vsStripScreen) PollEvent() tcell.Event         { return tcellshim.Poll(s.Screen) }
func (s vsStripScreen) HasPendingEvent() bool          { return tcellshim.Pending(s.Screen) }
