#!/usr/bin/env python3
"""Build the static docs shell from explicit data and shared templates (stdlib).

HTML is checked in for GitHub Pages and no-JavaScript readers. Never use a
rendered overview as a template or navigation database. The root home is owned
separately and is deliberately not written by this builder.
"""
import argparse
import html
import json
import os
from pathlib import Path
from string import Template

ROOT = Path(__file__).resolve().parent
VERSION = '1.8.19'


def load_data(root=ROOT):
    pages = json.loads((root / 'pages.json').read_text())
    navigation = json.loads((root / 'navigation.json').read_text())
    paths = [p['path'] for p in pages]
    if len(paths) != len(set(paths)) or 'index.html' in paths:
        raise ValueError('page paths must be unique and exclude the root home')
    for path in paths:
        if Path(path).is_absolute() or '..' in Path(path).parts or not path.endswith('.html'):
            raise ValueError('unsafe page path: ' + path)
    nav_paths = [p['path'] for p in navigation]
    if len(nav_paths) != len(set(nav_paths)) or not set(nav_paths) <= set(paths):
        raise ValueError('navigation must contain unique, registered pages')
    return pages, navigation


def escape(value):
    return html.escape(str(value), quote=True)


def relative(source, destination):
    return os.path.relpath(destination, Path(source).parent).replace(os.sep, '/')


def render_page(page, navigation, root=ROOT):
    path = page['path']
    base = relative(path, 'index.html')[:-len('index.html')]
    def template(name, **values):
        return Template((root / 'templates' / (name + '.tpl')).read_text()).substitute(values)
    def link(target, title, active=False):
        current = ' aria-current="page"' if active else ''
        return f'<a href="{escape(relative(path, target))}"{current}>{escape(title)}</a>'
    header_links = ''.join(link(target, title, path == target or (target == 'docs/index.html' and path.startswith('docs/'))) for target, title in [('index.html','Home'), ('docs/index.html','Docs'), ('docs/orchestration/company-mode.html','Company'), ('spec.html','Specification'), ('coverage.html','Testing')])
    header = template('header', base=base, version=VERSION, links=header_links)
    footer = template('footer', base=base, version=VERSION)
    groups = {}
    for item in navigation:
        groups.setdefault(item['category'], []).append(item)
    options = '<option value="">All categories</option>' + ''.join(f'<option value="{escape(c)}">{escape(c)}</option>' for c in groups)
    nav = ['<aside class="docs-sidebar" aria-label="Documentation browser"><details class="docs-browser" open><summary>Browse documentation</summary>', '<div class="docs-search" hidden><label for="docs-query">Find a guide <kbd>Ctrl K</kbd></label><input id="docs-query" type="search" placeholder="Search titles & topics…" autocomplete="off" aria-controls="docs-results"><label for="docs-category">Category</label><select id="docs-category" aria-controls="docs-results">' + options + '</select><button type="button" id="docs-reset">Clear filters</button><p id="docs-status" role="status" aria-live="polite" aria-atomic="true"></p></div>', '<nav id="docs-results" aria-label="Documentation categories">']
    for category, items in groups.items():
        nav.append(f'<section class="docs-group" data-category="{escape(category)}"><h2>{escape(category)}</h2><ul>')
        for item in items:
            search = ' '.join([item['title'], item.get('keywords', ''), category])
            nav.append(f'<li data-doc-entry data-search="{escape(search)}">' + link(item['path'], item['title'], path == item['path']) + '</li>')
        nav.append('</ul></section>')
    nav.append('</nav><p id="docs-empty" hidden>No matching guides. Try a different category or search.</p></details></aside>')
    guides = [p for p in navigation if p['path'].startswith('docs/')]
    guide_paths = [p['path'] for p in guides]
    pagination = ''
    if path in guide_paths:
        index = guide_paths.index(path)
        parts = []
        if index:
            parts.append(link(guides[index-1]['path'], '← ' + guides[index-1]['title']))
        parts.append(f'<span>{index+1} / {len(guides)}</span>')
        if index + 1 < len(guides):
            parts.append(link(guides[index+1]['path'], guides[index+1]['title'] + ' →'))
        pagination = '<nav class="docs-pagination" aria-label="Guide pagination">' + ''.join(parts) + '</nav>'
    canonical = f'<link rel="canonical" href="{escape(page["canonical"])}">' if 'canonical' in page else ''
    content = (root / 'content' / Path(path).with_suffix('.tpl')).read_text()
    return template('page', title=escape(page['title']), description=escape(page['description']), base=base, canonical=canonical, header=header, footer=footer, navigation='\n'.join(nav), content=content, pagination=pagination)


def build(root=ROOT, check=False):
    pages, navigation = load_data(root)
    changed = []
    for page in pages:
        target = root / page['path']
        rendered = render_page(page, navigation, root)
        if not target.exists() or target.read_text() != rendered:
            changed.append(page['path'])
            if not check:
                target.parent.mkdir(parents=True, exist_ok=True)
                target.write_text(rendered)
    return changed


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--check', action='store_true', help='fail on generated drift without writing')
    args = parser.parse_args()
    changed = build(check=args.check)
    print(f'{len(changed)} generated pages {"out of date" if args.check else "updated"}')
    if args.check and changed:
        print('Run python3 docs-site/sync_docs.py; drift: ' + ', '.join(changed))
    return int(args.check and bool(changed))


if __name__ == '__main__':
    raise SystemExit(main())
