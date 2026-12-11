import copy
import datetime as dt
import struct
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from AnalyzeAa10ZoneGoFunctionalCost import population_action_latency, validate_hold_population, validate_ground_population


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


class HoldPopulationEvidenceTests(unittest.TestCase):
    def fixture(self):
        helper = PopulationActionLatencyTests(); helper.setUp()
        lives = [copy.deepcopy(helper.lives["primary"]), copy.deepcopy(helper.lives["extra"]), copy.deepcopy(helper.lives["extra"])]
        lives[2].update(ObjId=280, Token=8, SnapshotSha256=dict(A=9,B=10,C=11,D=12))
        for life in lives: life["Assignment"]["Endpoint"]["ZoneId"] = 179
        result = dict(schema="original-hold-population-v1", passed=True, simultaneous_original_NPCs=3,
            primary_life=lives[0], extra_lives=lives[1:], extra_retirement_joined=True,
            manual_NPC_pose_HP_target_or_skill=False, extra_combat_or_return_claimed=False, samples=[], extra_RETIRE_ACKs=[])
        for phase, active in [("one-original-idle", [0]), ("three-original-idle", [0,1,2]), ("one-after-extra-retirement", [0])]:
            for i in active:
                template,level,action = [(3484,5,75),(3529,7,69),(7651,1,70)][i]
                for seconds in [1,2]:
                    result["samples"].append(dict(phase=phase, utc=helper.utc(seconds), ObjId=lives[i]["ObjId"], Life=lives[i],
                        TemplateId=template, Level=level, Hp=100, AnimActionId=action, GameDefaultPostureActiveLab=True,
                        position=[i,0,0], rotation=[0,0,i], posture_body_hex="01", full_state_hex="0203"))
        for life in lives[1:]:
            result["extra_RETIRE_ACKs"].append(dict(owner_zone_id=179,actor_epoch=7,actor=dict(Receipt=dict(Operation=4,Status=1,
                ID=life["ObjId"],Token=life["Token"],SnapshotSHA256=list(struct.pack("<4Q", *(life["SnapshotSha256"][k] for k in "ABCD")))))))
        return result

    def test_three_source_lives_and_exact_withdrawals(self):
        counts = validate_hold_population(self.fixture())
        self.assertEqual(list(counts.values()), [1,3,1])

    def test_stale_identity_changed_state_or_missing_actor_rejected(self):
        for mutate in (
            lambda p: p["extra_lives"].__setitem__(1, p["extra_lives"][0]),
            lambda p: p["samples"].pop(2),
            lambda p: p["samples"][4].update(AnimActionId=75),
            lambda p: p["samples"][3].update(Hp=0),
            lambda p: p["samples"][3].update(position=[100,0,0]),
            lambda p: p["extra_RETIRE_ACKs"][1]["actor"]["Receipt"].update(Token=999),
            lambda p: p["extra_RETIRE_ACKs"].pop(),
            lambda p: p.update(extra_combat_or_return_claimed=True),
        ):
            proof = self.fixture(); mutate(proof)
            with self.assertRaises((AssertionError,KeyError)): validate_hold_population(proof)


class HoldNoPostureEvidenceTests(unittest.TestCase):
    def fixture(self):
        p = HoldPopulationEvidenceTests().fixture()
        p.update(schema="original-hold-no-posture-population-v1", simultaneous_original_NPCs=2,
            absent_default_posture_verified=True, extra_posture_action_ACKs=[],
            Game_private_posture_marker_not_assigned_or_compared_to_Go=True)
        p["extra_lives"] = p["extra_lives"][:1]; p["extra_RETIRE_ACKs"] = p["extra_RETIRE_ACKs"][:1]
        p["samples"] = [r for r in p["samples"] if r["TemplateId"] != 7651]
        for row in p["samples"]:
            if row["phase"] == "three-original-idle": row["phase"] = "two-original-idle"
            if row["TemplateId"] == 3529:
                row.update(TemplateId=3597, Level=50, AnimActionId=0, ModelPostureType=0, posture_body_hex="0000")
        return p

    def test_original_none_ignores_private_game_marker_without_fabricating_receipt(self):
        p = self.fixture()
        self.assertEqual(list(validate_hold_population(p).values()), [1,2,1])
        for row in p["samples"]:
            if row["TemplateId"] == 3597: row["GameDefaultPostureActiveLab"] = False
        self.assertEqual(list(validate_hold_population(p).values()), [1,2,1])

    def test_type4_fake_receipt_or_missing_known_none_is_rejected(self):
        for change in (lambda p: p["samples"][4].update(ModelPostureType=4),
                       lambda p: p["samples"][4].update(AnimActionId=75),
                       lambda p: p["samples"][4].update(posture_body_hex="00004b00000001"),
                       lambda p: p.update(extra_posture_action_ACKs=[{"Status":2}]),
                       lambda p: p.update(absent_default_posture_verified=False),
                       lambda p: p.update(Game_private_posture_marker_not_assigned_or_compared_to_Go=False)):
            p = self.fixture(); change(p)
            with self.assertRaises(AssertionError): validate_hold_population(p)


