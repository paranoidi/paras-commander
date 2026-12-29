package jobs

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/paranoidi/paras-commander/internal/cmdrun"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/oplog"
	"github.com/paranoidi/paras-commander/internal/ops"
)

// State provides a thread-safe view of all tracked jobs for the UI layer.
type State struct {
	// mu is the sole lock for Job lifecycle fields (Status, FinishedAt) and the
	// ownership buckets (active, waitingBlocker, pendingDequeued, finished).
	// Queue methods that read or write those fields are structural primitives
	// called while mu is held (lock order: mu, then Queue.mu for the pointer slice).
	mu    sync.Mutex
	queue *Queue
	// active is the set of currently running jobs (at most one holding the transfer lease, plus
	// any number of jobs that skip the queue — see Job.skipsQueue).
	active []*Job
	// waitingBlocker holds jobs that yielded the lease while awaiting user blocker input (FIFO).
	waitingBlocker []*Job
	finished       []*Job
	// cancelRun maps a running job's ID to its cancel func.
	cancelRun map[string]context.CancelFunc
	// events carries worker-to-app events; overflow holds, in order, the lifecycle events that
	// found it full (guarded by overflowMu). While overflow is non-empty every event goes there, so
	// DrainEvents (channel first, then overflow) keeps emit order. emit never blocks: the UI
	// goroutine that drains events also emits them (AddJob), and a blocking send deadlocked it.
	events     chan Event
	overflowMu sync.Mutex
	overflow   []Event
	// wake unblocks the worker when a job is enqueued while the queue was empty.
	wake chan struct{}

	// transferLease serializes filesystem transfer work across concurrent job goroutines.
	transferLease lease
	// taskLeases serializes jobs that run a Task per Task.Lease name (taskLeaseUnlocked); guarded by mu.
	taskLeases map[string]*sync.Mutex

	// blockerWait maps job ID -> channel for one in-flight blocker prompt per job.
	blockerRegMu sync.Mutex
	blockerWait  map[string]chan BlockerAnswer

	// pendingDequeued lists jobs removed from the FIFO queue but not yet holding the transfer lease.
	// runWorker may dequeue the next runnable job before an earlier runJob goroutine acquires the lease;
	// keeping every dequeued job here ensures AllJobs() stays complete until each runJob claims s.active.
	pendingDequeued []*Job

	// workerCtx is canceled when the worker stop channel fires. Every runJob context is derived
	// from it so a lease-waiting transfer aborts instead of entering TransferFunc after shutdown.
	workerCtx    context.Context
	workerCancel context.CancelFunc
	jobWg        sync.WaitGroup
	runs         atomic.Int32 // job run goroutines that have not returned (RunsInFlight)

	// TransferFunc is called by the worker to copy/move files, allowing tests to inject
	// custom implementations. emit must be used for all job-related UI events (same path as State.emit).
	TransferFunc func(ctx context.Context, job *Job, emit func(Event), waitBlocker func(BlockerRequest) BlockerAnswer) error

	emitMu   sync.RWMutex
	emitHook func(Event)

	throughputChartBin     time.Duration
	throughputChartWindow  time.Duration
	throughputChartEnabled bool
	opLog                  oplog.Config

	// itemFailures counts EventItemFailed emits per job ID so runJob can fail a job whose
	// transfer returned nil without waiting for the UI loop to apply the events.
	failMu       sync.Mutex
	itemFailures map[string]int

	scanConfig ScanConfig
	scanFunc   ScanFunc
	// countFunc sizes a queued move (countQueuedMove); countSlot lets one such count run at a time.
	countFunc  ScanFunc
	countSlot  lease
	scanMu     sync.Mutex
	scanCancel map[string]context.CancelFunc

	// sourceSizeSink, when set, receives a single-source copy job's final counting-walk total
	// (see runJobScan in scan.go), letting the caller feed it into an external cache (e.g. the
	// disk-usage engine) without jobs importing that package.
	sourceSizeSink func(absPath string, files int, bytes int64)

	// elevate is [operations] elevate: every job run then gets an ops.Elevator that asks through
	// the job's permission blocker (SetElevate, guarded by mu).
	elevate bool

	// rateLimiter throttles transfer throughput; a global, session-only setting (not per-job,
	// not persisted). Zero limit means unlimited.
	rateLimiter *RateLimiter
}

// SetTransferRateLimit sets the global transfer rate limit in bytes/sec (0 = unlimited).
func (s *State) SetTransferRateLimit(bps int64) {
	s.rateLimiter.SetLimit(bps)
}

// TransferRateLimit returns the current global transfer rate limit in bytes/sec (0 = unlimited).
func (s *State) TransferRateLimit() int64 {
	return s.rateLimiter.Limit()
}

// Wait blocks until n bytes may be spent under the current transfer rate limit, or ctx is
// canceled. Threaded into internal/ops as a plain func value so internal/ops need not import
// internal/jobs.
func (s *State) Wait(ctx context.Context, n int) error {
	return s.rateLimiter.Wait(ctx, n)
}

// SetThroughputChart configures column duration and history window for the jobs details throughput strip.
// When enabled is false, the chart ticker does not advance strip state.
func (s *State) SetThroughputChart(columnDur, window time.Duration, enabled bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.throughputChartBin = columnDur
	s.throughputChartWindow = window
	s.throughputChartEnabled = enabled
}

// SetOperationLog configures the per-job operation logs created by AddJob: memoryRows before a
// log spills ([jobs].operations_memory_rows) and the session spill directory.
func (s *State) SetOperationLog(memoryRows int, session *oplog.Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.opLog = oplog.Config{MemoryRows: memoryRows, Session: session}
}

// closeOpLogs closes the operation logs of jobs leaving the state.
func closeOpLogs(jobs []*Job) {
	for _, j := range jobs {
		if j != nil && j.Ops != nil {
			j.Ops.Close()
		}
	}
}

