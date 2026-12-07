package app

import (
	"testing"

	"github.com/paranoidi/paras-commander/internal/pathloc"

	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/ui"
)

func TestDrainDiscardProgressEventsAppliesNonProgress(t *testing.T) {
	t.Parallel()
	app := testAppMinimal(t)
	app.model.ViewMode = ui.ViewBrowser
	root := t.TempDir()
	job := &jobs.Job{ID: "j1", Type: jobs.TypeCopy, Status: jobs.StatusRunning, Sources: pathloc.PathsForTest(root)}
	app.jobState.Queue().Enqueue(job)
	app.jobState.QueueTestEvent(jobs.Event{Type: jobs.EventProgress, JobID: "j1"})
	app.jobState.QueueTestEvent(jobs.Event{
		Type:   jobs.EventJobBlockerRequest,
		JobID:  "j1",
		Status: jobs.StatusWaitingDecision,
	})
	app.jobsCtrl.DrainDiscardProgressEvents()
	var found *jobs.Job
	for _, j := range app.jobState.AllJobs() {
		if j.ID == "j1" {
			found = j
			break
		}
	}
	if found == nil || found.Status != jobs.StatusWaitingDecision {
		t.Fatalf("job status = %v, want %s", found, jobs.StatusWaitingDecision)
	}
}
