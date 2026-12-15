import unittest
from matrix import compare, metrics, coverage


class MatrixTest(unittest.TestCase):
    def setUp(self):
        row = dict(input='a',weaponSet=3,stats={'Life':100},issues=[
            dict(code='unsupported',path='tree',message='Позиция 42 (Свойство)'),
            dict(code='invalid',path='item.2')])
        self.rows={'a':metrics(row)}

    def test_separate_coverage(self):
        report=coverage(self.rows)
        self.assertEqual(report['invalid'],['a'])
        self.assertEqual(report['examples'],{'tree.42':'a'})
        self.assertEqual(report['weaponSets'][3],1)

    def test_change_including_missing_or_zero(self):
        old=self.rows['a']
        new=dict(old,stats=dict(old['stats'],FullDPS=0),weapon=1)
        changes=list(compare(self.rows,{'a':new}))
        self.assertEqual(changes,[['a','FullDPS',None,0],['a','weapon',3,1]])
        with self.assertRaises(ValueError):
            list(compare(self.rows,{'a':dict(new,input='other')}))
