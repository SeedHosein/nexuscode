"""Brand identity must survive offline installation and nested Pages routes."""
from html.parser import HTMLParser
from pathlib import Path
import subprocess
import sys
import unittest
import xml.etree.ElementTree as ET

ROOT = Path(__file__).resolve().parent
REPO = ROOT.parent


class Images(HTMLParser):
    def __init__(self):
        super().__init__()
        self.images = []
        self.icons = []

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if tag == 'img' and attrs.get('class') in ('docs-logo', 'home-logo'):
            self.images.append(attrs)
        if tag == 'link' and attrs.get('rel') == 'icon':
            self.icons.append(attrs)


class BrandingTests(unittest.TestCase):
    def test_every_page_uses_same_resolvable_logo_and_favicon(self):
        canonical = (REPO / 'internal/ui/assets/logo.svg').read_bytes()
        for page in ROOT.rglob('*.html'):
            with self.subTest(page=page.relative_to(ROOT)):
                parser = Images()
                parser.feed(page.read_text())
                self.assertEqual(len(parser.images), 1, 'header must use the canonical vector')
                self.assertEqual(len(parser.icons), 1, 'every page needs a local favicon')
                for item, attribute in [(parser.images[0], 'src'), (parser.icons[0], 'href')]:
                    self.assertEqual((page.parent / item[attribute]).read_bytes(), canonical)
                self.assertEqual(parser.images[0]['alt'], '')

    def test_home_footer_does_not_keep_the_old_terminal_identity(self):
        home = (ROOT / 'index.html').read_text()
        footer = home.split('<footer', 1)[1]
        self.assertNotIn('lucide-terminal', footer)
        self.assertIn('src="assets/logo.svg"', footer)

    def test_vector_is_lowercase_n_with_small_equal_margins(self):
        svg = ET.fromstring((REPO / 'internal/ui/assets/logo.svg').read_text())
        self.assertEqual(svg.attrib['viewBox'], '0 0 64 64')
        self.assertEqual([child.tag.rsplit('}', 1)[-1] for child in svg], ['path'])
        # Upright left stem, curved shoulder, upright right stem: no diagonal N.
        # Browser geometry checks also measure the rendered bounding box.
        path = svg[0].attrib['d']
        self.assertTrue(path.startswith('M4 4H16V12C'))
        self.assertIn('60 31V60H48V31C', path)
        self.assertTrue(path.endswith('16 35V60H4Z'))
        self.assertEqual((ROOT / 'assets/logo.svg').read_bytes(), (REPO / 'internal/ui/assets/logo.svg').read_bytes())
        for forbidden in ('text', 'image', 'font', 'href', 'script'):
            self.assertNotIn(forbidden, ET.tostring(svg).decode())

    def test_branding_generation_is_current(self):
        result = subprocess.run([sys.executable, str(REPO / 'internal/ui/assets/sync_branding.py'), '--check'], capture_output=True, text=True)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)


if __name__ == '__main__':
    unittest.main()
