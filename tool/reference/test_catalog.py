import unittest
import xml.etree.ElementTree as ET

from catalog import assign_pack, assign_skeletons, compare_numbers, counts, METRICS, expected, selection, row_for
from compare import adapt
from changes import compare


class CatalogTests(unittest.TestCase):
    def setUp(self):
        tree = ET.fromstring('<Doc><Build/><Skills><Skill><Gem gemId="Ripwire" level="10"/></Skill></Skills></Doc>')
        gems = {"Ripwire": ("Artillery", "variant", "action")}
        adapt(tree, gems, {}, [], {})
        self.case = dict(expected(tree, "Ripwire"), missing=[], index=0)
        self.result = dict(gems=[["Ripwire", "variant", 10]], effects={"action": True}, main="action", part=1)

    def test_herald_explosion(self):
        tree = ET.fromstring('<Doc><Skill><Gem gemId="ice" level="10" skillId="HeraldOfIcePlayer"/></Skill></Doc>')
        case = expected(tree, "ice")
        self.assertEqual(case["part"], 2)
        self.assertEqual(tree.find(".//StatSetIndex").attrib, {"grantedEffect": "HeraldOfIcePlayer", "index": "2"})

    def test_effigy_with_support(self):
        tree = ET.fromstring('<Doc><Skill><Gem gemId="totem" level="10" skillId="DarkEffigyPlayer"/>'
                             '<Gem gemId="font" level="1" skillId="SupportBloodFountainPlayer"/></Skill></Doc>')
        case = dict(expected(tree, "font"), missing=[], index=1)
        self.assertEqual(tree.find("Skill").get("mainActiveSkill"), "2")
        self.assertEqual(tree.find("Skill/Gem").get("enableGlobal2"), "true")
        self.assertEqual(case["root"], "DarkEffigyProjectilePlayer")
        result = dict(gems=case["gems"], effects={case["root"]: True}, main=case["root"], part=1)
        self.assertEqual(selection(case, result), "поддержка не действует")
        result["effects"]["SupportBloodFountainPlayer"] = True
        self.assertEqual(selection(case, result), "действие выбрано")

    def test_minion_count(self):
        tree = ET.fromstring('<Doc><Skill><Gem skillId="SummonSkeletalFrostMagesPlayer"/></Skill>'
                             '<ConfigSet><Input name="minionCount" number="2"/></ConfigSet></Doc>')
        assign_skeletons(tree)
        self.assertEqual(tree.find("Skill/Gem").get("count"), "2")

    def test_pack_count_and_hit(self):
        tree = ET.fromstring('<Doc><Skill><Gem skillId="WolfPackPlayer"/></Skill></Doc>')
        assign_pack(tree, {"Group1CompanionCount": 4})
        self.assertEqual(tree.find("Skill/Gem").get("count"), "4")
        with self.assertRaises(ValueError):
            assign_pack(tree, {"Group1CompanionCount": 2.5})
        row = self.hit_row(dict(MinionAverageDamage=36.75, MinionHitAfterDefence=9.1875,
                                FullDPS=44.1, PackSteadyHitDPS=45.9375),
                           MinionHit=9.1875, MinionDPS=11.484375, FullDPS=45.9375)
        self.assertEqual(row["Различия"], "FullDPS")
        self.assertEqual(row["Go MinionAverageDamage"], 36.75)
        self.assertEqual(row["Go PackSteadyHitDPS"], row["PoB FullDPS"])

    def test_missing_companion_keeps_raw_difference(self):
        row = self.hit_row(dict(CompanionGroup=1, FullDPS=5), FullDPS=0, sources=[])
        self.assertIn("нет источника", row["Основание сравнения FullDPS"])
        self.assertEqual(row["Различия"], "FullDPS")
        row = self.hit_row(dict(CompanionGroup=1, FullDPS=5), FullDPS=0, sources=[["A", 0, 1]])
        self.assertFalse(row["Основание сравнения FullDPS"])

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

    def hit_row(self, stats, **metrics):
        case = dict(self.case, name="Камень", kind="умение", xml="1.xml")
        return row_for("Ripwire", case, dict(stats=stats, issues=[]), dict(self.result, **metrics))

    def test_hit_after_defence_and_accuracy(self):
        stats = dict(AverageDamage=18.36, DamagePerAttempt=4.59, SkillPartDPS=6, DirectHitDPS=5.7375)
        row = self.hit_row(stats, AverageDamage=4.59, SkillDPS=5.7375)
        self.assertEqual(row["Различия"], "")
        self.assertEqual(row["Go AverageDamage"], 18.36)
        self.assertEqual(row["Go DamagePerAttempt"], 4.59)
        self.assertEqual(row["Go ComparableHitDPS"], 5.7375)
        self.assertNotIn("ComparableHitDPS", stats)

    def test_stream_and_missing_attempt(self):
        stats = dict(DirectHitDPS=10, SingleStreamDPS=20, AverageDamage=80)
        row = self.hit_row(stats, AverageDamage=80, HitSpeed=2, SkillDPS=10)
        self.assertEqual(row["Различия"], "SkillDPS")
        self.assertEqual(row["Go ComparableHitDPS"], 20)
        self.assertEqual(row["Go DamagePerAttempt"], "")
        row = self.hit_row(dict(DirectHitDPS=10), HitSpeed=2, SkillDPS=10)
        self.assertEqual(counts([row])["сопоставлено показателей"]["SkillDPS"], 0)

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
