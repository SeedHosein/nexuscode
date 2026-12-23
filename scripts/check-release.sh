#!/usr/bin/env bash
# Reproduce the release gate locally: bash scripts/check-release.sh [vX.Y.Z]
set -euo pipefail
cd "$(dirname "$0")/.."
test -z "$(gofmt -l .)" || (gofmt -l . && exit 1)
python3 - "${1:-}" <<'PY'
import pathlib
import re
import sys
sys.path.insert(0, 'docs-site')
import sync_docs
import validate
root = pathlib.Path('.')
version = re.search(r'const Version = "([^"]+)"', (root / 'internal/app/app.go').read_text())[1]
assert version == sync_docs.VERSION == validate.VERSION, 'application/docs version mismatch'
assert not sys.argv[1] or sys.argv[1] == 'v' + version, 'release tag differs from application version'
for name in ('README.md', 'docs/roadmap.md', 'docs/changelog.md', 'docs-site/index.html',
             'docs-site/MAINTAINING.md', 'docs-site/content/docs/index.tpl',
             'docs-site/content/spec.tpl', 'docs-site/content/coverage.tpl'):
    assert 'v' + version in (root / name).read_text(), 'missing current version: ' + name
assert (root / ('docs/qa-' + version + '.md')).is_file(), 'missing current QA report'
PY
python3 docs-site/sync_docs.py --check
python3 docs-site/validate.py
go build ./...
go vet ./...
go test ./internal/...
