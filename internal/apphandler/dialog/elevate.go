package dialog

import (
	"context"

	"github.com/paranoidi/paras-commander/internal/fschange"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

// elevatedOpLease serializes the task jobs of retried foreground operations, independent of the
// transfer lease.
const elevatedOpLease = "elevated-op"

// fsCtx returns a background context carrying the fschange sink of a dialog operation (ADR 0023):
// the shared sink and the fileindex (ADR 0028).
func (h *Handler) fsCtx() context.Context {
	return h.withSink(context.Background())
}

func (h *Handler) withSink(ctx context.Context) context.Context {
	return fschange.WithSink(ctx, fschange.Multi(h.fsSink, h.indexSink))
}

// canElevate reports whether a foreground local file operation that failed with err should be
// retried as a job, whose ctx carries the Elevator: [operations] elevate is on and err is a
// permission failure.
func (h *Handler) canElevate(err error) bool {
	return h.jobs != nil && h.host.Config().Operations.Elevate && ops.ElevationCandidate(err)
}

// startElevatedJob queues a task job that reruns a foreground operation with the job's context, so
// a permission-denied step asks through the job blocker (sudo password, Skip, Cancel, Postpone)
// instead of a dialog that would hold the UI. The job reports its own outcome; once run returns,
// result(err) is woken to the UI goroutine, where the operation's usual success and failure
// handling runs. The task carries no sources: it must not mark rows of the file lists.
func (h *Handler) startElevatedJob(title string, run func(ctx context.Context) error, result func(err error) RemoteFileOpPayload) {
	h.jobs.AddTaskJob(h.elevatedTask(title, func(ctx context.Context, _ jobs.TaskReporter) error { return run(ctx) }, result), nil)
}

// elevatedTask is the task startElevatedJob queues, for callers that queue it as another job type.
func (h *Handler) elevatedTask(title string, run func(ctx context.Context, r jobs.TaskReporter) error, result func(err error) RemoteFileOpPayload) *jobs.Task {
	screen := h.screen
	return &jobs.Task{
		Title: title, Lease: elevatedOpLease, ReportsOwnOutcome: true,
		Run: func(ctx context.Context, r jobs.TaskReporter) error {
			err := run(h.withSink(ctx), r)
			if screen != nil {
				p := result(err)
				p.fromJob = true
				_ = tcellshim.Wake(screen, p)
			}
			if ops.IsSkipOrCancel(err) {
				return jobs.ErrUserCanceled
			}
			return err
		},
	}
}
