package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
)

func installJobBlockerTransferFunc(app *App) {
	app.jobState.SetTransferFunc(func(ctx context.Context, job *jobs.Job, emit func(jobs.Event), waitBlocker func(jobs.BlockerRequest) jobs.BlockerAnswer) error {
		_ = waitBlocker(jobs.BlockerRequest{
			Kind: jobs.BlockerKindConflict,
			Conflict: &jobs.ConflictRequest{
				Source:      job.Sources[0].String(),
				Destination: job.Destination.String() + "/x",
			},
		})
		return nil
	})
}

func waitJobsWaitingDecision(t *testing.T, app *App, want int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		app.jobsCtrl.PollEvents()
		if app.jobState.JobsWaitingDecision() >= want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for JobsWaitingDecision>=%d (got %d)", want, app.jobState.JobsWaitingDecision())
}

// TestHandleKeyCtrlQOpensJobBlockerDialog exercises the quick-blocker dialog through the real
// App key-dispatch path (keymap.Global lookup -> handleKey), which needs a full App rather than
// the jobs handler in isolation. Handler-level blocker dialog behavior (open/postpone/confirm/
// chain) is covered in internal/apphandler/jobs/blocker_dialog_test.go.
func TestHandleKeyCtrlQOpensJobBlockerDialog(t *testing.T) {
	app := testAppMinimal(t)
	installJobBlockerTransferFunc(app)

	app.jobState.AddJob(&jobs.Job{
		ID:          "ctrlq",
		Type:        jobs.TypeCopy,
		Status:      jobs.StatusQueued,
		Sources:     pathloc.PathsForTest("/src/q"),
		Destination: pathloc.MustParse("/dst"),
	})
	waitJobsWaitingDecision(t, app, 1)

	for _, tc := range []struct {
		name string
		ev   *tcell.EventKey
	}{
		{"KeyCtrlQ", tcell.NewEventKey(tcell.KeyCtrlQ, "", tcell.ModNone)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app.model.ConflictDialog = dialog.ConflictDialogState{}
			if id, ok := app.keys.Global.Lookup(tc.ev); !ok || id != keymap.ActionJobsAnswerBlocker {
				t.Fatalf("Ctrl+Q lookup = %q %v, want jobs.answer-blocker", id, ok)
			}
			quit, rendered := app.handleKey(tc.ev)
			if quit {
				t.Fatal("handleKey quit")
			}
			if !rendered {
				t.Fatal("handleKey should render")
			}
			if !app.model.ConflictDialog.Open {
				t.Fatal("ConflictDialog not open after Ctrl+Q")
			}
		})
	}
}

func TestClickOnDecisionPillOpensJobBlockerDialog(t *testing.T) {
	app := tallMouseTestApp(t)
	installJobBlockerTransferFunc(app)
	app.jobState.AddJob(&jobs.Job{
		ID:          "pill",
		Type:        jobs.TypeCopy,
		Status:      jobs.StatusQueued,
		Sources:     pathloc.PathsForTest("/src/orchard"),
		Destination: pathloc.MustParse("/dst"),
	})
	t.Cleanup(func() {
		app.jobState.SubmitBlockerAnswer("pill", jobs.BlockerAnswer{Decision: jobs.DecisionCancel})
	})
	waitJobsWaitingDecision(t, app, 1)
	// A quiet pill and a pin badge ahead of the decision pill must not shift the hit.
	app.jobState.AddJob(&jobs.Job{
		ID:          "other",
		Type:        jobs.TypeCopy,
		Status:      jobs.StatusPaused,
		Sources:     pathloc.PathsForTest("/src/lantern"),
		Destination: pathloc.MustParse("/elsewhere"),
	})
	app.model.PinnedItems = append(app.model.PinnedItems, ui.PinnedItem{Path: "/pinned"})
	app.render()

	pill := string(app.styles.IconMenuPillLeft()) + string(app.styles.IconMenuJob(string(jobs.StatusWaitingDecision))) + " 1" + string(app.styles.IconMenuPillRight())
	x, y := screenTextCell(t, app, pill)
	click(app, x-1, y, tcell.Button1)
	click(app, x+5, y, tcell.Button1)
	if app.model.ConflictDialog.Open {
		t.Fatal("a click beside the pill opened the dialog")
	}
	click(app, x, y, tcell.Button1)
	if !app.model.ConflictDialog.Open || app.model.ConflictDialog.JobID != "pill" {
		t.Fatalf("conflict dialog = %+v, want open for the waiting job", app.model.ConflictDialog)
	}
	app.jobsCtrl.DialogCancel()
	app.render()
	click(app, x+4, y, tcell.Button1)
	if !app.model.ConflictDialog.Open {
		t.Fatal("a click on the pill's right cap did not open the dialog")
	}
}

func TestClickOnFailedOrPausedPillOpensJobsView(t *testing.T) {
	for _, tc := range []struct{ start, pill jobs.Status }{
		{jobs.StatusQueued, jobs.StatusFailed},
		{jobs.StatusPaused, jobs.StatusPaused},
	} {
		t.Run(string(tc.pill), func(t *testing.T) {
			app := tallMouseTestApp(t)
			app.jobState.SetTransferFunc(func(context.Context, *jobs.Job, func(jobs.Event), func(jobs.BlockerRequest) jobs.BlockerAnswer) error {
				return errors.New("disk on fire")
			})
			app.jobState.AddJob(&jobs.Job{
				ID:          "orchard",
				Type:        jobs.TypeCopy,
				Status:      tc.start,
				Sources:     pathloc.PathsForTest("/src/orchard"),
				Destination: pathloc.MustParse("/dst"),
			})
			deadline := time.Now().Add(3 * time.Second)
			for app.model.MenuBarJobs.Groups == nil || app.model.MenuBarJobs.Groups[0].Status != string(tc.pill) {
				if time.Now().After(deadline) {
					t.Fatalf("no %s job in the menu bar: %+v", tc.pill, app.model.MenuBarJobs.Groups)
				}
				time.Sleep(5 * time.Millisecond)
				app.jobsCtrl.PollEvents()
				app.render()
			}
			for range 2 { // the second click, in the jobs view, must not close it
				x, y := screenTextCell(t, app, string(app.styles.IconMenuJob(string(tc.pill)))+" 1")
				click(app, x, y, tcell.Button1)
				if app.model.ViewMode != ui.ViewJobs {
					t.Fatalf("view mode = %v, want the jobs view", app.model.ViewMode)
				}
			}
		})
	}
}
