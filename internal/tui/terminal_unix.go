//go:build linux || darwin || freebsd || openbsd || netbsd

package tui

// Raw-mode terminal control for fullscreen v2 (FR-14.3) using only the
// standard library syscall package (no cgo, no third-party modules — C-1).

import (
	"os"
	"os/signal"
	"syscall"
	"unsafe"
)

type termState struct {
	fd  int
	old syscall.Termios
}

func ioctl(fd int, req uint, arg unsafe.Pointer) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), uintptr(req), uintptr(arg))
	if errno != 0 {
		return errno
	}
	return nil
}

// rawOn switches the fd to cbreak/raw mode and returns the saved state.
func rawOn(fd int) (*termState, error) {
	var old syscall.Termios
	if err := ioctl(fd, ioctlReadTermios, unsafe.Pointer(&old)); err != nil {
		return nil, err
	}
	saved := &termState{fd: fd, old: old}
	raw := old
	raw.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP |
		syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	raw.Oflag &^= syscall.OPOST
	raw.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	raw.Cflag &^= syscall.CSIZE | syscall.PARENB
	raw.Cflag |= syscall.CS8
	raw.Cc[syscall.VMIN] = 1
	raw.Cc[syscall.VTIME] = 0
	if err := ioctl(fd, ioctlWriteTermios, unsafe.Pointer(&raw)); err != nil {
		return nil, err
	}
	return saved, nil
}

func rawOff(s *termState) {
	if s == nil {
		return
	}
	_ = ioctl(s.fd, ioctlWriteTermios, unsafe.Pointer(&s.old))
}

// termSize reads rows/cols via TIOCGWINSZ.
func termSize(fd int) (rows, cols int, err error) {
	var ws struct {
		Row, Col, X, Y uint16
	}
	if err := ioctl(fd, syscall.TIOCGWINSZ, unsafe.Pointer(&ws)); err != nil {
		return 0, 0, err
	}
	return int(ws.Row), int(ws.Col), nil
}

func stdinFD() int {
	return int(os.Stdin.Fd())
}

// termCols returns the terminal width for popup layouts.
func termCols() (cols int, ok bool) {
	c, _, err := termSize(stdinFD())
	return c, err == nil && c > 0
}

// notifyWinch delivers SIGWINCH (terminal resize) on a channel.
func notifyWinch() (<-chan os.Signal, func()) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGWINCH)
	return ch, func() { signal.Stop(ch) }
}

// consoleSetup is a no-op on unix: termios covers raw mode and the terminal
// already speaks UTF-8.
func consoleSetup() func() { return func() {} }
