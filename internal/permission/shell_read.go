package permission

import (
	"strconv"
	"strings"
)

type optValue struct{ name, val string }

type optSpec struct {
	boolShort    string
	valShort     string
	boolLong     map[string]bool
	valLong      map[string]bool
	optionalLong map[string]bool
}

// parseOptions understands whole literal option words, short clusters with an
// attached or following value, --name=value and --. Unknown options fail
// closed; callers decide which value names carry paths or patterns.
func parseOptions(args []string, spec optSpec) (pos []string, vals []optValue, flags map[string]bool, ok bool) {
	flags = map[string]bool{}
	options := true
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "" || a == "-" {
			return nil, nil, nil, false
		}
		if options && a == "--" {
			options = false
			continue
		}
		if options && strings.HasPrefix(a, "--") && len(a) > 2 {
			name, val, has := strings.Cut(a[2:], "=")
			if name == "" {
				return nil, nil, nil, false
			}
			key := "--" + name
			if spec.boolLong[name] {
				if has {
					return nil, nil, nil, false
				}
				flags[key] = true
				continue
			}
			if spec.optionalLong[name] {
				if !has {
					val = "always"
				}
				if val == "" {
					return nil, nil, nil, false
				}
				flags[key] = true
				vals = append(vals, optValue{key, val})
				continue
			}
			if spec.valLong[name] {
				if !has {
					i++
					if i >= len(args) {
						return nil, nil, nil, false
					}
					val = args[i]
				}
				if val == "" {
					return nil, nil, nil, false
				}
				vals = append(vals, optValue{key, val})
				continue
			}
			return nil, nil, nil, false
		}
		if options && strings.HasPrefix(a, "-") && len(a) > 1 {
			for j := 1; j < len(a); j++ {
				c := a[j]
				if strings.IndexByte(spec.boolShort, c) >= 0 {
					flags[string(c)] = true
					continue
				}
				if strings.IndexByte(spec.valShort, c) >= 0 {
					val := a[j+1:]
					if val == "" {
						i++
						if i >= len(args) {
							return nil, nil, nil, false
						}
						val = args[i]
					}
					if val == "" {
						return nil, nil, nil, false
					}
					vals = append(vals, optValue{"-" + string(c), val})
					break
				}
				return nil, nil, nil, false
			}
			continue
		}
		pos = append(pos, a)
	}
	return pos, vals, flags, true
}

func nonNegativeNumber(s string) bool {
	if s == "" {
		return false
	}
	n, err := strconv.Atoi(s)
	return err == nil && n >= 0
}

func positiveNumber(s string) bool {
	if s == "" {
		return false
	}
	n, err := strconv.Atoi(s)
	return err == nil && n > 0
}

func countValue(s string) bool {
	if s == "" {
		return false
	}
	s = strings.TrimPrefix(strings.TrimPrefix(s, "+"), "-")
	if s == "" {
		return false
	}
	if c := s[len(s)-1]; c < '0' || c > '9' {
		if !strings.ContainsRune("bkmgtpezyBKMGTPEZY", rune(c)) {
			return false
		}
		s = s[:len(s)-1]
	}
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func cleanPaths(paths []string) ([]string, bool) {
	for _, p := range paths {
		if p == "" {
			return nil, false
		}
	}
	return paths, true
}

func isRecursiveShellCommand(words []string) bool {
	if len(words) == 0 {
		return false
	}
	hasFlag := func(args []string, short byte, long string) bool {
		for _, a := range args {
			if a == "--" {
				break
			}
			if a == long {
				return true
			}
			if strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") {
				for i := 1; i < len(a); i++ {
					if a[i] == short {
						return true
					}
				}
			}
		}
		return false
	}
	switch words[0] {
	case "find":
		return true
	case "ls":
		return hasFlag(words[1:], 'R', "--recursive")
	case "grep":
		return hasFlag(words[1:], 'r', "--recursive") || hasFlag(words[1:], 'R', "--dereference-recursive")
	}
	return false
}

