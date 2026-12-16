import unittest
import xml.etree.ElementTree as ET

from catalog import assign_skeletons, compare_numbers, counts, METRICS, expected, selection
from compare import adapt
from changes import compare


class CatalogTests(unittest.TestCase):
    def setUp(self):
        tree = ET.fromstring('<Doc><Build/><Skills><Skill><Gem gemId="Ripwire" level="10"/></Skill></Skills></Doc>')
        gems = {"Ripwire": ("Artillery", "variant", "action")}
        adapt(tree, gems, {}, [], {})
        self.case = dict(expected(tree, "Ripwire"), missing=[], index=0)
        self.result = dict(gems=[["Ripwire", "variant", 10]], effects={"action": True}, main="action", part=1)

    def test_minion_count(self):
        tree = ET.fromstring('<Doc><Skill><Gem skillId="SummonSkeletalFrostMagesPlayer"/></Skill>'
                             '<ConfigSet><Input name="minionCount" number="2"/></ConfigSet></Doc>')
        assign_skeletons(tree)
        self.assertEqual(tree.find("Skill/Gem").get("count"), "2")

    def test_changed_rows(self):
        before = {"a": {"FullDPS": "0"}, "b": {"FullDPS": "2"}}
        after = {"b": {"FullDPS": "2"}, "a": {"FullDPS": "10"}}
        rows = list(compare(before, after))
        self.assertEqual(len(rows), 1)
        self.assertEqual(rows[0][3:5], ["0", "10"])

    def test_null_is_not_a_comparison(self):
        row = {"Выбор": "действие выбрано", "Различия": ""}
        for key, field in METRICS.items():
            row["Go " + field] = 0
            row["PoB " + key] = None
        row["PoB ManaCost"] = 0
        result = counts([row])["сопоставлено показателей"]
        self.assertEqual(result["FullDPS"], 0)
        self.assertEqual(result["ManaCost"], 1)

    def test_roundtrip(self):
        self.assertEqual(selection(self.case, self.result), "действие выбрано")

    def test_wrong_action(self):
        self.result.update(main="MeleeUnarmedPlayer", effects={})
        self.assertEqual(selection(self.case, self.result), "нет основного действия")

    def test_other_part_and_disabled_support(self):
        self.assertEqual(selection(self.case, dict(self.result, part=2)), "другая часть")
        self.assertEqual(selection(dict(self.case, target="support"), self.result), "поддержка не действует")

    def test_missing_is_not_zero(self):
        self.assertEqual(list(compare_numbers({"FullDPS": 10}, {"ManaCost": 1})), [])
        self.assertEqual(list(compare_numbers({"FullDPS": 0}, {"FullDPS": 1})), ["FullDPS"])
