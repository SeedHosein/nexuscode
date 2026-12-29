# QA — v1.8.28 (read-only shell commands without prompts)

## What changed

- The permission engine now parses local shell commands before deciding: a lexer and per-command option parser (`internal/permission/shell_lex.go`, `shell_read.go`) feed the context analyzer (`shell_context.go`).
- In `acceptEdits` (alongside `auto` and `bypassPermissions`), recognized read-only local commands run without asking when every resolved path operand stays inside the workspace:
  - `pwd`, `ls`, `cat`, `grep`, `find`, `head`, `tail`, `wc`, and local `cd`; simple pipelines (`|`) and `&&`/`;` chains of them are analyzed command by command.
  - Options are validated per command. Known read-only flags are accepted; unknown flags, writes, redirects, globs, `$` expansion, backticks, subshells, comments, escapes, `VAR=… cmd` assignments, Docker and unclassified commands fail closed to `unknown` and ask.
- The analyzer resolves relative paths against the effective `cd` directory and follows symlinks before the workspace containment check.
- Recursive commands (`grep -r`/`--recursive`, `find`, `ls -R`/`--recursive`) set `Recursive`: scoped `read:` ask/deny rules matching files below the scanned directory are now honored by inspecting descendants. Symlink-following flags (`grep -R`, `ls --dereference`) remain unsupported and ask.
- `FreshConsent("bash")` still asks for unscoped shell access; the no-prompt path applies only after the context analyzer returns a safe in-workspace read-only classification. Explicit `read:`/`bash:`/`ask`/`deny` rules keep their normal precedence.
- No permission rule is edited or added automatically; existing saved approvals and fingerprints are unchanged.

## Tests

- `TestAnalyzeShellHost` — command classification and option handling for host read-only commands.
- `TestAnalyzeShellReadPaths` — extracted path operands, `cd` resolution, `grep -f`, and unknown-flag failures.
- `TestAnalyzeShellUncertain` — fail-closed handling of opaque syntax (assignments, redirects, globs, subshells).
- `TestAnalyzeShellLinks` — symlink escape and link policy checks.
- `TestAnalyzeShellDocker` — Docker commands remain prompts/unknown.
- `TestAnalyzeShellPhysicalCwd` — physical `pwd` / working-directory resolution.
- `TestAcceptEditsReadOnlyShell` — integration through the engine's gating path in `acceptEdits`:
  - allowed without prompt: `pwd`, `ls -la`, `cat src/a.go`, `grep -rn 'package' src`, `find . -maxdepth 2 -type f -name '*.go'`, `head -n 1`, `tail -n 1`, `wc -l`, pipelines, `cd src && cat a.go`, and `;` chains;
  - prompted (denied with a refusing `AskFn`): external paths, `touch`, `rm`, `find -delete`, `find -exec`, `npm --version`, redirects, mixed chains, unknown flags, `grep -R`, `ls -R --dereference`, `find -newer <outside>`;
  - scoped `read:` allow/ask/deny rules, including recursive `grep`/`find` over a directory containing a denied file;
  - denied `touch`/`rm` commands left the workspace files intact.
- `TestScopedPolicy` — policy precedence for scoped rules.
- `go build ./... && go vet ./... && go test ./... -count=1 && go test -race ./... -count=1` all green.
- `python3 docs-site/sync_docs.py && python3 docs-site/validate.py` regenerated 34 pages with 0 errors; `docs-site/check_downloads.py` verified the 11 currently published v1.8.27 assets (HTTP 200) while v1.8.28 links point at the not-yet-published release until promotion.

## Not claimed

- No live external provider call was made; shell permission verification is local and deterministic.
- Windows/macOS runtime behavior was not exercised (cross-compilation only).
- The `default` permission mode still asks before shell commands; only `acceptEdits`, `auto` and `bypassPermissions` use the read-only automatic path.

## Release verification

- Source commit `74e541017ccc6d4fc632e3ce410869d4f0b5639d`, tag `v1.8.28`. GitHub Actions `release` run 52613421987 succeeded and published 11 platform binaries plus `SHA256SUMS`.
- All 11 assets were downloaded and matched their SHA-256 entries in `SHA256SUMS`; the published native `nexuscode-v1.8.28-linux-amd64` reports `nexuscode 1.8.28 (linux/amd64, go1.27.5)`.
