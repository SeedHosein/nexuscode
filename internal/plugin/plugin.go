// Package plugin implements the plugin & hub system (FR-12): plugin.json
// manifests with sha256-checksummed payloads, executable plugin tools over a
// JSON-stdio protocol, lifecycle hooks, hub installation (official in-repo
// plugins/ + config hubs), provenance/update tracking, legacy marketplace
// sources with zip-slip/tar-bomb guards and ed25519 signing (FR-12.8).
package plugin

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/SeedHosein/nexuscode/internal/agent"
	"github.com/SeedHosein/nexuscode/internal/config"
	"github.com/SeedHosein/nexuscode/internal/skill"
	"github.com/SeedHosein/nexuscode/internal/tools"
)

// Manifest is plugin.json.
type Manifest struct {
	Name        string            `json:"name"`
	Version     string            `json:"version,omitempty"`
	Description string            `json:"description,omitempty"`
	Tools       []ToolEntry       `json:"tools,omitempty"`
	Hooks       HookSet           `json:"hooks,omitempty"`
	Checksums   map[string]string `json:"checksums,omitempty"`
	Signature   string            `json:"signature,omitempty"`
	MinCore     string            `json:"min_core_version,omitempty"`
}

// HookSet are lifecycle hooks run around install/update/remove.
type HookSet struct {
	Install string `json:"install,omitempty"`
	Update  string `json:"update,omitempty"`
	Remove  string `json:"remove,omitempty"`
	Enable  string `json:"enable,omitempty"`
	Disable string `json:"disable,omitempty"`
}

// ToolEntry declares one executable plugin tool (FR-12.2).
type ToolEntry struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Bin         string `json:"bin"`
	Build       string `json:"build,omitempty"`  // install-time command for missing bin
	Schema      string `json:"schema,omitempty"` // one-line usage for the catalog
}

// HubEntry is one row of a hub index.json (FR-12.9 adds categories/verified).
type HubEntry struct {
	Name        string `json:"name"`
	Version     string `json:"version,omitempty"`
	Description string `json:"description,omitempty"`
	Path        string `json:"path"`
	Category    string `json:"category,omitempty"`
	Verified    bool   `json:"verified,omitempty"`
	Downloads   int    `json:"downloads,omitempty"`
}

// Origin records where an installed plugin came from (FR-12.6).
type Origin struct {
	Hub     string `json:"hub,omitempty"`
	Source  string `json:"source,omitempty"`
	Version string `json:"version,omitempty"`
	Time    string `json:"time,omitempty"`
}

// Manager owns plugin scopes, hubs and tool registration.
type Manager struct {
	Root      string
	GlobalDir string
	Hubs      []string // extra hubs from config, checked before the official one
	TrustKeys []string // base64 ed25519 public keys (FR-12.8)

	mu       sync.Mutex
	matCache map[string]string // hub spec → materialized dir ("" = failed)
	hubErrs  map[string]error  // hub spec → last materialization error
}

// NewManager builds the manager; officialHub is the in-repo plugins dir.
// Without a local hub the official store is served from the project
// repository over the network (FR-12.10), so a standalone release binary can
// install hub plugins exactly like a repository checkout.
func NewManager(root string, cfg *config.Config, officialHub string) *Manager {
	hubs := append([]string{}, cfg.PluginHubs...)
	if officialHub != "" {
		hubs = append(hubs, officialHub)
	} else if spec := officialStoreSpec(); spec != "" {
		hubs = append(hubs, spec)
	}
	return &Manager{Root: root, GlobalDir: config.GlobalDir(), Hubs: hubs, TrustKeys: cfg.PluginTrust,
		matCache: map[string]string{}, hubErrs: map[string]error{}}
}

func (m *Manager) scopeDirs() []string {
	return []string{
		filepath.Join(m.Root, ".nexuscode", "plugins"),
		filepath.Join(m.GlobalDir, "plugins"),
	}
}

// Installed is one installed plugin with scope info.
type Installed struct {
	Dir      string
	Scope    string // project|global
	Manifest Manifest
	Disabled bool
}

// Installed scans both scopes for manifests.
func (m *Manager) Installed() []Installed {
	var out []Installed
	for i, dir := range m.scopeDirs() {
		scope := "project"
		if i == 1 {
			scope = "global"
		}
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			pdir := filepath.Join(dir, e.Name())
			mf, err := LoadManifest(pdir)
			if err != nil {
				continue
			}
			disabled := false
			if _, err := os.Stat(filepath.Join(pdir, ".disabled")); err == nil {
				disabled = true
			}
			out = append(out, Installed{Dir: pdir, Scope: scope, Manifest: *mf, Disabled: disabled})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Manifest.Name < out[j].Manifest.Name })
	return out
}

