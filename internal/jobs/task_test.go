package jobs

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

// applyUntilFinished applies the state's events like the app loop until job id finishes and
// returns its final copy.
func applyUntilFinished(t *testing.T, s *State, id string) *Job {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case ev := <-s.Events():
			s.ApplyEvent(ev)
			if ev.JobID == id && ev.Status.IsFinished() {
				return s.Job(id)
			}
		case <-deadline:
			t.Fatalf("job %s did not finish", id)
			return nil
		}
	}
}

// applyUntilAllFinished applies events until every job in ids has finished, in any order.
func applyUntilAllFinished(t *testing.T, s *State, ids ...string) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for len(ids) > 0 {
		select {
		case ev := <-s.Events():
			s.ApplyEvent(ev)
			if ev.Status.IsFinished() {
				ids = slices.DeleteFunc(ids, func(id string) bool { return id == ev.JobID })
			}
		case <-deadline:
			t.Fatalf("jobs %v did not finish", ids)
		}
	}
}

func TestTaskJobReportsProgressAndWarnings(t *testing.T) {
	s := NewState()
	s.SetScanConfig(ScanConfig{ProgressMinInterval: 0})
	stop := make(chan struct{})
	s.StartWorker(stop)
	defer close(stop)

	task := &Task{Title: "lantern sweep", Lease: "lantern", Run: func(_ context.Context, r TaskReporter) error {
		for i := 1; i <= 3; i++ {
			r.Progress(TaskProgress{TotalFiles: 3, DoneFiles: i, DoneBytes: int64(i) * 100, CurrentPath: "/orchard/pebble"})
		}
		r.Warn("skipped /orchard/thistle: unreadable")
		return nil
	}}
	job := NewTaskJob(task, pathloc.PathsForTest("/orchard"))
	s.AddJob(job)
	got := applyUntilFinished(t, s, job.ID)

	if got.Status != StatusCompleted {
		t.Fatalf("status = %s, want completed", got.Status)
	}
	if got.Type != TypeTask || got.Title() != "lantern sweep" {
		t.Fatalf("type/title = %s/%q", got.Type, got.Title())
	}
	if got.TotalFiles != 3 || got.DoneFiles != 3 || got.DoneBytes != 300 {
		t.Fatalf("totals = %d/%d files %d bytes, want 3/3 300", got.DoneFiles, got.TotalFiles, got.DoneBytes)
	}
	if len(got.Warnings) != 1 || got.Warnings[0] != "skipped /orchard/thistle: unreadable" {
		t.Fatalf("warnings = %v", got.Warnings)
	}
}

// TestTaskJobFinishSource: a task starts with every source started and finishes them one by
// one.
func TestTaskJobFinishSource(t *testing.T) {
	s := NewState()
	stop := make(chan struct{})
	s.StartWorker(stop)
	defer close(stop)

	var mid []SourcePhase
	var job *Job
	job = NewTaskJob(&Task{Title: "ferry", Lease: "ferry", Run: func(_ context.Context, r TaskReporter) error {
		r.FinishSource(1)
		mid = job.SourcePhases()
		return nil
	}}, pathloc.PathsForTest("/orchard/acorn", "/orchard/bramble", "/orchard/clover"))
	s.AddJob(job)
	applyUntilFinished(t, s, job.ID)
	if want := []SourcePhase{SourceStarted, SourceFinished, SourceStarted}; !slices.Equal(mid, want) {
		t.Fatalf("phases = %v, want %v", mid, want)
	}
}

func TestTaskJobFailsWithError(t *testing.T) {
	s := NewState()
	stop := make(chan struct{})
	s.StartWorker(stop)
	defer close(stop)

	job := NewTaskJob(&Task{Title: "meadow", Lease: "meadow", Run: func(context.Context, TaskReporter) error {
		return errors.New("index is locked")
	}}, nil)
	s.AddJob(job)
	got := applyUntilFinished(t, s, job.ID)
	if got.Status != StatusFailed || got.Error != "index is locked" {
		t.Fatalf("status/error = %s/%q", got.Status, got.Error)
	}
}

func TestRenameTaskJobFilesItsJournal(t *testing.T) {
	s := NewState()
	stop := make(chan struct{})
	s.StartWorker(stop)
	defer close(stop)

	from, to := pathloc.MustParse("/quarry/lantern.txt"), pathloc.MustParse("/quarry/beacon.txt")
	task := &Task{Title: "Rename", Lease: "rename", Run: func(_ context.Context, r TaskReporter) error {
		r.Journal([]ops.UndoStep{{Kind: ops.UndoMoveBack, Path: to, From: from}})
		return nil
	}}
	job := NewRenameTaskJob(task, from)
	s.AddJob(job)
	got := applyUntilFinished(t, s, job.ID)
	if got.Status != StatusCompleted || got.Type != TypeRename || !got.Undoable() {
		t.Fatalf("status/type/undoable = %s/%s/%v, undo = %v", got.Status, got.Type, got.Undoable(), got.Undo)
	}
}

