# AGENTS.md — guidance injected into every nexuscode run in this workspace.

## Conventions
- Standard library only; no third-party Go modules anywhere (C-1).
- Package-per-concern layout under internal/; keep the core plugin-agnostic (C-3).
- Every shipped feature carries a test in its package (FR-20.1).

## Workflow
1. Read before writing; keep diffs minimal; verify with `go build ./... && go test ./...`.
2. After every write/edit, read the file back before reporting success.
3. Destructive actions need an explicit permission rule — never assume.
4. Use commit author name `SeedHosein` for this repository.
5. Every behavior change must include matching GitHub Pages documentation and changelog updates in the same commit. Keep current documentation stamps synchronized with `internal/app/app.go`; preserve historical release versions. Run `python3 docs-site/sync_docs.py && python3 docs-site/validate.py` before committing.
6. Verify terminal changes using the native agent-terminal against the real TUI, and browser/GUI changes against real rendered interfaces; report external-provider and platform test limitations honestly.
