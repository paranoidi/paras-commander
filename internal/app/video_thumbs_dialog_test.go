package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	previewctrl "github.com/paranoidi/paras-commander/internal/apphandler/preview"
	"github.com/paranoidi/paras-commander/internal/jobs"
)

func TestVideoThumbsDialogQueuesJob(t *testing.T) {
	bin := t.TempDir()
	for _, tool := range []string{"ffmpeg", "ffprobe"} { // found on PATH, fail when run
		if err := os.WriteFile(filepath.Join(bin, tool), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "lantern.mkv"))
	app := newApp(t, newScreen(t, 80, 24), dir)
	open := func() {
		t.Helper()
		app.handleKey(tcell.NewEventKey(tcell.KeyRune, "V", tcell.ModAlt))
		if !app.model.VideoThumbsDialog.Open {
			t.Fatalf("dialog did not open: %q", app.model.Message)
		}
	}

	open()
	app.handleKey(tcell.NewEventKey(tcell.KeyEscape, "", tcell.ModNone))
	if app.model.VideoThumbsDialog.Open || len(app.jobState.AllJobs()) != 0 {
		t.Fatal("Esc must close the dialog without a job")
	}

	open()
	deadline := time.Now().Add(5 * time.Second)
	for !app.model.VideoThumbsDialog.Counts.Done && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
		app.previewCtrl.HandleVideoThumbsScan()
	}
	if !app.handleInterruptPayload(previewctrl.VideoThumbsScanPayload{}).didRender {
		t.Fatal("a scan update must repaint the open dialog")
	}
	if c := app.model.VideoThumbsDialog.Counts; c.Videos != 1 || c.Missing() != 1 {
		t.Fatalf("counts = %+v, want 1 video to generate", c)
	}
	app.handleKey(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone))
	all := app.jobState.AllJobs()
	if app.model.VideoThumbsDialog.Open || len(all) != 1 || all[0].Type != jobs.TypeTask {
		t.Fatalf("Generate queued %d jobs, want one task job", len(all))
	}
	if app.handleInterruptPayload(previewctrl.VideoThumbsScanPayload{}).didRender {
		t.Fatal("a scan taken over by its job must not repaint")
	}
}
