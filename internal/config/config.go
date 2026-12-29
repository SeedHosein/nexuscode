// Package config implements the layered configuration hierarchy (FR-17):
// defaults → global file → project file → $NEXUSCODE_CONFIG → env vars,
// plus SetKey powering `config set` and the TUI `/set` command.
package config

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/model"
)

// ProviderCfg describes one named provider endpoint (FR-4.1).
type ProviderCfg = model.ProviderCfg

// MCPAuthCfg carries remote-server authentication (FR-11.3).
type MCPAuthCfg struct {
	Type         string `json:"type,omitempty"` // none|bearer|client_credentials|authorization_code
	Token        string `json:"token,omitempty"`
	TokenEnv     string `json:"token_env,omitempty"`
	TokenURL     string `json:"token_url,omitempty"`
	AuthorizeURL string `json:"authorize_url,omitempty"`
	ClientID     string `json:"client_id,omitempty"`
	ClientSecret string `json:"client_secret,omitempty"`
	RedirectPort int    `json:"redirect_port,omitempty"`
}

// MCPServerCfg defines one MCP server (FR-11).
type MCPServerCfg struct {
	Command      string            `json:"command,omitempty"`
	Args         []string          `json:"args,omitempty"`
	Env          map[string]string `json:"env,omitempty"`
	EnvPass      []string          `json:"env_pass,omitempty"`
	Cwd          string            `json:"cwd,omitempty"`
	URL          string            `json:"url,omitempty"`
	Headers      map[string]string `json:"headers,omitempty"`
	AllowedTools []string          `json:"allowed_tools,omitempty"`
	Auth         *MCPAuthCfg       `json:"auth,omitempty"`
	Scope        string            `json:"-"`
}

// HookCfg is one lifecycle hook handler (FR-16).
type HookCfg struct {
	Type      string `json:"type"` // command|webhook
	Command   string `json:"command,omitempty"`
	URL       string `json:"url,omitempty"`
	TimeoutMS int    `json:"timeout_ms,omitempty"`
}

// LSPServerCfg configures one stdio language server (FR-3.1 lsp tool).
type LSPServerCfg struct {
	Command   string   `json:"command,omitempty"`
	Args      []string `json:"args,omitempty"`
	Root      string   `json:"root,omitempty"`
	FileTypes []string `json:"filetypes,omitempty"`
}

// CompactionCfg bounds what is sent to the model (FR-5).
type CompactionCfg struct {
	Enabled        bool `json:"enabled"`
	ThresholdChars int  `json:"threshold_chars"`
	KeepRecent     int  `json:"keep_recent"`
}

// Normalize applies defaults for zero-valued fields.
func (c *CompactionCfg) Normalize() {
	if c.ThresholdChars <= 0 {
		c.ThresholdChars = 60000
	}
	if c.KeepRecent <= 0 {
		c.KeepRecent = 6
	}
}

// PermRules holds glob permission rule lists (FR-8.2).
type PermRules struct {
	Allow []string `json:"allow,omitempty"`
	Ask   []string `json:"ask,omitempty"`
	Deny  []string `json:"deny,omitempty"`
}

// PermissionsCfg groups defense-in-depth settings (FR-8.7).
type PermissionsCfg struct {
	DisableAlways bool     `json:"disable_always,omitempty"`
	Protect       []string `json:"protect,omitempty"`
}

// SandboxCfg selects OS sandbox profiles for bash (FR-8.5).
type SandboxCfg struct {
	Enabled bool   `json:"enabled,omitempty"`
	Profile string `json:"profile,omitempty"` // seatbelt|bubblewrap
}

// SearchCfg allowlists web_search backends (FR-3.7).
type SearchCfg struct {
	Backend string            `json:"backend,omitempty"` // POST {query} → [{"title","url","snippet"}]
	Headers map[string]string `json:"headers,omitempty"`
}

// PriceCfg is a per-model price row in USD per million tokens (FR-19.3).
type PriceCfg struct {
	InputPerMTok  float64 `json:"input_per_mtok,omitempty"`
	OutputPerMTok float64 `json:"output_per_mtok,omitempty"`
}

// ServeCfg configures `nexuscode serve` (FR-15).
type ServeCfg struct {
	Port     int    `json:"port,omitempty"`
	Hostname string `json:"hostname,omitempty"`
	CORS     bool   `json:"cors,omitempty"`
	User     string `json:"user,omitempty"`
	Pass     string `json:"pass,omitempty"`
}

