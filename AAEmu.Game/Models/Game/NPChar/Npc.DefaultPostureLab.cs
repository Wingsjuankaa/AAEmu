using AAEmu.Game.Core.Packets.G2C;
using AAEmu.Game.Models.Game.Units;

namespace AAEmu.Game.Models.Game.NPChar;

public partial class Npc
{
    // Per object/life, never a cache keyed only by ObjId. Existing Units retain
    // their initial full-state behavior until an owned Scene intent changes it.
    public bool GameDefaultPostureActiveLab { get; internal set; } = true;
}

public static class GameNpcDefaultPostureLab
{
    // Native390b34d0: enabling the already-current default is a no-op;
    // disabling still emits type4 + the same animation ID + activate=false.
    // The current full-life authority is supplied and checked by World.
    public static bool ApplyOriginal3484(Npc npc, bool enabled, Action validateCurrentLife)
        => Apply(npc, enabled, validateCurrentLife, original3484Only: true);

    public static bool ApplyKnownHoldPosition(Npc npc, bool enabled, Action validateCurrentLife)
        => Apply(npc, enabled, validateCurrentLife, original3484Only: false);

    // The caller owns source membership and life authority. The Game helper
    // consumes the already-qualified positive original action, never a None
    // fallback or a new template switch. Recheck source/life at both boundaries.
    public static bool ApplyQualifiedDefaultPosture(Npc npc, uint action, bool enabled, Action validateSourceAndLife)
    {
        ArgumentNullException.ThrowIfNull(validateSourceAndLife);
        validateSourceAndLife();
        if (action == 0 || npc.Template?.Id != npc.TemplateId || npc.Template.NpcPostureSets is not { Count: 1 } ||
            npc.Template.NpcPostureSets[0].AnimActionId != action || npc.Template.NpcPostureSets[0].StartTodTime != 0 ||
            npc.ModelPostureType != ModelPostureType.ActorModelState || npc.AnimActionId != action ||
            npc.IsLooted || npc.GameActorLifeUnavailable)
            throw new InvalidOperationException("Unqualified or ending original default posture");
        if (enabled && npc.GameDefaultPostureActiveLab) return false;
        npc.GameDefaultPostureActiveLab = enabled;
        npc.BroadcastPacket(new SCUnitModelPostureChangedPacket(npc, action, enabled), true);
        validateSourceAndLife();
        return true;
    }

    private static bool Apply(Npc npc, bool enabled, Action validateCurrentLife, bool original3484Only)
    {
        ArgumentNullException.ThrowIfNull(validateCurrentLife);
        validateCurrentLife();
        var action = npc.TemplateId switch { 3484 => 75u, 3529 => 69u, 7651 => 70u, 502 => 213u, 7669 => 50u, _ => 0u };
        if ((original3484Only && npc.TemplateId != 3484) || action == 0 || npc.Template?.Id != npc.TemplateId ||
            npc.ModelPostureType != ModelPostureType.ActorModelState || npc.AnimActionId != action ||
            npc.IsLooted || npc.GameActorLifeUnavailable)
            throw new InvalidOperationException("Unqualified or ending original hold_position posture");
        if (enabled && npc.GameDefaultPostureActiveLab) return false;
        npc.GameDefaultPostureActiveLab = enabled;
        npc.BroadcastPacket(new SCUnitModelPostureChangedPacket(npc, action, enabled), true);
        validateCurrentLife(); // A post-commit failure is uncertain, never a pre-commit rejection.
        return true;
    }
}
