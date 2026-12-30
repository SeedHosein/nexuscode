# QA — v1.8.29 (HTTP 400 retries and provider failover)

## What changed

- `model.retryableStatus` now treats HTTP 400 like 429 and 5xx, and both the OpenAI-compatible and Anthropic response paths use it to decide whether a failed request is retried.
- `engine.isTransportErr` recognizes `"HTTP 400"` alongside the existing 429/5xx transport patterns. Once a provider has exhausted its retries for a 400, the returned error now enters the fallback chain instead of ending the run.
- Other 4xx responses (401, 403, 404, 422, …) are still not retried and still do not trigger failover.
- Retry backoff, attempt counts, streaming guard (no retry after visible tokens), empty-response recovery and error-message redaction are unchanged.

## Tests

- `TestProviderRetryOn400ThenSuccess` — OpenAI-compatible provider retries a `400 {"error":{"message":"content-blocked"}}` response once and returns the following success (`retries=1`, two calls).
- `TestAnthropicRetryOn400ThenSuccess` — the same retry behavior through the Anthropic adapter.
- `TestHTTP400FailoverUsesFallbackChain` — a provider error shaped as `omniroute-free returned HTTP 400: …` triggers the configured fallback provider in the engine.
- `TestHTTP400ProviderFailoverEndToEnd` — a real `httptest` server returns HTTP 400 with the `content-blocked` body for the primary OpenAI-compatible provider; the engine falls back to a mock provider and returns its answer, proving the real `statusError` text matches the failover classifier.
- Existing provider retry, error-privacy, stream-error and recovery tests re-run with the full suites.
- `gofmt -l internal` clean; `go build ./... && go vet ./... && go test ./... -count=1 && go test -race ./... -count=1` all green.
- `python3 docs-site/sync_docs.py && python3 docs-site/validate.py` regenerated the Pages site with 0 errors; `docs-site/check_downloads.py` verifies the published assets after promotion.

## Not claimed

- No live external provider call was made; the 400 behavior is verified against local HTTP test servers and deterministic probes.
- Windows/macOS runtime behavior was not exercised (cross-compilation only).
- Retrying cannot make a permanently rejecting gateway accept the prompt; after the configured retries the run moves to the fallback provider chain (or surfaces the 400 if no fallback is configured).
