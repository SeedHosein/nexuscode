//go:build !windows

package tools

// Process-group control for the bash tool (FR-1.7): a cancelled command must
// die together with its children (sleep, make, npm…), and cmd.Wait must not
// hang on pipes inherited by orphaned grandchildren.

import (
	"syscall"
)

func groupAttrs() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}

// killGroup SIGKILLs the command's whole process group.
func killGroup(pid int) error {
	if pid <= 0 {
		return nil
	}
	return syscall.Kill(-pid, syscall.SIGKILL)
}
