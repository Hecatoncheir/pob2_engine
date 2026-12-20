import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch
import xml.etree.ElementTree as ET

from recheck_damage import einhar, explain, frenzy, hidden, scenario


class DamageReviewTest(unittest.TestCase):
    def test_unknown_loss_never_passes(self):
        old = {"ID": "other", "Камень": "Умение"}
        self.assertIsNone(explain(None, None, old, {"other": {"Результат": "служебная запись"}}))
        self.assertIsNone(explain(None, None, old, {}))

    def test_linked_spell_is_not_the_root(self):
        with tempfile.TemporaryDirectory() as root:
            folder = Path(root)
            (folder / "xml").mkdir()
            (folder / "xml" / "test.xml").write_text(
                '<Skills><Skill><Gem gemId="first"/><Gem gemId="second"/></Skill></Skills>'
            )
            row = {"ID": "first", "Умение": "first", "Тип": "умение", "XML": "test.xml"}
            scenario(folder, row)
            with self.assertRaises(ValueError):
                scenario(folder, dict(row, ID="second"))

    @patch("recheck_damage.report")
    def test_hidden_requires_identity_and_diagnostic(self, report):
        doc = ET.fromstring("<Skills><Gem/></Skills>")
        for stats, issues in [({}, []), ({"Life": 1}, ["unavailable"])]:
            report.side_effect = [(stats, issues), ({}, [])]
            with self.assertRaises(ValueError):
                hidden(None, doc)

    @patch("recheck_damage.report")
    def test_zero_on_charged_attack_fails(self, report):
        zero = {"Group1Strikes": 0, "FrenzyChargesSpent": 0, "RotationManaSpent": 0, "FullDPS": 0}
        report.return_value = (zero, [])
        with self.assertRaises(ValueError):
            frenzy(None, ET.fromstring("<Config><ConfigSet/></Config>"))
        self.assertEqual(report.call_count, 2)

    @patch("recheck_damage.report")
    def test_einhar_must_restore_damage_at_threshold(self, report):
        report.return_value = ({"FullDPS": 0, "EinharDamageBlocked": 1}, [])
        doc = ET.fromstring("<Build><Skill><Gem/><Gem/></Skill><Config><ConfigSet/></Config></Build>")
        with self.assertRaises(ValueError):
            einhar(None, doc, {"FullDPS": "10"})
        self.assertEqual(report.call_count, 2)
