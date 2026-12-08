# agent-browser plugin (nexuscode hub payload)

This directory is the official-store payload for:

```
nexuscode plugin install agent-browser
```

It gives the nexuscode agent a real browser through the
[vercel-labs/agent-browser](https://github.com/vercel-labs/agent-browser) CLI
(fast, agent-first browser automation). Nothing from that npm package is
vendored here — the plugin provisions it on demand.

## Fully automatic, fully isolated (no separate install)

`plugin install agent-browser` needs **nothing pre-installed** except
Node.js ≥ 20 (node + npm). The install hook and the tool itself provision a
private runtime **inside the installed plugin directory**:

```
<plugin-dir>/.runtime/
├── ab/            the vendored agent-browser CLI (npm prefix)
├── home/          scoped HOME for every child process
│   └── .agent-browser/   agent-browser state, sockets and the downloaded
│                         Chrome for Testing binary live here
├── npm-cache/     npm download cache
├── setup.lock     bootstrap lock (staleness-guarded)
└── setup.log      browser download log
```

Every child process runs with `HOME` pointed at `.runtime/home` (and the
daemon socket dir at `.runtime/sock`, keeping unix-socket paths short), so
state, sockets and the ~170 MB Chrome for Testing download never touch
`~/.agent-browser`, `~/.cache` or the npm cache — the runtime is isolated
from the whole system and shared by all tools/agents of this plugin only.

**Removing the plugin removes everything it downloaded**: `nexuscode plugin
remove agent-browser` deletes the plugin directory, which *is* the runtime.
There is no residue outside `.runtime` to clean up by hand.

If the machine was offline at install time, the first tool call transparently
retries the setup (CLI vendoring is quick; the browser download continues in
the background across calls and every retry resumes automatically).

## What gets installed

| File | Role |
|---|---|
| `bin/browser-tool.sh` + `bin/browser-tool.js` | executable plugin tool `browser` (JSON-stdio protocol; resolves the vendored CLI, scopes HOME, manages bootstrap) |
| `bin/preflight.sh` | `install`/`remove` lifecycle hook (provisions `.runtime`, non-fatal) |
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
nexuscode plugin call agent-browser browser doctor      # diagnostics, no browser wait
nexuscode plugin call agent-browser browser skills get core
```

`plugin.json` checksums cover every payload file; the `.runtime` tree is
generated at install/first-use time and is not part of the verified payload.

Windows note: the tool trampoline is POSIX `sh`; on Windows run nexuscode
sessions inside Git Bash so `sh` resolves.

## Requirements

- Node.js ≥ 20 with npm (the only prerequisite; everything else auto-downloads
  into the plugin runtime).
- Linux: if Chrome for Testing fails to launch over missing system libraries,
  install the usual headless-Chrome deps once at OS level (e.g. Debian:
  `apt-get install -y libnss3 libnspr4 libatk1.0-0 libatk-bridge2.0-0
  libcups2 libdrm2 libxkbcommon0 libxcomposite1 libxdamage1 libxfixes3
  libxrandr2 libgbm1 libasound2`) — OS libraries are the one thing a
  userspace plugin cannot vendor.
- macOS / Windows: no extra system packages needed.
