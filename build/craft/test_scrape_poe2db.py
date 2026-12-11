import contextlib
import importlib.util
import io
import json
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import scrape_poe2db as scrape


spec = importlib.util.spec_from_file_location('refresh_data', Path(__file__).resolve().parents[1] / 'refresh_data.py')
refresh = importlib.util.module_from_spec(spec)
spec.loader.exec_module(refresh)


class ScrapeTest(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.out = Path(directory.name)
        self.page = 'https://poe2db.tw/us/Rings'
        self.view = 'https://cdn.poe2db.tw/js/ModsView.123.js'
        self.currency = 'https://poe2db.tw/js/ModsCurrency.js'
        self.data = {'baseitem': {}, 'opt': {}, 'config': {'normal': {}}, 'gen': {'1': 'Prefix'},
                     'normal': [{'Name': 'Healthy', 'str': '+1 Life', 'Level': 1, 'DropChance': 10,
                                 'ModGenerationTypeID': 1, 'ModFamilyList': ['Life']}]}
        self.rules = {key: {'type': 'Currency', 'name': key, prop: value}
                      for key, prop, value in [('transmute', 'beforeRarity', ['Normal']),
                                               ('aug', 'beforeRarity', ['Magic']),
                                               ('regal', 'afterRarity', 'Rare'),
                                               ('exalted', 'beforeRarity', ['Rare'])]}

    def run_scraper(self, currency_field='currencies2'):
        bodies = {
            self.page: f'<script src="{self.view}"></script><script>new ModsView({json.dumps(self.data)})</script>',
            self.view: '$.getScript("/js/ModsCurrency.js",()=>{this.rules=s.currencies2});',
            self.currency: f'class ModsCurrency {{ currencies1 = {{}}; {currency_field} = {json.dumps(self.rules)}; }}',
        }
        def download(url, path):
            path.write_text(bodies[url], encoding='utf-8')
            return bodies[url], {'url': url}

        with patch.object(scrape, 'download', download), contextlib.redirect_stdout(io.StringIO()), \
                patch.object(sys, 'argv', ['scraper', '--output', str(self.out), '--pages', 'Rings']):
            scrape.main()

    def test_currency_script_is_resolved_from_document_origin(self):
        self.run_scraper()
        self.assertEqual(json.loads((self.out / 'currency-rules.source.json').read_text()), self.rules)
        manifest = json.loads((self.out / 'manifest.json').read_text())
        self.assertEqual([s['url'] for s in manifest['sources']], [self.page, self.view, self.currency])

    def test_currency_field_renamed(self):
        with self.assertRaisesRegex(ValueError, 'ModsCurrency.js.*currencies2'):
            self.run_scraper(currency_field='renamed')
        self.assertFalse((self.out / 'currency-rules.source.json').exists())

    def test_failed_scraper_retry_blocks_reuse_until_successful_retry(self):
        work = self.out
        self.out = work / 'poe2db'
        refresh.write(work / 'fetch.json', {'sources': []})
        self.run_scraper()
        self.data['normal'][0]['Name'] = 'Changed'
        with self.assertRaisesRegex(ValueError, 'ModsCurrency.js.*currencies2'):
            self.run_scraper(currency_field='renamed')
        self.assertFalse((self.out / 'manifest.json').exists())
        with self.assertRaisesRegex(SystemExit, 'without --skip-fetch'):
            refresh.build(work)
        self.run_scraper()
        self.assertTrue((self.out / 'manifest.json').is_file())
        mods = json.loads((self.out / 'Rings.mods.json').read_text())
        self.assertEqual(mods['mods'][0]['name'], 'Changed')

    def test_failed_auxiliary_download_blocks_reuse(self):
        refresh.write(self.out / 'fetch.json', {'sources': []})
        with patch.object(refresh, 'run'), patch.object(refresh, 'get', side_effect=OSError('offline')):
            with self.assertRaisesRegex(OSError, 'offline'):
                refresh.fetch(self.out)
        self.assertFalse((self.out / 'fetch.json').exists())
        with self.assertRaisesRegex(SystemExit, 'without --skip-fetch'):
            refresh.build(self.out)

    def test_row_without_family(self):
        # 1.0's Daggers page lists a desecrated row with no family; it is its own tier group.
        self.data['normal'].append({'Name': 'of Amanamu', 'str': '+(20—30) Maximum Impales', 'Level': 65,
                                    'DropChance': 1, 'ModGenerationTypeID': 1, 'ModFamilyList': []})
        self.run_scraper()
        rows = json.loads((self.out / 'Rings.mods.json').read_text(encoding='utf-8'))['mods']
        self.assertEqual([(r['families'], r['tier']) for r in rows], [(['Life'], 1), ([], 1)])

    def test_row_without_drop_weight(self):
        # 1.0's jewel pages list Liquid Emotion rows without DropChance.
        self.data['config']['liquid'] = {}
        self.data['liquid'] = [{'Name': 'Potent Liquid', 'str': '+1 Prefix Modifier allowed', 'Level': 1,
                                'ModGenerationTypeID': 1, 'ModFamilyList': ['MaxPrefixMaxSuffix']}]
        self.run_scraper()
        rows = json.loads((self.out / 'Rings.mods.json').read_text(encoding='utf-8'))['mods']
        self.assertEqual([(r['pool'], r['weight']) for r in rows], [('normal', 10), ('liquid', 0)])

    def test_item_pages_are_kept_unparsed(self):
        url = 'https://poe2db.tw/us/Tower_Shields'
        body = '<title>Tower Shields</title><a class="whiteitem TowerShield" href="Painted_Tower_Shield">Painted Tower Shield</a>'
        def download(link, path):
            self.assertEqual(link, url)
            path.write_text(body, encoding='utf-8')
            return body, {'url': link}

        with patch.object(scrape, 'download', download), contextlib.redirect_stdout(io.StringIO()), \
                patch.object(sys, 'argv', ['scraper', '--output', str(self.out), '--pages',
                                           '--item-pages', 'Tower_Shields', '--delay', '0']):
            scrape.main()
        self.assertEqual((self.out / 'raw' / 'Tower_Shields.html').read_text(encoding='utf-8'), body)
        manifest = json.loads((self.out / 'manifest.json').read_text(encoding='utf-8'))
        self.assertEqual([s['url'] for s in manifest['sources']], [url])

    def test_empty_normal_pool(self):
        self.data['normal'] = []
        with self.assertRaisesRegex(ValueError, 'Rings.*empty normal modifier pool'):
            self.run_scraper()
        self.assertFalse((self.out / 'Rings.mods.json').exists())


if __name__ == '__main__':
    unittest.main()
