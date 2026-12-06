import json
import copy
from pathlib import Path
import sys
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from RunAa10ZoneGoPersistenceWorldProof import parse_chunk, verify_rows, verify_go_source


class PersistenceWorldProofTests(unittest.TestCase):
    def test_go_verifier_rejects_wrong_mode_world_and_rows_even_with_same_count(self):
        world = {"Name": "instance_hadir_farm", "Mode": 2, "XMLInstance": 0, "Zones": 1}
        reference = {"world_definition": world, "expected_rows": [[70, 202, 0]]}
        good = {"PersistentBootstrap": {"World": world, "Rows": [{"ID": 70, "Type": 202, "State": 0}]}}
        verify_go_source([good], reference)
        for field, value in (("Mode", 3), ("Name", "main_world"), ("XMLInstance", 1), ("Zones", 2)):
            bad = copy.deepcopy(good)
            bad["PersistentBootstrap"]["World"][field] = value
            with self.assertRaises(RuntimeError):
                verify_go_source([bad], reference)
        bad = copy.deepcopy(good)
        bad["PersistentBootstrap"]["Rows"][0]["Type"] = 400
        with self.assertRaises(RuntimeError):
            verify_go_source([bad], reference)
        with self.assertRaises(RuntimeError):
            verify_go_source([{}], reference)

    def test_actual_csharp_chunks_keep_order_high_bits_and_nonboolean_state(self):
        path = Path(__file__).resolve().parents[2] / "AAEmu.ZoneGo/internal/bootstrap/testdata/persistence-fixtures.json"
        data = json.loads(path.read_text())
        rows, flags, counts = [], [], []
        for fixture in data["fixtures"]:
            last, chunk = parse_chunk(bytes.fromhex(fixture["frame_hex"])[4:])
            rows.extend(chunk)
            flags.append(last)
            counts.append(len(chunk))
        self.assertEqual(flags, [0, 0, 1])
        self.assertEqual(counts, [100, 100, 1])
        verify_rows(rows, [[9000-i, 0xf0000000+i, i % 3] for i in range(201)])

    def test_verifier_rejects_wrong_identity_namespace_state_missing_or_reordered_rows(self):
        expected = [[70, 202, 0], [60, 101, 1]]
        for invalid in ([[70, 400, 0], [60, 101, 1]], [[70, 202, 1], [60, 101, 1]],
                        expected[:1], list(reversed(expected)), expected+expected[:1]):
            with self.assertRaises(RuntimeError):
                verify_rows(invalid, expected)

    def test_chunk_parser_rejects_truncation_surplus_and_invalid_final_gates(self):
        for invalid in (b"", b"\1", b"\2\0", b"\0\0", b"\1\0\0", b"\1\1", b"\1\x65"+bytes(909)):
            with self.assertRaises(RuntimeError):
                parse_chunk(invalid)
        self.assertEqual(parse_chunk(b"\1\0"), (1, []))


if __name__ == "__main__":
    unittest.main()
