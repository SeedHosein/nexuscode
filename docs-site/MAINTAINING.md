# Documentation maintenance

Current documentation target: **v1.8.18**, matching the application version. Historical changelog and requirement-introduction versions must remain historical.

## Sources and generated output

The non-home site is a **stdlib-only build-time shell**, not a client-side include system. All 34 non-home HTML pages are generated and checked in so GitHub Pages and readers with JavaScript disabled get complete content, headers, footers, categories, active links and previous/next links immediately.

| Source | Responsibility |
| --- | --- |
| `templates/page.tpl` | One document structure, asset references and content slot |
| `templates/header.tpl`, `templates/footer.tpl` | Shared non-home chrome |
| `navigation.json` | Single ordered list of 30 guides (including overview), plus specification/testing; titles, categories and search keywords |
| `pages.json` | Output inventory, page titles/descriptions and canonical targets for compatibility pages |
| `content/**/*.tpl` | Authored page bodies, at paths matching the HTML output |
| `docs-shell.css`, `docs-shell.js` | Shared responsive shell and progressive search enhancement |
| `app.css`, `style.css` | Existing content styles and local fonts/utilities |

Do not edit generated non-home `*.html` directly. Do not scrape the rendered overview to derive navigation. `.tpl` bodies deliberately are not HTML-page enumeration targets. The root `index.html` and its landing interactions remain separately maintained; the builder never writes them. The old landing `site.js` is not loaded on non-home pages.

To add a guide: author its `content/<path>.tpl`, register its metadata in `pages.json`, then add one entry to `navigation.json` in the desired category/order. All categories, search entries, active states and pagination derive from that entry. Search covers titles, category names and curated keywords (not full-text body indexing). Compatibility URLs retain canonical links and visible continuation links in the common shell, rather than auto-redirecting before readers can interact with the page.

## Build and verify

From the repository root:

```sh
python3 docs-site/sync_docs.py
python3 docs-site/sync_docs.py --check # read-only drift check; exits nonzero if stale
python3 -m unittest discover -s docs-site -p 'test_*.py'
python3 docs-site/validate.py
python3 docs-site/check_downloads.py # optional published-asset network check
python3 -m http.server 8767 --directory docs-site
```

A second sync must report **0 generated pages updated**. Validation checks all HTML links/assets/fragments, duplicate IDs, Pages-subpath compatibility, exact source/output inventory, shared shell/asset presence, one header/footer/main/h1 per non-home page, inline-script regressions, navigation completeness, generated drift and application-version agreement. Tests exercise read-only drift detection, rebuild idempotence, home isolation, escaping and deliberately broken pages. Only Python's standard library is needed.

`VERSION` lives in `sync_docs.py` and is imported by the validator. Advance it with `internal/app/app.go` only when the application version advances. Update current-version body copy deliberately; never globally replace historical release notes or requirement badges. Download URLs and visible filenames are pinned together to verified published v1.8.7 assets. Promote them only after a successful release workflow and verification of all platform downloads; do not rewrite only URLs at runtime.

## Release preflight

Run `bash scripts/check-release.sh v1.8.18` with the supported Go toolchain on PATH. This is also the release workflow gate: it checks formatting, tag/application/docs agreement, current body sources, QA-report presence, generated drift, links, build, vet and internal tests. Run `go test -count=1 ./...` separately for full command regressions. Use a new version-bearing commit and new tag for corrected releases; never force-move failed historical tags.

## Shared logo

The canonical lowercase `n` is `internal/ui/assets/logo.svg`: a filled vector path in a 64×64 viewBox with equal 4-unit margins. It never depends on fonts, external symbols or scripts. Edit that source, then run `python3 internal/ui/assets/sync_branding.py` before the docs sync. The generator copies the identical SVG to `docs-site/assets/logo.svg` and embeds base64 data URIs for the workspace brand and favicon; installed/offline workspace HTML therefore needs no extra asset route. Docs home and nested header/favicon URLs use the local SVG. `sync_branding.py --check`, `test_branding.py` and the UI Go branding test catch drift or missing dependencies. The optional `internal/ui/branding_browser_test.cjs` measures the rendered geometry, checks offline decoding and captures actual live top-left branding (set `NEXUS_PLAYWRIGHT` and run a local server on port 18787, or set `NEXUS_UI_URL`).

## Browser checks

Serve under both `/` and a Pages-like `/nexuscode/` prefix. Check overview, company, final guide, specification, testing and both compatibility URLs at desktop and 390px widths. Confirm:

- Identical non-home header/footer, correct active top-level link and current guide highlight.
- Search title/topic queries, category + query intersection, clear filters and no-result message/count.
- Ctrl/Cmd+K opens and focuses search; Down/Enter enters results; Up/Down/Home/End traverse results; Escape returns to search or clears filters. Native Tab and Enter remain usable throughout.
- Mobile Site navigation and Browse documentation disclosures expand/collapse; a search shortcut opens a closed browser.
- With JavaScript disabled, all categories and links are visible and both mobile disclosures work natively; search controls are hidden rather than inert.
- No horizontal document overflow, missing assets or console errors; copy controls still work on HTTPS/localhost.

On the homepage, verify Version changes shows exactly one card initially, Show more reveals all older cards and becomes Show less, and collapsing restores one card. Repeat at desktop and 390px widths, with keyboard activation and JavaScript disabled; preserve timeline alignment and avoid horizontal overflow.

Landing builder, pipeline tabs, download fallback and home mobile tests remain separate checks. Real browser testing is required in addition to the offline checks.