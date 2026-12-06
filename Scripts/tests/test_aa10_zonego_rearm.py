"""Generation proof must reject missing, duplicate or mutated occurrences."""
import copy
import sys
import tempfile
from pathlib import Path
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from RunAa10ZoneGoRearmProof import verify_events, read_events, resolved_cycle


def fixture():
    requests = [{"group_id": 0, "template_id": 1}, {"group_id": 1, "template_id": 2}, {"group_id": 0, "template_id": 3}]
    plan = {"Spawns": requests, "Summary": {"GroupInstances": 1}}
    events = []
    for slot in range(3):
        events.append({"Kind": "npc_snapshot_created", "RequestSlot": slot, "RequestGeneration": 1,
                       "CreatedSpawn": dict(requests[slot]), "Entities": {"last_id": 100+slot}})
    events.append({"Kind": "npc_lab_rearmed", "Rearm": {"Cycle": 1, "Slots": [0, 1], "Generations": [2, 2]}})
    for slot in (0, 1):
        s = dict(requests[slot])
        if slot == 1:
            s["group_id"] = 2
        events.append({"Kind": "npc_snapshot_created", "RequestSlot": slot, "RequestGeneration": 2,
                       "CreatedSpawn": s, "Entities": {"last_id": 200+slot}})
    events.append({"Kind": "npc_lab_retired", "Entities": {"requested": 5, "created": 5, "rejected": 0, "removed": 5, "live": 0, "pending": 0}})
    return events, plan


class RearmProofTests(unittest.TestCase):
    def test_observation_phase_waits_for_selected_snapshots(self):
        events, _ = fixture()
        self.assertIsNone(resolved_cycle(events[:2], [0, 1, 2]))
        self.assertEqual(resolved_cycle(events[:3], [0, 1]), 0)
        self.assertIsNone(resolved_cycle(events[:5], [0, 1]))
        self.assertEqual(resolved_cycle(events, [0, 1]), 1)

    def test_in_progress_log_ignores_only_unterminated_tail(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "events.jsonl"
            path.write_text('{"event":{"Kind":"first"}}\n{"event":', encoding="utf-8")
            self.assertEqual(read_events(path), [{"Kind": "first"}])
            path.write_text('{"event":\n', encoding="utf-8")
            with self.assertRaises(ValueError):
                read_events(path)

    def test_complete_ledger(self):
        events, plan = fixture()
        created, result = verify_events(events, plan, [0, 1], 1)
        self.assertEqual(len(created), 5)
        self.assertEqual(result["removed"], 5)

    def test_missing_or_duplicate_occurrences_fail(self):
        events, plan = fixture()
        for broken in (events[:-1], events[:3]+events[4:], events[:5]+[events[4]]+events[5:], events[:4]+events[5:]):
            with self.assertRaises(RuntimeError):
                verify_events(broken, plan, [0, 1], 1)

    def test_mutated_template_group_id_or_concurrent_world_id_fail(self):
        events, plan = fixture()
        for key, value in (("template_id", 9), ("group_id", 1)):
            broken = copy.deepcopy(events)
            broken[5]["CreatedSpawn"][key] = value
            with self.assertRaises(RuntimeError):
                verify_events(broken, plan, [0, 1], 1)
        broken = copy.deepcopy(events)
        broken[4]["Entities"]["last_id"] = 102
        with self.assertRaises(RuntimeError):
            verify_events(broken, plan, [0, 1], 1)


if __name__ == "__main__":
    unittest.main()
