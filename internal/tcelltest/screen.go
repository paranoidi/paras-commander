package tcelltest

import (
	"testing"

	"github.com/gdamore/tcell/v2"
)

// NewScreen returns an initialized w x h in-memory screen for tests; Fini runs on cleanup.
// It is the one place tests construct a screen, so the backing implementation can change
// without touching callers.
func NewScreen(tb testing.TB, w, h int) tcell.Screen {
	tb.Helper()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		tb.Fatalf("screen.Init(): %v", err)
	}
	tb.Cleanup(screen.Fini)
	screen.SetSize(w, h)
	return screen
}
