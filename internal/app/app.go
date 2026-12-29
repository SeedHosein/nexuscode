// Package app is the shared runtime that wires config, stores, registries,
// providers, permissions, plugins and telemetry for every surface (CLI, TUI,
// serve, ACP) — so the engine factory logic lives in exactly one place.
package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/agent"
	"github.com/SeedHosein/nexuscode/internal/config"
	"github.com/SeedHosein/nexuscode/internal/engine"
	"github.com/SeedHosein/nexuscode/internal/gitsnap"
	"github.com/SeedHosein/nexuscode/internal/hooks"
	"github.com/SeedHosein/nexuscode/internal/lsp"
	"github.com/SeedHosein/nexuscode/internal/mcp"
	"github.com/SeedHosein/nexuscode/internal/model"
	"github.com/SeedHosein/nexuscode/internal/permission"
	"github.com/SeedHosein/nexuscode/internal/plugin"
	"github.com/SeedHosein/nexuscode/internal/session"
	"github.com/SeedHosein/nexuscode/internal/skill"
	"github.com/SeedHosein/nexuscode/internal/telemetry"
	"github.com/SeedHosein/nexuscode/internal/tools"
	"github.com/SeedHosein/nexuscode/internal/undo"
)

// Version is the shipped+proposed unified spec version.
const Version = "1.8.27"

// App is the wired runtime.
type App struct {
	Root      string
	Cfg       *config.Config
	Files     []string // contributing config files
	Store     *session.Store
	Agents    *agent.Registry
	Skills    *skill.Registry
	MCP       *mcp.Manager
	LSP       *lsp.Manager
	Snap      *undo.Store
	Reg       *model.Registry
	Telemetry *telemetry.Recorder
	Plugins   *plugin.Manager
	Hooks     hooks.Hooks
	Hidden    string // <root>/.nexuscode.hiden
}

