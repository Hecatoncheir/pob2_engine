import unittest
import xml.etree.ElementTree as ET

from gems import changed_stats, summary, support_controls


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

    def test_support_controls_keep_conditions_and_second_group(self):
        xml = """<Build><ConfigSet><Input name="enemyArmour" number="0"/></ConfigSet>
            <Skill><Gem gemId="A"/><Gem gemId="B" enabled="true"/></Skill>
            <Skill><Gem gemId="C"/></Skill></Build>"""
        off, absent = map(ET.fromstring, support_controls(xml, "B"))
        self.assertEqual(off.find(".//Gem[@gemId='B']").get("enabled"), "false")
        self.assertIsNone(absent.find(".//Gem[@gemId='B']"))
        for case in (off, absent):
            self.assertEqual(case.find(".//Input").get("number"), "0")
            self.assertIsNotNone(case.find(".//Gem[@gemId='C']"))
        with self.assertRaises(ValueError):
            support_controls(xml, "C")