func TestTaskJobCancelCancelsContext(t *testing.T) {
	s := NewState()
	stop := make(chan struct{})
	s.StartWorker(stop)
	defer close(stop)

	running := make(chan struct{})
	job := NewTaskJob(&Task{Title: "harbor", Lease: "harbor", Run: func(ctx context.Context, r TaskReporter) error {
		r.Progress(TaskProgress{DoneFiles: 1, CurrentPath: "/harbor/rope"})
		close(running)
		<-ctx.Done()
		return ctx.Err()
	}}, pathloc.PathsForTest("/harbor"))
	s.AddJob(job)
	<-running
	if !s.HasUnfinishedWork() {
		t.Fatal("a running task must count as unfinished work (quit confirmation)")
	}
	if !s.CancelJob(job.ID) {
		t.Fatal("CancelJob did not find the running task")
	}
	got := applyUntilFinished(t, s, job.ID)
	if got.Status != StatusCanceled {
		t.Fatalf("status = %s, want canceled", got.Status)
	}
	if got.DoneFiles != 1 {
		t.Fatalf("done files = %d, want the last reported 1", got.DoneFiles)
	}
}

// TestTaskLeaseSerializesSameName checks two tasks on one lease never overlap, while a task on
// another lease and a transfer run beside them.
func TestTaskLeaseSerializesSameName(t *testing.T) {
	s := NewState()
	stop := make(chan struct{})
	release := make(chan struct{})
	copyStarted := make(chan struct{})
	s.SetTransferFunc(func(ctx context.Context, job *Job, emit func(Event), waitBlocker func(BlockerRequest) BlockerAnswer) error {
		close(copyStarted)
		<-release
		return nil
	})
	s.StartWorker(stop)
	defer close(stop)

	s.AddJob(&Job{ID: "copy-walnut", Type: TypeCopy, Status: StatusQueued, Sources: pathloc.PathsForTest("/walnut"), Destination: pathloc.MustParse("/cedar")})
	<-copyStarted

	var mu sync.Mutex
	inLease, maxInLease := 0, 0
	otherRan := make(chan struct{})
	sameLease := func(context.Context, TaskReporter) error {
		mu.Lock()
		inLease++
		maxInLease = max(maxInLease, inLease)
		mu.Unlock()
		time.Sleep(30 * time.Millisecond)
		mu.Lock()
		inLease--
		mu.Unlock()
		return nil
	}
	a := NewTaskJob(&Task{Title: "a", Lease: "fileindex", Run: sameLease}, nil)
	b := NewTaskJob(&Task{Title: "b", Lease: "fileindex", Run: sameLease}, nil)
	c := NewTaskJob(&Task{Title: "c", Lease: "compass", Run: func(context.Context, TaskReporter) error {
		close(otherRan)
		return nil
	}}, nil)
	s.AddJob(a)
	s.AddJob(b)
	s.AddJob(c)

	select {
	case <-otherRan:
	case <-time.After(3 * time.Second):
		t.Fatal("a task on its own lease must run while the copy holds the transfer lease")
	}
	applyUntilAllFinished(t, s, a.ID, b.ID) // the lease mutex is not FIFO: b may run first
	close(release)
	mu.Lock()
	defer mu.Unlock()
	if maxInLease != 1 {
		t.Fatalf("tasks on one lease overlapped: %d at once", maxInLease)
	}
}

func TestTaskJobCannotPauseOrRetry(t *testing.T) {
	s := NewState()
	job := NewTaskJob(&Task{Title: "ember", Lease: "ember"}, nil)
	s.AddJob(job) // no worker: it stays queued
	if s.PauseQueuedJob(job.ID) {
		t.Fatal("a queued task must not pause")
	}
	if !s.CancelJob(job.ID) {
		t.Fatal("cancel queued task")
	}
	for range len(s.Events()) {
		s.ApplyEvent(<-s.Events())
	}
	if got := s.Job(job.ID); got == nil || got.Status != StatusCanceled {
		t.Fatalf("job = %+v, want canceled", got)
	}
	if s.RetryJob(job.ID) {
		t.Fatal("a task must not retry")
	}
}

