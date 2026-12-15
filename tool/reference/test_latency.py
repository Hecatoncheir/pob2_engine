import unittest
from latency import describe, measure, signature


class LatencyTest(unittest.TestCase):
    def test_percentiles(self):
        r = describe([n * 1000000 for n in reversed(range(1, 21))])
        self.assertEqual(r, dict(count=20, p50ms=10, p95ms=19, maximumMs=20))

    def test_signature(self):
        a = dict(stats=dict(Life=100), issues=[dict(code='missing'), dict(code='invalid')])
        b = dict(stats=dict(Life=100), issues=a['issues'][::-1])
        self.assertEqual(signature(a), signature(b))
        b['stats']['FullDPS'] = 0
        self.assertNotEqual(signature(a), signature(b))

    def test_no_samples(self):
        with self.assertRaises(ValueError):
            measure('', [], 2)
