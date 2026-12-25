# QA — v1.8.15

Linux amd64, Go 1.27.5, disposable HOME and temporary fixtures. Passed: `go build ./...`, `go test ./... -count=1`, `go test -race ./... -count=1`.

- Checked consent across permission modes, headless Company denials, cancellation, workspace mutations and protected patch targets.
- Checked shell environment filtering and refusal when a requested sandbox is unavailable.
- Not verified: Windows/macOS runtime, live interactive approval UIs, host-level isolation, or published artifacts. No independent security audit claimed.
