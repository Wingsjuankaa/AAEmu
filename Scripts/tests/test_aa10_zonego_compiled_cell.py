import copy
import struct
import unittest

from VerifyAa10ZoneGoCompiledCell import compare, project


def node(mask=0, payload=b"", children=b""):
    return struct.pack("<7IiB", 2, 0x7fc00001, 0, 0, 0, 0, 0, len(payload), mask) + payload + children


class CompiledCellProofTests(unittest.TestCase):
    def setUp(self):
        self.data = struct.pack("<i", 1) + b"\xff" * 260 + struct.pack("<i", 0) + node(0x80, b"\xff", node())

    def test_preserves_raw_names_bounds_and_sparse_child(self):
        report = project(self.data)
        self.assertEqual(report["nodes"][1]["slot"], 7)
        self.assertEqual(report["nodes"][0]["bounds_bits"][0], 0x7fc00001)
        self.assertEqual(report["tables"][0]["raw_records_hex"], ["ff" * 260])
        self.assertEqual(compare(self.data, report)["nodes"], 2)

    def test_rejects_changed_parent_or_payload(self):
        report = project(self.data)
        for key, value in [("parent", -1), ("payload_sha256", "0" * 64)]:
            bad = copy.deepcopy(report)
            bad["nodes"][1][key] = value
            with self.assertRaises(ValueError):
                compare(self.data, bad)

    def test_rejects_gameplay_claim_and_normalization(self):
        for change in [lambda r: r.update(collision_queries_enabled=True),
                       lambda r: r["tables"][0].update(raw_records_hex=["00" * 260])]:
            bad = project(self.data)
            change(bad)
            with self.assertRaises(ValueError):
                compare(self.data, bad)

    def test_rejects_incomplete_tree_trailing_data_and_negative_size(self):
        for data in [self.data[:-1], self.data + b"\x00", struct.pack("<ii", 0, 0) + node(1),
                     struct.pack("<ii", 0, 0) + struct.pack("<7IiB", 2, 0, 0, 0, 0, 0, 0, -1, 0)]:
            with self.assertRaises(ValueError):
                project(data)
