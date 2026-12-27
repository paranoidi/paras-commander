package jobs

import (
	"context"
	"time"

	"github.com/paranoidi/paras-commander/internal/ops"
)

// countQueuedMove sizes a move that waits in the queue and will copy (needsQueuedCount), so the
// queue ETA can include it. The job stays runnable throughout; the count stops within one progress
// interval once the job starts or finishes, and never writes to it from then on: a started move
// counts exactly what it copies itself (jobbridge.executeMove). The result becomes the job's
// EstimatedBytes. A failed walk leaves the size unknown. One count runs at a time, to limit the
// extra reads beside a running transfer.
//
// ponytail: every source is counted, also those that will be renamed when the sources span
// devices; count per source if such mixed selections turn out to matter.
func (s *State) countQueuedMove(job *Job) {
	s.mu.Lock()
	parent := s.workerCtx
	s.mu.Unlock()
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	select {
	case s.countSlot <- struct{}{}:
		defer func() { <-s.countSlot }()
	case <-ctx.Done():
		return
	}

	s.mu.Lock()
	if !job.waitsToStart() {
		s.mu.Unlock()
		return
	}
	job.Counting = true
	cfg := s.scanConfig.withDefaults()
	countFn := s.countFunc
	s.mu.Unlock()

	producer := countFn(ctx, job.Sources, job.Destination, ScanWalkHooks{
		FlatDestNames: job.FlatDestNames(),
		ExactDest:     job.ExactDest,
		OnItemError:   func(ops.PlanItem, error) {}, // the copy reports them
		YieldWork:     cfg.YieldWork,
		Yield:         cfg.yield(ctx),
		ThroughputBPS: func() float64 { // of the transfer the count competes with
			s.mu.Lock()
			defer s.mu.Unlock()
			if j := s.leaseHolderUnlocked(); j != nil {
				return j.ETABytesPerSec
			}
			return 0
		},
	})

	ticker := time.NewTicker(cfg.ProgressMinInterval)
	defer ticker.Stop()
	for {
		done := false
		select {
		case <-ctx.Done():
			return
		case <-producer.Done:
			done = true
		case <-ticker.C:
		}
		files, _, bytes := producer.Totals()
		if done && producer.Err() != nil {
			files, bytes = 0, 0
		}
		s.mu.Lock()
		if !job.waitsToStart() {
			s.mu.Unlock()
			return
		}
		job.TotalFiles, job.TotalBytes = files, bytes
		if done {
			job.EstimatedBytes = bytes
			job.Counting = false
		}
		status := job.Status
		s.mu.Unlock()
		s.emit(Event{Type: EventScanTotals, JobID: job.ID, Status: status, TotalFiles: files, TotalBytes: bytes})
		if done {
			return
		}
	}
}

// waitsToStart reports whether the job has neither started nor finished. Caller must hold State.mu.
func (j *Job) waitsToStart() bool {
	return j.StartedAt.IsZero() && !j.Status.IsFinished()
}