// SampleActiveJobThroughput advances the active running job's fixed throughput-column clock to now,
// updating its smoothed DisplaySpeedBPS and (when the chart is enabled) its strip. It is safe and
// expected to call this more often than one column duration; columns close only once each.
// Returns true when a new strip sample was appended (i.e. the chart needs a repaint).
func (s *State) SampleActiveJobThroughput(now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	job := s.leaseHolderUnlocked()
	if job == nil || job.Status != StatusRunning {
		return false
	}
	columnDur := s.throughputChartBin
	if columnDur <= 0 {
		columnDur = time.Duration(config.DefaultThroughputChartColumnMS) * time.Millisecond
	}
	win := s.throughputChartWindow
	if win <= 0 {
		win = time.Duration(config.DefaultThroughputChartWindowSec) * time.Second
	}
	return SampleThroughputColumns(job, now, job.DoneBytes, columnDur, win, s.throughputChartEnabled)
}

// NewState creates a job state manager connected to a fresh queue and worker.
func NewState() *State {
	return &State{
		queue:                  NewQueue(),
		events:                 make(chan Event, 100),
		wake:                   make(chan struct{}, 1),
		blockerWait:            make(map[string]chan BlockerAnswer),
		cancelRun:              make(map[string]context.CancelFunc),
		throughputChartEnabled: true,
		scanCancel:             make(map[string]context.CancelFunc),
		countSlot:              newLease(),
		transferLease:          newLease(),
		rateLimiter:            &RateLimiter{},
		scanConfig:             ScanConfig{}.withDefaults(),
	}
}

// Queue returns the underlying job queue.
func (s *State) Queue() *Queue {
	return s.queue
}

// Events returns the channel on which the worker publishes events. Events that found it full
// wait in the overflow: an application drains with DrainEvents, which returns both in order.
func (s *State) Events() <-chan Event {
	return s.events
}

// DrainEvents returns every queued event in emit order without blocking: the channel's, then
// the overflow's.
func (s *State) DrainEvents() []Event {
	var batch []Event
	for {
		select {
		case ev := <-s.events:
			batch = append(batch, ev)
			continue
		default:
		}
		break
	}
	s.overflowMu.Lock()
	batch = append(batch, s.overflow...)
	s.overflow = nil
	s.overflowMu.Unlock()
	return batch
}

// SetEmitHook registers a callback invoked after each event is queued (DrainEvents returns it).
// The hook runs on the worker goroutine; it must be non-blocking and safe with PollEvent driving apps.
func (s *State) SetEmitHook(fn func(Event)) {
	s.emitMu.Lock()
	s.emitHook = fn
	s.emitMu.Unlock()
}

// dequeueJob removes the first runnable job from the queue and appends it to pendingDequeued
// while it waits for the transfer lease. Caller must not be holding s.mu.
func (s *State) dequeueJob() *Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queue.mu.Lock()
	job := s.queue.dequeueRunnableUnlocked()
	s.queue.mu.Unlock()
	if job != nil {
		s.appendPendingDequeuedUnlocked(job)
	}
	return job
}

func (s *State) appendPendingDequeuedUnlocked(job *Job) {
	if job == nil {
		return
	}
	for _, j := range s.pendingDequeued {
		if j != nil && j.ID == job.ID {
			return
		}
	}
	s.pendingDequeued = append(s.pendingDequeued, job)
}

func (s *State) removePendingDequeuedByID(id string) {
	for i, j := range s.pendingDequeued {
		if j != nil && j.ID == id {
			s.pendingDequeued = append(s.pendingDequeued[:i], s.pendingDequeued[i+1:]...)
			return
		}
	}
}

// activeByIDUnlocked returns the running job with the given ID, or nil. Caller must hold s.mu.
func (s *State) activeByIDUnlocked(id string) *Job {
	for _, j := range s.active {
		if j != nil && j.ID == id {
			return j
		}
	}
	return nil
}

// addActiveUnlocked appends job to the running set if not already present by ID. Caller must hold s.mu.
func (s *State) addActiveUnlocked(job *Job) {
	if job == nil || s.activeByIDUnlocked(job.ID) != nil {
		return
	}
	s.active = append(s.active, job)
}

// removeActiveUnlocked removes the running job with the given ID, reporting whether it was present.
// Caller must hold s.mu.
func (s *State) removeActiveUnlocked(id string) bool {
	for i, j := range s.active {
		if j != nil && j.ID == id {
			s.active = append(s.active[:i], s.active[i+1:]...)
			return true
		}
	}
	return false
}

// leaseHolderUnlocked returns the running job holding the transfer lease, or nil. Caller must hold s.mu.
func (s *State) leaseHolderUnlocked() *Job {
	for _, j := range s.active {
		if j != nil && j.needsTransferLease() {
			return j
		}
	}
	return nil
}

// AddJob adds a job to the queue and emits an enqueued event. A StatusScanning job whose type
// does not pre-scan goes straight to StatusQueued (StatusPaused when PausedAfterScan).
func (s *State) AddJob(job *Job) {
	job.ComputeVolumeDevs()
	if job.Status == StatusScanning && !job.NeedsPreScan() {
		to := StatusQueued
		if job.PausedAfterScan {
			to = StatusPaused
		}
		job.setStatus(to)
	}
	s.mu.Lock()
	if job.Ops == nil {
		cfg := s.opLog
		cfg.Sources = len(job.Sources)
		job.Ops = oplog.New(job.ID, cfg)
		if job.Task != nil {
			job.sourcePhases = newTaskSourceProgress(len(job.Sources))
		} else {
			job.sourcePhases = newSourceProgress(len(job.Sources))
		}
	}
	if job.Type == TypeExtract && job.Output == nil {
		job.Output = &cmdrun.CappedWriter{Max: cmdrun.MaxStreamBytes}
	}
	s.orderAfterUnlocked(job)
	s.queue.Enqueue(job)
	status := job.Status
	count := s.countFunc != nil && job.needsQueuedCount()
	s.mu.Unlock()

	s.emit(Event{
		Type:   EventEnqueued,
		JobID:  job.ID,
		Status: status,
	})
	if count {
		go s.countQueuedMove(job)
	}
	if status == StatusScanning {
		s.startJobScan(job)
		return
	}
	s.signalWorker()
}

