from copy import deepcopy
import hashlib
from pathlib import Path
import struct
import sys
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from VerifyAa10ZoneGoCompiledAssets import compare_cgf, compare_physical


def cgf_fixture():
    expected = {"file_sha256": "1" * 64, "bytes": 80, "file_type_word": "ffff0000", "version_word": "00000745",
                "table_offset": 20, "table_count": 1, "chunks": [{"table_row_u32": ["dead1234", "80000800", "00000038", "ffffffff", "00000018"],
                    "slot2_observed_offset": 56, "bytes": 24, "sha256": "2" * 64}]}
    actual = {"schema_version": 1, "profile": "raw-cgf-744-745-unique-ids", "input_sha256": "1" * 64,
              "input_bytes": 80, "magic_hex": "43727954656b0000", "file_type_raw_hex": "ffff0000",
              "file_version": 0x745, "table_offset": 20, "chunk_count": 1, "index_bytes": 8,
              "chunk_order": "signed-id-ascending", "chunks": [{"table_row": 0, "type_raw_hex": "dead1234",
                "version_raw_hex": "80000800", "version_low31": 0x800, "version_high_bit": True,
                "id": -1, "offset": 56, "size": 24, "raw_sha256": "2" * 64}]}
    return expected, actual


def physical_fixture():
    metadata = bytes(range(64))
    box = struct.pack("<9fi6f", 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 0, 1, 1, 1)
    blob = struct.pack("<I", 1) + metadata + struct.pack("<i", 0) + box + box + struct.pack("<i", 1)
    digest = hashlib.sha256(blob).hexdigest()
    spans = [("metadata64", "descriptor_metadata64", 4, 64), ("kind_word", "geometry_kind", 68, 4),
             ("box64", "CBoxGeom_primitive64", 72, 64), ("single_tree_box64", "CSingleBoxTree_box64", 136, 64),
             ("single_tree_word", "CSingleBoxTree_field50", 200, 4)]
    expected = {"blob_sha256": digest, "blob_bytes": 204, "bytes_remaining": 0, "cursor": 204,
                "geometry_kind": 0, "descriptor_metadata64_hex": metadata.hex(),
                "tree": {"box64_hex": box.hex(), "field50": 1}, "reads": []}
    actual = {"schema_version": 1, "profile": "observed-physical-stream-box-or-embedded-trimesh",
              "input_sha256": digest, "input_bytes": 204, "index_bytes": 0, "kind_raw": 0,
              "descriptor_metadata64_hex": metadata.hex(), "collision_queries_enabled": False,
              "sections": {}, "box64_hex": box.hex(), "single_tree_box64_hex": box.hex(), "single_tree_word_raw_hex": "00000001"}
    for name, label, offset, size in spans:
        fields = {"offset": offset, "bytes": size, "sha256": hashlib.sha256(blob[offset:offset + size]).hexdigest()}
        expected["reads"].append({"label": label, **fields})
        actual["sections"][name] = fields
    return expected, actual, blob


class CompiledAssetProjectionTests(unittest.TestCase):
    def test_cgf_preserves_signed_id_unknown_type_and_high_version_bit(self):
        expected, actual = cgf_fixture()
        self.assertEqual(compare_cgf(expected, actual)["chunks"], 1)

    def test_cgf_requires_every_raw_field_and_hash(self):
        expected, original = cgf_fixture()
        for field, value in (("table_row", 1), ("type_raw_hex", "cccc0018"), ("version_raw_hex", "00000800"),
                             ("version_low31", 0), ("version_high_bit", False), ("id", 0xffffffff),
                             ("offset", 40), ("size", 40), ("raw_sha256", "0" * 64)):
            actual = deepcopy(original)
            actual["chunks"][0][field] = value
            with self.subTest(field=field), self.assertRaises(ValueError):
                compare_cgf(expected, actual)

    def test_physical_reads_all_sections_against_independent_offsets_and_bytes(self):
        expected, actual, blob = physical_fixture()
        self.assertEqual(compare_physical(expected, actual, blob)["bytes"], 204)

    def test_physical_rejects_omitted_or_relabelled_spans_and_gameplay_claims(self):
        expected, original, blob = physical_fixture()
        for mutate in [lambda r: r["sections"].pop("box64"),
                       lambda r: r["sections"]["box64"].update(offset=136),
                       lambda r: r["sections"]["box64"].update(sha256="0" * 64),
                       lambda r: r.update(collision_queries_enabled=True),
                       lambda r: r.update(single_tree_word_raw_hex="00000000")]:
            actual = deepcopy(original)
            mutate(actual)
            with self.assertRaises(ValueError):
                compare_physical(expected, actual, blob)


if __name__ == "__main__":
    unittest.main()