// OfficialHub is the in-repo plugins directory (resolved via
// NEXUSCODE_PLUGIN_HUB, the working directory, the binary's directory or an
// upward search for plugins/index.json).
func OfficialHub() string {
	if env := os.Getenv("NEXUSCODE_PLUGIN_HUB"); env != "" {
		if st, err := os.Stat(filepath.Join(env, "index.json")); err == nil && !st.IsDir() {
			return env
		}
	}
	if dir, err := filepath.Abs("plugins"); err == nil {
		if st, err := os.Stat(filepath.Join(dir, "index.json")); err == nil && !st.IsDir() {
			return dir
		}
	}
	if dir, err := filepath.Abs(filepath.Dir(os.Args[0])); err == nil {
		if st, err := os.Stat(filepath.Join(dir, "plugins", "index.json")); err == nil && !st.IsDir() {
			return filepath.Join(dir, "plugins")
		}
	}
	// upward search: running inside a checkout of the repository
	if cwd, err := os.Getwd(); err == nil {
		dir := cwd
		for i := 0; i < 8; i++ {
			if st, err := os.Stat(filepath.Join(dir, "plugins", "index.json")); err == nil && !st.IsDir() {
				return filepath.Join(dir, "plugins")
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return ""
}

// Load wires the whole runtime for a workspace root.
func Load(root string) (*App, error) {
	cfg, files, err := config.Load(root)
	if err != nil {
		return nil, err
	}
	store, err := session.NewStore()
	if err != nil {
		return nil, err
	}
	hidden := filepath.Join(root, ".nexuscode.hiden")
	_ = os.MkdirAll(hidden, 0o755)

	mcpMgr := mcp.NewManager(cfg.MCP, config.DataDir())
	a := &App{
		Root:      root,
		Cfg:       cfg,
		Files:     files,
		Store:     store,
		Agents:    agent.NewRegistry(root),
		Skills:    skill.NewRegistry(root),
		MCP:       mcpMgr,
		LSP:       lsp.NewManager(cfg.LSP),
		Snap:      undo.NewStore(root),
		Hooks:     hooks.Hooks(cfg.Hooks),
		Hidden:    hidden,
		Telemetry: telemetry.New(config.DataDir(), cfg.Telemetry.Enabled, cfg.Telemetry.OTLPEnd),
	}
	a.Reg = &model.Registry{Cfg: cfg.Providers, Active: cfg.Provider, Model: cfg.Model, Keys: a.resolveKey, Status: nil, Retries: cfg.Retries, RetriesSet: true}
	a.Plugins = plugin.NewManager(root, cfg, OfficialHub())
	a.Plugins.ExtendRegistries(a.Agents, a.Skills)
	return a, nil
}

// resolveKey implements the credential resolution order (FR-4.2/17.3):
// env var → <NAME>_FILE → credential store.
func (a *App) resolveKey(envVar string) string {
	key, _ := config.ResolveCredential(envVar)
	return key
}

func (a *App) credPath() string {
	return filepath.Join(config.DataDir(), "credentials.json")
}

// AuthLogin persists a provider key in the credential store.
func (a *App) AuthLogin(envVar, key string) error {
	creds := map[string]string{}
	if b, err := os.ReadFile(a.credPath()); err == nil {
		_ = json.Unmarshal(b, &creds)
	}
	creds[envVar] = key
	_ = os.MkdirAll(filepath.Dir(a.credPath()), 0o700)
	b, _ := json.MarshalIndent(creds, "", "  ")
	return os.WriteFile(a.credPath(), b, 0o600)
}

// AuthList lists stored credential env var names (never the keys).
func (a *App) AuthList() []string {
	var out []string
	if b, err := os.ReadFile(a.credPath()); err == nil {
		var creds map[string]string
		if json.Unmarshal(b, &creds) == nil {
			for k := range creds {
				out = append(out, k)
			}
		}
	}
	return out
}

// AuthLogout removes one (or all) stored credentials.
func (a *App) AuthLogout(envVar string) error {
	creds := map[string]string{}
	if b, err := os.ReadFile(a.credPath()); err == nil {
		_ = json.Unmarshal(b, &creds)
	}
	if envVar == "" || envVar == "all" {
		creds = map[string]string{}
	} else {
		delete(creds, envVar)
	}
	b, _ := json.MarshalIndent(creds, "", "  ")
	return os.WriteFile(a.credPath(), b, 0o600)
}

// BuildTools builds the builtin registry plus enabled plugin tools around a
// shared env — the same env the engine receives, so snapshot hooks and the
// active session reach the tools.
func (a *App) BuildTools(env *tools.Env) *tools.Registry {
	reg := tools.New()
	tools.RegisterAll(reg, env)
	a.Plugins.RegisterTools(reg, env)
	return reg
}

// BaseTools is a listing-oriented registry (server /api/tools, doctor).
func (a *App) BaseTools() *tools.Registry {
	return a.BuildTools(a.defaultEnv())
}

// defaultEnv is the env used for listings (no live session attached).
func (a *App) defaultEnv() *tools.Env {
	return &tools.Env{
		Root:       a.Root,
		HiddenDir:  a.Hidden,
		Sessions:   a.Store,
		Skills:     a.Skills,
		Agents:     a.Agents,
		MCP:        a.MCP,
		LSP:        a.LSP,
		Snap:       a.Snap,
		MemoryFile: filepath.Join(a.Root, "MEMORY.md"),
		Sandbox:    tools.SandboxCfg{Enabled: a.Cfg.Sandbox.Enabled, Profile: a.Cfg.Sandbox.Profile},
		Search:     tools.SearchCfg{Backend: a.Cfg.Search.Backend, Headers: a.Cfg.Search.Headers},
	}
}

// EngineOpts are the per-run overrides merged over config.
type EngineOpts struct {
	Mode            string
	Agent           string
	Provider        string
	Model           string
	ReasoningEffort string
	Permission      string
	MaxSteps        int
	AppendSystem    string
	ReplaceSystem   string
	JSONSchema      string
	MaxCost         float64
	MaxRequests     int
	ReadOnly        bool
	Ask             func(op, target string) bool
	Events          func(engine.Event)
}

// NewSession resolves the session for a run: --session → load, -c → continue
// the most recent, --no-session → ephemeral, default → fresh durable session.
func (a *App) NewSession(o EngineOpts, sessionID string, cont bool, noSession bool) (*session.Session, *session.Store, error) {
	if noSession {
		return a.ephemeralSession(o), a.Store, nil
	}
	if sessionID != "" {
		s, err := a.Store.Load(sessionID)
		if err != nil {
			return nil, nil, err
		}
		return s, a.Store, nil
	}
	if cont {
		s, err := a.Store.Continue(a.Root)
		if err != nil {
			return nil, nil, err
		}
		return s, a.Store, nil
	}
	s := a.Store.Create(a.Root, o.Mode, o.Agent, a.Cfg.Provider, a.Cfg.Model)
	return s, a.Store, nil
}

func (a *App) ephemeralSession(o EngineOpts) *session.Session {
	s := a.Store.Create(a.Root, o.Mode, o.Agent, a.Cfg.Provider, a.Cfg.Model)
	s.ID = "adhoc-" + session.NewID()
	return s
}

// NewEngine merges config + overrides into a ready engine.
func (a *App) NewEngine(o EngineOpts, sess *session.Session) (*engine.Engine, error) {
	permMode := o.Permission
	if permMode == "" {
		permMode = a.Cfg.Permission
	}
	perms := permission.New(permMode)
	perms.DisableAlways = a.Cfg.Permissions.DisableAlways
	perms.Allow = a.Cfg.PermissionRules.Allow
	perms.Ask = a.Cfg.PermissionRules.Ask
	perms.Deny = a.Cfg.PermissionRules.Deny
	perms.Protect = append(append([]string{}, a.Cfg.Permissions.Protect...), builtinProtected...)
	perms.AskFn = o.Ask

	provider := o.Provider
	if provider == "" {
		provider = a.Cfg.Provider
	}
	modelName := o.Model
	if modelName == "" {
		modelName = a.Cfg.Model
	}
	// m[/model] shorthand (FR-13.2 --model m[/model])
	if i := strings.IndexByte(modelName, '/'); i > 0 && strings.ContainsAny(modelName[:i], ".-_ ") == false && isProviderName(a.Cfg.Providers, modelName[:i]) {
		provider, modelName = modelName[:i], modelName[i+1:]
	}

	ag := (*agent.Agent)(nil)
	if o.Agent != "" {
		var ok bool
		ag, ok = a.Agents.Get(o.Agent)
		if !ok {
			return nil, fmt.Errorf("unknown agent %q (run `nexuscode agent list`)", o.Agent)
		}
		sess.Agent = o.Agent
	}
	mode := o.Mode
	if ag != nil && ag.Mode != "" {
		mode = ag.Mode
	}
	sess.Mode = engine.ResolveMode(mode, a.Root)
	sess.Provider = provider
	sess.Model = modelName

	toolsEnv := &tools.Env{
		Root:       a.Root,
		HiddenDir:  a.Hidden,
		Sessions:   a.Store,
		Skills:     a.Skills,
		Agents:     a.Agents,
		MCP:        a.MCP,
		LSP:        a.LSP,
		Snap:       a.Snap,
		MemoryFile: filepath.Join(a.Root, "MEMORY.md"),
		SessionID:  sess.ID,
		Active:     sess,
		Sandbox:    tools.SandboxCfg{Enabled: a.Cfg.Sandbox.Enabled, Profile: a.Cfg.Sandbox.Profile},
		Search:     tools.SearchCfg{Backend: a.Cfg.Search.Backend, Headers: a.Cfg.Search.Headers},
		Redactor:   RedactorFunc(a.Cfg),
	}
	if a.Cfg.GitSnapshots && gitsnap.Available(a.Root) {
		toolsEnv.PostSnapshot = func(tool string, paths ...string) {
			_, _ = gitsnap.Snapshot(a.Root, tool, paths...)
		}
	}
	toolsReg := a.BuildTools(toolsEnv)

	var provCfg model.ProviderCfg
	if pc, ok := a.Cfg.Providers[provider]; ok {
		provCfg = pc
	}
	fallbacks := provCfg.FallbackProviders

	// redaction layer (FR-3.9/8.6)
	eng, err := engine.New(engine.Options{
		Root:            a.Root,
		Reg:             a.Reg,
		ProviderName:    provider,
		ModelName:       modelName,
		ReasoningEffort: pickEffort(o.ReasoningEffort, provCfg.ReasoningEffort, a.Cfg.ReasoningEffort),
		Mode:            sess.Mode,
		Agent:           ag,
		SystemExtra:     o.AppendSystem,
		SystemReplace:   o.ReplaceSystem,
		MaxSteps:        pickMaxSteps(o.MaxSteps, a.Cfg.MaxSteps, ag),
		JSONSchema:      o.JSONSchema,
		MaxCostUSD:      o.MaxCost,
		MaxRequests:     o.MaxRequests,
		Pricing:         a.Cfg.Pricing,
		Perms:           perms,
		Tools:           toolsReg,
		Hooks:           a.Hooks,
		Session:         sess,
		Store:           a.Store,
		Env:             toolsEnv,
		Compaction:      a.Cfg.Compaction,
		GitSnapshots:    a.Cfg.GitSnapshots,
		Fallbacks:       fallbacks,
		ReadOnly:        o.ReadOnly || sess.Mode == "planner" || sess.Mode == "architect" || sess.Mode == "ask",
		Events:          o.Events,
		Telemetry:       a.Telemetry,
		Ask:             o.Ask,
	})
	if err != nil {
		return nil, err
	}
	// Persona routing is resolved by engine.New; report the effective run,
	// not the config defaults used to create the session.
	resolved := eng.OptionsCopy()
	sess.Mode = eng.Mode
	sess.Provider = resolved.ProviderName
	sess.Model = resolved.ModelName
	return eng, nil
}

// pickEffort resolves the run effort: explicit flag, then the provider's
// configuration, then the global setting. Agent personas override this in
// engine.New (persona routing wins, matching model/max_steps precedence).
func pickEffort(flag, prov, cfg string) string {
	for _, raw := range []string{flag, prov, cfg} {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		v, err := model.NormalizeEffort(raw)
		if err != nil {
			return strings.TrimSpace(raw) // engine.New rejects the invalid value with a clear error
		}
		return v // "" (default/cleared) stops the chain at this source
	}
	return ""
}

func pickMaxSteps(flag, cfg int, ag *agent.Agent) int {
	if flag > 0 {
		return flag
	}
	if ag != nil && ag.MaxSteps > 0 {
		return ag.MaxSteps
	}
	if cfg > 0 {
		return cfg
	}
	return 25
}

func isProviderName(providers map[string]model.ProviderCfg, name string) bool {
	_, ok := providers[name]
	return ok
}

// builtinProtected mirrors tools.builtinProtected for the permission engine.
var builtinProtected = []string{".env", ".env.*", "*.pem", "id_rsa*", "*.keystore", "credentials*"}

// Doctor summarizes config, connectivity, proxy and plugin status (FR-13.6).
func (a *App) Doctor() string {
	var b strings.Builder
	b.WriteString("nexuscode doctor\n=================\n\n")
	fmt.Fprintf(&b, "version: %s (%s/%s)\n", Version, runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&b, "workspace: %s\n", a.Root)
	fmt.Fprintf(&b, "data dir: %s\n", config.DataDir())
	fmt.Fprintf(&b, "config files: %s\n", orNone(a.Files))
	fmt.Fprintf(&b, "active provider: %s (model %s)\n", a.Cfg.Provider, orDefault(a.Cfg.Model, a.Cfg.Providers[a.Cfg.Provider].Model))
	if dest := a.Cfg.Providers[a.Cfg.Provider].Destination(); dest != "" {
		fmt.Fprintln(&b, "destination:", dest)
	}
	if p, ok := a.Cfg.Providers[a.Cfg.Provider]; ok && p.APIKeyEnv != "" {
		if key, source := config.ResolveCredential(p.APIKeyEnv); key == "" {
			fmt.Fprintf(&b, "  ⚠ API key %s not set — set the env var or run `nexuscode auth login`\n", p.APIKeyEnv)
		} else {
			fmt.Fprintf(&b, "  ✓ API key %s resolved (%s)\n", p.APIKeyEnv, source)
		}
	}
	if mode := a.Cfg.Permission; permission.ValidMode(mode) {
		fmt.Fprintf(&b, "permission mode: %s\n", mode)
	} else {
		fmt.Fprintf(&b, "permission mode: %q is INVALID — valid: %s\n", mode, strings.Join(permission.ValidModes, ", "))
	}
	if v := os.Getenv("HTTP_PROXY") + os.Getenv("HTTPS_PROXY") + os.Getenv("ALL_PROXY"); v != "" {
		fmt.Fprintf(&b, "proxy: detected (HTTP_PROXY/HTTPS_PROXY/ALL_PROXY honored by every outbound client)\n")
	} else {
		fmt.Fprintf(&b, "proxy: none detected\n")
	}
	if a.Cfg.Sandbox.Enabled && !sandboxAvailable(a.Cfg.Sandbox.Profile) {
		fmt.Fprintf(&b, "  ⚠ sandbox profile %q unavailable on this platform — bash blocked; no unsandboxed fallback\n", a.Cfg.Sandbox.Profile)
	}
	plugins := a.Plugins.Installed()
	if len(plugins) == 0 {
		b.WriteString("plugins: none installed\n")
	} else {
		b.WriteString("plugins:\n")
		for _, p := range plugins {
			state := "enabled"
			if p.Disabled {
				state = "disabled"
			}
			fmt.Fprintf(&b, "  - %s v%s [%s] (%s)\n", p.Manifest.Name, p.Manifest.Version, p.Scope, state)
		}
	}
	if mcpNames := a.MCP.Names(); len(mcpNames) > 0 {
		fmt.Fprintf(&b, "MCP servers: %s\n", strings.Join(mcpNames, ", "))
	}
	if !gitsnap.Available(a.Root) {
		b.WriteString("git snapshots: unavailable (no .git here) — features degrade gracefully\n")
	} else {
		b.WriteString("git snapshots: available (refs/nexuscode/auto)\n")
	}
	return b.String()
}

func sandboxAvailable(profile string) bool {
	return tools.SandboxAvailable(profile)
}

func orNone(items []string) string {
	if len(items) == 0 {
		return "(defaults only)"
	}
	return strings.Join(items, ", ")
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
