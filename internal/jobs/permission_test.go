package jobs

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

func readOnlyParent(t *testing.T) string {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	dir := filepath.Join(t.TempDir(), "meadow")
	if err := os.Mkdir(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	return dir
}

func waitForBlocker(t *testing.T, s *State, id string) BlockerDetails {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		if j := s.FirstWaitingBlockerJob(); j != nil && j.ID == id && j.PendingBlocker != nil {
			return *j.PendingBlocker
		}
		select {
		case <-deadline:
			t.Fatalf("job %s never parked on a blocker", id)
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func mkdirPlan(parent string) ops.MkdirPlan {
	return ops.MkdirPlan{Path: pathloc.FileMust(filepath.Join(parent, "lantern")).String(), Name: "lantern"}
}

// A permission-denied step of a transfer job parks it on a permission blocker; Skip resumes the step with
// ErrPermissionSkipped.
func TestPermissionBlockerParksTransferJob(t *testing.T) {
	parent := readOnlyParent(t)
	s := NewState()
	s.SetElevate(true)
	got := make(chan error, 1)
	s.SetTransferFunc(func(ctx context.Context, job *Job, emit func(Event), waitBlocker func(BlockerRequest) BlockerAnswer) error {
		err := ops.ExecuteMkdir(ctx, mkdirPlan(parent))
		got <- err
		return nil
	})
	stop := make(chan struct{})
	s.StartWorker(stop)
	defer close(stop)
	job := &Job{ID: "walrus", Type: TypeCopy, Status: StatusQueued, Sources: pathloc.PathsForTest("/a"), Destination: pathloc.MustParse("/b")}
	s.AddJob(job)

	b := waitForBlocker(t, s, job.ID)
	if b.Kind != BlockerKindPermission || b.Permission == nil || b.Permission.Op != "mkdir" || b.Permission.Err == "" || b.Permission.NoPassword && b.Permission.BadPassword {
		t.Fatalf("blocker = %+v / %+v", b, b.Permission)
	}
	s.SubmitBlockerAnswer(job.ID, BlockerAnswer{Decision: DecisionSkip})
	select {
	case err := <-got:
		if !errors.Is(err, ops.ErrPermissionSkipped) {
			t.Fatalf("err = %v, want ErrPermissionSkipped", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("step never resumed")
	}
}

// A task job never takes the transfer lease, so parking it on a permission blocker must not
// release the lease a running transfer holds.
func TestPermissionBlockerOfTaskKeepsTransferLease(t *testing.T) {
	parent := readOnlyParent(t)
	s := NewState()
	s.SetElevate(true)
	copyRunning := make(chan struct{})
	release := make(chan struct{})
	s.SetTransferFunc(func(ctx context.Context, job *Job, emit func(Event), waitBlocker func(BlockerRequest) BlockerAnswer) error {
		close(copyRunning)
		<-release
		return nil
	})
	stop := make(chan struct{})
	s.StartWorker(stop)
	defer close(stop)
	s.AddJob(&Job{ID: "copy-cedar", Type: TypeCopy, Status: StatusQueued, Sources: pathloc.PathsForTest("/a"), Destination: pathloc.MustParse("/b")})
	<-copyRunning

	taskErr := make(chan error, 1)
	task := NewTaskJob(&Task{Title: "mkdir", Lease: "test", Run: func(ctx context.Context, _ TaskReporter) error {
		err := ops.ExecuteMkdir(ctx, mkdirPlan(parent))
		taskErr <- err
		return err
	}}, nil)
	s.AddJob(task)

	waitForBlocker(t, s, task.ID)
	if s.transferLease.TryLock() {
		t.Fatal("parked task released the transfer lease of the running copy")
	}
	s.SubmitBlockerAnswer(task.ID, BlockerAnswer{Decision: DecisionSkip})
	if err := <-taskErr; !errors.Is(err, ops.ErrPermissionSkipped) {
		t.Fatalf("task err = %v", err)
	}
	close(release)
}

// permissionWait maps the blocker answer to the Elevator's decision and carries the password.
func TestPermissionWaitMapsAnswers(t *testing.T) {
	ask := func(ctx context.Context, ans BlockerAnswer) (ops.PermissionAnswer, *BlockerRequest) {
		var seen *BlockerRequest
		wait := permissionWait(func(req BlockerRequest) BlockerAnswer {
			seen = &req
			return ans
		})
		return wait(ctx, ops.PermissionRequest{Op: "copy", Path: "/srv/otter", Err: errors.New("denied"), BadPassword: true}), seen
	}
	got, req := ask(context.Background(), BlockerAnswer{Decision: DecisionElevate, Password: "heron"})
	if got.Decision != ops.PermissionElevate || got.Password != "heron" {
		t.Fatalf("elevate = %+v", got)
	}
	if p := req.Permission; req.Kind != BlockerKindPermission || p.Op != "copy" || p.Path != "/srv/otter" || p.Err != "denied" || !p.BadPassword {
		t.Fatalf("request = %+v / %+v", req, p)
	}
	if got, _ := ask(context.Background(), BlockerAnswer{Decision: DecisionSkip}); got.Decision != ops.PermissionSkip {
		t.Fatalf("skip = %+v", got)
	}
	if got, _ := ask(context.Background(), BlockerAnswer{Decision: DecisionCancel}); got.Decision != ops.PermissionAbort {
		t.Fatalf("cancel = %+v", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, req := ask(ctx, BlockerAnswer{Decision: DecisionElevate}); got.Decision != ops.PermissionAbort || req != nil {
		t.Fatalf("canceled ctx = %+v, asked = %v", got, req != nil)
	}
}

func TestWarningEventAddsJobWarning(t *testing.T) {
	s := NewState()
	job := NewTaskJob(&Task{Title: "harbor", Lease: "harbor"}, nil)
	s.AddJob(job)
	s.ApplyEvent(Event{Type: EventWarning, JobID: job.ID, Status: StatusRunning, Warning: "permissions 0755 not kept on \"/mnt/quarry/lark.sh\": operation not permitted"})
	if got := s.Job(job.ID); got == nil || len(got.Warnings) != 1 {
		t.Fatalf("warnings = %v, want the one warning", got)
	}
}
