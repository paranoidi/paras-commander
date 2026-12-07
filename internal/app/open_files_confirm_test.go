package app

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/keymap"
)

// selectedOpenFixture is a fresh directory of files and subdirectories with the single-file and
// shared-application open seams stubbed.
type selectedOpenFixture struct {
	app    *App
	screen tcell.SimulationScreen
	root   string
	names  []string // file names
	dirs   []string // directory names
	opened []string // runDetachedXDGOpen paths
	// launches records runDetachedLaunch calls (application id, paths...). The stub runs on the
	// launcher goroutine, so read launches only after its result has landed (launchReported).
	launches [][]string
}

func newOpenFixture(t *testing.T, files, dirs []string) *selectedOpenFixture {
	t.Helper()
	root := t.TempDir()
	for _, name := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range dirs {
		if err := os.Mkdir(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	app.config.Panels.OpenFilesExternally = true
	app.config.Panels.RunExecutablesOnEnter = false
	f := &selectedOpenFixture{app: app, screen: screen, root: root, names: files, dirs: dirs}
	oldX, oldApp, oldLaunch := runDetachedXDGOpen, defaultAppForPath, runDetachedLaunch
	runDetachedXDGOpen = func(p string) error { f.opened = append(f.opened, p); return nil }
	defaultAppForPath = func(string) (string, error) { return "viewer.desktop", nil }
	runDetachedLaunch = func(id string, paths []string) error {
		f.launches = append(f.launches, append([]string{id}, paths...))
		return nil
	}
	t.Cleanup(func() { runDetachedXDGOpen, defaultAppForPath, runDetachedLaunch = oldX, oldApp, oldLaunch })
	return f
}

// newSelectedOpenFixture selects n files in a fresh directory and parks the cursor on the first.
func newSelectedOpenFixture(t *testing.T, n int) *selectedOpenFixture {
	t.Helper()
	words := []string{"anchor", "birch", "cobalt", "dune", "ember", "fjord", "garnet", "harbor"}
	var names []string
	for _, w := range words[:n] {
		names = append(names, w+"-lantern.txt")
	}
	f := newOpenFixture(t, names, nil)
	f.selectNames(names...)
	selectEntryByName(t, f.app, names[0])
	return f
}

func (f *selectedOpenFixture) selectNames(names ...string) {
	for _, name := range names {
		f.app.focusedPanel().AddSelection(filepath.Join(f.root, name))
	}
}

// launchReported reports whether the shared-application launch result has been handled. The
// launcher goroutine posts that result after calling runDetachedLaunch, so once it lands the
// stub's writes to launches are visible to the test goroutine.
func (f *selectedOpenFixture) launchReported() bool {
	return strings.Contains(f.app.model.Message, "files externally")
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
				f.drainUntil(t, f.launchReported)
				if len(f.launches) != 1 || len(f.launches[0]) != n+1 {
					t.Fatalf("launches = %v, want one launch with %d files", f.launches, n)
				}
			} else if len(f.launches) != 0 {
				t.Fatalf("launched after declining: %v", f.launches)
			}
		})
	}
}

func (f *selectedOpenFixture) openedBase() []string {
	var out []string
	for _, p := range f.launches {
		for _, q := range p[1:] {
			out = append(out, filepath.Base(q))
		}
	}
	sort.Strings(out)
	return out
}

func TestNavOpenSelectionIgnoresCursorPosition(t *testing.T) {
	files := []string{"marble-quartz.txt", "willow-prairie.txt", "saddle-meadow.txt"}
	f := newOpenFixture(t, files, nil)
	f.selectNames(files[0], files[1])
	selectEntryByName(t, f.app, files[2]) // unselected cursor file
	f.app.dispatch(keymap.ActionNavOpen)
	f.drainUntil(t, f.launchReported)
	if got, want := f.openedBase(), files[:2]; !slices.Equal(got, want) {
		t.Fatalf("opened %v, want %v", got, want)
	}
	if len(f.opened) != 0 {
		t.Fatalf("cursor file opened too: %v", f.opened)
	}
}

func TestNavOpenSelectionWithCursorOnDirectoryEntersDirectory(t *testing.T) {
	files := []string{"timber-orchard.txt"}
	f := newOpenFixture(t, files, []string{"pebble-valley"})
	f.selectNames(files...)
	selectEntryByName(t, f.app, "pebble-valley")
	f.app.dispatch(keymap.ActionNavOpen)
	want := filepath.Join(f.root, "pebble-valley")
	f.drainUntil(t, func() bool { return f.app.focusedPanel().PathString() == want })
	if len(f.launches) != 0 || len(f.opened) != 0 {
		t.Fatalf("opened files: launches=%v opened=%v", f.launches, f.opened)
	}
}

func TestNavOpenSingleSelectedFileOpens(t *testing.T) {
	files := []string{"ginger-canyon.txt", "velvet-harvest.txt"}
	f := newOpenFixture(t, files, nil)
	f.selectNames(files[0])
	selectEntryByName(t, f.app, files[1])
	f.app.dispatch(keymap.ActionNavOpen)
	f.drainUntil(t, f.launchReported)
	if got := f.openedBase(); !slices.Equal(got, files[:1]) {
		t.Fatalf("opened %v, want %v", got, files[:1])
	}
}

func TestNavOpenDirectoriesOnlySelectionEntersCursorDirectory(t *testing.T) {
	f := newOpenFixture(t, nil, []string{"ripple-summit", "cinder-meadow"})
	f.selectNames("ripple-summit")
	selectEntryByName(t, f.app, "cinder-meadow")
	f.app.dispatch(keymap.ActionNavOpen)
	want := filepath.Join(f.root, "cinder-meadow")
	f.drainUntil(t, func() bool { return f.app.focusedPanel().PathString() == want })
	if len(f.launches) != 0 || len(f.opened) != 0 {
		t.Fatalf("opened files: launches=%v opened=%v", f.launches, f.opened)
	}
}

func TestNavOpenWithoutSelectionOpensCursorFile(t *testing.T) {
	files := []string{"quill-thunder.txt", "amber-gravel.txt"}
	f := newOpenFixture(t, files, nil)
	selectEntryByName(t, f.app, files[1])
	f.app.dispatch(keymap.ActionNavOpen)
	if len(f.opened) != 1 || filepath.Base(f.opened[0]) != files[1] || len(f.launches) != 0 {
		t.Fatalf("opened=%v launches=%v, want only %s", f.opened, f.launches, files[1])
	}
}
