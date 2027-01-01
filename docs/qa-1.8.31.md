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
