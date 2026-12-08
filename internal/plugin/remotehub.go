package plugin

// Remote store support (FR-12.10): the official hub normally ships inside a
// repository checkout (plugins/index.json next to the working directory or
// the binary). A binary installed standalone has no local hub, so hub specs
// that name a GitHub repository are materialized once into a local cache —
// the branch tarball is fetched and the plugins/ subtree behaves exactly like
// any on-disk hub. Specs reference repositories or archives, never plugins:
// the core stays plugin-agnostic and the store payload stays in the repo.

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DefaultStoreRepo is the repository whose plugins/ directory serves as the
// official store when no local hub exists. NEXUSCODE_PLUGIN_STORE overrides
// the whole spec (set it to "off" to disable the fallback); NEXUSCODE_REPO
// overrides just the repository.
const DefaultStoreRepo = "SeedHosein/nexuscode"

// storeCacheTTL bounds how long a materialized store copy is reused before
// the archive is fetched again (plugin authors push to the default branch).
const storeCacheTTL = 15 * time.Minute

// officialStoreSpec returns the fallback store spec for installs without a
// local hub, or "" when the fallback is disabled.
func officialStoreSpec() string {
	if v := strings.TrimSpace(os.Getenv("NEXUSCODE_PLUGIN_STORE")); v != "" {
		if strings.EqualFold(v, "off") {
			return ""
		}
		return v
	}
	if v := strings.TrimSpace(os.Getenv("NEXUSCODE_REPO")); v != "" {
		return "github:" + v
	}
	return "github:" + DefaultStoreRepo
}

// storeSpecInfo is a parsed hub spec.
type storeSpecInfo struct {
	tgz    string // local .tar.gz archive path
	url    string // remote .tar.gz archive URL
	key    string // cache key under GlobalDir/store-cache
	pinned bool   // explicit archive: no TTL, re-extract only when missing
}

// parseStoreSpec normalizes a hub spec. Supported forms:
//
//	local directory (existing behavior — checked first by the caller)
//	local archive:    /path/to/store.tar.gz
//	remote archive:   https://…/store.tar.gz
//	github shorthand: github:owner/repo | owner/repo | https://github.com/owner/repo[.git]
//
// Every repo/URL form accepts an optional @ref suffix pinning a branch or
// tag (default: main).
func parseStoreSpec(spec string) (storeSpecInfo, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return storeSpecInfo{}, fmt.Errorf("empty hub spec")
	}
	ref := ""
	if i := strings.LastIndexByte(spec, '@'); i > 0 {
		ref, spec = spec[i+1:], spec[:i]
	}
	if ref == "" {
		ref = "main"
	}
	switch {
	case strings.HasPrefix(spec, "github:"):
		return repoSpec(strings.TrimPrefix(spec, "github:"), ref)
	case strings.HasPrefix(spec, "https://github.com/"), strings.HasPrefix(spec, "http://github.com/"):
		slug := strings.TrimPrefix(spec, "https://github.com/")
		slug = strings.TrimPrefix(slug, "http://github.com/")
		return repoSpec(strings.TrimSuffix(slug, ".git"), ref)
	case strings.HasPrefix(spec, "http://"), strings.HasPrefix(spec, "https://"):
		if !strings.HasSuffix(spec, ".tar.gz") {
			return storeSpecInfo{}, fmt.Errorf("hub spec %q: remote stores must be GitHub repos or .tar.gz archives", spec)
		}
		return storeSpecInfo{url: spec, key: "url-" + shortHash(spec), pinned: true}, nil
	case strings.HasSuffix(spec, ".tar.gz"):
		return storeSpecInfo{tgz: spec, key: "file-" + shortHash(spec), pinned: true}, nil
	default:
		return repoSpec(spec, ref)
	}
}

func repoSpec(slug, ref string) (storeSpecInfo, error) {
	slug = strings.TrimSuffix(strings.TrimSpace(slug), ".git")
	parts := strings.Split(slug, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" ||
		strings.ContainsAny(slug, ":@ \t") || strings.Contains(slug, "//") {
		return storeSpecInfo{}, fmt.Errorf("hub spec %q: expected owner/repo", slug)
	}
	return storeSpecInfo{
		url: "https://github.com/" + slug + "/archive/refs/heads/" + ref + ".tar.gz",
		key: parts[0] + "_" + parts[1] + "_" + sanitizeRef(ref),
	}, nil
}

func sanitizeRef(ref string) string {
	r := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			return r
		}
		return '_'
	}, ref)
	if r == "" || r == "." || r == ".." {
		return "main"
	}
	return r
}

// shortHash gives a stable short cache key for URL/file specs (FNV-1a).
func shortHash(s string) string {
	const hexd = "0123456789abcdef"
	var h uint64 = 14695981039346656037
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	out := make([]byte, 0, 12)
	for i := 0; i < 12; i++ {
		out = append(out, hexd[h&0xF])
		h >>= 4
	}
	return string(out)
}