func (s *State) signalWorker() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// ActiveJob returns the job currently holding the transfer lease, or nil.
func (s *State) ActiveJob() *Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	job := s.leaseHolderUnlocked()
	if job == nil {
		return nil
	}
	cp := *job
	return &cp
}

// Job returns a copy of the job with id from any bucket, or nil.
func (s *State) Job(id string) *Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	job := s.findJobUnlocked(id)
	if job == nil {
		return nil
	}
	cp := *job
	cp.WaitingFor = job.waitLabel()
	return &cp
}

// JobsWaitingDecision returns the count of jobs blocked on user blocker input.
func (s *State) JobsWaitingDecision() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.waitingBlocker)
}

// FirstWaitingBlockerJob returns a copy of the oldest job in waitingBlocker, or nil.
func (s *State) FirstWaitingBlockerJob() *Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.waitingBlocker) == 0 {
		return nil
	}
	j := s.waitingBlocker[0]
	if j == nil {
		return nil
	}
	cp := *j
	return &cp
}

// HasUnfinishedWork reports whether any job is running or queued and not in a terminal state.
// Jobs kept only in the finished archive do not count.
func (s *State) HasUnfinishedWork() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.active {
		if j != nil && !j.Status.IsFinished() {
			return true
		}
	}
	for _, j := range s.waitingBlocker {
		if j != nil && !j.Status.IsFinished() {
			return true
		}
	}
	for _, j := range s.pendingDequeued {
		if j != nil && !j.Status.IsFinished() {
			return true
		}
	}
	for _, j := range s.queue.AllJobs() {
		if !j.Status.IsFinished() {
			return true
		}
	}
	return false
}

// ResumeJob resumes a paused queued job. Returns false if the job was not found or not paused.
func (s *State) ResumeJob(id string) bool {
	s.mu.Lock()
	s.queue.mu.Lock()
	ok := s.queue.resumePausedJobUnlocked(id)
	s.queue.mu.Unlock()
	s.mu.Unlock()
	if !ok {
		return false
	}
	s.signalWorker()
	return true
}

// PauseQueuedJob pauses a queued job still waiting in the FIFO. Returns false if not found, not
// StatusQueued, or a type that cannot pause (Type.Pausable).
func (s *State) PauseQueuedJob(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j := s.findJobUnlocked(id); j != nil && !j.Type.Pausable() {
		return false
	}
	s.queue.mu.Lock()
	defer s.queue.mu.Unlock()
	return s.queue.pauseQueuedJobUnlocked(id)
}

// SoftStopJob asks a running or waiting-decision job to stop once the file it is working on is
// complete; the run then ends canceled. It returns false for any other job, or a task.
func (s *State) SoftStopJob(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.findJobUnlocked(id)
	if j == nil || !j.Type.SoftStoppable() || (j.Status != StatusRunning && j.Status != StatusWaitingDecision) {
		return false
	}
	j.SoftStop = true
	return true
}

// RetryJob re-queues a failed or canceled job as a fresh run with the same ID and spec.
// Returns false when id is not such a job.
func (s *State) RetryJob(id string) bool {
	s.mu.Lock()
	job := s.findJobUnlocked(id)
	if job == nil || !job.Status.IsRetryable() || !job.Type.Retryable() {
		s.mu.Unlock()
		return false
	}
	for i, j := range s.finished {
		if j != nil && j.ID == id {
			s.finished = append(s.finished[:i], s.finished[i+1:]...)
			break
		}
	}
	clone := job.RetryClone()
	s.mu.Unlock()
	// Scan failures stay in the FIFO with StatusFailed; drop a stray queue entry if present.
	s.queue.RemoveJobByID(id)

	s.takeItemFailures(id) // drop a stale count from a run that never reached runJob's end
	s.AddJob(clone)
	return true
}

// AddFinishedJob records an operation that already ran (a rename) as a completed job.
func (s *State) AddFinishedJob(job *Job) {
	job.Status = StatusCompleted
	job.FinishedAt = time.Now()
	s.mu.Lock()
	s.finished = append(s.finished, job)
	s.mu.Unlock()
}

// EnqueueUndo queues a TypeUndo job reversing job id's journal. It returns false when the job is
// not Undoable or an undo of it is already unfinished.
func (s *State) EnqueueUndo(id string) (*Job, bool) {
	target := s.Job(id)
	if target == nil || !target.Undoable() {
		return nil, false
	}
	for _, j := range s.AllJobs() {
		if j.Type == TypeUndo && j.UndoOf == id && !j.Status.IsFinished() {
			return nil, false
		}
	}
	job := &Job{
		ID:          NewJobID(),
		Type:        TypeUndo,
		Status:      StatusScanning,
		Sources:     target.Sources,
		Destination: target.Destination,
		DestIsDir:   target.DestIsDir,
		TotalFiles:  len(target.Undo),
		Undo:        slices.Clone(target.Undo),
		UndoOf:      id,
	}
	s.AddJob(job)
	return job, true
}

