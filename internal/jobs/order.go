package jobs

import (
	"context"
	"fmt"
	"iter"
	"slices"

	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

// Jobs that need the transfer lease run one at a time, but not always in the order they were
// queued: deletes and moves expected to only rename skip the queue, and any job overtakes a paused
// one. So a job never starts before an earlier one it conflicts with.

// skipsQueue reports whether the job starts without the transfer lease because it takes no
// noticeable time or load: a delete, or a move expected to only rename.
func (j *Job) skipsQueue() bool {
	return j.Task == nil && (j.Type == TypeDelete || j.Type == TypeMove && j.RenameExpected)
}

// needsTransferLease reports whether the job must hold the single transfer lease to go on. A job
// that runs a Task never does: it serializes on its own Task.Lease. Caller must hold State.mu.
// ponytail: global lease; becomes a per-device lane key when device queues land
func (j *Job) needsTransferLease() bool {
	return j.Task == nil && !j.skipsQueue()
}

// orderAfterUnlocked records the unfinished jobs a new job must wait for. The list is fixed at
// enqueue and only points to earlier jobs, so waits cannot form a cycle, whatever the user does
// to the queue order later. Caller must hold s.mu.
func (s *State) orderAfterUnlocked(job *Job) {
	s.queue.mu.Lock()
	all := dedupeJobsByID(s.collectAllJobsUnlocked())
	s.queue.mu.Unlock()
	all = slices.DeleteFunc(all, func(prev *Job) bool { return prev.Status.IsFinished() })
	if len(all) == 0 {
		return
	}
	mine := newJobTrees(job) // built once for all comparisons
	for _, prev := range all {
		if mine.conflictsWith(prev) {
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

// changesSources reports whether the job removes, moves or rewrites its sources; the others only
// read them. An rsync counts as changing them, since the job does not know whether it runs in move
// mode.
func (j *Job) changesSources() bool {
	switch j.Type {
	case TypeCopy, TypeTask:
		return false
	case TypeExtract:
		return j.ExtractDeleteArchive
	default:
		return true
	}
}

// jobTrees holds the trees a job uses, for comparing it with other jobs.
type jobTrees struct {
	job             *Job
	sources, writes pathTrees
}

func newJobTrees(j *Job) jobTrees {
	return jobTrees{job: j, sources: newPathTrees(j.Sources), writes: newPathTrees(j.writeRoots())}
}

// conflictsWith reports whether one of the two jobs changes files the other uses, so that running
// them in the other order could change the result. Jobs that only read the same files do not
// conflict, nor do two lease jobs that only write to the same place: they never run at once, and
// what exists already is asked about. Task jobs of features (an index scan) only look at files
// and conflict with nothing.
// ponytail: paths are compared as written, so two names of one place (a symlinked directory) are
// not recognized.
func (t jobTrees) conflictsWith(other *Job) bool {
	if t.job.Type == TypeTask || other.Type == TypeTask {
		return false
	}
	writes := other.writeRoots()
	return t.writes.overlap(other.Sources) || t.sources.overlap(writes) ||
		(t.job.changesSources() || other.changesSources()) && t.sources.overlap(other.Sources) ||
		(t.job.skipsQueue() || other.skipsQueue()) && t.writes.overlap(writes)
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

// pathTrees answers whether other paths overlap a fixed set of trees, in time linear in the number
// of paths (enqueueing runs on the UI goroutine). It holds the root of each tree (true) and every
// directory above one (false). A fileindex:// path counts as the file it names.
type pathTrees map[string]bool

func newPathTrees(roots []pathloc.Path) pathTrees {
	t := make(pathTrees, len(roots))
	for _, root := range roots {
		for key := range upward(root) {
			if _, ok := t[key]; ok {
				break // everything above is in already
			}
			t[key] = false
		}
		t[root.Local().String()] = true
	}
	return t
}

// overlap reports whether any path is equal to, above or below one of the roots.
func (t pathTrees) overlap(paths []pathloc.Path) bool {
	seen := make(map[string]bool)
	for _, p := range paths {
		if _, ok := t[p.Local().String()]; ok {
			return true
		}
		for key := range upward(p) {
			if t[key] {
				return true
			}
			if seen[key] {
				break
			}
			seen[key] = true
		}
	}
	return false
}

// upward yields the path itself and then each directory above it.
func upward(p pathloc.Path) iter.Seq[string] {
	return func(yield func(string) bool) {
		for p := p.Local(); !p.IsZero() && yield(p.String()); {
			parent := p.Parent()
			if parent.Equal(p) {
				return
			}
			p = parent
		}
	}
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
