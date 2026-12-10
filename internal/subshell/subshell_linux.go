//go:build linux

package subshell

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
	"github.com/gdamore/tcell/v3"
	"golang.org/x/term"
)

// Subshell is a persistent PTY-backed shell: one long-lived shell child and Suspend/Resume visible sessions.
type Subshell struct {
	cmd   *exec.Cmd
	pty   *os.File
	ptyFD int // cached int(pty.Fd()) — File.Fd() flips the fd back to blocking mode on every
	// call (see PanelFeed.run's re-arm comment), so Busy()/PTYFd() must not call it fresh
	// while a PanelFeed reader may be concurrently relying on the fd staying nonblocking.
	dead    chan struct{}
	mu      sync.Mutex
	alive   bool
	cwdPipe string // last $PWD reported by the shell's prompt hook (empty until first prompt)
	// cwdGen bumps on every line the prompt hook reports (even an unchanged $PWD, e.g. a
	// failed cd); Chdir waits on cwdCond (see waitForPromptCycle) instead of polling.
	cwdGen  int
	cwdCond *sync.Cond
	// chdirSeq numbers Chdir injections; chdirAck is the last number the shell echoed back on
	// the cwd pipe and cwdGenAtAck the cwdGen when it did. The prompt report after the ack is
	// the injected cd's own prompt cycle.
	chdirSeq      int
	chdirAck      int
	cwdGenAtAck   int
	hasPrecmdHook bool // true once Start launched the shell with a prompt hook (see hookLaunch)
	feed          *PanelFeed
	wait          sync.WaitGroup
	// exitCode is cmd.ProcessState.ExitCode(), captured once cmd.Wait() returns. -1 until
	// then (matches os/exec's own "not exited, or killed by a signal" sentinel).
	exitCode int
}

// StartOptions configures [Start].
type StartOptions struct {
	// Shell is the executable path; empty uses $SHELL, then /bin/sh.
	Shell string
	// Dir is the child working directory (empty leaves unset).
	Dir string
	// Command, when set, runs shell -c Command instead of an interactive shell -i.
	// Tests use this with a small stub script.
	Command string
}

// Start forks a shell on a PTY master returned internally via [Subshell.PTYFd].
func Start(opts StartOptions) (*Subshell, error) {
	shell := opts.Shell
	if shell == "" {
		shell = os.Getenv("SHELL")
	}
	if shell == "" {
		shell = "/bin/sh"
	}

	// ignoreboth keeps the injected leading-space cd lines out of bash history (MC does the
	// same). ponytail: zsh needs setopt HIST_IGNORE_SPACE from the user; fish skips natively.
	env := append(os.Environ(), "HISTCONTROL=ignoreboth")

	var cmd *exec.Cmd
	var hookDir string // temp dir holding the hook's rc files (bash, zsh); removed once read
	hooked := false
	if opts.Command != "" {
		cmd = exec.Command(shell, "-c", opts.Command)
	} else {
		cmd = exec.Command(shell, "-i")
		if hookNeedsDir(shell) {
			dir, err := os.MkdirTemp("", "pc-subshell-")
			if err != nil {
				return nil, fmt.Errorf("subshell: hook dir: %w", err)
			}
			hookDir = dir
		}
		if l, ok := hookLaunch(shell, hookDir, env); ok {
			for name, content := range l.files {
				if err := os.WriteFile(filepath.Join(hookDir, name), []byte(content), 0o600); err != nil {
					_ = os.RemoveAll(hookDir)
					return nil, fmt.Errorf("subshell: write hook: %w", err)
				}
			}
			cmd = exec.Command(shell, l.args...)
			env = append(env, l.env...)
			hooked = true
		}
	}
	removeHookDir := func() {
		if hookDir != "" {
			_ = os.RemoveAll(hookDir)
		}
	}
	if opts.Dir != "" {
		cmd.Dir = opts.Dir
	}
	cmd.Env = env

	// The shell's prompt hook reports $PWD on child fd 3 (MC's subshell_pipe mechanism).
	pipeR, pipeW, err := os.Pipe()
	if err != nil {
		removeHookDir()
		return nil, fmt.Errorf("subshell: cwd pipe: %w", err)
	}
	cmd.ExtraFiles = []*os.File{pipeW}

	ptmx, err := pty.Start(cmd)
	_ = pipeW.Close() // child holds its dup; parent must not keep the write end open
	if err != nil {
		_ = pipeR.Close()
		removeHookDir()
		return nil, fmt.Errorf("subshell: start pty: %w", err)
	}
	if term.IsTerminal(int(os.Stdout.Fd())) {
		_, _ = syncPTYSize(ptmx, os.Stdout)
	}

	s := newSubshell(cmd, ptmx)
	s.hasPrecmdHook = hooked
	s.cwdCond = sync.NewCond(&s.mu)
	s.wait.Go(func() {
		// Ends on EOF when the child (sole write-end holder) exits. The hook files are
		// removed at the first prompt report (the shell has read its rc by then) or here.
		defer func() { _ = pipeR.Close() }()
		defer removeHookDir()
		scanner := bufio.NewScanner(pipeR)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			removeHookDir() // idempotent
			s.mu.Lock()
			if ack, ok := strings.CutPrefix(line, chdirAckPrefix); ok {
				if n, err := strconv.Atoi(ack); err == nil {
					s.chdirAck = n
					s.cwdGenAtAck = s.cwdGen
				}
			} else {
				s.cwdPipe = line
				s.cwdGen++
			}
			s.cwdCond.Broadcast()
			s.mu.Unlock()
		}
	})

	return s, nil
}