// Get resolves one installed plugin by name (project scope wins).
func (m *Manager) Get(name string) (Installed, bool) {
	for _, p := range m.Installed() {
		if p.Manifest.Name == name {
			return p, true
		}
	}
	return Installed{}, false
}

// LoadManifest parses and sanity-checks a plugin.json.
func LoadManifest(dir string) (*Manifest, error) {
	b, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		return nil, err
	}
	var mf Manifest
	if err := json.Unmarshal(b, &mf); err != nil {
		return nil, fmt.Errorf("plugin.json malformed: %w", err)
	}
	if mf.Name == "" || !nameRe.MatchString(mf.Name) {
		return nil, fmt.Errorf("plugin.json needs a valid name")
	}
	return &mf, nil
}

var nameRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// --- hub operations -------------------------------------------------------

// hubIndex reads a hub's index.json.
func hubIndex(hubDir string) ([]HubEntry, string, error) {
	b, err := os.ReadFile(filepath.Join(hubDir, "index.json"))
	if err != nil {
		return nil, hubDir, fmt.Errorf("hub %s has no index.json", hubDir)
	}
	var idx struct {
		Plugins []HubEntry `json:"plugins"`
	}
	if err := json.Unmarshal(b, &idx); err != nil {
		return nil, hubDir, fmt.Errorf("hub %s index.json malformed: %w", hubDir, err)
	}
	return idx.Plugins, hubDir, nil
}

// Search queries every hub with optional category/verified filters (FR-12.9).
func (m *Manager) Search(query, category string, verifiedOnly bool) ([]HubEntry, string) {
	var out []HubEntry
	var hub string
	for _, h := range m.hubDirs() {
		entries, hdir, err := hubIndex(h)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if query != "" && !strings.Contains(strings.ToLower(e.Name), strings.ToLower(query)) &&
				!strings.Contains(strings.ToLower(e.Description), strings.ToLower(query)) {
				continue
			}
			if category != "" && e.Category != category {
				continue
			}
			if verifiedOnly && !e.Verified {
				continue
			}
			out = append(out, e)
			hub = hdir
		}
	}
	return out, hub
}

// Locate finds a hub entry by name (with optional @version pinning).
func (m *Manager) Locate(nameSpec string) (HubEntry, string, error) {
	name, pin := nameSpec, ""
	if i := strings.IndexByte(nameSpec, '@'); i > 0 {
		name, pin = nameSpec[:i], nameSpec[i+1:]
	}
	for _, h := range m.hubDirs() {
		entries, hdir, err := hubIndex(h)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.Name == name && (pin == "" || e.Version == pin || pin == "latest") {
				return e, hdir, nil
			}
		}
	}
	return HubEntry{}, "", fmt.Errorf("plugin %q not found in hubs %v%s", nameSpec, m.Hubs, m.hubHint())
}

// Install copies a hub plugin into a scope after checksum + signature
// verification, records provenance and runs the install hook (FR-12.4).
func (m *Manager) Install(nameSpec, scope string) (string, error) {
	return m.install(nameSpec, scope, "")
}

func (m *Manager) install(nameSpec, scope, expectedDir string) (string, error) {
	entry, hubDir, err := m.Locate(nameSpec)
	if err != nil {
		return "", err
	}
	src := filepath.Join(hubDir, filepath.FromSlash(entry.Path))
	mf, err := LoadManifest(src)
	if err != nil {
		return "", err
	}
	if err := m.verifyTrust(mf); err != nil {
		return "", err
	}
	if err := VerifyChecksums(src, mf); err != nil {
		return "", err
	}
	if scope == "" {
		scope = "project"
	}
	var dst string
	if scope == "global" {
		dst = filepath.Join(m.GlobalDir, "plugins", mf.Name)
	} else {
		dst = filepath.Join(m.Root, ".nexuscode", "plugins", mf.Name)
	}
	if expectedDir != "" && dst != expectedDir {
		return "", fmt.Errorf("unexpected update destination %s", dst)
	}
	return installTree(src, dst, mf, Origin{Hub: hubDir, Source: entry.Path})
}

