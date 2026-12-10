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
    {
        ArgumentNullException.ThrowIfNull(validateCurrentLife);
        validateCurrentLife();
        if (npc.TemplateId != 3484 || npc.ModelPostureType != ModelPostureType.ActorModelState || npc.AnimActionId != 75 ||
            npc.IsLooted || npc.GameActorLifeUnavailable)
            throw new InvalidOperationException("Unqualified or ending original3484 posture");
        if (enabled && npc.GameDefaultPostureActiveLab) return false;
        npc.GameDefaultPostureActiveLab = enabled;
        npc.BroadcastPacket(new SCUnitModelPostureChangedPacket(npc, npc.AnimActionId, enabled), true);
        validateCurrentLife(); // A post-commit failure is uncertain, never a pre-commit rejection.
        return true;
    }
}