// pluginsRoot locates the store inside a materialized archive: either
// <extract>/plugins or <extract>/<tarball-top>/plugins.
func pluginsRoot(extractDir string) (string, error) {
	if st, err := os.Stat(filepath.Join(extractDir, "plugins", "index.json")); err == nil && !st.IsDir() {
		return filepath.Join(extractDir, "plugins"), nil
	}
	matches, _ := filepath.Glob(filepath.Join(extractDir, "*", "plugins"))
	for _, cand := range matches {
		if st, err := os.Stat(filepath.Join(cand, "index.json")); err == nil && !st.IsDir() {
			return cand, nil
		}
	}
	return "", fmt.Errorf("materialized archive has no plugins/index.json store")
}

var storeClient = &http.Client{Timeout: 120 * time.Second}

// fetchArchive downloads url to dst atomically over a bounded client.
func fetchArchive(url, dst string) error {
	resp, err := storeClient.Get(url) //nolint:gosec — store URLs resolve from operator/config-provided specs
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d fetching %s", resp.StatusCode, url)
	}
	f, err := os.CreateTemp(filepath.Dir(dst), ".fetch-")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, cErr := io.Copy(f, io.LimitReader(resp.Body, 256<<20))
	if cErr == nil {
		cErr = f.Sync()
	}
	f.Close()
	if cErr != nil {
		os.Remove(tmp)
		return cErr
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// copyLocal copies a local archive into the cache, preserving its mtime so
// pinned/file specs keep stable freshness semantics.
func copyLocal(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err = io.Copy(out, io.LimitReader(in, 256<<20)); err != nil {
		return err
	}
	if st, err := os.Stat(src); err == nil {
		_ = os.Chtimes(dst, st.ModTime(), st.ModTime())
	}
	return out.Sync()
}

// extractStore unpacks an archive into dest and returns the plugins root.
func extractStore(archive, dest string) (string, error) {
	tmp := dest + ".extracting"
	_ = os.RemoveAll(tmp)
	if err := extractTarGz(archive, tmp); err != nil {
		_ = os.RemoveAll(tmp)
		return "", err
	}
	if _, err := pluginsRoot(tmp); err != nil {
		_ = os.RemoveAll(tmp)
		return "", err
	}
	_ = os.RemoveAll(dest)
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.RemoveAll(tmp)
		return "", fmt.Errorf("store cache rename failed: %w", err)
	}
	return pluginsRoot(dest)
}

// Materialize resolves any hub spec into a local directory that contains
// index.json. Local directories pass through untouched; archives are cached
// under GlobalDir/store-cache/<key>.
func (m *Manager) Materialize(spec string) (string, error) {
	info, err := parseStoreSpec(spec)
	if err != nil {
		return "", err
	}
	cache := filepath.Join(m.GlobalDir, "store-cache", info.key)
	archive := cache + ".tar.gz"
	if root, ok := cachedStoreRoot(cache, archive, info); ok {
		return root, nil
	}
	if err := os.MkdirAll(filepath.Dir(archive), 0o755); err != nil {
		return "", err
	}
	switch {
	case info.url != "":
		if err := fetchArchive(info.url, archive); err != nil {
			// branch pins may 404 once the ref becomes a tag: retry as tag
			if !info.pinned && strings.Contains(info.url, "/refs/heads/") {
				if err2 := fetchArchive(strings.Replace(info.url, "/refs/heads/", "/refs/tags/", 1), archive); err2 == nil {
					break
				}
			}
			return "", err
		}
	case info.tgz != "":
		if _, err := os.Stat(info.tgz); err != nil {
			return "", fmt.Errorf("store archive missing: %w", err)
		}
		if err := copyLocal(info.tgz, archive); err != nil {
			return "", err
		}
	}
	return extractStore(archive, cache)
}

// cachedStoreRoot reports a usable materialized store: explicitly pinned
// archives are reused until deleted; repo branches honor the TTL.
func cachedStoreRoot(cache, archive string, info storeSpecInfo) (string, bool) {
	root, err := pluginsRoot(cache)
	if err != nil {
		return "", false
	}
	if info.pinned {
		return root, true
	}
	st, err := os.Stat(archive)
	if err != nil || time.Since(st.ModTime()) > storeCacheTTL {
		return "", false
	}
	return root, true
}

// hubDirs materializes every configured hub spec into a local directory.
// Failed specs are skipped and recorded so Locate can explain the miss.
// Results (including failures) are cached for the process lifetime; a fresh
// process retries.
func (m *Manager) hubDirs() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.matCache == nil {
		m.matCache = map[string]string{}
		m.hubErrs = map[string]error{}
	}
	out := make([]string, 0, len(m.Hubs))
	for _, spec := range m.Hubs {
		if dir, ok := m.matCache[spec]; ok {
			if dir != "" {
				out = append(out, dir)
			}
			continue
		}
		if st, err := os.Stat(filepath.Join(filepath.FromSlash(spec), "index.json")); err == nil && !st.IsDir() {
			m.matCache[spec] = spec
			out = append(out, spec)
			continue
		}
		dir, err := m.Materialize(spec)
		if err != nil {
			m.matCache[spec] = ""
			m.hubErrs[spec] = err
			continue
		}
		m.matCache[spec] = dir
		out = append(out, dir)
	}
	return out
}

// hubHint renders the first store failure for error messages.
func (m *Manager) hubHint() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, err := range m.hubErrs {
		if err != nil {
			return " (store fetch failed: " + err.Error() + ")"
		}
	}
	return ""
}
