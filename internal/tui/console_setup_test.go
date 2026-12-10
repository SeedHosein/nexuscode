package tui

import "testing"

// consoleSetup must exist on every platform and hand back a callable restore
// function (a no-op on unix, real console mode + codepage handling on
// windows). Compiling and calling it here guards the cross-platform contract
// that Run() relies on.
func TestConsoleSetup(t *testing.T) {
	restore := consoleSetup()
	if restore == nil {
		t.Fatal("consoleSetup returned nil restore func")
	}
	restore()
}
