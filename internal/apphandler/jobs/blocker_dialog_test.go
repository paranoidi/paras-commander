package jobs

import (
	"context"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
)

// newBlockerTestHandler wires a Handler over a live jobs.State whose worker is running, so
// blocker jobs actually enter state.waitingBlocker (ApplyEvent alone does not — only a running
// worker does).
func newBlockerTestHandler(t *testing.T, cfg config.Config) (*Handler, *jobs.State) {
	t.Helper()
	screen := tcelltest.NewScreen(t, 100, 30)

	state := jobs.NewState()
	state.SetTransferFunc(func(_ context.Context, job *jobs.Job, _ func(jobs.Event), waitBlocker func(jobs.BlockerRequest) jobs.BlockerAnswer) error {
		_ = waitBlocker(jobs.BlockerRequest{
			Kind: jobs.BlockerKindConflict,
			Conflict: &jobs.ConflictRequest{
				Source:      job.Sources[0].String(),
				Destination: job.Destination.String() + "/x",
			},
		})
		return nil
	})
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	state.StartWorker(stop)

	h := New(Deps{
		Host:   jobsHostStub{},
		Screen: screen,
		Model:  &ui.Model{},
		State:  state,
		Config: cfg,
	})
	return h, state
}

func addBlockerTestJob(state *jobs.State, id string) {
	state.AddJob(&jobs.Job{
		ID:          id,
		Type:        jobs.TypeCopy,
		Status:      jobs.StatusQueued,
		Sources:     pathloc.PathsForTest("/src/" + id),
		Destination: pathloc.MustParse("/dst"),
	})
}

func waitJobsWaitingDecision(t *testing.T, h *Handler, state *jobs.State, want int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		h.PollEvents()
		if state.JobsWaitingDecision() >= want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for JobsWaitingDecision>=%d (got %d)", want, state.JobsWaitingDecision())
}

func TestHandleAnswerBlockerKeyOpensDialog(t *testing.T) {
	t.Parallel()
	h, state := newBlockerTestHandler(t, config.Default())
	addBlockerTestJob(state, "block-a")
	waitJobsWaitingDecision(t, h, state, 1)

	if !h.HandleAnswerBlockerKey() {
		t.Fatal("HandleAnswerBlockerKey() = false, want true")
	}
	if !h.model.ConflictDialog.Open {
		t.Fatal("ConflictDialog.Open = false, want true")
	}
	if h.model.ConflictDialog.JobID != "block-a" {
		t.Fatalf("JobID = %q, want block-a", h.model.ConflictDialog.JobID)
	}
}

func TestBlockerDialogPostponeDoesNotSubmit(t *testing.T) {
	t.Parallel()
	h, state := newBlockerTestHandler(t, config.Default())
	addBlockerTestJob(state, "block-postpone")
	waitJobsWaitingDecision(t, h, state, 1)
	h.HandleAnswerBlockerKey()

	h.DialogCancel()
	if h.model.ConflictDialog.Open {
		t.Fatal("dialog still open after Esc postpone")
	}
	if state.JobsWaitingDecision() != 1 {
		t.Fatalf("JobsWaitingDecision = %d, want 1 (still waiting)", state.JobsWaitingDecision())
	}
}

func TestBlockerDialogSubmitDecision(t *testing.T) {
	t.Parallel()
	h, state := newBlockerTestHandler(t, config.Default())
	addBlockerTestJob(state, "block-submit")
	waitJobsWaitingDecision(t, h, state, 1)
	h.HandleAnswerBlockerKey()

	h.model.ConflictDialog.Focus = dialog.ConflictSkip
	h.HandleBlockerDialogKey(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone))
	if h.model.ConflictDialog.Open {
		t.Fatal("dialog still open after confirm")
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		idle := true
		for _, j := range state.AllJobs() {
			if j != nil && !j.Status.IsFinished() {
				idle = false
				break
			}
		}
		if idle {
			return
		}
		h.PollEvents()
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("timeout waiting for job to finish")
}

func TestBlockerDialogChainOpensNext(t *testing.T) {
	t.Parallel()
	cfg := config.Default()
	cfg.Jobs.BlockerDialogNextDebounceMS = 5000 // keep the real timer from firing during the test
	h, state := newBlockerTestHandler(t, cfg)

	addBlockerTestJob(state, "chain-1")
	waitJobsWaitingDecision(t, h, state, 1)
	addBlockerTestJob(state, "chain-2")
	waitJobsWaitingDecision(t, h, state, 2)

	h.HandleAnswerBlockerKey()
	if h.model.ConflictDialog.JobID != "chain-1" {
		t.Fatalf("first dialog JobID = %q, want chain-1", h.model.ConflictDialog.JobID)
	}
	h.model.ConflictDialog.Focus = dialog.ConflictSkip
	h.HandleBlockerDialogKey(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone))

	deadline := time.Now().Add(2 * time.Second)
	for state.JobsWaitingDecision() > 1 && time.Now().Before(deadline) {
		h.PollEvents()
		time.Sleep(5 * time.Millisecond)
	}
	if state.JobsWaitingDecision() != 1 {
		t.Fatalf("JobsWaitingDecision = %d, want 1 after first answer", state.JobsWaitingDecision())
	}

	gen := h.jobBlockerNextGen.Load()
	if !h.ApplyBlockerNextPayload(JobBlockerNextPayload{gen: gen}) {
		t.Fatal("ApplyBlockerNextPayload returned false")
	}
	if !h.model.ConflictDialog.Open {
		t.Fatal("second dialog not open after chain")
	}
	if h.model.ConflictDialog.JobID != "chain-2" {
		t.Fatalf("second dialog JobID = %q, want chain-2", h.model.ConflictDialog.JobID)
	}
}

