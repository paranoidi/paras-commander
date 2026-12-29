package jobs

import (
	"slices"
	"time"
)

// statusMoves lists the statuses each unfinished status can change to; a finished job never changes
// (a retry is a new Job, RetryClone). A started job is queued while it waits for the transfer lease
// (State.resumeRun), so running and decision lead back to queued.
var statusMoves = map[Status][]Status{
	StatusScanning:        {StatusQueued, StatusPaused, StatusCanceling, StatusFailed, StatusCanceled},
	StatusQueued:          {StatusRunning, StatusPaused, StatusCanceling, StatusCanceled},
	StatusPaused:          {StatusQueued, StatusCanceled},
	StatusRunning:         {StatusWaitingDecision, StatusQueued, StatusCanceling, StatusCompleted, StatusFailed, StatusCanceled},
	StatusWaitingDecision: {StatusRunning, StatusQueued, StatusCanceling, StatusCompleted, StatusFailed, StatusCanceled},
	StatusCanceling:       {StatusCompleted, StatusFailed, StatusCanceled},
}

// setStatus is the only writer of a tracked job's Status. It changes nothing and reports false when
// statusMoves does not allow the change, e.g. when a cancel or the end of the run came first;
// setting the current status again is allowed. A finished status also sets FinishedAt. Callers hold
// State.mu.
func (j *Job) setStatus(to Status) bool {
	if j.Status == to {
		return true
	}
	if !slices.Contains(statusMoves[j.Status], to) {
		return false
	}
	j.Status = to
	if to.IsFinished() {
		j.FinishedAt = time.Now()
	}
	return true
}

// midRun reports a job that started and has not finished: it is running, asks something, winds
// down after a cancel, or is queued until it gets the transfer lease back. Callers hold State.mu.
func (j *Job) midRun() bool { return !j.StartedAt.IsZero() && !j.Status.IsFinished() }
