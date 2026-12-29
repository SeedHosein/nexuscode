package app

// Workspace onboarding (FR-18.1/18.2): two-directory layout (.nexuscode
// portable vs .nexuscode.hiden machine-local), first-run creation, legacy
// migration, AGENTS.md scaffolding and .gitignore handling.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/config"
	"github.com/SeedHosein/nexuscode/internal/session"
)

func askYN(prompt string) bool {
	fmt.Printf("%s [y/N] ", prompt)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return false
	}
	line = strings.ToLower(strings.TrimSpace(line))
	return line == "y" || line == "yes"
}

func storeFor(root string) (*session.Store, error) {
	return session.NewStore()
}

// EnsureWorkspace prepares the layout on first run; asksOnce controls the
// interactive .gitignore prompt (non-interactive surfaces print a tip).
func EnsureWorkspace(root string, interactive bool) error {
	proj := filepath.Join(root, ".nexuscode")
	hidden := filepath.Join(root, ".nexuscode.hiden")
	created := false
	for _, d := range []string{
		proj, filepath.Join(proj, "agents"), filepath.Join(proj, "skills"), filepath.Join(proj, "plugins"), filepath.Join(proj, "modes"),
		hidden, filepath.Join(hidden, "snapshots"), filepath.Join(hidden, "history"), filepath.Join(hidden, "scratch"),
	} {
		if _, err := os.Stat(d); os.IsNotExist(err) {
			if err := os.MkdirAll(d, 0o755); err != nil {
				return err
			}
			created = true
		}
	}
	if !created {
		return nil
	}
	marker := filepath.Join(hidden, "initialized.json")
	if _, err := os.Stat(marker); os.IsNotExist(err) {
		b, _ := json.MarshalIndent(map[string]any{"initialized": true, "by": "nexuscode " + Version}, "", "  ")
		_ = os.WriteFile(marker, b, 0o644)
	}
	migrateLegacy(root)
	// .nexuscode.hiden/ must not be committed (FR-18.1)
	gitignorePath := filepath.Join(root, ".gitignore")
	gb, _ := os.ReadFile(gitignorePath)
	gs := string(gb)
	if !strings.Contains(gs, ".nexuscode.hiden/") {
		if interactive && askYN("Add .nexuscode.hiden/ to .gitignore?") {
			f, err := os.OpenFile(gitignorePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
			if err == nil {
				if len(gs) > 0 && !strings.HasSuffix(gs, "\n") {
					f.WriteString("\n")
				}
				f.WriteString(".nexuscode.hiden/\n")
				f.Close()
				fmt.Println("added .nexuscode.hiden/ to .gitignore")
			}
		} else {
			fmt.Fprintln(os.Stderr, "tip: add `.nexuscode.hiden/` to .gitignore (machine-local state must not be committed)")
		}
	}
	if _, err := os.Stat(filepath.Join(proj, "config.json")); os.IsNotExist(err) {
		if err := os.WriteFile(filepath.Join(proj, "config.json"), []byte("{\n}\n"), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// migrateLegacy imports legacy v1.x project-hidden session stores (FR-6.3).
func migrateLegacy(root string) {
	for _, legacy := range []string{
		filepath.Join(root, ".nexuscode", "sessions"),
		filepath.Join(root, ".nexuscode.hiden", "sessions"),
	} {
		if st, err := os.Stat(legacy); err == nil && st.IsDir() {
			store, err := storeFor(root)
			if err != nil {
				continue
			}
			if n, err := store.Import(legacy); err == nil && n > 0 {
				fmt.Fprintf(os.Stderr, "migrated %d legacy session(s) from %s\n", n, legacy)
			}
		}
	}
}

// ScaffoldAGENTS writes a starter AGENTS.md when absent (FR-18.2).
func ScaffoldAGENTS(root string) error {
	path := filepath.Join(root, "AGENTS.md")
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	body := `# AGENTS.md

Project guidance injected into every nexuscode run (kept ≤6,000 chars).

## Conventions
- Language & framework notes, lint/format commands, test commands.
- Files that must not be modified without explicit approval.

## Workflow
1. Read before writing; keep diffs minimal.
2. Verify changes (build/test) before reporting completion.
`
	return os.WriteFile(path, []byte(body), 0o644)
}

// SetConfigKey applies a dotted key in memory and optionally persists it to
// the project config (FR-13.5 /set & config set).
func (a *App) SetConfigKey(key, value string, persist bool) error {
	if err := a.Cfg.SetKey(key, value); err != nil {
		return err
	}
	if !persist {
		return nil
	}
	return PersistConfigKey(a.Root, key, value)
}

// PersistProjectSection writes <section>.<key> into .nexuscode/config.json
// (nil value deletes the key).
func PersistProjectSection(root, section, key string, value any) error {
	path := filepath.Join(root, ".nexuscode", "config.json")
	doc := map[string]any{}
	if b, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(b, &doc) != nil {
			return fmt.Errorf("%s is malformed; fix it before writing config keys", path)
		}
	}
	sec, _ := doc[section].(map[string]any)
	if sec == nil {
		sec = map[string]any{}
	}
	if value == nil {
		delete(sec, key)
	} else {
		sec[key] = value
	}
	doc[section] = sec
	b, _ := json.MarshalIndent(doc, "", "  ")
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

// PersistConfigKey writes a dotted key into <root>/.nexuscode/config.json.
func PersistConfigKey(root, key, value string) error {
	path := filepath.Join(root, ".nexuscode", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	doc := map[string]any{}
	if b, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(b, &doc) != nil {
			return fmt.Errorf("%s is malformed; fix it before writing config keys", path)
		}
	}
	parts := strings.Split(key, ".")
	cur := doc
	for _, p := range parts[:len(parts)-1] {
		next, ok := cur[p].(map[string]any)
		if !ok {
			next = map[string]any{}
			cur[p] = next
		}
		cur = next
	}
	// Persist typed values so reloading the JSON yields the same kind that
	// SetKey accepted (numbers as numbers, booleans as booleans, lists as arrays).
	var stored any = value
	switch config.KeyKind(key) {
	case "int":
		if n, err := strconv.Atoi(value); err == nil {
			stored = n
		}
	case "bool":
		if b, err := strconv.ParseBool(value); err == nil {
			stored = b
		}
	case "list":
		var list []string
		for _, item := range strings.Split(value, ",") {
			if item = strings.TrimSpace(item); item != "" {
				list = append(list, item)
			}
		}
		if list == nil {
			list = []string{}
		}
		stored = list
	}
	cur[parts[len(parts)-1]] = stored
	b, _ := json.MarshalIndent(doc, "", "  ")
	return os.WriteFile(path, append(b, '\n'), 0o644)
}