// OrchestrationCfg carries per-stage model routing defaults (FR-4.7).
type OrchestrationCfg struct {
	Provider    string `json:"provider,omitempty"`
	Model       string `json:"model,omitempty"`
	ModelPlan   string `json:"model_plan,omitempty"`
	ModelReview string `json:"model_review,omitempty"`
	ModelFix    string `json:"model_fix,omitempty"`
}

// TelemetryCfg toggles local telemetry (FR-19.1).
type TelemetryCfg struct {
	Enabled bool   `json:"enabled,omitempty"`
	OTLPEnd string `json:"otlp_endpoint,omitempty"`
}

// Config is the merged configuration document.
type Config struct {
	sourceFiles []string
	origins     map[string]string

	Provider        string                  `json:"provider,omitempty"`
	Providers       map[string]ProviderCfg  `json:"providers,omitempty"`
	Model           string                  `json:"model,omitempty"`
	MaxSteps        int                     `json:"max_steps,omitempty"`
	Retries         int                     `json:"retries"`
	ReasoningEffort string                  `json:"reasoning_effort,omitempty"`
	Compaction      CompactionCfg           `json:"compaction,omitempty"`
	Permission      string                  `json:"permission,omitempty"`
	PermissionRules PermRules               `json:"permission_rules,omitempty"`
	Permissions     PermissionsCfg          `json:"permissions,omitempty"`
	MCP             map[string]MCPServerCfg `json:"mcp,omitempty"`
	Hooks           map[string][]HookCfg    `json:"hooks,omitempty"`
	LSP             map[string]LSPServerCfg `json:"lsp,omitempty"`
	GitSnapshots    bool                    `json:"git_snapshots,omitempty"`
	PluginHubs      []string                `json:"plugin_hubs,omitempty"`
	PluginTrust     []string                `json:"plugin_trust,omitempty"`
	Redaction       string                  `json:"redaction,omitempty"` // off|warn|redact (FR-8.6)
	Telemetry       TelemetryCfg            `json:"telemetry,omitempty"`
	Sandbox         SandboxCfg              `json:"sandbox,omitempty"`
	Search          SearchCfg               `json:"search,omitempty"`
	Pricing         map[string]PriceCfg     `json:"pricing,omitempty"`
	Serve           ServeCfg                `json:"serve,omitempty"`
	Orchestration   OrchestrationCfg        `json:"orchestration,omitempty"`
	MemoryEnabled   bool                    `json:"memory_enabled,omitempty"`
}

// Default returns the built-in defaults applied before any file.
func Default() *Config {
	return &Config{
		Provider: "openai",
		Providers: map[string]ProviderCfg{
			"openai":    {Type: "openai", Model: "gpt-4o-mini", BaseURL: "https://api.openai.com/v1", APIKeyEnv: "OPENAI_API_KEY"},
			"anthropic": {Type: "anthropic", Model: "claude-sonnet-4-5", BaseURL: "https://api.anthropic.com", APIKeyEnv: "ANTHROPIC_API_KEY"},
			"gemini":    {Type: "gemini", Model: "gemini-2.0-flash", BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai", APIKeyEnv: "GEMINI_API_KEY"},
			"mock":      {Type: "mock"},
		},
		MaxSteps:   25,
		Retries:    3,
		Compaction: CompactionCfg{Enabled: true, ThresholdChars: 60000, KeepRecent: 6},
		Permission: "default",
	}
}

// GlobalDir returns the per-user config directory.
func GlobalDir() string {
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "nexuscode")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "nexuscode")
}

// DataDir returns the per-user data directory (sessions, credentials, telemetry).
func DataDir() string {
	if d := os.Getenv("NEXUSCODE_DATA_DIR"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "nexuscode")
}

// Load merges the whole hierarchy and reports the contributing files.
func Load(root string) (*Config, []string, error) {
	cfg := Default()
	cfg.origins = make(map[string]string)
	var files []string
	apply := func(path string, label string) error {
		if path == "" {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return fmt.Errorf("%s: %w", label, err)
		}
		files = append(files, path)
		cfg.sourceFiles = append(cfg.sourceFiles, label+": "+path)
		if err := json.Unmarshal(b, cfg); err != nil {
			return fmt.Errorf("%s: malformed JSON (%v); see examples/config.json for the object shape — providers/mcp/hooks are objects keyed by name, not arrays", label, err)
		}
		cfg.recordFile(path, b)
		return nil
	}
	if err := apply(filepath.Join(GlobalDir(), "config.json"), "global config"); err != nil {
		return cfg, files, err
	}
	if err := apply(filepath.Join(root, ".nexuscode", "config.json"), "project config"); err != nil {
		return cfg, files, err
	}
	if err := apply(os.Getenv("NEXUSCODE_CONFIG"), "NEXUSCODE_CONFIG"); err != nil {
		return cfg, files, err
	}
	applyEnv(cfg)
	return cfg, files, nil
}

