#!/usr/bin/env python3
"""Synchronize static docs navigation and current-version chrome.
Run after adding/reordering pages: python3 docs-site/sync_docs.py
Navigation order comes from the overview's search panel; historical release notes
and requirement introduction versions are deliberately left alone.
"""
import html
import json
import os
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parent
VERSION = '1.8.2'
overview = ROOT / 'docs/index.html'
source = overview.read_text()
panel = re.search(r'<div id="tn-panel".*?(?=<div class="relative)', source)
# The panel closes immediately before the search shortcut row. Extract by balanced divs.
start = source.index('<div id="tn-panel"')
depth = 0
end = start
for m in re.finditer(r'</?div\b[^>]*>', source[start:]):
    depth += -1 if m[0].startswith('</') else 1
    if depth == 0:
        end = start + m.end()
        break
template = source[start:end]
from html.parser import HTMLParser
class Links(HTMLParser):
    def __init__(self):
        super().__init__(); self.items = []; self.label = None
    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        if tag == 'a' and 'sb-item' in a.get('class', '').split():
            self.items.append([a['href'], '']); self.label = self.items[-1]
    def handle_data(self, data):
        if self.label is not None: self.label[1] += data
    def handle_endtag(self, tag):
        if tag == 'a': self.label = None
parser = Links(); parser.feed(template)
links = parser.items
entries = []
for href, label in links:
    path = (overview.parent / href).resolve()
    title = html.unescape(re.sub('<[^>]+>', '', label))
    if 'company-mode' in href:
        title = 'Company mode'
    entries.append((path, title))
assert len(entries) == 29, len(entries)
entries.insert(0, (overview, 'Docs overview'))
for path in ROOT.rglob('*.html'):
    text = path.read_text()
    text = re.sub(r'<(header|footer)\b.*?</\1>', lambda m: re.sub(r'v1\.\d+\.\d+', 'v' + VERSION, m[0]), text, flags=re.S)
    if path in [e[0] for e in entries]:
        i = [e[0] for e in entries].index(path)
        navmatch = re.search(r'window\.__docsNav=(\{.*?\})</script>', text)
        assert navmatch is not None, path
        oldnav = navmatch[1]
        nav = {'prev': None, 'prevTitle': None, 'next': None, 'nextTitle': None, 'index': i + 1, 'total': len(entries)}
        for direction, j in [('prev', i-1), ('next', i+1)]:
            if 0 <= j < len(entries):
                nav[direction] = os.path.relpath(entries[j][0], path.parent)
                nav[direction+'Title'] = entries[j][1]
        text = text.replace('window.__docsNav='+oldnav, 'window.__docsNav='+json.dumps(nav))
        text = re.sub(r'\d+ / (?:28|29|30)', f'{i+1} / {len(entries)}', text)
        # Rebuild visible navigation, rather than preserving old mismatched buttons.
        counter = text.find(f'{i+1} / {len(entries)}')
        if counter >= 0:
            navstart = text.rfind('<div class="mt-12', 0, counter)
            if navstart >= 0:
                footer = text.find('<footer', counter)
                old = text[navstart:footer]
                buttons = re.findall(r'<button\b[^>]*data-goto="[^"]+".*?</button>', old)
                n = 0
                for direction in ('prev','next'):
                    if nav[direction]:
                        button = '<button data-goto="'+nav[direction]+'" class="rounded-lg border border-zinc-700 px-3 py-2 text-sm">'+('← ' if direction=='prev' else '')+html.escape(nav[direction+'Title'])+(' →' if direction=='next' else '')+'</button>'
                        if n < len(buttons):
                            old = old.replace(buttons[n], button, 1)
                        n += 1
                text = text[:navstart]+old+text[footer:]
        if 'id="tn-panel"' in text:
            a = text.index('<div id="tn-panel"'); depth = 0
            for m in re.finditer(r'</?div\b[^>]*>', text[a:]):
                depth += -1 if m[0].startswith('</') else 1
                if depth == 0:
                    b = a+m.end(); break
            rendered = re.sub(r'href="([^"]+)"', lambda m: 'href="'+os.path.relpath((overview.parent/m[1]).resolve(),path.parent)+'"',template)
            text = text[:a]+rendered+text[b:]
        text = text.replace('Agents &amp;amp; skills', 'Agents &amp; skills')
        text = text.replace('All 31 subcommands', 'The subcommands')
        if path == overview:
            text = text.replace('28 pages', '29 guide pages').replace('>v1.8.0<','>v'+VERSION+'<')
    path.write_text(text)
print('Synchronized version chrome and navigation for',len(entries),'pages')
