using AAEmu.Game.GameData;
using AAEmu.Game.Models.Game.Items.Templates;
using AAEmu.Game.Models.Game.NPChar;

namespace AAEmu.World.Core.Relay.GoActors;

// Source eligibility for the original nongroup representative only. This grants
// neither combat nor an actor life. Current ownership/baseline remain separate.
public static class GoSceneHoldPositionTemplateGuard
{
    // Canonical Damage may set IsInBattle before the remote AI processes H3.
    // Native idle destructor must finish before AI target/Basic admission; the
    // raw Game damage flag alone is not evidence that attack has been entered.
    public static bool AttackPostureReady(Npc npc) => npc.TemplateId != 3484 || !npc.GameDefaultPostureActiveLab;

    public static bool Matches(Npc? npc)
    {
        if (npc?.Template is not { } t || npc.TemplateId != 3484 || t.Id != 3484 || npc.ModelId != 10 || t.ModelId != 10 ||
            !t.NativeRoamingSourceFieldsKnown || t.AiFileId != 15 || t.AiFileName != "hold_position" ||
            t.NpcAiParamId != 0 || t.NpcAiClientParamId != 0 || t.BaseSkillId != 2 || t.Aggression ||
            !t.BaseSkillStrafe || BitConverter.SingleToUInt32Bits(t.BaseSkillDelay) != 0 || t.ActivateAiAlways ||
            t.Level != 5 || (uint)t.FactionId != 115 || t.EquipWeaponsId != 39 ||
            t.NativeRoamingSourceWeaponPackId != 39 || t.NativeRoamingSourceMainhandId != 1830 ||
            t.NpcPostureSetId != 49 || t.NpcPostureSets is not { Count: 1 } ||
            t.NpcPostureSets[0] is not { NpcPostureSetId: 49, AnimActionId: 75, StartTodTime: 0, TalkAnim: "fist_pos_sit_crouch_gang_talk" } ||
            npc.AnimActionId != 75 || !NpcGameData.Instance.TryGetNpcSkillCount(3484, out var count) || count != 0 || t.Skills == null)
            return false;
        foreach (var rows in t.Skills.Values)
            if (rows == null || rows.Count != 0) return false;
        return npc.Equipment.GetItemBySlot(15)?.Template is WeaponTemplate { Id: 1830, HoldableTemplate: { Id: 9, MinRange: 0, MaxRange: 4 } } &&
            GoSceneSoloRoamingTemplateGuard.HasExplicitBasic4Weapon(npc);
    }
}