func applyEnv(c *Config) {
	if v := os.Getenv("NEXUSCODE_PROVIDER"); v != "" {
		c.Provider = v
		c.origins["provider"] = "env NEXUSCODE_PROVIDER"
	}
	if v := os.Getenv("NEXUSCODE_MODEL"); v != "" {
		c.Model = v
		c.origins["model"] = "env NEXUSCODE_MODEL"
	}
	if v := os.Getenv("NEXUSCODE_PERMISSION"); v != "" {
		c.Permission = v
		c.origins["permission"] = "env NEXUSCODE_PERMISSION"
	}
	if v := os.Getenv("NEXUSCODE_MAX_STEPS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			c.MaxSteps = n
			c.origins["max_steps"] = "env NEXUSCODE_MAX_STEPS"
		}
	}
	if os.Getenv("NEXUSCODE_DISABLE_AUTOCOMPACT") == "1" {
		c.Compaction.Enabled = false
		c.origins["compaction.enabled"] = "env NEXUSCODE_DISABLE_AUTOCOMPACT"
	}
}

// validKeys enumerates settable dotted keys with their value types.
var validKeys = map[string]string{
	"provider": "string", "model": "string", "max_steps": "int", "retries": "int", "permission": "mode",
	"reasoning_effort": "effort",
	"git_snapshots":    "bool", "memory_enabled": "bool",
	"compaction.enabled": "bool", "compaction.threshold_chars": "int", "compaction.keep_recent": "int",
	"permissions.disable_always": "bool",
	"sandbox.enabled":            "bool", "sandbox.profile": "string",
	"search.backend": "string", "telemetry.enabled": "bool",
	"permission_rules.allow": "list", "permission_rules.ask": "list", "permission_rules.deny": "list",
	"permissions.protect": "list", "plugin_hubs": "list", "plugin_trust": "list",
	"orchestration.provider": "string", "orchestration.model": "string",
	"orchestration.model_plan": "string", "orchestration.model_review": "string", "orchestration.model_fix": "string",
	"serve.port": "int", "serve.hostname": "string", "serve.cors": "bool", "serve.user": "string", "serve.pass": "string",
}

// ValidKeys returns the settable keys for hint messages.
func ValidKeys() []string {
	keys := make([]string, 0, len(validKeys))
	for k := range validKeys {
		keys = append(keys, k)
	}
	return keys
}

// SetKey sets a dotted key with type validation and enumeration hints (FR-13.5).
// KeyKind reports the value type a dotted config key expects.
func KeyKind(key string) string { return validKeys[key] }

func (c *Config) SetKey(key, value string) error {
	if err := c.setKey(key, value); err != nil {
		return err
	}
	// Config copies must not share mutable provenance.
	if c.origins == nil {
		c.origins = make(map[string]string)
	} else {
		c.origins = maps.Clone(c.origins)
	}
	c.origins[key] = "SetKey"
	return nil
}

func (c *Config) setKey(key, value string) error {
	kind, ok := validKeys[key]
	if !ok {
		return fmt.Errorf("unknown config key %q; valid keys include: %s", key, strings.Join(ValidKeys(), ", "))
	}
	switch kind {
	case "string":
		return setStr(c, key, value)
	case "mode":
		if !ValidModeStr(value) {
			return fmt.Errorf("invalid permission mode %q; valid: %s", value, strings.Join(ValidModes(), ", "))
		}
		return setStr(c, key, value)
	case "int":
		n, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("%s expects an integer, got %q", key, value)
		}
		return setInt(c, key, n)
	case "effort":
		v, err := model.NormalizeEffort(value)
		if err != nil {
			return err
		}
		return setStr(c, key, v)
	case "bool":
		b, err := strconv.ParseBool(value)
		if err != nil {
			return fmt.Errorf("%s expects true|false, got %q", key, value)
		}
		return setBool(c, key, b)
	case "list":
		return setList(c, key, splitList(value))
	}
	return fmt.Errorf("unsupported key %q", key)
}

func splitList(v string) []string {
	var out []string
	for _, s := range strings.Split(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func ValidModes() []string { return permissionModes }

var permissionModes = []string{"default", "acceptEdits", "plan", "auto", "dontAsk", "bypassPermissions"}

func ValidModeStr(s string) bool {
	for _, m := range permissionModes {
		if s == m {
			return true
		}
	}
	return false
}
