import unittest

from gems import changed_stats, summary


class GemReportTest(unittest.TestCase):
    def test_rounding_does_not_change_dps(self):
        old = {"FullDPS": 16.904978489253395}
        new = {"FullDPS": 16.904978489253388, "ArmourBreakConsumed": 0}
        changed = changed_stats(new, old)
        self.assertEqual(changed, ["ArmourBreakConsumed"])
        self.assertEqual(
            summary(new, old, [], True, True, changed),
            "изменились другие показатели",
        )

    def test_damage_changes_and_missing_fields(self):
        old = {"FullDPS": 25000.0, "Level": 0}
        new = {"FullDPS": 25000.00001}
        changed = changed_stats(new, old)
        self.assertEqual(changed, ["FullDPS", "Level"])
        self.assertEqual(summary(new, old, [], True, True, changed), "изменился FullDPS")
        self.assertEqual(
            summary(new, old, ["unsupported"], True, True, changed), "есть ограничения"
        )
