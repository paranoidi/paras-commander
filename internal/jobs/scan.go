package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

// PlanProducer represents an in-progress background pre-scan walk, started immediately and
// running independently of whoever holds it. Items streams discovered PlanItems as they're
// found — it is meant for exactly one consumer, the eventual transfer executor (via
// Job.PlanCh); runJobScan itself never reads from it, only from FirstItem/Totals/Done/Err
// below, so a job can leave StatusScanning and start transferring the items already produced
// while the walk continues in the background. FirstItem closes as soon as the walk has found
// its first item (or never closes for a source that turns out empty — Done covers that case).
// Totals returns the running file/dir/byte counts so far and is safe to call at any time,
// including after Done closes. Done closes once the walk has finished (success, error, or ctx
// cancellation) and Items has been fully handed off, at which point Err returns the terminal
// walk error (nil on a clean end).
type PlanProducer struct {
	Items     chan ops.PlanItem
	FirstItem <-chan struct{}
	Totals    func() (files, dirs int, bytes int64)
	// TotalsDone closes once Totals is final (the counting walk finished); nil means "only at Done".
	TotalsDone <-chan struct{}
	Done       <-chan struct{}
	Err        func() error
}

// ScanWalkHooks are optional callbacks during a pre-scan walk.
type ScanWalkHooks struct {
	OnPath func(path string) error
	// Yield is one cooperative sleep. The walk calls it after every YieldWork of walking (see
	// jobbridge.newDutyCycleYield), not after a fixed number of entries.
	Yield     func()
	YieldWork time.Duration
	// ThroughputBPS returns the EMA-smoothed throughput in bytes/sec of the transfer the walk
	// competes with: the job's own, or the lease holder's for a queued move's count
	// (Job.ETABytesPerSec), read under State's lock. jobbridge's counting-walk throttle uses it
	// to measure whether pausing the counting walk actually improves transfer throughput; zero
	// means no measurable throughput yet (the job hasn't started transferring, or is idle).
	ThroughputBPS func() float64
	// FlatDestNames requests dest/<basename> plan naming (flatten jobs); see ops.PlanBuildOptions.
	FlatDestNames bool
	// ExactDest requests the destination as the single source's target path; see ops.PlanBuildOptions.
	ExactDest bool
	// DereferenceSymlinks requests copying through symlinks during the walk; see ops.PlanBuildOptions.
	DereferenceSymlinks bool
	// OnWarning reports a non-fatal per-item issue during the walk (e.g. a symlink relinked
	// instead of dereferenced). Optional.
	OnWarning func(string)
	// OnItemError reports a source item the walk skipped (e.g. unsupported file type) instead of
	// aborting. Nil means the walk aborts on such items.
	OnItemError func(item ops.PlanItem, err error)
}

// ScanFunc starts a background plan walk for sources/destination and returns immediately with a
// PlanProducer streaming into it; wired by the app using internal/ops (see jobbridge.ScanFunc).
type ScanFunc func(ctx context.Context, sources []pathloc.Path, destination pathloc.Path, hooks ScanWalkHooks) PlanProducer

// ScanConfig tunes background pre-scan walks for queued copy/move jobs.
type ScanConfig struct {
	YieldInterval       time.Duration
	YieldWork           time.Duration
	ProgressMinInterval time.Duration
}

func (c ScanConfig) withDefaults() ScanConfig {
	if c.YieldInterval <= 0 {
		c.YieldInterval = time.Duration(config.DefaultScanYieldIntervalMS) * time.Millisecond
	}
	if c.YieldWork <= 0 {
		c.YieldWork = time.Duration(config.DefaultScanYieldWorkMS) * time.Millisecond
	}
	if c.ProgressMinInterval <= 0 {
		c.ProgressMinInterval = time.Duration(config.DefaultScanProgressMinIntervalMS) * time.Millisecond
	}
	return c
}

// yield is one cooperative sleep of a walk running under ctx (ScanWalkHooks.Yield).
func (c ScanConfig) yield(ctx context.Context) func() {
	return func() {
		select {
		case <-ctx.Done():
		case <-time.After(c.YieldInterval):
		}
	}
}

