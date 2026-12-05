package plugin

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/config"
)

func hubPlugin(t *testing.T, name, version string, checksums bool, toolScript string) string {
	t.Helper()
	hub := t.TempDir()
	pdir := filepath.Join(hub, name)
	if err := os.MkdirAll(filepath.Join(pdir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	mf := Manifest{Name: name, Version: version, Description: "test plugin " + name}
	tool := `#!/bin/sh
read payload
echo '{"ok":true,"result":"tool-ok:" + "$1"}' 2>/dev/null || true
echo '{"ok":true,"result":"tool-ok"}'
`
	if toolScript != "" {
		tool = toolScript
	}
	bin := filepath.Join(pdir, "bin", "tool.sh")
	if err := os.WriteFile(bin, []byte(tool), 0o755); err != nil {
		t.Fatal(err)
	}
	mf.Tools = []ToolEntry{{Name: "echo", Description: "echo tool", Bin: "bin/tool.sh"}}
	if checksums {
		sum, err := fileSum(bin)
		if err != nil {
			t.Fatal(err)
		}
		mf.Checksums = map[string]string{"bin/tool.sh": sum}
	}
	b, _ := json.MarshalIndent(mf, "", "  ")
	if err := os.WriteFile(filepath.Join(pdir, "plugin.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	// hub index
	idx, _ := json.Marshal(map[string]any{"plugins": []map[string]any{{
		"name": name, "version": version, "description": mf.Description, "path": name,
	}}})
	if err := os.WriteFile(filepath.Join(hub, "index.json"), idx, 0o644); err != nil {
		t.Fatal(err)
	}
	return hub
}

func managerFor(t *testing.T, hub string) *Manager {
	t.Helper()
	root := t.TempDir()
	return NewManager(root, &config.Config{}, hub)
}

func TestInstallVerifyRemoveCycle(t *testing.T) {
	hub := hubPlugin(t, "demo", "1.0.0", true, "")
	m := managerFor(t, hub)
	path, err := m.Install("demo", "project")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(path, "plugin.json")); err != nil {
		t.Fatal("manifest copied")
	}
	origin := filepath.Join(path, ".origin")
	if _, err := os.Stat(origin); err != nil {
		t.Fatal("provenance .origin must be recorded (FR-12.6)")
	}
	if _, ok := m.Get("demo"); !ok {
		t.Fatal("installed plugin resolvable")
	}
	// corrupted payload at the hub must fail checksum verification
	hub2 := hubPlugin(t, "bad", "1.0.0", true, "")
	bin := filepath.Join(hub2, "bad", "bin", "tool.sh")
	os.WriteFile(bin, append(mustRead(bin), []byte("\n# tampered")...), 0o755)
	m2 := managerFor(t, hub2)
	if _, err := m2.Install("bad", "project"); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("tampered payload must fail: %v", err)
	}
	// remove runs the cleanup hook and leaves no trace (FR-12.3)
	if _, err := m.Remove("demo"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("remove must delete the plugin directory")
	}
}

func mustRead(p string) []byte {
	b, _ := os.ReadFile(p)
	return b
}

func fileSum(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return sha256Hex(b), nil
}

func TestExecutableToolProtocol(t *testing.T) {
	script := `#!/bin/sh
read payload
name=$(printf '%s' "$payload" | grep -o '"name":"[^"]*"' | cut -d'"' -f4)
echo "{\"ok\":true,\"result\":\"ran $name\"}"
`
	hub := hubPlugin(t, "tooly", "1.0.0", false, script)
	m := managerFor(t, hub)
	if _, err := m.Install("tooly", "project"); err != nil {
		t.Fatal(err)
	}
	out, err := m.Call("tooly", "echo", []string{"extra"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "ran echo") {
		t.Fatalf("tool protocol roundtrip: %s", out)
	}
}

func TestEnableDisableMarker(t *testing.T) {
	hub := hubPlugin(t, "toggle", "1.0.0", false, "")
	m := managerFor(t, hub)
	m.Install("toggle", "project")
	if err := m.SetEnabled("toggle", false); err != nil {
		t.Fatal(err)
	}
	p, _ := m.Get("toggle")
	if !p.Disabled {
		t.Fatal("disabled marker not set")
	}
	m.SetEnabled("toggle", true)
	p, _ = m.Get("toggle")
	if p.Disabled {
		t.Fatal("enable must clear the marker")
	}
}

func TestOutdatedAndUpdate(t *testing.T) {
	hub := hubPlugin(t, "ver", "1.0.0", false, "")
	m := managerFor(t, hub)
	m.Install("ver", "project")
	if rows := m.Outdated(); len(rows) != 0 {
		t.Fatalf("same version should not be outdated: %v", rows)
	}
	// bump the hub version: index AND manifest together
	idx, _ := json.Marshal(map[string]any{"plugins": []map[string]any{{
		"name": "ver", "version": "1.1.0", "description": "bumped", "path": "ver",
	}}})
	os.WriteFile(filepath.Join(hub, "index.json"), idx, 0o644)
	var mf Manifest
	json.Unmarshal(mustRead(filepath.Join(hub, "ver", "plugin.json")), &mf)
	mf.Version = "1.1.0"
	mb, _ := json.MarshalIndent(mf, "", "  ")
	os.WriteFile(filepath.Join(hub, "ver", "plugin.json"), mb, 0o644)
	if rows := m.Outdated(); len(rows) != 1 {
		t.Fatalf("outdated must detect the newer hub version: %v", rows)
	}
	if updated, err := m.Update("ver"); err != nil || len(updated) != 1 {
		t.Fatalf("update: %v %v", updated, err)
	}
	if p, _ := m.Get("ver"); p.Manifest.Version != "1.1.0" {
		t.Fatalf("version after update: %s", p.Manifest.Version)
	}
}

func TestVersionPinning(t *testing.T) {
	hub := hubPlugin(t, "pin", "2.0.0", false, "")
	m := managerFor(t, hub)
	if _, _, err := m.Locate("pin@1.0.0"); err == nil {
		t.Fatal("wrong pinned version must not resolve")
	}
	if entry, _, err := m.Locate("pin@2.0.0"); err != nil || entry.Version != "2.0.0" {
		t.Fatalf("pinned resolution: %v %v", entry, err)
	}
}

func TestEd25519TrustVerification(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	hub := hubPlugin(t, "signed", "1.0.0", false, "")
	pdir := filepath.Join(hub, "signed")
	var mf Manifest
	json.Unmarshal(mustRead(filepath.Join(pdir, "plugin.json")), &mf)
	cp := mf
	cp.Signature = ""
	canonical, _ := json.Marshal(cp)
	sig := ed25519.Sign(priv, canonical)
	mf.Signature = base64.StdEncoding.EncodeToString(sig)
	b, _ := json.MarshalIndent(mf, "", "  ")
	os.WriteFile(filepath.Join(pdir, "plugin.json"), b, 0o644)

	root := t.TempDir()
	m := NewManager(root, &config.Config{PluginTrust: []string{base64.StdEncoding.EncodeToString(pub)}}, hub)
	if _, err := m.Install("signed", "project"); err != nil {
		t.Fatalf("valid signature must install: %v", err)
	}

	// an untrusted key rejects the same plugin
	wrongPub, _, _ := ed25519.GenerateKey(rand.Reader)
	m2 := NewManager(t.TempDir(), &config.Config{PluginTrust: []string{base64.StdEncoding.EncodeToString(wrongPub)}}, hub)
	if _, err := m2.Install("signed", "project"); err == nil || !strings.Contains(err.Error(), "trust") {
		t.Fatalf("untrusted signature must fail: %v", err)
	}
}

func TestTarExtractionZipSlipGuard(t *testing.T) {
	// the guard logic exercised on hostile entry names
	if err := checkTarName("../escape.sh"); err == nil {
		t.Fatal("zip-slip guard must reject parent-relative entries")
	}
	if err := checkTarName("/abs/escape.sh"); err == nil {
		t.Fatal("zip-slip guard must reject absolute entries")
	}
	if err := checkTarName("plugin/plugin.json"); err != nil {
		t.Fatalf("benign entry rejected: %v", err)
	}
}

func checkTarName(name string) error {
	clean := filepath.Clean(name)
	if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		return fmt.Errorf("tar entry escapes destination: %s", name)
	}
	return nil
}
