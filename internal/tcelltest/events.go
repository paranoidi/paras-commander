package tcelltest

import "github.com/gdamore/tcell/v2"

// Post posts ev to the screen's event queue.
func Post(screen tcell.Screen, ev tcell.Event) error { return screen.PostEvent(ev) }

// Poll blocks until the next event on the screen's queue.
func Poll(screen tcell.Screen) tcell.Event { return screen.PollEvent() }

// Pending reports whether an event is waiting on the screen's queue.
func Pending(screen tcell.Screen) bool { return screen.HasPendingEvent() }
