#!/usr/bin/env python3
"""Offline docs integrity checks. Run: python3 docs-site/validate.py."""
import json
import re
import sys
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import unquote, urlsplit

ROOT = Path(__file__).resolve().parent
VERSION = '1.8.2'

class Page(HTMLParser):
    def __init__(self, text):
        super().__init__(convert_charrefs=True)
        self.links, self.ids = [], []
        self.feed(text)
    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        if 'id' in a:
            self.ids.append(a['id'])
        for key in ('href', 'src', 'data-goto'):
            if a.get(key):
                self.links.append(a[key])

def validate():
    errors = []
    pages = {p: Page(p.read_text()) for p in ROOT.rglob('*.html')}
    indices = []
    for path, page in pages.items():
        text = path.read_text()
        name = str(path.relative_to(ROOT))
        if len(page.ids) != len(set(page.ids)):
            errors.append(name + ': duplicate IDs')
        for link in page.links:
            u = urlsplit(link)
            if u.scheme or u.netloc:
                continue
            target = (path.parent / unquote(u.path)).resolve() if u.path else path
            if target.is_dir():
                target /= 'index.html'
            if not target.exists():
                errors.append(name + ': missing ' + link)
            elif u.fragment and target in pages and unquote(u.fragment) not in pages[target].ids:
                errors.append(name + ': missing fragment ' + link)
        m = re.search(r'window\.__docsNav=(\{.*?\})</script>', text)
        if m:
            try:
                nav = json.loads(m[1])
            except ValueError:
                errors.append(name + ': invalid navigation JSON')
                continue
            indices.append(nav['index'])
            if nav['total'] != 30:
                errors.append(name + ': wrong navigation total')
            if f"{nav['index']} / {nav['total']}" not in text:
                errors.append(name + ': stale visible counter')
            if 'Company mode' not in text:
                errors.append(name + ': missing Company mode navigation')
            for direction in ('prev', 'next'):
                if nav[direction] and f'data-goto="{nav[direction]}"' not in text:
                    errors.append(name + ': button/keyboard navigation differs: ' + direction)
        for region in re.findall(r'<(?:header|footer)\b.*?</(?:header|footer)>', text, re.S):
            for version in re.findall(r'v1\.\d+\.\d+', region):
                if version != 'v' + VERSION:
                    errors.append(name + ': stale current version ' + version)
        if re.search(r'releases/latest/download/nexuscode-1\.', text):
            errors.append(name + ': invalid release asset naming')
    if sorted(indices) != list(range(1, 31)):
        errors.append('navigation indices must cover 1..30 exactly once')
    for filename in ('scripts/build.sh', 'scripts/company_pty_test.py', 'scripts/separators_pty_test.py'):
        if any(filename in p.read_text() for p in pages):
            errors.append('reference to missing script: ' + filename)
    if 'docs-site/commands.html' in (ROOT.parent / 'README.md').read_text():
        errors.append('README uses obsolete command guide path')
    for error in errors:
        print('FAIL:', error)
    print(f'{len(pages)} HTML pages checked; {len(errors)} errors')
    return bool(errors)

if __name__ == '__main__':
    sys.exit(validate())
