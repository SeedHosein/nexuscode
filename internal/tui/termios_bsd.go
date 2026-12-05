//go:build darwin || freebsd || openbsd || netbsd

package tui

import "syscall"

const (
	ioctlReadTermios  = syscall.TIOCGETA
	ioctlWriteTermios = syscall.TIOCSETA
)
