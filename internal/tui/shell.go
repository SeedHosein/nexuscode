package tui

// The `!` shell passthrough (v1.7.5 fix): it hardcoded "sh", which on Windows
// failed with exec: "sh": executable file not found in %PATH% for every
// passthrough command. The shell is now resolved per platform — %COMSPEC%
// (cmd.exe) on Windows, $SHELL or sh elsewhere — and the classic REPL offers
// to append the captured output to the session transcript so the next agent
// turn can see it.

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/SeedHosein/nexuscode/internal/model"
	"github.com/SeedHosein/nexuscode/internal/session"
)

// shellInvocation maps a passthrough line to the platform shell.
func shellInvocation(cmdText string) (string, []string) {
	if runtime.GOOS == "windows" {
		sh := os.Getenv("COMSPEC")
		if sh == "" {
			sh = "cmd.exe"
		}
		return sh, []string{"/c", cmdText}
	}
	sh := os.Getenv("SHELL")
	if sh == "" {
		sh = "sh"
	}
	return sh, []string{"-c", cmdText}
}

// runShellPassthrough executes a `!...` line and returns its combined output.
func runShellPassthrough(line string) ([]byte, error) {
	cmdText := strings.TrimSpace(strings.TrimPrefix(line, "!"))
	sh, args := shellInvocation(cmdText)
	return exec.Command(sh, args...).CombinedOutput()
}

const shellAttachCap = 8000 // chars of shell output carried into the chat

// handleShellPassthrough runs a `!` line in the classic REPL, prints the
// output and asks whether to attach it to the chat transcript. When attached,
// the output becomes a user-side note in the session, so the next agent turn
// reads it as context.
func (u *UI) handleShellPassthrough(line string) {
	_ = session.HistoryAppend(u.a.Root, u.sess.ID, "command", line)
	out, err := runShellPassthrough(line)
	text := strings.TrimRight(string(out), "\n")
	if text != "" {
		fmt.Println(text)
	}
	if err != nil {
		fmt.Println("[exit]", err)
	}
	if strings.TrimSpace(text) == "" {
		return
	}
	// offer to carry the output into the chat context
	fmt.Print("add this shell output to the chat? [y/N] ")
	ansLine, _ := u.reader.ReadString('\n')
	ans := strings.ToLower(strings.TrimSpace(ansLine))
	if ans != "y" && ans != "yes" {
		return
	}
	cmdText := strings.TrimSpace(strings.TrimPrefix(line, "!"))
	if len(text) > shellAttachCap {
		text = text[:shellAttachCap] + "\n… (truncated)"
	}
	note := fmt.Sprintf("Shell output from `%s`:\n```\n%s\n```", cmdText, text)
	u.sess.Messages = append(u.sess.Messages, model.Message{
		Role: "user", Content: note, Time: time.Now().UTC().Format(time.RFC3339),
	})
	_ = u.store.Save(u.sess)
	fmt.Println(u.paint("attached — the next agent turn reads this output as context"))
}
