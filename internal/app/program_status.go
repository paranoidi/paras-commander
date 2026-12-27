package app

import (
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"

	jobsctrl "github.com/paranoidi/paras-commander/internal/apphandler/jobs"
	"github.com/paranoidi/paras-commander/internal/ui"
)

// Program status reports (OSC 7501) tell the terminal what the job queue is doing.

// programStatusMsgRunes keeps msg well under the protocol's 2048 decoded bytes.
const programStatusMsgRunes = 200

// programStateClear removes the record; it is not a state the queue can be in.
const programStateClear = "clear"

// programStatusSequence encodes st; programStateClear carries no other keys. Under tmux the record
// gets a per-process id, as panes share one outer terminal, and is passed through.
func programStatusSequence(st jobsctrl.ProgramStatus, tmux bool) string {
	var b strings.Builder
	b.WriteString("\x1b]7501;state=" + st.State)
	if st.State != programStateClear {
		if st.Kind != "" {
			b.WriteString(":kind=" + st.Kind)
		}
		if st.Progress >= 0 {
			fmt.Fprintf(&b, ":progress=%d", st.Progress)
		}
		b.WriteString(":app=pc")
	}
	if tmux {
		fmt.Fprintf(&b, ":id=pc-%d", os.Getpid())
	}
	if st.Msg != "" {
		b.WriteString(":msg=" + base64.StdEncoding.EncodeToString([]byte(programStatusMsg(st.Msg))))
	}
	b.WriteString("\x1b\\")
	if tmux {
		return tmuxPassthroughWrap(b.String())
	}
	return b.String()
}

// programStatusMsg makes msg, which holds untrusted file names, safe for a terminal to show.
func programStatusMsg(msg string) string {
	runes := []rune(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return unicode.ReplacementChar
		}
		return r
	}, strings.ToValidUTF8(msg, string(unicode.ReplacementChar))))
	return string(runes[:min(len(runes), programStatusMsgRunes)])
}

// reconcileProgramStatus writes the current record when it differs from the last one written.
func (a *App) reconcileProgramStatus() {
	if a.screen == nil || a.jobsCtrl == nil {
		return
	}
	tty, ok := a.screen.Tty()
	if !ok {
		return
	}
	st := a.jobsCtrl.ProgramStatus()
	if st.State != jobsctrl.ProgramStateBlocked && st.State != jobsctrl.ProgramStateWorking &&
		a.commandsCtrl != nil && a.commandsCtrl.HasRunning() {
		st = jobsctrl.ProgramStatus{State: jobsctrl.ProgramStateWorking, Progress: -1}
	}
	if st == a.lastProgramStatus {
		return
	}
	a.lastProgramStatus = st
	_, _ = io.WriteString(tty, programStatusSequence(st, inTmux()))
}

// clearProgramStatus removes the record, on exit or before another program takes the terminal.
func (a *App) clearProgramStatus() {
	a.lastProgramStatus = jobsctrl.ProgramStatus{}
	if a.screen == nil {
		return
	}
	if tty, ok := a.screen.Tty(); ok {
		_, _ = io.WriteString(tty, programStatusSequence(jobsctrl.ProgramStatus{State: programStateClear}, inTmux()))
	}
}

// drainJobsForInput runs before a key or mouse event is handled and reports whether job events
// must be polled after it (the jobs view). acknowledge drops the finished-job report first, so a
// completion drained by this same input is still reported.
func (a *App) drainJobsForInput(acknowledge bool) (pollAfter bool) {
	if acknowledge {
		a.jobsCtrl.AcknowledgeOutcome()
	}
	if a.model.ViewMode == ui.ViewJobs {
		return true
	}
	a.jobsCtrl.DrainDiscardProgressEvents()
	return false
}
