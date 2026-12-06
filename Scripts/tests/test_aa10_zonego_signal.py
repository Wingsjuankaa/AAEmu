import json
from pathlib import Path
import struct
import sys
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from RunAa10ZoneGoSignalProof import decode, reason_payload, reference_plan


class SignalReferenceTests(unittest.TestCase):
    def body(self):
        path = Path(__file__).resolve().parents[2]/"AAEmu.ZoneGo/internal/entity/testdata/spawner-event-fixtures.json"
        doc = json.loads(path.read_text())
        return bytes.fromhex(doc["fixtures"][0]["frame_hex"])[4:]

    def test_creator_widths_and_reason_payload_do_not_shift_suffix(self):
        b = self.body()
        for reason in range(256):
            for kind in (range(5) if reason in (3, 6) else (0,)):
                p = decode(b[:5]+bytes([reason])+reason_payload(reason, kind)+b[6:])
                self.assertEqual(p["Creator"]["CharacterID"], 0xfedcba9876543210)
                self.assertEqual(p["Creator"]["Value"], 0x89abcdef01234567)
                self.assertEqual(p["LifeTime"], 1.25)
                self.assertEqual(p["Reason"]["Type"], reason)

    def test_partial_bad_creator_cast_and_nonfinite_are_not_published(self):
        b = self.body()
        for cut in range(len(b)):
            self.assertIsNone(decode(b[:cut]))
        self.assertIsNone(decode(b+b"\0"))
        self.assertIsNone(decode(b[:6]+b"\xff"+b[7:]))
        self.assertIsNone(decode(b[:5]+b"\x06\xff"+b[6:]))
        self.assertIsNone(decode(b[:-4]+struct.pack("<f", float("nan"))))

    def test_native_gate_uses_reason_and_clear_precedes_one_shot(self):
        ordinary = {"Enabled": True, "TowerDefense": False, "GameSchedule": False}
        schedule = {**ordinary, "GameSchedule": True}
        self.assertEqual(reference_plan(schedule, 1, 0)["Count"], 0)
        self.assertEqual(reference_plan(schedule, 1, 2)["Disposition"], "accepted")
        self.assertEqual(reference_plan(ordinary, 4, 0)["Actions"][2]["Kind"], "disable_events")
        self.assertNotIn("remove_spawned", [a["Kind"] for a in reference_plan(ordinary, 5, 4)["Actions"]])
        for event in (5, 7, 8):
            actions = [a["Kind"] for a in reference_plan(ordinary, event, 0)["Actions"]]
            self.assertLess(actions.index("clear_queue"), actions.index("spawn_all_once"))
        self.assertTrue(reference_plan(schedule, 6, 2)["Actions"][1]["RespectState2"])


if __name__ == "__main__":
    unittest.main()
