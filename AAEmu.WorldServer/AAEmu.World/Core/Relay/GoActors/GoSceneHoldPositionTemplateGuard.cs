using AAEmu.Game.GameData;
using AAEmu.Game.Models.Game.Items.Templates;
using AAEmu.Game.Models.Game.NPChar;

namespace AAEmu.World.Core.Relay.GoActors;

// Source eligibility for the three qualified original nongroup templates only. This grants
// neither combat nor an actor life. Current ownership/baseline remain separate.
public static class GoSceneHoldPositionTemplateGuard
{
    // Canonical Damage may set IsInBattle before the remote AI processes H3.
    // Native idle destructor must finish before AI target/Basic admission; the
    // raw Game damage flag alone is not evidence that attack has been entered.
    public static bool AttackPostureReady(Npc npc) => npc.TemplateId is not (3484 or 3529 or 7651) || !npc.GameDefaultPostureActiveLab;

    public static bool Matches(Npc? npc)
    {
        if (npc?.Template is not { } t) return false;
        var expected = npc.TemplateId switch
        {
            3484 => (Level: 5, Faction: 115u, Pack: 39u, Mainhand: 1830u, Holdable: 9u, PostureSet: 49u, Action: 75u, Talk: "fist_pos_sit_crouch_gang_talk"),
            3529 => (Level: 7, Faction: 101u, Pack: 19u, Mainhand: 2674u, Holdable: 2u, PostureSet: 63u, Action: 69u, Talk: "fist_pos_stn_soldier_archer_talk"),
            7651 => (Level: 1, Faction: 101u, Pack: 19u, Mainhand: 2674u, Holdable: 2u, PostureSet: 53u, Action: 70u, Talk: "fist_pos_sit_crouch_investigation_talk"),
            _ => default
        };
        if (expected.Action == 0 || t.Id != npc.TemplateId || npc.ModelId != 10 || t.ModelId != 10 ||
            !t.NativeRoamingSourceFieldsKnown || t.AiFileId != 15 || t.AiFileName != "hold_position" ||
            t.NpcAiParamId != 0 || t.NpcAiClientParamId != 0 || t.BaseSkillId != 2 || t.Aggression ||
            !t.BaseSkillStrafe || BitConverter.SingleToUInt32Bits(t.BaseSkillDelay) != 0 || t.ActivateAiAlways ||
            t.Level != expected.Level || (uint)t.FactionId != expected.Faction || t.EquipWeaponsId != expected.Pack ||
            t.NativeRoamingSourceWeaponPackId != expected.Pack || t.NativeRoamingSourceMainhandId != expected.Mainhand ||
            t.NpcPostureSetId != expected.PostureSet || t.NpcPostureSets is not { Count: 1 } ||
            t.NpcPostureSets[0] is not { } posture || posture.NpcPostureSetId != expected.PostureSet ||
            posture.AnimActionId != expected.Action || posture.StartTodTime != 0 || posture.TalkAnim != expected.Talk ||
            npc.AnimActionId != expected.Action || !NpcGameData.Instance.TryGetNpcSkillCount(t.Id, out var count) || count != 0 || t.Skills == null)
            return false;
        foreach (var rows in t.Skills.Values)
            if (rows == null || rows.Count != 0) return false;
        return npc.Equipment.GetItemBySlot(15)?.Template is WeaponTemplate { HoldableTemplate: { MinRange: 0, MaxRange: 4 } holdable } weapon &&
            weapon.Id == expected.Mainhand && holdable.Id == expected.Holdable &&
            GoSceneSoloRoamingTemplateGuard.HasExplicitBasic4Weapon(npc);
    }
}
