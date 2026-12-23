//go:build !(linux || darwin || freebsd || openbsd || netbsd || windows)

package tui

import "os"

// Raw alternate-screen mode is unsupported on these targets.
func terminalInput(*os.File) (<-chan []byte, func()) {
	keys := make(chan []byte)
	close(keys)
	return keys, func() {}
}
