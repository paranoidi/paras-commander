package jobs

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/paranoidi/paras-commander/internal/pathloc"
)

// countStub is a CountFunc whose walk reports files/bytes and ends when done is closed.
type countStub struct {
	started chan context.Context
	done    chan struct{}
	err     error
}

func newCountStub(err error) *countStub {
	return &countStub{started: make(chan context.Context, 10), done: make(chan struct{}), err: err}
}

func (c *countStub) walk(ctx context.Context, _ []pathloc.Path, _ pathloc.Path, _ ScanWalkHooks) PlanProducer {
	c.started <- ctx
	return PlanProducer{
		Totals: func() (int, int, int64) { return 3, 1, 700 },
		Done:   c.done,
		Err:    func() error { return c.err },
	}
}

// crossDeviceMove is a move that needs a count: its unreadable source parent has no known device.
func crossDeviceMove(id string) *Job {
	return &Job{
		ID: id, Type: TypeMove, Status: StatusScanning,
		Sources: pathloc.PathsForTest("/absent-orchard/" + id), Destination: pathloc.MustParse("/absent-harbor/deep"),
	}
}

func waitJob(t *testing.T, s *State, id, what string, ok func(*Job) bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if j := s.Job(id); j != nil && ok(j) {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s: %+v", what, s.Job(id))
}

func TestQueuedMoveIsCountedWithoutBlockingIt(t *testing.T) {
	t.Parallel()
	s := NewState()
	s.SetScanConfig(ScanConfig{ProgressMinInterval: 5 * time.Millisecond})
	stub := newCountStub(nil)
	s.SetCountFunc(stub.walk)
	s.AddJob(crossDeviceMove("lantern"))
	s.AddJob(crossDeviceMove("meadow"))
	<-stub.started
	select {
	case <-stub.started:
		t.Fatal("two counts run at once")
	case <-time.After(30 * time.Millisecond):
	}
	counting := 0
	for _, j := range s.AllJobs() {
		if j.Status != StatusQueued {
			t.Fatalf("%s status = %s, want queued", j.ID, j.Status)
		}
		if j.Counting {
			counting++
		}
	}
	if counting != 1 {
		t.Fatalf("counting jobs = %d, want 1", counting)
	}
	close(stub.done)
	for _, id := range []string{"lantern", "meadow"} {
		waitJob(t, s, id, "final count", func(j *Job) bool {
			return !j.Counting && j.EstimatedBytes == 700 && j.TotalBytes == 700 && j.TotalFiles == 3 && !j.TotalsComplete
		})
	}
}

func TestQueuedMoveCountStopsWhenJobStarts(t *testing.T) {
	t.Parallel()
	s := NewState()
	s.SetScanConfig(ScanConfig{ProgressMinInterval: 5 * time.Millisecond})
	stub := newCountStub(nil)
	s.SetCountFunc(stub.walk)
	release := make(chan struct{})
	s.SetTransferFunc(func(context.Context, *Job, func(Event), func(BlockerRequest) BlockerAnswer) error {
		<-release
		return nil
	})
	s.AddJob(crossDeviceMove("compass"))
	ctx := <-stub.started
	stop := make(chan struct{})
	defer close(stop)
	defer close(release)
	s.StartWorker(stop)
	select {
	case <-ctx.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("count still running after the job started")
	}
	if j := s.Job("compass"); j.Counting || j.EstimatedBytes != 0 {
		t.Fatalf("a started job must keep no unfinished count: %+v", j)
	}
}

func TestQueuedMoveFailedCountLeavesSizeUnknown(t *testing.T) {
	t.Parallel()
	s := NewState()
	s.SetScanConfig(ScanConfig{ProgressMinInterval: time.Hour})
	stub := newCountStub(errors.New("unreadable"))
	close(stub.done)
	s.SetCountFunc(stub.walk)
	s.AddJob(crossDeviceMove("ember"))
	<-stub.started
	waitJob(t, s, "ember", "failed count", func(j *Job) bool {
		return !j.Counting && j.TotalBytes == 0 && j.TotalFiles == 0 && j.Status == StatusQueued
	})
}

func TestRenameExpected(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	src := filepath.Join(dir, "willow.txt")
	if err := os.WriteFile(src, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, src, dest string
		want            bool
	}{
		{"same directory tree", src, dir, true},
		{"new name", src, filepath.Join(dir, "sorrel.txt"), true},
		{"unknown destination", src, filepath.Join(dir, "absent", "deep"), false},
		{"unknown source", filepath.Join(dir, "absent", "pebble"), dir, false},
		{"to another host", src, "sftp://harbor/meadow", false},
	} {
		job := &Job{Type: TypeMove, Sources: pathloc.PathsForTest(tc.src), Destination: pathloc.MustParse(tc.dest)}
		job.ComputeVolumeDevs()
		if len(job.VolumeDevs) == 0 && tc.want {
			t.Skip("no device IDs on this platform")
		}
		if job.RenameExpected != tc.want {
			t.Errorf("%s: RenameExpected = %v, want %v", tc.name, job.RenameExpected, tc.want)
		}
	}
}

func TestComputeQueueETAsUnknownAndRenamedMoves(t *testing.T) {
	t.Parallel()
	now := time.Now()
	run := &Job{ID: "run", Type: TypeMove, Status: StatusRunning, StartedAt: now.Add(-10 * time.Second), TotalBytes: 2000, EstimatedBytes: 2000, DoneBytes: 1000, ETABytesPerSec: 100}
	renamed := &Job{ID: "renamed", Type: TypeMove, Status: StatusQueued, RenameExpected: true, TotalBytes: 1 << 40, EstimatedBytes: 1 << 40}
	known := &Job{ID: "known", Type: TypeMove, Status: StatusQueued, TotalBytes: 1000, EstimatedBytes: 1000}
	unknown := &Job{ID: "unknown", Type: TypeMove, Status: StatusQueued}
	last := &Job{ID: "last", Type: TypeMove, Status: StatusQueued, TotalBytes: 1000, EstimatedBytes: 1000}
	task := &Job{ID: "task", Type: TypeTask, Status: StatusRunning, Task: &Task{}}

	check := func(jobs []*Job, want map[string]string) {
		t.Helper()
		got := ComputeQueueETAs(jobs, now)
		for id, w := range want {
			if got[id] != w {
				t.Errorf("ETA of %s = %q, want %q", id, got[id], w)
			}
		}
	}
	check([]*Job{task, run, renamed, known, unknown, last},
		map[string]string{"run": "10s", "renamed": "10s", "known": "20s", "unknown": "—", "last": "30s+"})
	// A count under way gives a growing lower bound; a finished one an estimate.
	unknown.TotalBytes, unknown.Counting = 500, true
	check([]*Job{run, unknown, last}, map[string]string{"unknown": "15s+", "last": "25s+"})
	unknown.EstimatedBytes, unknown.Counting = 500, false
	check([]*Job{run, unknown, last}, map[string]string{"unknown": "15s", "last": "25s"})
}
