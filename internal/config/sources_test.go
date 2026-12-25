package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSourcesLayers(t *testing.T) {
	t.Setenv("NEXUSCODE_DATA_DIR", t.TempDir())
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_API_KEY_FILE", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	global := filepath.Join(GlobalDir(), "config.json")
	project := filepath.Join(root, ".nexuscode", "config.json")
	extra := filepath.Join(root, "extra.json")
	for path, body := range map[string]string{
		global:  `{"max_steps":25,"compaction":{"keep_recent":9},"providers":{"a":{"api_key":"secret-key"}},"model":"secret-model"}`,
		project: `{"max_steps":25,"compaction":{"enabled":false},"providers":{"b":{}},"serve":{"pass":"secret-pass"}}`,
		extra:   `{"max_steps":null,"serve":{"port":0},"unknown-secret":true,"search":{"headers":{"Authorization":"secret-header"}}}`,
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("NEXUSCODE_CONFIG", extra)
	t.Setenv("NEXUSCODE_MAX_STEPS", "-1")
	t.Setenv("NEXUSCODE_PROVIDER", "secret-provider")
	t.Setenv("NEXUSCODE_MODEL", "secret-env")
	t.Setenv("NEXUSCODE_PERMISSION", "plan")
	t.Setenv("NEXUSCODE_DISABLE_AUTOCOMPACT", "1")
	c, _, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("NEXUSCODE_MAX_STEPS", "7")
	got := c.Sources()
	if strings.Contains(got, "secret") || got != c.Sources() {
		t.Fatal("values leaked or report unstable")
	}
	for _, want := range []string{
		"global config: " + global + "\nproject config: " + project + "\nNEXUSCODE_CONFIG: " + extra,
		"max_steps: " + project, "compaction.keep_recent: " + global, "compaction.threshold_chars: default",
		"providers.a: " + global, "providers.b: " + project, "providers.openai: default",
		"serve.pass: " + project, "serve.port: " + extra, "search.headers.Authorization: " + extra,
		"provider: env NEXUSCODE_PROVIDER", "model: env NEXUSCODE_MODEL", "permission: env NEXUSCODE_PERMISSION",
		"compaction.enabled: env NEXUSCODE_DISABLE_AUTOCOMPACT",
		"providers.openai destination: https://api.openai.com", "providers.b destination source: transport default", "Credential sources (values hidden):", "providers.openai credential: missing (resolver: OPENAI_API_KEY)",
	} {
		if !strings.Contains(got, "\n"+want+"\n") {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	if b, err := json.Marshal(c); err != nil || strings.Contains(string(b), extra) {
		t.Fatal("provenance must stay out of config JSON")
	}
	c, _, err = Load(root)
	if err != nil || !strings.Contains(c.Sources(), "max_steps: env NEXUSCODE_MAX_STEPS") {
		t.Fatalf("valid env override missing: %v", err)
	}
}
func TestCredentialSourcesNeverExposeValues(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sentinel-env-value")
	t.Setenv("OPENAI_API_KEY_FILE", "")
	t.Setenv("NEXUSCODE_DATA_DIR", t.TempDir())
	got := credentialSource("OPENAI_API_KEY")
	if got != "environment OPENAI_API_KEY" || strings.Contains(got, "sentinel") {
		t.Fatalf("environment source: %q", got)
	}

	file := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(file, []byte("sentinel-file-value\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_API_KEY_FILE", file)
	got = credentialSource("OPENAI_API_KEY")
	if got != "file OPENAI_API_KEY_FILE" || strings.Contains(got, "sentinel") {
		t.Fatalf("file source: %q", got)
	}

	t.Setenv("OPENAI_API_KEY_FILE", "")
	data := filepath.Join(t.TempDir(), "data")
	t.Setenv("NEXUSCODE_DATA_DIR", data)
	if err := os.MkdirAll(data, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "credentials.json"), []byte(`{"OPENAI_API_KEY":"sentinel-store-value"}`), 0600); err != nil {
		t.Fatal(err)
	}
	got = credentialSource("OPENAI_API_KEY")
	if !strings.HasPrefix(got, "credential store ") || strings.Contains(got, "sentinel") {
		t.Fatalf("store source: %q", got)
	}
}

func TestSourcesDefaultsAndSetKey(t *testing.T) {
	c := Default()
	before := c.Sources()
	for _, k := range ValidKeys() {
		if !strings.Contains(before, "\n"+k+": default\n") {
			t.Errorf("missing default for %s", k)
		}
	}
	if err := c.SetKey("serve.port", "bad"); err == nil || c.Sources() != before {
		t.Fatal("invalid set changed provenance")
	}
	if err := c.SetKey("serve.pass", "secret"); err != nil || !strings.Contains(c.Sources(), "serve.pass: SetKey\n") || strings.Contains(c.Sources(), "secret") {
		t.Fatal("successful set should report only SetKey")
	}
}
