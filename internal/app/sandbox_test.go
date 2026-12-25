package app

import "testing"

func TestUnknownSandboxUnavailable(t *testing.T) {
	if sandboxAvailable("unknown-profile") {
		t.Fatal("doctor must match shell execution for unsupported profiles")
	}
}
