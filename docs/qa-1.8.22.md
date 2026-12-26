# v1.8.22 verification scope (2026-12-26)

Passed locally with mock providers on Linux amd64:

- Verified `hire` skips the approval prompt in `default` and `acceptEdits`.
- Verified explicit `company` ask and deny rules still prompt and block respectively.
- Verified employee tools still follow their own permission rules.

Published artifacts: downloaded all 11 binaries, checked SHA-256 against SHA256SUMS and ran the Linux amd64 binary with `--version`.
