package app

import (
	"encoding/base64"
	"fmt"
	"os"
	"strings"
	"testing"

	jobsctrl "github.com/paranoidi/paras-commander/internal/apphandler/jobs"
	"github.com/paranoidi/paras-commander/internal/config"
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
		wrap bool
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
			"passthrough", jobsctrl.ProgramStatus{State: "working", Progress: 42}, true,
			"\x1bPtmux;\x1b\x1b]7501;state=working:progress=42:app=pc" + id + "\x1b\x1b\\\x1b\\",
		},
		{"clear", jobsctrl.ProgramStatus{State: "clear"}, false, "\x1b]7501;state=clear\x1b\\"},
		{"passthrough clear", jobsctrl.ProgramStatus{State: "clear"}, true, "\x1bPtmux;\x1b\x1b]7501;state=clear" + id + "\x1b\x1b\\\x1b\\"},
	}
	for _, tc := range tests {
		if got := programStatusSequence(tc.st, tc.wrap); got != tc.want {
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

func TestTmuxHasProgramStatus(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		program, version string
		want             bool
	}{
		{"tmux", "3.8a", false},
		{"tmux", "next-3.8", false},
		{"tmux", "3.9", true},
		{"tmux", "3.9a", true},
		{"tmux", "next-3.9", true},
		{"tmux", "3.10", true},
		{"tmux", "4.0", true},
		{"tmux", "openbsd-7.9", false},
		{"tmux", "master", false},
		{"tmux", "", false},
		{"lantern", "4.0", false},
	} {
		env := map[string]string{"TERM_PROGRAM": tc.program, "TERM_PROGRAM_VERSION": tc.version}
		if got := tmuxHasProgramStatus(func(k string) string { return env[k] }); got != tc.want {
			t.Errorf("%s %q: got %v, want %v", tc.program, tc.version, got, tc.want)
		}
	}
}

func TestProgramStatusTmuxModes(t *testing.T) {
	idle := jobsctrl.ProgramStatus{State: "idle", Progress: -1}
	cleared := jobsctrl.ProgramStatus{State: programStateClear}
	app := testAppMinimal(t)
	tty := &fakeTty{}
	app.screen = &screenWithTty{Screen: tcelltest.NewScreen(t, 80, 24), tty: tty}
	t.Setenv("TERM_PROGRAM", "tmux")

	for _, tc := range []struct {
		tmux, version, mode string
		want                bool
	}{
		{"", "3.8a", config.ProgramStatusTmuxPassthrough, false}, // outside tmux the option does nothing
		{fakeTmuxEnv, "3.8a", config.ProgramStatusTmuxAuto, true},
		{fakeTmuxEnv, "3.9", config.ProgramStatusTmuxAuto, false},
		{fakeTmuxEnv, "3.8a", config.ProgramStatusTmuxNative, false},
		{fakeTmuxEnv, "3.9", config.ProgramStatusTmuxPassthrough, true},
	} {
		t.Setenv("TMUX", tc.tmux)
		t.Setenv("TERM_PROGRAM_VERSION", tc.version)
		app.config.UI.ProgramStatusTmux = tc.mode
		if got := app.programStatusPassthrough(); got != tc.want {
			t.Errorf("%+v: passthrough = %v", tc, got)
		}
	}

	// Still in passthrough mode on 3.9: a reload to native clears the wrapped record first.
	app.reconcileProgramStatus()
	if got, want := tty.String(), programStatusSequence(idle, true); got != want {
		t.Fatalf("passthrough: got %q, want %q", got, want)
	}
	tty.Reset()
	app.config.UI.ProgramStatusTmux = config.ProgramStatusTmuxNative
	app.reconcileProgramStatus()
	if got, want := tty.String(), programStatusSequence(cleared, true)+programStatusSequence(idle, false); got != want {
		t.Fatalf("switch to native: got %q, want %q", got, want)
	}
	tty.Reset()
	app.clearProgramStatus()
	if got, want := tty.String(), programStatusSequence(cleared, false); got != want {
		t.Fatalf("clear: got %q, want %q", got, want)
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
