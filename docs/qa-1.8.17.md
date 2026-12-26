# v1.8.17 verification scope

Integrated Linux build, `go vet ./...`, `go test ./... -count=1` and `go test -race ./... -count=1` passed with disposable HOME. Tests include local vs external reads, permission precedence, saved grants, symlink targets, shell parsing and Docker syntax. Parallel UI checks reported classic/fullscreen TUI and CLI persistence via agent-terminal, plus a rendered Chromium regression.

Pre-release rerun: 431 Go tests passed. All 11 platforms cross-compiled. A separate Go overlay exercised the engine against a real disposable, networkless, read-only BusyBox container three times. A literal Docker exec request was denied without approval, approved, reused and rejected for a changed workdir. An exact deny overrode the saved grant; an explicit allow worked in default mode. Use exact command rules with absolute paths: `**` only spans slashes as a standalone path segment, not inside `docker exec **`.

No external provider, macOS/Windows runtime or OS isolation guarantee was verified. The shell classifier recognizes a conservative subset of literal commands, not arbitrary program effects.
