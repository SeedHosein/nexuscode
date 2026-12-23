// Package session implements durable JSON sessions (FR-6): one shared store
// with an index.json powering stats and fast listings, the full management
// suite (list/show/fork/tag/pin/search/export/import), project partitioning
// and atomic saves.
package session

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/SeedHosein/nexuscode/internal/model"
)

// Message is re-exported so engine and tools share one shape.
type Message = model.Message

// Todo is one planner checklist item persisted on the session.
type Todo struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// Session is one durable transcript.
type Session struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Mode     string    `json:"mode,omitempty"`
	Agent    string    `json:"agent,omitempty"`
	Provider string    `json:"provider,omitempty"`
	Model    string    `json:"model,omitempty"`
	Root     string    `json:"root,omitempty"`
	Tags     []string  `json:"tags,omitempty"`
	Pin      bool      `json:"pin,omitempty"`
	Tokens   int       `json:"tokens"`
	Created  time.Time `json:"created"`
	Updated  time.Time `json:"updated"`
	Messages []Message `json:"messages"`
	Todos    []Todo    `json:"todos,omitempty"`
}

// Store manages ~/.local/share/nexuscode/sessions (override NEXUSCODE_DATA_DIR).
type Store struct {
	Dir string
}

// NewStore creates (if needed) and returns the shared session store.
func NewStore() (*Store, error) {
	dir := filepath.Join(dataRoot(), "sessions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Store{Dir: dir}, nil
}

func dataRoot() string {
	if d := os.Getenv("NEXUSCODE_DATA_DIR"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "nexuscode")
}

// validateID accepts generated IDs and simple historical names, never paths or
// percent escapes. Do not decode input here: encoded paths are not session IDs.
func validateID(id string) error {
	if id == "" || strings.EqualFold(id, "index") {
		return fmt.Errorf("invalid session ID %q", id)
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return fmt.Errorf("invalid session ID %q", id)
		}
	}
	return nil
}

// path is retained for package callers; disk access uses Root-relative names.
func (s *Store) path(id string) string { return filepath.Join(s.Dir, id+".json") }

