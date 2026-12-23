package tui

import (
	"os"
	"testing"
	"time"
)

func TestTerminalInputStopJoinsReaderBeforeNextSurface(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	keys, stop := terminalInput(r)
	if _, err = w.Write([]byte("first")); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-keys:
		if string(got) != "first" {
			t.Fatalf("got %q", got)
		}
	case <-time.After(time.Second):
		t.Fatal("reader did not deliver input")
	}
	done := make(chan struct{})
	go func() { stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("reader survives surface exit and can steal company keys")
	}
	select {
	case _, ok := <-keys:
		if ok {
			t.Fatal("reader channel must close before next surface starts")
		}
	case <-time.After(time.Second):
		t.Fatal("reader survives surface exit and can steal company keys")
	}
	stop() // cleanup is idempotent
	next, stopNext := terminalInput(r)
	defer stopNext()
	for _, key := range []string{"down", "enter", "tab", "v", "q"} {
		if _, err := w.Write([]byte(key)); err != nil {
			t.Fatal(err)
		}
		select {
		case got := <-next:
			if string(got) != key {
				t.Fatalf("next surface received %q, want %q", got, key)
			}
		case <-time.After(time.Second):
			t.Fatalf("retired reader stole %q", key)
		}
	}

}

func TestTerminalInputStopUnblocksFullQueue(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	_, stop := terminalInput(r)
	go func() {
		for i := 0; i < 200; i++ {
			if _, err := w.Write(make([]byte, 32)); err != nil {
				return
			}
		}
	}()
	time.Sleep(20 * time.Millisecond)
	done := make(chan struct{})
	go func() { stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("full input queue prevents cleanup")
	}
}
