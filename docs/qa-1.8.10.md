# QA scope — v1.8.10

Date: 2026-12-25. This release was validated on Linux amd64 with the Go toolchain
and Chromium available in the workspace.

## Exercised

- Full `go build ./...` and `go test ./... -count=1` after the feature and
  documentation changes.
- Company graph layout unit tests: two-node and four-node trees verify depth
  columns, parent centering, stage width/height and node coordinates.
- Workspace behavior tests run the embedded page script against a DOM stub and
  assert node statuses, the `N nodes · x done · y failed` header, legend chips,
  stage geometry, selected state and the active SVG edge.
- Real Chromium check (`internal/ui/workspace_browser_test.cjs`) with mocked
  company APIs: the graph renders visible tree items, one SVG edge, the status
  header, two legend chips, root-to-child left-to-right geometry and an active
  edge after keyboard selection.
- Live smoke of the rebuilt binary served over HTTP with the 8-node
  `visual-fixture` workspace company: graph cards, edges, root emphasis, legend
  and the `Company / visual-fixture` session label rendered in Chromium; web
  and desktop GUI screenshots were reviewed.
- Existing company execution, continuation, permission and UI tests remain green;
  no API or engine semantics changed in this release.

## Not claimed

- Windows and macOS runtime desktop/TUI behavior (cross-compiled only).
- A full Markdown renderer, raw DSML streaming cleanup or any other previously
  reported product issue outside the Company graph redesign.
- Exhaustive visual regression across every theme, viewport or future company
  tree shape; layout is verified for the tested fixtures.
- Very large company graphs beyond the configured max-depth/max-agents caps;
  the graph scrolls inside its frame but was not stress-tested at the caps.
