package tools

// bash (FR-3.1): shell execution with timeout, 24 KB output cap and optional
// OS-sandbox wrapping (FR-8.5: macOS Seatbelt / Linux Bubblewrap).

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

type bashTool struct{ env *Env }

func (t bashTool) Name() string { return "bash" }
func (t bashTool) Op() string   { return "bash" }
func (t bashTool) Schema() string {
	return `bash(command, [timeout_ms]) — run a shell command in the workspace; stdout/stderr capped at 24,000 chars`
}

func (t bashTool) Exec(ctx context.Context, args map[string]any, _ func(string)) (string, error) {
	command := ArgsString(args, "command")
	if strings.TrimSpace(command) == "" {
		return "", fmt.Errorf("command is required")
	}
	timeout := 120 * time.Second
	if ms, ok := ArgsInt(args, "timeout_ms"); ok && ms > 0 {
		timeout = time.Duration(ms) * time.Millisecond
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	shell, shellArg := "/bin/sh", "-c"
	if runtime.GOOS == "windows" {
		shell, shellArg = "cmd", "/C"
	}
	prefix := sandboxPrefix(t.env.Sandbox)
	if t.env.Sandbox.Enabled && len(prefix) == 0 {
		return "", fmt.Errorf("requested sandbox is unavailable; refusing shell execution")
	}
	cmdArgs := append(prefix, shell, shellArg, command)
	cmd := exec.CommandContext(cctx, cmdArgs[0], cmdArgs[1:]...)
	cmd.Dir = t.env.Root
	cmd.Env = []string{}
	for _, key := range []string{"PATH", "HOME", "USER", "LANG", "LC_ALL", "TMPDIR", "TEMP", "TMP", "SYSTEMROOT", "WINDIR", "USERPROFILE", "PATHEXT"} {
		if v, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+v)
		}
	}
	// run the command in its own process group and kill the whole group on
	// cancel — CommandContext alone only kills the direct child, so children
	// like `sleep` survive and their inherited pipes keep Wait() blocked
	if runtime.GOOS != "windows" {
		cmd.SysProcAttr = groupAttrs()
		cmd.Cancel = func() error {
			if cmd.Process != nil {
				return killGroup(cmd.Process.Pid)
			}
			return nil
		}
	}
	cmd.WaitDelay = 2 * time.Second
	var out cappedOutput
	cmd.Stdout = &out
	cmd.Stderr = &out
	runErr := cmd.Run()
	res := out.String()
	if len(res) > OutCap {
		res = res[:OutCap] + fmt.Sprintf("\n… (truncated at %d chars)", OutCap)
	}
	if cctx.Err() == context.DeadlineExceeded {
		res += fmt.Sprintf("\n[command timed out after %s]", timeout)
	} else if runErr != nil {
		if exit, ok := exitCode(runErr); ok {
			res += fmt.Sprintf("\n[exit %d]", exit)
		} else {
			res += "\n[error: " + runErr.Error() + "]"
		}
	}
	return t.env.Redact(res), nil
}

// Drain both streams without retaining more than one byte past the limit.
type cappedOutput struct{ buf bytes.Buffer }

func (o *cappedOutput) Write(p []byte) (int, error) {
	n := min(len(p), OutCap+1-o.buf.Len())
	o.buf.Write(p[:n])
	return len(p), nil
}
func (o *cappedOutput) String() string { return o.buf.String() }

func exitCode(err error) (int, bool) {
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), true
	}
	return 0, false
}

// SandboxAvailable shares the executor's profile and binary checks with doctor.
func SandboxAvailable(profile string) bool {
	return len(sandboxPrefix(SandboxCfg{Enabled: true, Profile: profile})) != 0
}

func sandboxPrefix(s SandboxCfg) []string {
	if !s.Enabled {
		return nil
	}
	switch s.Profile {
	case "seatbelt", "sandbox-exec":
		if _, err := exec.LookPath("sandbox-exec"); err == nil && runtime.GOOS == "darwin" {
			return []string{"sandbox-exec", "-p",
				`(version 1) (allow default) (deny file-write* (subpath (string-append (param "DARWIN_USER_DIR") "")))`}
		}
	case "bubblewrap", "bwrap":
		if runtime.GOOS == "linux" {
			if _, err := exec.LookPath("bwrap"); err == nil {
				return []string{"bwrap", "--dev-bind", "/", "/", "--tmpfs", "/tmp", "--ro-bind", "/nix", "/nix"}
			}
		}
	}
	return nil
}
