package plugin

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
)

// test helpers shared by plugin_test.go

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func execHelper(cmd string) error {
	c := exec.Command("sh", "-c", cmd)
	c.Stdout = io.Discard
	c.Stderr = os.Stderr
	return c.Run()
}

var _ = fmt.Sprintf
var _ = os.ReadFile
