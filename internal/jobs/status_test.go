package jobs

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/paranoidi/paras-commander/internal/pathloc"
)

func TestSetStatusFollowsTheTable(t *testing.T) {
	for _, tc := range []struct {
		from, to Status
		want     bool
	}{
		{StatusQueued, StatusRunning, true},
		{StatusRunning, StatusQueued, true}, // waits to take the transfer lease back
		{StatusRunning, StatusRunning, true},
		{StatusCanceling, StatusCompleted, true},
		{StatusCanceling, StatusRunning, false},
		{StatusCanceling, StatusWaitingDecision, false},
		{StatusPaused, StatusRunning, false},
		{StatusCanceled, StatusRunning, false},
		{StatusFailed, StatusCompleted, false},
	} {
		j := &Job{Status: tc.from}
		if got := j.setStatus(tc.to); got != tc.want || (j.Status == tc.to) != tc.want {
			t.Errorf("%s to %s: %v, status %s, want allowed=%v", tc.from, tc.to, got, j.Status, tc.want)
		}
		if moved := tc.want && tc.from != tc.to; j.FinishedAt.IsZero() == (moved && tc.to.IsFinished()) {
			t.Errorf("%s to %s: FinishedAt = %v", tc.from, tc.to, j.FinishedAt)
		}
	}
	for from, tos := range statusMoves {
		for _, to := range tos {
			if _, ok := statusMoves[to]; !ok && !to.IsFinished() {
				t.Errorf("%s leads to %s, which has no way on", from, to)
			}
		}
	}
}

func applyEvents(s *State) {
	for _, ev := range s.DrainEvents() {
		s.ApplyEvent(ev)
	}
}

// waitStatus waits until job id is listed with status want.
func waitStatus(t *testing.T, s *State, id string, want Status) {
	t.Helper()
	var got *Job
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if got = s.Job(id); got != nil && got.Status == want {
			return
		}
	}
	t.Fatalf("job %s = %+v, want status %s", id, got, want)
}

// queuedExtract is a job that needs the transfer lease and no scan, on its own paths.
func queuedExtract(id string) *Job {
	return &Job{ID: id, Type: TypeExtract, Status: StatusQueued, Sources: pathloc.PathsForTest("/" + id), Destination: pathloc.MustParse("/harbor-" + id)}
}

// A queued job canceled while another transfer runs stays listed, and a retry of it runs although
// the canceled run's goroutine is still waiting for the lease under the same ID.
func TestCancelQueuedBehindTransferStaysListedAndRetries(t *testing.T) {
	s := NewState()
	release := map[string]chan struct{}{"meadow": make(chan struct{}), "orchard": make(chan struct{})}
	s.TransferFunc = func(ctx context.Context, job *Job, _ func(Event), _ func(BlockerRequest) BlockerAnswer) error {
		select {
		case <-release[job.ID]:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	stop := make(chan struct{})
	s.StartWorker(stop)
	defer close(stop)

	s.AddJob(queuedExtract("meadow"))
	waitStatus(t, s, "meadow", StatusRunning)
	s.AddJob(queuedExtract("orchard"))
	waitPendingDequeuedCount(t, s, 1)
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(time.Millisecond) {
		s.mu.Lock()
		registered := s.cancelRun["orchard"] != nil
		s.mu.Unlock()
		if registered {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("orchard's run never registered")
		}
	}

	if !s.CancelJob("orchard") {
		t.Fatal("CancelJob = false")
	}
	if j := s.Job("orchard"); j == nil || j.Status != StatusCanceled || j.FinishedAt.IsZero() {
		t.Fatalf("canceled job = %+v, want it listed as canceled", j)
	}
	if !s.RetryJob("orchard") {
		t.Fatal("RetryJob = false")
	}
	applyEvents(s) // the first run's EventCanceled must not end the retry
	waitStatus(t, s, "orchard", StatusQueued)

	close(release["meadow"])
	waitStatus(t, s, "orchard", StatusRunning)
	if !s.CancelJob("orchard") {
		t.Fatal("canceling the retry failed")
	}
	waitStatus(t, s, "orchard", StatusCanceled) // needs the retry's own cancel func
}

// The failure event of a run that is only drained after its retry started leaves the retry alone.
func TestStaleFailureEventLeavesRetryRunning(t *testing.T) {
	s := NewState()
	hold := make(chan struct{})
	first := true
	s.TransferFunc = func(context.Context, *Job, func(Event), func(BlockerRequest) BlockerAnswer) error {
		if first {
			first = false
			return errors.New("quartz broke")
		}
		<-hold
		return nil
	}
	stop := make(chan struct{})
	s.StartWorker(stop)
	defer close(stop)

	s.AddJob(queuedExtract("willow"))
	waitStatus(t, s, "willow", StatusFailed)
	if !s.RetryJob("willow") {
		t.Fatal("RetryJob = false")
	}
	waitStatus(t, s, "willow", StatusRunning)
	applyEvents(s)
	if j := s.Job("willow"); j == nil || j.Status != StatusRunning || j.Error != "" {
		t.Fatalf("retry after the stale event = %+v, want it running without an error", j)
	}
	close(hold)
	waitStatus(t, s, "willow", StatusCompleted)
}

// A job canceled while it asks something is listed as canceling until its run ends.
func TestCancelWaitingDecisionStaysListed(t *testing.T) {
	s := NewState()
	answered, end := make(chan struct{}), make(chan struct{})
	s.TransferFunc = func(_ context.Context, _ *Job, _ func(Event), wait func(BlockerRequest) BlockerAnswer) error {
		ans := wait(BlockerRequest{Kind: BlockerKindConflict, Conflict: &ConflictRequest{}})
		close(answered)
		<-end
		if ans.Decision == DecisionCancel {
			return ErrUserCanceled
		}
		return nil
	}
	stop := make(chan struct{})
	s.StartWorker(stop)
	defer close(stop)

	s.AddJob(queuedExtract("lantern"))
	waitStatus(t, s, "lantern", StatusWaitingDecision)
	if !s.CancelJob("lantern") {
		t.Fatal("CancelJob = false")
	}
	if j := s.Job("lantern"); j == nil || j.Status != StatusCanceling {
		t.Fatalf("after cancel = %+v, want canceling", j)
	}
	<-answered
	if j := s.Job("lantern"); j == nil || j.Status != StatusCanceling {
		t.Fatalf("after the run resumed = %+v, want canceling", j)
	}
	close(end)
	waitStatus(t, s, "lantern", StatusCanceled)
}
