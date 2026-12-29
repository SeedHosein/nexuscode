# QA — v1.8.26 (reasoning effort)

## What changed

- `model.NormalizeEffort` accepts `low`, `medium`, `high`, plus empty/`default` (meaning: send no `reasoning_effort` field) and rejects anything else.
- `Engine.Effort` is validated in `engine.New` and sent on every normal `model.Request`; recovery retries keep the same effort and only use `low` when `providers.<p>.recovery.low_effort` is true.
- Sources and precedence: agent persona (frontmatter `reasoning_effort`, inherited via `extends`, wins over everything) → `--effort`/`--reasoning-effort` → `providers.<name>.reasoning_effort` → top-level `reasoning_effort` → provider default.
- Orchestrated subagents inherit the parent engine effort and an agent's own value overrides it there; Company node engines get the resolved value unless the node's agent overrides it.
- TUI: `/effort` shows the current value, `/effort high` sets it, `/effort default` clears it; `nexuscode tui --effort high` sets the initial value. `/effort` changes apply to the next engine created (new session, company node, workspace switch).
- Config: `config set reasoning_effort high` validates and stores the value; `config set reasoning_effort default` clears it.

## Tests

- `TestSetReasoningEffort` — config set/validation/reset.
- `TestAgentReasoningEffortFrontmatterAndExtends` — frontmatter parse and `extends` inheritance.
- `TestEffortReachesRequests` — engine sends `ReasoningEffort` on the request.
- `TestAgentEffortOverridesRunOptionAndInvalidIsRejected` — persona precedence and invalid-value rejection in `engine.New`.
- `TestPickEffortPrecedence` — flag → provider → config resolution, invalid values fall through.
- `TestSlashEffort` — TUI `/effort` set/show/reset/reject.
- Existing adaptive-recovery tests confirm recovery still applies `low_effort` only in its own retries.
- `go build ./... && go vet ./... && go test ./... -count=1 && go test -race ./... -count=1` all green.
- Native TUI check via agent-terminal: `/effort high`, `/effort`, `/effort default`, invalid value; and `--effort` with a local mock provider confirming the request body carries `reasoning_effort`.
