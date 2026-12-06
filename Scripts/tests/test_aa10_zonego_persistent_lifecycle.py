from copy import deepcopy
import sys
from pathlib import Path
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from RunAa10ZoneGoPersistentLifecycleProof import verify_events, verify_snapshot, verify_collection


class PersistentLifecycleProofTests(unittest.TestCase):
    def test_deleted_registry_entry_does_not_prove_world_collection(self):
        verify_collection({"Success": True, "RetiredCopies": 2, "RetainedRetiredCopies": 0})
        for snapshot in ({"Success": True, "RetiredCopies": 2, "RetainedRetiredCopies": 1},
                         {"Success": True, "RetiredCopies": 0, "RetainedRetiredCopies": 0},
                         {"Success": False, "RetiredCopies": 2, "RetainedRetiredCopies": 0}):
            with self.assertRaises(RuntimeError):
                verify_collection(snapshot)

    def fixture(self):
        saved = [[30, 701, 1], [31, 0, 0]]
        rows = [
            {"Kind": "world_bootstrap_complete", "PersistentBootstrap": {"Rows": [
                {"ID": 30, "Type": 701, "State": 1}, {"ID": 31, "Type": 0, "State": 0}]}},
            {"Kind": "persistent_population_restored", "PersistentRestore": {
                "Rows": 2, "Announced": 1, "Inactive": 1, "MissingPlacements": 0, "Incompatible": 0, "Gated": 0}},
            {"Kind": "npc_snapshot_created", "CreatedSpawn": {"spawner_id": 30, "template_id": 701},
             "Entities": {"last_id": 900}},
        ]
        snapshot = {"Units": [{"UnitId": 900, "TemplateId": 701, "IsZoneMirror": True,
                               "OwnerZoneId": 241, "TransformZoneId": 241,
                               "OwnerInstanceId": 100, "TransformInstanceId": 100}]}
        return saved, rows, snapshot

    def test_positive_evidence_requires_real_transform_copy(self):
        saved, rows, snapshot = self.fixture()
        created = verify_events(rows, saved, 1)
        self.assertEqual(created, {30: (701, 900)})
        verify_snapshot(snapshot, 100, created)

    def test_saved_identity_state_order_and_capability_loss_are_rejected(self):
        saved, rows, _ = self.fixture()
        changes = [lambda e: e[0]["PersistentBootstrap"]["Rows"].reverse(),
                   lambda e: e[0]["PersistentBootstrap"]["Rows"][0].update(Type=16),
                   lambda e: e[0]["PersistentBootstrap"]["Rows"][1].update(State=1),
                   lambda e: e[1]["PersistentRestore"].update(Incompatible=1),
                   lambda e: e[1]["PersistentRestore"].update(Gated=1)]
        for change in changes:
            bad = deepcopy(rows)
            change(bad)
            with self.assertRaises(RuntimeError):
                verify_events(bad, saved, 1)

    def test_duplicate_or_ordinary_actor_and_spawn_rejection_are_rejected(self):
        saved, rows, _ = self.fixture()
        for extra in (rows[0], rows[1], rows[2], {"Kind": "population_unit_announced"}, {"Kind": "npc_spawn_rejected"}):
            with self.assertRaises(RuntimeError):
                verify_events(rows+[deepcopy(extra)], saved, 1)

    def test_request_owner_does_not_substitute_for_real_world_transform(self):
        _, _, snapshot = self.fixture()
        for field, value in (("TemplateId", 16), ("OwnerZoneId", 242), ("TransformZoneId", 242),
                             ("OwnerInstanceId", 101), ("TransformInstanceId", 101), ("IsZoneMirror", False)):
            bad = deepcopy(snapshot)
            bad["Units"][0][field] = value
            with self.assertRaises(RuntimeError):
                verify_snapshot(bad, 100, {30: (701, 900)})

    def test_missing_and_extra_world_units_are_rejected(self):
        _, _, snapshot = self.fixture()
        for units in ([], snapshot["Units"]*2):
            with self.assertRaises(RuntimeError):
                verify_snapshot({"Units": units}, 100, {30: (701, 900)})


if __name__ == "__main__":
    unittest.main()