class HoldMixedPopulationEvidenceTests(unittest.TestCase):
    def fixture(self):
        p = HoldPopulationEvidenceTests().fixture()
        p.update(schema="original-hold-mixed-population-v1", simultaneous_original_NPCs=4,
            absent_default_posture_verified=True, extra_posture_action_ACKs=[],
            Game_private_posture_marker_not_assigned_or_compared_to_Go=True)
        none = HoldNoPostureEvidenceTests().fixture()
        life = copy.deepcopy(none["extra_lives"][0])
        life.update(ObjId=281, Token=9, SnapshotSha256=dict(zip("ABCD",struct.unpack("<4Q",bytes(range(96,128))))))
        p["extra_lives"].append(life)
        for row in p["samples"]:
            if row["phase"] == "three-original-idle": row["phase"] = "four-original-idle"
        for row in none["samples"]:
            if row["TemplateId"] == 3597:
                row.update(phase="four-original-idle", Life=life, ObjId=life["ObjId"])
                p["samples"].append(row)
        receipt = none["extra_RETIRE_ACKs"][0]
        receipt["actor"]["Receipt"].update(ID=life["ObjId"],Token=life["Token"],
            SnapshotSHA256=list(struct.pack("<4Q",*(life["SnapshotSha256"][k] for k in "ABCD"))))
        p["extra_RETIRE_ACKs"].append(receipt)
        return p

    def test_four_independent_lives_keep_three_authored_postures_and_original_none(self):
        self.assertEqual(list(validate_hold_population(self.fixture()).values()), [1,4,1])

    def test_missing_life_stale_snapshot_wrong_posture_or_fabricated_ack_is_rejected(self):
        for change in (
            lambda p: p["extra_lives"].pop(),
            lambda p: p["extra_lives"].__setitem__(2,p["extra_lives"][1]),
            lambda p: p["extra_RETIRE_ACKs"][2]["actor"]["Receipt"]["SnapshotSHA256"].__setitem__(0,0),
            lambda p: p["samples"][-1].update(AnimActionId=75),
            lambda p: p["samples"][-1].update(posture_body_hex="04"),
            lambda p: p.update(extra_posture_action_ACKs=[{"Status":1}]),
            lambda p: p.update(samples=[r for r in p["samples"] if r["TemplateId"]!=7651]),
            lambda p: p["extra_RETIRE_ACKs"].pop(),
        ):
            p = self.fixture(); change(p)
            with self.assertRaises((AssertionError,KeyError)): validate_hold_population(p)


class HoldMultiOwnerPopulationEvidenceTests(unittest.TestCase):
    # Synthetic report controls only; the actual World run supplies acceptance.
    def fixture(self):
        p = HoldMixedPopulationEvidenceTests().fixture()
        p.update(schema="original-hold-multi-owner-population-v1", simultaneous_original_NPCs=5, owner_zone_ids=[179,142])
        extra = copy.deepcopy(p["extra_lives"][-1])
        extra.update(ObjId=282,Token=2)
        extra["Assignment"].update(Epoch=8)
        extra["Assignment"]["Endpoint"]["ZoneId"]=142
        p["extra_lives"].append(extra)
        for life in [p["primary_life"],*p["extra_lives"]]:
            life["Assignment"].update(Directory=1,ConnectionSerial=2 if life["Assignment"]["Endpoint"]["ZoneId"]==142 else 1,Profile=5)
        p["absent_default_posture_lives"] = copy.deepcopy(p["extra_lives"][-2:])
        absent = [copy.deepcopy(row) for row in p["samples"] if row["TemplateId"]==3597]
        for row in p["samples"]:
            if row["phase"]=="four-original-idle":row["phase"]="five-original-idle"
        for row in absent:
            row.update(phase="five-original-idle",ObjId=extra["ObjId"],Life=extra,TemplateId=10584,Level=7)
            p["samples"].append(row)
        receipt=copy.deepcopy(p["extra_RETIRE_ACKs"][-1])
        receipt.update(owner_zone_id=142,actor_epoch=8)
        receipt["actor"]["Receipt"].update(ID=extra["ObjId"],Token=extra["Token"])
        p["extra_RETIRE_ACKs"].append(receipt)
        return p

    def test_five_original_lives_with_both_none_profiles_and_exact_owner_retirements(self):
        p=self.fixture()
        self.assertEqual(list(validate_hold_population(p).values()),[1,5,1])
        for row in p["samples"]:
            if row["TemplateId"] in (3597,10584):row["GameDefaultPostureActiveLab"]=False
        self.assertEqual(list(validate_hold_population(p).values()),[1,5,1])

    def test_wrong_owner_stale_binding_missing_none_or_fake_posture_rejected(self):
        for change in (
            lambda p:p["extra_RETIRE_ACKs"][-1].update(owner_zone_id=179),
            lambda p:p["extra_RETIRE_ACKs"][-1].update(actor_epoch=7),
            lambda p:p["samples"][-1]["Life"]["Assignment"].update(ConnectionSerial=99),
            lambda p:p["samples"][-1].update(Life=copy.deepcopy(p["extra_lives"][2])),
            lambda p:p["samples"][-1].update(ModelPostureType=4),
            lambda p:p["samples"][-1].update(posture_body_hex="00004b00000001"),
            lambda p:p["absent_default_posture_lives"].pop(),
            lambda p:p.update(owner_zone_ids=[179]),
            lambda p:p.update(samples=[r for r in p["samples"] if r["TemplateId"]!=10584]),
            lambda p:p.update(extra_posture_action_ACKs=[{"Status":2}]),
        ):
            p=self.fixture();change(p)
            with self.assertRaises((AssertionError,KeyError)):validate_hold_population(p)



class HoldPriestPopulationEvidenceTests(unittest.TestCase):
    def fixture(self):
        p=HoldMultiOwnerPopulationEvidenceTests().fixture()
        p.update(schema="original-hold-priest-population-v1",simultaneous_original_NPCs=6)
        life=copy.deepcopy(p["primary_life"]);life.update(ObjId=283,Token=10)
        p["extra_lives"].insert(3,life)
        samples=[]
        for row in p["samples"]:
            if row["phase"]=="five-original-idle":row["phase"]="six-original-idle"
            if row["TemplateId"]==3484 and row["phase"]=="six-original-idle":
                r=copy.deepcopy(row);r.update(ObjId=283,Life=life,TemplateId=502,Level=50,AnimActionId=213,ModelPostureType=4,posture_body_hex="0400d500000001");samples.append(r)
        p["samples"].extend(samples)
        r=copy.deepcopy(p["extra_RETIRE_ACKs"][0]);r["actor"]["Receipt"].update(ID=283,Token=10,SnapshotSHA256=list(struct.pack("<4Q",*(life["SnapshotSha256"][k] for k in "ABCD"))))
        p["extra_RETIRE_ACKs"].insert(3,r)
        return p

    def test_six_original_lives_preserve_priest213_and_both_none_profiles(self):
        self.assertEqual(list(validate_hold_population(self.fixture()).values()),[1,6,1])

    def test_priest_cannot_borrow_model_posture_owner_or_other_life(self):
        for change in (lambda p:p["samples"][-1].update(AnimActionId=75),
            lambda p:p["samples"][-1].update(ModelPostureType=0),lambda p:p["samples"][-1].update(posture_body_hex="0000"),
            lambda p:p["extra_RETIRE_ACKs"][3].update(owner_zone_id=142),lambda p:p["samples"][-1].update(Life=copy.deepcopy(p["primary_life"]))):
            p=self.fixture();change(p)
            with self.assertRaises((AssertionError,KeyError)):validate_hold_population(p)

