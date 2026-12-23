//go:build linux || darwin || freebsd || openbsd || netbsd

package tui

import (
	"os"
	"sync"
)

// terminalInput owns a cancellable descriptor and joins its reader on exit.
// A retired surface must never leave a Read on the next surface's stdin.
func terminalInput(in *os.File) (<-chan []byte, func()) {
	keys := make(chan []byte, 64)
	owned, restore, err := ownedTerminalInput(in)
	if err != nil {
		close(keys)
		return keys, func() {}
	}
	done := make(chan struct{})
	exited := make(chan struct{})
	go func() {
		defer close(exited)
		defer close(keys)
		buf := make([]byte, 32)
		for {
			n, err := owned.Read(buf)
			if err != nil {
				return
			}
			if n == 0 {
				continue
			}
			select {
			case keys <- append([]byte(nil), buf[:n]...):
			case <-done:
				return
			}
		}
	}()
	var once sync.Once
	return keys, func() { once.Do(func() { close(done); owned.Close(); <-exited; restore() }) }
}
