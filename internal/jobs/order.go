package jobs

import (
	"context"
	"fmt"
	"slices"

	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

// Jobs that need the transfer lease run one at a time. Deletes and moves expected to only rename
// skip that queue, so what keeps them from pulling files out from under an earlier job is order: a
// job never starts before an earlier one it conflicts with when either of the two skips the queue.

// skipsQueue reports whether the job starts without the transfer lease because it takes no
// noticeable time or load: a delete, or a move expected to only rename.
func (j *Job) skipsQueue() bool {
	return j.Task == nil && (j.Type == TypeDelete || j.Type == TypeMove && j.RenameExpected)
}

// needsTransferLease reports whether the job must hold the single transfer lease to go on. A job
// that runs a Task never does: it serializes on its own Task.Lease. Caller must hold State.mu.
// ponytail: global lease; becomes a per-device lane key when device queues land
func (j *Job) needsTransferLease() bool {
	return j.Task == nil && (!j.skipsQueue() || j.copyPhase)
}

// orderAfterUnlocked records the unfinished jobs a new job must wait for. The list is fixed at
// enqueue and only points to earlier jobs, so waits cannot form a cycle, whatever the user does
// to the queue order later. Caller must hold s.mu.
func (s *State) orderAfterUnlocked(job *Job) {
	job.after = nil
	s.queue.mu.Lock()
	all := s.collectAllJobsUnlocked()
	s.queue.mu.Unlock()
	for _, prev := range all {
		if prev == job || prev.Status.IsFinished() || slices.Contains(job.after, prev) {
			continue
		}
		if (job.skipsQueue() || prev.skipsQueue()) && jobsConflict(job, prev) {
			job.after = append(job.after, prev)
		}
	}
}

// mustWait reports whether an earlier conflicting job is still unfinished. Caller must hold
// State.mu when the job is owned by a State.
func (j *Job) mustWait() bool {
	j.after = slices.DeleteFunc(j.after, func(prev *Job) bool { return prev.Status.IsFinished() })
	return len(j.after) > 0
}

// waitLabel is Job.WaitingFor. Caller must hold State.mu.
func (j *Job) waitLabel() string {
	if j.Status != StatusQueued || !j.mustWait() {
		return ""
	}
	prev := j.after[0]
	label := fmt.Sprintf("%s %s", prev.Status, prev.Type)
	if len(prev.Sources) > 0 {
		label += " of " + prev.Sources[0].Base()
		if n := len(prev.Sources) - 1; n > 0 {
			label += fmt.Sprintf(" and %d more", n)
		}
	}
	if n := len(j.after) - 1; n > 0 {
		label += fmt.Sprintf(" (+%d jobs)", n)
	}
	return label
}

// jobsConflict reports whether running a and b in the other order could change the result: one
// touches a tree the other reads, writes or removes. Task jobs of features (an index scan) only
// look at files and never conflict.
// ponytail: compares paths as written, so two names of one place (a symlinked directory) are not
// recognized.
func jobsConflict(a, b *Job) bool {
	if a.Type == TypeTask || b.Type == TypeTask {
		return false
	}
	return treesOverlap(slices.Concat(a.Sources, a.writeRoots()), slices.Concat(b.Sources, b.writeRoots()))
}

// writeRoots returns the trees the job may write: each source's own target for a copy or move into
// a directory, so jobs that merely share a destination directory do not conflict, else the whole
// destination.
func (j *Job) writeRoots() []pathloc.Path {
	if j.Destination.IsZero() || j.Type == TypeDelete {
		return nil
	}
	whole := []pathloc.Path{j.Destination}
	if !j.DestIsDir || j.ExactDest || j.Type != TypeCopy && j.Type != TypeMove {
		return whole
	}
	var nameRoot pathloc.Path
	if !j.FlatDestNames() {
		nameRoot = ops.TransferNameRoot(j.Sources)
	}
	roots := make([]pathloc.Path, 0, len(j.Sources))
	for _, src := range j.Sources {
		target, err := j.Destination.Join(ops.TransferDestName(src, nameRoot))
		if err != nil {
			return whole
		}
		roots = append(roots, target)
	}
	return roots
}

// treesOverlap reports whether any path of as is equal to, above or below any path of bs. A
// fileindex:// path counts as the file it names. Linear in the number of paths, since it runs on
// the UI goroutine.
func treesOverlap(as, bs []pathloc.Path) bool {
	return anyUnder(as, bs) || anyUnder(bs, as)
}

// anyUnder reports whether any path is equal to or below one of roots.
func anyUnder(paths, roots []pathloc.Path) bool {
	rootSet := make(map[string]struct{}, len(roots))
	for _, r := range roots {
		rootSet[r.Local().String()] = struct{}{}
	}
	seen := make(map[string]struct{})
	for _, p := range paths {
		for p = p.Local(); !p.IsZero(); {
			key := p.String()
			if _, ok := rootSet[key]; ok {
				return true
			}
			if _, ok := seen[key]; ok {
				break
			}
			seen[key] = struct{}{}
			parent := p.Parent()
			if parent.Equal(p) {
				break
			}
			p = parent
		}
	}
	return false
}

type transferLeaseKey struct{}

// AwaitTransferLease makes a move that started without the transfer lease take it before it
// copies; the job shows as queued while another transfer holds it. No-op for a run that already
// holds the lease. On an error (canceled) the caller must not copy.
func AwaitTransferLease(ctx context.Context) error {
	if await, _ := ctx.Value(transferLeaseKey{}).(func() error); await != nil {
		return await()
	}
	return nil
}

// lease is a mutex whose wait can be canceled. Waiters get it in the order they asked.
type lease chan struct{}

func newLease() lease { return make(lease, 1) }

func (l lease) lock(ctx context.Context) error {
	select {
	case l <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (l lease) tryLock() bool {
	select {
	case l <- struct{}{}:
		return true
	default:
		return false
	}
}

func (l lease) unlock() { <-l }
