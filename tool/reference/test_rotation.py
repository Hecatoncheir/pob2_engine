import unittest

from rotation import completed, estimate


class RotationTests(unittest.TestCase):
    def setUp(self):
        self.stats = dict(Time=0.8, AverageDamage=201.6, ManaUnreserved=420, ManaRegen=16.8, ManaCost=59)

    def test_mana_is_spent_at_the_start(self):
        self.assertEqual(completed(10, 0.8, self.stats), 9)
        self.assertAlmostEqual(estimate("FrostboltPlayer", 10, 0.8, self.stats, {}, {}), 181.44)
        self.assertEqual(completed(0.7, 0.8, self.stats), 0)

    def test_bomb_delay(self):
        self.stats.update(Time=6, AverageDamage=100)
        rules = dict(base_skill_detonation_time=4000)
        self.assertEqual(estimate("FrostBombPlayer", 4, 0.8, self.stats, {}, rules), 0)
        self.assertEqual(estimate("FrostBombPlayer", 10, 0.8, self.stats, {}, rules), 10)

    def test_different_parts(self):
        self.stats.update(Time=1, AverageDamage=10, ManaCost=0)
        self.assertEqual(estimate("RollingSlamPlayer", 10, 1, self.stats, {"AverageDamage": 15}, {}), 25)
        self.assertEqual(estimate("EssenceDrainPlayer", 10, 1, self.stats, {"TotalDot": 15}, {}), 23.5)
