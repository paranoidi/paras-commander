package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/paranoidi/paras-commander/internal/diskusage"
	"github.com/paranoidi/paras-commander/internal/fsbackend"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/ui"
)

// addRunningJobOn is addPausedJobOn with the job marked running (no worker holds it).
func addRunningJobOn(t *testing.T, app *App, dir string) {
	t.Helper()
	addJobOn(t, app, dir, jobs.TypeCopy, jobs.StatusRunning)
}

// addPausedJobOn enqueues a paused (so the worker never picks it up, but it still counts as
// unfinished work) copy job whose source and destination live under dir, giving the job real
// cached VolumeDevs for dir's device.
func addPausedJobOn(t *testing.T, app *App, dir string) {
	t.Helper()
	addJobOn(t, app, dir, jobs.TypeCopy, jobs.StatusPaused)
}

func addJobOn(t *testing.T, app *App, dir string, typ jobs.Type, status jobs.Status) {
	t.Helper()
	src := filepath.Join(dir, "contend-source.dat")
	dst := filepath.Join(dir, "contend-target")
	if err := os.WriteFile(src, []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	job := &jobs.Job{
		ID:          "contend",
		Type:        typ,
		Status:      status,
		Sources:     pathloc.PathsForTest(src),
		Destination: pathloc.MustParse(dst),
	}
	app.jobState.AddJob(job)
	if len(job.VolumeDevs) == 0 {
		t.Fatal("job cached no volume devs; contention test cannot run")
	}
	if !app.pathVolumeContendsWithActiveJob(dir) {
		t.Fatal("dir should contend with the job")
	}
}

func TestSelectionSizeScanRunsOnJobContendedVolume(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "thicket")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "acorn.dat"), make([]byte, 64), 0o644); err != nil {
		t.Fatal(err)
	}

	app := testAppMinimal(t)
	app.model.ViewMode = ui.ViewBrowser
	app.disk.engine = diskusage.New()
	app.applyDiskUsageConfig()
	addPausedJobOn(t, app, dir)
	app.model.Primary = panel.State{
		Path:             pathloc.MustParse(dir),
		Entries:          []localfs.Entry{{Name: "thicket", Path: sub, Type: localfs.EntryDirectory}},
		SelectedPaths:    map[string]bool{sub: true},
		SelectedDirPaths: map[string]bool{sub: true},
	}

	app.reconcileSelectionSizeScans(ui.PrimaryPanel)
	waitForSelectionSizeScanFP(t, app, ui.PrimaryPanel)
	if app.panelInst(ui.PrimaryPanel).selectionSizeScanFP == "" {
		t.Fatal("scan was dropped while a job shares the volume")
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := app.disk.engine.ByteSize(sub); ok {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if size, ok := app.disk.engine.ByteSize(sub); !ok || size != 64 {
		t.Fatalf("ByteSize = %d, %v; want 64, true while the job is unfinished", size, ok)
	}
	if !app.pathVolumeContendsWithActiveJob(dir) {
		t.Fatal("job must still be unfinished")
	}
}

func TestGitStatusSchedulerSkipsJobContendedVolume(t *testing.T) {
	app := testAppMinimal(t)
	dir := t.TempDir()
	schedule := app.gitStatusScheduler(ui.PrimaryPanel)
	req := panel.GitStatusRequest{WorkRoot: dir, ListDir: dir}

	if !schedule(req) {
		t.Fatal("git status should be scheduled with no unfinished jobs")
	}

	addPausedJobOn(t, app, dir)

	if schedule(req) {
		t.Fatal("git status must not be scheduled for a job-contended volume")
	}
}

func TestSchedulePanelListingRefreshSkipsJobContendedVolume(t *testing.T) {
	app := testAppMinimal(t)
	p := app.panelByID(ui.PrimaryPanel)
	addRunningJobOn(t, app, p.PathString())

	app.schedulePanelListingRefresh(ui.PrimaryPanel)

	if app.panelInst(ui.PrimaryPanel).panelRefreshInFlight.Load() {
		t.Fatal("contended panel refresh must not flip the in-flight flag")
	}
}

// A task job (a fileindex scan) or a paused transfer on the volume must not freeze the listing:
// files created meanwhile would not show until it ends.
func TestSchedulePanelListingRefreshRunsBesideTaskOrIdleJob(t *testing.T) {
	for _, c := range []struct {
		name   string
		typ    jobs.Type
		status jobs.Status
	}{
		{"running task", jobs.TypeTask, jobs.StatusRunning},
		{"paused copy", jobs.TypeCopy, jobs.StatusPaused},
	} {
		t.Run(c.name, func(t *testing.T) {
			app := testAppMinimal(t)
			p := app.panelByID(ui.PrimaryPanel)
			addJobOn(t, app, p.PathString(), c.typ, c.status)
			fetched := make(chan struct{}, 1)
			orig := fetchListingForPanelRefresh
			fetchListingForPanelRefresh = func(context.Context, panel.ListingRefreshSnapshot) ([]fsbackend.Entry, pathloc.Path, bool, bool, error) {
				fetched <- struct{}{}
				return nil, pathloc.Path{}, false, false, context.Canceled
			}
			t.Cleanup(func() { fetchListingForPanelRefresh = orig })

			app.schedulePanelListingRefresh(ui.PrimaryPanel)

			select {
			case <-fetched:
			case <-time.After(5 * time.Second):
				t.Fatal("panel refresh beside the job did not list")
			}
		})
	}
}
