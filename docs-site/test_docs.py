"""Stdlib regression tests for the generated documentation site."""
import importlib.util
from pathlib import Path
import subprocess
import sys
import unittest

ROOT = Path(__file__).resolve().parent

class BuildTests(unittest.TestCase):
    def test_checked_in_pages_match_shared_sources(self):
        result = subprocess.run([sys.executable, str(ROOT / 'sync_docs.py'), '--check'], capture_output=True, text=True)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertTrue((ROOT / 'templates/page.tpl').exists(), 'shared page template is required')
        self.assertTrue((ROOT / 'navigation.json').exists(), 'explicit navigation data is required')

    def test_company_is_a_first_class_category_everywhere(self):
        import sync_docs
        pages, navigation = sync_docs.load_data()
        company = [item for item in navigation if item['title'] == 'Company mode']
        self.assertEqual(len(company), 1)
        self.assertEqual(company[0]['category'], 'Company')
        for page in pages:
            output = sync_docs.render_page(page, navigation)
            self.assertIn('data-category="Company"', output)
            header = output.split('</header>', 1)[0]
            self.assertIn('>Company</a>', header)
        overview = (ROOT / 'content/docs/index.tpl').read_text()
        self.assertIn('>Company</', overview)
        self.assertIn('href="orchestration/company-mode.html"', overview)
        home = (ROOT / 'index.html').read_text()
        self.assertIn('>Company</a>', home.split('</header>', 1)[0])

    def test_build_is_idempotent_and_never_touches_home(self):
        import sync_docs
        import tempfile
        import shutil
        with tempfile.TemporaryDirectory(dir='/root/.hermes/cache/scratch') as directory:
            root = Path(directory) / 'site'
            shutil.copytree(ROOT, root)
            home = (root / 'index.html').read_bytes()
            target = root / 'docs/index.html'
            target.write_text('deliberate drift')
            self.assertEqual(sync_docs.build(root, check=True), ['docs/index.html'])
            self.assertEqual(target.read_text(), 'deliberate drift')
            self.assertEqual(sync_docs.build(root), ['docs/index.html'])
            self.assertEqual(sync_docs.build(root), [])
            self.assertEqual((root / 'index.html').read_bytes(), home)

    def test_shell_has_static_navigation_relative_urls_and_safe_metadata(self):
        import sync_docs
        pages, navigation = sync_docs.load_data()
        for page in pages:
            output = sync_docs.render_page(page, navigation)
            self.assertEqual(output.count('data-doc-entry'), len(navigation))
            self.assertNotIn('href="/', output)
            self.assertNotIn('window.__docsNav', output)
            self.assertIn('aria-label="Documentation categories"', output)
            self.assertIn('id="main-content"', output)
            self.assertNotIn('<script>', output)
        page = dict(pages[0], title='<unsafe> & "title"')
        self.assertIn('&lt;unsafe&gt; &amp; &quot;title&quot;', sync_docs.render_page(page, navigation))

class HomeReleaseTests(unittest.TestCase):
    def test_only_latest_release_is_outside_closed_native_disclosure(self):
        from html.parser import HTMLParser

        class Releases(HTMLParser):
            def __init__(self):
                super().__init__()
                self.in_releases = False
                self.in_history = False
                self.articles = []
                self.disclosures = []
                self.summaries = 0

            def handle_starttag(self, tag, attrs):
                attrs = dict(attrs)
                if tag == 'section' and attrs.get('id') == 'releases':
                    self.in_releases = True
                if not self.in_releases:
                    return
                if tag == 'details':
                    self.in_history = True
                    self.disclosures.append(attrs)
                if tag == 'summary':
                    self.summaries += 1
                if tag == 'article':
                    self.articles.append(self.in_history)

            def handle_endtag(self, tag):
                if tag == 'details':
                    self.in_history = False
                if tag == 'section':
                    self.in_releases = False

        home = (ROOT / 'index.html').read_text()
        releases = Releases()
        releases.feed(home)
        self.assertEqual(len(releases.disclosures), 1, 'older releases need a native disclosure')
        self.assertNotIn('open', releases.disclosures[0], 'history must start collapsed')
        self.assertGreater(len(releases.articles), 1)
        self.assertEqual(releases.articles, [False] + [True] * (len(releases.articles) - 1))
        self.assertEqual(releases.summaries, 1)
        self.assertIn('Show more', home)
        self.assertIn('Show less', home)


class IntegrityTests(unittest.TestCase):
    def test_validator_reports_missing_links_fragments_and_subpath_errors(self):
        import validate
        import tempfile
        import shutil
        with tempfile.TemporaryDirectory(dir='/root/.hermes/cache/scratch') as directory:
            root = Path(directory) / 'site'
            shutil.copytree(ROOT, root)
            target = root / 'coverage.html'
            target.write_text(target.read_text() + '<a href="absent.html">bad</a><a href="#absent">bad</a><a href="/spec.html">bad</a>')
            errors = validate.collect_errors(root)
            for message in ('missing absent.html', 'missing fragment #absent', 'root-relative link'):
                self.assertTrue(any(message in error for error in errors), errors)

    def test_validator_detects_missing_shell_and_duplicate_ids(self):
        import validate
        import tempfile
        import shutil
        with tempfile.TemporaryDirectory(dir='/root/.hermes/cache/scratch') as directory:
            root = Path(directory) / 'site'
            shutil.copytree(ROOT, root)
            target = root / 'docs/index.html'
            target.write_text(target.read_text().replace('<header ', '<div ', 1) + '<i id="same"></i><i id="same"></i>')
            errors = validate.collect_errors(root)
            self.assertTrue(any('header' in error for error in errors), errors)
            self.assertTrue(any('duplicate IDs' in error for error in errors), errors)

if __name__ == '__main__':
    unittest.main()
