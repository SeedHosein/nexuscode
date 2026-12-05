# AGENTS.md — guidance injected into every nexuscode run in this workspace.

## Conventions
- Standard library only; no third-party Go modules anywhere (C-1).
- Package-per-concern layout under internal/; keep the core plugin-agnostic (C-3).
- Every shipped feature carries a test in its package (FR-20.1).

## Workflow
1. Read before writing; keep diffs minimal; verify with `go build ./... && go test ./...`.
2. After every write/edit, read the file back before reporting success.
3. Destructive actions need an explicit permission rule — never assume.
