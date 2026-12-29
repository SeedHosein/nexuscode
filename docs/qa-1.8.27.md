# QA — v1.8.27 (automatic provider retries)

## What changed

- Provider calls now retry transient failures instead of failing the run immediately: HTTP 429/5xx, transport errors, SSE stream errors, malformed non-stream JSON and provider error frames.
- Backoff doubles from 0.5s: 0.5s, 1s, 2s, 4s, …
- The default is **3 retries** (4 attempts total, about 3.5s of waiting). Set the top-level config key `retries` or run `nexuscode config set retries N`; `0` disables retries and negative values are treated as `0`. Per-provider caching and failover behavior are unchanged.
- Retries live in the provider layer (`internal/model`) for both OpenAI-compatible and Anthropic adapters. The registry applies the configured count (`Registry.Retries`/`RetriesSet`); providers built directly default to 3.
- A streaming attempt that already emitted visible text to the caller is never repeated, so output is not duplicated. Non-transient errors such as invalid credentials (401/403) and other 4xx responses are not retried.
- Exhausted transport retries still report `<provider> request failed after N attempts: …` so transport failover classification keeps working.
- `config set` now persists typed int, bool and list values into `.nexuscode/config.json` (previously they were written as strings, which made the reloaded config malformed for `retries` and `max_steps`).

## Tests

- `TestProviderRetryDefaultsAndConfig` — constructor default 3 and registry override for 0, 2 and 5.
- `TestProviderRetryWithBackoffThenSuccess` — two 502s then success; 3 calls with measured delays ~0.5s and ~1s.
- `TestProviderZeroRetriesDisables` — `retries: 0` gives exactly one call.
- `TestProviderRetriesStreamError` — an SSE `event: error` frame is retried and the next stream succeeds.
- `TestProviderDoesNotRetryAfterPartialStream` — no retry once tokens were emitted; single call, stream error returned.
- `TestAnthropicRetryOn429` — Anthropic adapter retries a 429 then succeeds.
- `TestSetRetries` — config default/valid int/invalid value handling.
- `TestSetConfigKeyPersists` — persisted `max_steps`/`retries` are JSON numbers, so reload parses.
- `go build ./... && go vet ./... && go test ./... -count=1 && go test -race ./... -count=1` all green.
- Real-binary probe against a loopback OpenAI-compatible mock returning 502 for the first N requests and then an SSE reply, disposable HOME/workspace:
  - `retries: 2` in config: 3 requests, gaps **0.502s** and **1.004s**, final reply `hello after retries`.
  - No `retries` key (default 3): 4 requests, gaps **0.503s**, **1.001s**, **2.003s**, final reply `hello after retries`.
  - `nexuscode config set retries 5` in a disposable workspace wrote `"retries": 5` (number) and a fresh process loaded it.

## Release verification

- Source commit `a0c5e76bb0322c53d53c0046b77f6177658818f2`, tag `v1.8.27`. GitHub Actions `release` run 52583692296 succeeded and published 11 platform binaries plus `SHA256SUMS`.
- All 11 assets were downloaded and matched their SHA-256 entries in `SHA256SUMS`; the published native `nexuscode-v1.8.27-linux-amd64` reports `nexuscode 1.8.27 (linux/amd64, go1.27.5)`.

## Not claimed

- No live external provider call was made; verification used loopback mocks and unit tests.
- Windows/macOS runtime behavior was not exercised (cross-compilation only).
