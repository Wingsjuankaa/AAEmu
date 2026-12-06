import copy
import json
import sys
from pathlib import Path
import struct
import tempfile
import unittest

sys.path.insert(0,str(Path(__file__).resolve().parents[1]))
from RunAa10ZoneGoSignalWorldProof import immediate_injections, validate_injection, verify_immediate_events, write_command
from RunAa10ZoneGoSignalProof import decode


def fixtures():
    return json.loads((Path(__file__).resolve().parents[2]/"AAEmu.ZoneGo/internal/entity/testdata/spawner-event-fixtures.json").read_text())


class ImmediateWorldProofTests(unittest.TestCase):
    def test_commands_are_separate_immutable_files_and_duplicate_sequence_is_rejected(self):
        _,inputs=immediate_injections(fixtures())
        with tempfile.TemporaryDirectory() as tmp:
            root=Path(tmp)
            write_command(root,1,inputs[0])
            with (root/"0001.json").open() as first:
                write_command(root,2,inputs[1])
                self.assertEqual(json.load(first)["frame_hex"],inputs[0])
            with self.assertRaises(RuntimeError):write_command(root,1,inputs[1])
            self.assertEqual(json.loads((root/"0001.json").read_text())["sequence"],1)
            self.assertEqual(json.loads((root/"0002.json").read_text())["sequence"],2)

    def test_derived_inputs_preserve_creators_and_add_only_declared_native_fields(self):
        codes,inputs=immediate_injections(fixtures())
        self.assertEqual(codes,[8,7,5,5,8,6,7,2,6,5,4,8,5])
        self.assertEqual({decode(bytes.fromhex(h)[4:])["Creator"]["Type"] for h in inputs},{0,1})
        for i,h in enumerate(inputs):
            raw=bytes.fromhex(h);e=decode(raw[4:])
            self.assertTrue(validate_injection(raw,True))
            self.assertEqual(e["LifeTime"],60)
            self.assertEqual(e["Reason"]["Type"],4 if i in (2,9) else 0)
            if i in (2,9):self.assertEqual(e["Reason"]["Scalar32"],0xabcdef01)
            if e["Creator"]["Type"]==1:self.assertEqual(e["Creator"]["OwnerID"],0x10203040aabbccdd)
            else:self.assertEqual(e["Creator"]["CharacterID"],0xfedcba9876543210)
        broken=bytearray.fromhex(inputs[0]);struct.pack_into("<H",broken,0,2)
        self.assertFalse(validate_injection(broken,True))
        self.assertFalse(validate_injection(bytes.fromhex(inputs[2]),False))

    def test_verifier_rejects_context_loss_duplicate_budget_and_unclosed_population(self):
        codes,inputs=immediate_injections(fixtures())
        events=[]
        for i,code in enumerate(codes):
            count=1 if i in (0,3,6,9) else 0
            events.append({"Kind":"spawner_signal_applied","SpawnerSignal":{"Event":{"Code":code},"Plan":{"Disposition":"accepted" if i<11 else "ignored_disabled"},
                "After":{"Active":i in (1,6),"Reserved":1},"PolicyAfter":{"Enabled":i<10},"ImmediateUnitsAnnounced":count,"SynchronousAttempts":count}})
        for i,index in enumerate((0,3,6,9)):
            e=decode(bytes.fromhex(inputs[index])[4:])
            ctx={k:e[k] for k in ("Creator","Reason","DespawnOnCreatorDeath","UseSummonerAggroTarget","LifeTime")};ctx["TrailingType"]=e["SpawnType"]
            events.append({"Kind":"population_notice","PopulationNotice":{"Immediate":True,"Ref":{"SpawnerID":113075},"Context":ctx,"Attempt":{"RetryMS":0}}})
            events.append({"Kind":"npc_snapshot_created","Entities":{"last_id":200+i},"CreatedSpawn":{"spawner_id":113075,"template_id":13012,"group_id":0}})
        events.append({"Kind":"npc_lab_retired","Entities":{"created":4,"removed":4,"live":0,"pending":0},"RuntimePopulation":{"FreeSlots":1,"ActorCapacity":1,"ReservedUnits":0,"QueuedWakeups":0,"AnnouncedUnits":4,"ClosedUnits":4}})
        self.assertEqual(len(verify_immediate_events(events,codes,inputs)[1]),4)
        for mutate in (lambda e:e[1]["SpawnerSignal"].update(ImmediateUnitsAnnounced=1),
                       lambda e:e[3]["SpawnerSignal"]["After"].update(Active=True),
                       lambda e:e[13]["PopulationNotice"]["Context"]["Creator"].update(CharacterID=1),
                       lambda e:e[-1]["RuntimePopulation"].update(ReservedUnits=1)):
            broken=copy.deepcopy(events);mutate(broken)
            with self.assertRaises(RuntimeError):verify_immediate_events(broken,codes,inputs)


if __name__=="__main__":unittest.main()
