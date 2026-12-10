import contextlib
import io
import json
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import scrape_poe2db as scrape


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

    def test_empty_normal_pool(self):
        self.data['normal'] = []
        with self.assertRaisesRegex(ValueError, 'Rings.*empty normal modifier pool'):
            self.run_scraper()
        self.assertFalse((self.out / 'Rings.mods.json').exists())


if __name__ == '__main__':
    unittest.main()
