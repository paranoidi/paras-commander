package jobs

import (
	"fmt"

	"github.com/paranoidi/paras-commander/internal/jobbridge"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

// Program status protocol states.
const (
	ProgramStateIdle    = "idle"
	ProgramStateWorking = "working"
	ProgramStateBlocked = "blocked"
	ProgramStateDone    = "done"
	ProgramStateError   = "error"
)

// ProgramStatus is the whole job queue folded into one program status record.
type ProgramStatus struct {
	State string
	// Kind says what a blocked queue waits for: "permission" (approval) or "auth".
	Kind string
	// Msg holds nothing that changes per progress tick, so reports stay rare.
	Msg string
	// Progress is 0-100, or -1 for none.
	Progress int
}

// ProgramStatus maps the queue to the record to report: blocked, working, the unacknowledged
// outcome, or idle.
func (h *Handler) ProgramStatus() ProgramStatus {
	var running, scanning, queued *jobs.Job
	queuedCount := 0
	// moving: some job's progress is current, so the menu-bar strip is not showing a paused one.
	moving, waitingWithTotals := false, false
	for _, j := range h.state.AllJobs() {
		switch j.Status {
		case jobs.StatusRunning, jobs.StatusCanceling:
			moving = true
			if running == nil {
				running = j
			}
		case jobs.StatusWaitingDecision:
			waitingWithTotals = waitingWithTotals || jobHasProgressTotals(j)
		case jobs.StatusScanning:
			if scanning == nil {
				scanning = j
			}
		case jobs.StatusQueued:
			queuedCount++
			if queued == nil {
				queued = j
			}
		}
	}
	if j := h.state.FirstWaitingBlockerJob(); j != nil {
		st := blockedProgramStatus(j)
		if moving || waitingWithTotals {
			st.Progress = h.programProgress()
		}
		return st
	}
	cur := running
	if cur == nil {
		cur = scanning
	}
	if cur == nil {
		cur = queued
	}
	if cur != nil {
		if cur.Status == jobs.StatusQueued {
			queuedCount--
		}
		st := ProgramStatus{State: ProgramStateWorking, Msg: workingMessage(cur, queuedCount), Progress: -1}
		if moving {
			st.Progress = h.programProgress()
		}
		return st
	}
	if h.outcome.State != "" {
		return h.outcome
	}
	return ProgramStatus{State: ProgramStateIdle, Progress: -1}
}

// AcknowledgeOutcome drops the finished-job report: the user has interacted with pc since.
func (h *Handler) AcknowledgeOutcome() {
	h.outcome = ProgramStatus{}
}

// recordOutcome keeps the finished-job report; a failure is not hidden by a later completion.
func (h *Handler) recordOutcome(ev jobs.Event) {
	if ev.Type != jobs.EventCompleted && ev.Type != jobs.EventFailed {
		return
	}
	if ev.Type == jobs.EventCompleted && h.outcome.State == ProgramStateError {
		return
	}
	job := h.state.Job(ev.JobID)
	if job == nil {
		return
	}
	noun, _ := jobWords(job)
	st := ProgramStatus{State: ProgramStateDone, Msg: noun + " completed", Progress: -1}
	if ev.Type == jobs.EventFailed {
		st.State, st.Msg = ProgramStateError, job.Error
		if st.Msg == "" {
			st.Msg = noun + " failed"
		}
	}
	h.outcome = st
}

// programProgress is the menu-bar strip's progress, so the terminal and the menu bar agree.
func (h *Handler) programProgress() int {
	strip := h.MenuBarStripSnapshot()
	if !strip.HasProgress || strip.ProgressIndeterminate {
		return -1
	}
	return int(min(max(strip.ProgressFrac, 0), 1) * 100)
}

func blockedProgramStatus(j *jobs.Job) ProgramStatus {
	noun, _ := jobWords(j)
	st := ProgramStatus{State: ProgramStateBlocked, Kind: "permission", Msg: noun + ": waiting for an answer", Progress: -1}
	b := j.PendingBlocker
	switch {
	case b == nil:
	case b.Conflict != nil:
		st.Msg = fmt.Sprintf("%s: %s: %s", noun, b.Conflict.ExistingDetails, pathloc.Base(b.Conflict.Destination))
	case b.DiskSpace != nil:
		st.Msg = noun + ": not enough disk space"
	case b.Permission != nil:
		if !b.Permission.NoPassword {
			st.Kind = "auth"
		}
		st.Msg = fmt.Sprintf("%s: permission denied: %s", noun, pathloc.Base(b.Permission.Path))
	}
	return st
}

// jobWords names a job as a noun and as an ongoing activity. Task jobs go by their title.
func jobWords(j *jobs.Job) (noun, activity string) {
	if title := j.Title(); title != "" {
		return title, title
	}
	switch j.Type {
	case jobs.TypeCopy:
		return "Copy", "Copying"
	case jobs.TypeMove:
		return "Move", "Moving"
	case jobs.TypeFlatten:
		return "Flatten", "Flattening"
	case jobs.TypeUnflatten:
		return "Unflatten", "Unflattening"
	case jobs.TypeDelete:
		return "Delete", "Deleting"
	case jobs.TypeExtract:
		return "Extract", "Extracting"
	case jobs.TypeRename:
		return "Rename", "Renaming"
	case jobs.TypeUndo:
		return "Undo", "Undoing"
	default:
		return "Job", "Working on"
	}
}

func workingMessage(j *jobs.Job, queued int) string {
	_, msg := jobWords(j)
	if j.Title() == "" {
		if n := len(j.Sources); n == 1 {
			msg += " " + j.Sources[0].Base()
		} else {
			msg += fmt.Sprintf(" %d %s", n, jobbridge.Plural(n, "item", "items"))
		}
		// An undo job carries its target's destination, which is not where it writes.
		if !j.Destination.IsZero() && j.Type != jobs.TypeUndo {
			msg += " to " + j.Destination.String()
		}
	}
	if queued > 0 {
		msg += fmt.Sprintf(" (%d queued)", queued)
	}
	return msg
}
