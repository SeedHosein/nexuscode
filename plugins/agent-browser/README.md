# agent-browser plugin (nexuscode hub payload)

This directory is the official-store payload for:

```
nexuscode plugin install agent-browser
```

It gives the nexuscode agent a real browser through the
[vercel-labs/agent-browser](https://github.com/vercel-labs/agent-browser) CLI
(fast, agent-first browser automation). The install hook runs synchronously. It installs `agent-browser@0.45.1` under
`.runtime/ab`, runs its `install` command and checks the downloaded Chrome
for Testing executable before marking the runtime ready. Download or setup
failures return a nonzero hook status. Fix the error and reinstall; tool calls
never bootstrap dependencies or fall back to a global CLI.

## Requirements and isolation

- Network access for npm and Chrome for Testing, POSIX `sh`, and Chrome's
  system libraries. No OS packages are installed or removed.
- Node.js 22+ and npm are reused from PATH when available. On Linux amd64,
  if either is missing or Node is too old, the hook downloads Node.js 22.22.0
  from nodejs.org, verifies its pinned SHA-256 before extraction, and uses
  `.runtime/node` instead. This requires curl, tar, xz and sha256sum.
- Browser data, HOME, sockets and caches (including npm) are private to
  `<plugin-dir>/.runtime`. Chrome may use the caller's temporary directory
  for short-lived files when the private path is too long for Unix sockets.
- `nexuscode plugin remove agent-browser` deletes the plugin directory and
  its runtime. It leaves external Node, npm, CLIs and browsers untouched.

## What gets installed

| File | Role |
|---|---|
| `bin/browser-tool.sh` + `bin/browser-tool.js` | executable plugin tool `browser` (JSON-stdio protocol; resolves the vendored CLI, uses installed runtime) |
| `bin/preflight.sh` | `install`/`remove` lifecycle hook (provisions `.runtime` via `bin/runtime.sh`) |
| `skills/agent-browser.md` | the core-loop skill the agent loads |
| `agents/web-driver.md` | `web-driver` subagent specialized in web tasks |
| `commands/browse.md` | `/browse <task>` slash command (FR-12.7 flagship pattern) |

## Using it

From the agent:

```
<tool>{"name":"browser","args":{"cmd":["open","https://example.com"]}}</tool>
<tool>{"name":"browser","args":{"cmd":"snapshot -i"}}</tool>
<tool>{"name":"browser","args":{"cmd":"click @e1"}}</tool>
```

From the shell:

```
nexuscode plugin call agent-browser browser open https://example.com
nexuscode plugin call agent-browser browser doctor      # diagnostics
nexuscode plugin call agent-browser browser skills get core
```

`plugin.json` checksums cover every payload file; the `.runtime` tree is
generated at install time and is not part of the verified payload.
