# v1.8.6 verification scope

Date: 2026-12-23. Status: **v1.8.6 published**. Release CI succeeded; all 11 platform binaries were downloaded and matched against the published checksum manifest. The downloaded Linux amd64 binary reports 1.8.6. Homepage downloads now target v1.8.6.

## Changes reviewed

- Session name/ID filtering, confirmed delete/compact actions, assistant copy with manual clipboard fallback, displayed user/assistant transcript JSON export, and text-node inline/fenced code display (not full Markdown).
- Sidebar resources, compact inspector and local appearance settings.
- Guarded read-only company history APIs for saved runs, graph nodes and user/assistant/tool messages; system messages are omitted. Workspace metadata projects provider/model/permission defaults rather than credentials or full configuration.
- Browser company history integration is complete and was exercised against isolated persisted data. Saved snapshots are not a live graph; no browser company execution, resume or permission approval is provided.

## Executed in this documentation pass

Linux amd64, Go 1.27.5, Node 22.23.5:

| Check | Observed result |
| --- | --- |
| `python3 docs-site/sync_docs.py` | 34 generated pages updated |
| `python3 docs-site/sync_docs.py --check` | 0 generated pages out of date |
| `python3 docs-site/validate.py` | 35 HTML pages checked; 0 errors |
| `python3 -m unittest discover -s docs-site -p 'test_*.py'` | 7 tests passed, including closed native release-history disclosure |
| `go build ./...` | Passed |
| `go vet ./...` | Passed |
| `go test -count=1 ./...` | Passed after completed UI integration, including the company history regression that initially failed. |
| `bash scripts/check-release.sh v1.8.6` | Passed after completed UI integration: formatting, version, documentation, build, vet and internal tests. |
| Second `python3 docs-site/sync_docs.py` | 0 generated pages updated (idempotent) |
| `git diff --check` | Passed |

## Final integration and security verification

- Real-backend Chromium acceptance used freshly installed assets, an isolated session store and an actual CLI-persisted single-node company run with deterministic mock inference. Company list, node messages, final report and conversation restoration passed; history requests were GET-only. Disposable browser-created sessions were compacted (six messages summarized) and deleted through confirmation controls. Mobile width was 390/390 with no horizontal overflow; no page errors were observed. Evidence was saved in the local QA workspace, not published as user data.
- Added traversal, encoded-path and symlink confinement regressions for session file operations and HTTP endpoints. Added blocked-provider run/run, run/delete, run/compact, run/GET, run/runner and canceled-waiter regressions.
- Parent reran `go test -race ./... -count=1`, `go vet ./...` and `bash scripts/check-release.sh v1.8.6` after both security fixes; all passed.
- Session transaction coordination is process-local and serializes different sessions too. Multiple server processes sharing a writable store are not coordinated. Real inference, multi-node browser snapshots and native GUI shells remain unverified. Post-compaction persistence was not reloaded in the browser before deletion.

## Limits

The optional `internal/ui/workspace_browser_test.cjs` uses a real Chromium renderer with intercepted API fixtures. It is not a real-server, real-provider or end-to-end persistence test, and was not run in this documentation pass. Node-backed DOM behavior tests likewise do not establish rendered layout correctness. Server package tests exercise handlers separately; their success does not prove browser/API interoperability.

No new live-provider, native GUI, terminal-interface, Windows/macOS, clipboard-platform or release-publication verification was performed here. Earlier QA reports remain historical evidence only. Rerun the full suite and real rendered interface checks after the sibling UI integration settles; do not infer release readiness from the documentation checks.
