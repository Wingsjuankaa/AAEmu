"""The controlled test must expose its World gate override and fail closed."""
import copy
import json
import sys
from pathlib import Path
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from RunAa10ZoneGoTemporalProof import controlled_world_config
from RunAa10ZoneGoLifecycleProof import verify_events
from test_aa10_zonego_lifecycle import fixture


class TemporalProofTests(unittest.TestCase):
    def test_only_private_world_gate_setting_changes(self):
        original = {"GameContentRoot": "/app/game", "ZoneGameDataRoot": "/native-game", "ZoneHost": {"Enabled": False},
                    "NpcScheduleGate": {"Enabled": True, "RefreshSeconds": 20}, "other": [1, 2]}
        expected = copy.deepcopy(original)
        expected["NpcScheduleGate"]["Enabled"] = False
        self.assertEqual(json.loads(controlled_world_config(json.dumps(original).encode())), expected)
        for key, value in (("GameContentRoot", "elsewhere"), ("ZoneHost", {"Enabled": True}), ("NpcScheduleGate", {"Enabled": False})):
            broken = {**original, key: value}
            with self.assertRaises(RuntimeError):
                controlled_world_config(json.dumps(broken).encode())

    def test_scheduled_announcements_require_source_window_and_sampled_clock(self):
        events, source = fixture()
        source[100]["row"].update(activation_state="t", startTime=22., endTime=7., destroyTime=8.)
        events[0]["PopulationNotice"]["GameHour"] = 6.
        events[0]["Clock"] = {"Hour": 6.}
        verify_events(events, source, {}, {700: 1.}, scheduled=True)
        for mutate in (lambda e, s: e[0]["PopulationNotice"].update(GameHour=9.),
                       lambda e, s: e[0].update(Clock={"Hour": 7.}),
                       lambda e, s: s[100]["row"].update(activation_state="f")):
            e, s = copy.deepcopy(events), copy.deepcopy(source)
            mutate(e, s)
            with self.assertRaises(RuntimeError):
                verify_events(e, s, {}, {700: 1.}, scheduled=True)

    def test_destroy_predicate_and_pending_reservations_are_checked(self):
        events, source = fixture()
        source[100]["row"].update(activation_state="t", startTime=22., endTime=7., destroyTime=8.)
        events[0]["PopulationNotice"]["GameHour"] = 6.
        events[0]["Clock"] = {"Hour": 6.}
        clock = {"SpawnerID": 100, "PreviousHour": 7.5, "Hour": 8.25, "NowMS": 1000,
                 "Active": True, "WindowOpen": False, "DestroyCrossed": True, "ReservedBefore": 1}
        events.insert(1, {"Kind": "spawner_clock_evaluated", "SpawnerClock": clock})
        verify_events(events, source, {}, {700: 1.}, scheduled=True)
        for field, value in (("DestroyCrossed", False), ("WindowOpen", True), ("ReservedBefore", 0)):
            broken = copy.deepcopy(events)
            broken[1]["SpawnerClock"][field] = value
            with self.assertRaises(RuntimeError):
                verify_events(broken, source, {}, {700: 1.}, scheduled=True)


if __name__ == "__main__":
    unittest.main()
