# v1.8.5 conversational workspace verification

Status: unreleased source; published binary downloads remain pinned to v1.8.4.

## Scope

Source review of `internal/ui/webpage.go` and documentation/version synchronization for the shared web/GUI conversational workspace: saved-session continuation, streamed replies and collapsible tool activity, cancellation preserving partial output, run configuration, resource tabs, keyboard controls and local appearance preferences.

## Local checks (2026-12-23, Linux)

- `go build ./...` — passed.
- `go test -count=1 ./...` and `go vet ./...` — passed without cached test results.
- Real rendered browser with the v1.8.5 local HTTP server and an explicitly scripted offline mock provider: one assistant response per run, session persistence and continuation (four messages after two turns), refreshed history, tools tab, light-theme appearance persistence — passed.
- Browser viewport 390×844: no horizontal document overflow; composer stays visible.
- `python3 docs-site/sync_docs.py` — regenerated the documentation.
- `python3 docs-site/sync_docs.py --check` — no generated drift.
- `python3 docs-site/validate.py` — 35 HTML pages checked, zero errors.
- `python3 -m unittest discover -s docs-site -p 'test_*.py'` — 7 tests passed.
- `bash scripts/check-release.sh v1.8.5` — passed (formatting, version/body-source agreement, docs, build, vet and internal tests).
- `git diff --check` — passed.

## Limitations

Browser checks used an explicitly scripted offline mock, not live inference. No live-provider, Windows/macOS or native-GUI launcher acceptance test was performed in this pass. Web and desktop share the same embedded page, but browser rendering does not establish native desktop integration.

Company mode remains CLI/TUI-only: no web company endpoints, company graph or interactive approval dialogs. Headless permission asks are denied. Skills are listed resources, not a separate web invocation endpoint. Only appearance preferences are stored locally; prompts and run settings are not persisted in browser storage.

No v1.8.5 release was published and no platform download was promoted or reverified by this pass. Historical QA reports retain their original scope.
