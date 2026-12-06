"""Bounded Physics selector policy, importable without a canonical project mount."""
from pathlib import Path
import sys
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from InspectAa10ZoneGoPhysicsNative import DEFAULT, selected_addresses


class PhysicsNativeScopeTests(unittest.TestCase):
    def test_explicit_physics_addresses_are_normalized_and_ordered(self):
        self.assertEqual(selected_addresses(DEFAULT), ["351aa730", "350964f0"])
        self.assertEqual(selected_addresses(["35ABCDEF", "35000001"]), ["35abcdef", "35000001"])
        self.assertEqual(len(selected_addresses([f"3500000{i}" for i in range(8)])), 8)

    def test_cross_module_ambiguous_and_unbounded_requests_are_rejected(self):
        for values in ([], ["35000000"] * 2, ["35ABCDEF", "35abcdef"],
                       [f"3500000{i}" for i in range(9)], ["31102c18"], ["393654b0"],
                       ["0x351aa730"], ["351aa730\n"], ["351aa730 other"],
                       ["351aa730;command"], ["351aa73"], ["351aa7300"]):
            with self.subTest(values=values), self.assertRaises(ValueError):
                selected_addresses(values)


if __name__ == "__main__":
    unittest.main()
