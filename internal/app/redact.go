package app

// Secret-scanning redaction layer (FR-3.9 / FR-8.6): pattern pass over tool
// output before it enters the transcript; configurable redact|warn|off.

import (
	"regexp"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/config"
)

var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`AKIA[0-9A-Z]{16}`),                                                                   // AWS access key ids
	regexp.MustCompile(`sk-[A-Za-z0-9_-]{20,}`),                                                              // OpenAI-style keys
	regexp.MustCompile(`ghp_[A-Za-z0-9]{36,}`),                                                               // GitHub PATs
	regexp.MustCompile(`xox[baprs]-[A-Za-z0-9-]{10,}`),                                                       // Slack tokens
	regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`),          // PEM blocks
	regexp.MustCompile(`(?i)authorization["']?\s*[:=]\s*["']?Bearer [A-Za-z0-9._-]+`),                        // Authorization headers
	regexp.MustCompile(`(?i)(api[_-]?key|secret[_-]?key|password)["']?\s*[:=]\s*["'][A-Za-z0-9._-]{8,}["']`), // generic assignments
}

// RedactorFunc builds the tool-output redaction hook per config.
func RedactorFunc(cfg *config.Config) func(string) string {
	if cfg == nil {
		cfg = &config.Config{} // safe default: redact when unset
	}
	mode := strings.ToLower(strings.TrimSpace(cfg.Redaction))
	if mode == "" {
		mode = "redact" // safe default
	}
	if mode == "off" {
		return nil
	}
	return func(out string) string {
		hit := false
		for _, re := range secretPatterns {
			if re.MatchString(out) {
				hit = true
				out = re.ReplaceAllString(out, "[REDACTED]")
			}
		}
		if hit && mode == "warn" {
			out += "\n[redaction: matched secret pattern(s) were redacted]"
		}
		return out
	}
}
