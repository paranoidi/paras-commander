package tcelltest

import (
	"github.com/gdamore/tcell/v3"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

// Post posts ev to the screen's event queue.
func Post(screen tcell.Screen, ev tcell.Event) error { return tcellshim.Post(screen, ev) }

// Poll blocks until the next event on the screen's queue.
func Poll(screen tcell.Screen) tcell.Event { return tcellshim.Poll(screen) }

// Pending reports whether an event is waiting on the screen's queue.
func Pending(screen tcell.Screen) bool { return tcellshim.Pending(screen) }
