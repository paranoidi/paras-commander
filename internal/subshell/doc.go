// Package subshell implements a persistent PTY-backed shell for MC-style Ctrl+O toggle.
//
// [Subshell] provides: creack/pty child, tcell Suspend/Resume handoff, and a
// stdin↔PTY feed loop that returns on Ctrl+O (0x0f, plus the CSI forms a keyboard mode switched on by a
// program inside the shell produces). Later phases
// add cwd sync and app integration.
//
// Uses tcell Suspend/Resume (not Fini/Init) to hand off the TTY, same as the external editor.
// Do not install package-wide signal handlers or restore termios from before Suspend — that breaks foot.
// While shell-visible: read/write /dev/tty (not os.Stdin after tcell Suspend; Suspend also switches modifyOtherKeys off, so
// Ctrl+O → 0x0f), restore host raw mode before tcell Resume (which switches it back on). Call [SaveLaunchTerminal] before Init
// and [ShutdownTerminal] on exit so kill does not leave the parent shell in raw mode.
// Press Ctrl+O to enter the shell and again to return.
// q quits the spike harness only from the commander banner, not from inside the shell.
package subshell
