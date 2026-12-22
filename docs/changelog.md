# Changelog

## v1.8.2 (unreleased maintenance update)

- Fix races in company-mode employee execution and saved state.
- Allocate session IDs safely under concurrent creation.
- Fix remote runner state races and provider/model routing. Runner jobs serialize session lifecycles to preserve shared histories; continuation resolves against the original project before entering a Git worktree.
- Handle CORS preflight requests before Basic authentication.
- Remove the unsupported `--open` argument from GUI desktop launchers.
- Harden dashboard HTML rendering and error reporting; improve keyboard accessibility, labels and mobile layouts.
- Fix fullscreen word wrapping and wide-character measurement, prevent footer collisions, and collapse the sidebar automatically on narrow terminals.
- Validate documentation links and current-version synchronization before GitHub Pages deployment.
- Repair documentation download links, navigation/search, CLI reference and examples, command-builder quoting and current-version stamps.

This entry describes the coordinated maintenance fixes, not a test-run report. Run the repository tests and `python3 docs-site/validate.py` to validate your checkout. Historical release notes remain in the website's Version changes section.
