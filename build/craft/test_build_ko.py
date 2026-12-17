import unittest

import build_ko


def row(pool, text, level=1, family='A'):
    return {'pool': pool, 'text': text, 'families': [family], 'required_ilvl': level, 'name': 'x'}


class BuildKo(unittest.TestCase):
    def test_ranges_start_from_the_smaller_number(self):
        self.assertEqual(build_ko.ascending('(40—36)% reduced'), '(36—40)% reduced')
        self.assertEqual(build_ko.ascending('(7—10)% and (0.3—0.15)%'), '(7—10)% and (0.15—0.3)%')

    def test_only_the_pools_both_pages_list_alike_are_paired(self):
        us = [row('normal', 'a'), row('essence', 'b'), row('essence', 'c', 2)]
        kr = [row('normal', '가'), row('essence', '나')]
        a, b = build_ko.same_pools('Traps', us, kr)
        self.assertEqual([r['text'] for r in a], ['a'])
        self.assertEqual([r['text'] for r in b], ['가'])

    def test_a_korean_text_behind_the_english_one(self):
        self.assertTrue(build_ko.outdated('5% reduced Penalty', '페널티 5% 증가'))
        self.assertTrue(build_ko.outdated('5% more Damage', '5% more Damage'))
        self.assertFalse(build_ko.outdated('5% reduced Penalty', '페널티 5% 감소'))
        self.assertFalse(build_ko.outdated('5% increased A\n5% reduced B', '가 5% 증가\n나 5% 감소'))


if __name__ == '__main__':
    unittest.main()
