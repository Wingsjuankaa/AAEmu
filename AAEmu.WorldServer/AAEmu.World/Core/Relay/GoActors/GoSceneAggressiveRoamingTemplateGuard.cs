#nullable enable
using AAEmu.Game.Core.Managers;
using AAEmu.Game.GameData;
using AAEmu.Game.Models.Game.Items;
using AAEmu.Game.Models.Game.Items.Templates;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;

namespace AAEmu.World.Core.Relay.GoActors;

// First source-qualified proactive roaming representative. Other templates in
// the Go definition catalog do not acquire World permission by membership.
public static class GoSceneAggressiveRoamingTemplateGuard
{
    public static bool Matches(Npc? npc)
    {
        if (npc?.Template is not { } t || npc.TemplateId != 1598 || t.Id != 1598 || npc.ModelId != 10 || t.ModelId != 10 ||
            !t.NativeRoamingSourceFieldsKnown || t.AiFileId != 13 || t.AiFileName != "roaming" ||
            t.NpcAiParamId != 0 || t.NpcAiClientParamId != 0 || t.BaseSkillId != 2 || !t.Aggression ||
            !t.BaseSkillStrafe || BitConverter.SingleToUInt32Bits(t.BaseSkillDelay) != 0 || t.ActivateAiAlways ||
            t.Level != 28 || (uint)t.FactionId != 115 || !t.UseRangeMod ||
            BitConverter.SingleToUInt32Bits(t.AttackStartRangeScale) != 0x3f800000 ||
            t.EquipWeaponsId != 136 || t.NativeRoamingSourceWeaponPackId != 136 || t.NativeRoamingSourceMainhandId != 8143 ||
            t.Items is not { Mainhand: 8143 } || t.NpcPostureSetId != 0 || t.NpcPostureSets is not { Count: 0 } ||
            !NpcGameData.Instance.TryGetNpcSkillCount(t.Id, out var count) || count != 0 || t.Skills == null ||
            ModelManager.Instance.GetActorModel(10) is not { Id: 1 }) return false;
        foreach (var rows in t.Skills.Values)
            if (rows == null || rows.Count != 0) return false;
        return npc.Equipment.GetItemBySlot(15) is Weapon { TemplateId: 8143, Template: WeaponTemplate { Id: 8143, HoldableTemplate: { Id: 5, MinRange: 0, MaxRange: 4 } } } &&
            GoSceneSoloRoamingTemplateGuard.HasExplicitBasic4Weapon(npc);
    }

    // Original actor_models1 attack_start_range10 and NPC1598 scale1; native
    // server getter61 is signed32, formula5 uses current primary level bytes.
    // As in the existing guard scene, the AI adapted range is an explicit
    // World61 proxy, not a claim about the retail external perception cache.
    // This is numeric qualification only, never hostility/life/World authority.
    public static bool NearRangeAllowed(GoActorObservationVector npc, GoActorObservationVector target,
        int getter61, byte npcLevel, byte targetLevel)
    {
        if (npcLevel > 127 || targetLevel > 127 ||
            !float.IsFinite(npc.X) || !float.IsFinite(npc.Y) || !float.IsFinite(npc.Z) ||
            !float.IsFinite(target.X) || !float.IsFinite(target.Y) || !float.IsFinite(target.Z)) return false;
        var getter = (float)getter61;
        var added = (float)(getter + 100f);
        var factor = (float)(added / 100f);
        var range = (float)(10f * factor);
        var difference = (float)((float)npcLevel - (float)targetLevel);
        var scaled = (float)(difference * BitConverter.UInt32BitsToSingle(0x3cf5c28f));
        var modifier = (float)(scaled + 1f);
        modifier = modifier < .5f ? .5f : modifier >= 1f ? 1f : modifier;
        var effective = (float)(modifier * range);
        var x = (float)(target.X - npc.X);
        var y = (float)(target.Y - npc.Y);
        var z = (float)(target.Z - npc.Z);
        var xx = (float)(x * x); var yy = (float)(y * y); var zz = (float)(z * z);
        var yx = (float)(yy + xx);
        var distance = (float)(yx + zz);
        var limit = (float)(effective * effective);
        // Inclusive base/AI limits, strict server limit. No cone/ray here.
        return float.IsFinite(range) && range > 0 && float.IsFinite(effective) && effective > 0 &&
            float.IsFinite(distance) && float.IsFinite(limit) && distance <= 100f && distance <= limit && distance < limit;
    }

    public static bool HasDirectRelationship(Npc npc, Unit target) => Matches(npc) &&
        npc.AggroTable.TryGetValue(target.ObjId, out var row) && ReferenceEquals(row.Owner, target) && row.GetComponents().Direct > 0 &&
        npc.HasExactGameAggroRelationship(target);
}