// AllJobs returns active job (if any), jobs waiting for blocker input, queued jobs, then recently finished jobs (most recent first).
// Each job ID appears at most once even if internal buckets overlap during worker transitions.
// Returned jobs are copies (same convention as ActiveJob/FirstWaitingBlockerJob) so callers can
// read them after releasing s.mu without racing the worker goroutine's in-place mutations.
// Status and FinishedAt are copied while holding s.mu (and the queue slice lock).
func (s *State) AllJobs() []*Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queue.mu.Lock()
	defer s.queue.mu.Unlock()
	deduped := dedupeJobsByID(s.collectAllJobsUnlocked())
	out := make([]*Job, len(deduped))
	for i, j := range deduped {
		cp := *j
		cp.WaitingFor = j.waitLabel()
		out[i] = &cp
	}
	return out
}

// MenuBarStripStatuses returns job statuses for the menu-bar strip: unseen finished jobs
// (left), then in-flight work (active, blocker, pending dequeue), then FIFO queued/paused
// jobs (right)—matching a left-to-right “past → current → waiting” progress metaphor.
// Each job ID appears at most once (same dedup rule as AllJobs).
func (s *State) MenuBarStripStatuses() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queue.mu.Lock()
	defer s.queue.mu.Unlock()
	jobs := dedupeJobsByID(s.collectMenuBarStripJobsUnlocked())
	out := make([]string, 0, len(jobs))
	for _, j := range jobs {
		if j != nil {
			out = append(out, string(j.Status))
		}
	}
	return out
}

// HasNonFinishedJob reports whether any known job is not in a terminal state.
func (s *State) HasNonFinishedJob() bool {
	for _, j := range s.AllJobs() {
		if j != nil && !j.Status.IsFinished() {
			return true
		}
	}
	return false
}

// Snapshot returns a copy of all jobs (queued + active) for rendering.
func (s *State) Snapshot() []Job {
	all := s.AllJobs()
	result := make([]Job, len(all))
	for i, j := range all {
		result[i] = *j
	}
	return result
}

// ApplyEvent merges a worker event into the state, updating the queue and active job.
// This is called from the app event loop, not from the worker, to keep goroutine
// access safe.
func (s *State) ApplyEvent(ev Event) {
	s.mu.Lock()
	defer s.mu.Unlock()

	switch ev.Type {
	case EventStarted:
		job := s.findJobUnlocked(ev.JobID)
		if job != nil {
			if job.StartedAt.IsZero() {
				job.StartedAt = time.Now()
			}
			ResetProgressETA(job)
			if !s.runOwnsUnlocked(job) && job.setStatus(StatusRunning) {
				s.addActiveUnlocked(job)
			}
		}
	case EventScanProgress:
		job := s.findJobUnlocked(ev.JobID)
		if job != nil && job.Status == StatusScanning {
			job.CurrentPath, job.CurrentDestPath = ev.CurrentPath, ""
		}
	case EventScanTotals:
		// No job mutation here: runJobScan and countQueuedMove already write TotalFiles/TotalDirs/TotalBytes/
		// Status/CurrentPath directly under s.mu (scan.go) before emitting this event, so
		// there's one source of truth for these fields. Re-applying ev's copy of them here
		// would be a second, differently-timed write to the same fields the worker reads
		// unsynchronized in jobbridge — i.e. exactly the kind of race this pattern avoids.
	case EventPlanTotals:
		job := s.findJobUnlocked(ev.JobID)
		if job != nil {
			job.TotalFiles = ev.TotalFiles
			if ev.TotalDirs > 0 {
				job.TotalDirs = ev.TotalDirs
			}
			job.TotalBytes = ev.TotalBytes
			job.Counting = ev.Counting
			if ev.TotalsComplete {
				job.TotalsComplete = true
			}
		}
	case EventJobBlockerRequest:
		job := s.findJobUnlocked(ev.JobID)
		if job != nil {
			job.VerifyDone, job.VerifyTotal = 0, 0
			if !s.runOwnsUnlocked(job) {
				job.setStatus(StatusWaitingDecision)
				if ev.Blocker != nil {
					b := *ev.Blocker
					job.PendingBlocker = &b
				}
			}
		}
	case EventJobResumed:
		job := s.findJobUnlocked(ev.JobID)
		if job != nil && !s.runOwnsUnlocked(job) {
			job.setStatus(StatusRunning)
			job.PendingBlocker = nil
			s.addActiveUnlocked(job)
		}
	case EventProgress:
		j := s.findJobUnlocked(ev.JobID)
		if j != nil {
			j.DoneFiles = ev.DoneFiles
			j.DoneBytes = ev.DoneBytes
			j.ProcessedItems = max(j.ProcessedItems, ev.ProcessedItems)
			j.CurrentPath, j.CurrentDestPath = ev.CurrentPath, ev.CurrentDestPath
			j.Workers = ev.Workers
			now := time.Now()
			if ev.Step != j.Step {
				resetETARates(j)
				j.StepStartedAt = now
			}
			j.Step = ev.Step
			j.VerifyDone, j.VerifyTotal = 0, 0
			ApplyProgressETA(j, ev.DoneBytes, ev.DoneFiles, now)
			j.PendingBlocker = nil
		}
	case EventVerifyProgress:
		if j := s.findJobUnlocked(ev.JobID); j != nil {
			j.CurrentPath = ev.CurrentPath
			j.VerifyDone, j.VerifyTotal = ev.VerifyDone, ev.VerifyTotal
		}
	case EventItemFailed:
		if j := s.findJobUnlocked(ev.JobID); j != nil && ev.FailedItem != nil {
			j.FailedItems = append(j.FailedItems, *ev.FailedItem)
		}
	case EventRemovingSources:
		if j := s.findJobUnlocked(ev.JobID); j != nil {
			j.RemovingSources = ev.Removing
		}
	case EventWarning:
		if j := s.findJobUnlocked(ev.JobID); j != nil {
			j.Warnings = append(j.Warnings, ev.Warning)
		}
	case EventUndoJournal:
		if j := s.findJobUnlocked(ev.JobID); j != nil {
			j.Undo = append(j.Undo, ev.Undo...)
			j.Irreversible = j.Irreversible || ev.Irreversible
		}
	case EventCompleted:
		s.finalizeJob(ev, StatusCompleted, "")
		s.markUndoneUnlocked(ev.JobID, ev.DoneFiles)
	case EventFailed:
		s.finalizeJob(ev, StatusFailed, ev.Error)
		s.markUndoneUnlocked(ev.JobID, ev.DoneFiles)
	case EventCanceled:
		s.finalizeJob(ev, StatusCanceled, "")
	}
}