// SetScanConfig configures pre-scan yielding and OS priority lowering.
func (s *State) SetScanConfig(cfg ScanConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scanConfig = cfg
}

// SetScanFunc sets the plan producer used for copy/move pre-scan (required for transfer jobs).
func (s *State) SetScanFunc(fn ScanFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scanFunc = fn
}

// SetCountFunc sets the walk that sizes queued moves (countQueuedMove); nil leaves them unsized.
// Only Totals, Done and Err of the producer are used.
func (s *State) SetCountFunc(fn ScanFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.countFunc = fn
}

// SetSourceSizeSink sets the callback that receives a single-source local-directory copy job's
// final counting-walk total (see runJobScan).
func (s *State) SetSourceSizeSink(fn func(absPath string, files int, bytes int64)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sourceSizeSink = fn
}

func (s *State) startJobScan(job *Job) {
	if job == nil || !job.NeedsPreScan() {
		return
	}

	s.scanMu.Lock()
	if s.scanCancel == nil {
		s.scanCancel = make(map[string]context.CancelFunc)
	}
	if _, exists := s.scanCancel[job.ID]; exists {
		s.scanMu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.scanCancel[job.ID] = cancel
	s.scanMu.Unlock()

	go s.runJobScan(job, ctx, cancel)
}

func (s *State) runJobScan(job *Job, ctx context.Context, cancel context.CancelFunc) {
	defer cancel()
	defer s.clearScanCancel(job.ID)

	s.mu.Lock()
	job.ScanStartedAt = time.Now()
	cfg := s.scanConfig
	scanFn := s.scanFunc
	sink := s.sourceSizeSink
	s.mu.Unlock()

	if scanFn == nil {
		s.finishScanFailed(job, "scan function not configured")
		return
	}

	cfg = cfg.withDefaults()
	progressMin := cfg.ProgressMinInterval

	var lastProgress time.Time
	hooks := ScanWalkHooks{
		FlatDestNames:       job.FlatDestNames(),
		ExactDest:           job.ExactDest,
		DereferenceSymlinks: job.DereferenceSymlinks,
		OnWarning: func(msg string) {
			s.mu.Lock()
			job.Warnings = append(job.Warnings, msg)
			s.mu.Unlock()
		},
		OnItemError: func(item ops.PlanItem, err error) {
			job.FailItem(s.emit, StatusScanning, item, err)
		},
		OnPath: func(path string) error {
			now := time.Now()
			if lastProgress.IsZero() || now.Sub(lastProgress) >= progressMin {
				lastProgress = now
				s.emit(Event{
					Type:        EventScanProgress,
					JobID:       job.ID,
					Status:      StatusScanning,
					CurrentPath: path,
				})
			}
			return nil
		},
		YieldWork: cfg.YieldWork,
		Yield:     cfg.yield(ctx),
		ThroughputBPS: func() float64 {
			s.mu.Lock()
			defer s.mu.Unlock()
			return job.ETABytesPerSec
		},
	}

	producer := scanFn(ctx, job.Sources, job.Destination, hooks)

	s.mu.Lock()
	job.PlanCh = producer.Items
	job.PlanErr = producer.Err
	s.mu.Unlock()

	flipped := false
	flipToRunnable := func() {
		if flipped {
			return
		}
		s.mu.Lock()
		if job.Status == StatusCanceling { // never make a canceled job runnable
			s.mu.Unlock()
			return
		}
		flipped = true
		if job.PausedAfterScan {
			job.Status = StatusPaused
		} else {
			job.Status = StatusQueued
		}
		s.mu.Unlock()
		s.signalWorker()
	}

	writeTotalsAndEmit := func() {
		files, dirs, bytes := producer.Totals()
		s.mu.Lock()
		// Until the counting walk is done its tally is a lower bound: keep the enqueue-time
		// estimate when it is larger, then switch to the exact count even if it is smaller.
		if !job.TotalsComplete {
			bytes = max(bytes, job.EstimatedBytes)
		}
		job.TotalFiles = files
		job.TotalDirs = dirs
		job.TotalBytes = bytes
		status := job.Status
		s.mu.Unlock()
		s.emit(Event{
			Type:       EventScanTotals,
			JobID:      job.ID,
			Status:     status,
			TotalFiles: files,
			TotalDirs:  dirs,
			TotalBytes: bytes,
		})
	}

	ticker := time.NewTicker(progressMin)
	defer ticker.Stop()

	// firstItemCh is nil'd out after firing once so the select doesn't keep re-selecting an
	// already-closed channel (which would busy-loop instead of blocking on the next tick/Done).
	firstItemCh := producer.FirstItem
	totalsDoneCh := producer.TotalsDone

waitLoop:
	for {
		select {
		case <-producer.Done:
			break waitLoop
		case <-firstItemCh:
			flipToRunnable()
			firstItemCh = nil
		case <-totalsDoneCh:
			s.mu.Lock()
			job.TotalsComplete = true
			s.mu.Unlock()
			writeTotalsAndEmit()
			totalsDoneCh = nil
		case <-ticker.C:
			writeTotalsAndEmit()
		}
	}

	// Only fail/cancel the job here if it never left Scanning. Once flipToRunnable has run, the
	// transfer worker may be actively executing the job (or have already finished it) using
	// job.PlanCh; the executor independently observes the same walk error via job.PlanErr()
	// when the plan channel closes and owns the job's outcome from that point on. Writing
	// job.Status here too would race that event-driven completion path. The check comes before
	// the final flip below: flipping first would hand the job to the worker, which drops a job
	// it finds already failed.
	alreadyFlipped := flipped
	if err := producer.Err(); err != nil && !alreadyFlipped {
		s.mu.Lock()
		canceling := job.Status == StatusCanceling
		s.mu.Unlock()
		if canceling || errors.Is(err, context.Canceled) {
			s.finishScanCanceled(job)
			return
		}
		s.finishScanFailed(job, ops.RootFirstErrorText(err))
		return
	}

	// The channel closes immediately for a tiny/empty source without ever crossing the
	// files>0/dirs>0 check above; flip here too so the job doesn't stay stuck in Scanning.
	flipToRunnable()

	// Canceled during the scan: the walk may still have ended cleanly, so go by the status.
	s.mu.Lock()
	canceling := !alreadyFlipped && job.Status == StatusCanceling
	s.mu.Unlock()
	if canceling {
		s.finishScanCanceled(job)
		return
	}

	s.mu.Lock()
	job.PlanComplete = true
	job.TotalsComplete = true
	s.mu.Unlock()

	// ponytail: single-source copy only — multi-source copies come from a selection, which the
	// Insert path already scans; move/flatten delete the source so a cached total would go
	// stale, and dereferenced walks include link-target bytes the disk-usage walk excludes. The
	// counting walk also skips symlink entries' own sizes and ignores .goduignore where the
	// disk-usage walk does the opposite, so the cached total can be off by a few bytes — not
	// worth reconciling.
	if sink != nil && job.Type == TypeCopy && !job.DereferenceSymlinks && len(job.Sources) == 1 && job.Sources[0].IsLocal() {
		if p, err := job.Sources[0].FilePath(); err == nil {
			files, _, bytes := producer.Totals()
			sink(p, files, bytes)
		}
	}

	writeTotalsAndEmit()
}

func (s *State) clearScanCancel(jobID string) {
	s.scanMu.Lock()
	delete(s.scanCancel, jobID)
	s.scanMu.Unlock()
}

func (s *State) cancelJobScan(jobID string) bool {
	s.scanMu.Lock()
	cancel, ok := s.scanCancel[jobID]
	s.scanMu.Unlock()
	if !ok {
		return false
	}
	cancel()
	return true
}

func (s *State) finishScanFailed(job *Job, msg string) {
	s.mu.Lock()
	job.Status = StatusFailed
	job.Error = msg
	job.FinishedAt = time.Now()
	s.mu.Unlock()
	s.emit(Event{
		Type:   EventFailed,
		JobID:  job.ID,
		Status: StatusFailed,
		Error:  msg,
	})
}

func (s *State) finishScanCanceled(job *Job) {
	s.mu.Lock()
	job.Status = StatusCanceled
	job.FinishedAt = time.Now()
	s.mu.Unlock()
	s.emit(Event{
		Type:   EventCanceled,
		JobID:  job.ID,
		Status: StatusCanceled,
	})
}
