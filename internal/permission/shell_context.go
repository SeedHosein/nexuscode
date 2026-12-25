package permission

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ShellContext describes syntax, not authorization or filesystem confinement.
// Paths includes absolute lexical and resolved host operands (not container
// paths). It may be incomplete for unsupported commands. Safe assumes trusted
// standard utilities; Stable concerns exact literal syntax, not future state.
type ShellContext struct {
	Kind   string // host, docker or unknown
	Paths  []string
	Safe   bool
	Detail string
	Stable bool
}

// Accept only whole literal words, optionally quoted to include spaces. Even
// quoted metacharacters are excluded; no escapes, expansions or shell operators.
var shellWord = regexp.MustCompile(`^(?:[a-zA-Z0-9_@+./,:=-]+|'[a-zA-Z0-9_@+./,:= -]+'|"[a-zA-Z0-9_@+./,:= -]+")([ \t]+|$)`)

// AnalyzeShell describes a small subset of POSIX shell invocations without
// running a shell. Unsupported options and unrecognized programs never imply
// safety or stability. Reanalyze against the execution cwd before use.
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
	var words []string
	for rest := strings.TrimLeft(command, " \t"); rest != ""; {
		token := shellWord.FindString(rest)
		if token == "" {
			return c
		}
		words = append(words, strings.Trim(strings.TrimRight(token, " \t"), `'"`))
		rest = rest[len(token):]
	}
	if len(words) == 0 || strings.Contains(words[0], "=") {
		return c
	}
	c.Kind = "host"
	c.Detail = fmt.Sprintf("host cwd=%q", cwd)
	var targets []string
	if words[0] == "docker" {
		c.Kind = "docker"
		c.Detail = fmt.Sprintf("docker cwd=%q", cwd)
		targets = c.dockerOperands(words[1:])
	} else {
		targets, c.Safe, c.Stable = hostOperands(words)
	}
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
			c.Safe, c.Stable = false, false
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

// Only explicitly listed short options without values are understood. Keep
// checking options after operands (GNU option permutation) until a literal --.
func hostOperands(words []string) (paths []string, safe, stable bool) {
	cmd, args := words[0], words[1:]
	flags := ""
	switch cmd {
	case "pwd":
		return []string{"."}, len(args) == 0, len(args) == 0
	case "ls":
		flags = "alAhdtSr1"
	case "cat":
		flags = "nbEsTv"
	case "wc":
		flags = "clmw"
	case "head": // default line count only
	case "touch", "mkdir", "rm", "mv", "cp": // stable literal mutations, never safe
	default:
		return nil, false, false
	}
	options := true
	for _, arg := range args {
		if options && arg == "--" {
			options = false
			continue
		}
		if arg == "-" {
			return nil, false, false
		}
		if options && strings.HasPrefix(arg, "-") {
			if strings.Trim(arg[1:], flags) != "" {
				return nil, false, false
			}
			continue
		}
		paths = append(paths, arg)
	}
	if cmd == "ls" && len(paths) == 0 {
		paths = []string{"."}
	}
	if len(paths) == 0 || (cmd == "cp" || cmd == "mv") && len(paths) < 2 {
		return paths, false, false
	}
	switch cmd {
	case "touch", "mkdir", "rm", "mv", "cp":
		return paths, false, true
	}
	return paths, true, true
}
