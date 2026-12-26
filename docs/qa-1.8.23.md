# v1.8.23 verification scope (2026-12-26)

Passed on Linux amd64:

- Real fullscreen TUI via agent-terminal, using a synthetic saved run in a disposable workspace: 9 agents (7 done, 1 failed, 1 stopped), graph selection, resize from 120 to 75 columns and back, failed agent chat, split and focus change.
- Regression tests cover inspector clicks, error priority, status visibility, pinned chat headers, attribution, empty chat and narrow layout.
- Documentation sync, validation (35 pages), build, uncached Go tests, race tests and release gate.

No external model or non-Linux runtime was exercised.

Published artifacts: downloaded all 11 binaries, checked SHA-256 against SHA256SUMS and ran the Linux amd64 binary with `--version`.
