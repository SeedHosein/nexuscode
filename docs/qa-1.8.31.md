# QA — v1.8.31 (Allow rules cover opaque shell commands)

## What changed

- `internal/permission/context_policy.go` (`Review.Shell`): the prompt condition is now `(!allowed && (!c.Stable || !automatic))` instead of `!c.Stable || (!allowed && !automatic)`. A shell command that matches an explicit allow rule in full is the user's decision to run it, so an unclassified ("opaque") analyzer result no longer forces it back into an approval prompt.
- Everything else in `Review.Shell` runs unchanged and still wins over the allowlist: deny/ask rules, protected paths, external reads/writes and outside-workspace targets. `bypassPermissions` is deliberately left with its previous conservative behavior.

## Tests

- New `internal/permission/allow_opaque_shell_test.go` (`TestAllowRuleCoversOpaqueShellCommand`) asserts the fixture `pnpm -r test` is opaque to the analyzer and then checks: `auto` + allow `bash:**` → no prompt; `auto` with no allow → prompt; `auto` + allow + deny pattern for the same command → blocked.
- Existing security suites stay green, including `TestShellPermissionBypassModes` (`internal/engine/shell_permission_bypass_test.go`), which still expects `denied` for `touch`, out-of-workspace `cat`, redirects, `docker ps`, `npm --version`, absolute-path `/bin/cat` and recursive `grep` under `bypassPermissions`.
- `gofmt -l internal/permission` clean; `go build ./...` and `go test ./... -count=1` green with no failures.
- `python3 docs-site/sync_docs.py && python3 docs-site/validate.py` regenerated with 0 errors.

## Not claimed

- No live Company workspace run with the rebuilt binary was observed as part of this release; the behavior is verified by unit tests. A workspace that wants unattended shell commands still needs an allow rule (for example `bash:**`) in its `.nexuscode/config.json`.
- The analyzer still reports opaque commands as unclassified; only the prompt decision for already-allowed commands changed.

## Release verification

- Source commit `c65d0622fe699b3e7aea5bdbc32ebfdf61767a69`, tag `v1.8.31`. GitHub Actions `release` run 53100808871 succeeded and published 11 platform binaries plus `SHA256SUMS`; `pages` run 53100808909 succeeded.
- The published release lists 12 assets (11 binaries + `SHA256SUMS`). `nexuscode-v1.8.31-linux-amd64` was downloaded and its SHA-256 `9edb5a58f35a72e743a26d0f96815bf22060d0478da5ccfbcb6ef91b39ced01a` matched `SHA256SUMS`; the published binary reports `nexuscode 1.8.31 (linux/amd64, go1.27.5)`.
- Downloads on Pages were promoted to v1.8.31 in the follow-up commit and verified with `docs-site/check_downloads.py`.
