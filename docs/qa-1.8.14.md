# NexusCode v1.8.14 — terminal workspace QA

Linux amd64, disposable workspaces. Go build and full race suite passed. Native agent-terminal exercises with scripted mock providers covered separate projects, concurrent permission prompts, detaching a running session and reopening its completed transcript, focus-specific drafts, split switching, menu clicks, guarded quit, Company graph and chat tabs, approval/denial, subtree cancellation and CEO follow-up. Resize testing included Company 130×32 → 38×14 → 24×6 → 130×32. A stale-row regression after a failed director turn was fixed. The final integrated race build also passed graph → chat → split and fullscreen draft switch → close smoke checks.

Frame tests cover no output for unchanged content, changed rows, cursor position and shrinking frames. No quantitative display latency claim, exhaustive terminal/mouse matrix, successful live-provider run or native Windows/macOS testing. One preliminary synthetic attempt reached the default OpenAI endpoint and returned 401 before mock selection was pinned.

All 11 published binaries matched SHA256SUMS. Linux amd64 reported 1.8.14 (Go 1.27.5).
