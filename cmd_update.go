package main

// nexuscode update — self-update from GitHub Releases (FR-13.9).
//
// Downloads the latest (or --force current) release asset for this platform,
// verifies its SHA256 against the published SHA256SUMS, atomically replaces
// the running binary, and then refreshes every installable internal so the
// whole installation moves together:
//   - web/GUI UI assets (installui web/gui) are re-written from the new
//     binary's embedded assets when they are installed here
//   - hub-installed plugins with a registered origin are updated when stale
//
// The running process keeps executing the old image; new launches pick up the
// new binary. Ctrl+C is honored while the agent works, so a long update can
// be aborted like any other agent turn.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/SeedHosein/nexuscode/internal/app"
	"github.com/SeedHosein/nexuscode/internal/ui"
)

const updateRepoDefault = "SeedHosein/nexuscode"

type ghAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

type ghRelease struct {
	TagName string    `json:"tag_name"`
	Name    string    `json:"name"`
	HTMLURL string    `json:"html_url"`
	Assets  []ghAsset `json:"assets"`
}

func cmdUpdate(args []string) int {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	check := fs.Bool("check", false, "only report whether a newer release exists")
	yes := fs.Bool("yes", false, "do not ask for confirmation (non-interactive)")
	force := fs.Bool("force", false, "reinstall even when already up to date")
	noExtras := fs.Bool("binary-only", false, "replace the binary only — skip UI assets and plugin refresh")
	if err := fs.Parse(args); err != nil {
		return fail(err)
	}
	repo := updateRepoDefault
	if r := os.Getenv("NEXUSCODE_REPO"); r != "" {
		repo = r
	}
	fmt.Printf("nexuscode %s (%s/%s) — checking %s releases\n", app.Version, runtime.GOOS, runtime.GOARCH, repo)

	rel, err := fetchLatestRelease(repo)
	if err != nil {
		// the API is rate-limited per IP — fall back to the tag resolved from
		// the releases/latest redirect and direct download URLs
		tag, terr := resolveLatestTag(repo)
		if terr != nil {
			return fail(fmt.Errorf("could not read the latest release: %w (api: %v)", terr, err))
		}
		rel = &ghRelease{TagName: tag, HTMLURL: "https://github.com/" + repo + "/releases/tag/" + tag}
	}
	latest := strings.TrimPrefix(rel.TagName, "v")
	cmp := compareVersions(app.Version, latest)
	if cmp == 0 && !*force {
		fmt.Printf("nexuscode is up to date (%s)\n", app.Version)
		return 0
	}
	if cmp > 0 && !*force {
		fmt.Printf("this build (%s) is newer than the latest release (%s) — nothing to do\n", app.Version, latest)
		return 0
	}
	if *check {
		if cmp < 0 {
			fmt.Printf("update available: %s → %s\n%s\n", app.Version, latest, rel.HTMLURL)
		} else {
			fmt.Printf("already at the latest release (%s)\n", app.Version)
		}
		return 0
	}
	if cmp < 0 || *force {
		fmt.Printf("updating %s → %s\n", app.Version, latest)
	}
	if !*yes && !confirmTTY("proceed with the update?") {
		fmt.Println("update cancelled")
		return 0
	}

	assetName := updateAssetName(rel.TagName, runtime.GOOS, runtime.GOARCH)
	asset, ok := findAsset(rel.Assets, assetName)
	if !ok {
		// API-less path: build the canonical download URL for the release tag
		asset = ghAsset{
			Name: assetName,
			URL:  fmt.Sprintf("https://github.com/%s/releases/download/%s/%s", repo, rel.TagName, assetName),
		}
	}

	bin, err := os.Executable()
	if err != nil {
		return fail(err)
	}
	if resolved, err := filepath.EvalSymlinks(bin); err == nil {
		bin = resolved
	}
	dir := filepath.Dir(bin)
	tmp := filepath.Join(dir, fmt.Sprintf(".nexuscode-update-%d", os.Getpid()))
	defer os.Remove(tmp)

	fmt.Printf("downloading %s (%s)…\n", asset.Name, orHuman(asset.Size))
	if err := downloadTo(asset.URL, tmp); err != nil {
		return fail(fmt.Errorf("download failed: %w", err))
	}
	sumsURL := ""
	if sums, ok := findAsset(rel.Assets, "SHA256SUMS"); ok {
		sumsURL = sums.URL
	}
	if sumsURL == "" {
		sumsURL = fmt.Sprintf("https://github.com/%s/releases/download/%s/SHA256SUMS", repo, rel.TagName)
	}
	if err := verifySHA256(tmp, asset.Name, sumsURL); err != nil {
		if strings.Contains(err.Error(), "not listed") || strings.Contains(err.Error(), "404") || strings.Contains(err.Error(), "no such host") {
			fmt.Println("⚠ could not verify checksum:", err)
		} else {
			return fail(fmt.Errorf("checksum verification failed: %w", err))
		}
	} else {
		fmt.Println("sha256 verified ✓")
	}

	if err := replaceBinary(tmp, bin); err != nil {
		return fail(fmt.Errorf("could not replace %s: %w", bin, err))
	}
	fmt.Printf("binary replaced: %s\n", bin)

	if !*noExtras {
		refreshInternalInstallables(latest)
	}
	fmt.Printf("nexuscode updated to %s — restart running sessions to use the new binary\n", latest)
	return 0
}

