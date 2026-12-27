package jobbridge

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

// TestMispredictedRenameWaitsForLeaseBeforeCopying runs a real cross-device move that was expected
// to only rename: it must start beside a running transfer but copy nothing until that one ends.
func TestMispredictedRenameWaitsForLeaseBeforeCopying(t *testing.T) {
	t.Parallel()
	other, err := os.MkdirTemp("/dev/shm", "lantern-")
	if err != nil {
		t.Skip("no second filesystem to move from")
	}
	t.Cleanup(func() { _ = os.RemoveAll(other) })
	src, dest := filepath.Join(other, "clover.txt"), t.TempDir()
	if err := os.WriteFile(src, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	transfer := TransferFunc(cfg.Operations, cfg.Jobs, cfg.Compare, nil, nil, nil, nil)
	s := jobs.NewState()
	running, release := make(chan struct{}), make(chan struct{})
	s.SetTransferFunc(func(ctx context.Context, job *jobs.Job, emit func(jobs.Event), wait func(jobs.BlockerRequest) jobs.BlockerAnswer) error {
		if job.ID == "running" {
			close(running)
			<-release
			return nil
		}
		return transfer(ctx, job, emit, wait)
	})
	move := &jobs.Job{ID: "move", Type: jobs.TypeMove, Status: jobs.StatusPaused, Sources: pathloc.PathsForTest(src), Destination: pathloc.MustParse(dest), DestIsDir: true}
	s.AddJob(move)
	if move.RenameExpected {
		t.Skip("/dev/shm and the temp directory share a device")
	}
	move.RenameExpected = true // what a bind mount looks like
	s.AddJob(&jobs.Job{ID: "running", Type: jobs.TypeCopy, Status: jobs.StatusQueued, Sources: pathloc.PathsForTest("/harbor"), Destination: pathloc.MustParse("/meadow")})
	stop := make(chan struct{})
	defer close(stop)
	s.StartWorker(stop)
	<-running
	s.ResumeJob("move")

	waitFor := func(what string, ok func(*jobs.Job) bool) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
			if j := s.Job("move"); j != nil && ok(j) {
				return
			}
		}
		t.Fatalf("timeout waiting for the move to be %s", what)
	}
	waitFor("queued for the lease", func(j *jobs.Job) bool { return j.Status == jobs.StatusQueued && !j.StartedAt.IsZero() })
	target := filepath.Join(dest, "clover.txt")
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("copied beside the running transfer (stat err %v)", err)
	}
	close(release)
	waitFor("completed", func(j *jobs.Job) bool { return j.Status == jobs.StatusCompleted })
	if got, err := os.ReadFile(target); err != nil || string(got) != "payload" {
		t.Fatalf("target = %q, %v", got, err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("source still there (stat err %v)", err)
	}
}