// runOwnsUnlocked reports whether job's run, live or ended, sets its status, bucket and
// PendingBlocker itself, so a late event must not change them. Caller must hold s.mu.
func (s *State) runOwnsUnlocked(job *Job) bool {
	return s.cancelRun[job.ID] != nil || job.Status.IsFinished()
}

// markUndoneUnlocked sets Undone on the job an undo job reversed once it got any step done, so
// a partly failed undo is not offered again (its leftovers are listed in its Errors pane).
func (s *State) markUndoneUnlocked(undoID string, doneFiles int) {
	u := s.findJobUnlocked(undoID)
	if u == nil || u.Type != TypeUndo || doneFiles == 0 {
		return
	}
	if t := s.findJobUnlocked(u.UndoOf); t != nil {
		t.Undone = true
	}
}

// finalizeJob applies a terminal event. The run set the status before it emitted, so this only
// ends a job itself when no run does (a job driven by events alone). An event that does not match
// the job is left over from the run before a retry, which reuses the ID, and changes nothing. ev's
// DoneFiles/DoneBytes/ProcessedItems are the authoritative totals: a dropped EventProgress cannot
// leave the job incomplete. The first error wins over errMsg.
func (s *State) finalizeJob(ev Event, status Status, errMsg string) {
	j := s.findJobUnlocked(ev.JobID)
	if j == nil {
		return
	}
	switch j.Status {
	case StatusRunning, StatusWaitingDecision, StatusCanceling:
		if s.cancelRun[j.ID] == nil {
			j.setStatus(status)
		}
	}
	if j.Status != status {
		return
	}
	s.removeActiveUnlocked(j.ID)
	j.DoneFiles = ev.DoneFiles
	j.DoneBytes = ev.DoneBytes
	j.ProcessedItems = ev.ProcessedItems
	j.PendingBlocker = nil
	if j.Error == "" {
		j.Error = errMsg
	}
}

// ApplyRetention trims or clears finished-job history according to policy.
func (s *State) ApplyRetention(p RetentionPolicy) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !p.ShowFinished {
		closeOpLogs(s.finished)
		s.finished = nil
		return
	}
	if p.KeepFinished > 0 && len(s.finished) > p.KeepFinished {
		drop := len(s.finished) - p.KeepFinished
		closeOpLogs(s.finished[:drop])
		s.finished = s.finished[drop:]
	}
}

// ClearFinishedArchive removes all finished jobs from the UI history slice.
func (s *State) ClearFinishedArchive() {
	s.mu.Lock()
	defer s.mu.Unlock()
	closeOpLogs(s.finished)
	s.finished = nil
}

// MarkFinishedSeen marks every finished job as seen, so the menu-bar strip stops counting
// them. AllJobs still lists them.
func (s *State) MarkFinishedSeen() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.finished {
		if j != nil {
			j.Seen = true
		}
	}
}

// SetTransferFunc sets the copy/move function used by the worker.
func (s *State) SetTransferFunc(fn func(ctx context.Context, job *Job, emit func(Event), waitBlocker func(BlockerRequest) BlockerAnswer) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.TransferFunc = fn
}

// SetElevate switches "retry a permission-denied step as root" for the job runs that start after
// the call ([operations] elevate).
func (s *State) SetElevate(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.elevate = on
}

// SubmitBlockerDecision delivers a rule-less choice for a blocked job.
func (s *State) SubmitBlockerDecision(jobID string, d ConflictDecision) {
	s.SubmitBlockerAnswer(jobID, BlockerAnswer{Decision: d})
}

// SubmitBlockerAnswer delivers the user's answer for a job blocked on conflict or disk space.
func (s *State) SubmitBlockerAnswer(jobID string, a BlockerAnswer) {
	s.blockerRegMu.Lock()
	ch := s.blockerWait[jobID]
	s.blockerRegMu.Unlock()
	if ch == nil {
		return
	}
	select {
	case ch <- a:
	default:
	}
}

