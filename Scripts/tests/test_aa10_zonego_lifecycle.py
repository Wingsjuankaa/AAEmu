"""Live ownership proof must reject early release and invented source identities."""
import copy
import sys
from pathlib import Path
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from RunAa10ZoneGoLifecycleProof import verify_events, target_states


def fixture():
    row = {"id": 1, "min_population": 0, "maxPopulation": 1, "spawn_delay_min": 1., "spawn_delay_max": 1.}
    source = {100: {"row": row, "members": [{"member_id": 700, "member_type": "Npc", "weight": 1.}], "reason": "eligible",
                    "geometry": {"area": False, "points": [((1., 2., 3.), 0.)], "triangles": []}}}
    unit = {"SpawnerID": 100, "Member": 0, "Area": False, "FirstRequest": 0, "Point": 0, "Triangle": 0,
            "Anchor": [1., 2., 3.], "Heading": 0., "GroupType": 0, "GroupID": 0, "Requests": 1}
    ref = {"SpawnerID": 100, "Key": 0, "Generation": 1}
    lease = {"Key": 0, "Generation": 1, "Unit": unit}
    spawn = {"spawner_id": 100, "spawner_type": 1, "template_id": 700, "member_index": 0, "part_index": 0, "table_index": 0,
             "group_type": 0, "group_id": 0, "group_member_index": 0, "scale": 1., "heading": 0., "x": 1., "y": 2., "z": 3.}
    state = {"Active": True, "Reserved": 1, "Queued": 0, "Vacant": 0, "LastObservedMS": 0, "LastAttemptMS": 0, "RetryMS": 1000, "InFlight": False}
    announced = {"Kind": "population_unit_announced", "NowMS": 0, "Ref": ref, "Lease": lease, "Slots": [0], "Spawns": [spawn], "Scheduler": state,
                 "Attempt": {"Key": 0, "Token": 1, "StartedMS": 0, "RetryMS": 1000, "ForceMinimum": False}}
    closed_state = {**state, "Active": False, "Reserved": 0, "Vacant": 1, "LastObservedMS": 1000}
    closed = {"Kind": "population_unit_closed:shutdown", "NowMS": 1000, "Ref": ref, "Lease": lease, "Slots": [0], "Scheduler": closed_state, "ReleaseUniform": .5, "ReleaseDelayMS": 1000}
    summary = {"requested": 1, "created": 1, "rejected": 0, "removed": 1, "live": 0, "pending": 0}
    runtime = {"Placements": 1, "Units": 1, "ActorCapacity": 1, "ReservedUnits": 0, "QueuedWakeups": 0, "FreeSlots": 1, "AnnouncedUnits": 1, "ClosedUnits": 1, "Stopping": True}
    events = [{"Kind": announced["Kind"], "PopulationNotice": announced},
              {"Kind": "npc_snapshot_created", "RequestSlot": 0, "RequestGeneration": 1, "CreatedSpawn": spawn, "Entities": {"last_id": 1000}},
              {"Kind": closed["Kind"], "PopulationNotice": closed, "RuntimePopulation": runtime},
              {"Kind": "npc_lab_retired", "Entities": summary, "RuntimePopulation": runtime}]
    return events, source


class LifecycleProofTests(unittest.TestCase):
    def test_complete_source_ownership_and_pool(self):
        events, source = fixture()
        ledger, summary, runtime = verify_events(events, source, {}, {700: 1.})
        self.assertEqual(len(ledger), 1)
        self.assertEqual(summary["created"], 1)
        self.assertEqual(runtime["FreeSlots"], 1)

    def test_missing_duplicate_or_early_replies_fail(self):
        events, source = fixture()
        for broken in (events[:1]+events[2:], events[:2]+[events[1]]+events[2:], events[:-1]):
            with self.assertRaises(RuntimeError):
                verify_events(broken, source, {}, {700: 1.})

    def test_wrong_deadline_state_or_slot_is_rejected(self):
        events, source = fixture()
        for mutate in (lambda e: e[0]["PopulationNotice"]["Scheduler"].update(Reserved=0),
                       lambda e: e[2]["PopulationNotice"].update(ReleaseDelayMS=1),
                       lambda e: e[0]["PopulationNotice"].update(Slots=[-1]),
                       lambda e: e[0]["PopulationNotice"]["Attempt"].update(Key=1)):
            broken = copy.deepcopy(events)
            mutate(broken)
            with self.assertRaises(RuntimeError):
                verify_events(broken, source, {}, {700: 1.})

    def test_source_member_template_or_capacity_cannot_be_invented(self):
        events, source = fixture()
        for mutate in (lambda e: e[0]["PopulationNotice"]["Lease"]["Unit"].update(Member=-1),
                       lambda e: e[1]["CreatedSpawn"].update(template_id=701),
                       lambda e: e[-1]["RuntimePopulation"].update(ActorCapacity=2),
                       lambda e: e[1]["Entities"].update(last_id=0x1000000)):
            broken = copy.deepcopy(events)
            mutate(broken)
            with self.assertRaises(RuntimeError):
                verify_events(broken, source, {}, {700: 1.})

    def test_observation_tracks_current_unit_generation(self):
        events, _ = fixture()
        self.assertEqual(target_states(events[:1], {(100, 0)}), {})
        state = target_states(events[:2], {(100, 0)})[(100, 0)]
        self.assertEqual(state["ref"], (100, 0, 1))
        self.assertEqual(state["ids"], {0: 1000})


if __name__ == "__main__":
    unittest.main()