// hostOperands classifies one literal command. Only explicitly listed
// read-only utilities report safe; literal mutations stay stable but never
// safe, and unknown commands/options are neither safe nor stable.
func hostOperands(words []string, stdinPipe bool) (paths []string, safe, stable bool) {
	if len(words) == 0 {
		return nil, false, false
	}
	cmd, args := words[0], words[1:]
	if strings.Contains(cmd, "=") {
		return nil, false, false
	}
	switch cmd {
	case "pwd":
		pos, _, _, ok := parseOptions(args, optSpec{boolShort: "PL"})
		if !ok || len(pos) != 0 {
			return nil, false, false
		}
		return []string{"."}, true, true
	case "ls":
		spec := optSpec{
			boolShort: "aAhdlStSr1RFiSngocuXUvpqBb",
			valShort:  "wIT",
			boolLong: map[string]bool{
				"all": true, "almost-all": true, "human-readable": true,
				"directory": true, "recursive": true, "reverse": true,
				"classify": true, "inode": true, "numeric-uid-gid": true,
				"full-time": true, "group-directories-first": true,
				"si": true, "no-dereference": true,
				"multi-column": true, "one-per-line": true,
			},
			valLong: map[string]bool{
				"sort": true, "time": true, "format": true, "hide": true,
				"ignore": true, "width": true, "tabsize": true,
				"quoting-style": true, "block-size": true,
			},
			optionalLong: map[string]bool{"color": true},
		}
		pos, vals, _, ok := parseOptions(args, spec)
		if !ok {
			return nil, false, false
		}
		for _, v := range vals {
			switch v.name {
			case "-w", "--width", "-T", "--tabsize":
				if !positiveNumber(v.val) {
					return nil, false, false
				}
			case "--color":
				if v.val != "always" && v.val != "auto" && v.val != "never" {
					return nil, false, false
				}
			}
		}
		if pos, ok = cleanPaths(pos); !ok {
			return nil, false, false
		}
		if len(pos) == 0 {
			pos = []string{"."}
		}
		return pos, true, true
	case "cat":
		spec := optSpec{
			boolShort: "nbEsTvAetu",
			boolLong: map[string]bool{
				"number": true, "number-nonblank": true, "squeeze-blank": true,
				"show-ends": true, "show-tabs": true, "show-all": true,
				"show-nonprinting": true,
			},
		}
		pos, _, _, ok := parseOptions(args, spec)
		if !ok {
			return nil, false, false
		}
		pos, ok = cleanPaths(pos)
		if !ok || len(pos) == 0 && !stdinPipe {
			return pos, false, false
		}
		return pos, true, true
	case "wc":
		spec := optSpec{
			boolShort: "lwcmL",
			boolLong: map[string]bool{
				"lines": true, "words": true, "bytes": true,
				"chars": true, "max-line-length": true,
			},
		}
		pos, _, _, ok := parseOptions(args, spec)
		if !ok {
			return nil, false, false
		}
		pos, ok = cleanPaths(pos)
		if !ok || len(pos) == 0 && !stdinPipe {
			return pos, false, false
		}
		return pos, true, true
	case "head", "tail":
		return parseHeadTail(cmd, args, stdinPipe)
	case "grep":
		return parseGrep(args, stdinPipe)
	case "find":
		return parseFind(args)
	case "touch", "mkdir", "rm", "mv", "cp":
		pos, _, _, ok := parseOptions(args, optSpec{})
		if !ok {
			return nil, false, false
		}
		pos, ok = cleanPaths(pos)
		if !ok || len(pos) == 0 || (cmd == "cp" || cmd == "mv") && len(pos) < 2 {
			return pos, false, false
		}
		return pos, false, true
	default:
		return nil, false, false
	}
}

func parseHeadTail(cmd string, args []string, stdinPipe bool) (paths []string, safe, stable bool) {
	options := true
	readValue := func(i *int, val string) (string, bool) {
		if val == "" {
			*i++
			if *i >= len(args) {
				return "", false
			}
			val = args[*i]
		}
		if !countValue(val) {
			return "", false
		}
		return val, true
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "" || a == "-" {
			return nil, false, false
		}
		if options && a == "--" {
			options = false
			continue
		}
		if options && strings.HasPrefix(a, "--") && len(a) > 2 {
			name, val, has := strings.Cut(a[2:], "=")
			switch name {
			case "lines", "bytes":
				if !has {
					i++
					if i >= len(args) {
						return nil, false, false
					}
					val = args[i]
				}
				if !countValue(val) {
					return nil, false, false
				}
			case "quiet", "silent", "verbose":
				if has {
					return nil, false, false
				}
			default:
				return nil, false, false
			}
			continue
		}
		if options && strings.HasPrefix(a, "-") && len(a) > 1 {
			rest := a[1:]
			if countValue(rest) {
				continue
			}
			for j := 0; j < len(rest); j++ {
				c := rest[j]
				switch c {
				case 'q', 'v':
					continue
				case 'n', 'c':
					if _, ok := readValue(&i, rest[j+1:]); !ok {
						return nil, false, false
					}
					j = len(rest)
				default:
					return nil, false, false
				}
			}
			continue
		}
		paths = append(paths, a)
	}
	if p, ok := cleanPaths(paths); !ok {
		return p, false, false
	}
	if len(paths) == 0 && !stdinPipe {
		return paths, false, false
	}
	_ = cmd
	return paths, true, true
}

