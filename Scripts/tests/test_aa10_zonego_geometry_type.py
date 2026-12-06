"""Exercise the CLI's native word to C# raw-byte diagnostic projection."""
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


SCRIPT = Path(__file__).resolve().parents[1] / "VerifyAa10ZoneGoGeometry.py"


def probes(native_type):
    zero_vector = {"X": 0, "Y": 0, "Z": 0}
    node = {"ID": 17, "Dir": zero_vector, "Up": zero_vector, "Pos": zero_vector,
            "Index": 42, "Obstacles": [0, 1, 2], "Type": native_type,
            "Flags0": 0xa5, "Flags1": 0x5a}
    go = {"profile": "geometry-format-spike", "gameplay_ready": False,
          "nodes": 1, "links": 0, "canonical_sha256": "a" * 64,
          "bounds": {"Min": zero_vector, "Max": zero_vector},
          "node_samples": {"17": node}, "link_samples": {}}
    cs = {"profile": "geometry-format-spike-csharp-reference", "gameplay_ready": False,
          "node_count": 1, "link_count": 0, "canonical_sha256": "a" * 64,
          "bounds_min": [0, 0, 0], "bounds_max": [0, 0, 0],
          "node_samples": [{"id": 17, "dir": [0, 0, 0], "up": [0, 0, 0],
                            "pos": [0, 0, 0], "index": 42, "obstacles": [0, 1, 2],
                            "flags": [native_type & 255, native_type >> 8, 0xa5, 0x5a]}],
          "link_samples": []}
    return go, cs


class NativeTypeProjectionTests(unittest.TestCase):
    def run_verifier(self, go, cs):
        with tempfile.TemporaryDirectory() as directory:
            go_path = Path(directory) / "go.json"
            cs_path = Path(directory) / "cs.json"
            go_path.write_text(json.dumps(go), encoding="utf-8")
            cs_path.write_text(json.dumps(cs), encoding="utf-8")
            return subprocess.run([sys.executable, str(SCRIPT), "--go-probe", str(go_path),
                                   "--csharp-probe", str(cs_path)], capture_output=True, text=True,
                                  check=False)

    def test_native_word_projects_low_high_and_two_distinct_flag_bytes(self):
        for high in (0, 1, 2, 4, 255):
            for low in (2, 4):
                with self.subTest(high=high, low=low):
                    go, cs = probes(high << 8 | low)
                    # A native-word probe deliberately has no legacy Unknown field.
                    result = self.run_verifier(go, cs)
                    self.assertEqual(result.returncode, 0, result.stderr)
                    report = json.loads(result.stdout)
                    self.assertEqual(report["node_samples_checked"], 1)
                    self.assertFalse(report["gameplay_ready"])

    def test_mismatch_in_any_of_the_four_raw_bytes_is_rejected(self):
        for byte_index in range(4):
            with self.subTest(byte_index=byte_index):
                go, cs = probes(0xff02)
                cs["node_samples"][0]["flags"][byte_index] ^= 1
                result = self.run_verifier(go, cs)
                self.assertNotEqual(result.returncode, 0)
                self.assertIn("AssertionError", result.stderr)


if __name__ == "__main__":
    unittest.main()
