package tcellshim

import "github.com/gdamore/tcell/v3"

// Poster is implemented by screen wrappers that own event posting (the
// lossless screen and the wrappers forwarding to it).
type Poster interface {
	PostEvent(tcell.Event) error
}

// Poller is implemented by screen wrappers that own event polling.
type Poller interface {
	PollEvent() tcell.Event
	HasPendingEvent() bool
}

// Wake posts an interrupt event carrying payload to the screen's event loop.
// It is the only production entry point for waking the UI goroutine. A nil
// screen is a no-op.
func Wake(screen tcell.Screen, payload any) error {
	return Post(screen, tcell.NewEventInterrupt(payload))
}

// Post posts a non-interrupt event to the screen's event loop. Together with
// Wake it is the only production posting entry point; with Poll, Pending and
// losslessScreen it is the only code that touches the event queue. A nil
// screen is a no-op. A screen without a Poster gets a non-blocking send on its
// queue, returning tcell.ErrEventQFull when the queue is full.
func Post(screen tcell.Screen, ev tcell.Event) error {
	if screen == nil {
		return nil
	}
	if p, ok := screen.(Poster); ok {
		return p.PostEvent(ev)
	}
	select {
	case screen.EventQ() <- ev:
		return nil
	default:
		return tcell.ErrEventQFull
	}
}

// Poll blocks until the next event is available on the screen.
func Poll(screen tcell.Screen) tcell.Event {
	if p, ok := screen.(Poller); ok {
		return p.PollEvent()
	}
	return <-screen.EventQ()
}

// Pending reports whether an event is waiting on the screen.
func Pending(screen tcell.Screen) bool {
	if p, ok := screen.(Poller); ok {
		return p.HasPendingEvent()
	}
	return len(screen.EventQ()) > 0
}
