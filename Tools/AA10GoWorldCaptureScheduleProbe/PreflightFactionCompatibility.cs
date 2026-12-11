#nullable enable
using AAEmu.Game.Models.Game.Faction;
using AAEmu.Game.Models.StaticValues;

// Read-only source rejection before World startup. Other diplomacy, zone
// protection, buffs and ownership still require the original live CanAttack.
internal static class PreflightFactionCompatibility
{
    internal static bool? OriginalRootMutualAttack(SystemFaction npc,SystemFaction character)
    {
        static FactionsEnum Root(SystemFaction faction)=>faction.MotherId!=FactionsEnum.Invalid?faction.MotherId:faction.Id;
        static bool IsRoot(FactionsEnum id)=>id is FactionsEnum.Friendly or FactionsEnum.Neutral or FactionsEnum.Hostile;
        var left=Root(npc);var right=Root(character);
        // These branches return before SystemFaction consults FactionManager.
        // Unknown diplomacy stays unknown; never invent a hostile default.
        if(!IsRoot(left)&&!IsRoot(right)&&left!=right)return null;
        return npc.GetRelationState(character)==RelationState.Hostile&&character.GetRelationState(npc)==RelationState.Hostile;
    }
}
