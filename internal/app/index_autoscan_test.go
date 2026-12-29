package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/fileindex/db"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
)

// autoScanApp indexes root/a (n files) and root/b (one file) with their exact size and mtime, so
// a listing is in sync with the index, and starts both panels browsing with fileindex and
// auto_scan on: the left in a, the right in b.
func autoScanApp(t *testing.T, n int) (app *App, screen tcell.Screen, a, b string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a, b = filepath.Join(root, "a"), filepath.Join(root, "b")
	var batch []db.ScannedFile
	add := func(dir, name string) {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		sum := fmt.Sprintf("%032x", len(batch)+1)
		batch = append(batch, db.ScannedFile{Dir: dir, Name: name, Size: fi.Size(), Mtime: fi.ModTime(), MD5: sum, SHA256: sum + sum})
	}
	for i := range n {
		add(a, fmt.Sprintf("pebble_%03d.txt", i))
	}
	add(b, "anchor.txt")
	dbPath := filepath.Join(t.TempDir(), "index.sqlite")
	d, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Init(); err != nil {
		t.Fatal(err)
	}
	if _, err := d.CommitScanBatch(batch); err != nil {
		t.Fatal(err)
	}
	_ = d.Close()

	screen = newScreen(t, 100, 30)
	opts := testOptions(a)
	opts.Config.FileIndex.Database = dbPath
	opts.Config.FileIndex.AutoScan = true
	opts.Config.FileIndex.StartBrowseWith = true
	app = newTestApp(t, screen, opts)
	t.Cleanup(func() { _ = app.fileIndex.Close() })
	if err := app.navigatePanelToDirectory(ui.SecondaryPanel, b, ""); err != nil {
		t.Fatal(err)
	}
	return app, screen, a, b
}

// runAutoScanLoop handles wakes and job events as the event loop does until cond holds (or fails
// the test after timeout), then keeps going for settle. It reports whether a fileindex scan job
// was ever queued.
func runAutoScanLoop(t *testing.T, app *App, screen tcell.Screen, settle time.Duration, cond func() bool) (scanned bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var settleEnd time.Time
	for {
		for tcelltest.Pending(screen) {
			if ev, ok := tcelltest.Poll(screen).(*tcell.EventInterrupt); ok {
				app.handleInterruptPayload(ev.Data())
			}
		}
		app.jobsCtrl.PollEvents()
		app.reconcileAfterEvent()
		for _, j := range app.jobState.AllJobs() {
			scanned = scanned || j.Type == jobs.TypeTask
		}
		switch {
		case !settleEnd.IsZero():
			if time.Now().After(settleEnd) {
				return scanned
			}
		case cond():
			settleEnd = time.Now().Add(settle)
		case time.Now().After(deadline):
			t.Fatal("timeout waiting for the panels to settle")
		}
		time.Sleep(time.Millisecond)
	}
}

func indexedFiles(t *testing.T, app *App, dir string) int {
	t.Helper()
	d, err := app.fileIndex.DB()
	if err != nil {
		t.Fatal(err)
	}
	files, err := d.DirFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	return len(files)
}

func allIndexed(app *App, id int, want int) bool {
	p := app.panelByID(id)
	n := 0
	for _, e := range p.Entries {
		if e.Name != ".." && e.Type != localfs.EntryDirectory {
			if e.IndexStatus != localfs.IndexStatusIndexed {
				return false
			}
			n++
		}
	}
	return !p.Loading.Pending() && n == want
}

// pc's own moves are followed by the index (Index.Apply), so they never trigger an automatic scan,
// even while the index has yet to follow them when the panels reload.
func TestAutoScanIgnoresOwnMoves(t *testing.T) {
	const n = 50
	app, screen, a, b := autoScanApp(t, n)
	sub := filepath.Join(a, "sorrel")
	if runAutoScanLoop(t, app, screen, 0, func() bool { return allIndexed(app, ui.PrimaryPanel, n) && allIndexed(app, ui.SecondaryPanel, 1) }) {
		t.Fatal("a scan was queued for listings in sync with the index")
	}

	// Make directory and move the selection into it: the parent's drift sees the subdirectory.
	p := app.focusedPanel()
	p.SelectedPaths = map[string]bool{}
	for _, e := range p.Entries {
		if e.Name != ".." {
			p.SelectedPaths[e.Path] = true
		}
	}
	app.dispatch(keymap.ActionFileMkdir)
	for _, r := range filepath.Base(sub) {
		app.dialogCtrl.HandleFileDialogKey(tcell.NewEventKey(tcell.KeyRune, string(r), tcell.ModNone))
	}
	app.model.FileDialog.MkdirAction = dialog.MkdirActionCreateMoveSelect
	app.dialogCtrl.ExecuteFileDialog()
	if runAutoScanLoop(t, app, screen, 400*time.Millisecond, func() bool { return indexedFiles(t, app, sub) == n }) {
		t.Fatal("moving into a new directory queued a scan")
	}

	// Move everything on to the other panel's directory, from inside the subdirectory.
	if err := app.navigatePanelToDirectory(ui.PrimaryPanel, sub, ""); err != nil {
		t.Fatal(err)
	}
	if runAutoScanLoop(t, app, screen, 0, func() bool { return allIndexed(app, ui.PrimaryPanel, n) }) {
		t.Fatal("entering the subdirectory queued a scan")
	}
	var srcs []string
	for _, e := range app.focusedPanel().Entries {
		if e.Name != ".." {
			srcs = append(srcs, e.Path)
		}
	}
	if !app.dialogCtrl.AddTransferJob(jobs.TypeMove, srcs, b, false, app.dialogCtrl.TransferPreserveFromConfig(), true) {
		t.Fatal(app.model.Message)
	}
	if runAutoScanLoop(t, app, screen, 400*time.Millisecond, func() bool { return allIndexed(app, ui.SecondaryPanel, n+1) }) {
		t.Fatal("moving into the other panel's directory queued a scan")
	}
	if got := indexedFiles(t, app, b); got != n+1 {
		t.Fatalf("index holds %d files in b, want %d", got, n+1)
	}
}

// A change made outside pc still triggers the scan.
func TestAutoScanFollowsOutsideChange(t *testing.T) {
	app, screen, a, _ := autoScanApp(t, 3)
	runAutoScanLoop(t, app, screen, 0, func() bool { return allIndexed(app, ui.PrimaryPanel, 3) })
	if err := os.WriteFile(filepath.Join(a, "thistle.txt"), []byte("thistle"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = app.focusedPanel().Refresh(app.panelViewportRows(ui.PrimaryPanel))
	if !runAutoScanLoop(t, app, screen, 0, func() bool { return allIndexed(app, ui.PrimaryPanel, 4) }) {
		t.Fatal("a file created outside pc queued no scan")
	}
}