class HoldPriestAdditionalPopulationEvidenceTests(unittest.TestCase):
    def fixture(self):
        p=HoldPriestPopulationEvidenceTests().fixture()
        p['simultaneous_original_NPCs']=9
        priest_rows=[r for r in p['samples'] if r['TemplateId']==502]
        for row in p['samples']:
            if row['phase']=='six-original-idle':row['phase']='nine-original-idle'
        for index in range(3):
            life=copy.deepcopy(p['extra_lives'][3]);life.update(ObjId=300+index,Token=30+index)
            p['extra_lives'].insert(4+index,life)
            for row in priest_rows:
                new=copy.deepcopy(row);new.update(Life=life,ObjId=life['ObjId'],position=[30+index,0,0]);p['samples'].append(new)
            receipt=copy.deepcopy(p['extra_RETIRE_ACKs'][3]);receipt['actor']['Receipt'].update(ID=life['ObjId'],Token=life['Token'])
            p['extra_RETIRE_ACKs'].insert(4+index,receipt)
        p['source_descriptors']=[
            dict(owner_zone_id=179,slot=3,spawner_id=15755,template_id=3529),
            dict(owner_zone_id=179,slot=4,spawner_id=15821,template_id=7651),
            dict(owner_zone_id=179,slot=5,spawner_id=4859,template_id=3597),
            *[dict(owner_zone_id=179,slot=6+i,spawner_id=spawner,template_id=502) for i,spawner in enumerate((4846,41199,41198,167879))],
            dict(owner_zone_id=142,slot=1,spawner_id=66016,template_id=10584)]
        return p

    def test_nine_distinct_lives_same_original_priest_source_and_exact_withdrawals(self):
        self.assertEqual(list(validate_hold_population(self.fixture()).values()),[1,9,1])

    def test_rejected_placement_missing_actor_stale_life_and_missing_retirement_rejected(self):
        for change in (
            lambda p:p['source_descriptors'][4].update(spawner_id=4797),
            lambda p:p['source_descriptors'][4].update(owner_zone_id=142),
            lambda p:p['samples'].pop(),
            lambda p:p['extra_lives'].__setitem__(5,p['extra_lives'][4]),
            lambda p:p['extra_RETIRE_ACKs'].pop(5),
            lambda p:p['extra_RETIRE_ACKs'][5]['actor']['Receipt'].update(Token=99),
        ):
            p=self.fixture();change(p)
            with self.assertRaises((AssertionError,KeyError)):validate_hold_population(p)


class HoldTenPopulationEvidenceTests(unittest.TestCase):
    def fixture(self):
        p=HoldPriestAdditionalPopulationEvidenceTests().fixture();p['simultaneous_original_NPCs']=10
        life=copy.deepcopy(p['extra_lives'][-1]);life.update(ObjId=310,Token=40)
        p['extra_lives'].append(life)
        template_rows=[r for r in p['samples'] if r['TemplateId']==10584]
        for row in p['samples']:
            if row['phase']=='nine-original-idle':row['phase']='ten-original-idle'
        for row in template_rows:
            new=copy.deepcopy(row);new.update(Life=life,ObjId=310,TemplateId=7669,Level=7,AnimActionId=50,ModelPostureType=4,GameDefaultPostureActiveLab=True,posture_body_hex='04003200000001',position=[40,0,0]);p['samples'].append(new)
        receipt=copy.deepcopy(p['extra_RETIRE_ACKs'][-1]);receipt['actor']['Receipt'].update(ID=310,Token=40);p['extra_RETIRE_ACKs'].append(receipt)
        p['source_descriptors'].append(dict(owner_zone_id=142,slot=3,spawner_id=32641,template_id=7669));return p

    def test_ten_exact_original_lives_with_distinct_crossarm_source_and_both_none(self):
        self.assertEqual(list(validate_hold_population(self.fixture()).values()),[1,10,1])

    def test_new_actor_cannot_borrow_legacy_posture_owner_identity_or_retirement(self):
        for change in (lambda p:p['samples'][-1].update(AnimActionId=75),lambda p:p['samples'][-1].update(posture_body_hex='0000'),
            lambda p:p['extra_lives'][-1]['Assignment']['Endpoint'].update(ZoneId=179),
            lambda p:p['source_descriptors'][-1].update(spawner_id=32640),lambda p:p['extra_RETIRE_ACKs'].pop(),
            lambda p:p['samples'][-1].update(Life=copy.deepcopy(p['primary_life'])),lambda p:p['absent_default_posture_lives'].append(p['extra_lives'][-1])):
            p=self.fixture();change(p)
            with self.assertRaises((AssertionError,KeyError)):validate_hold_population(p)


class HoldTwelvePopulationEvidenceTests(unittest.TestCase):
    def fixture(self):
        p=HoldTenPopulationEvidenceTests().fixture();p['simultaneous_original_NPCs']=12
        templates=[r for r in p['samples'] if r['TemplateId']==10584]
        for row in p['samples']:
            if row['phase']=='ten-original-idle':row['phase']='twelve-original-idle'
        for i,spawner in enumerate((66020,66018)):
            life=copy.deepcopy(p['extra_lives'][-2]);life.update(ObjId=311+i,Token=41+i)
            p['extra_lives'].append(life);p['absent_default_posture_lives'].append(life)
            for row in templates:
                new=copy.deepcopy(row);new.update(Life=life,ObjId=311+i,phase='twelve-original-idle',position=[50+i,0,0]);p['samples'].append(new)
            receipt=copy.deepcopy(p['extra_RETIRE_ACKs'][-2]);receipt['actor']['Receipt'].update(ID=311+i,Token=41+i);p['extra_RETIRE_ACKs'].append(receipt)
            p['source_descriptors'].append(dict(owner_zone_id=142,slot=4+i,spawner_id=spawner,template_id=10584))
        return p

    def test_twelve_exact_original_lives_preserve_four_absent_postures(self):
        self.assertEqual(list(validate_hold_population(self.fixture()).values()),[1,12,1])

    def test_new_absence_sources_cannot_borrow_posture_identity_or_retirement(self):
        for change in (lambda p:p['samples'][-1].update(posture_body_hex='04003200000001'),
            lambda p:p['samples'][-1].update(ModelPostureType=4),lambda p:p['absent_default_posture_lives'].pop(),
            lambda p:p['source_descriptors'][-1].update(spawner_id=66016),lambda p:p['extra_RETIRE_ACKs'].pop(),
            lambda p:p['samples'][-1].update(Life=copy.deepcopy(p['primary_life'])),
            lambda p:p['extra_lives'][-1]['Assignment']['Endpoint'].update(ZoneId=179)):
            p=self.fixture();change(p)
            with self.assertRaises((AssertionError,KeyError)):validate_hold_population(p)