// StartArgv forks argv[0] with argv[1:] on a PTY master, no shell wrapper — for one-shot
// interactive commands (e.g. run-for-each PTY mode) rather than a persistent login shell.
// Skips the shell-only machinery [Start] needs (cwd pipe, precmd prompt hook): argv is a
// fully built command line, not "$SHELL -i".
func StartArgv(argv []string, dir string) (*Subshell, error) {
	if len(argv) == 0 {
		return nil, fmt.Errorf("subshell: empty argv")
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	if dir != "" {
		cmd.Dir = dir
	}

	ptmx, err := pty.Start(cmd)
	if err != nil {
		return nil, fmt.Errorf("subshell: start pty: %w", err)
	}

	return newSubshell(cmd, ptmx), nil
}

// newSubshell constructs a Subshell around an already-started cmd/ptmx and starts the
// exit-watcher goroutine shared by Start and StartArgv.
func newSubshell(cmd *exec.Cmd, ptmx *os.File) *Subshell {
	s := &Subshell{
		cmd:      cmd,
		pty:      ptmx,
		ptyFD:    int(ptmx.Fd()),
		dead:     make(chan struct{}),
		alive:    true,
		exitCode: -1,
	}
	s.wait.Go(func() {
		defer close(s.dead)
		_ = cmd.Wait()
		s.mu.Lock()
		s.alive = false
		if cmd.ProcessState != nil {
			s.exitCode = cmd.ProcessState.ExitCode()
		}
		s.mu.Unlock()
	})
	return s
}

// Done returns a channel that closes once the shell child has exited.
func (s *Subshell) Done() <-chan struct{} {
	return s.dead
}

// ExitCode returns the child's exit code. Meaningful after [Subshell.Done] closes; -1 before
// then, or if the process never reported a normal exit status (e.g. killed by a signal).
func (s *Subshell) ExitCode() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exitCode
}

// Alive reports whether the shell child is still running.
func (s *Subshell) Alive() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.alive
}

// PTYFd returns the master PTY fd for tests and later phases.
func (s *Subshell) PTYFd() int {
	return s.ptyFD
}

// WritePTY writes bytes to the shell (visible or not).
func (s *Subshell) WritePTY(b []byte) (int, error) {
	if !s.Alive() {
		return 0, ErrNotAlive
	}
	return s.pty.Write(b)
}

