//go:build !unix

package privexec

import "os/exec"

// terminateOnCancel keeps the exec default (kill) where there is no sudo to relay signals.
func terminateOnCancel(cmd *exec.Cmd) { cmd.WaitDelay = cancelGrace }