func (s *Store) readFile(name string) ([]byte, error) {
	root, err := os.OpenRoot(s.Dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.ReadFile(name)
}

// writeFile confines access even if symlinks are swapped during an operation.
// Exclusive temporary files avoid following attacker-controlled .tmp links.
func (s *Store) writeFile(name string, b []byte) error {
	root, err := os.OpenRoot(s.Dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if info, err := root.Lstat(name); err != nil && !os.IsNotExist(err) {
		return err
	} else if err == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing symlink %s", name)
	}
	var f *os.File
	var tmp string
	for {
		tmp = name + ".tmp-" + NewID()
		f, err = root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if !os.IsExist(err) {
			break
		}
	}
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	_, err = f.Write(b)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return root.Rename(tmp, name)
}

var idCounter atomic.Uint64

// NewID mints a sortable session id. The process-wide sequence never wraps at
// 10,000, so bursts of concurrent requests cannot reuse an ID in one second.
func NewID() string {
	return fmt.Sprintf("s%s-%04d", time.Now().UTC().Format("20060102-150405"), idCounter.Add(1))
}

// Create starts a session; name is derived later from the first prompt.
func (s *Store) Create(root, mode, agentName, provider, modelName string) *Session {
	now := time.Now().UTC()
	return &Session{ID: NewID(), Name: "Untitled", Mode: mode, Agent: agentName, Provider: provider, Model: modelName, Root: root, Created: now, Updated: now}
}

// Save persists atomically and refreshes the index.
func (s *Store) Save(sess *Session) error {
	if sess == nil {
		return fmt.Errorf("nil session")
	}
	if err := validateID(sess.ID); err != nil {
		return err
	}
	sess.Updated = time.Now().UTC()
	return s.saveNoTouch(sess)
}

// Load reads one session by id.
func (s *Store) Load(id string) (*Session, error) {
	if err := validateID(id); err != nil {
		return nil, err
	}
	b, err := s.readFile(id + ".json")
	if err != nil {
		return nil, fmt.Errorf("session %s not found", id)
	}
	var sess Session
	if err := json.Unmarshal(b, &sess); err != nil {
		return nil, fmt.Errorf("session %s corrupt: %w", id, err)
	}
	if err := validateID(sess.ID); err != nil {
		return nil, err
	}
	if sess.ID != id {
		return nil, fmt.Errorf("session %s has mismatched ID %q", id, sess.ID)
	}
	return &sess, nil
}

// indexEntry is the summarized row kept in index.json.
type indexEntry struct {
	Name     string    `json:"name"`
	Root     string    `json:"root"`
	Updated  time.Time `json:"updated"`
	Model    string    `json:"model,omitempty"`
	Provider string    `json:"provider,omitempty"`
	Mode     string    `json:"mode,omitempty"`
	Tags     []string  `json:"tags,omitempty"`
	Pin      bool      `json:"pin,omitempty"`
	Tokens   int       `json:"tokens"`
	Messages int       `json:"messages"`
}

func (s *Store) indexPath() string { return filepath.Join(s.Dir, "index.json") }

func (s *Store) indexUpdate(sess *Session) {
	idx := s.readIndex()
	idx[sess.ID] = indexEntry{
		Name: sess.Name, Root: sess.Root, Updated: sess.Updated, Model: sess.Model,
		Provider: sess.Provider, Mode: sess.Mode, Tags: sess.Tags, Pin: sess.Pin,
		Tokens: sess.Tokens, Messages: len(sess.Messages),
	}
	s.writeIndex(idx)
}

func (s *Store) readIndex() map[string]indexEntry {
	idx := map[string]indexEntry{}
	if b, err := s.readFile("index.json"); err == nil {
		_ = json.Unmarshal(b, &idx)
	}
	return idx
}

func (s *Store) writeIndex(idx map[string]indexEntry) {
	b, _ := json.MarshalIndent(idx, "", "  ")
	_ = s.writeFile("index.json", b)
}

// Reindex rebuilds index.json from every *.json (skipping the index itself).
func (s *Store) Reindex() (int, error) {
	list, err := s.List(true, "")
	if err != nil {
		return 0, err
	}
	idx := map[string]indexEntry{}
	n := 0
	for _, sess := range list {
		idx[sess.ID] = indexEntry{Name: sess.Name, Root: sess.Root, Updated: sess.Updated, Model: sess.Model, Provider: sess.Provider, Mode: sess.Mode, Tags: sess.Tags, Pin: sess.Pin, Tokens: sess.Tokens, Messages: len(sess.Messages)}
		n++
	}
	s.writeIndex(idx)
	return n, nil
}

// List returns sessions sorted pinned-first then newest; projectRoot filters
// by PartitionByRoot unless all=true.
func (s *Store) List(all bool, projectRoot string) ([]*Session, error) {
	var out []*Session
	root, err := os.OpenRoot(s.Dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") || e.Name() == "index.json" {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".json")
		if validateID(id) != nil {
			continue
		}
		b, err := root.ReadFile(e.Name())
		if err != nil {
			continue
		}
		var sess Session
		if err := json.Unmarshal(b, &sess); err != nil || validateID(sess.ID) != nil || sess.ID != id {
			continue
		}
		if !all && projectRoot != "" && sess.Root != projectRoot {
			continue
		}
		out = append(out, &sess)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Pin != out[j].Pin {
			return out[i].Pin
		}
		return out[i].Updated.After(out[j].Updated)
	})
	return out, nil
}

// OthersCount counts sessions from other projects (the "+ N other project(s)" row).
func (s *Store) OthersCount(projectRoot string) int {
	idx := s.readIndex()
	seen := map[string]bool{}
	for _, e := range idx {
		if e.Root != "" && e.Root != projectRoot {
			seen[e.Root] = true
		}
	}
	return len(seen)
}

