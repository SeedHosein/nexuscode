package tui

// Two-stage Ctrl+C (FR-14.5): the first press arms a short exit window and
// shows a hint; a second press inside the window confirms the exit. While the
// agent is working, Ctrl+C never enters the exit flow — it only cancels the
// current turn, leaving the session untouched.
//
// In the raw-mode editor ISIG is off, so Ctrl+C arrives as byte 0x03 handled
// by the editor; while the agent runs (terminal back in cooked mode) it
// arrives as SIGINT and is delivered to UI.sigInt.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"time"
)

const exitWindow = 4 * time.Second

// exitGuard tracks the armed exit window.
type exitGuard struct {
	mu    sync.Mutex
	armed bool
	timer *time.Timer
}

func (g *exitGuard) arm() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.disarmLocked()
	g.armed = true
	g.timer = time.AfterFunc(exitWindow, func() {
		g.mu.Lock()
		g.armed = false
		g.timer = nil
		g.mu.Unlock()
	})
}

func (g *exitGuard) armedNow() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.armed
}

func (g *exitGuard) disarm() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.disarmLocked()
}

func (g *exitGuard) disarmLocked() {
	if g.timer != nil {
		g.timer.Stop()
		g.timer = nil
	}
	g.armed = false
}

// sigInt is the single Ctrl+C entry point while the terminal is in cooked
// mode (agent running / piped stdin / between turns).
func (u *UI) sigInt() {
	u.sigMu.Lock()
	busy, cancel := u.busy, u.cancelRun
	u.sigMu.Unlock()
	if busy && cancel != nil {
		cancel() // stop the agent turn only — no exit flow
		return
	}
	if u.exit.armedNow() {
		fmt.Println("\nbye")
		os.Exit(0) // nothing else can unblock a blocked stdin read
	}
	u.exit.arm()
	fmt.Printf("\n· Ctrl+C — press again within %s to exit nexuscode (agent work is never interrupted this way)\n", exitWindow)
}

// watchSIGINT installs the SIGINT handler for the classic loop.
func (u *UI) watchSIGINT() (stop func()) {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-sig:
				u.sigInt()
			case <-done:
				return
			}
		}
	}()
	return func() { close(done); signal.Stop(sig) }
}

// turnContext returns a cancellable context for one agent turn and marks the
// UI busy so Ctrl+C interrupts instead of exiting.
func (u *UI) turnContext() (context.Context, func()) {
	ctx, cancel := context.WithCancel(newCtx())
	u.sigMu.Lock()
	u.busy = true
	u.cancelRun = cancel
	u.sigMu.Unlock()
	return ctx, func() {
		u.sigMu.Lock()
		u.busy = false
		u.cancelRun = nil
		u.sigMu.Unlock()
		cancel()
	}
}

// interrupted reports whether the turn ended because of Ctrl+C.
func interrupted(err error) bool {
	return err != nil && errors.Is(err, context.Canceled)
}