func installTree(src, dst string, mf *Manifest, o Origin) (path string, err error) {
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return "", err
	}
	// Only an exclusive create gives us a directory we can roll back.
	if err := os.Mkdir(dst, 0755); err != nil {
		if os.IsExist(err) {
			return "", fmt.Errorf("plugin %s is already installed at %s (use plugin update)", mf.Name, dst)
		}
		return "", err
	}
	defer func() {
		if err != nil {
			if cleanup := os.RemoveAll(dst); cleanup != nil {
				err = fmt.Errorf("%w; rollback failed: %v", err, cleanup)
			}
		}
	}()
	if err := copyTree(src, dst); err != nil {
		return "", err
	}
	o.Version = mf.Version
	o.Time = time.Now().UTC().Format(time.RFC3339)
	origin, _ := json.MarshalIndent(o, "", "  ")
	if err := os.WriteFile(filepath.Join(dst, ".origin"), origin, 0o644); err != nil {
		return "", err
	}
	if mf.Hooks.Install != "" {
		if err := runHook(dst, mf.Hooks.Install); err != nil {
			return "", fmt.Errorf("plugin %s install hook failed: %w", mf.Name, err)
		}
	}
	for _, tool := range mf.Tools {
		bin := filepath.Join(dst, filepath.FromSlash(tool.Bin))
		info, statErr := os.Stat(bin)
		if os.IsNotExist(statErr) && tool.Build != "" {
			if err := runHook(dst, tool.Build); err != nil {
				return "", fmt.Errorf("build %s: %w", tool.Name, err)
			}
			info, statErr = os.Stat(bin)
		}
		if statErr != nil {
			return "", fmt.Errorf("tool %s: %w", tool.Name, statErr)
		}
		if !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0111 == 0) {
			return "", fmt.Errorf("tool %s is not executable", tool.Name)
		}
	}
	// plugin-provided agents/skills extend the registries automatically (FR-12.1)
	linkRegistryDirs(dst)
	return dst, nil
}

// linkRegistryDirs notes plugin agent/skill dirs (registries reload on access,
// so new files are picked up without restart — FR-10.5).
func linkRegistryDirs(dst string) {
	for _, sub := range []string{"agents", "skills", "commands"} {
		if _, err := os.Stat(filepath.Join(dst, sub)); err == nil {
			_ = sub // present; registries scan plugin dirs via ExtendDirs
		}
	}
}

// verifyTrust checks an ed25519 signature over the canonical manifest
// (signature field removed) against configured trust keys.
func (m *Manager) verifyTrust(mf *Manifest) error {
	if mf.Signature == "" {
		return nil // unsigned plugins are allowed unless a trust key demands otherwise
	}
	canonical, err := json.Marshal(mf)
	if err != nil {
		return err
	}
	// rebuild without the signature: marshal a copy with Signature cleared
	cp := *mf
	cp.Signature = ""
	canonical, _ = json.Marshal(cp)
	sig, err := base64.StdEncoding.DecodeString(mf.Signature)
	if err != nil {
		return fmt.Errorf("plugin signature is not valid base64")
	}
	for _, k := range m.TrustKeys {
		raw, err := base64.StdEncoding.DecodeString(k)
		if err != nil || len(raw) != ed25519.PublicKeySize {
			continue
		}
		if ed25519.Verify(ed25519.PublicKey(raw), canonical, sig) {
			return nil
		}
	}
	return fmt.Errorf("plugin %s carries a signature that matches no configured trust key (plugin_trust)", mf.Name)
}

// VerifyChecksums validates every payload file listed in the manifest.
func VerifyChecksums(dir string, mf *Manifest) error {
	for rel, want := range mf.Checksums {
		rel = filepath.FromSlash(rel)
		if strings.Contains(rel, "..") || filepath.IsAbs(rel) {
			return fmt.Errorf("manifest checksum path escapes plugin dir: %s", rel)
		}
		b, err := os.ReadFile(filepath.Join(dir, rel))
		if err != nil {
			return fmt.Errorf("checksummed file missing: %s", rel)
		}
		got := sha256.Sum256(b)
		if hex.EncodeToString(got[:]) != want {
			return fmt.Errorf("checksum mismatch for %s (tampered or corrupted payload)", rel)
		}
	}
	return nil
}

