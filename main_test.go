package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.6.0", "1.7.0", -1},
		{"1.7.0", "1.6.9", 1},
		{"1.7.0", "v1.7.0", 0},
		{"2.0.0", "1.9.9", 1},
		{"1.10.0", "1.9.0", 1},
		{"1.7", "1.7.0", 0},
		{"1.7.1", "1.7.1", 0},
	}
	for _, c := range cases {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Errorf("compareVersions(%s, %s) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestUpdateAssetName(t *testing.T) {
	cases := []struct {
		goos, goarch, want string
	}{
		{"linux", "amd64", "nexuscode-v1.7.0-linux-amd64"},
		{"linux", "arm64", "nexuscode-v1.7.0-linux-arm64"},
		{"linux", "arm", "nexuscode-v1.7.0-linux-arm7"},
		{"darwin", "arm64", "nexuscode-v1.7.0-darwin-arm64"},
		{"windows", "amd64", "nexuscode-v1.7.0-windows-amd64.exe"},
		{"freebsd", "amd64", "nexuscode-v1.7.0-freebsd-amd64"},
	}
	for _, c := range cases {
		if got := updateAssetName("v1.7.0", c.goos, c.goarch); got != c.want {
			t.Errorf("updateAssetName(%s/%s) = %q, want %q", c.goos, c.goarch, got, c.want)
		}
	}
	if runtime.GOOS == "windows" {
		_ = os.Remove(filepath.Join(os.TempDir(), "nexuscode-update-test"))
	}
}

func TestFindAsset(t *testing.T) {
	assets := []ghAsset{{Name: "SHA256SUMS"}, {Name: "nexuscode-v1.7.0-linux-amd64"}}
	if a, ok := findAsset(assets, "nexuscode-v1.7.0-linux-amd64"); !ok || a.Name == "" {
		t.Fatal("asset not found")
	}
	if _, ok := findAsset(assets, "missing"); ok {
		t.Fatal("missing asset reported found")
	}
}

func TestReplaceBinary(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "nexuscode")
	if err := os.WriteFile(bin, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "new")
	if err := os.WriteFile(src, []byte("new"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := replaceBinary(src, bin); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(bin)
	if err != nil || string(b) != "new" {
		t.Fatalf("binary not replaced: %q err=%v", b, err)
	}
	st, err := os.Stat(bin)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode()&0o100 == 0 {
		t.Fatal("exec bit lost in replace")
	}
}
