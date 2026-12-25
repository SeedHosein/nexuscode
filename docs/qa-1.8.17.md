# v1.8.17 verification scope

Integrated Linux build, `go vet ./...`, `go test ./... -count=1` and `go test -race ./... -count=1` passed with disposable HOME. Tests include local vs external reads, permission precedence, saved grants, symlink targets, shell parsing and Docker syntax. Parallel UI checks reported classic/fullscreen TUI and CLI persistence via agent-terminal, plus a rendered Chromium regression.

No live Docker daemon, external provider, macOS/Windows runtime, OS isolation guarantee or published binaries were verified. The shell classifier recognizes a conservative subset of literal commands, not arbitrary program effects.
