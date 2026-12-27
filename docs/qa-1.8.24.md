# NexusCode v1.8.24 QA

Linux amd64, agent-terminal, disposable projects and scripted mock provider:

- Before the fix, `tui --fullscreen --max-steps 150` stopped the Director at 25. Afterward 149 read calls and a final answer on step 150 succeeded.
- Reopened the same Company under a new limit of 3: the Director stopped at 3. Without a flag the default remained 25.
- Classic and fullscreen normal turns with a limit of 3 each recorded three tool results.
- Build, uncached Go tests and race tests passed. No external provider, custom agent profile or other OS exercised.

Published 2026-12-27: verified all 11 binaries against SHA256SUMS and confirmed `--version` on the downloaded Linux amd64 executable.
