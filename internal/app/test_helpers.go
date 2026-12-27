package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/testutil"
	"github.com/paranoidi/paras-commander/internal/theme"
)

// applyNextInterruptEvent blocks until screen posts an EventInterrupt (e.g. from an async
// scheduler goroutine such as treeChildLoadScheduler/asyncLoadScheduler) and applies it via
// handleInterruptPayload, then runs reconcileAfterEvent — mirroring what Run()'s event loop does
// for every event, interrupts included. That reconcile pass is what retries things like
// ReconcilePendingPanelFocus (rename/mkdir/duplicate's deferred select-and-center) once the async
// reload they were waiting on has just landed. Used by tests that dispatch an action triggering
// async work and need the result (and its follow-on reconcile) applied before asserting on state.
// Toast sweep frames are applied and skipped: they are animation, not the awaited async result.
func applyNextInterruptEvent(t *testing.T, app *App, screen tcell.Screen) {
	t.Helper()
	timeout := time.After(2 * time.Second)
	for {
		done := make(chan tcell.Event, 1)
		go func() { done <- tcelltest.Poll(screen) }()
		select {
		case ev := <-done:
			interruptEv, ok := ev.(*tcell.EventInterrupt)
			if !ok {
				t.Fatalf("PollEvent returned %T, want *tcell.EventInterrupt", ev)
			}
			app.handleInterruptPayload(interruptEv.Data())
			app.reconcileAfterEvent()
			if p, ok := interruptEv.Data().(statusMessagePayload); ok && p.sweepFrame {
				continue
			}
			return
		case <-timeout:
			t.Fatal("timeout waiting for async event")
		}
	}
}

// settleFileOpProbe applies the interrupt events a file operation's worker posts (a pending
// copy/move/duplicate/extract destination probe, or the stat of a selection kept after navigating
// away: the dialog opens or the job queues only once the result is applied on the event loop),
// the way Run() would; it returns at once when nothing is pending.
func settleFileOpProbe(t *testing.T, app *App) {
	t.Helper()
	if !app.dialogCtrl.FileOpPending() {
		return
	}
	drainInterruptEventsUntil(t, app, app.screen, 2*time.Second, func() bool { return !app.dialogCtrl.FileOpPending() })
}

// drainInterruptEventsUntil applies every EventInterrupt currently queued on screen (each via
// handleInterruptPayload + reconcileAfterEvent, same as applyNextInterruptEvent), then checks
// cond; it repeats until cond reports true or timeout elapses, failing the test on timeout. Use
// this instead of applyNextInterruptEvent when the exact number/order of async events an action
// schedules isn't easy to predict — e.g. it races unrelated background events (job progress,
// find-index wake-ups) for the same bounded screen event queue, or depends on generation-counter
// supersession ordering. cond may do its own polling as a side effect (e.g. draining a non-screen
// event source like jobsCtrl) before reporting whether the wait is over.
func drainInterruptEventsUntil(t *testing.T, app *App, screen tcell.Screen, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		for tcelltest.Pending(screen) {
			ev := tcelltest.Poll(screen)
			if interruptEv, ok := ev.(*tcell.EventInterrupt); ok {
				app.handleInterruptPayload(interruptEv.Data())
				app.reconcileAfterEvent()
			}
		}
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("timeout waiting for async event(s) to land")
		}
		time.Sleep(time.Millisecond)
	}
}

