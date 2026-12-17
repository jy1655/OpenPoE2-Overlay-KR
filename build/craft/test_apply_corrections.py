import json
import unittest

import apply_corrections as ac


def row(name, text, pool='essence', **more):
    return {'source_id': name, 'pool': pool, 'affix': 'Suffix', 'name': name, 'text': text, 'ranges': [], **more}


class Corrections(unittest.TestCase):
    def setUp(self):
        self.tables = {'Daggers': {'mods': [row('A', 'a'), row('B', 'b')]},
                       'Traps': {'mods': [row('N', 'n', 'normal'), row('A', 'a'), row('C', 'c', 'corrupted')]}}

    def both(self, entry, expected):
        self.assertEqual(ac.correct(entry, 'Traps', self.tables), expected)
        self.assertEqual(ac.correct(entry, 'Traps', self.tables), 0)  # again: nothing

    def test_copy_adds_only_what_the_page_lacks(self):
        self.both({'do': 'copy', 'from': 'Daggers', 'pools': ['essence'], 'names': ['A', 'B']}, 1)
        self.assertEqual([r['name'] for r in self.tables['Traps']['mods']], ['N', 'A', 'B', 'C'])

    def test_set_and_drop(self):
        self.both({'do': 'set', 'pools': ['essence'], 'text': 'a', 'set': {'text': 'a2', 'affix': 'Prefix'}}, 1)
        self.both({'do': 'drop', 'pools': ['corrupted'], 'texts': ['c', 'never there'], 'ids': ['C']}, 1)
        self.assertEqual([r['text'] for r in self.tables['Traps']['mods']], ['n', 'a2'])

    def test_a_changed_upstream_row_stops_the_run(self):
        with self.assertRaises(ac.Stale):
            ac.correct({'do': 'set', 'pools': ['essence'], 'text': 'gone', 'set': {'text': 'new'}}, 'Traps', self.tables)

    def test_a_copied_row_that_changed_stops_the_run(self):
        self.tables['Traps']['mods'][1]['text'] = 'a, since changed'
        with self.assertRaises(ac.Stale):
            ac.correct({'do': 'copy', 'from': 'Daggers', 'pools': ['essence'], 'names': ['A']}, 'Traps', self.tables)

    def test_a_dropped_row_whose_text_changed_stops_the_run(self):
        self.tables['Traps']['mods'][2]['text'] = 'c, since changed'
        with self.assertRaises(ac.Stale):
            ac.correct({'do': 'drop', 'pools': ['corrupted'], 'texts': ['c'], 'ids': ['C']}, 'Traps', self.tables)

    def test_a_corrected_row_under_another_name_stops_the_run(self):
        entry = {'do': 'set', 'pools': ['essence'], 'name': 'A', 'text': 'a', 'set': {'text': 'a2'}}
        self.assertEqual(ac.correct(entry, 'Traps', self.tables), 1)
        self.tables['Traps']['mods'][1]['name'] = 'another'
        with self.assertRaises(ac.Stale):
            ac.correct(entry, 'Traps', self.tables)

    def test_a_copied_row_renamed_since_stops_the_run(self):
        entry = {'do': 'copy', 'from': 'Daggers', 'pools': ['essence'], 'names': ['B']}
        self.assertEqual(ac.correct(entry, 'Traps', self.tables), 1)
        next(r for r in self.tables['Traps']['mods'] if r['name'] == 'B')['name'] = 'another'
        with self.assertRaises(ac.Stale):
            ac.correct(entry, 'Traps', self.tables)

    def test_a_row_renamed_upstream_is_not_renamed_again(self):
        entry = {'do': 'set', 'pools': ['essence'], 'name': 'A', 'text': 'a', 'set': {'name': 'A2'}}
        self.assertEqual(ac.correct(entry, 'Traps', self.tables), 1)
        self.assertEqual(ac.correct(entry, 'Traps', self.tables), 0)
        self.tables['Traps']['mods'][1]['name'] = 'another'
        with self.assertRaises(ac.Stale):
            ac.correct(entry, 'Traps', self.tables)

    def test_every_set_entry_names_the_row_it_expects(self):
        for entry in json.loads((ac.HERE / 'corrections.json').read_text(encoding='utf-8'))['corrections']:
            self.assertTrue(entry['do'] != 'set' or entry.get('name'), entry)

    def test_traps_take_the_essences_and_alloys_of_1_0_0c(self):
        rules = json.loads((ac.DATA / 'special-currencies.json').read_text(encoding='utf-8'))['rules']
        for rule in ('greater-essence-of-battle', 'perfect-essence-of-haste', 'greater-essence-of-seeking', 'protective-alloy',
                     'prismatic-alloy', 'sovereign-alloy', 'celestial-alloy', 'transcendent-alloy'):
            self.assertIn('TrapTool', rules[rule]['beforeClassIds'], rule)

    def test_allow_adds_the_class_once(self):
        rules = {'e': {'beforeClassIds': ['Dagger']}, 'all': {}}
        entry = {'do': 'allow', 'class': 'TrapTool', 'rules': ['e']}
        self.assertEqual(ac.allow(entry, rules), 1)
        self.assertEqual(ac.allow(entry, rules), 0)
        self.assertEqual(rules['e']['beforeClassIds'], ['Dagger', 'TrapTool'])
        for gone in ('missing', 'all'):
            with self.assertRaises(ac.Stale):
                ac.allow({**entry, 'rules': [gone]}, rules)

    def test_the_shipped_tables_are_corrected(self):
        tables = {p.name.removesuffix('.mods.json'): json.loads(p.read_text(encoding='utf-8')) for p in ac.DATA.glob('*.mods.json')}
        rules = json.loads((ac.DATA / 'special-currencies.json').read_text(encoding='utf-8'))['rules']
        for entry in json.loads((ac.HERE / 'corrections.json').read_text(encoding='utf-8'))['corrections']:
            if entry['do'] == 'allow':
                self.assertEqual(ac.allow(entry, rules), 0, entry['evidence'])
                continue
            for page in entry['pages']:
                self.assertEqual(ac.correct(entry, page, tables), 0, f"{page}: {entry['evidence']}")


if __name__ == '__main__':
    unittest.main()
