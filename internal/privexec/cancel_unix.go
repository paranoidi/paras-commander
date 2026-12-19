//go:build unix

package privexec

import (
	"os/exec"
	"syscall"
)

// terminateOnCancel makes a canceled ctx stop the root command, not only sudo. SIGKILL (the
// exec default) cannot be relayed, so the command would keep running as root; SIGTERM is relayed
// by sudo, but only when the sender is outside the command's process group, so sudo gets its own.
// A sudo still running cancelGrace later is killed.
func terminateOnCancel(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = cancelGrace
}