// refreshInternalInstallables brings every installed internal up to the new
// version: UI assets (web/GUI) are re-written from the new binary's embedded
// assets, and hub plugins with a registered origin are updated when stale.
func refreshInternalInstallables(version string) {
	if a, err := loadApp(); err == nil {
		m := uiManager(a)
		for _, kind := range []ui.Kind{ui.Web, ui.GUI} {
			if _, ok := m.State(kind); !ok {
				continue
			}
			if in, err := m.Install(kind); err == nil {
				fmt.Printf("refreshed %s UI assets → v%s (%s)\n", kind, version, in.Entry)
			} else {
				fmt.Printf("⚠ %s UI refresh failed: %v\n", kind, err)
			}
		}
		outdated := a.Plugins.Outdated()
		if len(outdated) > 0 {
			fmt.Printf("updating %d outdated plugin(s)…\n", len(outdated))
			for _, name := range outdated {
				if lines, err := a.Plugins.Update(name); err != nil {
					fmt.Printf("⚠ plugin %s: %v\n", name, err)
				} else {
					for _, l := range lines {
						fmt.Printf("  plugin %s: %s\n", name, l)
					}
				}
			}
		}
	} else {
		fmt.Printf("⚠ skipping UI/plugin refresh (no project here: %v)\n", err)
	}
}

// replaceBinary moves the downloaded file over the running executable. On
// unix a rename over a running binary is allowed; on Windows the running
// image cannot be overwritten, so the old file is renamed aside first.
func replaceBinary(src, bin string) error {
	if runtime.GOOS == "windows" {
		old := bin + ".old"
		_ = os.Remove(old)
		if err := os.Rename(bin, old); err != nil {
			return err
		}
		if err := os.Rename(src, bin); err != nil {
			_ = os.Rename(old, bin) // put the working binary back
			return err
		}
		_ = os.Remove(old)
		return nil
	}
	mode, err := os.Stat(bin)
	if err != nil {
		return err
	}
	if err := os.Chmod(src, mode.Mode()); err != nil {
		return err
	}
	return os.Rename(src, bin)
}

func updateAssetName(tag, goos, goarch string) string {
	name := "nexuscode-" + tag + "-" + goos + "-" + goarch
	if goos == "linux" && goarch == "arm" {
		name += "7" // releases build linux/arm with GOARM=7
	}
	if goos == "windows" {
		name += ".exe"
	}
	return name
}

func findAsset(assets []ghAsset, name string) (ghAsset, bool) {
	for _, a := range assets {
		if a.Name == name {
			return a, true
		}
	}
	return ghAsset{}, false
}

func fetchLatestRelease(repo string) (*ghRelease, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	req, err := http.NewRequest(http.MethodGet, "https://api.github.com/repos/"+repo+"/releases/latest", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned %s", resp.Status)
	}
	var rel ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, err
	}
	if rel.TagName == "" {
		return nil, fmt.Errorf("release payload has no tag")
	}
	return &rel, nil
}

// resolveLatestTag reads the latest release tag without the rate-limited API:
// github.com/<repo>/releases/latest redirects to …/releases/tag/<tag>.
func resolveLatestTag(repo string) (string, error) {
	client := &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Get("https://github.com/" + repo + "/releases/latest")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	loc := resp.Header.Get("Location")
	if loc == "" {
		return "", fmt.Errorf("no redirect from %s releases/latest (status %s)", repo, resp.Status)
	}
	tag := path.Base(strings.TrimSuffix(loc, "/"))
	if !strings.HasPrefix(tag, "v") {
		return "", fmt.Errorf("unexpected redirect target %q", loc)
	}
	return tag, nil
}

func orHuman(n int64) string {
	if n <= 0 {
		return "size unknown"
	}
	return humanSize(n)
}

func downloadTo(url, dst string) error {
	client := &http.Client{Timeout: 15 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s returned %s", url, resp.Status)
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer f.Close()
	n, err := io.Copy(f, resp.Body)
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("downloaded file is empty")
	}
	return nil
}

// verifySHA256 checks the downloaded file against the release's SHA256SUMS.
func verifySHA256(path, assetName, sumsURL string) error {
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Get(sumsURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	want := ""
	for _, line := range strings.Split(string(body), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[1] == assetName {
			want = fields[0]
		}
	}
	if want == "" {
		return fmt.Errorf("%s not listed in SHA256SUMS", assetName)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if got != want {
		return fmt.Errorf("sha256 mismatch: got %s want %s", got[:12]+"…", want[:12]+"…")
	}
	return nil
}

// compareVersions orders dotted numeric versions: -1 when a < b, 0 when
// equal, 1 when a > b. Non-numeric segments compare as strings.
func compareVersions(a, b string) int {
	as := strings.Split(strings.TrimPrefix(a, "v"), ".")
	bs := strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := 0; i < len(as) || i < len(bs); i++ {
		av, bv := "0", "0"
		if i < len(as) {
			av = as[i]
		}
		if i < len(bs) {
			bv = bs[i]
		}
		an, aok := parseIntStr(av)
		bn, bok := parseIntStr(bv)
		if aok && bok {
			if an < bn {
				return -1
			}
			if an > bn {
				return 1
			}
			continue
		}
		if av != bv {
			if av < bv {
				return -1
			}
			return 1
		}
	}
	return 0
}

func parseIntStr(s string) (int, bool) {
	n := 0
	if s == "" {
		return 0, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
		n = n*10 + int(r-'0')
	}
	return n, true
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GiB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

// confirmTTY asks a y/N question when stdin is a terminal; non-interactive
// callers must pass --yes instead.
func confirmTTY(question string) bool {
	st, err := os.Stdin.Stat()
	if err != nil || st.Mode()&os.ModeCharDevice == 0 {
		fmt.Println("non-interactive shell — pass --yes to skip the prompt")
		return false
	}
	fmt.Printf("%s [y/N] ", question)
	var answer string
	fmt.Scanln(&answer)
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes"
}
