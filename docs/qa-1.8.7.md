# v1.8.7 verification scope

Date: 2026-12-23. Status: **v1.8.7 published**. Release run `51342355334` and Pages run `51342348532` succeeded for commit `6cb5c20` (main and tag pushed). The coordinating pass downloaded all 12 release assets, verified all 11 platform binaries against `SHA256SUMS`, and executed the native Linux amd64 binary: `1.8.7`. Homepage downloads now target v1.8.7. Historical QA reports describe their own releases, not this checkout.

## Changes and acceptance scope

- Canonical lowercase **n** identity: one vector path in a 64×64 view box, centered with four-unit margins on each side. The installed offline web/GUI workspace, documentation headers and favicons share the mark; generated raster assets are derived from it without remote fonts or CDN dependencies.
- Classic terminal: quieter n banner, session and provider/model context, compact command hints.
- Fullscreen: open transcript, dedicated composer, model/mode status and contextual hints; input tail remains visible while editing long prompts. Completion placement and adaptive Commands menus keep suggestions and selection visible rather than clipping them below the transcript.
- Company: separate identity/navigation/task/status rows, selected-node graph windowing, chat tabs and per-pane scrolling. Wide split chats collapse to the focused pane on narrow terminals and restore side-by-side layout when widened.
- Input lifetime: fullscreen/company readers stop and join before another surface takes stdin. Linux native-terminal transition evidence covers classic → company → classic, graph selection, chat opening, split/focus changes and exit. This is a local input/rendering check, not a real-model company execution test.

## Integration verification reported by the coordinating pass

The coordinating integration pass reports successful `go test -race ./...`, `go vet ./...` and `go build ./...`, plus actual rendered offline-branding and workspace browser checks. These were not rerun by the documentation recovery worker. The workspace browser suite uses intercepted API fixtures; it checks rendered interactions, not live inference or real-server persistence. Offline branding checks exercise the installed local assets rather than assuming that inline SVG source proves browser rendering.

Native-terminal evidence includes classic startup; fullscreen help, completion and menu states; 120×32 → 50×26 → 120×32 resizing; selected Commands rows through resize; company graph, saved chats, tabs, split focus and return to classic. Evidence manifests and paired terminal-buffer images/text were retained privately for integration review, not published with local session data. A terminal-buffer renderer does not establish every desktop terminal's font/shaping behavior.

Windows and Darwin TUI test targets were **cross-compiled only**. No native Windows console, macOS terminal or native GUI-shell runtime verification is claimed. No new authenticated provider inference or clipboard-platform coverage is claimed.

## Independent review follow-up

Two viewport regressions found in independent review were reproduced with failing tests and fixed before release: company mouse hit-testing now shares the graph renderer's visible-row mapping (log and footer rows cannot open agents), and fullscreen fits five- and six-row terminals without moving the composer off its cursor row. Native Linux PTY checks verified editing at both short heights; company mouse behavior was checked with rendered-frame/SGR-input regression tests, not a live PTY mouse capture.

## Documentation recovery checks

Observed documentation recovery results:

- `python3 docs-site/sync_docs.py`: 34 generated pages updated.
- `python3 docs-site/sync_docs.py --check`: 0 generated pages out of date.
- `python3 docs-site/validate.py`: 35 HTML pages checked; 0 errors.
- `python3 -m unittest discover -s docs-site -p 'test_*.py'`: 11 tests passed (documentation and branding regressions).

These checks cover generated shell versions, local links/assets, generation idempotence, the closed historical-release disclosure and canonical branding synchronization. They do not replace native-platform or real-provider tests.

## Competitor research boundary

The no-login study used real native-terminal PTYs, not reconstructed screenshots:

- **OpenCode 2.6.6:** startup, searchable grouped command palette, settings with current values and selected-setting help, empty project session picker, Help and free-model picker were reachable. Narrow Help resize was observed; tab/split lifecycle, populated history and model execution were not tested.
- **OpenAI Codex 0.180.0:** authentication chooser and visible selection movement only. Interactive palette/history/settings were blocked by the tested unauthenticated startup path; CLI help is not post-login TUI evidence.
- **Claude Code 2.1.357:** theme onboarding with preview and authentication chooser, including visible selection movement. Post-login palette/history/settings were not reachable.

No competitor credentials were entered, login methods activated or model prompts submitted. Research proposals (shared searchable registry, extra history synonyms and policy controls) are not claims of shipped NexusCode behavior. OpenCode reused its installed environment after isolated startup hit an occupied service port; observed settings are not clean-room factory defaults.
