from copy import deepcopy
from pathlib import Path
import sys
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from RunAa10ZoneGoContextProof import contexts, verify_events


class ContextProofTests(unittest.TestCase):
    def test_cases_cover_both_creators_all_reason_arms_and_cast_actions(self):
        cases = contexts()
        self.assertEqual(len(cases), 30)
        for creator in (0, 1):
            selected = [c for c in cases if c["Creator"].get("Type", 0) == creator]
            self.assertEqual({c["Reason"].get("Type", 0) for c in selected}, {0, 1, 2, 3, 4, 6, 9})
            for typ in (3, 6):
                self.assertEqual({c["Reason"]["CastAction"][0] for c in selected if c["Reason"].get("Type") == typ}, set(range(5)))
        self.assertEqual({(c["DespawnOnCreatorDeath"], c["UseSummonerAggroTarget"]) for c in cases},
                         {(False, False), (True, False), (False, True), (True, True)})

    def fixture(self):
        spawns = [{"spawner_id": 11, "template_id": 31}, {"spawner_id": 12, "template_id": 32}]
        events = [{"Kind": "npc_snapshot_created", "RequestSlot": i, "RequestGeneration": 1, "CreatedSpawn": s} for i, s in enumerate(spawns)]
        events += [{"Kind": "npc_lab_retired", "Entities": {"requested": 2, "created": 2, "removed": 2, "pending": 0, "live": 0, "rejected": 0}}]
        return events, spawns

    def test_incomplete_or_foreign_resolution_cannot_pass(self):
        events, spawns = self.fixture()
        self.assertEqual(verify_events(events, spawns)[1]["created"], 2)
        mutations = [lambda e: e.pop(0), lambda e: e.append(deepcopy(e[0])),
                     lambda e: e[1].update(RequestSlot=0), lambda e: e[1].update(RequestGeneration=2),
                     lambda e: e[1]["CreatedSpawn"].update(template_id=999), lambda e: e.pop(),
                     lambda e: e[-1]["Entities"].update(pending=1), lambda e: e[-1]["Entities"].update(removed=1)]
        for mutate in mutations:
            changed = deepcopy(events)
            mutate(changed)
            with self.assertRaises(RuntimeError):
                verify_events(changed, spawns)


if __name__ == "__main__":
    unittest.main()