class MultiAiPopulationEvidenceTests(unittest.TestCase):
    # Synthetic verifier boundaries only; acceptance comes from the actual World run.
    def fixture(self):
        p=HoldTwelvePopulationEvidenceTests().fixture()
        p.update(schema="original-multi-ai-population-v1",simultaneous_original_NPCs=14,owner_zone_ids=[179,142,149],
            hold_original_NPCs=12,roaming_original_NPCs=2,roaming_lives=[],roaming_posture_action_ACKs=[])
        for row in p['samples']:
            if row['phase']=='twelve-original-idle':row['phase']='fourteen-original-idle'
            row['ai_family']='hold_position'
        for index,(template,level,spawner) in enumerate(((1598,28,36554),(1599,29,36555))):
            life=copy.deepcopy(p['primary_life']);life.update(ObjId=320+index,Token=1+index)
            life['Assignment'].update(Epoch=9,ConnectionSerial=3)
            life['Assignment']['Endpoint']['ZoneId']=149
            p['extra_lives'].append(life);p['roaming_lives'].append(life)
            for tick in range(4):
                p['samples'].append(dict(phase='fourteen-original-idle',utc=(dt.datetime(2026,12,10,tzinfo=dt.timezone.utc)+dt.timedelta(seconds=tick+1)).isoformat(),
                    ObjId=life['ObjId'],Life=life,TemplateId=template,Level=level,Hp=100,AnimActionId=0,ModelPostureType=0,
                    GameDefaultPostureActiveLab=True,ai_family='roaming',position=[50+index+tick*.1,0,0],rotation=[0,0,tick*.01],posture_body_hex='0000',full_state_hex='0203'))
            receipt=copy.deepcopy(p['extra_RETIRE_ACKs'][0]);receipt.update(owner_zone_id=149,actor_epoch=9)
            receipt['actor']['Receipt'].update(ID=life['ObjId'],Token=life['Token'],SnapshotSHA256=list(struct.pack('<4Q',*(life['SnapshotSha256'][k] for k in 'ABCD'))))
            p['extra_RETIRE_ACKs'].append(receipt)
            p['source_descriptors'].append(dict(owner_zone_id=149,slot=index,spawner_id=spawner,template_id=template))
        return p

    def test_fourteen_lives_keep_hold_pose_and_allow_original_roaming_motion(self):
        self.assertEqual(list(validate_hold_population(self.fixture()).values()),[1,14,1])

    def test_roaming_cannot_lend_identity_role_posture_or_owner_to_hold(self):
        for mutate in (
            lambda p:p['samples'][-1].update(ai_family='hold_position'),
            lambda p:p['samples'][-1].update(posture_body_hex='04003200000001'),
            lambda p:p['samples'][-1].update(Life=copy.deepcopy(p['primary_life'])),
            lambda p:p['source_descriptors'][-1].update(spawner_id=36552),
            lambda p:p['extra_RETIRE_ACKs'][-1].update(owner_zone_id=142),
            lambda p:p['roaming_lives'].pop(),
            lambda p:p.update(roaming_posture_action_ACKs=[{'Status':2}]),
            lambda p:p.update(owner_zone_ids=[179,142]),
            lambda p:p['samples'][1].update(position=[999,0,0]),
            lambda p:p['samples'][-1].update(Hp=99),
        ):
            p=self.fixture();mutate(p)
            with self.assertRaises((AssertionError,KeyError)):validate_hold_population(p)


