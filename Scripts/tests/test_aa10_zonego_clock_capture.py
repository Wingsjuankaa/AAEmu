"""TCP evidence must reject gaps or contradictory retransmissions."""
import importlib.util
from pathlib import Path
import struct
import unittest

spec=importlib.util.spec_from_file_location("clock_proof",Path(__file__).resolve().parents[1]/"RunAa10ZoneGoClockProof.py")
proof=importlib.util.module_from_spec(spec)
spec.loader.exec_module(proof)


def segment(seq,data):return {"seq":seq&0xffffffff,"hex":data.hex()}


class ClockCaptureTests(unittest.TestCase):
    def test_fragmentation_overlap_retransmission_and_sequence_wrap(self):
        raw=struct.pack("<HHf",6,0x54,6.25)+struct.pack("<HHI",6,0x85,12345)
        for base in (1000,0xfffffffc):
            parts=[segment(base,raw[:7]),segment(base+5,raw[5:12]),segment(base+7,raw[7:]),segment(base,raw[:7])]
            self.assertEqual(proof.frames(parts),[(0x54,struct.pack("<f",6.25)),(0x85,struct.pack("<I",12345))])

    def test_missing_or_conflicting_bytes_cannot_be_accepted(self):
        raw=struct.pack("<HHf",6,0x54,6.25)
        for parts in ([segment(100,raw[:4]),segment(105,raw[5:])],
                      [segment(100,raw[:6]),segment(104,b"\xff"+raw[5:])],
                      [segment(100,raw[:-1])]):
            with self.assertRaises(RuntimeError):proof.frames(parts)


if __name__=="__main__":unittest.main()
