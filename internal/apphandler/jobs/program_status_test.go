package jobs

import (
	"context"
	"testing"
	"time"

	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/ui"
)

func TestProgramStatusMapping(t *testing.T) {
	t.Parallel()
	job := func(id string, status jobs.Status) *jobs.Job {
		return &jobs.Job{
			ID: id, Type: jobs.TypeCopy, Status: status,
			Sources: pathloc.PathsForTest("/orchard/meadow"), Destination: pathloc.PathsForTest("/harbor")[0],
			TotalBytes: 200, DoneBytes: 101, TotalsComplete: true,
		}
	}
	event := func(h *Handler, typ jobs.EventType, id, errMsg string) {
		h.state.ApplyEvent(jobs.Event{Type: typ, JobID: id, Error: errMsg, DoneBytes: 200})
		h.recordOutcome(jobs.Event{Type: typ, JobID: id, Error: errMsg})
	}
	// park runs a worker whose transfer waits on req, the only way into the waiting-blocker list.
	park := func(h *Handler, req jobs.BlockerRequest) {
		h.state.SetTransferFunc(func(_ context.Context, _ *jobs.Job, _ func(jobs.Event), wait func(jobs.BlockerRequest) jobs.BlockerAnswer) error {
			wait(req)
			return nil
		})
		stop := make(chan struct{})
		t.Cleanup(func() { close(stop) })
		h.state.StartWorker(stop)
		h.state.AddJob(job("parked", jobs.StatusQueued))
		for deadline := time.Now().Add(5 * time.Second); h.state.FirstWaitingBlockerJob() == nil; {
			if time.Now().After(deadline) {
				t.Fatal("job never parked on a blocker")
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	enqueue := func(h *Handler, j ...*jobs.Job) {
		for _, one := range j {
			h.state.Queue().Enqueue(one)
		}
	}
	idle := ProgramStatus{State: ProgramStateIdle, Progress: -1}
	failed := ProgramStatus{State: ProgramStateError, Msg: "quartz broke", Progress: -1}

	tests := []struct {
		name  string
		setup func(h *Handler)
		want  ProgramStatus
	}{
		{"nothing", func(*Handler) {}, idle},
		{"paused only", func(h *Handler) { enqueue(h, job("a", jobs.StatusPaused)) }, idle},
		{"running", func(h *Handler) {
			enqueue(h, job("a", jobs.StatusRunning), job("b", jobs.StatusQueued))
		}, ProgramStatus{State: ProgramStateWorking, Msg: "Copying meadow to /harbor (1 queued)", Progress: 50}},
		{"queued only", func(h *Handler) {
			enqueue(h, job("a", jobs.StatusQueued))
		}, ProgramStatus{State: ProgramStateWorking, Msg: "Copying meadow to /harbor", Progress: -1}},
		{"scanning beside paused", func(h *Handler) {
			enqueue(h, job("a", jobs.StatusPaused), job("b", jobs.StatusScanning))
		}, ProgramStatus{State: ProgramStateWorking, Msg: "Copying meadow to /harbor", Progress: -1}},
		{"conflict beats running", func(h *Handler) {
			park(h, jobs.BlockerRequest{Kind: jobs.BlockerKindConflict, Conflict: &jobs.ConflictRequest{Destination: "/harbor/meadow", ExistingDetails: "file exists"}})
			enqueue(h, job("b", jobs.StatusRunning))
		}, ProgramStatus{State: ProgramStateBlocked, Kind: "permission", Msg: "Copy: file exists: meadow", Progress: 50}},
		{"disk space", func(h *Handler) {
			park(h, jobs.BlockerRequest{Kind: jobs.BlockerKindDiskSpace, DiskSpace: &jobs.DiskSpaceBlockerRequest{}})
		}, ProgramStatus{State: ProgramStateBlocked, Kind: "permission", Msg: "Copy: not enough disk space", Progress: 50}},
		{"password", func(h *Handler) {
			park(h, jobs.BlockerRequest{Kind: jobs.BlockerKindPermission, Permission: &jobs.PermissionBlocker{Path: "/harbor/meadow"}})
		}, ProgramStatus{State: ProgramStateBlocked, Kind: "auth", Msg: "Copy: permission denied: meadow", Progress: 50}},
		{"sudo without password", func(h *Handler) {
			park(h, jobs.BlockerRequest{Kind: jobs.BlockerKindPermission, Permission: &jobs.PermissionBlocker{Path: "/harbor/meadow", NoPassword: true}})
		}, ProgramStatus{State: ProgramStateBlocked, Kind: "permission", Msg: "Copy: permission denied: meadow", Progress: 50}},
		{"completed", func(h *Handler) {
			enqueue(h, job("a", jobs.StatusRunning))
			event(h, jobs.EventCompleted, "a", "")
		}, ProgramStatus{State: ProgramStateDone, Msg: "Copy completed", Progress: -1}},
		{"error outlives a later completion", func(h *Handler) {
			enqueue(h, job("a", jobs.StatusRunning), job("b", jobs.StatusRunning))
			event(h, jobs.EventFailed, "a", "quartz broke")
			event(h, jobs.EventCompleted, "b", "")
		}, failed},
		{"acknowledged", func(h *Handler) {
			enqueue(h, job("a", jobs.StatusRunning))
			event(h, jobs.EventFailed, "a", "quartz broke")
			h.AcknowledgeOutcome()
		}, idle},
		{"recorded rename", func(h *Handler) {
			h.state.AddFinishedJob(&jobs.Job{ID: "a", Type: jobs.TypeRename})
		}, idle},
	}
	for _, tc := range tests {
		h := &Handler{state: jobs.NewState(), model: &ui.Model{}}
		tc.setup(h)
		if got := h.ProgramStatus(); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
	// The blocker details may not be there yet; the job still counts as blocked.
	if got := blockedProgramStatus(job("a", jobs.StatusWaitingDecision)); got.State != ProgramStateBlocked || got.Kind != "permission" {
		t.Errorf("no blocker details: got %+v", got)
	}
}
