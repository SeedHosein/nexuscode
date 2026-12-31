# QA — v1.8.30 (Company DSML recovery and node step floor)

## What changed

- `internal/engine/dsml.go` now scans DSML markers with a tolerant token parser instead of requiring the exact `<｜｜DSML｜｜ calls>` / positioned invoke / parameter markup. It accepts single-bar (`<DSML｜`) and doubled single-bar forms, optional whitespace, closing tags with attributes, inline JSON arguments, and a truncated final tag without `>`.
- `parseDSMLCalls` flattens `name="args"` / `arguments` JSON objects and inline `invoke name="x","args":{…}` shorthand into normal tool arguments. Unreadable markup containing DSML/tool-call markers returns a `parse_error` call; `parseToolCalls` drops that synthetic error when a valid textual `<tool>` call was also recovered.
- `executeTool` answers `parse_error` with a short correction hint (emit one JSON `<tool>{…}</tool>` call or plain text) so the engine can retry instead of ending with raw DSML as the final response.
- Company `runNode` strips tool/DSML spans from `node.Summary`; `Company.Chats()` uses `hasDSML` so streamed malformed DSML replies stay out of chat rows.
- `nodeMaxSteps` enforces `companyMinMaxSteps = 100`: a persona's positive `max_steps` still wins, otherwise the node limit is at least 100 regardless of the global `max_steps` or engine fallback 25.

## Tests

- `TestParseDSMLRecoversHighContextMarkup` — single-bar markers with `args` wrapper, inline invoke shorthand without `>`, missing invoke close plus malformed closing parameter, and inline parameter JSON each recover one call and strip cleanly.
- `TestParseDSMLUnreadableBecomesParseError` — unclosed/empty DSML becomes one `parse_error`.
- `TestParseToolCallsMixesTextProtocolAndDSML` — textual `<tool>` mixed with DSML calls and with leftover DSML closings yields only the real calls.
- `TestEngineExecutesMalformedDSMLToolCall` — an engine turn with single-bar DSML writes the file through the recovered `write` call and returns the following textual answer.
- `TestEngineRetriesAfterUnreadableDSML` — unreadable DSML produces a tool error and the next textual answer, never raw DSML as the final answer.
- `TestCompanyNodeStepFloor` and `TestCompanyEmployeeRunsPastLowBaseStepLimit` — the 100-step floor, persona override, and a 15-write employee under a base `MaxSteps: 12` all pass.
- Real snapshot audit: all 208 DSML-bearing messages/summaries in `/data/home/shop-v3/.nexuscode/company/*.json` were parsed by the new parser; 184 contained DSML markers and 179 yielded calls, with the remaining 5 being orphan fragments (raw `parameter` without an `invoke` name, or a valid `<tool>` call with leftover DSML closings — the latter now filtered in `parseToolCalls`).
- `gofmt -l internal` clean; `go build ./... && go vet ./... && go test ./... -count=1 && go test -race ./... -count=1` all green.
- `python3 docs-site/sync_docs.py && python3 docs-site/validate.py` regenerated with 0 errors; `docs-site/check_downloads.py` verified after release promotion.

## Not claimed

- No live provider call at 200k context was made; the behavior is verified with deterministic engine/parser tests and the real saved company snapshots above.
- Orphan markup that has lost its `invoke name` cannot be executed; it is surfaced as `parse_error` for the model to retry.
- Windows/macOS runtime behavior was not exercised (cross-compilation only).

## Release verification

- Source commit `392078023d7960e431d078c5f2f9cd6c63e3fff4`, tag `v1.8.30`. GitHub Actions `release` run 53021920304 succeeded and published 11 platform binaries plus `SHA256SUMS`.
- All 11 assets were downloaded and matched their SHA-256 entries in `SHA256SUMS`; the published native `nexuscode-v1.8.30-linux-amd64` reports `nexuscode 1.8.30 (linux/amd64, go1.27.5)`.