// CancelJob requests cancellation of a queued or running job. Returns true if the job was found.
//
// Under the pipelined pre-scan, a job's background plan producer (see jobs/scan.go) can still be
// streaming long after the job leaves StatusScanning — while Queued, Paused, WaitingDecision, or
// even Running (the streamed transfer may still be consuming from a producer that hasn't finished
// enumerating the rest of the tree). The deferred s.cancelJobScan(id) below — already idempotent,
// a no-op once the producer has finished and cleared itself — runs on every return, so canceling
// a job by any path also unblocks its producer instead of leaving it blocked forever on a full
// channel send nobody drains. The one exception is the final fallback branch, which calls it
// explicitly because it needs the found/not-found result the deferred call discards.
//
// A job a worker is still on (a running job, or one in its pre-scan) goes to StatusCanceling and
// reaches StatusCanceled when the worker stops; every other branch finishes it here.
func (s *State) CancelJob(id string) bool {
	defer s.cancelJobScan(id)
	s.mu.Lock()
	job := s.activeByIDUnlocked(id)
	if job == nil {
		// Mid-run, waiting to take the lease back: the run ends it, as for an active job.
		if i := slices.IndexFunc(s.pendingDequeued, func(j *Job) bool { return j.ID == id && j.midRun() }); i >= 0 {
			job = s.pendingDequeued[i]
		}
	}
	if job != nil {
		if cancel := s.cancelRun[id]; cancel != nil {
			job.setStatus(StatusCanceling)
			s.mu.Unlock()
			cancel()
			return true
		}
		s.mu.Unlock()
		return true
	}
	for i, pj := range s.pendingDequeued {
		if pj != nil && pj.ID == id {
			job := pj
			s.pendingDequeued = append(s.pendingDequeued[:i], s.pendingDequeued[i+1:]...)
			job.setStatus(StatusCanceled)
			job.after = nil // it never starts: do not keep the earlier jobs alive
			s.finished = append(s.finished, job)
			cancel := s.cancelRun[id]
			delete(s.cancelRun, id)
			s.mu.Unlock()
			if cancel != nil {
				cancel()
			}
			s.emit(Event{
				Type:   EventCanceled,
				JobID:  id,
				Status: StatusCanceled,
			})
			return true
		}
	}
	if i := slices.IndexFunc(s.waitingBlocker, func(j *Job) bool { return j != nil && j.ID == id }); i >= 0 {
		job := s.waitingBlocker[i]
		s.removeWaitingBlockerUnlocked(id)
		cancel := s.cancelRun[id]
		if cancel != nil { // the run ends it; pendingDequeued keeps it listed until resumeRun
			job.setStatus(StatusCanceling)
			job.PendingBlocker = nil
			s.appendPendingDequeuedUnlocked(job)
		}
		s.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		return true
	}
	if job := s.findJobUnlocked(id); job != nil && (job.Status == StatusScanning || job.Status == StatusCanceling) {
		job.setStatus(StatusCanceling)
		s.mu.Unlock()
		return true
	}
	s.queue.mu.Lock()
	canceled := s.queue.cancelQueuedJobByIDUnlocked(id)
	s.queue.mu.Unlock()
	if canceled {
		s.mu.Unlock()
		s.emit(Event{
			Type:   EventCanceled,
			JobID:  id,
			Status: StatusCanceled,
		})
		return true
	}
	found := s.cancelJobScan(id)
	s.mu.Unlock()
	return found
}

// StartWorker launches the background worker goroutine. It returns immediately.
// The worker dequeues jobs and runs each on its own goroutine; only one transfer holds the lease at a time.
func (s *State) StartWorker(stop <-chan struct{}) {
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.workerCtx = ctx
	s.workerCancel = cancel
	s.mu.Unlock()
	go s.runWorker(stop)
}

func (s *State) runWorker(stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			s.workerShutdown()
			return
		default:
		}
		job := s.dequeueJob()
		if job == nil {
			select {
			case <-stop:
				s.workerShutdown()
				return
			case <-s.wake:
			}
			continue
		}
		s.jobWg.Add(1)
		s.runs.Add(1)
		go func(job *Job) {
			defer s.jobWg.Done()
			defer s.runs.Add(-1)
			s.runJob(job)
		}(job)
	}
}

// RunsInFlight is the number of job runs whose goroutine has not returned. A run sets the job's
// final status before it queues the terminal event, and returns only once that event is
// queued: with none in flight, DrainEvents returns every event of a finished job.
func (s *State) RunsInFlight() int { return int(s.runs.Load()) }

// takeItemFailures returns and clears the number of items job id skipped this run.
func (s *State) takeItemFailures(id string) int {
	s.failMu.Lock()
	defer s.failMu.Unlock()
	n := s.itemFailures[id]
	delete(s.itemFailures, id)
	return n
}

