"""python -I build/craft/test_apply_coe_weights.py"""
import importlib.util
import pathlib
import unittest

spec = importlib.util.spec_from_file_location('apply_coe_weights', pathlib.Path(__file__).with_name('apply_coe_weights.py'))
apply = importlib.util.module_from_spec(spec)
spec.loader.exec_module(apply)


def row(text, *ranges):
    return {'name': 'Lush', 'required_ilvl': 1, 'text': text, 'ranges': [{'min': a, 'max': b} for a, b in ranges]}


class WeightOf(unittest.TestCase):
    def weight(self, r, *source, weight=800):
        return apply.weight_of(r, {('Lush', 1): [(apply.rolls(source), weight)]})

    def test_same_rolls(self):
        self.assertEqual(self.weight(row('(0.3\u20140.35) charges', (0.3, 0.35)), (0.3, 0.35)), 800)

    def test_the_only_candidate_still_needs_the_same_numbers(self):
        self.assertIsNone(self.weight(row('(0.3\u20140.35) charges', (0.3, 0.35)), (3, 9)))
        self.assertIsNone(self.weight(row('+2 to Level of all Melee Skills'), (3, 3)))

    def test_fixed_numbers_stand_in_the_text(self):
        self.assertEqual(self.weight(row('+2 to Level of all Melee Skills'), (2, 2)), 800)
        self.assertEqual(self.weight(row('Adds 1 to (4\u20146) Lightning Damage', (4, 6)), (1, 1), (4, 6)), 800)
        self.assertEqual(self.weight(row('Warcries Empower an additional Attack'), (1, 1)), 800)

    def test_numbers_that_contradict(self):
        lush = row('(0.3\\u20140.35) charges', (0.3, 0.35))
        self.assertIsNone(self.weight(row('+2 to Level of all Melee Skills'), (1, 1)))
        self.assertIsNone(self.weight(lush, (0.3, 0.3)))
        self.assertIsNone(self.weight(lush))
        self.assertIsNone(self.weight(row('+2 to Level of all Melee Skills')))

    def test_wording_is_not_a_number_of_the_source(self):
        self.assertEqual(self.weight(row('(10\\u201415)% chance to fire 2 additional Projectiles', (10, 15)), (10, 15)), 800)

    def test_a_placeholder_weight_is_not_known(self):
        self.assertIsNone(self.weight(row('+2 to Level'), (2, 2), weight=1))


if __name__ == '__main__':
    unittest.main()