class DefinedFistPopulationEvidenceTests(unittest.TestCase):
    # Synthetic verifier cases only; actual acceptance requires the World runner.
    def fixture(self):
        import json
        repo=Path(__file__).resolve().parents[2]
        cert=json.loads((repo/"AAEmu.ZoneGo/internal/lab/testdata/hold-defined-fist3-qualification.v1.json").read_text(encoding="utf-8"))
        definitions={r["template_id"]:r for r in json.loads((repo/"AAEmu.ZoneGo/internal/entity/testdata/hold-position-defined-fist3-source.v1.json").read_text(encoding="utf-8"))["templates"]}
        p=MultiAiPopulationEvidenceTests().fixture()
        p.update(simultaneous_original_NPCs=17,hold_original_NPCs=15,defined_fist3_descriptors=[])
        for row in p["samples"]:
            if row["phase"]=="fourteen-original-idle":row["phase"]="17-original-idle"
        spawns=[s for group in cert["Groups"] for s in group["Spawns"]]
        for i,spawn in enumerate(spawns):
            row=definitions[spawn["template_id"]]
            life=copy.deepcopy(p["primary_life"]);life.update(ObjId=400+i,Token=30+i)
            p["extra_lives"].insert(11+i,life)
            descriptor=dict(owner_zone_id=179,slot=10+i,spawner_id=spawn["spawner_id"],template_id=spawn["template_id"])
            p["defined_fist3_descriptors"].append(descriptor);p["source_descriptors"].insert(11+i,descriptor)
            receipt=copy.deepcopy(p["extra_RETIRE_ACKs"][0]);receipt.update(owner_zone_id=179,actor_epoch=life["Assignment"]["Epoch"])
            receipt["actor"]["Receipt"].update(ID=life["ObjId"],Token=life["Token"],SnapshotSHA256=list(struct.pack("<4Q",*(life["SnapshotSha256"][k] for k in "ABCD"))))
            p["extra_RETIRE_ACKs"].insert(11+i,receipt)
            for tick in range(2):
                p["samples"].append(dict(phase="17-original-idle",utc=(dt.datetime(2026,12,10,tzinfo=dt.timezone.utc)+dt.timedelta(seconds=tick+1)).isoformat(),
                    ObjId=life["ObjId"],Life=life,TemplateId=spawn["template_id"],Level=row["level"],Hp=100,AnimActionId=row["default_anim_action_id"],ModelPostureType=4,
                    GameDefaultPostureActiveLab=True,ai_family="hold_position",position=[spawn["x"],spawn["y"],spawn["z"]],rotation=[0,0,spawn["heading"]],
                    posture_body_hex=(b"\x04\x00"+struct.pack("<I",row["default_anim_action_id"])+b"\x01").hex(),full_state_hex="0203"))
        return p

    def test_seventeen_observed_lives_preserve_original_defined_postures(self):
        self.assertEqual(list(validate_hold_population(self.fixture()).values()),[1,17,1])

    def test_new_actors_cannot_borrow_count_pose_role_or_retirement(self):
        for change in (
            lambda p:p.pop("defined_fist3_descriptors"),
            lambda p:p["defined_fist3_descriptors"][0].update(slot=3),
            lambda p:p["samples"][-1].update(posture_body_hex="0000"),
            lambda p:p["samples"][-1].update(AnimActionId=75),
            lambda p:p["samples"][-1].update(Level=50),
            lambda p:p["samples"][-1].update(GameDefaultPostureActiveLab=False),
            lambda p:p["extra_RETIRE_ACKs"][12]["actor"]["Receipt"].update(Token=1),
            lambda p:p["extra_lives"][12]["Assignment"]["Endpoint"].update(ZoneId=142),
        ):
            p=self.fixture();change(p)
            with self.assertRaises((AssertionError,KeyError)):validate_hold_population(p)


class MultiOwnerDefinedFistPopulationEvidenceTests(unittest.TestCase):
    def fixture(self):
        import json
        repo=Path(__file__).resolve().parents[2]
        p=DefinedFistPopulationEvidenceTests().fixture()
        p.update(simultaneous_original_NPCs=19,hold_original_NPCs=17,owner_zone_ids=[179,142,149,133],
            defined_fist3_qualification_SHA256="fe0105ddb0100b6b168cf44b399d0c7150557fb499e41b6397311829b8c6333b")
        for row in p["samples"]:
            if row["phase"]=="17-original-idle":row["phase"]="19-original-idle"
        cert=json.loads((repo/"AAEmu.ZoneGo/internal/lab/testdata/hold-defined-fist3-qualification.v2.json").read_text(encoding="utf-8"))
        source=json.loads((repo/"AAEmu.ZoneGo/internal/entity/testdata/hold-position-defined-fist3-source.v1.json").read_text(encoding="utf-8"))
        definitions={r["template_id"]:r for r in source["templates"]}
        spawns=next(g for g in cert["Groups"] if g["OwnerZoneID"]==133)["Spawns"]
        for i,spawn in enumerate(spawns):
            row=definitions[spawn["template_id"]]
            life=copy.deepcopy(p["primary_life"]);life.update(ObjId=430+i,Token=40+i)
            life["Assignment"].update(Epoch=10,ConnectionSerial=4);life["Assignment"]["Endpoint"]["ZoneId"]=133
            p["extra_lives"].insert(14+i,life)
            descriptor=dict(owner_zone_id=133,slot=i,spawner_id=spawn["spawner_id"],template_id=spawn["template_id"])
            p["defined_fist3_descriptors"].append(descriptor);p["source_descriptors"].insert(14+i,descriptor)
            receipt=copy.deepcopy(p["extra_RETIRE_ACKs"][0]);receipt.update(owner_zone_id=133,actor_epoch=10)
            receipt["actor"]["Receipt"].update(ID=life["ObjId"],Token=life["Token"],SnapshotSHA256=list(struct.pack("<4Q",*(life["SnapshotSha256"][k] for k in "ABCD"))))
            p["extra_RETIRE_ACKs"].insert(14+i,receipt)
            for tick in range(2):
                p["samples"].append(dict(phase="19-original-idle",utc=(dt.datetime(2026,12,10,tzinfo=dt.timezone.utc)+dt.timedelta(seconds=tick+1)).isoformat(),
                    ObjId=life["ObjId"],Life=life,TemplateId=spawn["template_id"],Level=row["level"],Hp=100,AnimActionId=row["default_anim_action_id"],ModelPostureType=4,
                    GameDefaultPostureActiveLab=True,ai_family="hold_position",position=[spawn["x"],spawn["y"],spawn["z"]],rotation=[0,0,spawn["heading"]],
                    posture_body_hex=(b"\x04\x00"+struct.pack("<I",row["default_anim_action_id"])+b"\x01").hex(),full_state_hex="0203"))
        return p

    def test_four_owners_keep_nineteen_exact_original_lives(self):
        self.assertEqual(list(validate_hold_population(self.fixture()).values()),[1,19,1])

    def test_new_owner_cannot_borrow_qualification_source_or_receipts(self):
        for change in (
            lambda p:p.pop("defined_fist3_qualification_SHA256"),
            lambda p:p.update(defined_fist3_qualification_SHA256="0"*64),
            lambda p:p["owner_zone_ids"].pop(),
            lambda p:p["defined_fist3_descriptors"][-1].update(owner_zone_id=179),
            lambda p:p["extra_RETIRE_ACKs"][15].update(owner_zone_id=179),
            lambda p:p["samples"][-1].update(posture_body_hex="04004b00000001"),
        ):
            p=self.fixture();change(p)
            with self.assertRaises((AssertionError,KeyError)):validate_hold_population(p)