// Continue returns the most recent session for the project root.
func (s *Store) Continue(projectRoot string) (*Session, error) {
	list, err := s.List(false, projectRoot)
	if err != nil || len(list) == 0 {
		return nil, fmt.Errorf("no sessions for %s", projectRoot)
	}
	return list[0], nil
}

// Fork clones a session; keep>0 truncates to the first keep messages.
func (s *Store) Fork(id string, keep int) (*Session, error) {
	src, err := s.Load(id)
	if err != nil {
		return nil, err
	}
	cp := *src
	cp.ID = NewID()
	cp.Name = src.Name + " (fork)"
	cp.Created = time.Now().UTC()
	cp.Updated = cp.Created
	cp.Tags = nil
	cp.Pin = false
	if keep >= 0 && keep < len(src.Messages) {
		cp.Messages = append([]Message(nil), src.Messages[:keep]...)
	} else {
		cp.Messages = append([]Message(nil), src.Messages...)
	}
	return &cp, s.Save(&cp)
}

// Rename renames a session.
func (s *Store) Rename(id, name string) error {
	sess, err := s.Load(id)
	if err != nil {
		return err
	}
	sess.Name = name
	return s.Save(sess)
}

// TagAdd / TagRemove maintain tags; pin flips never touch Updated.
func (s *Store) TagAdd(id, tag string) error {
	sess, err := s.Load(id)
	if err != nil {
		return err
	}
	for _, t := range sess.Tags {
		if t == tag {
			return nil
		}
	}
	sess.Tags = append(sess.Tags, tag)
	return s.saveNoTouch(sess)
}

func (s *Store) TagRemove(id, tag string) error {
	sess, err := s.Load(id)
	if err != nil {
		return err
	}
	var out []string
	for _, t := range sess.Tags {
		if t != tag {
			out = append(out, t)
		}
	}
	sess.Tags = out
	return s.saveNoTouch(sess)
}

func (s *Store) saveNoTouch(sess *Session) error {
	if sess == nil {
		return fmt.Errorf("nil session")
	}
	if err := validateID(sess.ID); err != nil {
		return err
	}
	b, err := json.MarshalIndent(sess, "", "  ")
	if err != nil {
		return err
	}
	if err := s.writeFile(sess.ID+".json", b); err != nil {
		return err
	}
	s.indexUpdate(sess)
	return nil
}

// TogglePin flips pin state without touching Updated (FR-6.3).
func (s *Store) TogglePin(id string) error {
	sess, err := s.Load(id)
	if err != nil {
		return err
	}
	sess.Pin = !sess.Pin
	return s.saveNoTouch(sess)
}

// Rewind trims the session to keep only the first n messages, persisted with
// a safety snapshot of the full transcript next to the session file (FR-6.7).
func (s *Store) Rewind(id string, n int) (int, error) {
	sess, err := s.Load(id)
	if err != nil {
		return 0, err
	}
	if n < 0 || n > len(sess.Messages) {
		return 0, fmt.Errorf("rewind target %d out of range (session has %d messages)", n, len(sess.Messages))
	}
	bak, _ := json.MarshalIndent(sess, "", "  ")
	if err := s.writeFile(id+".json.rewind-backup", bak); err != nil {
		return 0, err
	}
	removed := len(sess.Messages) - n
	sess.Messages = append([]Message(nil), sess.Messages[:n]...)
	sess.Updated = time.Now().UTC()
	return removed, s.Save(sess)
}

// Delete removes a session file and index row.
func (s *Store) Delete(id string) error {
	if err := validateID(id); err != nil {
		return err
	}
	root, err := os.OpenRoot(s.Dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if info, err := root.Lstat(id + ".json"); err != nil {
		return err
	} else if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing session symlink %s", id)
	}
	if err := root.Remove(id + ".json"); err != nil {
		return fmt.Errorf("session %s not found", id)
	}
	idx := s.readIndex()
	delete(idx, id)
	s.writeIndex(idx)
	return nil
}