// waitDiskUsageScan polls disk usage updates until the scan is idle and cached reports true. The
// state is read before each poll, so the last poll also applies the events of a scan that
// finished since the previous one. cached runs only while the scan is idle and may drain other
// event sources. A timeout fails the test.
func waitDiskUsageScan(t *testing.T, app *App, cached func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		done := !app.diskUsageScanBusy() && cached()
		app.pollDiskUsageUpdates()
		if done {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("disk usage scan did not finish and cache its result: busy=%v", app.diskUsageScanBusy())
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func waitUntilAppJobsFinished(t *testing.T, app *App, d time.Duration) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		idle := true
		for _, j := range app.jobState.AllJobs() {
			if j != nil && !j.Status.IsFinished() {
				idle = false
				break
			}
		}
		if idle {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timeout waiting for jobs to finish")
}

func activateFileMenuItem(t *testing.T, app *App, shortcut rune) {
	t.Helper()
	app.dispatch(keymap.ActionAppOpenMenu)
	app.handleKey(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone))
	quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyRune, string(shortcut), tcell.ModNone))
	if quit {
		t.Fatal("menu item should not quit")
	}
	if app.model.Menu.Open {
		t.Fatal("menu should be closed after activation")
	}
}

func loadTestTheme(t *testing.T) (*theme.Theme, config.Paths) {
	t.Helper()
	data := theme.TestThemeBytes(t, nil)
	dir := t.TempDir()
	path := filepath.Join(dir, "test-theme.toml") //nolint:forbidigo // a file in a test temp directory
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	th, err := theme.LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	paths := config.Paths{ThemesDir: dir}.WithResolvedLocations()
	return &th, paths
}

func testAppMinimal(t *testing.T) *App {
	t.Helper()
	app := newTestApp(t, newScreen(t, 80, 24), testOptions(t.TempDir()))
	// The persistent subshell would grab a real PTY and /dev/tty under a fake screen.
	app.config.Shell.Persistent = false
	return app
}

// testOptions returns the Options an app-level test starts from: cwd fixed at dir with the
// built-in default config. Callers tweak the returned struct before passing it to newTestApp.
func testOptions(dir string) Options {
	cfg := config.Default()
	// Never let a test open the user's real fileindex database; tests that need one set this.
	cfg.FileIndex.Database = filepath.Join(dir, ".no-fileindex", "index.sqlite") //nolint:forbidigo // a file in a test temp directory
	// Watch wakeups would race the tests that wait for one specific async event; the watcher's
	// own tests turn it on.
	cfg.Panels.WatchDirectories = false
	return Options{
		CWD:    func() (string, error) { return dir, nil },
		Config: cfg,
	}
}

// newTestApp builds an App and lands both panels' startup listings. Production does the latter
// from Run() (see loadStartupPanelListings); tests never reach Run(), so panels built by
// NewWithOptions are empty until settleStartupPanelListings runs. Build test apps through here
// rather than calling New/NewWithOptions directly, so that rule lives in one place.
func newTestApp(t *testing.T, screen tcell.Screen, opts Options) *App {
	t.Helper()
	app, err := NewWithOptions(screen, opts)
	if err != nil {
		t.Fatalf("NewWithOptions: %v", err)
	}
	settleStartupPanelListings(t, app)
	// A test that writes somewhere unwritable must fail, not park its job on a sudo prompt.
	app.jobState.SetElevate(false)
	t.Cleanup(func() {
		app.stopWorker()
		app.listingFetches.Wait()
	})
	return app
}

// settleStartupPanelListings applies both panels' first directory listing synchronously.
// Startup schedules it through the same off-the-UI-thread path as every later navigation (see
// App.loadStartupPanelListings), so a test that inspects entries right after building an App has
// to land it first; doing that here rather than pumping the interrupt queue keeps tests
// deterministic and leaves the event queue untouched. Bumping the generation counter first makes
// applyPanelAsyncLoad drop the in-flight scheduled result as superseded.
func settleStartupPanelListings(t *testing.T, app *App) {
	t.Helper()
	for i, p := range []*panel.State{&app.model.Primary, &app.model.Secondary} {
		app.panelInst(i).panelAsyncLoadGen.Add(1)
		// A start-path or chooser navigation scheduled during construction is still in flight;
		// land that target rather than the pre-navigation path.
		target := p.PathString()
		if p.ListingPending && p.ListingPendingPath != "" {
			target = p.ListingPendingPath
		}
		sched := p.ScheduleAsyncLoad
		p.ScheduleAsyncLoad = nil
		p.ListingPending = false
		p.ListingPendingPath = ""
		err := p.Load(target)
		p.ScheduleAsyncLoad = sched
		if err != nil {
			t.Fatalf("startup listing for panel %d: %v", i, err)
		}
	}
}