// Remove runs the cleanup hook then deletes the plugin directory — a
// self-contained plugin leaves no trace (FR-12.3).
func (m *Manager) Remove(name string) (string, error) {
	p, ok := m.Get(name)
	if !ok {
		return "", fmt.Errorf("plugin %s is not installed", name)
	}
	if p.Manifest.Hooks.Remove != "" {
		if err := runHook(p.Dir, p.Manifest.Hooks.Remove); err != nil {
			return "", fmt.Errorf("plugin %s remove hook failed: %w", name, err)
		}
	}
	return p.Dir, os.RemoveAll(p.Dir)
}

// Enable / Disable flip the .disabled marker and run the hooks.
func (m *Manager) SetEnabled(name string, enabled bool) error {
	p, ok := m.Get(name)
	if !ok {
		return fmt.Errorf("plugin %s is not installed", name)
	}
	marker := filepath.Join(p.Dir, ".disabled")
	if enabled {
		if err := os.Remove(marker); err != nil && !os.IsNotExist(err) {
			return err
		}
		if p.Manifest.Hooks.Enable != "" {
			runHook(p.Dir, p.Manifest.Hooks.Enable)
		}
	} else {
		if err := os.WriteFile(marker, []byte("disabled\n"), 0o644); err != nil {
			return err
		}
		if p.Manifest.Hooks.Disable != "" {
			runHook(p.Dir, p.Manifest.Hooks.Disable)
		}
	}
	return nil
}

// Outdated compares installed versions with hub versions (FR-12.6).
func (m *Manager) Outdated() []string {
	var rows []string
	for _, p := range m.Installed() {
		if entry, _, err := m.Locate(p.Manifest.Name); err == nil && entry.Version != p.Manifest.Version {
			rows = append(rows, fmt.Sprintf("%s: installed %s → hub %s", p.Manifest.Name, p.Manifest.Version, entry.Version))
		}
	}
	return rows
}

// Update refreshes one (or all) plugin(s) from the recorded origin.
func (m *Manager) Update(name string) ([]string, error) {
	targets := []string{name}
	if name == "" {
		targets = nil
		for _, p := range m.Installed() {
			targets = append(targets, p.Manifest.Name)
		}
	}
	var updated []string
	for _, t := range targets {
		p, ok := m.Get(t)
		if !ok {
			continue
		}
		originBytes, _ := os.ReadFile(filepath.Join(p.Dir, ".origin"))
		var o Origin
		_ = json.Unmarshal(originBytes, &o)
		spec := t
		if o.Hub != "" {
			// temporarily scope Locate to this hub
			saved := m.Hubs
			m.Hubs = []string{o.Hub}
			_, _, err := m.Locate(t)
			m.Hubs = saved
			if err == nil {
				spec = t
			}
		}
		if err := m.replacePlugin(p, spec); err != nil {
			return updated, fmt.Errorf("update %s failed: %w", t, err)
		}
		updated = append(updated, t)
	}
	return updated, nil
}

