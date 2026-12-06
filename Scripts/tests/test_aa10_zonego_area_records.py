"""Synthetic native-layout tests, excluded from all retail result counts."""
import hashlib
import io
from pathlib import Path
import struct
import sys
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import InspectAa10ZoneGoAreaRecords as reader


def name(raw):
    return struct.pack("<I", len(raw)) + raw


def points(values=()):
    return struct.pack("<I", len(values)) + b"".join(struct.pack("<3f", *value) for value in values)


def shape(raw_name=b"shape", values=()):
    return name(raw_name) + points(values)


def modifier(raw_name=b"modifier", values=((1., 2., 3.),)):
    return (name(raw_name) + struct.pack("<4IB4fiB", 4, 0x12345678, 2, 0xabcdef01, 0,
                                       3.5, 1.25, 9., -2., -17, 254) + points(values))


def payload(sections=((), (), (), ()), remainder=b"", version=22):
    return (struct.pack("<I", version) + b"".join(struct.pack("<I", len(rows)) + b"".join(rows)
                                                for rows in sections) + remainder)


def inspect(raw, sha=None):
    return reader.inspect(io.BytesIO(raw), len(raw), sha or hashlib.sha256(raw).hexdigest())


class AreaRecordTests(unittest.TestCase):
    def test_native_8_8_1_header_differs_from_previous_csharp(self):
        result = inspect(payload(((), (modifier(),), (), ())))
        record = result["sections"][1]["records"][0]
        self.assertEqual(record["mission_type_low_u32"], 4)
        self.assertEqual(record["mission_type_high_u32_opaque"], 0x12345678)
        self.assertEqual(record["waypoint_connections_low_u32"], 2)
        self.assertEqual(record["waypoint_connections_high_u32_opaque"], 0xabcdef01)
        self.assertEqual(record["altered_raw_u8"], 0)
        self.assertEqual(record["archive_building_id_i32"], -17)
        self.assertEqual(record["light_raw_u8"], 254)
        self.assertEqual(record["height_f32"], 3.5)
        current = record["previous_csharp_17_byte_interpretation"]
        self.assertEqual(current["waypoint_connections_i32"], 0x12345678)
        self.assertEqual(current["altered_raw_u8"], 2)
        self.assertFalse(current["altered_same_boolean"])

    def test_names_preserve_nul_and_non_utf8_bytes(self):
        for make_record, section in ((shape, 0), (modifier, 1)):
            sections = [(), (), (), ()]
            sections[section] = (make_record(b"a\0b\xff"),)
            record = inspect(payload(sections))["sections"][section]["records"][0]
            self.assertEqual(record["name"]["raw_hex"], "610062ff")
            self.assertTrue(record["name"]["contains_nul"])
            self.assertEqual(record["name"]["native_c_string_prefix_hex"], "61")

    def test_raw_altered_byte_and_exact_shape_limits(self):
        record = bytearray(modifier())
        record[4 + len(b"modifier") + 16] = 255
        observed = inspect(payload(((), (record,), (), ())))["sections"][1]["records"][0]
        self.assertEqual(observed["altered_raw_u8"], 255)
        self.assertTrue(observed["altered_nonzero"])
        maximum = shape(b"x" * 1023, ((0., 0., 0.),) * 10000)
        observed = inspect(payload(((maximum,), (), (), ())))["sections"][0]["records"][0]
        self.assertEqual(observed["points"]["count"], 10000)
        self.assertEqual(observed["name"]["byte_count"], 1023)

    def test_all_four_sections_bounds_and_unknown_remainder(self):
        rows = ((shape(b"a", ((-4., 2., 9.), (3., -5., 1.))),), (modifier(),), (shape(),), (shape(),))
        prefix = payload(rows)
        for suffix in (b"", b"\xff\0opaque\x01"):
            result = inspect(prefix + suffix)
            self.assertEqual(result["bytes_consumed"], len(prefix))
            self.assertEqual(result["bytes_remaining"], len(suffix))
            self.assertEqual(result["opaque_remainder_sha256"], hashlib.sha256(suffix).hexdigest())
            self.assertEqual(result["remainder_interpretation"], "UNKNOWN")
            self.assertFalse(result["full_file_semantics_parsed"])
            self.assertEqual(result["sections"][0]["records"][0]["points"]["archive_coordinate_bounds"],
                             {"min": [-4., -5., 1.], "max": [3., 2., 9.]})

    def test_each_prefix_truncation_rejects(self):
        raw = payload(((shape(),), (modifier(),), (shape(),), (shape(),)))
        for end in range(len(raw)):
            with self.subTest(end=end), self.assertRaises(reader.AreaError):
                inspect(raw[:end])

    def test_supported_versions_only(self):
        for version in (21, 22):
            self.assertEqual(inspect(payload(version=version))["version"], version)
        for version in (0, 16, 17, 18, 20, 23, 0xffffffff):
            with self.subTest(version=version), self.assertRaisesRegex(reader.AreaError, "version"):
                inspect(payload(version=version))

    def test_count_name_and_input_limits(self):
        raw = struct.pack("<II", 22, 0xffffffff) + b"\0" * 12
        with self.assertRaisesRegex(reader.AreaError, "section record"):
            inspect(raw)
        for make_record, section in ((shape, 0), (modifier, 1)):
            rows = [(), (), (), ()]
            rows[section] = (make_record(b"x" * 1024),)
            with self.assertRaisesRegex(reader.AreaError, "name length"):
                inspect(payload(rows))
        raw = payload(((name(b"x") + struct.pack("<I", 10001),), (), (), ()))
        with self.assertRaisesRegex(reader.AreaError, "point count"):
            inspect(raw)
        with patch.object(reader, "MAX_TOTAL_RECORDS", 0):
            with self.assertRaisesRegex(reader.AreaError, "total record"):
                inspect(payload(((shape(),), (), (), ())))
        with patch.object(reader, "MAX_TOTAL_POINTS", 0):
            with self.assertRaisesRegex(reader.AreaError, "total point"):
                inspect(payload(((), (modifier(),), (), ())))
        with self.assertRaisesRegex(reader.AreaError, "size limit"):
            reader.inspect(io.BytesIO(), reader.MAX_BYTES + 1, "0" * 64)

    def test_nonfinite_scalar_and_point_reject(self):
        for value in (float("inf"), -float("inf"), float("nan")):
            with self.assertRaisesRegex(reader.AreaError, "nonfinite point"):
                inspect(payload(((shape(values=((value, 0., 0.),)),), (), (), ())))
            record = bytearray(modifier())
            scalar_start = 4 + len(b"modifier") + 17
            for offset in range(scalar_start, scalar_start + 16, 4):
                raw = bytearray(record)
                struct.pack_into("<f", raw, offset, value)
                with self.subTest(offset=offset), self.assertRaisesRegex(reader.AreaError, "nonfinite modifier"):
                    inspect(payload(((), (raw,), (), ())))

    def test_hash_covers_unknown_suffix_and_declared_size(self):
        first = payload(remainder=b"original")
        second = payload(remainder=b"modified")
        with self.assertRaisesRegex(reader.AreaError, "SHA-256 mismatch"):
            inspect(second, hashlib.sha256(first).hexdigest())
        with self.assertRaisesRegex(reader.AreaError, "size differs"):
            reader.inspect(io.BytesIO(first + b"extra"), len(first), hashlib.sha256(first).hexdigest())

    def test_mapped_paths_cannot_escape_roots(self):
        with self.assertRaisesRegex(reader.AreaError, "unsafe"):
            reader.resolve_input(Path("/project"), Path("/assets"), "/out/../outside")
        with self.assertRaisesRegex(reader.AreaError, "unknown"):
            reader.resolve_input(Path("/project"), Path("/assets"), "/other/input")


if __name__ == "__main__":
    unittest.main()
