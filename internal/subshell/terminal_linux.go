//go:build linux

package subshell

import (
	"errors"
	"os"
	"sync"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

var (
	launchTTYMu   sync.Mutex
	launchTTYFile *os.File
	launchTTY     *term.State
)

// SaveLaunchTerminal records termios before tcell Init (call from main). The tty handle stays
// open until [RestoreLaunchTerminal] — a closed fd could be reused and restored by mistake.
func SaveLaunchTerminal() {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return
	}
	fd := int(f.Fd())
	if !term.IsTerminal(fd) {
		_ = f.Close()
		return
	}
	state, err := term.GetState(fd)
	if err != nil {
		_ = f.Close()
		return
	}
	launchTTYMu.Lock()
	launchTTYFile = f
	launchTTY = state
	launchTTYMu.Unlock()
}

// RestoreLaunchTerminal restores the terminal to the state from [SaveLaunchTerminal].
func RestoreLaunchTerminal() {
	launchTTYMu.Lock()
	f := launchTTYFile
	state := launchTTY
	launchTTYFile = nil
	launchTTY = nil
	launchTTYMu.Unlock()
	if f == nil || state == nil {
		return
	}
	fd := int(f.Fd())
	discardPendingStdin(fd)
	_ = term.Restore(fd, state)
	_ = f.Close()
}

// openControllingTTY returns a read/write handle to the interactive terminal.
// After [tcell.Screen.Suspend], os.Stdin may not receive keypresses; /dev/tty always does.
func openControllingTTY() (*os.File, error) {
	return os.OpenFile("/dev/tty", os.O_RDWR, 0)
}

// syncPTYSize sets the PTY window to match termSizeFrom (usually stdout). cellsChanged
// reports whether rows/cols actually changed — that Setsize already delivers a real WINCH
// with a new size, so callers can skip forceFullRedraw. Pixel-only changes don't count:
// size-comparing apps ignore them.
func syncPTYSize(ptyMaster, termSizeFrom *os.File) (cellsChanged bool, err error) {
	ws, err := pty.GetsizeFull(termSizeFrom)
	if err != nil {
		return false, err
	}
	cur, curErr := pty.GetsizeFull(ptyMaster)
	if curErr == nil && *cur == *ws {
		return false, nil
	}
	cellsChanged = curErr != nil || cur.Rows != ws.Rows || cur.Cols != ws.Cols
	return cellsChanged, pty.Setsize(ptyMaster, ws)
}

// forceFullRedraw jiggles the PTY winsize (rows-1, then the real size back) so a full-screen
// app that kept running while the TUI owned the terminal repaints from scratch. Fallback only:
// the emulator path (WriteScreenTo) is preferred. ponytail: fixed 30ms settle.
func forceFullRedraw(ptyMaster *os.File) {
	ws, err := pty.GetsizeFull(ptyMaster)
	if err != nil || ws.Rows < 2 {
		return
	}
	smaller := *ws
	smaller.Rows--
	if pty.Setsize(ptyMaster, &smaller) != nil {
		return
	}
	time.Sleep(30 * time.Millisecond)
	_ = pty.Setsize(ptyMaster, ws)
}

// discardPendingStdin drops bytes already read into the kernel buffer (e.g. after Ctrl+O).
func discardPendingStdin(fd int) {
	_ = unix.SetNonblock(fd, true)
	defer func() { _ = unix.SetNonblock(fd, false) }()
	buf := make([]byte, 256)
	for {
		n, err := unix.Read(fd, buf)
		if n <= 0 || errors.Is(err, unix.EAGAIN) {
			return
		}
	}
}

// enterHostRawOn prepares the host terminal for shell-visible proxy I/O.
// restore leaves cooked mode for [tcell.Screen.Resume]. tcell's Suspend has already switched off
// modifyOtherKeys (so Ctrl+O is 0x0f) and Resume switches it back on.
func enterHostRawOn(fd int) (restore func(), err error) {
	if !term.IsTerminal(fd) {
		return func() {}, nil
	}
	drainHostTTYResponses(fd)
	discardPendingStdin(fd)
	state, err := term.MakeRaw(fd)
	if err != nil {
		return nil, err
	}
	return func() {
		discardPendingStdin(fd)
		_ = term.Restore(fd, state)
		drainHostTTYResponses(fd)
	}, nil
}

func drainHostTTYResponses(fd int) {
	_ = unix.SetNonblock(fd, true)
	defer func() { _ = unix.SetNonblock(fd, false) }()
	buf := make([]byte, 256)
	deadline := time.Now().Add(50 * time.Millisecond)
	for time.Now().Before(deadline) {
		n, err := unix.Read(fd, buf)
		if n <= 0 || errors.Is(err, unix.EAGAIN) {
			return
		}
	}
}
