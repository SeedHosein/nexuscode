package permission

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ShellContext describes syntax, not authorization or filesystem confinement.
// Paths includes absolute lexical and resolved host operands (not container
// paths). It may be incomplete for unsupported commands. Safe assumes trusted
// standard utilities; Stable concerns exact literal syntax, not future state.
type ShellContext struct {
	Kind      string // host, docker or unknown
	Paths     []string
	Safe      bool
	Detail    string
	Stable    bool
	Recursive bool // a recognized command can walk below its path operands
}

// AnalyzeShell describes a literal POSIX shell invocation without running a
// shell. It understands pipelines/chains of recognized read-only utilities,
// but never expansions, globs, redirections, subshells or unknown options.
// Unsupported syntax never implies safety or stability. Reanalyze against the
// execution cwd before use.
func AnalyzeShell(root, command string) ShellContext {
	// Preserve symlink/.. components until filesystem resolution.
	cwd := root
	var err error
	if !filepath.IsAbs(root) {
		var base string
		base, err = os.Getwd()
		cwd = base + string(filepath.Separator) + root
	}
	c := ShellContext{Kind: "unknown", Detail: fmt.Sprintf("cwd=%q; uncertain shell syntax", cwd)}
	if err != nil || root == "" {
		return c
	}
	toks, ok := lexShell(command)
	if !ok {
		return c
	}
	for _, t := range toks {
		if t.glob {
			return c
		}
	}
	groups, ok := splitShell(toks)
	if !ok {
		return c
	}
	commands := 0
	for _, stages := range groups {
		for range stages {
			commands++
		}
	}
	docker := false
	for _, stages := range groups {
		for _, words := range stages {
			if words[0].text == "docker" {
				docker = true
			}
		}
	}
	if docker {
		if commands != 1 {
			return c // compound Docker invocations remain opaque
		}
		words := tokenTexts(groups[0][0])
		c.Kind = "docker"
		c.Detail = fmt.Sprintf("docker cwd=%q", cwd)
		targets := c.dockerOperands(words[1:])
		seen := make(map[string]bool)
		var detail strings.Builder
		detail.WriteString(c.Detail)
		for _, target := range targets {
			raw := target
			if !filepath.IsAbs(raw) {
				raw = cwd + string(filepath.Separator) + raw
			}
			resolved, ok := resolveShellPath(raw)
			if !ok {
				c.Stable = false
			}
			for _, p := range []string{filepath.Clean(raw), resolved} {
				if p != "" && !seen[p] {
					seen[p] = true
					c.Paths = append(c.Paths, p)
					fmt.Fprintf(&detail, " path=%q", p)
				}
			}
		}
		c.Detail = detail.String()
		return c
	}
	for _, stages := range groups {
		for _, words := range stages {
			if strings.Contains(words[0].text, "=") {
				return c // assignments/prefix syntax remain opaque
			}
		}
	}
	c.Kind = "host"
	c.Detail = fmt.Sprintf("host cwd=%q", cwd)
	seen := make(map[string]bool)
	var detail strings.Builder
	detail.WriteString(c.Detail)
	safeAll, stableAll := true, true
	appendPaths := func(baseCwd string, targets []string) {
		for _, target := range targets {
			raw := target
			if !filepath.IsAbs(raw) {
				raw = baseCwd + string(filepath.Separator) + raw
			}
			resolved, ok := resolveShellPath(raw)
			if !ok {
				safeAll, stableAll = false, false
			}
			for _, p := range []string{filepath.Clean(raw), resolved} {
				if p != "" && !seen[p] {
					seen[p] = true
					c.Paths = append(c.Paths, p)
					fmt.Fprintf(&detail, " path=%q", p)
				}
			}
		}
	}
	for _, stages := range groups {
		for si, words := range stages {
			texts := tokenTexts(words)
			cmd := texts[0]
			if cmd == "cd" {
				if len(stages) > 1 || len(texts) != 2 || texts[1] == "" || texts[1] == "-" {
					safeAll, stableAll = false, false
					continue
				}
				raw := texts[1]
				if !filepath.IsAbs(raw) {
					raw = cwd + string(filepath.Separator) + raw
				}
				appendPaths(cwd, []string{texts[1]})
				st, statErr := os.Stat(raw)
				if statErr != nil || !st.IsDir() {
					safeAll, stableAll = false, false
					continue
				}
				cwd = filepath.Clean(raw)
				continue
			}
			if isRecursiveShellCommand(texts) {
				c.Recursive = true
			}
			targets, safe, stable := hostOperands(texts, si > 0)
			appendPaths(cwd, targets)
			if !safe {
				safeAll = false
			}
			if !stable {
				stableAll = false
			}
		}
	}
	c.Safe = safeAll
	c.Stable = stableAll
	c.Detail = detail.String()
	return c
}

// Resolve before cleaning: link/../file can escape its lexical parent. Keep
// nonexistent suffixes for prospective targets, but fail closed on dangling
// links, permission errors, cycles or excessive missing depth.
func resolveShellPath(raw string) (string, bool) {
	var suffix []string
	for len(suffix) < 64 {
		p, err := filepath.EvalSymlinks(raw)
		if err == nil {
			for i := len(suffix) - 1; i >= 0; i-- {
				p = filepath.Join(p, suffix[i])
			}
			return p, true
		}
		if !os.IsNotExist(err) {
			break
		}
		if _, err := os.Lstat(raw); !os.IsNotExist(err) {
			break
		}
		dir, name := filepath.Split(raw)
		if name == ".." || dir == raw {
			break
		}
		suffix = append(suffix, name)
		raw = strings.TrimSuffix(dir, string(filepath.Separator))
		if raw == "" {
			raw = dir
		}
	}
	return "", false
}
