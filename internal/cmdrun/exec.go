package cmdrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const truncationMarker = "\n\n[output truncated]\n"

// MaxStreamBytes is the default cap per stdout/stderr capture.
const MaxStreamBytes = 512 * 1024

// RunResult holds captured output and process outcome.
type RunResult struct {
	Stdout     []byte
	Stderr     []byte
	ExitCode   int
	LaunchErr  error // failure before or instead of exit status (e.g. executable not found)
	StdoutTrim bool
	StderrTrim bool
}

// Run executes argv as a subprocess with working directory dir. argv must be non-empty.
// Each stream is capped at maxStreamBytes; when exceeded, tail bytes are kept and StdoutTrim/StderrTrim are set.
func Run(ctx context.Context, argv []string, dir string, maxStreamBytes int) RunResult {
	return RunTracked(ctx, argv, nil, dir, maxStreamBytes, nil, nil)
}

// ColorEnv returns env vars asking captured (non-TTY) children to emit ANSI color, or nil when
// force is false. Honoured by many CLIs (chalk/node, python rich/pytest, BSD ls, cmake, many
// Rust crates); tools that only check isatty still won't color.
func ColorEnv(force bool) []string {
	if !force {
		return nil
	}
	return []string{"FORCE_COLOR=1", "CLICOLOR_FORCE=1"}
}

// Live lets a caller read a run's output while it is still running: RunTracked writes into
// these writers (Max defaults to the run's cap) and callers poll Bytes/Len. Stderr is the raw
// stream (job-control noise is stripped only from the final RunResult; see StripNoise).
type Live struct {
	Stdout, Stderr CappedWriter
}

// Ran reports whether the command ran to an exit status of its own, whatever that was: false for a
// launch failure and for a process killed by a signal (-1), which is how a cancel ends it.
func (r RunResult) Ran() bool {
	return r.LaunchErr == nil && r.ExitCode >= 0
}

// RunTracked behaves like Run but, once the subprocess starts, calls onStart with its
// *os.Process so a caller can send it signals (e.g. terminate/kill) independently of ctx
// cancellation. onStart may be nil. extraEnv (KEY=VALUE) is appended to the inherited environment.
// live may be nil; when set it receives the output as it is produced.
func RunTracked(ctx context.Context, argv, extraEnv []string, dir string, maxStreamBytes int, onStart func(*os.Process), live *Live) RunResult {
	return runTracked(ctx, argv, extraEnv, dir, maxStreamBytes, onStart, live, nil, nil)
}

// RunWithStdin behaves like Run but feeds stdin to the subprocess (which is otherwise detached
// from any input), e.g. a password an archive tool reads when it has no terminal. tee, when
// non-nil, also receives stdout and stderr interleaved as they are produced; the two streams are
// copied on separate goroutines, so tee must be safe for concurrent writes (*CappedWriter is).
func RunWithStdin(ctx context.Context, argv []string, dir string, maxStreamBytes int, stdin []byte, tee io.Writer) RunResult {
	return runTracked(ctx, argv, nil, dir, maxStreamBytes, nil, nil, stdin, tee)
}

func runTracked(ctx context.Context, argv, extraEnv []string, dir string, maxStreamBytes int, onStart func(*os.Process), live *Live, stdin []byte, tee io.Writer) RunResult {
	if len(argv) == 0 {
		return RunResult{LaunchErr: errors.New("empty argv"), ExitCode: -1}
	}
	if maxStreamBytes <= 0 {
		maxStreamBytes = MaxStreamBytes
	}

	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	// Orphaned child processes (e.g. clipboard tools that fork into the background
	// to keep serving a selection) may inherit our stdout/stderr pipe and never
	// close it on their own — no amount of waiting makes them flush, since they're
	// designed to keep running. WaitDelay bounds how long cmd.Wait() blocks after
	// the primary process exits before forcibly closing the pipes; keep it short
	// so a normal, already-finished command doesn't sit around waiting on a daemon
	// that was never going to close the pipe.
	cmd.WaitDelay = 200 * time.Millisecond
	detachProcessGroup(cmd)

	if live == nil {
		live = &Live{}
	}
	stdoutBuf, stderrBuf := &live.Stdout, &live.Stderr
	stdoutBuf.SetMaxIfZero(maxStreamBytes)
	stderrBuf.SetMaxIfZero(maxStreamBytes)
	cmd.Stdout, cmd.Stderr = stdoutBuf, stderrBuf
	if tee != nil {
		cmd.Stdout = io.MultiWriter(stdoutBuf, tee)
		cmd.Stderr = io.MultiWriter(stderrBuf, tee)
	}

	if err := cmd.Start(); err != nil {
		return RunResult{LaunchErr: err, ExitCode: -1}
	}
	if onStart != nil {
		onStart(cmd.Process)
	}
	err := cmd.Wait()
	out := RunResult{
		Stdout:     stdoutBuf.Bytes(),
		Stderr:     StripNoise(stderrBuf.Bytes()),
		StdoutTrim: stdoutBuf.IsTrimmed(),
		StderrTrim: stderrBuf.IsTrimmed(),
		ExitCode:   -1,
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			out.ExitCode = exitErr.ExitCode()
			return out
		}
		if errors.Is(err, exec.ErrWaitDelay) {
			// The primary process already exited (ProcessState is set before
			// WaitDelay is even considered); only an orphaned grandchild held
			// the output pipes open past WaitDelay. Trust the real exit status
			// instead of surfacing this as a launch failure.
			if cmd.ProcessState != nil {
				out.ExitCode = cmd.ProcessState.ExitCode()
			}
			return out
		}
		out.LaunchErr = err
		return out
	}
	out.ExitCode = 0
	return out
}

