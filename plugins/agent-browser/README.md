# agent-browser plugin (nexuscode hub payload)

This directory is the official-store payload for:

```
nexuscode plugin install agent-browser
```

It teaches the nexuscode agent to drive a real browser through the
[vercel-labs/agent-browser](https://github.com/vercel-labs/agent-browser) CLI
(fast, agent-first browser automation; installed separately — nothing from
that npm package is vendored here).

## What gets installed

| File | Role |
|---|---|
| `bin/browser-tool.sh` + `bin/browser-tool.js` | executable plugin tool `browser` (JSON-stdio protocol: `{"cmd":[…]}` in, `{"ok","result"}` out) |
| `bin/preflight.sh` | `install`/`remove` lifecycle hook (informational preflight, non-fatal) |
| `skills/agent-browser.md` | the core-loop skill the agent loads |
| `agents/web-driver.md` | `web-driver` subagent specialized in web tasks |
| `commands/browse.md` | `/browse <task>` slash command (FR-12.7 flagship pattern) |

## Requirements

- Node.js 20+ on PATH for the plugin tool (`sh` for the trampoline). Without
  them the tool reports a clear error and the CLI stays reachable through the
  builtin shell: `npx -y agent-browser@latest <command>`.
- The first browser command downloads Chrome for Testing automatically; or
  run `agent-browser install` in advance. `agent-browser doctor` diagnoses.

## Lifecycle

```
nexuscode plugin install agent-browser     # from the official store (this repo)
nexuscode plugin call agent-browser browser get url
nexuscode plugin update agent-browser
nexuscode plugin remove agent-browser      # removes the payload; CLI state (~/.agent-browser) stays
```

Inside a session the plugin provides: tool `browser`, skill `agent-browser`,
agent `web-driver` and slash command `/browse`.