// Export renders a transcript as Markdown.
func (s *Store) Export(id string, w io.Writer) error {
	sess, err := s.Load(id)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "# %s\n\n- **id**: %s\n- **mode**: %s\n- **agent**: %s\n- **model**: %s/%s\n- **created**: %s\n- **tokens**: %d\n\n",
		sess.Name, sess.ID, sess.Mode, sess.Agent, sess.Provider, sess.Model, sess.Created.Format(time.RFC3339), sess.Tokens)
	for _, m := range sess.Messages {
		label := m.Role
		switch m.Role {
		case "tool":
			label = "tool results"
		case "assistant":
			label = "assistant"
		case "user":
			label = "user"
		}
		fmt.Fprintf(w, "## %s\n\n%s\n\n", label, m.Content)
	}
	return nil
}

// SearchHit is one transcript match.
type SearchHit struct {
	SessionID string
	Name      string
	Updated   time.Time
	Role      string
	Snippet   string
}

// Search does case-insensitive full-text search across transcripts,
// tag-aware via `tag:<name>` prefixes, newest first, capped per session.
func (s *Store) Search(query, projectRoot string) ([]SearchHit, error) {
	terms, tag := []string{}, ""
	for _, f := range strings.Fields(query) {
		if strings.HasPrefix(f, "tag:") {
			tag = strings.TrimPrefix(f, "tag:")
		} else {
			terms = append(terms, strings.ToLower(f))
		}
	}
	var hits []SearchHit
	list, err := s.List(true, "")
	if err != nil {
		return nil, err
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Updated.After(list[j].Updated) })
	for _, sess := range list {
		if tag != "" && !containsTag(sess.Tags, tag) {
			continue
		}
		if projectRoot != "" && sess.Root != "" && sess.Root != projectRoot {
			// tag-scoped or explicit searches still see other projects only on request;
			// default keeps the project focus consistent with List.
			if tag == "" {
				continue
			}
		}
		found := 0
		for _, m := range sess.Messages {
			lc := strings.ToLower(m.Content)
			ok := true
			for _, t := range terms {
				if !strings.Contains(lc, t) {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
			snip := m.Content
			if len(snip) > 200 {
				snip = snip[:200] + "…"
			}
			hits = append(hits, SearchHit{SessionID: sess.ID, Name: sess.Name, Updated: sess.Updated, Role: m.Role, Snippet: snip})
			found++
			if found >= 5 {
				break
			}
		}
	}
	return hits, nil
}

func containsTag(tags []string, tag string) bool {
	for _, t := range tags {
		if t == tag {
			return true
		}
	}
	return false
}

// Import loads legacy project-hidden session JSONs without overwriting existing
// IDs. Source and destination disk access are confined to their respective roots.
func (s *Store) Import(dir string) (int, error) {
	src, err := os.OpenRoot(dir)
	if err != nil {
		return 0, err
	}
	defer src.Close()
	dst, err := os.OpenRoot(s.Dir)
	if err != nil {
		return 0, err
	}
	defer dst.Close()
	entries, err := fs.ReadDir(src.FS(), ".")
	if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := src.ReadFile(e.Name())
		if err != nil {
			continue
		}
		var sess Session
		if json.Unmarshal(b, &sess) != nil || validateID(sess.ID) != nil {
			continue
		}
		f, err := dst.OpenFile(sess.ID+".json", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return n, err
		}
		_, err = f.Write(b)
		closeErr := f.Close()
		if err != nil {
			return n, err
		}
		if closeErr != nil {
			return n, closeErr
		}
		s.indexUpdate(&sess)
		n++
	}
	return n, nil
}

// AutoTitle derives a session name from the first prompt (≤40 runes).
func AutoTitle(prompt string) string {
	line := strings.SplitN(strings.TrimSpace(prompt), "\n", 2)[0]
	var b strings.Builder
	for _, r := range line {
		if r < 32 || r == 127 {
			r = ' '
		}
		b.WriteRune(r)
	}
	fields := strings.Fields(b.String())
	title := strings.Join(fields, " ")
	runes := []rune(title)
	if len(runes) > 40 {
		title = string(runes[:40]) + "…"
	}
	if title == "" {
		title = "Untitled"
	}
	return title
}