class MultiAiPopulationLatencyTests(unittest.TestCase):
    def fixture(self):
        population=MultiAiPopulationEvidenceTests().fixture()
        helper=PopulationActionLatencyTests();helper.setUp()
        helper.lives=dict(zip(('primary','extra'),population['roaming_lives']))
        events=[helper.event(role,seconds,index+1) for index,(role,seconds) in enumerate(
            [('primary',2),('primary',3),('extra',2),('extra',3)])]
        for event in events:
            event['actor_epoch']=9;event['action_ack']['Ticket']['ActorEpoch']=9
        events=[dict(owner_zone_id=zone,actor_instance_id=0,actor_epoch=epoch,summary=dict(Actors=dict(Epoch=epoch,NPCs=count)))
            for zone,epoch,count in [(179,7,10),(142,8,5),(149,9,2)]]+events
        windows={'metrics-original-population-fourteen-idle':dict(UTC_begin=helper.utc(0),UTC_end=helper.utc(10))}
        return population,events,windows

    def test_only_roaming_moves_in_fourteen_population_are_timed(self):
        population,events,windows=self.fixture()
        result=population_action_latency(events,population,windows)
        self.assertEqual(set(result['windows']),{'metrics-original-population-fourteen-idle'})
        lives=result['windows']['metrics-original-population-fourteen-idle']['by_life']
        self.assertEqual(set(lives),{'roaming1598','roaming1599'})
        self.assertTrue(all(v['samples']==2 for v in lives.values()))
        counts=result['observed_worker_NPC_counts_by_window']['metrics-original-population-fourteen-idle']
        self.assertEqual(counts,[dict(owner_NPC_counts={179:10,142:5,149:2},total_NPCs=17,validated_ACK_clock_snapshots=4)])

    def test_wrong_roaming_life_or_missing_active_samples_rejected(self):
        population,events,windows=self.fixture();events[3]['action_ack']['Life']['Token']=999
        with self.assertRaises(AssertionError):population_action_latency(events,population,windows)
        population,events,windows=self.fixture();events.pop()
        with self.assertRaises(AssertionError):population_action_latency(events,population,windows)


class GroundPopulationTests(unittest.TestCase):
    def fixture(self):
        base=PopulationActionLatencyTests();base.setUp();p=base.population
        for l in base.lives.values():l['Assignment']['Endpoint']['ZoneId']=179;l['Assignment'].update(Directory=1,ConnectionSerial=1,Profile=5)
        for e in base.events:e['owner_zone_id']=179;e['action_ack']['Ticket']['ZoneID']=179
        retained=[]
        for i in (3,4):
            l=copy.deepcopy(base.lives['primary']);l.update(ObjId=270+i,Token=i,SnapshotSha256=dict.fromkeys('ABCD',i));retained.append(l)
        p.update(schema='original-ground-roaming-population-v1',passed=True,simultaneous_original_NPCs=2,extra_retirement_joined=True,
            manual_NPC_pose_HP_target_or_skill=False,extra_combat_or_return_claimed=False,
            source_definition_SHA256='eb1cb02b7365ca008536241e657a1e6bae42bb1dd67556bb1dae2bea34cd4904',
            source_descriptors=[dict(owner_zone_id=179,spawner_id=26613,template_id=7648,model_id=219,level=3,scale=.6),dict(owner_zone_id=179,spawner_id=134225,template_id=3475,model_id=312,level=2,scale=1)],
            retained_original_full_lives=retained,owner_tickets=[dict(ZoneID=179,ActorInstanceID=0,ActorEpoch=7),dict(ZoneID=142,ActorInstanceID=0,ActorEpoch=9)],
            distinct_World_positions={'271':6,'272':4})
        for row in list(p['samples']):
            if row['Life']['ObjId']==272 and row['phase']=='two-original-idle':
                extra=copy.deepcopy(row);extra['utc']=base.utc(16 if row['utc']==base.utc(10.2) else 17);p['samples'].append(extra)
        p['owner_tickets']=[]
        for zone,epoch,serial in [(179,7,1),(142,9,2)]:
            assignment=dict(Directory=1,ConnectionSerial=serial,Profile=5,Endpoint=dict(ZoneId=zone,InstanceId=0),Epoch=epoch)
            p['owner_tickets'].append(dict(Key=dict(OwnerZoneId=zone,JoinInstanceId=0),Generation=serial,ControlSerial=serial,NormalSessionId=serial,
                ActorAssignment=assignment,Mapping=dict(OwnerZoneId=zone,JoinInstanceId=0,RuntimeWorldId=0,TransformInstanceId=0,SpatialZoneId=zone,WorldSpawnRouteInstanceId=0),
                Activation=dict(owner_zone_id=zone,normal_instance_id=0,actor_instance_id=0,runtime_world_id=0,transform_instance_id=0,spatial_zone_id=zone,world_spawn_route_instance_id=0,normal_session_id=serial,generation=serial,control_serial=serial,actor_epoch=epoch,command='activate')))
        p['samples'].sort(key=lambda r:r['utc'])
        for i,row in enumerate(p['samples']):
            profile=p['source_descriptors'][0 if row['ObjId']==271 else 1]
            row.update(TemplateId=profile['template_id'],ModelId=profile['model_id'],Level=profile['level'],Scale=profile['scale'],Hp=100,position=[i,0,0])
        l=base.lives['extra'];p['extra_RETIRE_ACK']={'owner_zone_id':179,'actor_epoch':7,'actor':{'Receipt':dict(Operation=4,Status=1,ID=l['ObjId'],Token=l['Token'],SnapshotSHA256=list(struct.pack('<4Q',*(l['SnapshotSha256'][k] for k in 'ABCD'))))}}
        summaries=[dict(owner_zone_id=179,actor_instance_id=0,actor_epoch=7,summary={'Actors':dict(Epoch=7,NPCs=4)}),dict(owner_zone_id=142,actor_instance_id=0,actor_epoch=9,summary={'Actors':dict(Epoch=9,NPCs=1)})]
        return p,summaries+base.events,base.windows

    def test_exact_original_ground_models_and_retained_lives(self):
        p,events,windows=self.fixture();self.assertEqual(list(validate_ground_population(p).values()),[1,2,1])
        report=population_action_latency(events,p,windows)
        self.assertEqual(report['observed_worker_NPC_counts_by_window']['metrics-original-population-two-idle'][0]['total_NPCs'],5)
        self.assertEqual(set(report['windows']),set(windows))

    def test_changed_source_models_body_full_lives_or_receipts_are_rejected(self):
        for mutate in [lambda p:p.update(source_definition_SHA256='0'*64),lambda p:p['source_descriptors'][1].update(model_id=219),
            lambda p:p['samples'][-1].update(ModelId=10),lambda p:p['samples'][-1].update(Scale=1),
            lambda p:p['retained_original_full_lives'].pop(),lambda p:p['extra_RETIRE_ACK']['actor']['Receipt'].update(Token=3),
            lambda p:p['owner_tickets'][1]['ActorAssignment']['Endpoint'].update(ZoneId=149),lambda p:p['samples'][0].update(Hp=99)]:
            p,_,_=self.fixture();mutate(p)
            with self.assertRaises((AssertionError,KeyError)):validate_ground_population(p)

    def test_known_background_is_excluded_but_stale_selected_life_is_rejected(self):
        p,events,windows=self.fixture();e=copy.deepcopy(next(e for e in events if e.get('action_ack')));background=p['retained_original_full_lives'][0]
        e['action_ack']['Life'].update(ID=background['ObjId'],Token=background['Token'],SnapshotSHA256=list(struct.pack('<4Q',*(background['SnapshotSha256'][k] for k in 'ABCD'))))
        e['action_ack']['Sequence']=999
        report=population_action_latency(events+[e],p,windows);self.assertGreater(report['outside_selected_population_moves'],0)
        bad=copy.deepcopy(e);bad['action_ack']['Life']['ID']=p['primary_life']['ObjId']
        with self.assertRaises(AssertionError):population_action_latency(events+[bad],p,windows)



