from contextlib import closing
from copy import deepcopy
from pathlib import Path
import sqlite3
import sys
import tempfile
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from RunAa10ZoneGoControlProof import reference
from RunAa10ZoneGoControlledWorldProof import verify_events


class ControlProofTests(unittest.TestCase):
    def test_reference_uses_valid_parents_and_local_loaded_seeds(self):
        with tempfile.TemporaryDirectory() as tmp, closing(sqlite3.connect(":memory:")) as db:
            db.executescript("""
              CREATE TABLE npc_spawners(id,activation_state);
              INSERT INTO npc_spawners VALUES (1,'t'),(2,'t'),(3,'t');
              CREATE TABLE npc_spawner_npcs(npc_spawner_id);
              INSERT INTO npc_spawner_npcs VALUES (1),(2);
              CREATE TABLE game_schedules(id); INSERT INTO game_schedules VALUES (10);
              CREATE TABLE game_schedule_spawners(game_schedule_id,spawner_id);
              INSERT INTO game_schedule_spawners VALUES (999,1),(10,2);
              CREATE TABLE tower_defs(id,target_npc_spawner_id); INSERT INTO tower_defs VALUES (20,3);
              CREATE TABLE tower_def_progs(id,tower_def_id); INSERT INTO tower_def_progs VALUES (30,20);
              CREATE TABLE tower_def_prog_spawn_targets(tower_def_prog_id,spawn_target_type,spawn_target_id);
              INSERT INTO tower_def_prog_spawn_targets VALUES (30,'NpcSpawner',1);
            """)
            path=Path(tmp)/"scene.g"
            path.write_text("".join(f"spawner\n spawnerId {i}\n spawnerType {i}\n" for i in range(1,5)))
            result=reference(db,[{"ZoneID":179,"Path":str(path),"SHA256":"test"}])[0]
            p=result["Policies"]
            self.assertTrue(p[0]["Active"])  # Orphan schedule and seed without members cannot suppress it.
            self.assertTrue(p[1]["GameSchedule"])
            self.assertFalse(p[1]["Active"])
            self.assertFalse(p[2]["Initializable"])
            self.assertFalse(p[3]["Initializable"])
            self.assertEqual(result["Summary"]["SelectedTowerDefinitions"],0)
            self.assertEqual(result["Summary"]["MissingDescriptors"],1)
            self.assertEqual(result["Summary"]["EmptyMemberPlacements"],1)

    def event_fixture(self):
        spawn={"spawner_id":12,"template_id":34}
        policies={12:{"Initializable":True,"Active":True,"TowerDefense":False,"GameSchedule":False}}
        events=[{"Kind":"npc_snapshot_created","CreatedSpawn":spawn,"Entities":{"last_id":56}},
                {"Kind":"population_unit_announced","PopulationNotice":{"Kind":"population_unit_announced","Ref":{"SpawnerID":12}}},
                {"Kind":"npc_lab_retired","Entities":{"requested":1,"created":1,"removed":1,"rejected":0,"live":0,"pending":0},
                 "RuntimePopulation":{"SourceControlled":True,"Scheduled":True,"ControlWithheldPlacements":32,"InitiallyInactive":1,"Placements":329,
                     "FreeSlots":544,"ActorCapacity":544,"ReservedUnits":0,"QueuedWakeups":0,"AnnouncedUnits":1,"ClosedUnits":1}}]
        return events,policies

    def test_verifier_rejects_dormant_actor_or_incomplete_ownership(self):
        events,policies=self.event_fixture()
        self.assertEqual(len(verify_events(events,policies)[0]),1)
        bad=deepcopy(policies);bad[12]["GameSchedule"]=True
        with self.assertRaises(RuntimeError):verify_events(events,bad)
        for change in (lambda e:e[-1]["Entities"].update(pending=1),lambda e:e[-1]["RuntimePopulation"].update(FreeSlots=543),
                       lambda e:e[-1]["RuntimePopulation"].update(ControlWithheldPlacements=31),lambda e:e.insert(0,deepcopy(e[0]))):
            mutated=deepcopy(events);change(mutated)
            with self.assertRaises(RuntimeError):verify_events(mutated,policies)


if __name__=="__main__":unittest.main()