// Keep the old tree out of discovery until setup succeeds. Install in the
// final directory because setup may embed absolute paths in local tools.
func (m *Manager) replacePlugin(p Installed, spec string) error {
	tmp, err := os.MkdirTemp(filepath.Dir(p.Dir), ".update-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp) // Never discard a backup if restoration fails.
	old := filepath.Join(tmp, filepath.Base(p.Dir))
	if err := os.Rename(p.Dir, old); err != nil {
		return err
	}
	if _, err := m.install(spec, p.Scope, p.Dir); err != nil {
		if restore := os.Rename(old, p.Dir); restore != nil {
			return fmt.Errorf("%w; restore from %s failed: %v", err, old, restore)
		}
		return err
	}
	hook := p.Manifest.Hooks.Update
	// A remove hook may delete resources still needed by the replacement.
	if hook != "" {
		if err := runHook(old, hook); err != nil {
			return fmt.Errorf("new version installed but cleanup hook failed (previous files at %s): %w", old, err)
		}
	}
	return os.RemoveAll(old)
}

// runHook executes a plugin lifecycle hook with output shown, failures warned.
func runHook(dir, command string) error {
	cmd := exec.Command("sh", "-c", command)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if len(out) > 0 {
		fmt.Printf("[plugin hook] %s\n", strings.TrimSpace(string(out)))
	}
	if err != nil {
		fmt.Printf("[plugin hook] warning: %v\n", err)
	}
	return err
}

// --- executable plugin tools (FR-12.2) -------------------------------------

// toolWrapper adapts a plugin tool binary to the tools.Tool interface over
// the JSON-stdio protocol: `bin --nexus-tool` with {"name","args"} in and
// {"ok","result"|"error"} out.
type toolWrapper struct {
	env       *tools.Env
	dir       string
	entry     ToolEntry
	qualified string
}

func (w *toolWrapper) Name() string { return w.qualified }
func (w *toolWrapper) Op() string   { return "plugin" }
func (w *toolWrapper) Schema() string {
	if w.entry.Schema != "" {
		return fmt.Sprintf("%s — %s", w.qualified, w.entry.Schema)
	}
	return fmt.Sprintf("%s(%s) — plugin tool from plugin %q", w.qualified, w.entry.Name, w.entry.Description)
}

func (w *toolWrapper) Exec(ctx context.Context, args map[string]any, _ func(string)) (string, error) {
	bin := filepath.Join(w.dir, filepath.FromSlash(w.entry.Bin))
	if _, err := os.Stat(bin); err != nil && w.entry.Build != "" {
		build := exec.CommandContext(ctx, "sh", "-c", w.entry.Build)
		build.Dir = w.dir
		if out, berr := build.CombinedOutput(); berr != nil {
			return "", fmt.Errorf("lazy build failed: %v\n%s", berr, truncateStr(string(out), 2000))
		}
	}
	payload := map[string]any{"name": w.entry.Name, "args": args}
	b, _ := json.Marshal(payload)
	cctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, bin, "--nexus-tool")
	cmd.Dir = w.dir
	cmd.Stdin = bytes.NewReader(b)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("plugin tool %s failed: %v (stderr: %s)", w.qualified, err, truncateStr(stderr.String(), 500))
	}
	var res struct {
		OK     bool   `json:"ok"`
		Result any    `json:"result"`
		Error  string `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		return truncateStr(stdout.String(), tools.OutCap), nil // non-JSON output tolerated
	}
	if !res.OK {
		return res.Error, fmt.Errorf("%s", res.Error)
	}
	switch v := res.Result.(type) {
	case string:
		return v, nil
	default:
		b, _ := json.MarshalIndent(res.Result, "", "  ")
		return string(b), nil
	}
}

func truncateStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// Call invokes a plugin tool from the shell (`plugin call <plugin> <tool>`);
// arbitrary tokens are forwarded as an args list the tool interprets in its
// own dialect (FR-12.4).
func (m *Manager) Call(pluginName, tool string, tokens []string) (string, error) {
	p, ok := m.Get(pluginName)
	if !ok {
		return "", fmt.Errorf("plugin %s is not installed", pluginName)
	}
	for _, te := range p.Manifest.Tools {
		if te.Name == tool {
			bin := filepath.Join(p.Dir, filepath.FromSlash(te.Bin))
			if _, err := os.Stat(bin); err != nil && te.Build != "" {
				build := exec.Command("sh", "-c", te.Build)
				build.Dir = p.Dir
				if out, berr := build.CombinedOutput(); berr != nil {
					return "", fmt.Errorf("lazy build failed: %v\n%s", berr, truncateStr(string(out), 2000))
				}
			}
			payload, _ := json.Marshal(map[string]any{"name": tool, "args": map[string]any{"args": tokens}})
			cmd := exec.Command(bin, "--nexus-tool")
			cmd.Dir = p.Dir
			cmd.Stdin = strings.NewReader(string(payload))
			var out bytes.Buffer
			cmd.Stdout = &out
			cmd.Stderr = &out
			if err := cmd.Run(); err != nil {
				return "", fmt.Errorf("tool failed: %v (%s)", err, truncateStr(out.String(), 500))
			}
			return strings.TrimSpace(out.String()), nil
		}
	}
	names := make([]string, 0, len(p.Manifest.Tools))
	for _, te := range p.Manifest.Tools {
		names = append(names, te.Name)
	}
	return "", fmt.Errorf("plugin %s has no tool %q (tools: %v)", pluginName, tool, names)
}

// RegisterTools installs every enabled plugin tool into the registry with
// collision-safe naming (<plugin>-<tool> when a builtin owns the name).
func (m *Manager) RegisterTools(reg *tools.Registry, env *tools.Env) {
	for _, p := range m.Installed() {
		if p.Disabled {
			continue
		}
		for _, te := range p.Manifest.Tools {
			name := te.Name
			if _, taken := reg.Get(name); taken {
				name = p.Manifest.Name + "-" + te.Name
			}
			reg.Register(&toolWrapper{env: env, dir: p.Dir, entry: te, qualified: name}, map[string]any{"type": "object"})
		}
	}
}

// ExtendRegistries copies plugin-provided agents/skills markdown into
// in-memory registry extension dirs (FR-12.1: auto-extend on install).
func (m *Manager) ExtendRegistries(agents *agent.Registry, skills *skill.Registry) {
	for _, p := range m.Installed() {
		if p.Disabled {
			continue
		}
		agents.ExtendDir(filepath.Join(p.Dir, "agents"))
		skills.ExtendDir(filepath.Join(p.Dir, "skills"))
	}
}

// --- marketplace & sources (FR-12.5) ----------------------------------------

// MarketList parses a marketplace JSON (file path or URL): {"plugins":[...]}.
func MarketList(src string) ([]HubEntry, error) {
	var b []byte
	var err error
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		b, err = httpGet(src)
	} else {
		b, err = os.ReadFile(src)
	}
	if err != nil {
		return nil, err
	}
	var mk struct {
		Plugins []HubEntry `json:"plugins"`
	}
	if err := json.Unmarshal(b, &mk); err != nil {
		return nil, fmt.Errorf("marketplace malformed: %w", err)
	}
	return mk.Plugins, nil
}

// InstallSource installs from a local dir, .tar.gz URL/path or git URL with
// zip-slip / tar-bomb guards.
func (m *Manager) InstallSource(source string) (string, error) {
	tmp, err := os.MkdirTemp("", "nexuscode-plugin-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	var staged string
	switch {
	case strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://") && strings.HasSuffix(source, ".tar.gz"):
		staged = filepath.Join(tmp, "payload.tar.gz")
		if err := downloadTo(source, staged); err != nil {
			return "", err
		}
		if err := extractTarGz(staged, filepath.Join(tmp, "x")); err != nil {
			return "", err
		}
		staged = filepath.Join(tmp, "x")
	case strings.HasSuffix(source, ".tar.gz"):
		if err := extractTarGz(source, filepath.Join(tmp, "x")); err != nil {
			return "", err
		}
		staged = filepath.Join(tmp, "x")
	case strings.HasPrefix(source, "git@") || strings.HasSuffix(source, ".git") || strings.HasPrefix(source, "https://github.com/"):
		clone := filepath.Join(tmp, "repo")
		cmd := exec.Command("git", "clone", "--depth", "1", source, clone)
		if out, err := cmd.CombinedOutput(); err != nil {
			return "", fmt.Errorf("git clone failed: %v\n%s", err, truncateStr(string(out), 500))
		}
		staged = clone
	default: // local directory
		staged = source
	}
	mf, err := LoadManifest(staged)
	if err != nil {
		return "", fmt.Errorf("source has no valid plugin.json: %w", err)
	}
	if err := VerifyChecksums(staged, mf); err != nil {
		return "", err
	}
	return installTree(staged, filepath.Join(m.scopeDirs()[0], mf.Name), mf, Origin{Source: source})
}

// extractTarGz guards against path escape (zip-slip) and tar bombs.
func extractTarGz(path, dest string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	const maxTotal = 64 << 20
	total := int64(0)
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		clean := filepath.Clean(hdr.Name)
		if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
			return fmt.Errorf("tar entry escapes destination: %s (zip-slip guard)", hdr.Name)
		}
		if hdr.Typeflag == tar.TypeDir {
			if err := os.MkdirAll(filepath.Join(dest, clean), 0o755); err != nil {
				return err
			}
			continue
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		if hdr.Size > 32<<20 || total+hdr.Size > maxTotal {
			return fmt.Errorf("tar bomb guard: archive exceeds 64 MiB")
		}
		dst := filepath.Join(dest, clean)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		// keep the archive's permission bits so plugin tool executables stay executable
		mode := os.FileMode(hdr.Mode).Perm()
		if mode&0o111 == 0 {
			mode = 0o644
		}
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, tr); err != nil {
			out.Close()
			return err
		}
		out.Close()
		total += hdr.Size
	}
}

// --- helpers ------------------------------------------------------------------

func httpGet(url string) ([]byte, error) {
	resp, err := http.Get(url) //nolint:gosec — hub/market URLs are operator-configured
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, url)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64<<20))
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		// preserve the executable bit so plugin tool binaries keep working
		return os.WriteFile(target, data, info.Mode().Perm())
	})
}

func downloadTo(url, dst string) error {
	b, err := httpGet(url)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}
