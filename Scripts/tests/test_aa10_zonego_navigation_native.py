"""Original-PE anchoring of navigation candidates; no retail code execution."""
from copy import deepcopy
from pathlib import Path
import struct
import sys
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from InspectAa10ZoneGoNavigationNative import verify_symbol_strings
from test_aa10_zonego_native_export import fixture


class NavigationNativeEvidenceTests(unittest.TestCase):
    def evidence(self):
        raw, data, _ = fixture()
        raw = bytearray(raw)
        raw[600:614] = b"WaypointHuman\0"
        return raw, {"base": data["base"], "symbols": [
            {"address": "39001058", "string": "WaypointHuman"},
            {"address": "39001000", "string": None, "name": "analyst_name_is_not_native_string_proof"}]}

    def test_exact_original_string_including_terminator(self):
        raw, data = self.evidence()
        result = verify_symbol_strings(raw, data)
        self.assertEqual(result["symbol_strings"], 1)
        self.assertEqual(result["string_bytes"], 14)

    def test_mislabeled_or_unbacked_candidates_are_rejected(self):
        raw, data = self.evidence()
        for field, value in (("string", "WaypointHuma"), ("string", "WaypointAlien"),
                             ("address", "39000000"), ("address", "39001400")):
            bad = deepcopy(data)
            bad["symbols"][0][field] = value
            with self.subTest(field=field, value=value), self.assertRaises(ValueError):
                verify_symbol_strings(raw, bad)
        raw[613] = 1
        with self.assertRaises(ValueError):
            verify_symbol_strings(raw, data)

    def test_rebase_and_ambiguous_mapping_are_rejected(self):
        raw, data = self.evidence()
        bad = deepcopy(data)
        bad["base"] = "31000000"
        with self.assertRaises(ValueError):
            verify_symbol_strings(raw, bad)
        struct.pack_into("<H", raw, 134, 2)
        struct.pack_into("<IIII", raw, 440, 512, 0x1000, 512, 512)
        with self.assertRaises(ValueError):
            verify_symbol_strings(raw, data)

    def test_names_without_strings_do_not_inflate_byte_evidence(self):
        raw, data = self.evidence()
        data["symbols"] = data["symbols"][1:]
        self.assertEqual(verify_symbol_strings(raw, data)["symbol_strings"], 0)


if __name__ == "__main__":
    unittest.main()
