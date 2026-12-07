//go:build windows

package tools

// Windows stubs: there is no portable process-group API; the default
// exec.CommandContext kill of the direct child is used.

import "syscall"

func groupAttrs() *syscall.SysProcAttr { return nil }

func killGroup(pid int) error { return nil }
