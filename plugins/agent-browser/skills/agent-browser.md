---
description: drive a real browser from the agent with the agent-browser CLI — open pages, snapshot interactive elements with refs, click/type/fill, verify, capture, close
---

# agent-browser skill

You have a real browser through the `browser` plugin tool (installed by the
`agent-browser` plugin, powered by the vercel-labs
[agent-browser](https://github.com/vercel-labs/agent-browser) CLI). Use it
whenever the task needs a live page: reading a site that requires rendering,
clicking through flows, filling forms, checking what a page really shows, or
taking screenshots/PDFs.

## How to call the browser

Preferred — the plugin tool (one command per call):

```
<tool>{"name":"browser","args":{"cmd":["open","https://example.com"]}}</tool>
<tool>{"name":"browser","args":{"cmd":"snapshot -i"}}</tool>
<tool>{"name":"browser","args":{"cmd":"click @e1"}}</tool>
```

`cmd` accepts an array or a single string (`"get url"`). Add `"timeout": 30000`
for slow pages (max 55 s; a longer wait needs a second call).

Shell fallback (works everywhere, including Windows cmd and when the plugin
tool cannot run — it needs `sh` + Node.js):

```
agent-browser open https://example.com        # if globally installed
npx -y agent-browser@latest open https://example.com   # otherwise
```

## First-time setup

- The first browser command launches a daemon and downloads Chrome for
  Testing automatically (one time). Pre-fetch it with `agent-browser install`
  (`--with-deps` adds Linux system libraries).
- Diagnose problems with `agent-browser doctor`; upgrade with
  `agent-browser upgrade`.

## Core loop (always this order)

1. `open <url>` — navigate.
2. `snapshot -i` — accessibility tree of interactive elements; each carries a
   ref like `[ref=e1]`. Use `-c` (compact) or `-d <n>` (depth) to shrink big
   pages; plain `snapshot` includes structure, `read` returns plain text.
3. Act on refs: `click @e1`, `dblclick`, `type @e3 "text"`, `fill @e3 "text"`,
   `press Enter`, `hover`, `check`/`uncheck`, `select`, `scroll down`,
   `upload`, `drag`. Semantic/CSS/XPath locators also work, e.g.
   `find role button click --name "Submit"`.
4. Verify: `get url`, `get title`, `get text <sel>`, `get value`, `get attr`,
   `is visible <sel>`, `is enabled <sel>`, `wait <sel|ms>`.
5. Capture when asked: `screenshot [path]`, `pdf [path]`.
6. `close` when done (the daemon exits; an idle headless browser also
   auto-closes after one hour).

## Rules that keep the loop reliable

- Refs describe the page at snapshot time. After navigation or any DOM
  change, take a new `snapshot -i` before using refs again — stale refs fail.
- One command per call; the CLI prints `✓`/errors per command. Failed or
  unknown commands exit non-zero with an explanation — adjust, don't guess.
- Parallel tabs: `tab new <url>`, `tab list`, `tab close <n>`. Isolated
  parallel sessions: prefix commands with `--session <name>` (each session
  gets its own daemon and browser).
- State: `cookies`, `storage local|session`, `set viewport <w> <h>`,
  `set offline on|off`, `set headers <json>`. Console/errors when debugging:
  `console`, `errors`.
- Never type credentials into a page unless the user explicitly asked;
  report what a page shows instead of assuming.

## Going deeper

The CLI ships version-matched skills: `agent-browser skills get core`
(overview + patterns), `--ref commands` (full command list), `--full`,
`skills list` (specialized: electron, slack, dogfood, vercel, …). Load one
through the browser tool when a task outgrows this file.
