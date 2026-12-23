#!/usr/bin/env python3
"""Offline integrity, generated drift and shared-shell checks (stdlib only)."""
from collections import Counter
from html.parser import HTMLParser
from pathlib import Path
import re
import sys
from urllib.parse import unquote, urlsplit
import sync_docs

ROOT = Path(__file__).resolve().parent
VERSION = sync_docs.VERSION


class Page(HTMLParser):
    def __init__(self, text):
        super().__init__(convert_charrefs=True)
        self.links, self.ids, self.tags = [], [], Counter()
        self.feed(text)

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        self.tags[tag] += 1
        if 'id' in a:
            self.ids.append(a['id'])
        for key in ('href', 'src', 'data-goto'):
            if a.get(key):
                self.links.append(a[key])


def collect_errors(root=ROOT):
    root = root.resolve()
    errors = []
    pages = {p: Page(p.read_text()) for p in root.rglob('*.html')}
    registry, navigation = sync_docs.load_data(root)
    registered = {p['path'] for p in registry}
    actual = {p.relative_to(root).as_posix() for p in pages} - {'index.html'}
    if actual != registered:
        errors.append('page registry differs from HTML inventory: ' + str(sorted(actual ^ registered)))
    for path, page in pages.items():
        text = path.read_text()
        name = path.relative_to(root).as_posix()
        if len(page.ids) != len(set(page.ids)):
            errors.append(name + ': duplicate IDs')
        for link in page.links:
            u = urlsplit(link)
            if u.scheme or u.netloc:
                continue
            if u.path.startswith('/'):
                errors.append(name + ': root-relative link breaks Pages subpath: ' + link)
                continue
            target = (path.parent / unquote(u.path)).resolve() if u.path else path
            if target.is_dir():
                target /= 'index.html'
            if not target.is_relative_to(root):
                errors.append(name + ': link escapes site: ' + link)
            elif not target.exists():
                errors.append(name + ': missing ' + link)
            elif u.fragment and target in pages and unquote(u.fragment) not in pages[target].ids:
                errors.append(name + ': missing fragment ' + link)
        if name != 'index.html':
            for tag in ('header', 'footer', 'main', 'h1'):
                if page.tags[tag] != 1:
                    errors.append(name + f': expected one {tag}, found {page.tags[tag]}')
            for asset in ('docs-shell.css', 'docs-shell.js'):
                if not any(link.endswith(asset) for link in page.links):
                    errors.append(name + ': missing shared ' + asset)
            if len(re.findall(r'data-doc-entry\b', text)) != len(navigation):
                errors.append(name + ': incomplete category navigation')
            if re.search(r'<script(?![^>]*\bsrc=)|<style\b|\bon\w+=', text):
                errors.append(name + ': obsolete inline shell code')
            for region in re.findall(r'<(?:header|footer)\b.*?</(?:header|footer)>', text, re.S):
                if 'v' + VERSION not in region:
                    errors.append(name + ': missing current version in shell')
                for version in re.findall(r'v1\.\d+\.\d+', region):
                    if version != 'v' + VERSION:
                        errors.append(name + ': stale current version ' + version)
        if re.search(r'releases/latest/download/nexuscode-1\.', text):
            errors.append(name + ': invalid release asset naming')
    for path in sync_docs.build(root, check=True):
        errors.append(path + ': generated drift; run sync_docs.py')
    app = root.parent / 'internal/app/app.go'
    if app.exists() and not re.search(r'const Version\s*=\s*"' + re.escape(VERSION) + '"', app.read_text()):
        errors.append('builder VERSION differs from application version')
    return errors


def validate():
    errors = collect_errors()
    for error in errors:
        print('FAIL:', error)
    print(f'{len(list(ROOT.rglob("*.html")))} HTML pages checked; {len(errors)} errors')
    return bool(errors)


if __name__ == '__main__':
    sys.exit(validate())
