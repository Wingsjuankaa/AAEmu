"""Synthetic format/rejection tests; never counted as retail observations."""
import hashlib
import io
import json
from pathlib import Path
import struct
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import InventoryAa10ZoneGoNavigationKinds as reader


def node(node_id, kind, index=-1, flags=(0, 0)):
    return struct.pack("<I9f4iHBB", node_id, *([0.0] * 9), index, -1, -1, -1, kind, *flags)


def link(source, target, flags=(0, 0, 0, 0)):
    return struct.pack("<II8f4B", source, target, *([0.0] * 8), *flags)


def payload(nodes=(), links=()):
    return struct.pack("<I6fI", 55, *([0.0] * 6), len(nodes)) + b"".join(nodes) + struct.pack("<I", len(links)) + b"".join(links)


def inspect(raw, sha=None):
    return reader.inventory(io.BytesIO(raw), len(raw), sha or hashlib.sha256(raw).hexdigest())


class InventoryTests(unittest.TestCase):
    def test_u16_high_byte_is_part_of_type_and_link_pair(self):
        raw = payload([node(1, 4, -7, (129, 255)), node(2, 0x104, 22, (2, 3))],
                      [link(1, 2, (9, 8, 255, 7)), link(2, 1)])
        result = inspect(raw)
        self.assertEqual([(r["type_u16"], r["count"]) for r in result["node_types"]], [(4, 1), (260, 1)])
        self.assertEqual(result["node_types"][0]["index_i32"], [{"value": -7, "count": 1}])
        self.assertEqual(result["node_types"][0]["raw_bytes_58_59"], [{"value": (129, 255), "count": 1}])
        self.assertEqual(result["links_by_directed_type_pair"], [
            {"source_type_u16": 4, "target_type_u16": 260, "count": 1},
            {"source_type_u16": 260, "target_type_u16": 4, "count": 1}])
        self.assertIn({"value": (9, 8, 255, 7), "count": 1}, result["raw_link_bytes_40_43"])

    def test_uint32_endpoint_bit_pattern_and_zero_records(self):
        self.assertEqual(inspect(payload())["node_count"], 0)
        self.assertEqual(inspect(payload([node(0xffffffff, 8)], [link(0xffffffff, 0xffffffff)]))["self_links"], 1)

    def test_every_truncation_and_trailing_byte_rejected(self):
        raw = payload([node(1, 2)], [link(1, 1)])
        for length in range(len(raw)):
            with self.subTest(length=length), self.assertRaises(reader.InventoryError):
                inspect(raw[:length])
        with self.assertRaisesRegex(reader.InventoryError, "trailing"):
            inspect(raw + b"x")

    def test_versions_counts_and_size_limits(self):
        for version in (0, 54, 56, 0xffffffff):
            raw = bytearray(payload())
            struct.pack_into("<I", raw, 0, version)
            with self.assertRaisesRegex(reader.InventoryError, "version"):
                inspect(raw)
        raw = bytearray(payload())
        struct.pack_into("<I", raw, 28, 0xffffffff)
        with self.assertRaisesRegex(reader.InventoryError, "node count"):
            inspect(raw)
        struct.pack_into("<I", raw, 28, 0)
        struct.pack_into("<I", raw, 32, 0xffffffff)
        with self.assertRaisesRegex(reader.InventoryError, "link count"):
            inspect(raw)
        with self.assertRaisesRegex(reader.InventoryError, "size limit"):
            reader.inventory(io.BytesIO(), reader.MAX_BYTES + 1, "0" * 64)

    def test_duplicate_ids_and_dangling_endpoints_rejected(self):
        for raw, message in [(payload([node(1, 2), node(1, 4)]), "duplicate"),
                             (payload([node(1, 2)], [link(1, 2)]), "endpoint")]:
            with self.assertRaisesRegex(reader.InventoryError, message):
                inspect(raw)

    def test_nonfinite_bounds_nodes_and_links(self):
        original = payload([node(1, 4)], [link(1, 1)])
        for offset in (4, 36, 32 + 60 + 4 + 8):
            for value in (float("nan"), float("inf"), -float("inf")):
                raw = bytearray(original)
                struct.pack_into("<f", raw, offset, value)
                with self.subTest(offset=offset, value=value), self.assertRaisesRegex(reader.InventoryError, "nonfinite"):
                    inspect(raw)

    def test_hash_mismatch_and_histogram_budget_reject(self):
        with self.assertRaisesRegex(reader.InventoryError, "SHA-256 mismatch"):
            inspect(payload(), "0" * 64)
        with patch.object(reader, "MAX_KEYS", 1):
            with self.assertRaisesRegex(reader.InventoryError, "cardinality"):
                inspect(payload([node(1, 4, 1), node(2, 4, 2)]))

    def test_stream_reads_are_record_sized_not_whole_file(self):
        class BoundedStream(io.BytesIO):
            def read(self, count=-1):
                self_assert = count >= 0 and count <= 60
                if not self_assert:
                    raise AssertionError("unbounded payload read")
                return super().read(count)
        raw = payload([node(i, 4, i % 2) for i in range(1000)], [link(0, 999)])
        result = reader.inventory(BoundedStream(raw), len(raw), hashlib.sha256(raw).hexdigest())
        self.assertEqual(result["node_count"], 1000)

    def test_provenance_requires_unique_entry_exact_size_and_hash(self):
        raw = payload([node(1, 4)])
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "input.bai").write_bytes(raw)
            spec = ("input.bai", "manifest.json", "records", "entry", "bytes", "retail/input.bai")
            entry = {"entry": "retail/input.bai", "bytes": len(raw),
                     "sha256": hashlib.sha256(raw).hexdigest()}
            for entries, message in [([], "missing or ambiguous"), ([entry, entry], "missing or ambiguous"),
                                      ([dict(entry, bytes=len(raw) + 1)], "size mismatch"),
                                      ([dict(entry, sha256="0" * 64)], "SHA-256 mismatch")]:
                (root / "manifest.json").write_text(json.dumps({"records": entries}))
                with self.subTest(message=message), self.assertRaisesRegex(reader.InventoryError, message):
                    reader.inventory_source(root, spec)
            (root / "manifest.json").write_text(json.dumps({"records": [entry]}))
            self.assertEqual(reader.inventory_source(root, spec)["provenance"]["entry"], entry)


if __name__ == "__main__":
    unittest.main()
