import copy
import sys
from pathlib import Path
import unittest

sys.path.insert(0,str(Path(__file__).resolve().parents[1]))
from RunAa10ZoneGoSignalWorldProof import split_frames, verify_events


class SignalWorldProofTests(unittest.TestCase):
    def test_bridge_buffers_partial_frames_and_preserves_boundaries(self):
        buffer=bytearray(b"\x03\x00\x70")
        self.assertEqual(split_frames(buffer),[])
        buffer.extend(b"\x00\xaa\x02\x00\x01\x00\x03")
        self.assertEqual(split_frames(buffer),[b"\x03\x00\x70\x00\xaa",b"\x02\x00\x01\x00"])
        self.assertEqual(buffer,bytearray(b"\x03"))
        with self.assertRaises(RuntimeError):split_frames(bytearray(b"\x01\x00"))

    def test_verifier_rejects_disabled_handler_retirement_and_incomplete_drain(self):
        codes=[1,2,1,6,1,6,1,4,6,1]
        events=[]
        for i,code in enumerate(codes):
            reserved=0 if i in (0,3,5,6) else 1
            events.append({"Kind":"spawner_signal_applied","SpawnerSignal":{
                "Event":{"Code":code},"Plan":{"Disposition":"accepted" if i<8 else "ignored_disabled"},
                "After":{"Active":code==1 and i<8,"Reserved":reserved,"Queued":0},"PolicyAfter":{"Enabled":i<7}}})
        # The last activation has reserved=0 until its queued announcement; the
        # event-4 callback must still see the actor owned, even though inactive.
        events.append({"Kind":"npc_snapshot_created","Entities":{"last_id":123},"CreatedSpawn":{"spawner_id":113075,"template_id":13012,"group_id":0}})
        events.append({"Kind":"npc_lab_retired","Entities":{"created":1,"removed":1,"live":0,"pending":0},
                       "RuntimePopulation":{"FreeSlots":2,"ActorCapacity":2,"ReservedUnits":0,"QueuedWakeups":0,"AnnouncedUnits":1,"ClosedUnits":1}})
        self.assertEqual(len(verify_events(events,codes)[1]),1)
        for mutate in (lambda e:e[7]["SpawnerSignal"]["After"].update(Reserved=0),
                       lambda e:e[7]["SpawnerSignal"]["PolicyAfter"].update(Enabled=True),
                       lambda e:e[1]["SpawnerSignal"]["After"].update(Reserved=0),
                       lambda e:e[-1]["RuntimePopulation"].update(FreeSlots=1),
                       lambda e:e[8]["SpawnerSignal"]["Plan"].update(Disposition="accepted")):
            broken=copy.deepcopy(events);mutate(broken)
            with self.assertRaises(RuntimeError):verify_events(broken,codes)


if __name__=="__main__":unittest.main()
