//go:build windows

package tui

// Windows console support for fullscreen v2 (FR-14.3) using only the standard
// library syscall package (no cgo, no third-party modules — C-1).
//
// Modern conhost (Windows 10 1709+) understands ANSI/VT sequences and UTF-8,
// but both are opt-in per process:
//   - ENABLE_VIRTUAL_TERMINAL_PROCESSING on the output handle (ANSI escapes)
//   - console codepage 65001 (UTF-8) so box drawing and non-ASCII text render
//   - ENABLE_VIRTUAL_TERMINAL_INPUT on the input handle so arrow keys arrive
//     as the same ESC[A byte stream unix raw mode produces
//
// consoleSetup enables all three and returns a restore function; rawOn/rawOff
// bracket the fullscreen session by switching stdin to raw mode.

import (
	"errors"
	"os"
	"syscall"
	"unsafe"
)

type termState struct {
	hIn uintptr
	old uint32
}

// Console handle and mode constants (winbase.h / wincon.h).
const (
	stdInputHandle  = ^uintptr(9)  // (DWORD)-10
	stdOutputHandle = ^uintptr(10) // (DWORD)-11

	coEnableVirtualTerminal = 0x0004 // output: interpret ANSI escape sequences

	ciEnableProcessedInput  = 0x0001 // Ctrl+C as console event (must go off in raw)
	ciEnableLineInput       = 0x0002 // line editing (must go off in raw)
	ciEnableEchoInput       = 0x0004 // echo typed keys (must go off in raw)
	ciEnableWindowInput     = 0x0008 // keep resize events
	ciEnableMouseInput      = 0x0010
	ciEnableQuickEditMode   = 0x0040
	ciEnableExtendedFlags   = 0x0080
	ciEnableVirtualTerminal = 0x0200 // arrows as CSI sequences (Windows 10 1709+)

	consoleCPUTF8 = 65001
)

var (
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	procGetStdHandle     = kernel32.NewProc("GetStdHandle")
	procGetConsoleMode   = kernel32.NewProc("GetConsoleMode")
	procSetConsoleMode   = kernel32.NewProc("SetConsoleMode")
	procGetScreenBufInfo = kernel32.NewProc("GetConsoleScreenBufferInfo")
	procGetConsoleCP     = kernel32.NewProc("GetConsoleCP")
	procSetConsoleCP     = kernel32.NewProc("SetConsoleCP")
	procGetConsoleOutCP  = kernel32.NewProc("GetConsoleOutputCP")
	procSetConsoleOutCP  = kernel32.NewProc("SetConsoleOutputCP")
)

// consoleHandleFor maps a unix-style fd number (0/1/2) to the matching
// Windows standard handle. Anything else falls back to stdin.
func consoleHandleFor(fd int) uintptr {
	switch fd {
	case 0:
		return os.Stdin.Fd()
	case 1:
		return os.Stdout.Fd()
	case 2:
		return os.Stderr.Fd()
	default:
		return os.Stdin.Fd()
	}
}

type coord struct{ X, Y int16 }

type smallRect struct{ Left, Top, Right, Bottom int16 }

type consoleScreenBufferInfo struct {
	DwSize              coord
	DwCursorPosition    coord
	WAttributes         uint16
	SrWindow            smallRect
	DwMaximumWindowSize coord
}

// consoleSetup switches the console to UTF-8 (codepage 65001) and enables
// ANSI/VT processing on the output handle so the TUI renders correctly in
// the legacy console host (conhost) as well as Windows Terminal. Every step
// tolerates failure (piped output, pre-VT conhost) so non-interactive use is
// never broken by it; the returned function restores the previous state.
func consoleSetup() func() {
	var restore []func()
	deferFunc := func(f func()) { restore = append(restore, f) }

	prevOutCP, _, _ := procGetConsoleOutCP.Call()
	prevInCP, _, _ := procGetConsoleCP.Call()
	if prevOutCP != 0 && prevOutCP != consoleCPUTF8 {
		procSetConsoleOutCP.Call(consoleCPUTF8)
		deferFunc(func() { procSetConsoleOutCP.Call(prevOutCP) })
	}
	if prevInCP != 0 && prevInCP != consoleCPUTF8 {
		procSetConsoleCP.Call(consoleCPUTF8)
		deferFunc(func() { procSetConsoleCP.Call(prevInCP) })
	}

	hOut, _, _ := procGetStdHandle.Call(stdOutputHandle)
	if hOut != 0 && hOut != ^uintptr(0) { // valid handle (not NULL / INVALID_HANDLE_VALUE)
		var outMode uint32
		if r1, _, _ := procGetConsoleMode.Call(hOut, uintptr(unsafe.Pointer(&outMode))); r1 != 0 {
			if outMode&coEnableVirtualTerminal == 0 {
				if r2, _, _ := procSetConsoleMode.Call(hOut, uintptr(outMode|coEnableVirtualTerminal)); r2 != 0 {
					deferFunc(func() { procSetConsoleMode.Call(hOut, uintptr(outMode)) })
				}
			}
		}
	}

	return func() {
		for i := len(restore) - 1; i >= 0; i-- {
			restore[i]()
		}
	}
}

