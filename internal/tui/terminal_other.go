//go:build !(linux || darwin || freebsd || openbsd || netbsd || windows)

package tui

import (
	"errors"
	"os"
)

type termState struct{}

func rawOn(int) (*termState, error) { return nil, errors.New("raw mode unsupported on this platform") }
func rawOff(*termState)             {}

func termSize(int) (rows, cols int, err error) { return 24, 80, errors.New("no terminal size") }

func termCols() (cols int, ok bool) { return 0, false }

func notifyWinch() (<-chan os.Signal, func()) { return nil, func() {} }

func stdinFD() int { return 0 }

// consoleSetup is a no-op where the console needs no preparation.
func consoleSetup() func() { return func() {} }
