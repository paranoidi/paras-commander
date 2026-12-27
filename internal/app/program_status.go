package app

import (
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	jobsctrl "github.com/paranoidi/paras-commander/internal/apphandler/jobs"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/ui"
)

// Program status reports (OSC 7501) tell the terminal what the job queue is doing.

// programStatusMsgRunes keeps msg well under the protocol's 2048 decoded bytes.
const programStatusMsgRunes = 200

// programStateClear removes the record; it is not a state the queue can be in.
const programStateClear = "clear"

// programStatusSequence encodes st; programStateClear carries no other keys. With passthrough
// the record is wrapped for tmux and gets a per-process id, as panes share one outer terminal. Without
// it there is no id: tmux ignores records that have one.
func programStatusSequence(st jobsctrl.ProgramStatus, passthrough bool) string {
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
	if passthrough {
		fmt.Fprintf(&b, ":id=pc-%d", os.Getpid())
	}
	if st.Msg != "" {
		b.WriteString(":msg=" + base64.StdEncoding.EncodeToString([]byte(programStatusMsg(st.Msg))))
	}
	b.WriteString("\x1b\\")
	if passthrough {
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

// tmuxVersionPattern matches release and development versions ("3.8a", "next-3.9"). OpenBSD's own
// tmux reports the OpenBSD version ("openbsd-7.9"), which says nothing here.
var tmuxVersionPattern = regexp.MustCompile(`^(?:next-)?(\d+)\.(\d+)[a-z]?$`)

// tmuxHasProgramStatus reports whether the tmux around pc handles OSC 7501 itself (3.9 or newer), by
// the version tmux puts in the environment of its panes.
func tmuxHasProgramStatus(getenv func(string) string) bool {
	m := tmuxVersionPattern.FindStringSubmatch(getenv("TERM_PROGRAM_VERSION"))
	if m == nil || getenv("TERM_PROGRAM") != "tmux" {
		return false
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	return major > 3 || major == 3 && minor >= 9
}

// programStatusPassthrough reports whether records must be wrapped to get past tmux.
func (a *App) programStatusPassthrough() bool {
	if !inTmux() {
		return false
	}
	switch a.config.UI.ProgramStatusTmux {
	case config.ProgramStatusTmuxNative:
		return false
	case config.ProgramStatusTmuxPassthrough:
		return true
	default:
		return !tmuxHasProgramStatus(os.Getenv)
	}
}

// reconcileProgramStatus writes the current record when it differs from the last one written. When a
// config reload switched passthrough, the old record is cleared the way it was sent.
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
	if wrap := a.programStatusPassthrough(); wrap != a.programStatusWrap {
		if a.lastProgramStatus != (jobsctrl.ProgramStatus{}) {
			a.clearProgramStatus()
		}
		a.programStatusWrap = wrap
	}
	if st == a.lastProgramStatus {
		return
	}
	a.lastProgramStatus = st
	_, _ = io.WriteString(tty, programStatusSequence(st, a.programStatusWrap))
}

// clearProgramStatus removes the record, on exit or before another program takes the terminal.
func (a *App) clearProgramStatus() {
	a.lastProgramStatus = jobsctrl.ProgramStatus{}
	if a.screen == nil {
		return
	}
	if tty, ok := a.screen.Tty(); ok {
		_, _ = io.WriteString(tty, programStatusSequence(jobsctrl.ProgramStatus{State: programStateClear}, a.programStatusWrap))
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
