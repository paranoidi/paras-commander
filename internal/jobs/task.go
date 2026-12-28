package jobs

import (
	"context"
	"sync"
	"time"

	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

// Task is the work of a task job (a Type that runsTask): a function a built-in feature runs in the
// background with the job queue's progress, cancel and failure handling, but none of a
// transfer's pre-scan, conflicts, undo or pause. A TypeRsync job can be retried (Run runs again);
// a TypeTask job cannot.
type Task struct {
	// Title names the task in the jobs view Details pane (e.g. "fileindex scan").
	Title string
	// Lease serializes tasks: one task per lease name runs at a time. It is independent of the
	// transfer lease, so a task runs beside copies and moves.
	Lease string
	// Run does the work. A context.Canceled (or ErrUserCanceled) return ends the job canceled,
	// any other error failed. r may be called from any goroutine.
	Run func(ctx context.Context, r TaskReporter) error
	// Steps names the task's stages in order (nil = no list); TaskProgress.Step indexes it.
	Steps []string
	// ReportsOwnOutcome marks a task that shows its own result, or follows something that does: the
	// job queue's "Job started" and "Job completed" toasts are omitted (failure and cancel toasts
	// still show).
	ReportsOwnOutcome bool
	// Results is nil until the task has results to look at from the jobs view. It is set and read
	// only on the UI goroutine; the worker never touches it.
	Results *TaskResults
}

// TaskResults is what a finished task leaves to look at from the jobs view.
type TaskResults struct {
	Label string // Details pane summary, e.g. "3 differences"
	Show  func() // opens them; runs on the UI goroutine
}

// TaskProgress is a task's progress: the same fields a transfer reports. TotalFiles 0 means
// unknown; it never shrinks once reported.
type TaskProgress struct {
	TotalFiles int
	DoneFiles  int
	DoneBytes  int64
	// TotalBytes is the byte total when the task knows it (0 = unknown), shown as the byte ratio
	// and bar and used for the ETA. Like TotalFiles it never shrinks once reported.
	TotalBytes  int64
	CurrentPath string
	// Workers is how many parallel workers the task runs now (0 = not reported).
	Workers int
	// Step is the index in Task.Steps of the running stage.
	Step int
}

// TaskReporter receives a task's progress and warnings. Implementations are safe for
// concurrent use.
type TaskReporter interface {
	// Progress reports the task's progress so far; samples are throttled to the jobs scan
	// progress interval, the last one is always delivered with the terminal event.
	Progress(TaskProgress)
	// Warn adds a non-fatal line to the job's Warnings.
	Warn(msg string)
	// StartItem shows the local path in the job's Operations rows as being worked on, beside any
	// others, until RecordItem. A task that never calls it shows TaskProgress.CurrentPath there.
	StartItem(path string)
	// RecordItem adds the outcome of one item, the local path, to the job's Operations rows. It does
	// not fail the job: the result of Run decides that.
	RecordItem(path string, res ops.ItemResult, reason string)
	// FinishSource marks source i (an index into Job.Sources) done, so its file-list mark
	// clears from the rows that have settled while the task works on the others (every source
	// starts with the task, Job.StartAllSources).
	FinishSource(i int)
	// Journal files steps as the job's undo journal, so a job of a journaled type
	// (NewRenameTaskJob) is undoable.
	Journal(steps []ops.UndoStep)
}

// NewRenameTaskJob builds a queued TypeRename job for task, which renames src within its
// directory and files its journal (TaskReporter.Journal): the job is the rename's undoable
// jobs-view entry.
func NewRenameTaskJob(task *Task, src pathloc.Path) *Job {
	return newDirTaskJob(TypeRename, task, []pathloc.Path{src}, src.Parent())
}

// NewRsyncJob builds a queued TypeRsync job for task: sources are read and dest (a directory)
// written, like a transfer's, for the path marks and volume contention.
func NewRsyncJob(task *Task, sources []pathloc.Path, dest pathloc.Path) *Job {
	return newDirTaskJob(TypeRsync, task, sources, dest)
}

// newDirTaskJob builds a queued task job of type typ that writes into the directory dest.
func newDirTaskJob(typ Type, task *Task, sources []pathloc.Path, dest pathloc.Path) *Job {
	job := NewTaskJob(task, sources)
	job.Type = typ
	job.Destination = dest
	job.DestIsDir = true
	return job
}

// NewTaskJob builds a queued TypeTask job for task. sources are the paths the task works on:
// they drive path marks and volume contention like a transfer's sources.
func NewTaskJob(task *Task, sources []pathloc.Path) *Job {
	return &Job{
		ID:      NewJobID(),
		Type:    TypeTask,
		Status:  StatusQueued,
		Sources: sources,
		Task:    task,
	}
}

// taskLeaseUnlocked returns the mutex for a task lease name, creating it. Caller must hold s.mu.
func (s *State) taskLeaseUnlocked(name string) *sync.Mutex {
	if s.taskLeases == nil {
		s.taskLeases = make(map[string]*sync.Mutex)
	}
	l := s.taskLeases[name]
	if l == nil {
		l = &sync.Mutex{}
		s.taskLeases[name] = l
	}
	return l
}

// taskReporter maps a task's reports onto job events and Job.Warnings.
type taskReporter struct {
	s   *State
	job *Job
	min time.Duration
	// ctx is the worker context: once it is done nothing drains the events, so the reporter
	// stops emitting.
	ctx context.Context

	mu       sync.Mutex
	last     TaskProgress
	lastEmit time.Time
	total    int         // TotalFiles last sent as EventPlanTotals
	totalB   int64       // TotalBytes last sent as EventPlanTotals
	trailing *time.Timer // sends a throttled sample when the interval ends (nil: none waiting)
	finished bool        // finish ran: the terminal event follows, so nothing more is sent
}

func (r *taskReporter) Progress(p TaskProgress) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p.TotalFiles = max(p.TotalFiles, r.last.TotalFiles)
	p.TotalBytes = max(p.TotalBytes, r.last.TotalBytes)
	r.last = p
	if wait := r.min - time.Since(r.lastEmit); wait <= 0 {
		r.lastEmit = time.Now()
		r.emitUnlocked()
	} else if r.trailing == nil {
		r.trailing = time.AfterFunc(wait, r.flush)
	}
}

