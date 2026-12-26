# Agent Terminal · Linux amd64

`nexuscode plugin install agent-terminal` installs the private native PTY tool, embedded DejaVu Sans Mono, `agent-terminal` skill and `terminal-driver` agent. Requires standard Linux shell utilities including gzip and a working /dev/pts. No Rust, Python, system font installation or service needed. Host commands run as you; approve only trusted batches.

```sh
nexuscode plugin call agent-terminal terminal '{"steps":[{"action":"create","cmd":["echo","ready"]},{"action":"wait","text":"ready"},{"action":"read"}]}'
nexuscode plugin remove agent-terminal
```

Each call owns its sessions. Removal deletes local runtime and captures in `shots/`, never a PATH installation. See [skill](skills/agent-terminal.md). For continuous native JSON-lines use `.runtime/agent-terminal` without flags and send `quit` on completion.

Maintainers: `sh build.sh` packages the pinned [MIT upstream](https://github.com/SeedHosein/agent-terminal/tree/4277d6332b4103accb88e3ba0fe92d04c6538827) with `adapter.rs` and embedded font. Refresh manifest checksums after rebuilding. See LICENSE and FONT-LICENSE.
