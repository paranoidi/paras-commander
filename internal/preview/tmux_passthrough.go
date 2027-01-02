package preview

import (
	"os/exec"
	"strings"
	"sync"
)

const tmuxPassthroughOption = "allow-passthrough"

// runTmux runs a tmux command and returns its trimmed output. Overridable in tests.
var runTmux = func(args ...string) (string, error) {
	out, err := exec.Command("tmux", args...).Output()
	return strings.TrimSpace(string(out)), err
}

// tmuxPassthroughRaise raises tmux's allow-passthrough from "on" to "all" for pc's own pane.
//
// With "on", tmux silently drops passthrough sequences while a client redraw is pending (after a
// resize, for example). A Kitty image is sent as hundreds of them, so one dropped chunk corrupts
// it and leaves placeholder cells with no image. "all" is never dropped for a redraw. It also
// passes sequences from a pane that is not visible, which is harmless for placeholder images:
// they only register data and draw nothing by themselves.
type tmuxPassthroughRaise struct {
	mu     sync.Mutex
	armed  bool // set at app startup only, so tests never touch the developer's own pane
	pane   string
	raised bool
	local  string // the pane's own value before the raise, "" when it inherited one
}

var tmuxPassthrough tmuxPassthroughRaise

// ensure raises the option once per process. It runs tmux, so call it off the UI goroutine.
// A value other than "on" is the user's choice (or already enough) and stays.
func (r *tmuxPassthroughRaise) ensure(environ func(string) string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	pane := environ("TMUX_PANE")
	if !r.armed || environ("TMUX") == "" || pane == "" {
		return
	}
	r.armed = false
	effective, err := runTmux("show-options", "-Apv", "-t", pane, tmuxPassthroughOption)
	if err != nil || effective != "on" {
		return
	}
	local, err := runTmux("show-options", "-pv", "-t", pane, tmuxPassthroughOption)
	if err != nil {
		return
	}
	// A tmux without "all" rejects the value and keeps the old one.
	if _, err := runTmux("set-option", "-p", "-t", pane, tmuxPassthroughOption, "all"); err != nil {
		return
	}
	r.pane, r.local, r.raised = pane, local, true
}

func (r *tmuxPassthroughRaise) arm() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.armed = true
}

func (r *tmuxPassthroughRaise) restore() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.armed = false // a preview still running at exit must not raise it again
	if !r.raised {
		return
	}
	r.raised = false
	if r.local == "" {
		_, _ = runTmux("set-option", "-pu", "-t", r.pane, tmuxPassthroughOption)
		return
	}
	_, _ = runTmux("set-option", "-p", "-t", r.pane, tmuxPassthroughOption, r.local)
}

// RestoreTmuxPassthrough puts the pane's allow-passthrough back to its value before pc raised it.
// Call once at exit.
func RestoreTmuxPassthrough() { tmuxPassthrough.restore() }
