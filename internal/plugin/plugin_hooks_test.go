package plugin

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstallHookRollback(t *testing.T) {
	for _, mode := range []string{"hub", "source"} {
		t.Run(mode, func(t *testing.T) {
			hub := hubPlugin(t, "demo", "1", false, "")
			m := managerFor(t, hub)
			src := filepath.Join(hub, "demo")
			if err := os.WriteFile(filepath.Join(src, "plugin.json"), []byte(`{"name":"demo","hooks":{"install":"echo partial > state; exit 7"}}`), 0644); err != nil {
				t.Fatal(err)
			}
			install := func() (string, error) {
				if mode == "source" {
					return m.InstallSource(src)
				}
				return m.Install("demo", "project")
			}
			dst := filepath.Join(m.scopeDirs()[0], "demo")
			if _, err := install(); err == nil {
				t.Error("install ignored failing hook")
			}
			if _, err := os.Lstat(dst); !os.IsNotExist(err) {
				t.Fatalf("failed install left destination: %v", err)
			}
			if err := os.MkdirAll(dst, 0755); err != nil {
				t.Fatal(err)
			}
			if _, err := install(); err == nil {
				t.Error("accepted existing destination")
			}
			if entries, err := os.ReadDir(dst); err != nil || len(entries) != 0 {
				t.Fatalf("changed existing directory: %v %v", entries, err)
			}
		})
	}
}
func TestFailedLifecycleKeepsPlugin(t *testing.T) {
	for _, op := range []string{"update", "remove"} {
		t.Run(op, func(t *testing.T) {
			hub := hubPlugin(t, "demo", "1", false, "")
			m := managerFor(t, hub)
			m.GlobalDir = t.TempDir()
			manifest := filepath.Join(hub, "demo", "plugin.json")
			write := func(body string) {
				t.Helper()
				if err := os.WriteFile(manifest, []byte(body), 0644); err != nil {
					t.Fatal(err)
				}
			}
			write(`{"name":"demo","version":"1","hooks":{"remove":"exit 9","update":"echo changed > state"}}`)
			dir, err := m.Install("demo", "project")
			if err != nil {
				t.Fatal(err)
			}
			state := filepath.Join(dir, "state")
			if err := os.WriteFile(state, []byte("original"), 0644); err != nil {
				t.Fatal(err)
			}
			if op == "update" {
				write(`{"name":"demo","version":"2","hooks":{"install":"exit 8"}}`)
				if updated, err := m.Update("demo"); err == nil || len(updated) != 0 {
					t.Errorf("update = %v, %v", updated, err)
				}
			} else if _, err := m.Remove("demo"); err == nil {
				t.Error("ignored remove failure")
			}
			if p, ok := m.Get("demo"); !ok || p.Manifest.Version != "1" {
				t.Error("lost previous version")
			}
			if data, err := os.ReadFile(state); err != nil || string(data) != "original" {
				t.Errorf("previous state = %q, %v", data, err)
			}
		})
	}
}
func TestInstallBuildsBeforeFirstUse(t *testing.T) {
	hub := hubPlugin(t, "demo", "1", false, "")
	m := managerFor(t, hub)
	for _, cmd := range []string{"false", "true", "cp bin/tool.sh bin/runtime"} {
		if err := os.WriteFile(filepath.Join(hub, "demo", "plugin.json"), []byte(`{"name":"demo","tools":[{"name":"demo","bin":"bin/runtime","build":"`+cmd+`"}]}`), 0644); err != nil {
			t.Fatal(err)
		}
		path, err := m.Install("demo", "project")
		if cmd == "false" || cmd == "true" {
			if err == nil {
				t.Fatal("accepted incomplete runtime")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(path, "bin/runtime")); err != nil {
			t.Fatal(err)
		}
	}
}
