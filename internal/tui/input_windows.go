//go:build windows

package tui

import (
	"os"
	"runtime"
	"sync"
	"syscall"
	"time"
)

// Console reads are synchronous on Windows. Pin the reader to its own OS
// thread so CancelSynchronousIo can interrupt it without touching other input.
func terminalInput(in *os.File) (<-chan []byte, func()) {
	keys := make(chan []byte, 64)
	done, exited := make(chan struct{}), make(chan struct{})
	ready := make(chan syscall.Handle, 1)
	kernel := syscall.NewLazyDLL("kernel32.dll")
	openThread := kernel.NewProc("OpenThread")
	threadID := kernel.NewProc("GetCurrentThreadId")
	cancelIO := kernel.NewProc("CancelSynchronousIo")
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(exited)
		defer close(keys)
		id, _, _ := threadID.Call()
		handle, _, _ := openThread.Call(1, 0, id) // THREAD_TERMINATE (required by CancelSynchronousIo)
		ready <- syscall.Handle(handle)
		if handle == 0 {
			return
		}
		defer syscall.CloseHandle(syscall.Handle(handle))
		buf := make([]byte, 32)
		for {
			select {
			case <-done:
				return
			default:
			}
			n, err := in.Read(buf)
			if err != nil {
				return
			}
			select {
			case keys <- append([]byte(nil), buf[:n]...):
			case <-done:
				return
			}
		}
	}()
	thread := <-ready
	var once sync.Once
	return keys, func() {
		once.Do(func() {
			close(done)
			// Repeat across the tiny check-to-Read race; never close shared stdin.
			for {
				select {
				case <-exited:
					return
				default:
					cancelIO.Call(uintptr(thread))
					time.Sleep(time.Millisecond)
				}
			}
		})
	}
}
