package tcellshim

import "github.com/gdamore/tcell/v2"

// Wake posts an interrupt event carrying payload to the screen's event loop.
// It is the only production entry point for waking the UI goroutine. A nil
// screen is a no-op.
func Wake(screen tcell.Screen, payload any) error {
	if screen == nil {
		return nil
	}
	return screen.PostEvent(tcell.NewEventInterrupt(payload))
}

// Post posts a non-interrupt event to the screen's event loop. Together with
// Wake it is the only production posting entry point. A nil screen is a no-op.
func Post(screen tcell.Screen, ev tcell.Event) error {
	if screen == nil {
		return nil
	}
	return screen.PostEvent(ev)
}
