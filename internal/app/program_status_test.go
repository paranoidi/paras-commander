package app

import (
	"encoding/base64"
	"fmt"
	"os"
	"strings"
	"testing"

	jobsctrl "github.com/paranoidi/paras-commander/internal/apphandler/jobs"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/ui"
)

func TestProgramStatusSequence(t *testing.T) {
	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	id := fmt.Sprintf(":id=pc-%d", os.Getpid())
	tests := []struct {
		name string
		st   jobsctrl.ProgramStatus
		tmux bool
		want string
	}{
		{"idle", jobsctrl.ProgramStatus{State: "idle", Progress: -1}, false, "\x1b]7501;state=idle:app=pc\x1b\\"},
		{
			"blocked", jobsctrl.ProgramStatus{State: "blocked", Kind: "auth", Progress: 0, Msg: "lantern\x1b\n\u009b\xff"}, false,
			"\x1b]7501;state=blocked:kind=auth:progress=0:app=pc:msg=" + b64("lantern\ufffd\ufffd\ufffd\ufffd") + "\x1b\\",
		},
		{
			"long message", jobsctrl.ProgramStatus{State: "done", Progress: -1, Msg: strings.Repeat("é", 300)}, false,
			"\x1b]7501;state=done:app=pc:msg=" + b64(strings.Repeat("é", 200)) + "\x1b\\",
		},
		{
			"tmux", jobsctrl.ProgramStatus{State: "working", Progress: 42}, true,
			"\x1bPtmux;\x1b\x1b]7501;state=working:progress=42:app=pc" + id + "\x1b\x1b\\\x1b\\",
		},
		{"clear", jobsctrl.ProgramStatus{State: "clear"}, false, "\x1b]7501;state=clear\x1b\\"},
		{"tmux clear", jobsctrl.ProgramStatus{State: "clear"}, true, "\x1bPtmux;\x1b\x1b]7501;state=clear" + id + "\x1b\x1b\\\x1b\\"},
	}
	for _, tc := range tests {
		if got := programStatusSequence(tc.st, tc.tmux); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestReconcileProgramStatusEmission(t *testing.T) {
	t.Setenv("TMUX", "")
	app := testAppMinimal(t)
	tty := &fakeTty{}
	app.screen = &screenWithTty{Screen: tcelltest.NewScreen(t, 80, 24), tty: tty}
	const idle = "\x1b]7501;state=idle:app=pc\x1b\\"
	const clear = "\x1b]7501;state=clear\x1b\\"

	for _, step := range []struct {
		name string
		run  func()
		want string
	}{
		{"first", app.reconcileProgramStatus, idle},
		{"unchanged", app.reconcileProgramStatus, ""},
		{"clear", app.clearProgramStatus, clear},
		{"re-send", app.reconcileProgramStatus, idle},
		{"command running", func() { app.commandsCtrl.BeginBatch(); app.reconcileProgramStatus() }, "\x1b]7501;state=working:app=pc\x1b\\"},
	} {
		tty.Reset()
		step.run()
		if got := tty.String(); got != step.want {
			t.Errorf("%s: got %q, want %q", step.name, got, step.want)
		}
	}
}

func TestInputDrainingCompletionDoesNotAcknowledgeIt(t *testing.T) {
	t.Parallel()
	app := testAppMinimal(t)
	app.model.ViewMode = ui.ViewBrowser
	job := &jobs.Job{ID: "walnut", Type: jobs.TypeCopy, Status: jobs.StatusRunning, Sources: pathloc.PathsForTest("/orchard")}
	app.jobState.Queue().Enqueue(job)
	app.jobState.QueueTestEvent(jobs.Event{Type: jobs.EventCompleted, JobID: "walnut", Status: jobs.StatusCompleted})

	app.drainJobsForInput(true)
	if got := app.jobsCtrl.ProgramStatus().State; got != jobsctrl.ProgramStateDone {
		t.Fatalf("after draining input: state = %q, want done", got)
	}
	app.drainJobsForInput(true)
	if got := app.jobsCtrl.ProgramStatus().State; got != jobsctrl.ProgramStateIdle {
		t.Fatalf("after next input: state = %q, want idle", got)
	}
}