// RunVisible releases the TUI via Suspend, runs the PTY feed until Ctrl+O, then Resumes tcell.
func (s *Subshell) RunVisible(screen tcell.Screen) (toggledBack bool, err error) {
	if !s.Alive() {
		return false, ErrNotAlive
	}

	// Sole-reader invariant: park the panel feed's PTY reader for the whole visible
	// session; tee the feed loop's output into its emulator so panel state stays
	// current. The reader restarts on every exit path (defer runs last); the app
	// restores panel dims afterwards via PanelFeed.Resize. Output goes to the
	// controlling TTY (same as input), not os.Stdout — a redirected stdout must
	// not steal the visible session.
	var feed *PanelFeed
	if f := s.panelFeed(); f != nil {
		f.Pause()
		defer f.startReader()
		feed = f
	}

	hostTTY, err := openControllingTTY()
	if err != nil {
		return false, fmt.Errorf("subshell: open /dev/tty: %w", err)
	}
	defer func() {
		if hostTTY != nil {
			_ = hostTTY.Close()
		}
	}()

	if err := screen.Suspend(); err != nil {
		return false, fmt.Errorf("subshell: suspend terminal: %w", err)
	}

	resumed := false
	hostRestored := false
	defer func() {
		if !hostRestored {
			if restore := takeVisibleRestore(); restore != nil {
				restore()
			}
		}
		if !resumed {
			_ = screen.Resume()
		}
		screen.Sync()
	}()

	hostFD := int(hostTTY.Fd())
	restoreHost, rawErr := enterHostRawOn(hostFD)
	if rawErr != nil {
		return false, rawErr
	}
	registerVisibleRestore(restoreHost)

	resized, _ := syncPTYSize(s.pty, hostTTY)
	if feed != nil {
		feed.syncVTToPTY()
		// The emulator is the source of truth for the shell's screen (the real
		// terminal still shows whatever the previous visible session left).
		// Replay it in every case except busy+resized, where the size-change
		// WINCH already makes the full-screen app repaint itself.
		if !s.Busy() || !resized {
			_ = feed.WriteScreenTo(hostTTY)
		}
	} else if s.Busy() && !resized {
		forceFullRedraw(s.pty)
	}
	stopResize := watchWinchResize(s.pty, hostTTY)
	defer stopResize()

	out := visibleSessionOutput(hostTTY, feed)
	toggledBack, err = runVisibleFeed(s.pty, hostTTY, out, s.dead)
	if err != nil {
		return toggledBack, err
	}

	// Restore cooked mode once, then Resume. Do not defer restoreHost — a second restore
	// after Resume leaves the terminal cooked while tcell is engaged (hang).
	restoreHost()
	hostRestored = true
	clearVisibleRestore()

	discardPendingStdin(hostFD)
	// Close before Resume: a second open /dev/tty blocks tcell engage on the same terminal.
	_ = hostTTY.Close()
	hostTTY = nil

	debugLog("resuming tcell after shell-visible")
	if resumeErr := screen.Resume(); resumeErr != nil {
		return toggledBack, fmt.Errorf("subshell: resume terminal: %w", resumeErr)
	}
	resumed = true
	screen.Sync()
	debugLog("tcell resumed")
	return toggledBack, nil
}

// visibleSessionOutput writes PTY bytes to the controlling TTY and, when a panel
// feed is active, tees them into the emulator. os.Stdout is never used: a
// redirected process stdout would otherwise steal the visible session.
func visibleSessionOutput(hostTTY *os.File, feed *PanelFeed) io.Writer {
	if feed != nil {
		return io.MultiWriter(hostTTY, feed.teeWriter())
	}
	return hostTTY
}

// RunVisibleFeed is like [Subshell.RunVisible] but uses explicit streams (tests).
func (s *Subshell) RunVisibleFeed(in io.Reader, out io.Writer) (bool, error) {
	if !s.Alive() {
		return false, ErrNotAlive
	}
	return runVisibleFeed(s.pty, in, out, s.dead)
}

// Close terminates the shell child and releases the PTY. Closing only the master is not
// enough: an interactive shell may never see SIGHUP while a reader still holds the fd, and
// cmd.Wait would block forever. SIGHUP first (lets the shell save history), SIGKILL after a
// short grace. ponytail: fixed 500ms grace; make it configurable if a shell needs longer.
func (s *Subshell) Close() error {
	// Park the panel reader first — a reader racing the PTY close is a use-after-close.
	if feed := s.panelFeed(); feed != nil {
		feed.Close()
	}
	if s.Alive() {
		_ = s.cmd.Process.Signal(syscall.SIGHUP)
		select {
		case <-s.dead:
		case <-time.After(500 * time.Millisecond):
			_ = s.cmd.Process.Kill()
		}
	}
	s.wait.Wait()
	return s.pty.Close()
}
