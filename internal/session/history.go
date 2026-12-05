package session

// Per-session prompt/command journal (FR-6.5): append-only JSONL under
// .nexuscode.hiden/history/<session>.jsonl, ≤8,000 runes per entry, powering
// ↑/↓ recall and /history listings.

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// HistoryEntry is one journaled line.
type HistoryEntry struct {
	Time string `json:"time"`
	Kind string `json:"kind"` // command | message
	Text string `json:"text"`
}

// HistoryPath is the journal file for a session.
func HistoryPath(root, sessionID string) string {
	return filepath.Join(root, ".nexuscode.hiden", "history", sanitizeID(sessionID)+".jsonl")
}

func sanitizeID(id string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, id)
}

// HistoryAppend journals one prompt or slash command (≤8,000 runes).
func HistoryAppend(root, sessionID, kind, text string) error {
	runes := []rune(text)
	if len(runes) > 8000 {
		text = string(runes[:8000])
	}
	path := HistoryPath(root, sessionID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(HistoryEntry{Time: time.Now().UTC().Format(time.RFC3339), Kind: kind, Text: text})
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(b, '\n'))
	return err
}

// HistoryList returns the last n entries (oldest→newest); kind "" = all.
func HistoryList(root, sessionID string, n int, kind string) []HistoryEntry {
	f, err := os.Open(HistoryPath(root, sessionID))
	if err != nil {
		return nil
	}
	defer f.Close()
	var all []HistoryEntry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		var e HistoryEntry
		if json.Unmarshal(sc.Bytes(), &e) == nil && (kind == "" || e.Kind == kind) {
			all = append(all, e)
		}
	}
	if n <= 0 || n >= len(all) {
		return all
	}
	return all[len(all)-n:]
}
