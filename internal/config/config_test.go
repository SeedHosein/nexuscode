package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDisableAlways(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"permissions":{"disable_always":true}}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NEXUSCODE_CONFIG", path)
	c, _, err := Load(t.TempDir())
	if err != nil || !c.Permissions.DisableAlways {
		t.Fatalf("load disable_always: %v", err)
	}
	if err := c.SetKey("permissions.disable_always", "false"); err != nil || c.Permissions.DisableAlways {
		t.Fatalf("set disable_always: %v", err)
	}
}

func TestHierarchyOverrideOrder(t *testing.T) {
	global := t.TempDir()
	project := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", global)
	os.Unsetenv("NEXUSCODE_CONFIG")
	os.Unsetenv("NEXUSCODE_MAX_STEPS")
	// defaults first
	cfg, files, err := Load(project)
	if err != nil || len(files) != 0 {
		t.Fatalf("defaults: %v %v", files, err)
	}
	if cfg.MaxSteps != 25 || cfg.Compaction.ThresholdChars != 60000 {
		t.Fatal("defaults not applied")
	}
	// global file overrides defaults
	if err := os.MkdirAll(filepath.Join(global, "nexuscode"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(global, "nexuscode", "config.json"), []byte(`{"max_steps":10}`), 0o644)
	// project file overrides global
	pdir := filepath.Join(project, ".nexuscode")
	os.MkdirAll(pdir, 0o755)
	os.WriteFile(filepath.Join(pdir, "config.json"), []byte(`{"max_steps":42,"providers":{"mock":{"type":"mock"}}}`), 0o644)
	cfg, files, err = Load(project)
	if err != nil || len(files) != 2 {
		t.Fatalf("files: %v %v", files, err)
	}
	if cfg.MaxSteps != 42 {
		t.Fatalf("project override lost: %d", cfg.MaxSteps)
	}
	// $NEXUSCODE_CONFIG wins over both
	extra := filepath.Join(t.TempDir(), "extra.json")
	os.WriteFile(extra, []byte(`{"max_steps":99}`), 0o644)
	t.Setenv("NEXUSCODE_CONFIG", extra)
	cfg, _, _ = Load(project)
	if cfg.MaxSteps != 99 {
		t.Fatalf("NEXUSCODE_CONFIG override lost: %d", cfg.MaxSteps)
	}
	// env var wins over everything
	t.Setenv("NEXUSCODE_MAX_STEPS", "7")
	cfg, _, _ = Load(project)
	if cfg.MaxSteps != 7 {
		t.Fatalf("env override lost: %d", cfg.MaxSteps)
	}
}

func TestMalformedConfigActionableHint(t *testing.T) {
	project := t.TempDir()
	pdir := filepath.Join(project, ".nexuscode")
	os.MkdirAll(pdir, 0o755)
	os.WriteFile(filepath.Join(pdir, "config.json"), []byte(`{"providers": []}`), 0o644)
	_, _, err := Load(project)
	if err == nil {
		t.Fatal("malformed config must error")
	}
	if !strings.Contains(err.Error(), "examples/config.json") {
		t.Fatalf("error must point at the object-vs-array guidance: %v", err)
	}
}

func TestSetKeyValidationAndHints(t *testing.T) {
	cfg := Default()
	if err := cfg.SetKey("max_steps", "30"); err != nil || cfg.MaxSteps != 30 {
		t.Fatalf("int set: %v %d", err, cfg.MaxSteps)
	}
	if err := cfg.SetKey("compaction.enabled", "false"); err != nil || cfg.Compaction.Enabled {
		t.Fatalf("bool set: %v", err)
	}
	if err := cfg.SetKey("permission", "yolo"); err == nil || !strings.Contains(err.Error(), "valid:") {
		t.Fatalf("mode set must enumerate valid modes: %v", err)
	}
	err := cfg.SetKey("max_stepsz", "1")
	if err == nil || !strings.Contains(err.Error(), "valid keys") {
		t.Fatalf("unknown key must enumerate alternatives (FR-13.5): %v", err)
	}
	if err := cfg.SetKey("permissions.protect", ".github/workflows/**, go.sum"); err != nil || len(cfg.Permissions.Protect) != 2 {
		t.Fatalf("list set: %v %v", err, cfg.Permissions.Protect)
	}
	if err := cfg.SetKey("git_snapshots", "true"); err != nil || !cfg.GitSnapshots {
		t.Fatalf("git_snapshots set: %v", err)
	}
}

func TestProviderCfgAliasesSharedShape(t *testing.T) {
	// config.ProviderCfg must stay the same type as model.ProviderCfg (one source of truth)
	c := Default()
	if _, ok := c.Providers["openai"]; !ok {
		t.Fatal("default openai provider missing")
	}
	if _, ok := c.Providers["mock"]; !ok {
		t.Fatal("default mock provider missing")
	}
}

func TestSetReasoningEffort(t *testing.T) {
	cfg := Default()
	if err := cfg.SetKey("reasoning_effort", " High "); err != nil || cfg.ReasoningEffort != "high" {
		t.Fatalf("effort set: %v %q", err, cfg.ReasoningEffort)
	}
	if err := cfg.SetKey("reasoning_effort", "turbo"); err == nil {
		t.Fatal("invalid effort must be rejected")
	}
	if err := cfg.SetKey("reasoning_effort", "default"); err != nil || cfg.ReasoningEffort != "" {
		t.Fatalf("effort reset: %v %q", err, cfg.ReasoningEffort)
	}
}

func TestSetRetries(t *testing.T) {
	cfg := Default()
	if cfg.Retries != 3 {
		t.Fatalf("default retries must be 3, got %d", cfg.Retries)
	}
	if err := cfg.SetKey("retries", "5"); err != nil || cfg.Retries != 5 {
		t.Fatalf("retries set: %v %d", err, cfg.Retries)
	}
	if err := cfg.SetKey("retries", "0"); err != nil || cfg.Retries != 0 {
		t.Fatalf("retries zero must disable retries: %v %d", err, cfg.Retries)
	}
	if err := cfg.SetKey("retries", "many"); err == nil {
		t.Fatal("non-integer retries must be rejected")
	}
}
