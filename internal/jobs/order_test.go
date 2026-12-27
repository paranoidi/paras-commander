package jobs

import (
	"context"
	"testing"
	"time"

	"github.com/paranoidi/paras-commander/internal/pathloc"
)

// waitBlocked waits until job id is held back by an earlier conflicting job.
func waitBlocked(t *testing.T, s *State, id string) {
	t.Helper()
	waitJob(t, s, id, "wait for an earlier job", func(j *Job) bool { return j.WaitingFor != "" })
}

// orderRig runs a worker whose jobs report their start and then wait for their release.
type orderRig struct {
	s       *State
	started chan string
	release map[string]chan struct{}
}

// newOrderRig holds the jobs named in held until released; the others finish at once.
func newOrderRig(t *testing.T, held ...string) *orderRig {
	t.Helper()
	r := &orderRig{s: NewState(), started: make(chan string, 20), release: map[string]chan struct{}{}}
	for _, id := range held {
		r.release[id] = make(chan struct{})
	}
	r.s.SetTransferFunc(func(ctx context.Context, job *Job, _ func(Event), _ func(BlockerRequest) BlockerAnswer) error {
		r.started <- job.ID
		if ch := r.release[job.ID]; ch != nil {
			select {
			case <-ch:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return nil
	})
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	r.s.StartWorker(stop)
	return r
}

func (r *orderRig) wantStart(t *testing.T, id string) {
	t.Helper()
	select {
	case got := <-r.started:
		if got != id {
			t.Fatalf("started %q, want %q", got, id)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("timeout waiting for %q to start", id)
	}
}

func (r *orderRig) wantNoStart(t *testing.T) {
	t.Helper()
	select {
	case got := <-r.started:
		t.Fatalf("%q started, want nothing", got)
	case <-time.After(50 * time.Millisecond):
	}
}

func orderJob(id string, typ Type, src, dest string) *Job {
	j := &Job{ID: id, Type: typ, Status: StatusQueued, Sources: pathloc.PathsForTest(src)}
	if dest != "" {
		j.Destination, j.DestIsDir = pathloc.MustParse(dest), true
	}
	return j
}

func TestDeleteWaitsForQueuedTransferOfSamePath(t *testing.T) {
	t.Parallel()
	r := newOrderRig(t, "running")
	r.s.AddJob(orderJob("running", TypeCopy, "/lantern", "/harbor"))
	r.wantStart(t, "running")
	r.s.AddJob(orderJob("queued", TypeCopy, "/meadow", "/harbor"))
	r.s.AddJob(orderJob("delete", TypeDelete, "/meadow", ""))
	waitBlocked(t, r.s, "delete")
	r.wantNoStart(t)
	close(r.release["running"])
	r.wantStart(t, "queued")
	r.wantStart(t, "delete")
}

func TestDeleteWaitsForPausedJob(t *testing.T) {
	t.Parallel()
	r := newOrderRig(t)
	paused := orderJob("paused", TypeCopy, "/meadow/clover", "/harbor")
	paused.Status = StatusPaused
	r.s.AddJob(paused)
	r.s.AddJob(orderJob("delete", TypeDelete, "/meadow", ""))
	waitBlocked(t, r.s, "delete")
	if got, want := r.s.Job("delete").Status, StatusQueued; got != want {
		t.Fatalf("status = %s, want %s", got, want)
	}
	for _, j := range r.s.AllJobs() {
		if j.ID == "delete" && j.WaitingFor != "paused copy of clover" {
			t.Fatalf("WaitingFor = %q", j.WaitingFor)
		}
	}
	// A job that conflicts with neither is not held up.
	r.s.AddJob(orderJob("other", TypeDelete, "/willow", ""))
	r.wantStart(t, "other")
	r.wantNoStart(t)
	// Canceling the paused job frees the delete as well as finishing it would.
	r.s.CancelJob("paused")
	r.wantStart(t, "delete")
}

func TestCopyingMoveWaitsForPausedCopyOfSamePath(t *testing.T) {
	t.Parallel()
	r := newOrderRig(t)
	paused := orderJob("paused", TypeCopy, "/meadow", "/harbor")
	paused.Status = StatusPaused
	r.s.AddJob(paused)
	move := orderJob("move", TypeMove, "/meadow", "/absent-orchard/deep")
	r.s.AddJob(move)
	if move.RenameExpected {
		t.Fatal("the move must be one that copies")
	}
	waitBlocked(t, r.s, "move")
	r.s.AddJob(orderJob("other", TypeCopy, "/meadow", "/willow")) // only reads what the paused copy reads
	r.wantNoStart(t)                                              // but the move would remove it, so it waits for the move
	r.s.ResumeJob("paused")
	r.wantStart(t, "paused")
	r.wantStart(t, "move")
	r.wantStart(t, "other")
}

func TestTransferWaitsForEarlierHeldDelete(t *testing.T) {
	t.Parallel()
	// copy /meadow away (paused), delete /meadow, put a new /meadow there: the delete must not
	// remove the new one.
	r := newOrderRig(t)
	paused := orderJob("paused", TypeCopy, "/meadow", "/harbor")
	paused.Status = StatusPaused
	r.s.AddJob(paused)
	r.s.AddJob(orderJob("delete", TypeDelete, "/meadow", ""))
	r.s.AddJob(orderJob("replace", TypeCopy, "/fresh/meadow", "/"))
	r.wantNoStart(t)
	r.s.ResumeJob("paused")
	r.wantStart(t, "paused")
	r.wantStart(t, "delete")
	r.wantStart(t, "replace")
}

// renameMove is a move expected to only rename: source and destination are in one temp directory.
func renameMove(t *testing.T, id, dir, name string) *Job {
	t.Helper()
	j := orderJob(id, TypeMove, dir+"/"+name, dir)
	j.ComputeVolumeDevs()
	if !j.RenameExpected {
		t.Skip("no device IDs on this platform")
	}
	return j
}

func TestRenamingMoveSkipsQueue(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	r := newOrderRig(t, "running")
	r.s.AddJob(orderJob("running", TypeCopy, "/lantern", dir)) // same destination directory
	r.wantStart(t, "running")
	r.s.AddJob(orderJob("copies", TypeMove, "/absent-orchard/pebble", "/absent-harbor/deep"))
	r.s.AddJob(renameMove(t, "renames", dir, "clover"))
	r.wantStart(t, "renames")
	r.s.AddJob(renameMove(t, "conflicts", dir, "lantern")) // the running copy writes this path
	waitBlocked(t, r.s, "conflicts")
	r.wantNoStart(t)
	if a := r.s.ActiveJob(); a == nil || a.ID != "running" {
		t.Fatalf("ActiveJob = %+v, want the running copy", a)
	}
	close(r.release["running"])
	got := map[string]bool{<-r.started: true, <-r.started: true}
	if !got["copies"] || !got["conflicts"] {
		t.Fatalf("started %v, want copies and conflicts", got)
	}
}

func TestMoveThatMustCopyTakesTheLease(t *testing.T) {
	t.Parallel()
	for _, cancelIt := range []bool{false, true} {
		s := NewState()
		release, copying, failed := make(chan struct{}), make(chan struct{}, 1), make(chan error, 1)
		running := make(chan struct{}, 1)
		s.SetTransferFunc(func(ctx context.Context, job *Job, _ func(Event), _ func(BlockerRequest) BlockerAnswer) error {
			if job.ID == "running" {
				running <- struct{}{}
				<-release
				return nil
			}
			if err := AwaitTransferLease(ctx); err != nil {
				failed <- err
				return err
			}
			copying <- struct{}{}
			return nil
		})
		stop := make(chan struct{})
		s.StartWorker(stop)
		s.AddJob(orderJob("running", TypeCopy, "/lantern", "/harbor"))
		<-running
		s.AddJob(renameMove(t, "move", t.TempDir(), "clover"))
		waitJob(t, s, "move", "queued for the lease", func(j *Job) bool { return j.Status == StatusQueued && !j.StartedAt.IsZero() })
		if len(copying) > 0 {
			t.Fatal("move copied beside the running transfer")
		}
		if cancelIt {
			s.CancelJob("move")
			<-failed
			waitJob(t, s, "move", "canceled", func(j *Job) bool { return j.Status == StatusCanceled })
			close(release)
		} else {
			close(release)
			<-copying
			waitJob(t, s, "move", "completed", func(j *Job) bool { return j.Status == StatusCompleted })
		}
		// The lease is free again either way.
		waitJob(t, s, "running", "completed", func(j *Job) bool { return j.Status == StatusCompleted })
		if !s.transferLease.tryLock() {
			waitLease, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if err := s.transferLease.lock(waitLease); err != nil {
				t.Fatal("transfer lease was not released")
			}
			cancel()
		}
		close(stop)
	}
}

func jobsConflict(a, b *Job) bool {
	return newJobTrees(a).conflictsWith(b)
}

func TestJobsConflictTargets(t *testing.T) {
	t.Parallel()
	copyJob := orderJob("copy", TypeCopy, "/lantern", "/harbor")
	renames := func(j *Job) *Job { j.RenameExpected = true; return j }
	for _, tc := range []struct {
		name string
		job  *Job
		want bool
	}{
		{"shared destination directory", renames(orderJob("a", TypeMove, "/clover", "/harbor")), false},
		{"rename to the same target", renames(orderJob("a", TypeMove, "/other/lantern", "/harbor")), true},
		{"moves the destination directory", orderJob("a", TypeMove, "/harbor", "/orchard"), true},
		{"writes into the source", orderJob("a", TypeMove, "/clover", "/lantern"), true},
		{"beside the target", orderJob("a", TypeDelete, "/harbor/ember", ""), false},
		{"similar name", orderJob("a", TypeDelete, "/lantern2", ""), false},
		{"index path of the source", orderJob("a", TypeDelete, "fileindex:///lantern", ""), true},
		{"copy of the same source", orderJob("a", TypeCopy, "/lantern", "/orchard"), false},
		{"copying move of the source", orderJob("a", TypeMove, "/lantern/ember", "/absent"), true},
		{"copy of what it writes", orderJob("a", TypeCopy, "/harbor/lantern", "/orchard"), true},
		{"copy to the same target", orderJob("a", TypeCopy, "/other/lantern", "/harbor"), false},
		{"extract of the source", orderJob("a", TypeExtract, "/lantern/ember.tar", "/orchard"), false},
		{"extract that deletes the archive", &Job{Type: TypeExtract, ExtractDeleteArchive: true, Sources: pathloc.PathsForTest("/lantern/ember.tar")}, true},
		{"rsync of the source", orderJob("a", TypeRsync, "/lantern", "/orchard"), true},
		{"index scan", &Job{Type: TypeTask, Task: &Task{}, Sources: pathloc.PathsForTest("/")}, false},
	} {
		if got := jobsConflict(tc.job, copyJob); got != tc.want {
			t.Errorf("%s: conflict = %v, want %v", tc.name, got, tc.want)
		}
		if got := jobsConflict(copyJob, tc.job); got != tc.want {
			t.Errorf("%s (swapped): conflict = %v, want %v", tc.name, got, tc.want)
		}
	}
}
