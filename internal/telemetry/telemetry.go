// Package telemetry implements opt-in usage telemetry (FR-19.1): local JSONL
// events, simplified OTLP/HTTP export, DO_NOT_TRACK honored, flushed per exit.
package telemetry

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Recorder persists events when telemetry is enabled.
type Recorder struct {
	path    string
	otlp    string
	mu      sync.Mutex
	file    *os.File
	enabled bool
}

// New builds a recorder honoring DO_NOT_TRACK and NEXUSCODE_ENABLE_TELEMETRY.
func New(dataDir string, enabled bool, otlp string) *Recorder {
	if os.Getenv("DO_NOT_TRACK") == "1" {
		enabled = false
	}
	if os.Getenv("NEXUSCODE_ENABLE_TELEMETRY") == "1" {
		enabled = true
	}
	r := &Recorder{path: filepath.Join(dataDir, "telemetry.jsonl"), otlp: otlp, enabled: enabled}
	if enabled {
		_ = os.MkdirAll(dataDir, 0o755)
		f, err := os.OpenFile(r.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err == nil {
			r.file = f
		} else {
			r.enabled = false
		}
	}
	defaultMu.Lock()
	Def = r
	defaultMu.Unlock()
	return r
}

// package-level handle so every exit path can flush (FR-19.1)
var (
	defaultMu sync.Mutex
	Def       *Recorder
)

// FlushDefault syncs and closes the process-wide recorder, if any.
func FlushDefault() {
	defaultMu.Lock()
	r := Def
	Def = nil
	defaultMu.Unlock()
	r.Flush()
}

// Enabled reports whether events are recorded.
func (r *Recorder) Enabled() bool { return r != nil && r.enabled }

// Event appends one structured event; failures never abort the run.
func Event(r *Recorder, name string, fields map[string]any) {
	if !r.Enabled() {
		return
	}
	row := map[string]any{"event": name, "time": time.Now().UTC().Format(time.RFC3339)}
	for k, v := range fields {
		row[k] = v
	}
	b, err := json.Marshal(row)
	if err != nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.file != nil {
		_, _ = r.file.Write(append(b, '\n'))
	}
	if r.otlp != "" {
		go postOTLP(r.otlp, b)
	}
}

// Flush closes the underlying file (called on every exit path).
func (r *Recorder) Flush() {
	if r == nil || r.file == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	_ = r.file.Sync()
	_ = r.file.Close()
	r.file = nil
}

func postOTLP(endpoint string, payload []byte) {
	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err == nil {
		_ = resp.Body.Close()
	}
}