class SelfAreaPopulationTests(unittest.TestCase):
    def fixture(self):
        p,events,windows=GroundPopulationTests().fixture()
        p.update(original_self_area_cohort=True,source_placements_SHA256='e6e215a9347ecaa7aefc0e4ffe070d33f4bc21c99a08e12be4ebc1168364a9bf')
        profile=dict(owner_zone_id=179,spawner_id=4905,template_id=7648,model_id=219,level=3,scale=.6)
        p['source_descriptors']=[copy.deepcopy(profile),copy.deepcopy(profile)]
        p['source_cohort']=[dict(spawner_id=4905,spawner_type=3712,template_id=7648,member_index=0,part_index=0,table_index=i,
                                 group_type=0,group_id=0,group_member_index=0,x=float(i),y=1,z=2,heading=0,scale=.6) for i in [24,21]]
        p['self_area_events_by_life']=[]
        for life in [p['primary_life'],p['extra_life']]:
            ref=dict(ID=life['ObjId'],Epoch=life['Assignment']['Epoch'],WorldToken=life['Token'],ZoneID=179,InstanceID=0,Kind=1,Generation=life['Token'],LocalSession=1)
            p['self_area_events_by_life'].append(dict(Life=copy.deepcopy(life),events=[dict(NPC=ref,roaming=dict(self_area_name='4905',self_area_destination_decision=2))]))
        for row in p['samples']:row.update(TemplateId=7648,ModelId=219,Level=3,Scale=.6)
        return p,events,windows

    def test_two_full_lives_share_source_without_becoming_one_actor(self):
        p,events,windows=self.fixture()
        self.assertEqual(list(validate_ground_population(p).values()),[1,2,1])
        report=population_action_latency(events,p,windows)
        self.assertEqual(report['observed_worker_NPC_counts_by_window']['metrics-original-population-two-idle'][0]['total_NPCs'],5)

    def test_wrong_source_body_cohort_or_stale_area_life_is_rejected(self):
        for mutate in [lambda p:p.update(original_self_area_cohort=1),lambda p:p.update(source_placements_SHA256='0'*64),
                       lambda p:p['source_cohort'].reverse(),lambda p:p['source_cohort'][1].update(table_index=24),
                       lambda p:p['source_cohort'][1].update(spawner_id=4906),lambda p:p['samples'][-1].update(ModelId=312),
                       lambda p:p['self_area_events_by_life'][1]['events'][0]['NPC'].update(WorldToken=99),
                       lambda p:p['self_area_events_by_life'][1]['events'][0]['roaming'].update(self_area_name='4906'),
                       lambda p:p['self_area_events_by_life'][1]['events'][0]['roaming'].update(self_area_destination_decision=1),
                       lambda p:p['self_area_events_by_life'].pop()]:
            p,_,_=self.fixture();mutate(p)
            with self.assertRaises((AssertionError,KeyError)):validate_ground_population(p)


