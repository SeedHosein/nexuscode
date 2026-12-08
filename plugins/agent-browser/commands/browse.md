Use the browser (agent-browser plugin) to perform this web task: $ARGS

Follow the agent-browser skill's core loop: open the page, run `snapshot -i`,
act on the reported refs (`click @e1`, `fill @e2 "…"`, `press Enter`), verify
with `get url` / `get title` / `get text`, and re-snapshot after every
navigation because refs go stale. Capture a screenshot if it helps the user,
and run `close` when the task is done. Report exactly what you observed —
never invent page content.
