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
