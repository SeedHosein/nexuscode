#!/usr/bin/env python3
"""Optional network check of all website release downloads."""
import json
import re
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from urllib.request import Request, urlopen

urls = sorted(set(re.findall(r'https://github.com/SeedHosein/nexuscode/releases/download/[^" ]+', (Path(__file__).parent/'index.html').read_text())))
with urlopen('https://api.github.com/repos/SeedHosein/nexuscode/releases/latest', timeout=30) as response:
    release = json.load(response)
assets = {a['browser_download_url'] for a in release['assets']}
assert len(urls) == 11, f'expected 11 platforms, got {len(urls)}'
assert set(urls) <= assets, 'static fallback URLs do not match the published latest release'
def check(url):
    with urlopen(Request(url, method='HEAD'), timeout=60) as response:
        print(response.status, url.rsplit('/', 1)[-1])
        assert response.status == 200
with ThreadPoolExecutor(max_workers=4) as pool:
    list(pool.map(check, urls))
print('All 11 downloads verified against', release['tag_name'])