// TestCancelRunningTaskShowsCanceling checks a cancel is visible at once while the task winds
// down, and that a late EventStarted does not hide it.
func TestCancelRunningTaskShowsCanceling(t *testing.T) {
	s := NewState()
	stop := make(chan struct{})
	defer close(stop)
	s.StartWorker(stop)

	running := make(chan struct{})
	release := make(chan struct{})
	job := NewTaskJob(&Task{Title: "lantern", Lease: "lantern", Run: func(ctx context.Context, r TaskReporter) error {
		close(running)
		<-ctx.Done()
		<-release // a slow wind-down: the worker has not returned yet
		return ctx.Err()
	}}, pathloc.PathsForTest("/lantern"))
	s.AddJob(job)
	<-running
	if !s.CancelJob(job.ID) {
		t.Fatal("CancelJob did not find the running task")
	}
	if got := s.Job(job.ID).Status; got != StatusCanceling {
		t.Fatalf("status after cancel = %s, want canceling", got)
	}
	s.ApplyEvent(Event{Type: EventStarted, JobID: job.ID, Status: StatusRunning})
	s.ApplyEvent(Event{Type: EventJobResumed, JobID: job.ID, Status: StatusRunning})
	if got := s.Job(job.ID).Status; got != StatusCanceling {
		t.Fatalf("status after a late event = %s, want canceling", got)
	}
	if !s.CancelJob(job.ID) {
		t.Fatal("a second cancel must still find the job")
	}
	if !s.HasUnfinishedWork() {
		t.Fatal("a canceling task is still unfinished work")
	}
	close(release)
	if got := applyUntilFinished(t, s, job.ID); got.Status != StatusCanceled {
		t.Fatalf("final status = %s, want canceled", got.Status)
	}
}

// TestRsyncJobBytesTotalsAndRetry: a TypeRsync job reports its byte total through the task
// reporter (so the jobs view has a ratio and an ETA), is not pausable but is retryable, and a
// retry runs the same task again under the same ID.
func TestRsyncJobBytesTotalsAndRetry(t *testing.T) {
	s := NewState()
	s.SetScanConfig(ScanConfig{})
	stop := make(chan struct{})
	s.StartWorker(stop)
	defer close(stop)

	var mu sync.Mutex
	runs := 0
	task := &Task{Title: "rsync", Lease: "rsync", Run: func(_ context.Context, r TaskReporter) error {
		mu.Lock()
		runs++
		n := runs
		mu.Unlock()
		r.Progress(TaskProgress{TotalFiles: 4, DoneFiles: 2, DoneBytes: 500, TotalBytes: 800})
		r.Progress(TaskProgress{TotalFiles: 4, DoneFiles: 4, DoneBytes: 900, TotalBytes: 900})
		if n == 1 {
			return errors.New("rsync: partial transfer due to error (exit 23)")
		}
		return nil
	}}
	job := NewRsyncJob(task, pathloc.PathsForTest("/orchard/acorn"), pathloc.MustParse("/meadow"))
	if job.Type != TypeRsync || !job.DestIsDir || job.Destination.String() != "/meadow" {
		t.Fatalf("job = type %s dest %q isDir %v", job.Type, job.Destination, job.DestIsDir)
	}
	if TypeRsync.Pausable() || TypeRsync.SoftStoppable() || !TypeRsync.Retryable() || TypeTask.Retryable() {
		t.Fatal("rsync runs as a task: not pausable or soft-stoppable, but retryable")
	}
	s.AddJob(job)
	got := applyUntilFinished(t, s, job.ID)
	if got.Status != StatusFailed || got.TotalBytes != 900 || got.DoneBytes != 900 || got.TotalFiles != 4 {
		t.Fatalf("first run: status %s bytes %d/%d files %d", got.Status, got.DoneBytes, got.TotalBytes, got.TotalFiles)
	}
	if !s.RetryJob(job.ID) {
		t.Fatal("a failed rsync job must be retryable")
	}
	got = applyUntilFinished(t, s, job.ID)
	mu.Lock()
	defer mu.Unlock()
	if runs != 2 || got.Status != StatusCompleted || got.Type != TypeRsync || got.Destination.String() != "/meadow" || !got.DestIsDir {
		t.Fatalf("retry: runs %d status %s type %s dest %q", runs, got.Status, got.Type, got.Destination)
	}
}

func TestCanceledItemsRsyncKnowsNothingLeft(t *testing.T) {
	if n, count := CanceledItems(TypeRsync, 0, 0, false, 0, 0); n != 0 || count != CanceledKnown {
		t.Fatalf("CanceledItems(rsync) = %d, %v", n, count)
	}
}

// TestTaskReporterSendsThrottledSample: a sample held back by the throttle is sent when the
// interval ends, without another report.
func TestTaskReporterSendsThrottledSample(t *testing.T) {
	s := NewState()
	s.SetScanConfig(ScanConfig{ProgressMinInterval: 20 * time.Millisecond})
	stop := make(chan struct{})
	s.StartWorker(stop)
	defer close(stop)

	release := make(chan struct{})
	job := NewTaskJob(&Task{Title: "lantern", Lease: "lantern", Run: func(_ context.Context, r TaskReporter) error {
		r.Progress(TaskProgress{Workers: 3})
		r.Progress(TaskProgress{Workers: 4})
		<-release
		return nil
	}}, nil)
	s.AddJob(job)
	timeout := time.After(5 * time.Second)
	for sent := false; !sent; {
		select {
		case ev := <-s.Events():
			sent = ev.Type == EventProgress && ev.Workers == 4
			s.ApplyEvent(ev)
		case <-timeout:
			t.Fatal("the last sample was not sent while the task ran")
		}
	}
	close(release)
	applyUntilFinished(t, s, job.ID)
}
