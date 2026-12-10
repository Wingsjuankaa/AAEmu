import copy
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from RunAa10ZoneGoWorldCaptureProof import hold_lifecycle_defeats_accepted


class HoldLifecycleIdentityTests(unittest.TestCase):
    # Synthetic report schema controls; no World/combat acceptance is claimed.
    def setUp(self):
        assignment = dict(Directory=1, ConnectionSerial=1, Endpoint=dict(ZoneId=179, InstanceId=0), Epoch=7, Profile=5)

        def life(obj, token, kind):
            return dict(Assignment=copy.deepcopy(assignment), ObjId=obj, Kind=kind, Token=token,
                        SnapshotSha256=dict(A=token, B=2, C=3, D=4))

        birth = dict(ObjId=271, Life=life(271, 3, 1), ActorRef=dict(Epoch=7, WorldToken=3, Generation=3,
                     LocalSession=1, ZoneID=179, InstanceID=0, ID=271, Kind=1))
        loss = dict(passed=True, original_Character_Create_requested_level=5, entry_control=dict(
            passed=True, NPC_A=copy.deepcopy(birth), Player_life=life(272, 4, 0), Player_defeated=True,
            defeated_Player_HP=0, NPC_survived_Player=True, surviving_NPC_HP=56, Player_EOF_joined=True,
            GM_command_used=False, manual_NPC_pose_HP_target_or_DoDie=False))
        self.report = dict(entry_control=dict(NPC_A=birth, Player_life=life(273, 5, 0)),
                           preceding_defeated_Player_sessions=[loss], maximum_sequential_ordinary_Players=2)

    def test_zero_or_one_actual_defeat_is_bounded(self):
        self.assertTrue(hold_lifecycle_defeats_accepted(self.report))
        self.report['preceding_defeated_Player_sessions'] = []
        self.assertTrue(hold_lifecycle_defeats_accepted(self.report))

    def test_same_id_with_another_npc_snapshot_or_generation_is_rejected(self):
        for change in ('snapshot', 'generation'):
            with self.subTest(change=change):
                report = copy.deepcopy(self.report)
                npc = report['preceding_defeated_Player_sessions'][0]['entry_control']['NPC_A']
                if change == 'snapshot':
                    npc['Life']['SnapshotSha256']['D'] ^= 1
                else:
                    npc['ActorRef']['Generation'] += 1
                self.assertFalse(hold_lifecycle_defeats_accepted(report))

    def test_missing_full_identity_and_reused_player_are_rejected(self):
        for change in ('digest', 'assignment', 'ref', 'player'):
            with self.subTest(change=change):
                report = copy.deepcopy(self.report)
                control = report['entry_control']
                if change == 'digest':
                    del control['NPC_A']['Life']['SnapshotSha256']['D']
                elif change == 'assignment':
                    del control['Player_life']['Assignment']['ConnectionSerial']
                elif change == 'ref':
                    del control['NPC_A']['ActorRef']['Generation']
                else:
                    report['preceding_defeated_Player_sessions'][0]['entry_control']['Player_life'] = control['Player_life']
                self.assertFalse(hold_lifecycle_defeats_accepted(report))

    def test_live_player_manual_damage_missing_eof_or_third_cohort_reject(self):
        for field, value in [('defeated_Player_HP', 1), ('manual_NPC_pose_HP_target_or_DoDie', True),
                             ('GM_command_used', True), ('Player_EOF_joined', False)]:
            with self.subTest(field=field):
                report = copy.deepcopy(self.report)
                report['preceding_defeated_Player_sessions'][0]['entry_control'][field] = value
                self.assertFalse(hold_lifecycle_defeats_accepted(report))
        self.report['preceding_defeated_Player_sessions'] *= 2
        self.assertFalse(hold_lifecycle_defeats_accepted(self.report))


if __name__ == '__main__':
    unittest.main()
