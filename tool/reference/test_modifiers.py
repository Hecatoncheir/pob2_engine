from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from modifiers import changes, proposals, tree_lines
from passives import read_tree, unsupported


def killed(value):
    text = f'{value} = Damage|INC|-|-|type=Condition/var=KilledRecently'
    return dict(status='parsed', extra='', mods=[[
        'Damage','INC',str(value),'0','0','1','Condition','KilledRecently','0',text]])


class ModifierTests(unittest.TestCase):
    def test_require_complete_match_for_every_amount(self):
        def line(n):
            return f"{n}% increased Damage if you've Killed Recently"
        data = {line(10): killed(10), line(15): killed(15)}
        self.assertEqual(len(proposals(data)), 1)
        self.assertIn('condition: "killedRecently"', proposals(data)[0])
        for bad in [dict(killed(15), extra='if moving'), killed(20),
                    dict(killed(15), status='partial'), dict(killed(15), mods=killed(15)['mods']*2)]:
            data[line(15)] = bad
            self.assertEqual(proposals(data), [])
        data[line(15)] = killed(15)
        data[line(15)]['mods'][0][-1] += '/actor=enemy'
        self.assertEqual(proposals(data), [])

    def test_class_and_ascendancy_overrides(self):
        tree = dict(nodes={'2':dict(lines=['A'])}, classes={'Witch':dict(
            overrides={'3':dict(lines=['B'])}, branches=[dict(overrides={'3':dict(lines=['A'])})])})
        self.assertEqual(tree_lines(tree), {'A':[2,3], 'B':[3]})

    def test_snapshot_diff(self):
        a = dict(lua={'a':'old','b':'same'}, lines={'1':killed(10),'2':killed(15)})
        b = dict(lua={'a':'new','b':'same'}, lines={'1':killed(15),'3':killed(20)})
        self.assertEqual(changes(a,b), {'lua':['a'],'lines':['1','2','3']})

    def test_nodes_are_counted_once(self):
        issue = dict(path='tree',code='unsupported',message='Позиция 4 (Test) — не учтено свойств: 2')
        self.assertEqual(unsupported([issue,issue]), {4})
        with TemporaryDirectory() as tmp:
            log = Path(tmp)/'log'
            log.write_text('POB\tids\t0\t4,5\nPOB\ttree\t0\t4\tTest\t1\textra\ts\n'
                           'POB\ttree\t0\t5\tTest\t1\tjoined\ts\nPOB\tdone\t0\n')
            ids,marked = read_tree(log,1)
            self.assertEqual(ids, {0:{4,5}})
            self.assertEqual(marked, {0:{4}})
            with self.assertRaises(ValueError):
                read_tree(log,2)