class FiveSelfAreaPopulationTests(unittest.TestCase):
    def fixture(self):
        p,events,windows=SelfAreaPopulationTests().fixture()
        p['simultaneous_original_NPCs']=5
        original_extra=p.pop('extra_life')
        p['extra_lives']=[original_extra]
        for i in range(3):
            life=copy.deepcopy(original_extra);life.update(ObjId=280+i,Token=10+i,SnapshotSha256=dict.fromkeys('ABCD',10+i))
            p['extra_lives'].append(life)
        lives=[p['primary_life'],*p['extra_lives']]
        p['source_descriptors']=[copy.deepcopy(p['source_descriptors'][0]) for _ in lives]
        proto=p['source_cohort'][0]
        p['source_cohort']=[dict(proto,table_index=i,x=float(i)) for i in [24,25,23,12,21]]
        middle='metrics-original-population-five-idle'
        windows[middle]=windows.pop('metrics-original-population-two-idle')
        for row in p['samples']:
            if row['phase']=='two-original-idle':row['phase']='five-original-idle'
        extra_rows=[r for r in p['samples'] if r['Life']==original_extra]
        for life in lives[2:]:
            for row in extra_rows:
                r=copy.deepcopy(row);r.update(ObjId=life['ObjId'],Life=copy.deepcopy(life));p['samples'].append(r)
        p['samples'].sort(key=lambda r:r['utc'])
        p['distinct_World_positions']={str(l['ObjId']):6 for l in lives}
        p['self_area_events_by_life']=[]
        for life in lives:
            ref=dict(ID=life['ObjId'],Epoch=7,WorldToken=life['Token'],ZoneID=179,InstanceID=0,Kind=1,Generation=life['Token'],LocalSession=1)
            p['self_area_events_by_life'].append(dict(Life=copy.deepcopy(life),events=[dict(NPC=ref,roaming=dict(self_area_name='4905',self_area_destination_decision=2))]))
        old=p.pop('extra_RETIRE_ACK');p['extra_RETIRE_ACKs']=[]
        for life in reversed(lives[1:]):
            receipt=copy.deepcopy(old)
            receipt['actor']['Receipt'].update(ID=life['ObjId'],Token=life['Token'],SnapshotSHA256=list(struct.pack('<4Q',*(life['SnapshotSha256'][k] for k in 'ABCD'))))
            p['extra_RETIRE_ACKs'].append(dict(Life=copy.deepcopy(life),Receipt=receipt))
        summaries=[e for e in events if e.get('summary')]
        summaries[0]['summary']['Actors']['NPCs']=7
        extra_events=[e for e in events if e.get('action_ack',{}).get('Life',{}).get('ID')==original_extra['ObjId']]
        for index,life in enumerate(lives[2:]):
            for j,event in enumerate(extra_events):
                e=copy.deepcopy(event);e['action_ack']['Life'].update(ID=life['ObjId'],Token=life['Token'],SnapshotSHA256=list(struct.pack('<4Q',*(life['SnapshotSha256'][k] for k in 'ABCD'))))
                sequence=100+index*10+j;e['action_ack'].update(Sequence=sequence,RequestSHA256=[sequence]*32);events.append(e)
        return p,events,windows

    def test_all_five_full_lives_share_data_with_individual_receipts_and_clocks(self):
        p,events,windows=self.fixture()
        self.assertEqual(list(validate_ground_population(p).values()),[1,5,1])
        result=population_action_latency(events,p,windows)
        middle='metrics-original-population-five-idle'
        self.assertEqual(set(result['windows'][middle]['by_life']),{'primary','extra1','extra2','extra3','extra4'})
        self.assertTrue(all(v['samples']==2 for v in result['windows'][middle]['by_life'].values()))
        self.assertEqual(result['observed_worker_NPC_counts_by_window'][middle][0]['total_NPCs'],8)

    def test_collapsed_missing_stale_or_forged_life_evidence_rejected(self):
        for mutate in [lambda p:p['extra_lives'].__setitem__(1,copy.deepcopy(p['extra_lives'][0])),
                       lambda p:p['extra_lives'].pop(),lambda p:p['source_cohort'][2].update(table_index=25),
                       lambda p:p['extra_RETIRE_ACKs'].pop(),lambda p:p['extra_RETIRE_ACKs'][0]['Receipt']['actor']['Receipt'].update(Token=999),
                       lambda p:p['extra_RETIRE_ACKs'][0].update(Life=copy.deepcopy(p['extra_lives'][0])),
                       lambda p:p['self_area_events_by_life'][3]['events'][0]['NPC'].update(WorldToken=999),
                       lambda p:p['self_area_events_by_life'].pop(),lambda p:p['samples'][-1].update(ModelId=312)]:
            p,_,_=self.fixture();mutate(p)
            with self.assertRaises((AssertionError,KeyError)):validate_ground_population(p)

    def test_missing_or_stale_fifth_actor_ack_cannot_be_hidden_by_shared_spawner(self):
        p,events,windows=self.fixture();last=p['extra_lives'][-1]['ObjId']
        events=[e for e in events if e.get('action_ack',{}).get('Life',{}).get('ID')!=last]
        with self.assertRaises(AssertionError):population_action_latency(events,p,windows)
        p,events,windows=self.fixture()
        next(e for e in events if e.get('action_ack',{}).get('Life',{}).get('ID')==last)['action_ack']['Life']['Token']=999
        with self.assertRaises(AssertionError):population_action_latency(events,p,windows)


class OriginalGroundPopulationPairTests(unittest.TestCase):
    def fixture(self):
        sha='eb1cb02b7365ca008536241e657a1e6bae42bb1dd67556bb1dae2bea34cd4904'
        primary=dict(schema='source-qualified-solo-roaming-scene-v1',owner_zone_id=179,zone_origin=[14336,13312],path_block=[59,58],terrain_cell=[14,14],spawn=dict(template_id=7648,spawner_id=26613,spawner_type=8503),files={'definition':dict(path='same',sha256=sha),'placements':dict(path='original',sha256='placement')})
        extra=copy.deepcopy(primary);extra.update(population_idle_only=True,path_block=[61,59],terrain_cell=[15,14],spawn=dict(template_id=3475,spawner_id=134225,spawner_type=3372));sha='e7b9583ae2bc384950eaf7c3c8e886bb4ec2b3bd49f7651b2b00ba26cb567435';extra['files']['static']=dict(path='same-archive',sha256=sha);extra['static_spec']=dict(SHA256=sha,Records=580,Parts=1024,WorldMin=dict(X=15360,Y=14336),WorldMax=dict(X=16384,Y=15360),QueryEntityMask=0)
        return primary,extra

    def test_two_original_models_keep_their_distinct_qualified_physics(self):
        from RunAa10ZoneGoWorldCaptureProof import validate_solo_population_pair
        self.assertTrue(validate_solo_population_pair(*self.fixture()))
        a,b=self.fixture();b['static_spec'].pop('QueryEntityMask');self.assertTrue(validate_solo_population_pair(a,b))

    def test_borrowed_source_geometry_or_another_descriptor_is_rejected(self):
        from RunAa10ZoneGoWorldCaptureProof import validate_solo_population_pair
        for mutate in [lambda b:b['spawn'].update(spawner_id=134224),lambda b:b.update(owner_zone_id=149),lambda b:b['static_spec'].update(QueryEntityMask=0x10107),lambda b:b['static_spec'].update(Parts=1023),lambda b:b['files']['definition'].update(sha256='wrong'),lambda b:b.update(path_block=[59,58])]:
            a,b=self.fixture();mutate(b)
            with self.assertRaises(AssertionError):validate_solo_population_pair(a,b)


if __name__ == "__main__":
    unittest.main()