// flush sends the sample held back by the throttle.
func (r *taskReporter) flush() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.trailing = nil
	if !r.finished {
		r.lastEmit = time.Now()
		r.emitUnlocked()
	}
}

// emitUnlocked sends the latest sample: totals first when they grew, then progress. Caller
// holds r.mu, which also orders the events of concurrent reporters.
func (r *taskReporter) emitUnlocked() {
	if r.ctx != nil && r.ctx.Err() != nil {
		return
	}
	if r.last.TotalFiles > r.total || r.last.TotalBytes > r.totalB {
		r.total, r.totalB = r.last.TotalFiles, r.last.TotalBytes
		r.s.emit(Event{Type: EventPlanTotals, JobID: r.job.ID, Status: StatusRunning, TotalFiles: r.total, TotalBytes: r.totalB})
	}
	r.s.emit(Event{
		Type:        EventProgress,
		JobID:       r.job.ID,
		Status:      StatusRunning,
		DoneFiles:   r.last.DoneFiles,
		DoneBytes:   r.last.DoneBytes,
		CurrentPath: r.last.CurrentPath,
		Workers:     r.last.Workers,
		Step:        r.last.Step,
	})
}

func (r *taskReporter) Warn(msg string) {
	r.s.mu.Lock()
	r.job.Warnings = append(r.job.Warnings, msg)
	r.s.mu.Unlock()
}

func (r *taskReporter) StartItem(path string) {
	if src, err := pathloc.Parse(path); err == nil {
		r.job.StartOperation(ops.PlanItem{Src: src})
	}
}

func (r *taskReporter) RecordItem(path string, res ops.ItemResult, reason string) {
	src, err := pathloc.Parse(path)
	if err != nil {
		return
	}
	r.job.RecordOperation(ops.PlanItem{Src: src}, res, reason)
}

// FinishSource sends the latest sample at once, so the file-list marks follow the new source
// phases without waiting for the next progress report.
func (r *taskReporter) FinishSource(i int) {
	r.job.FinishSource(int32(i))
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lastEmit = time.Now()
	r.emitUnlocked()
}

func (r *taskReporter) Journal(steps []ops.UndoStep) {
	if len(steps) > 0 {
		r.s.emit(Event{Type: EventUndoJournal, JobID: r.job.ID, Status: StatusRunning, Undo: steps})
	}
}

// finish flushes the last sample and returns its counts for the terminal event.
func (r *taskReporter) finish() (doneFiles int, doneBytes int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.finished = true
	if r.trailing != nil {
		r.trailing.Stop()
	}
	if r.last != (TaskProgress{}) {
		r.emitUnlocked()
	}
	return r.last.DoneFiles, r.last.DoneBytes
}

// runTask runs a task job's Task and returns its final counts and error.
func (s *State) runTask(ctx context.Context, job *Job) (doneFiles int, doneBytes int64, err error) {
	s.mu.Lock()
	r := &taskReporter{s: s, job: job, min: s.scanConfig.ProgressMinInterval, ctx: s.workerCtx}
	s.mu.Unlock()
	if job.Task != nil && job.Task.Run != nil {
		job.StartAllSources()
		err = job.Task.Run(ctx, r)
	}
	doneFiles, doneBytes = r.finish()
	return doneFiles, doneBytes, err
}
