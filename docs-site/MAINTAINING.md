# Documentation maintenance

Current documentation target: **v1.8.2** (development maintenance update). Historical changelog and requirement-introduction versions are not current-version stamps.

From the repository root:

```sh
python3 docs-site/sync_docs.py   # synchronize navigation + header/footer versions
python3 docs-site/validate.py    # offline HTML links/fragments, IDs, navigation + versions
python3 docs-site/check_downloads.py # optional network check: 11 published asset URLs + HTTP status
python3 -m http.server 8767 --directory docs-site
```

The overview search panel is the canonical ordered guide list. Add pages there, then run the synchronizer. The checker expects 29 guides plus the overview; update its expected count deliberately when adding a guide. The synchronizer and validator's `VERSION` constants must advance with `internal/app/app.go`; do not rewrite historical changelog entries or requirement-introduction badges.

Download links deliberately target the existing published v1.8.1 assets, not the unreleased development version. The landing page refreshes them from the latest GitHub release API when available, retaining usable static links on lookup failure. Refresh the static fallback links to published asset URLs when releasing; the optional network check detects stale fallbacks.

Browser smoke checks: overview and final-page navigation (no console errors), install → update → quick start, company search from any guide, company previous/next chain, builder TUI mode/continue controls, POSIX quoting of apostrophes / `$()` / backticks, pipeline tab selection and arrow keys, and 390px home/testing layouts without horizontal document overflow. Builder output targets POSIX shells, not cmd.exe.
