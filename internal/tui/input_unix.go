//go:build linux || darwin || freebsd || openbsd || netbsd

package tui

import (
	"os"
	"syscall"
)

func ownedTerminalInput(in *os.File) (*os.File, func(), error) {
	fd, err := syscall.Dup(int(in.Fd()))
	if err != nil {
		return nil, nil, err
	}
	syscall.CloseOnExec(fd)
	flags, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), syscall.F_GETFL, 0)
	if errno != 0 {
		syscall.Close(fd)
		return nil, nil, errno
	}
	if err = syscall.SetNonblock(fd, true); err != nil {
		syscall.Close(fd)
		return nil, nil, err
	}
	// NewFile enrolls nonblocking terminals in the Go poller, so Close wakes Read.
	owned := os.NewFile(uintptr(fd), "tui-input")
	restore := func() { syscall.SetNonblock(int(in.Fd()), flags&syscall.O_NONBLOCK != 0) }
	return owned, restore, nil
}
