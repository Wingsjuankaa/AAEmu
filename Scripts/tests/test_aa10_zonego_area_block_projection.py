from copy import deepcopy
import hashlib
import io
import json
from pathlib import Path
import struct
import sys
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from InspectAa10ZoneGoAreaRecords import inspect
from VerifyAa10ZoneGoAreaBlock import compare, decode_json


def fixture(negative_zero=False):
    name = b"a\xff"
    header = struct.pack("<QQB", 0xffffffff00000004, 0x0102030400000002, 128)
    x = -0.0 if negative_zero else 1.8
    scalars = struct.pack("<4fi", x, .5, 10, -2, -12)
    xyz = struct.pack("<3f", x, -1, 2.3)
    record = struct.pack("<I", len(name)) + name + header + scalars + bytes([2]) + struct.pack("<I", 1) + xyz
    raw = struct.pack("<III", 22, 0, 1) + record + bytes(8)
    digest = lambda value: hashlib.sha256(value).hexdigest()
    expected = inspect(io.BytesIO(raw), len(raw), digest(raw))
    actual = {"profile": "native-area-four-section-block-v1", "mode": "strict-four-section-block",
              "input_sha256": digest(raw), "input_bytes": len(raw), "version": 22, "prefix_records": 1,
              "prefix_points": 1, "bytes_consumed": len(raw), "bytes_remaining": 0,
              "opaque_remainder_sha256": digest(b""), "remainder_interpretation": "UNKNOWN",
              "full_file_semantics_parsed": False, "gameplay_ready": False,
              "prefix_sha256": digest(raw), "accessor_prefix_sha256": digest(raw), "sections": []}
    for section in ("ForbiddenArea", "NavigationModifiers", "DesignerForbiddenArea", "ForbiddenBoundary"):
        entries = []
        if section == "NavigationModifiers":
            entries = [{"name": {"raw_hex": name.hex(), "byte_count": 2}, "has_modifier": True,
                        "raw_record_sha256": digest(record), "raw_header_17_hex": header.hex(),
                        "raw_scalar_20_hex": scalars.hex(), "points": {"count": 1, "raw_xyz_sha256": digest(xyz),
                        "archive_coordinate_bounds": {"min": [x, -1, 2.3], "max": [x, -1, 2.3]}},
                        "modifier": {"MissionType": {"Low32": 4, "High32": 0xffffffff},
                                     "WaypointConnections": {"Low32": 2, "High32": 0x01020304}, "AlteredRaw": 128,
                                     "Height": x, "NodeAutoConnectDistance": .5, "MaxZ": 10, "MinZ": -2,
                                     "ArchiveBuildingID": -12, "LightRaw": 2}}]
        actual["sections"].append({"name": section, "count": len(entries), "records": entries})
    return expected, actual


class AreaBlockProjectionTests(unittest.TestCase):
    def test_independent_bytes_and_float32_json_roundtrip(self):
        expected, actual = fixture()
        self.assertEqual(compare(expected, actual), {"records": 1, "points": 1, "modifiers": 1,
                         "all_record_and_point_hashes_match": True})

    def test_prefix_mode_also_accepts_an_empty_remainder(self):
        expected, actual = fixture()
        actual["mode"] = "four-section-prefix-with-unknown-remainder"
        self.assertEqual(compare(expected, actual)["records"], 1)

    def test_go_negative_zero_json_retains_float32_sign(self):
        expected, actual = fixture(negative_zero=True)
        encoded = json.dumps(actual).replace("-0.0", "-0")
        self.assertEqual(compare(expected, decode_json(encoded))["points"], 1)
        with self.assertRaises(ValueError):
            compare(expected, json.loads(encoded))

    def test_derived_bounds_allow_opposite_zero_signs_without_changing_raw_hashes(self):
        expected, actual = fixture(negative_zero=True)
        expected["sections"][1]["records"][0]["points"]["archive_coordinate_bounds"]["min"][0] = 0.0
        self.assertEqual(compare(expected, actual)["points"], 1)

    def test_prefix_digest_has_an_independent_reference_even_with_a_suffix(self):
        expected, actual = fixture()
        for report in (expected, actual):
            report.update(input_bytes=report["input_bytes"] + 20, input_sha256="1" * 64, bytes_remaining=20)
        actual["mode"] = "four-section-prefix-with-unknown-remainder"
        self.assertEqual(compare(expected, actual)["records"], 1)
        actual["prefix_sha256"] = actual["accessor_prefix_sha256"] = "0" * 64
        with self.assertRaises(ValueError):
            compare(expected, actual)

    def test_native_enum_high_words_and_raw_fields_cannot_be_discarded(self):
        expected, original = fixture()
        for field, value in (("MissionType", {"Low32": 4, "High32": 0}),
                             ("WaypointConnections", {"Low32": 0, "High32": 2}),
                             ("AlteredRaw", 1), ("Height", 1.81), ("ArchiveBuildingID", 12)):
            actual = deepcopy(original)
            actual["sections"][1]["records"][0]["modifier"][field] = value
            with self.subTest(field=field), self.assertRaises(ValueError):
                compare(expected, actual)

    def test_complete_record_points_names_and_bounds_are_checked(self):
        expected, original = fixture()
        mutations = [lambda r: r.update(raw_record_sha256="0" * 64),
                     lambda r: r["points"].update(raw_xyz_sha256="0" * 64),
                     lambda r: r["name"].update(raw_hex="6100"),
                     lambda r: r["points"]["archive_coordinate_bounds"].update(min=[1.81, -1, 2.3]),
                     lambda r: r.update(raw_header_17_hex="0" * 34)]
        for change in mutations:
            actual = deepcopy(original)
            change(actual["sections"][1]["records"][0])
            with self.assertRaises(ValueError):
                compare(expected, actual)

    def test_modes_counts_and_semantics_are_not_inferred_from_matching_hash(self):
        expected, original = fixture()
        for field, value in (("mode", "native-complete"), ("gameplay_ready", True),
                             ("full_file_semantics_parsed", True), ("bytes_remaining", 20),
                             ("accessor_prefix_sha256", "0" * 64), ("prefix_records", 2)):
            actual = deepcopy(original)
            actual[field] = value
            with self.subTest(field=field), self.assertRaises(ValueError):
                compare(expected, actual)


if __name__ == "__main__":
    unittest.main()