func parseGrep(args []string, stdinPipe bool) (paths []string, safe, stable bool) {
	spec := optSpec{
		boolShort: "iIvlLcnhHqsowbaxwEFGPuzr",
		valShort:  "efmABC",
		boolLong: map[string]bool{
			"ignore-case": true, "no-ignore-case": true, "invert-match": true,
			"files-with-matches": true, "files-without-match": true,
			"count": true, "line-number": true, "with-filename": true,
			"no-filename": true, "quiet": true, "silent": true, "text": true,
			"word-regexp": true, "line-regexp": true, "only-matching": true,
			"byte-offset": true, "extended-regexp": true, "fixed-strings": true,
			"basic-regexp": true, "perl-regexp": true, "recursive": true,
		},
		valLong: map[string]bool{
			"regexp": true, "file": true, "max-count": true, "after-context": true,
			"before-context": true, "context": true, "include": true,
			"exclude": true, "exclude-dir": true, "label": true,
			"binary-files": true,
		},
		optionalLong: map[string]bool{"color": true},
	}
	pos, vals, flags, ok := parseOptions(args, spec)
	if !ok {
		return nil, false, false
	}
	hasPattern := false
	for _, v := range vals {
		switch v.name {
		case "-e", "--regexp":
			hasPattern = true
		case "-f", "--file":
			hasPattern = true
			paths = append(paths, v.val)
		case "-m", "--max-count":
			if !positiveNumber(v.val) {
				return nil, false, false
			}
		case "-A", "-B", "-C", "--after-context", "--before-context", "--context":
			if !nonNegativeNumber(v.val) {
				return nil, false, false
			}
		case "-d":
			if v.val != "read" && v.val != "skip" && v.val != "recurse" {
				return nil, false, false
			}
		case "--color":
			if v.val != "always" && v.val != "auto" && v.val != "never" {
				return nil, false, false
			}
		case "--binary-files":
			if v.val != "binary" && v.val != "text" && v.val != "without-match" {
				return nil, false, false
			}
		}
	}
	if !hasPattern {
		if len(pos) == 0 {
			return nil, false, false
		}
		pos = pos[1:]
	}
	if pos, ok = cleanPaths(pos); !ok {
		return nil, false, false
	}
	paths = append(paths, pos...)
	recursive := flags["r"] || flags["R"] || flags["--recursive"] || flags["--dereference-recursive"]
	if len(paths) == 0 {
		if stdinPipe {
			return paths, true, true
		}
		if recursive {
			paths = []string{"."}
		} else {
			return paths, false, false
		}
	}
	return paths, true, true
}

func parseFind(args []string) (paths []string, safe, stable bool) {
	if len(args) > 0 && args[0] == "-P" {
		args = args[1:]
	}
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) > 0 && (args[0] == "-L" || args[0] == "-H" || strings.HasPrefix(args[0], "-D")) {
		return nil, false, false
	}
	var starts []string
	i := 0
	for i < len(args) {
		a := args[i]
		if a == "" || a == "-" {
			return nil, false, false
		}
		if strings.HasPrefix(a, "-") || a == "!" || a == "(" || a == ")" {
			break
		}
		starts = append(starts, a)
		i++
	}
	if len(starts) == 0 {
		starts = []string{"."}
	}
	var meta []string
	noArg := map[string]bool{
		"!": true, "(": true, ")": true, "-a": true, "-and": true, "-o": true,
		"-or": true, "-not": true, "-print": true, "-print0": true,
		"-true": true, "-false": true, "-empty": true, "-readable": true,
		"-writable": true, "-executable": true, "-depth": true, "-xdev": true,
		"-mount": true, "-ls": true,
	}
	arg := map[string]bool{
		"-name": true, "-iname": true, "-path": true, "-ipath": true,
		"-wholename": true, "-iwholename": true, "-type": true,
		"-maxdepth": true, "-mindepth": true, "-size": true, "-mtime": true,
		"-mmin": true, "-user": true, "-group": true, "-perm": true,
		"-newer": true, "-anewer": true, "-cnewer": true, "-samefile": true,
		"-links": true, "-inum": true,
	}
	for i < len(args) {
		a := args[i]
		if noArg[a] {
			i++
			continue
		}
		if !arg[a] || i+1 >= len(args) || args[i+1] == "" {
			return nil, false, false
		}
		v := args[i+1]
		switch a {
		case "-type":
			if strings.Trim(v, "fdlbcpsD") != "" {
				return nil, false, false
			}
		case "-maxdepth", "-mindepth":
			if !nonNegativeNumber(v) {
				return nil, false, false
			}
		case "-newer", "-anewer", "-cnewer", "-samefile":
			meta = append(meta, v)
		}
		i += 2
	}
	paths = append(starts, meta...)
	for _, p := range paths {
		if p == "" {
			return nil, false, false
		}
	}
	return paths, true, true
}