// rawOn puts the console input handle into raw mode: characters are delivered
// immediately without echo or line editing, Ctrl+C arrives as the byte 0x03
// (which the fullscreen two-stage exit expects), and — when the console
// supports it — arrow keys arrive as CSI sequences, byte-for-byte the stream
// unix raw mode produces, which is what the fullscreen key parser expects.
func rawOn(fd int) (*termState, error) {
	h := consoleHandleFor(fd)
	if h == 0 {
		return nil, errors.New("no console input handle")
	}
	var old uint32
	if r1, _, _ := procGetConsoleMode.Call(h, uintptr(unsafe.Pointer(&old))); r1 == 0 {
		return nil, errors.New("stdin is not a console handle")
	}
	newMode := (old &^ (ciEnableProcessedInput | ciEnableLineInput | ciEnableEchoInput |
		ciEnableMouseInput | ciEnableQuickEditMode)) |
		(ciEnableExtendedFlags | ciEnableWindowInput | ciEnableVirtualTerminal)
	if r1, _, _ := procSetConsoleMode.Call(h, uintptr(newMode)); r1 == 0 {
		// Older conhost without ENABLE_VIRTUAL_TERMINAL_INPUT (pre-1709):
		// still go raw, but arrow keys will not arrive as CSI sequences.
		newMode = (old &^ (ciEnableProcessedInput | ciEnableLineInput | ciEnableEchoInput)) |
			(ciEnableExtendedFlags | ciEnableWindowInput)
		if r2, _, _ := procSetConsoleMode.Call(h, uintptr(newMode)); r2 == 0 {
			return nil, errors.New("SetConsoleMode failed")
		}
	}
	return &termState{hIn: h, old: old}, nil
}

// rawOff restores the input mode saved by rawOn.
func rawOff(s *termState) {
	if s == nil {
		return
	}
	procSetConsoleMode.Call(s.hIn, uintptr(s.old))
}

// termSize reports the visible console window dimensions in cells. Screen
// buffer info needs an output handle, so stdout is tried first, then stderr
// and stdin (any attached console works — stdin is a console while stdout is
// redirected is a legitimate setup).
func termSize(fd int) (rows, cols int, err error) {
	for _, try := range []int{1, 2, fd} {
		var info consoleScreenBufferInfo
		h := consoleHandleFor(try)
		if h == 0 {
			continue
		}
		if r1, _, _ := procGetScreenBufInfo.Call(h, uintptr(unsafe.Pointer(&info))); r1 != 0 {
			rows = int(info.SrWindow.Bottom - info.SrWindow.Top + 1)
			cols = int(info.SrWindow.Right - info.SrWindow.Left + 1)
			if rows > 0 && cols > 0 {
				return rows, cols, nil
			}
		}
	}
	return 0, 0, errors.New("no console screen buffer for size query")
}

// termCols reports the console width for classic-mode rendering.
func termCols() (cols int, ok bool) {
	_, c, err := termSize(1)
	return c, err == nil
}

// notifyWinch mirrors the unix SIGWINCH hook; Windows has no equivalent
// signal, so resizes are picked up on the next keystroke-driven redraw.
func notifyWinch() (<-chan os.Signal, func()) { return nil, func() {} }

// stdinFD returns the stdin fd number the other helpers understand.
func stdinFD() int { return 0 }
