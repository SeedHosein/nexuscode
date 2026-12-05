//go:build !(linux || darwin || freebsd || openbsd || netbsd)

package tui

import "errors"

type termState struct{}

func rawOn(int) (*termState, error) { return nil, errors.New("raw mode unsupported on this platform") }
func rawOff(*termState)             {}

func termSize(int) (rows, cols int, err error) { return 24, 80, errors.New("no terminal size") }

func stdinFD() int { return 0 }
