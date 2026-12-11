using AAEmu.Game.GameData;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Models.Game.Items.Templates;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.Skills;

namespace AAEmu.World.Core.Relay.GoActors;

// Source eligibility only. The current World/life/credit/visibility/faction,
// revision, skill-lease and original Skill.Use guards remain separate.
public static partial class GoSceneSoloRoamingTemplateGuard
{
    // ZSR1 remains compatibility for the already accepted original descriptor;
    // widening source membership does not widen that older unfenced request.
    public static bool CreditProtocolAllowed(uint templateId, bool certified) => certified || templateId == 3497;

    // The caller still proves the owned birth and exact Player life. Cleanup
    // must remain possible after a current template/skill mutation revokes
    // combat eligibility; this predicate therefore never calls Matches.
    public static bool HasAttachedRelationshipForCleanup(Npc npc, GameAggroFactsSource? source, Unit player) =>
        source != null && ReferenceEquals(npc.GameAggroFacts, source) && npc.HasExactGameAggroRelationship(player);

    // The shared reactive source covers explicit original mainhand0..4 only.
    // Recheck the CURRENT World weapon before target/turn/Basic admission and
    // delayed application. Idle eligibility and exact cleanup stay independent.
    public static bool HasExplicitBasic4Weapon(Npc? npc)
    {
        if (npc?.Equipment.GetItemBySlot(15)?.Template is not WeaponTemplate { HoldableTemplate: { } holdable }) return false;
        var skill = SkillManager.Instance.GetSkillTemplate(2);
        return skill is { Id: 2, WeaponSlotForRangeId: 15 } &&
            float.IsFinite(holdable.MinRange) && float.IsFinite(holdable.MaxRange) && holdable.MinRange == 0 && holdable.MaxRange == 4;
    }

    // Explicit original source zero is different from a missing pack/row and
    // from removing a weapon from an originally armed NPC.
    public static bool HasQualifiedEmptyMainhandSource(Npc? npc) =>
        npc?.Template is { NativeRoamingSourceWeaponPackId: > 0, NativeRoamingSourceMainhandId: 0 } t &&
        t.EquipWeaponsId == t.NativeRoamingSourceWeaponPackId && t.Items.Mainhand == 0 &&
        npc.Equipment.GetItemBySlot(15) == null;

    public static bool TryGetQualifiedBasicRange(Npc? npc, out SkillRangeRules.Band band)
    {
        band = default;
        if (HasExplicitBasic4Weapon(npc))
        {
            var weapon = (WeaponTemplate)npc!.Equipment.GetItemBySlot(15).Template;
            var original = SkillRangeRules.WeaponRange(weapon);
            band = SkillRangeRules.Band.Of(original.Min, original.Max);
            return true;
        }
        if (!HasQualifiedEmptyMainhandSource(npc) ||
            SkillManager.Instance.GetSkillTemplate(2) is not { Id: 2, WeaponSlotForRangeId: 15 } ||
            ItemManager.Instance.GetHoldable(0) is not { Id: 0, MinRange: 0, MaxRange: 3 }) return false;
        var fist = SkillRangeRules.WeaponRange(null);
        band = SkillRangeRules.Band.Of(fist.Min, fist.Max);
        return true;
    }

    public static bool Matches(Npc npc) => Matches(npc, NpcGameData.Instance);

    public static bool Matches(Npc? npc, NpcGameData? skills)
    {
        if (npc == null || skills == null) return false;
        var t = npc.Template;
        if (t == null || npc.TemplateId == 0 || npc.TemplateId != t.Id || !(npc.ModelId == 10 && t.ModelId == 10 || MatchesOriginalGroundDefinition(npc)) ||
            !t.NativeRoamingSourceFieldsKnown || t.AiFileId != 13 || t.AiFileName != "roaming" ||
            t.NpcAiParamId != 0 || t.NpcAiClientParamId != 0 || t.BaseSkillId != 2 || t.Aggression ||
            !t.BaseSkillStrafe || BitConverter.SingleToUInt32Bits(t.BaseSkillDelay) != 0 || t.ActivateAiAlways ||
            !skills.TryGetNpcSkillCount(t.Id, out var count) || count != 0 || t.Skills == null) return false;
        foreach (var row in t.Skills.Values)
            if (row == null || row.Count != 0) return false;
        return true;
    }
}
