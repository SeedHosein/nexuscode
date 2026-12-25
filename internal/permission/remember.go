package permission

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
)

// Pending grants live only during the interactive callback. A unique reference
// distinguishes simultaneous approvals even if their redacted labels match.
var pending sync.Map

type question struct{ op, target string }

func CanRemember(op, target string) bool { _, ok := pending.Load(question{op, target}); return ok }
func Remember(op, target string) bool {
	v, ok := pending.Load(question{op, target})
	if !ok {
		return false
	}
	v.(*atomic.Bool).Store(true)
	return true
}
func grantPath(scope string) string {
	dir, err := os.UserConfigDir()
	if err != nil || !filepath.IsAbs(dir) {
		return ""
	}
	return filepath.Join(dir, "nexuscode", "approvals", fmt.Sprintf("%x", sha256.Sum256([]byte(scope))))
}
func Saved(scope string) bool {
	path := grantPath(scope)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != 3 {
		return false
	}
	data, err := os.ReadFile(path)
	return err == nil && string(data) == "v1\n"
}
func (e *Engine) Prompt(op, target, scope string, eligible bool) bool {
	if !eligible || scope == "" || grantPath(scope) == "" {
		return e.Approve(op, target)
	}
	q := question{op, target + " [ref " + rand.Text() + "]"}
	var save atomic.Bool
	pending.Store(q, &save)
	defer pending.Delete(q)
	if !e.Approve(q.op, q.target) {
		return false
	}
	if !save.Load() {
		return true
	}
	path := grantPath(scope)
	if os.MkdirAll(filepath.Dir(path), 0700) != nil {
		return false
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return Saved(scope)
	}
	_, err = f.WriteString("v1\n")
	return f.Close() == nil && err == nil
}
