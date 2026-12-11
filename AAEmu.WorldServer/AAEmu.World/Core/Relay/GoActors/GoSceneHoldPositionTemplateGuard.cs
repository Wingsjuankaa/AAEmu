using AAEmu.Game.GameData;
using AAEmu.Game.Models.Game.Items.Templates;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;

namespace AAEmu.World.Core.Relay.GoActors;

// Source eligibility for the qualified original nongroup templates only. This grants
// neither combat nor an actor life. Current ownership/baseline remain separate.
public static class GoSceneHoldPositionTemplateGuard
{
    // Canonical Damage may set IsInBattle before the remote AI processes H3.
    // Native idle destructor must finish before AI target/Basic admission; the
    // raw Game damage flag alone is not evidence that attack has been entered.
    public static bool AttackPostureReady(Npc npc) => npc.TemplateId is 3597 or 10584
        ? npc.Template is { NpcPostureSetId: 0, NpcPostureSets.Count: 0 } t && t.Id == npc.TemplateId &&
          npc.AnimActionId == 0 && npc.ModelPostureType == ModelPostureType.None
        : (npc.TemplateId is not (3484 or 3529 or 7651 or 502 or 7669) && !GoSceneHoldDefinedFistSource.Contains(npc.TemplateId)) || !npc.GameDefaultPostureActiveLab;

    // An absent source posture is not permission to send animation0, nor an
    // Applied/NoChange result. This gate precedes the Game mutation helper.
    public static bool DefaultPostureActionSource(Npc? npc) =>
        npc != null && (npc.TemplateId is 3484 or 3529 or 7651 or 502 or 7669 || GoSceneHoldDefinedFistSource.Contains(npc.TemplateId)) && Matches(npc);

    public static bool Matches(Npc? npc)
    {
        if (npc?.Template is not { } t) return false;
        if (GoSceneHoldDefinedFistSource.Contains(npc.TemplateId)) return GoSceneHoldDefinedFistSource.Matches(npc);
        var expected = npc.TemplateId switch
        {
            7669 => (Level: 7, Faction: 115u, Pack: 252u, Mainhand: 24176u, Holdable: 10u, PostureSet: 5u, Action: 50u, Talk: ""),
            502 => (Level: 50, Faction: 1u, Pack: 350u, Mainhand: 26033u, Holdable: 12u, PostureSet: 209u, Action: 213u, Talk: "fist_pos_priest_resurrection_talk"),
            3484 => (Level: 5, Faction: 115u, Pack: 39u, Mainhand: 1830u, Holdable: 9u, PostureSet: 49u, Action: 75u, Talk: "fist_pos_sit_crouch_gang_talk"),
            3529 => (Level: 7, Faction: 101u, Pack: 19u, Mainhand: 2674u, Holdable: 2u, PostureSet: 63u, Action: 69u, Talk: "fist_pos_stn_soldier_archer_talk"),
            7651 => (Level: 1, Faction: 101u, Pack: 19u, Mainhand: 2674u, Holdable: 2u, PostureSet: 53u, Action: 70u, Talk: "fist_pos_sit_crouch_investigation_talk"),
            3597 => (Level: 50, Faction: 101u, Pack: 130u, Mainhand: 0u, Holdable: 0u, PostureSet: 0u, Action: 0u, Talk: ""),
            10584 => (Level: 7, Faction: 115u, Pack: 38u, Mainhand: 1830u, Holdable: 9u, PostureSet: 0u, Action: 0u, Talk: ""),
            _ => default
        };
        var model = npc.TemplateId == 502 ? 11u : 10u;
        if (npc.TemplateId is not (3484 or 3529 or 7651 or 3597 or 10584 or 502 or 7669) || t.Id != npc.TemplateId || npc.ModelId != model || t.ModelId != model ||
            !t.NativeRoamingSourceFieldsKnown || t.AiFileId != 15 || t.AiFileName != "hold_position" ||
            t.NpcAiParamId != 0 || t.NpcAiClientParamId != 0 || t.BaseSkillId != 2 || t.Aggression ||
            !t.BaseSkillStrafe || BitConverter.SingleToUInt32Bits(t.BaseSkillDelay) != 0 || t.ActivateAiAlways ||
            t.Level != expected.Level || (uint)t.FactionId != expected.Faction || t.EquipWeaponsId != expected.Pack ||
            t.NativeRoamingSourceWeaponPackId != expected.Pack || t.NativeRoamingSourceMainhandId != expected.Mainhand ||
            t.NpcPostureSetId != expected.PostureSet || t.NpcPostureSets == null ||
            npc.AnimActionId != expected.Action || !NpcGameData.Instance.TryGetNpcSkillCount(t.Id, out var count) || count != 0 || t.Skills == null)
            return false;
        foreach (var rows in t.Skills.Values)
            if (rows == null || rows.Count != 0) return false;
        if (npc.TemplateId is 3597 or 10584)
        {
            // Original set0 has no rows. Keep the existing Game flag untouched:
            // it starts true for all Npcs but is not serialized for None.
            if (t.NpcPostureSets.Count != 0 || npc.ModelPostureType != ModelPostureType.None) return false;
            if (npc.TemplateId == 3597)
                return t.Items is { Mainhand: 0 } && GoSceneSoloRoamingTemplateGuard.HasQualifiedEmptyMainhandSource(npc) &&
                    GoSceneSoloRoamingTemplateGuard.TryGetQualifiedBasicRange(npc, out var band) && band.Min == 0 && band.Max == 3;
            // Original10584 has no authored posture, but does have its own
            // explicit mainhand1830/holdable9. Absence of posture never grants
            // a fist fallback or permission to remove that source weapon.
            if (t.Items is not { Mainhand: 1830 }) return false;
        }
        else if (t.NpcPostureSets is not { Count: 1 } || t.NpcPostureSets[0] is not { } posture ||
            posture.NpcPostureSetId != expected.PostureSet || posture.AnimActionId != expected.Action ||
            posture.StartTodTime != 0 || posture.TalkAnim != expected.Talk) return false;
        return npc.Equipment.GetItemBySlot(15)?.Template is WeaponTemplate { HoldableTemplate: { MinRange: 0, MaxRange: 4 } holdable } weapon &&
            weapon.Id == expected.Mainhand && holdable.Id == expected.Holdable &&
            GoSceneSoloRoamingTemplateGuard.HasExplicitBasic4Weapon(npc);
    }
}
