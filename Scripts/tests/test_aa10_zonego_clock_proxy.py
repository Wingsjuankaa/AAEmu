import importlib.util
from pathlib import Path
import struct
import unittest

spec = importlib.util.spec_from_file_location("clock_driver", Path(__file__).resolve().parents[1] / "aa10_zonego_clock_proxy.py")
driver = importlib.util.module_from_spec(spec)
spec.loader.exec_module(driver)


class ClockDriverTests(unittest.TestCase):
    def test_only_clock_bodies_change_and_literal_24_is_retained(self):
        self.assertEqual(driver.rewrite(2, b"unchanged-npc", 6), b"unchanged-npc")
        self.assertEqual(driver.rewrite(0x54, struct.pack("<f", 12), 24), struct.pack("<f", 24))
        self.assertEqual(driver.rewrite(0x55, struct.pack("<4f", 12, .0016666, 0, 24), 6), struct.pack("<4f", 6, 0, 0, 24))
        self.assertEqual(driver.rewrite(0x85, b"\x01\x02\x03\x04", 6), b"\x01\x02\x03\x04")

    def test_invalid_clock_and_framing_are_not_forwarded(self):
        for opcode, body, hour in ((0x54, b"", 6), (0x55, bytes(15), 6), (0x54, bytes(4), 25), (0x54, struct.pack("<f", float("nan")), 6)):
            with self.assertRaises(ValueError):
                driver.rewrite(opcode, body, hour)
        for opcode, body in ((65536, b""), (1, bytes(65534))):
            with self.assertRaises(ValueError):
                driver.frame(opcode, body)


if __name__ == "__main__":
    unittest.main()