func TestJobBlockerNextPayloadStaleGenIgnored(t *testing.T) {
	t.Parallel()
	h := New(Deps{Host: jobsHostStub{}, Model: &ui.Model{}, State: jobs.NewState(), Config: config.Default()})
	h.jobBlockerNextGen.Add(1)
	if h.ApplyBlockerNextPayload(JobBlockerNextPayload{gen: 0}) {
		t.Fatal("stale gen should not open dialog")
	}
}

func TestBlockerDialogAdvancedFlow(t *testing.T) {
	t.Parallel()
	h, state := newBlockerTestHandler(t, config.Default())
	addBlockerTestJob(state, "block-advanced")
	waitJobsWaitingDecision(t, h, state, 1)
	h.HandleAnswerBlockerKey()

	key := func(k tcell.Key) { h.HandleBlockerDialogKey(tcell.NewEventKey(k, "", tcell.ModNone)) }

	h.model.ConflictDialog.Focus = dialog.ConflictAdvanced
	key(tcell.KeyEnter)
	st := h.model.ConflictDialog
	if !st.Open || !st.Advanced {
		t.Fatalf("Enter on Advanced… must open the advanced mode, got %+v", st)
	}
	// Esc returns to the main dialog.
	h.DialogCancel()
	if st = h.model.ConflictDialog; !st.Open || st.Advanced {
		t.Fatalf("Esc in advanced must return to the main dialog, got %+v", st)
	}
	// Alt+D reopens with apply-to-all preselected; Tab jumps between groups, Space toggles the checkbox.
	h.HandleBlockerDialogKey(tcell.NewEventKey(tcell.KeyRune, "d", tcell.ModAlt))
	if !h.model.ConflictDialog.AdvAll {
		t.Fatal("apply-to-all must be checked by default")
	}
	// Row 0: Right from Ask moves to Overwrite; Space selects it.
	key(tcell.KeyRight)
	h.HandleBlockerDialogKey(tcell.NewEventKey(tcell.KeyRune, " ", tcell.ModNone))
	if got := h.model.ConflictDialog.Rules.Time[jobs.TimeDestNewer]; got != jobs.RuleOverwrite {
		t.Fatalf("Time[newer] = %v, want overwrite", got)
	}
	key(tcell.KeyTab) // size block
	key(tcell.KeyTab) // checkboxes
	key(tcell.KeyDown)
	if h.model.ConflictDialog.AdvFocus != dialog.ConflictApplyAll {
		t.Fatalf("focus = %q, want apply-to-all checkbox", h.model.ConflictDialog.AdvFocus)
	}
	h.HandleBlockerDialogKey(tcell.NewEventKey(tcell.KeyRune, " ", tcell.ModNone))
	if h.model.ConflictDialog.AdvAll {
		t.Fatal("Space on the checkbox must clear apply-to-all")
	}
	h.HandleBlockerDialogKey(tcell.NewEventKey(tcell.KeyRune, " ", tcell.ModNone))
	if !h.model.ConflictDialog.AdvAll {
		t.Fatal("Space on the checkbox must set apply-to-all")
	}
	if a := h.model.ConflictDialog.ConflictAdvancedAnswer(); a.Decision != jobs.DecisionRules.All() || a.Rules.Time[jobs.TimeDestNewer] != jobs.RuleOverwrite {
		t.Fatalf("answer = %+v", a)
	}
	h.DialogOK()
	if h.model.ConflictDialog.Open {
		t.Fatal("OK must submit and close")
	}
}

// Enter in the permission blocker's password field elevates and hands the typed password to the
// job; the dialog state drops it.
func TestPermissionBlockerDialogElevatesWithPassword(t *testing.T) {
	t.Parallel()
	screen := tcelltest.NewScreen(t, 100, 30)
	state := jobs.NewState()
	answers := make(chan jobs.BlockerAnswer, 1)
	state.SetTransferFunc(func(_ context.Context, _ *jobs.Job, _ func(jobs.Event), waitBlocker func(jobs.BlockerRequest) jobs.BlockerAnswer) error {
		answers <- waitBlocker(jobs.BlockerRequest{
			Kind:       jobs.BlockerKindPermission,
			Permission: &jobs.PermissionBlocker{Op: "copy", Path: "/srv/walrus/otter.txt", Err: "permission denied"},
		})
		return nil
	})
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	state.StartWorker(stop)
	h := New(Deps{Host: jobsHostStub{}, Screen: screen, Model: &ui.Model{}, State: state, Config: config.Default()})
	addBlockerTestJob(state, "perm-a")
	waitJobsWaitingDecision(t, h, state, 1)
	h.HandleAnswerBlockerKey()

	if got := h.model.ConflictDialog.Blocker.Kind; got != jobs.BlockerKindPermission {
		t.Fatalf("kind = %q", got)
	}
	for _, r := range "heron" {
		h.HandleBlockerDialogKey(tcell.NewEventKey(tcell.KeyRune, string(r), tcell.ModNone))
	}
	if got := h.model.ConflictDialog.Password.Value; got != "heron" {
		t.Fatalf("typed password = %q", got)
	}
	h.HandleBlockerDialogKey(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone))
	select {
	case ans := <-answers:
		if ans.Decision != jobs.DecisionElevate || ans.Password != "heron" {
			t.Fatalf("answer = %+v", ans)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no answer submitted")
	}
	if h.model.ConflictDialog.Open || h.model.ConflictDialog.Password.Value != "" {
		t.Fatal("dialog should close and drop the password")
	}
}
