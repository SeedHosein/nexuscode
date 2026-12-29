package permission

import (
	"fmt"
	"regexp"
	"strings"
)

var shellContainer = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

// dockerOperands handles direct exec and a display-only subset of run. Never
// infer option arity for unknown flags or treat container paths as host paths.
func (c *ShellContext) dockerOperands(args []string) (paths []string) {
	if len(args) == 0 || (args[0] != "exec" && args[0] != "run") {
		return nil
	}
	op := args[0]
	c.Detail += " " + op
	args = args[1:]
	workdir := ""
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		flag, value, inline := strings.Cut(args[0], "=")
		args = args[1:]
		switch flag {
		case "-i", "-t", "-it", "-ti", "--interactive", "--tty":
			if inline {
				return paths
			}
			continue
		case "--rm", "-d", "--detach":
			if inline || op != "run" {
				return paths
			}
			continue
		case "-w", "--workdir", "-u", "--user":
		case "-v", "--volume", "--mount", "--name":
			if op != "run" {
				return paths
			}
		default:
			return paths
		}
		if !inline {
			if len(args) == 0 {
				return paths
			}
			value, args = args[0], args[1:]
		}
		if value == "" || strings.HasPrefix(value, "-") {
			return paths
		}
		switch flag {
		case "-w", "--workdir":
			if workdir != "" || !strings.HasPrefix(value, "/") {
				return paths
			}
			workdir = value
		case "-v", "--volume", "--mount":
			c.Detail += fmt.Sprintf(" mount=%q", value)
			if source := shellBindSource(flag, value); source != "" {
				paths = append(paths, source)
			}
		default:
			c.Detail += fmt.Sprintf(" %s=%q", flag, value)
		}
	}
	if workdir == "" {
		workdir = "(container default)"
	}
	c.Detail += fmt.Sprintf(" workdir=%q", workdir)
	if len(args) == 0 {
		return paths
	}
	if op == "run" {
		c.Detail += fmt.Sprintf(" image=%q", args[0])
		return paths
	}
	c.Detail += fmt.Sprintf(" container=%q", args[0])
	if len(args) > 1 && shellContainer.MatchString(args[0]) {
		_, _, c.Stable = hostOperands(args[1:], false)
	}
	return paths
}

// Named volumes and anonymous destinations aren't local filesystem operands.
func shellBindSource(flag, value string) string {
	if flag != "--mount" {
		src, _, ok := strings.Cut(value, ":")
		if ok && (strings.Contains(src, "/") || src == "." || src == "..") {
			return src
		}
		return ""
	}
	var kind, src string
	for _, field := range strings.Split(value, ",") {
		key, v, _ := strings.Cut(field, "=")
		switch key {
		case "type":
			kind = v
		case "source", "src":
			src = v
		}
	}
	if kind == "bind" {
		return src
	}
	return ""
}
