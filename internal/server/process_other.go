//go:build !windows

package server

import (
	"os/exec"
	"syscall"
)

// ownTree makes a command take the programs that it starts with it when it is
// cancelled.
func ownTree(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Cancel = func() error {
		return syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
	}
}
