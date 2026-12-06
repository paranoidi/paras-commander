package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/keymap"
)

// selectedOpenFixture selects n files in a fresh directory, parks the cursor on the first and
// stubs the single-file and shared-application open seams.
type selectedOpenFixture struct {
	app      *App
	screen   tcell.SimulationScreen
	names    []string
	opened   []string   // runDetachedXDGOpen paths
	launches [][]string // runDetachedLaunch calls (application id, paths...)
}

func newSelectedOpenFixture(t *testing.T, n int) *selectedOpenFixture {
	t.Helper()
	words := []string{"anchor", "birch", "cobalt", "dune", "ember", "fjord", "garnet", "harbor"}
	root := t.TempDir()
	var names []string
	for _, w := range words[:n] {
		name := w + "-lantern.txt"
		if err := os.WriteFile(filepath.Join(root, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	app.config.Panels.OpenFilesExternally = true
	app.config.Panels.RunExecutablesOnEnter = false
	f := &selectedOpenFixture{app: app, screen: screen, names: names}
	oldX, oldApp, oldLaunch := runDetachedXDGOpen, defaultAppForPath, runDetachedLaunch
	runDetachedXDGOpen = func(p string) error { f.opened = append(f.opened, p); return nil }
	defaultAppForPath = func(string) (string, error) { return "viewer.desktop", nil }
	runDetachedLaunch = func(id string, paths []string) error {
		f.launches = append(f.launches, append([]string{id}, paths...))
		return nil
	}
	t.Cleanup(func() { runDetachedXDGOpen, defaultAppForPath, runDetachedLaunch = oldX, oldApp, oldLaunch })
	for _, name := range f.names {
		app.focusedPanel().AddSelection(filepath.Join(root, name))
	}
	selectEntryByName(t, app, f.names[0])
	return f
}

func (f *selectedOpenFixture) drainUntil(t *testing.T, cond func() bool) {
	t.Helper()
	drainInterruptEventsUntil(t, f.app, f.screen, 3*time.Second, cond)
}

func TestNavOpenCurrentOpensOnlyCursorFile(t *testing.T) {
	f := newSelectedOpenFixture(t, 3)
	f.app.dispatch(keymap.ActionNavOpenCurrent)
	if len(f.opened) != 1 || filepath.Base(f.opened[0]) != f.names[0] {
		t.Fatalf("opened = %v, want only %s", f.opened, f.names[0])
	}
	if len(f.launches) != 0 || f.app.model.OpenFilesConfirm.Open {
		t.Fatalf("selection path taken: launches=%v confirm=%v", f.launches, f.app.model.OpenFilesConfirm.Open)
	}
}

func TestNavOpenSelectionAtThresholdOpensWithoutConfirm(t *testing.T) {
	f := newSelectedOpenFixture(t, config.OpenSelectedConfirmThreshold)
	f.app.dispatch(keymap.ActionNavOpen)
	f.drainUntil(t, func() bool { return f.app.model.Message != "" })
	if f.app.model.OpenFilesConfirm.Open {
		t.Fatal("confirm opened for a selection within the threshold")
	}
	if len(f.launches) != 1 || len(f.launches[0]) != config.OpenSelectedConfirmThreshold+1 {
		t.Fatalf("launches = %v, want one launch with %d files", f.launches, config.OpenSelectedConfirmThreshold)
	}
}

func TestNavOpenSelectionOverThresholdAsksFirst(t *testing.T) {
	n := config.OpenSelectedConfirmThreshold + 1
	for _, tc := range []struct {
		name string
		key  *tcell.EventKey
		open bool
	}{
		{"yes", tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone), true},
		{"no", tcell.NewEventKey(tcell.KeyRune, 'n', tcell.ModAlt), false},
		{"esc", tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newSelectedOpenFixture(t, n)
			f.app.dispatch(keymap.ActionNavOpen)
			f.drainUntil(t, func() bool { return f.app.model.OpenFilesConfirm.Open })
			if len(f.launches) != 0 {
				t.Fatalf("launched before confirming: %v", f.launches)
			}
			if got := len(f.app.model.OpenFilesConfirm.Paths); got != n {
				t.Fatalf("confirm paths = %d, want %d", got, n)
			}
			f.app.handleKey(tc.key)
			if f.app.model.OpenFilesConfirm.Open {
				t.Fatal("confirm still open after answering")
			}
			if tc.open {
				f.drainUntil(t, func() bool { return strings.Contains(f.app.model.Message, "Opened") })
				if len(f.launches) != 1 || len(f.launches[0]) != n+1 {
					t.Fatalf("launches = %v, want one launch with %d files", f.launches, n)
				}
			} else if len(f.launches) != 0 {
				t.Fatalf("launched after declining: %v", f.launches)
			}
		})
	}
}