func (s *State) runJob(job *Job) {
	var policy ConflictPolicy
	if job.ConflictRules != nil {
		policy = ConflictPolicy{activeDecision: DecisionRules.All(), rules: job.ConflictRules}
	}
	// holdsLease is set once the run knows whether it holds the transfer lease; waitBlocker hands
	// the lease back while parked only then (tasks and jobs that skip the queue never took it).
	var holdsLease bool
	var jobCtx context.Context // assigned below, before anything can call waitBlocker
	waitBlocker := func(req BlockerRequest) BlockerAnswer {
		if jobCtx.Err() != nil {
			return BlockerAnswer{Decision: DecisionCancel} // already canceled: nothing to ask
		}
		if req.Kind == BlockerKindConflict && req.Conflict != nil {
			if policy.Decision() != "" && req.Conflict.Reprompt == "" {
				return policy.Answer()
			}
		}

		details := BlockerDetailsFromRequest(req)
		jobSnap := *details
		emitSnap := *details
		ch := make(chan BlockerAnswer, 1)
		s.blockerRegMu.Lock()
		s.blockerWait[job.ID] = ch
		s.blockerRegMu.Unlock()

		s.mu.Lock()
		if !job.setStatus(StatusWaitingDecision) { // canceled since the check above
			s.mu.Unlock()
			s.blockerRegMu.Lock()
			delete(s.blockerWait, job.ID)
			s.blockerRegMu.Unlock()
			return BlockerAnswer{Decision: DecisionCancel}
		}
		s.removeActiveUnlocked(job.ID)
		s.removePendingDequeuedByID(job.ID)
		job.PendingBlocker = &jobSnap
		s.appendWaitingBlockerUnlocked(job)
		s.mu.Unlock()
		// A dequeued job must not remain in the FIFO; drop a stray queue entry if present.
		s.queue.RemoveJobByID(job.ID)

		s.emit(Event{
			Type:    EventJobBlockerRequest,
			JobID:   job.ID,
			Status:  StatusWaitingDecision,
			Blocker: &emitSnap,
		})

		if holdsLease {
			s.transferLease.unlock()
		}
		var ans BlockerAnswer
		select {
		case ans = <-ch:
		case <-jobCtx.Done(): // CancelJob or worker shutdown
			ans.Decision = DecisionCancel
		}
		s.blockerRegMu.Lock()
		delete(s.blockerWait, job.ID)
		s.blockerRegMu.Unlock()

		// Answered: leave waitingBlocker before waiting for the lease, so the prompt is not
		// shown again.
		_ = s.resumeRun(context.Background(), job, holdsLease, ans.Decision.Base() == DecisionCancel || jobCtx.Err() != nil)
		if jobCtx.Err() != nil {
			ans = BlockerAnswer{Decision: DecisionCancel}
		}
		s.mu.Lock()
		stopped := s.workerCtx != nil && s.workerCtx.Err() != nil
		s.mu.Unlock()

		if !stopped {
			s.emit(Event{
				Type:   EventJobResumed,
				JobID:  job.ID,
				Status: StatusRunning,
			})
		}

		if req.Kind == BlockerKindConflict {
			_, _, _, policy = ApplyDecision(policy, ans.Decision)
			if ans.Decision.ApplyAll() {
				policy.rules = ans.Rules
			}
		}
		return ans
	}

	s.mu.Lock()
	parent := s.workerCtx
	if parent == nil {
		parent = context.Background()
	}
	if job.Status.IsFinished() { // canceled: CancelJob took it out of the buckets
		s.mu.Unlock()
		return
	}
	var cancel context.CancelFunc
	jobCtx, cancel = context.WithCancel(parent)
	jobCtx = ops.WithSoftStop(jobCtx, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return job.SoftStop
	})
	s.cancelRun[job.ID] = cancel
	holdsLease = job.needsTransferLease()
	if !holdsLease && job.Type == TypeMove {
		jobCtx = context.WithValue(jobCtx, transferLeaseKey{}, func() error {
			if err := s.takeLeaseForCopy(jobCtx, job); err != nil {
				return err
			}
			holdsLease = true
			return nil
		})
	}
	if s.elevate {
		jobCtx = ops.WithElevator(jobCtx, ops.NewElevator(permissionWait(waitBlocker)))
	}
	var taskLease *sync.Mutex
	if job.Task != nil {
		taskLease = s.taskLeaseUnlocked(job.Task.Lease)
	}
	s.mu.Unlock()
	defer cancel()

	if holdsLease {
		_ = s.transferLease.lock(context.Background())
	}
	defer func() {
		if holdsLease {
			s.transferLease.unlock()
		}
	}()
	if taskLease != nil {
		taskLease.Lock()
		defer taskLease.Unlock()
	}

	s.mu.Lock()
	if job.Status.IsFinished() {
		// Canceled while it waited: CancelJob cleaned up, and a retry may use the same ID by now.
		s.mu.Unlock()
		return
	}
	if jobCtx.Err() != nil {
		delete(s.cancelRun, job.ID)
		s.removePendingDequeuedByID(job.ID)
		s.mu.Unlock()
		return
	}
	job.setStatus(StatusRunning)
	job.StartedAt = time.Now() // from here on countQueuedMove leaves the job alone
	job.Counting = false
	s.removePendingDequeuedByID(job.ID)
	s.addActiveUnlocked(job)
	s.mu.Unlock()

	s.emit(Event{
		Type:   EventStarted,
		JobID:  job.ID,
		Status: StatusRunning,
	})

	var lastDoneFiles, lastProcessed int
	var lastDoneBytes int64
	emit := func(ev Event) {
		if ev.Type == EventProgress {
			lastDoneFiles = ev.DoneFiles
			lastDoneBytes = ev.DoneBytes
			lastProcessed = max(lastProcessed, ev.ProcessedItems)
		}
		s.emit(ev)
	}

	var transferErr error
	switch {
	case job.Task != nil:
		// A task reports through its own reporter; its counts become the terminal totals.
		lastDoneFiles, lastDoneBytes, transferErr = s.runTask(jobCtx, job)
	case s.TransferFunc != nil:
		transferErr = s.TransferFunc(jobCtx, job, emit, waitBlocker)
	}

	cancel()
	if errors.Is(transferErr, context.Canceled) {
		s.cancelJobScan(job.ID) // a soft stop ends the run without CancelJob: free a producer blocked on PlanCh
	}

	if n := s.takeItemFailures(job.ID); n > 0 && transferErr == nil {
		transferErr = fmt.Errorf("%d item(s) failed", n)
	}

	s.mu.Lock()
	switch {
	case errors.Is(transferErr, context.Canceled) || errors.Is(transferErr, ErrUserCanceled):
		job.setStatus(StatusCanceled)
	case transferErr != nil:
		job.setStatus(StatusFailed)
		job.Error = ops.RootFirstErrorText(transferErr)
	default:
		job.setStatus(StatusCompleted)
	}
	job.DoneFiles = lastDoneFiles
	job.DoneBytes = lastDoneBytes
	job.ProcessedItems = lastProcessed

	delete(s.cancelRun, job.ID)
	if s.removeActiveUnlocked(job.ID) {
		s.finished = append(s.finished, job)
	}
	job.PendingBlocker = nil
	stopped := s.workerCtx != nil && s.workerCtx.Err() != nil
	s.mu.Unlock()

	if stopped {
		// Nothing drains the events after shutdown.
		return
	}

	switch {
	case errors.Is(transferErr, context.Canceled) || errors.Is(transferErr, ErrUserCanceled):
		s.emit(Event{
			Type:           EventCanceled,
			JobID:          job.ID,
			Status:         StatusCanceled,
			DoneFiles:      lastDoneFiles,
			DoneBytes:      lastDoneBytes,
			ProcessedItems: lastProcessed,
		})
	case transferErr != nil:
		s.emit(Event{
			Type:           EventFailed,
			JobID:          job.ID,
			Status:         StatusFailed,
			DoneFiles:      lastDoneFiles,
			DoneBytes:      lastDoneBytes,
			ProcessedItems: lastProcessed,
			Error:          ops.RootFirstErrorText(transferErr),
			Err:            transferErr,
		})
	default:
		s.emit(Event{
			Type:           EventCompleted,
			JobID:          job.ID,
			Status:         StatusCompleted,
			DoneFiles:      lastDoneFiles,
			DoneBytes:      lastDoneBytes,
			ProcessedItems: lastProcessed,
		})
	}
}

