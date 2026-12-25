# v1.8.13 verification scope

Date: 2026-12-25. This is a source/documentation update; release publication and platform downloads have not been promoted. Homepage downloads remain pinned to published v1.8.12.

## Changes in scope

- Configuration source reporting: per configured provider, distinguish environment, `_FILE`, credential-store and missing-key origins; report model/base-URL provenance without displaying values.
- Before-send disclosure: show the destination origin (not a full URL) before a web/GUI request is sent.
- Provider failures: suppress provider HTTP response bodies in user-facing errors.

## Checks completed

- `python3 docs-site/sync_docs.py` and `python3 docs-site/validate.py`: 35 HTML pages checked; 0 errors.
- `go build ./...`, focused package tests and `go test ./... -count=1`: passed.
- Chromium workspace browser test: passed; docs-site unit tests: 11 passed.
- Disposable credential-source tests, safe destination projection and provider error-redaction tests: passed.

- Native agent-terminal: classic route and source report, fullscreen route. Chromium exercised the shared workspace. No live-provider, native desktop, Windows or macOS runtime claims.