// DetachProcessGroup starts cmd in its own session and process group (no controlling terminal)
// and makes a cancelled context SIGKILL the whole group. A caller that wants a gentler cancel
// replaces cmd.Cancel afterwards and signals the group itself with SignalGroup. A no-op on Windows.
func DetachProcessGroup(cmd *exec.Cmd) { detachProcessGroup(cmd) }

// jobControlNoise are substrings of the harmless startup warnings a job-control
// shell (e.g. bash -i) emits when Setsid puts it in a new session with no
// controlling terminal. tcsetpgrp() then fails with pgrp -1. This is an expected
// artifact of the session we deliberately create in RunTracked, never a real
// failure, so we drop those lines from captured stderr — otherwise callers that
// surface any stderr (e.g. the user-menu background notifier) toast them as errors.
var jobControlNoise = []string{
	"cannot set terminal process group",
	"no job control in this shell",
}

// StripNoise drops harmless job-control startup warnings from captured stderr.
func StripNoise(b []byte) []byte {
	needsFilter := false
	for _, m := range jobControlNoise {
		if bytes.Contains(b, []byte(m)) {
			needsFilter = true
			break
		}
	}
	if !needsFilter {
		return b
	}
	lines := bytes.Split(b, []byte("\n"))
	kept := lines[:0]
	for _, ln := range lines {
		if isJobControlNoise(ln) {
			continue
		}
		kept = append(kept, ln)
	}
	return bytes.Join(kept, []byte("\n"))
}

func isJobControlNoise(line []byte) bool {
	for _, m := range jobControlNoise {
		if bytes.Contains(line, []byte(m)) {
			return true
		}
	}
	return false
}

// CappedWriter is an io.Writer that keeps only the last Max bytes written, setting Trimmed once
// the cap is exceeded. Shared by Run's pipe-captured stdout/stderr and any other subprocess
// capture (e.g. preview.runRuleCommandCapture's PTY read loop) that needs the same tail-keeping
// cap.
type CappedWriter struct {
	mu      sync.Mutex // Write runs on the exec copy goroutine while callers poll Bytes
	Data    []byte
	Max     int
	Trimmed bool
	written int // total bytes ever written; keeps growing after Data is capped
}

// SetMaxIfZero sets the cap when none was configured.
func (w *CappedWriter) SetMaxIfZero(n int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.Max <= 0 {
		w.Max = n
	}
}

// IsTrimmed reports whether the cap was exceeded.
func (w *CappedWriter) IsTrimmed() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.Trimmed
}

// Written returns the total bytes ever written, a change detector for pollers that still
// moves once Data is capped at Max.
func (w *CappedWriter) Written() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.written
}

// Snapshot returns a consistent copy of the retained tail (without the truncation marker Bytes
// appends), whether the cap was exceeded, and the total bytes ever written.
func (w *CappedWriter) Snapshot() (data []byte, trimmed bool, written int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]byte(nil), w.Data...), w.Trimmed, w.written
}

func (w *CappedWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.written += len(p)
	w.Data = append(w.Data, p...)
	if len(w.Data) > w.Max {
		w.Trimmed = true
		w.Data = w.Data[len(w.Data)-w.Max:]
	}
	return len(p), nil
}

func (w *CappedWriter) Bytes() []byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	b := w.Data
	if !w.Trimmed {
		return append([]byte(nil), b...)
	}
	suffix := truncationMarker
	if len(b)+len(suffix) > w.Max {
		keep := w.Max - len(suffix)
		if keep < 0 {
			keep = 0
		}
		out := append([]byte(nil), b[len(b)-keep:]...)
		return append(out, suffix...)
	}
	return append(append([]byte(nil), b...), suffix...)
}

// FormatArgvDisplay returns a compact human string for list titles (not shell-safe).
func FormatArgvDisplay(argv []string) string {
	return strings.Join(argv, " ")
}

// RunInteractive runs argv with stdin/stdout/stderr attached to the terminal.
func RunInteractive(ctx context.Context, argv []string, dir string) error {
	return RunInteractiveEnv(ctx, argv, nil, dir)
}

// RunInteractiveEnv is RunInteractive with extraEnv (KEY=VALUE) appended to the inherited environment.
func RunInteractiveEnv(ctx context.Context, argv, extraEnv []string, dir string) error {
	if len(argv) == 0 {
		return errors.New("empty argv")
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	if dir != "" {
		cmd.Dir = dir
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("run command: %w", err)
	}
	return nil
}

// StartDetached starts argv in the background and releases the process handle.
func StartDetached(argv []string, dir string) error {
	if len(argv) == 0 {
		return errors.New("empty argv")
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	if dir != "" {
		cmd.Dir = dir
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start command: %w", err)
	}
	if err := cmd.Process.Release(); err != nil {
		return fmt.Errorf("release process: %w", err)
	}
	return nil
}
