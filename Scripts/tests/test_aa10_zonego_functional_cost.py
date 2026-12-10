import copy
import datetime as dt
import struct
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from AnalyzeAa10ZoneGoFunctionalCost import population_action_latency


class PopulationActionLatencyTests(unittest.TestCase):
    def setUp(self):
        self.start = dt.datetime(2026, 12, 10, tzinfo=dt.timezone.utc)
        self.lives = {}
        for role, token in [("primary", 1), ("extra", 2)]:
            digest = bytes(range((token-1)*32, token*32))
            self.lives[role] = {"Assignment": {"Endpoint": {"ZoneId": 149, "InstanceId": 0}, "Epoch": 7},
                                "ObjId": 270+token, "Kind": 1, "Token": token,
                                "SnapshotSha256": dict(zip("ABCD", struct.unpack("<4Q", digest)))}
        self.population = {"primary_life": self.lives["primary"], "extra_life": self.lives["extra"], "samples": []}
        self.windows = {}; self.events = []
        cases = [("one-idle", "one-original-idle", ["primary"], 0, 10),
                 ("two-idle", "two-original-idle", ["primary", "extra"], 10, 30),
                 ("one-after-extra", "one-after-extra-retirement", ["primary"], 30, 40)]
        for suffix, sample_phase, roles, low, high in cases:
            phase = "metrics-original-population-" + suffix
            self.windows[phase] = {"UTC_begin": self.utc(low), "UTC_end": self.utc(high)}
            for role in roles:
                for seconds in (low+.2, high-.2):
                    self.population["samples"].append({"phase": sample_phase, "utc": self.utc(seconds),
                                                       "ObjId": self.lives[role]["ObjId"], "Life": self.lives[role]})
                for seconds in (low+2, low+3):
                    self.events.append(self.event(role, seconds, len(self.events)+1))

    def utc(self, seconds):
        return (self.start + dt.timedelta(seconds=seconds)).isoformat()

    def event(self, role, seconds, sequence):
        life = self.lives[role]; digest = life["SnapshotSha256"]
        q = int(seconds*1e9)
        return {"owner_zone_id": 149, "actor_instance_id": 0, "actor_epoch": 7,
                "action_ack": {"Ticket": {"ZoneID": 149, "ActorInstanceID": 0, "ActorEpoch": 7},
                    "Life": {"ID": life["ObjId"], "Kind": 1, "Token": life["Token"],
                             "SnapshotSHA256": list(struct.pack("<4Q", *(digest[k] for k in "ABCD")))},
                    "Sequence": sequence, "RequestSHA256": [sequence]*32, "Kind": 1, "Status": 1},
                "action_timing": {"request_created_ns": q, "frame_read_ns": q+2000000,
                    "ack_handle_ns": q+3000000, "ack_validated_ns": q+4000000,
                    "request_utc": self.utc(seconds), "ack_utc": self.utc(seconds+.004), "clock_ordered": True}}

    def summarize(self):
        return population_action_latency(iter(self.events), self.population, self.windows)

    def test_exact_lives_components_and_replay(self):
        replay = copy.deepcopy(self.events[0]); del replay["action_timing"]; self.events.append(replay)
        result = self.summarize()
        self.assertEqual(result["matched_nonreplayed_ACKs_all_owners"], 8)
        self.assertEqual(result["replayed_ACKs_not_counted"], 1)
        extra = result["windows"]["metrics-original-population-two-idle"]["by_life"]["extra"]
        self.assertEqual(extra["samples"], 2)
        self.assertEqual(extra["nanoseconds"]["request_to_validated_ack_ns"]["p99_nearest_rank"], 4000000)
        self.assertEqual(extra["nanoseconds"]["input_queue_ns"]["median"], 1000000)

    def test_missing_or_duplicate_clocks_rejected(self):
        original = copy.deepcopy(self.events)
        del self.events[0]["action_timing"]
        with self.assertRaises(AssertionError): self.summarize()
        self.events = original + [copy.deepcopy(original[0])]
        with self.assertRaises(AssertionError): self.summarize()

    def test_wrong_snapshot_and_backward_clock_rejected(self):
        original = copy.deepcopy(self.events)
        self.events[0]["action_ack"]["Life"]["SnapshotSHA256"][0] ^= 1
        with self.assertRaises(AssertionError): self.summarize()
        self.events = original
        self.events[0]["action_timing"]["frame_read_ns"] = 0
        with self.assertRaises(AssertionError): self.summarize()

    def test_changed_utc_origin_and_missing_life_samples_rejected(self):
        original = copy.deepcopy(self.events)
        self.events[1]["action_timing"]["request_utc"] = self.utc(4)
        self.events[1]["action_timing"]["ack_utc"] = self.utc(4.004)
        with self.assertRaises(AssertionError): self.summarize()
        self.events = original
        self.events.pop(5)  # Keep only one measured successful move for the extra life.
        with self.assertRaises(AssertionError): self.summarize()

    def test_control_transition_is_not_a_population_sample(self):
        event = self.event("primary", 9.7, 99)
        event["action_timing"]["ack_validated_ns"] = 10100000000
        event["action_timing"]["ack_utc"] = self.utc(10.1)
        self.events.append(event)
        result = self.summarize()
        self.assertEqual(result["outside_selected_population_moves"], 1)
        self.assertEqual(result["windows"]["metrics-original-population-one-idle"]["by_life"]["primary"]["samples"], 2)


if __name__ == "__main__":
    unittest.main()
