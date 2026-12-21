"""Проверки выбора узлов при создании контрольных XML."""
import unittest

from scenarios import eligible, tree_data


class ScenarioTreeTests(unittest.TestCase):
    def test_automatic_grant_is_not_a_manual_choice(self):
        nodes = tree_data()['nodes']
        self.assertFalse(eligible(nodes['28254'], 'Huntress2'))
        # У бесплатных мастерств оружия остаётся собственный выбор.
        mastery = nodes['49122']
        self.assertTrue(eligible(mastery, mastery['branch']))
