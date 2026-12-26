# Writing nexuscode plugins & publishing to the store

Everything a plugin can add — executable tools, agents, skills, slash
commands, per-plugin `AGENTS.md` guidance and lifecycle hooks — lives inside
one folder with a `plugin.json` manifest. The core never imports
plugin-specific names: installing a plugin wires its files into the
registries, removing it leaves no trace. The official store includes
`hello-nexus` (minimal demo), `agent-browser` (isolated browser) and
`agent-terminal` (Linux amd64 only). The latter provides the `terminal` tool,
`agent-terminal` skill and `terminal-driver` agent.

```sh
nexuscode plugin install agent-terminal
nexuscode plugin remove agent-terminal
```

Installation includes all runtime dependencies. Removal deletes the plugin's
private dependencies and preserves pre-existing and shared installations.

```
nexuscode plugin install <name|./folder|tar.gz|git>
nexuscode plugin search <query>       # hub search (category / --verified filters)
nexuscode plugin info <name>          # hub entry + resolved hub
nexuscode plugin list                 # installed, both scopes
nexuscode plugin call <plugin> <tool> [tokens…]
nexuscode plugin update [<name>]      # re-install plugins with an origin
nexuscode plugin remove <name>
```

## 1. Minimal plugin

```
hello/
├── plugin.json
├── bin/tool.sh
├── skills/how-to.md
├── agents/helper.md
└── commands/fmt.md
```

`plugin.json`:

```json
{
  "name": "hello",
  "version": "1.0.0",
  "description": "one-line description shown by plugin search",
  "tools": [
    { "name": "echo", "bin": "bin/tool.sh",
      "schema": "echo(...tokens) — joins tokens and echoes them" }
  ],
  "hooks": {
    "install": "echo 'hello installed'",
    "remove":  "echo 'hello removed'"
  },
  "checksums": {
    "bin/tool.sh":   "<sha256>",
    "skills/how-to.md": "<sha256>",
    "agents/helper.md": "<sha256>",
    "commands/fmt.md":  "<sha256>"
  }
}
```

Install and exercise it:

```
nexuscode plugin install ./hello
nexuscode plugin call hello echo it works        # {"ok":true,"result":"…"}
```

Inside a session the tool registers as `echo` in the agent's tool registry,
`skills/how-to.md` becomes a loadable skill, `agents/helper.md` becomes a
subagent, and `commands/fmt.md` becomes the `/fmt` slash command. `plugin
remove hello` deletes the directory (which is everything the plugin added).

## 2. Manifest reference (`plugin.json`)

| Field | Type | Meaning |
|---|---|---|
| `name` | string, required | unique id used by install/call/remove |
| `version` | string | semver-ish; shown in search, recorded in `.origin` |
| `description` | string | one line for the hub/search output |
| `tools` | list | executable plugin tools (§3) |
| `hooks` | object | `install`/`update`/`remove`/`enable`/`disable` shell commands (§6) |
| `checksums` | map | `file → sha256`; every listed file is verified **before** install (§8) |
| `signature` | string | base64 ed25519 signature over the manifest (§8) |
| `min_core_version` | string | refuse installs on older cores |

Version pinning: `nexuscode plugin install name@1.2.0` resolves that version
from a hub whose index lists it.

## 3. Executable tools (JSON-stdio)

A tool is any executable the core runs as `<bin> --nexus-tool`:

- **stdin** — one JSON object: `{"name":"<tool>","args":{…}}`
- **stdout** — one JSON object: `{"ok":true,"result":<any>}` or
  `{"ok":false,"error":"…"}`; anything else on stdout is ignored

`args` carries either the agent's structured arguments or, for
`plugin call`, the forwarded tokens as `{"args":["open","example.com"]}`.
Keep results under a few KB (the core truncates long output) and finish
within the core's 60 s tool cap. `build` on a tool entry is a shell command
run at installation if `bin` is missing. Install fails without an executable. Tools run with the plugin dir as cwd; treat every argument as
untrusted input and never `eval` it.

`bin/tool.sh` reference implementation:

```sh
#!/bin/sh
# JSON-stdio: {"name","args"} in, {"ok","result"} out.
payload=$(cat)
msg=$(printf '%s' "$payload" | grep -o '"args":\[.*\]' | cut -c9- | tr -d '[]"')
printf '{"ok":true,"result":"hello says: %s"}\n' "${msg:-nexuscode}"
```

## 4. Slash commands (`commands/*.md`)

Each `commands/<name>.md` becomes a `/name` slash command in the REPL
(classic and fullscreen; Tab completes them like built-ins). The body is sent
to the agent as a prompt with `$ARGS` replaced by whatever the user typed
after the command:

```md
Call the hello echo tool with the message: $ARGS. Report the output verbatim.
```

Commands disappear automatically when the plugin is removed — registration
and dispatch need no core changes (covered by `TestPluginCommandsRegisteredAndDispatched`).

## 5. Agents and skills

`agents/<name>.md` — front matter selects mode and tools:

```md
---
description: what this subagent is for
mode: coder
tools: read, glob, grep, list, bash
---
You are <name>. …
```

`skills/<name>.md` — a capability guide the agent loads on demand:

```md
---
description: when/how to use this capability
---
1. …
```

A plugin may also ship an `AGENTS.md`; its conventions apply while the plugin
is installed.

## 6. Lifecycle hooks

Hooks are shell commands run with `sh -c` inside the plugin directory.
An `install` hook must return nonzero on setup errors. That fails the install
rather than issuing a warning. Order: `install` after files land and checksums verify; `update`
after a re-install from the hub; `remove` **before** the directory is
deleted; `enable`/`disable` around the `.disabled` marker. Provenance is
written to `.origin` (hub, path, version, time) — `plugin update` uses it to
re-install from the same place.

