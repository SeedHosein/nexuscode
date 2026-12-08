package plugin

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SeedHosein/nexuscode/internal/config"
)

func TestParseStoreSpec(t *testing.T) {
	cases := []struct {
		in     string
		url    string
		key    string
		tgz    string
		pinned bool
		err    bool
	}{
		{in: "github:owner/repo", url: "https://github.com/owner/repo/archive/refs/heads/main.tar.gz", key: "owner_repo_main"},
		{in: "github:owner/repo@v1.2", url: "https://github.com/owner/repo/archive/refs/heads/v1.2.tar.gz", key: "owner_repo_v1.2"},
		{in: "owner/repo", url: "https://github.com/owner/repo/archive/refs/heads/main.tar.gz", key: "owner_repo_main"},
		{in: "https://github.com/owner/repo.git@dev", url: "https://github.com/owner/repo/archive/refs/heads/dev.tar.gz", key: "owner_repo_dev"},
		{in: "https://example.com/store.tar.gz", key: "url-", pinned: true},
		{in: "https://example.com/store", err: true},
		{in: "/tmp/store.tar.gz", tgz: "/tmp/store.tar.gz", pinned: true},
		{in: "owner/repo/extra", err: true},
		{in: "", err: true},
	}
	for _, c := range cases {
		got, err := parseStoreSpec(c.in)
		if c.err {
			if err == nil {
				t.Fatalf("parseStoreSpec(%q) = %+v, want error", c.in, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("parseStoreSpec(%q) failed: %v", c.in, err)
		}
		if c.url != "" && got.url != c.url {
			t.Errorf("parseStoreSpec(%q).url = %q, want %q", c.in, got.url, c.url)
		}
		if c.tgz != "" && got.tgz != c.tgz {
			t.Errorf("parseStoreSpec(%q).tgz = %q, want %q", c.in, got.tgz, c.tgz)
		}
		if c.pinned != got.pinned {
			t.Errorf("parseStoreSpec(%q).pinned = %v, want %v", c.in, got.pinned, c.pinned)
		}
		if c.key != "" && !strings.HasPrefix(got.key, c.key) {
			t.Errorf("parseStoreSpec(%q).key = %q, want prefix %q", c.in, got.key, c.key)
		}
	}
}

func TestSanitizeRef(t *testing.T) {
	if sanitizeRef("release/1.0") != "release_1.0" {
		t.Fatalf("slash refs must sanitize: %q", sanitizeRef("release/1.0"))
	}
	if sanitizeRef("..") != "main" {
		t.Fatalf("path-traversal refs must fall back to main")
	}
}

// writeStoreTarball builds a store archive: <top>/plugins/index.json plus one
// plugin with a tool binary.
func writeStoreTarball(t *testing.T, dest string) {
	t.Helper()
	f, err := os.Create(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	add := func(name, body string, mode int64) {
		hdr := &tar.Header{Name: name, Mode: mode, Size: int64(len(body))}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	manifest := `{"name":"store-demo","version":"9.9.9","description":"archive fixture","tools":[{"name":"ping","bin":"bin/ping.sh"}]}`
	add("fixture-main/plugins/index.json", `{"plugins":[{"name":"store-demo","version":"9.9.9","description":"archive fixture","path":"store-demo"}]}`, 0o644)
	add("fixture-main/plugins/store-demo/plugin.json", manifest, 0o644)
	add("fixture-main/plugins/store-demo/bin/ping.sh", "#!/bin/sh\nprintf '{\"ok\":true,\"result\":\"pong\"}\\n'\n", 0o755)
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestMaterializeFromLocalArchiveAndInstall(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "xdg")) // GlobalDir cache sandbox
	archive := filepath.Join(tmp, "fixture.tar.gz")
	writeStoreTarball(t, archive)

	m := NewManager(filepath.Join(tmp, "ws"), &config.Config{}, "")
	if len(m.Hubs) == 0 || !strings.HasPrefix(m.Hubs[0], "github:") {
		t.Fatalf("no local hub: manager must fall back to the official store spec, hubs=%v", m.Hubs)
	}
	// redirect the fallback to the local fixture archive instead of the network
	m.Hubs = []string{archive}

	entries, hub := m.Search("store-demo", "", false)
	if len(entries) != 1 || hub == "" {
		t.Fatalf("search through materialized archive failed: entries=%v hub=%q", entries, hub)
	}
	dst, err := m.Install("store-demo", "project")
	if err != nil {
		t.Fatalf("install through materialized archive failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "bin", "ping.sh")); err != nil {
		t.Fatalf("payload missing after install: %v", err)
	}
	if p, ok := m.Get("store-demo"); !ok || p.Manifest.Version != "9.9.9" {
		t.Fatalf("installed manifest wrong: %+v ok=%v", p.Manifest, ok)
	}
	// the cache must survive: a second materialization reuses the extracted tree
	again, err := m.Materialize(archive)
	if err != nil || again != hub {
		t.Fatalf("pinned archive cache broken: %v != %v (%v)", again, hub, err)
	}
}

func TestLocateExplainsStoreFailure(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "xdg"))
	m := NewManager(filepath.Join(tmp, "ws"), &config.Config{}, "")
	m.Hubs = []string{filepath.Join(tmp, "missing.tar.gz")}
	_, _, err := m.Locate("anything")
	if err == nil || !strings.Contains(err.Error(), "store fetch failed") {
		t.Fatalf("Locate must explain store failures, got: %v", err)
	}
}

func TestOfficialStoreSpecEnv(t *testing.T) {
	t.Setenv("NEXUSCODE_PLUGIN_STORE", "")
	t.Setenv("NEXUSCODE_REPO", "someone/else")
	if got := officialStoreSpec(); got != "github:someone/else" {
		t.Fatalf("NEXUSCODE_REPO override broken: %q", got)
	}
	t.Setenv("NEXUSCODE_PLUGIN_STORE", "off")
	if got := officialStoreSpec(); got != "" {
		t.Fatalf("NEXUSCODE_PLUGIN_STORE=off must disable the fallback, got %q", got)
	}
}
