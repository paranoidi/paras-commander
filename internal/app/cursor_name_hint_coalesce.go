package app

import (
	"time"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
	"github.com/paranoidi/paras-commander/internal/ui"
)

// cursorNameHintFlushPayload triggers a repaint after cursor-name-hint nav debounce clears.
type cursorNameHintFlushPayload struct{}

// clearCursorNameHintNavCoalesce stops the pending coalesce so the next paint uses the current cursor name.
func (a *App) clearCursorNameHintNavCoalesce() {
	a.cursorNameHintNav.Clear()
}

// armCursorNameHintNavCoalesceAfterListNav keeps the previous bottom full-name overlay visible while the
// user is holding a navigation key; the overlay updates to the current cursor once the debounce timer fires.
func (a *App) armCursorNameHintNavCoalesceAfterListNav() {
	if a.config.UI.KeyRepeatDebounceMS <= 0 {
		return
	}
	delay := time.Duration(a.config.UI.KeyRepeatDebounceMS) * time.Millisecond
	a.cursorNameHintNav.Arm(delay, func() {
		_ = tcellshim.Wake(a.screen, cursorNameHintFlushPayload{})
	})
}

// syncCursorNameHintNavCoalesceFlags propagates the atomic skip flag into panel state before painting.
func (a *App) syncCursorNameHintNavCoalesceFlags() {
	skip := a.cursorNameHintNav.Held()
	a.model.Primary.CursorNameHintCoalesce = skip && a.model.ActivePanel == ui.PrimaryPanel
	a.model.Secondary.CursorNameHintCoalesce = skip && a.model.ActivePanel == ui.SecondaryPanel
}
