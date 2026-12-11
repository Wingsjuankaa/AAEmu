using AAEmu.Game.Models.Game.NPChar;

namespace AAEmu.World.Core.Relay.GoActors;

public sealed partial class GoZoneBackendOwner
{
    // Called only on the existing quiescent World dispatcher after exact birth,
    // ticket, sequence and full-life admission. No ID-only native write path.
    private GoZoneActionAck ExecuteScenePostureAction(Birth birth, Npc npc, GoZoneActionRequest request, GoActorDigest hash)
    {
        var rejected = ActionAck(request, hash, GoZoneActionStatus.RejectedBeforeCommit);
        if (!GoSceneHoldPositionTemplateGuard.DefaultPostureActionSource(npc) ||
            !TrySceneBaseline(npc, birth.Life, request.BaselineRevision, out var digest, out var value) ||
            digest != request.BaselineDigest || value.Hp <= 0 || npc.IsLooted ||
            (value.Flags & GoActorObservationFlags.Dead) != 0) return rejected;
        if (request.DefaultPostureEnabled && (npc.IsInBattle || npc.CurrentTarget != null || npc.CurrentAggroTarget != null ||
            npc.AggroTable.Count != 0 || (value.Flags & GoActorObservationFlags.Returning) != 0)) return rejected;
        void ValidateSourceAndLife()
        {
            ValidateActionUnit(birth, npc);
            if (!GoSceneHoldPositionTemplateGuard.DefaultPostureActionSource(npc))
                throw new InvalidOperationException("Original default posture source changed during action");
        }
        var emitted = GoSceneHoldDefinedFistSource.Contains(npc.TemplateId)
            ? GameNpcDefaultPostureLab.ApplyQualifiedDefaultPosture(npc, npc.AnimActionId, request.DefaultPostureEnabled, ValidateSourceAndLife)
            : GameNpcDefaultPostureLab.ApplyKnownHoldPosition(npc, request.DefaultPostureEnabled, () => ValidateActionUnit(birth, npc));
        return ActionAck(request, hash, emitted ? GoZoneActionStatus.Applied : GoZoneActionStatus.NoChange);
    }
}
