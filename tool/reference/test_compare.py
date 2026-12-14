import unittest
import xml.etree.ElementTree as ET

from compare import attack_parts, select_part


class PartSelectionTests(unittest.TestCase):
    def test_damage_part_after_controller(self):
        key = "Metadata/Items/Gems/SkillGemRollingSlam"
        gem = ET.Element("Gem", gemId=key)
        select_part(gem, "RollingSlamPlayer", attack_parts())
        self.assertEqual(gem.get("statSetIndex"), "2")
        self.assertEqual(gem.find("StatSetIndex").get("index"), "2")

    def test_existing_spike_selection(self):
        key = "Metadata/Items/Gems/SkillGemEarthshatter"
        gem = ET.Element("Gem", gemId=key, statSetIndex="2")
        entry = ET.SubElement(gem, "StatSetIndex", grantedEffect=key, index="2")
        select_part(gem, "EarthshatterPlayer", attack_parts())
        self.assertEqual(len(gem), 1)
        self.assertEqual(entry.attrib, {"grantedEffect": "EarthshatterPlayer", "index": "2"})


class ComparisonScopeTests(unittest.TestCase):
    def test_explicit_enemy_then_area_then_character(self):
        from compare import adapt
        for items, expected in [({}, '60'), (dict(areaLevel='82'), '82'),
                                (dict(enemyLevel='75', areaLevel='82'), '75')]:
            tree = ET.fromstring('<Doc><Build level="60"/><Config><ConfigSet/></Config></Doc>')
            config = tree.find('Config/ConfigSet')
            for key, value in items.items():
                ET.SubElement(config, 'Input', name=key, number=value)
            adapt(tree, {}, {}, [], {})
            fields = config.findall('Input[@name="enemyLevel"]')
            self.assertEqual([x.get('number') for x in fields], [expected])

    def test_direct_fields_keep_legacy_result(self):
        from audit import direct_reference
        raw = dict(Spirit=1, Evasion=21, AverageDamage=10, SkillPartDPS=50)
        xml = '<Doc><Config><ConfigSet><Input name="areaLevel" number="82"/></ConfigSet></Config></Doc>'
        actual = direct_reference(raw, (0, 1, 5, 82), xml)
        self.assertEqual(actual, dict(Spirit=0, EvasionAfterHit=21, DamagePerAttempt=10, SingleStreamDPS=50))
        self.assertEqual(raw['Spirit'], 1)
        self.assertEqual(direct_reference(raw, (1, 0, 0, 82), xml)['DirectHitDPS'], 50)
        with self.assertRaises(ValueError):
            direct_reference(raw, (0, 0, 0, 60), xml)
