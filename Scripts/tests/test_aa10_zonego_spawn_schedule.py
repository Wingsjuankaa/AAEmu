"""Independent scheduling model guards: deadlines, capacity and source precision."""
import importlib.util
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location("spawn_proof", Path(__file__).resolve().parents[1] / "RunAa10ZoneGoSpawnScheduleProof.py")
proof = importlib.util.module_from_spec(spec)
spec.loader.exec_module(proof)


def row(minimum=0, maximum=1):
    return {"id": 1, "min_population": minimum, "maxPopulation": maximum, "spawn_delay_min": 10., "spawn_delay_max": 20.}


def act(op, now, **fields):
    return {"Op": op, "NowMS": now, "RetryMS": 1000, "WindowOpen": True, "Key": 0, "Uniform": .5, "Result": 0, **fields}


class SpawnScheduleReferenceTests(unittest.TestCase):
    def test_delays_preserve_source_seconds_and_truncate_ms(self):
        r = row()
        self.assertEqual([proof.delay(r, u) for u in (0, .25, .5, 1)], [10000, 12500, 15000, 20000])
        r["spawn_delay_min"], r["spawn_delay_max"] = .0001, .0002
        self.assertEqual(proof.delay(r, .5), 0)

    def test_minimum_bypasses_deadline_only(self):
        for minimum in (0, 1):
            m = proof.Reference(row(minimum))
            m.apply(act("activate", 0))
            m.apply(act("attempt", 0))
            m.apply(act("release", 0))
            self.assertIsNone(m.apply(act("attempt", 999))[0])
            self.assertIsNone(m.apply(act("attempt", 1000, WindowOpen=False))[0])
            self.assertEqual(m.apply(act("attempt", 1000))[0] is not None, minimum == 1)

    def test_pending_capacity_and_invalid_release(self):
        m = proof.Reference(row())
        m.apply(act("activate", 0))
        m.apply(act("attempt", 0))
        self.assertIsNone(m.apply(act("attempt", 100000))[0])
        m.apply(act("release", 100000))
        with self.assertRaises(RuntimeError):
            m.apply(act("release", 100000))

    def test_trace_exercises_all_backoffs_and_beyond_signed32(self):
        m = proof.Reference(row(1, 2))
        states = [m.apply(a)[1] for a in proof.trace(row(1, 2))]
        self.assertTrue({1000, 60000, 600000}.issubset({s["RetryMS"] for s in states}))
        self.assertGreater(states[-1]["LastObservedMS"], 2**31)
        self.assertTrue(all(s["Reserved"] + s["Queued"] + s["Vacant"] == 2 for s in states))


if __name__ == "__main__":
    unittest.main()