// losslessSim is a test screen whose event queue behaves like production's: the embedded
// fake screen is raw (a 10-slot queue that drops when full), and posting and polling go
// through a losslessScreen built around it.
type losslessSim struct {
	tcell.Screen
	l *losslessScreen
}

func (s losslessSim) PostEvent(ev tcell.Event) error { return s.l.PostEvent(ev) }
func (s losslessSim) PollEvent() tcell.Event         { return s.l.PollEvent() }
func (s losslessSim) HasPendingEvent() bool          { return s.l.HasPendingEvent() }

func newScreen(t *testing.T, w, h int) tcell.Screen {
	sim := tcelltest.NewScreen(t, w, h)
	return losslessSim{Screen: sim, l: newLosslessScreen(sim)}
}

func newApp(t *testing.T, screen tcell.Screen, dir string) *App {
	t.Helper()
	app := newTestApp(t, screen, testOptions(dir))
	app.config.UI.KeyRepeatDebounceMS = 0
	// The persistent subshell would grab a real PTY and /dev/tty under a fake screen.
	app.config.Shell.Persistent = false
	// Registered after newTestApp's stopWorker cleanup, so LIFO order flushes before stopping.
	t.Cleanup(func() {
		if !app.jobStopOnce {
			flushBackgroundJobs(t, app)
		}
	})
	return app
}

func screenLine(screen tcell.Screen, y, width int) string {
	return tcelltest.TextAt(screen, 0, y, width)
}

func writeFile(t *testing.T, path string) {
	testutil.WriteFile(t, path)
}

// flushBackgroundJobs drains job events until every job is done and its events are applied.
// A run sets the job's final status before it queues the terminal event, so a finished status
// alone is not enough: it waits for the run goroutines too (jobs.State.RunsInFlight), then
// drains what they queued.
func flushBackgroundJobs(t *testing.T, app *App) {
	t.Helper()
	const maxIter = 2000
	for i := 0; i < maxIter; i++ {
		app.jobsCtrl.PollEvents()
		busy := app.jobState.RunsInFlight() > 0
		for _, j := range app.jobState.AllJobs() {
			switch j.Status {
			case jobs.StatusScanning, jobs.StatusQueued, jobs.StatusRunning, jobs.StatusWaitingDecision, jobs.StatusCanceling:
				busy = true
			}
			if busy {
				break
			}
		}
		if !busy {
			for app.jobsCtrl.PollEvents() {
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("timed out waiting for jobs to finish")
}

func selectPanelEntryByName(t *testing.T, p *panel.State, name string) {
	t.Helper()
	for i := 0; i < p.VisibleEntryCount(); i++ {
		entry, _, ok := p.VisibleEntry(i)
		if ok && entry.Name == name {
			p.Cursor = i
			return
		}
	}
	t.Fatalf("entry %q not visible in panel %q", name, p.PathString())
}

// resolveSelection gives p an entry for every selected path it does not know, the way the file-op
// dispatch gate does on a worker before an action resolves its source. Tests that open a file-op
// dialog directly (not through the gate) call it after selecting.
func resolveSelection(t *testing.T, p *panel.State) {
	t.Helper()
	meta := map[string]localfs.Entry{}
	for _, path := range p.UnresolvedSelectedPaths() {
		e, err := ops.StatSelectedPath(path)
		if err != nil {
			t.Fatalf("resolve selected path %q: %v", path, err)
		}
		meta[path] = e
	}
	p.MergeOffListingMeta(meta)
}