// takeLeaseForCopy gives the transfer lease to a running move that skipped the queue but has to
// copy after all.
func (s *State) takeLeaseForCopy(ctx context.Context, job *Job) error {
	if err := s.resumeRun(ctx, job, true, false); err != nil {
		return err
	}
	s.emit(Event{Type: EventJobResumed, JobID: job.ID, Status: StatusRunning})
	return nil
}

// resumeRun puts a started job back to running, first taking the transfer lease when needLease.
// While another transfer holds the lease the job is queued (canceling when canceling is set) in
// pendingDequeued. Each move between buckets is one critical section, so the job is never in none.
// An error means ctx ended before the lease was free.
func (s *State) resumeRun(ctx context.Context, job *Job, needLease, canceling bool) error {
	busy := needLease && !s.transferLease.tryLock()
	var err error
	s.mu.Lock()
	defer s.mu.Unlock()
	s.removeActiveUnlocked(job.ID)
	s.removeWaitingBlockerUnlocked(job.ID)
	s.removePendingDequeuedByID(job.ID)
	job.PendingBlocker = nil
	if needLease {
		job.RenameExpected = false // an ordinary transfer from here on (needsTransferLease)
	}
	if busy {
		if canceling {
			job.setStatus(StatusCanceling)
		} else {
			job.setStatus(StatusQueued)
		}
		s.appendPendingDequeuedUnlocked(job)
		s.mu.Unlock()
		err = s.transferLease.lock(ctx)
		s.mu.Lock()
		s.removePendingDequeuedByID(job.ID)
	}
	s.addActiveUnlocked(job)
	job.setStatus(StatusRunning)
	return err
}

func (s *State) workerShutdown() {
	s.mu.Lock()
	if s.workerCancel != nil {
		s.workerCancel()
	}
	cancels := make([]context.CancelFunc, 0, len(s.cancelRun))
	for _, cancel := range s.cancelRun {
		cancels = append(cancels, cancel)
	}
	s.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
	// Cancel every still-running plan producer, not just the active jobs': under the pipelined
	// pre-scan a producer can outlive its job's presence in s.active (e.g. still streaming while
	// the job sits in waitingBlocker/pendingDequeued/the FIFO), and none of those are otherwise
	// visited below.
	s.scanMu.Lock()
	for _, scanCancel := range s.scanCancel {
		scanCancel()
	}
	s.scanMu.Unlock()
	s.mu.Lock()
	for _, j := range s.waitingBlocker {
		if j != nil {
			j.setStatus(StatusCanceled)
		}
	}
	s.waitingBlocker = nil
	for _, j := range s.pendingDequeued {
		if j != nil {
			j.setStatus(StatusCanceled)
		}
	}
	s.pendingDequeued = nil
	for _, j := range s.active {
		if j != nil {
			j.setStatus(StatusCanceled)
		}
	}
	s.mu.Unlock()
	s.jobWg.Wait()
	s.mu.Lock()
	s.queue.mu.Lock()
	closeOpLogs(s.collectAllJobsUnlocked())
	s.queue.mu.Unlock()
	session := s.opLog.Session
	s.mu.Unlock()
	_ = session.Remove()
}

// QueueTestEvent enqueues ev on the events channel (for tests).
func (s *State) QueueTestEvent(ev Event) {
	s.emit(ev)
}

func (s *State) emit(ev Event) {
	if ev.Type == EventItemFailed {
		s.failMu.Lock()
		if s.itemFailures == nil {
			s.itemFailures = make(map[string]int)
		}
		s.itemFailures[ev.JobID]++
		s.failMu.Unlock()
	}
	switch ev.Type {
	case EventCompleted, EventFailed, EventCanceled:
		s.signalWorker() // a job waiting for this one (Job.mustWait) may start
	}
	if !s.enqueueEvent(ev) {
		return
	}
	s.emitMu.RLock()
	hook := s.emitHook
	s.emitMu.RUnlock()
	if hook != nil {
		hook(ev)
	}
}

// enqueueEvent queues ev without blocking and reports whether it was kept: onto the channel
// while no overflow is pending, else (a lifecycle or blocker event) onto the overflow. A
// progress sample that finds a backlog is dropped; the UI coalesces them.
func (s *State) enqueueEvent(ev Event) bool {
	s.overflowMu.Lock()
	defer s.overflowMu.Unlock()
	if len(s.overflow) == 0 {
		select {
		case s.events <- ev:
			return true
		default:
		}
	}
	if ev.Type.DroppableWhenChannelFull() {
		return false
	}
	s.overflow = append(s.overflow, ev)
	return true
}

func (s *State) findJobUnlocked(id string) *Job {
	for _, job := range s.queue.AllJobs() {
		if job.ID == id {
			return job
		}
	}
	for _, j := range s.pendingDequeued {
		if j != nil && j.ID == id {
			return j
		}
	}
	if j := s.activeByIDUnlocked(id); j != nil {
		return j
	}
	for _, j := range s.waitingBlocker {
		if j != nil && j.ID == id {
			return j
		}
	}
	for _, j := range s.finished {
		if j != nil && j.ID == id {
			return j
		}
	}
	return nil
}

func (s *State) appendWaitingBlockerUnlocked(job *Job) {
	for _, j := range s.waitingBlocker {
		if j != nil && j.ID == job.ID {
			return
		}
	}
	s.waitingBlocker = append(s.waitingBlocker, job)
}

func (s *State) removeWaitingBlockerUnlocked(id string) bool {
	for i, j := range s.waitingBlocker {
		if j != nil && j.ID == id {
			s.waitingBlocker = append(s.waitingBlocker[:i], s.waitingBlocker[i+1:]...)
			return true
		}
	}
	return false
}