## 7. Scopes and hub resolution

Installed plugins live in two scopes, both scanned for manifests:

| Scope | Directory |
|---|---|
| project | `<workspace>/.nexuscode/plugins/<name>` |
| global | `~/.config/nexuscode/plugins/<name>` (`XDG_CONFIG_HOME` respected) |

Hub lookup for `plugin install <name>` tries, in order:

1. **config hubs** — `plugin_hubs` in `config.json` (list of local dirs)
2. **the official hub** — resolved as `NEXUSCODE_PLUGIN_HUB` env →
   `plugins/` next to the working directory → `plugins/` next to the binary →
   upward search for `plugins/index.json` (a repository checkout works
   everywhere)
3. **the remote store** — when no local hub exists, the store is materialized
   from a GitHub repository archive (§9), so a standalone release binary can
   `plugin install agent-browser` with no checkout

## 8. Checksums and signing

- `checksums` map every payload file to its sha256. Install verifies all of
  them against the source before copying — a mismatch aborts with
  `checksum mismatch for <file> (tampered or corrupted payload)`.
  Generate: `sha256sum bin/tool.sh skills/how-to.md …` and paste the hex.
- Signing (optional but recommended for published plugins): put a base64
  ed25519 public key into `config.json` under `plugin_trust` and ship the
  base64 signature of the manifest in `signature`. Untrusted signatures
  refuse to install; pin a publisher to silence the warning.
- The generated runtime of a heavy plugin (§10) is deliberately **not** part
  of the checksummed payload — it is created after install.

## 9. The official store & remote hubs

The store is the repository's `plugins/` directory: `index.json` lists
entries, one directory per plugin.

```json
{ "plugins": [
  { "name": "agent-browser", "version": "1.0.0",
    "description": "Drive a real browser from the agent…",
    "path": "agent-browser", "category": "developer",
    "verified": true, "downloads": 128 }
] }
```

`path` is the directory relative to `plugins/`; `category` and `verified`
power the search filters (`plugin search browser`, `--verified`,
category filter). When no local hub exists, the store is fetched over the
network: the repository archive (default branch, or a `@ref` pin) is
extracted once into the machine-local store cache and reused for **15
minutes** before being fetched again. Environment:

| Variable | Effect |
|---|---|
| `NEXUSCODE_PLUGIN_STORE` | override the whole spec: `github:owner/repo@tag`, a `https://…/store.tar.gz` URL, a local `.tar.gz`, or `off` to disable the fallback |
| `NEXUSCODE_REPO` | override just the repository (`owner/repo`) |
| `NEXUSCODE_PLUGIN_HUB` | force a specific local hub directory |

`plugin update` re-reads the hub after the TTL, so store changes flow to
users on their next update.

## 10. Heavy dependencies: the isolated-runtime pattern

Plugins may need third-party engines (browsers, language servers, runtimes).
Keep the core plugin-agnostic and the machine clean by provisioning them
**inside the installed plugin directory**, never system-wide:

1. Scope every child process' environment at the plugin dir: set `HOME`
   (and cache dirs like `npm_config_cache`) to paths under `<plugin>/.runtime/`.
   Watch OS limits too — unix sockets cap at ~103 bytes, so give daemons a
   short socket dir inside the runtime (agent-browser:
   `AGENT_BROWSER_SOCKET_DIR=<plugin>/.runtime/sock`).
2. Provision and verify the complete runtime in the `install` hook. Wait
   for downloads to finish and propagate errors. For `agent-browser`, both
   the CLI and Chrome for Testing must be ready before installation succeeds.
3. Checksum only the payload files; the runtime tree is generated, not
   shipped.
4. Removal then deletes every downloaded byte automatically — the runtime
   lives inside the directory `plugin remove` deletes.

`plugins/agent-browser` is the reference implementation: it vendors the
vercel-labs agent-browser CLI under `.runtime/ab`, downloads Chrome for
Testing under `.runtime/home/.agent-browser` (via a scoped `HOME`), and is
completely self-contained — no global install, no `~/.cache` writes, and
`plugin remove` erases ~450 MB of runtime in one step.

## 11. Publishing checklist

1. Build the payload: `plugin.json` (name/version/description/tools/hooks),
   tools, skills, agents, commands, optional `AGENTS.md` and a plugin
   `README.md`.
2. `chmod +x` every executable, then fill `checksums` from
   `sha256sum` over **every payload file** (including `README.md`).
3. Test locally from a clean workspace:
   `nexuscode plugin install ./your-plugin` → `plugin call …` → slash
   command → `plugin remove` leaves nothing.
4. Add an `index.json` row (name, version, description, path, category,
   `verified` only after review) — the row must match the manifest.
5. Open a PR to the store repository. After merge, every user gets it via
   the remote store: `plugin install <name>` (and `@version` pins work).
6. Bumping a version? Update both the manifest and the index row, refresh
   checksums, and keep old `@x.y.z` resolvable by listing the new row only
   (the hub serves the latest; pins resolve against hub listings).

## 12. Security notes

- Treat tool arguments as untrusted; never interpolate them into shell
  commands without quoting.
- Hooks and tools run with the user's privileges — document what they
  download and where it lands (the store review expects the isolated-runtime
  pattern for anything heavy).
- Never ship secrets in payloads; resolve credentials through the core's
  credential store instead.
- `plugin remove` is the cleanup contract: if your plugin writes outside its
  directory despite §10, its `remove` hook must clean those files itself.
