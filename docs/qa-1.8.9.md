# QA scope — v1.8.9

Date: 2026-12-24. This release was validated on Linux amd64 with the Go toolchain
and Chromium available in the workspace.

## Exercised

- Full `go build ./...` and `go test ./... -count=1` after the feature and
  documentation changes.
- OmniRoute (OpenAI-compatible endpoint, model `omniroute-free`) exercised for
  `run`, `ask`, `plan`, `agent`, `architect` and `coder` modes, all bundled
  agents, `team`, `orchestrate` (approved after review rounds) and `company`
  (root plus employee work), including tool calls and file-writing checks.
- DSML parsing and streamed-chat sanitization: unit tests cover mixed text and
  DSML tool calls, plus `Company.Chats()` hiding raw markup while keeping useful
  text.
- Browser permission approval in a real Chromium session served by
  `nexuscode serve`: modal Allow/Always decisions for an ordinary run and a
  Company run, with files created and verified afterward.
- TUI fullscreen startup on a real pty at narrow sizes (24x10, 10x4) and
  100x30 without panics; tests cover the output picker and minimum-size guards.
- `ResumeCompany` continuation tests, permission broker/server route tests and
  workspace modal routing tests.

## Not claimed

- Windows and macOS runtime TUI/desktop behavior (cross-compiled only).
- Every provider model behind OmniRoute; DSML behavior is verified for the
  tested `omniroute-free` route.
- Real-provider evaluation of every agent personality, long-running budget
  behavior or external tool ecosystem.
- A browser permission sidebar; approvals use the modal UI described in the
  Company documentation.
