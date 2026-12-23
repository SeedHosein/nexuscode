#!/usr/bin/env python3
"""Sync the canonical lowercase-n geometry into offline UI and Pages assets.

Edit logo.svg, then run this script. The 64-unit square has four equal 4-unit
margins; the curved shoulder and two upright stems are paths, never font glyphs.
The embedded page deliberately uses data URIs so installed HTML works alone.
"""
import argparse
import base64
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]


def build(check=False):
    svg = (ROOT / 'internal/ui/assets/logo.svg').read_text()
    uri = 'data:image/svg+xml;base64,' + base64.b64encode(svg.encode()).decode()
    page = ROOT / 'internal/ui/webpage.go'
    text = page.read_text()
    text = re.sub(r'<link rel="icon"[^>]*>\n?', '', text)
    text = text.replace('<title>NexusCode workspace</title>', '<title>NexusCode workspace</title>\n<link rel="icon" type="image/svg+xml" href="' + uri + '">')
    text = re.sub(r'<(?:span|img) class="brand-mark"[^>]*>(?:n</span>)?', '<img class="brand-mark" src="' + uri + '" alt="" aria-hidden="true" width="31" height="31">', text)
    # Remove legacy font metrics, border and layout that made the glyph small.
    text = re.sub(r'\.brand-mark\{[^}]*\}', '.brand-mark{display:block;width:31px;height:31px;flex-shrink:0}', text)
    outputs = {page: text, ROOT / 'docs-site/assets/logo.svg': svg}
    changed = []
    for path, content in outputs.items():
        if not path.exists() or path.read_text() != content:
            changed.append(str(path.relative_to(ROOT)))
            if not check:
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(content)
    return changed


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--check', action='store_true')
    args = parser.parse_args()
    changed = build(args.check)
    print(f'{len(changed)} branding assets ' + ('out of date' if args.check else 'updated'))
    raise SystemExit(int(args.check and bool(changed)))
