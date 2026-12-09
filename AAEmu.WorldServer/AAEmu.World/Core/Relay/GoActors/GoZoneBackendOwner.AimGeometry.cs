#nullable enable
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.Units;

namespace AAEmu.World.Core.Relay.GoActors;

public readonly record struct GoWorldActorAimSphereLab(uint ModelId, uint ActorModelId,
    uint DefinitionHeightWord, uint DefinitionRadiusWord, uint XWord, uint YWord, uint ZWord, uint RadiusWord,
    GameActorAimPoseDomainLab PoseDomain, ModelPostureType ModelPosture, uint AnimActionId);

public readonly record struct GoWorldActorAimPairLab(bool Available, GoZoneActionTicket Ticket,
    GoWorldThreatLife Caster, GoWorldThreatLife Target, ulong CasterRevision, ulong TargetRevision,
    GoActorDigest PairBaselineDigest, GoWorldActorAimSphereLab CasterSphere, GoWorldActorAimSphereLab TargetSphere);

public sealed partial class GoZoneBackendOwner
{
    private readonly record struct ActorPairSnapshotLab(GoZoneActionTicket Ticket,
        GoWorldThreatLife Caster, GoWorldThreatLife Target, ulong CasterRevision, ulong TargetRevision,
        GoActorDigest PairBaselineDigest);

    // In-process read capability, not an AI/Use grant or a Scene wire extension.
    // This World host owns no native skeleton instances. Its explicit pose
    // projection follows the original no-character branch; unsupported models,
    // parents, non-actor postures or non-yaw rotations produce an unavailable value.
    public async Task<GoWorldActorAimPairLab> CaptureActorAimPairAsync(GoZoneBackendTicket expectedTicket,
        GoWorldDirectLifeHandle casterLife, GoWorldDirectLifeHandle targetLife)
    {
        RequireScenePairLives(expectedTicket, casterLife, targetLife);
        GoWorldActorAimPairLab result = default;
        await _reservation.DispatchWorld(() =>
        {
            if (!TryCaptureActorPairWorld(expectedTicket, casterLife, targetLife, out var npc, out var player,
                out var n, out var p, out var pair) ||
                !GameActorAimSphereLab.TryCapture(npc, n, GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw, out var ns) ||
                !GameActorAimSphereLab.TryCapture(player, p, GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw, out var ps)) return;
            result = new(true, pair.Ticket, pair.Caster, pair.Target, pair.CasterRevision, pair.TargetRevision,
                pair.PairBaselineDigest, Shape(ns), Shape(ps));
        }).ConfigureAwait(false);
        return result;
    }

    private void RequireScenePairLives(GoZoneBackendTicket expectedTicket, GoWorldDirectLifeHandle casterLife, GoWorldDirectLifeHandle targetLife)
    {
        RequirePlayerTicket(expectedTicket);
        if (Ticket.ActorAssignment.Profile != GoActorProfile.SceneV6 ||
            casterLife.Assignment != Ticket.ActorAssignment || casterLife.Kind != GoActorKind.Npc ||
            targetLife.Assignment != Ticket.ActorAssignment || targetLife.Kind != GoActorKind.Player)
            throw new GoActorProtocolException("Read requires the exact Scene NPC and Player lives");
    }

    // World-dispatcher only. Shared qualification for value-only optional reads;
    // no Unit reference escapes the dispatcher or grants a subsequent mutation.
    private bool TryCaptureActorPairWorld(GoZoneBackendTicket expectedTicket,
        GoWorldDirectLifeHandle casterLife, GoWorldDirectLifeHandle targetLife,
        out AAEmu.Game.Models.Game.NPChar.Npc npc, out Character player,
        out GameActorObservationLabValue npcObservation, out GameActorObservationLabValue playerObservation,
        out ActorPairSnapshotLab pair)
    {
        npc = null!; player = null!; npcObservation = default; playerObservation = default; pair = default;
        RequirePlayerTicket(expectedTicket);
        Birth birth;
        lock (_gate)
            if (!_births.TryGetValue(casterLife.ObjId, out birth!) || birth.Life != casterLife ||
                !birth.Live || birth.RetireRequested || birth.Retiring || birth.Npc == null) return false;
        var currentNpc = birth.Npc!;
        if (currentNpc.GameActorLifeUnavailable || !ReferenceEquals(currentNpc.ParentWorld, _reservation.World) ||
            !ReferenceEquals(_reservation.World.GetBaseUnit(currentNpc.ObjId), currentNpc) ||
            !_directory.TryGetLive(Ticket.ActorAssignment.Endpoint, currentNpc.ObjId, out var liveNpc) || GoWorldDirectLifeHandle.From(liveNpc) != casterLife ||
            !_bridge.TryGetSceneActorReference(targetLife.Token, targetLife.ObjId, targetLife.Kind, out var target, out var actualTargetLife) ||
            actualTargetLife != targetLife || target is not Character currentPlayer || currentPlayer.GameActorLifeUnavailable ||
            !ReferenceEquals(currentPlayer.ParentWorld, _reservation.World) || !ReferenceEquals(_reservation.World.GetBaseUnit(currentPlayer.ObjId), currentPlayer) ||
            !_directory.TryGetLive(Ticket.ActorAssignment.Endpoint, currentPlayer.ObjId, out var livePlayer) || GoWorldDirectLifeHandle.From(livePlayer) != targetLife ||
            !_directory.TryGetActorObservationSync(casterLife, out var casterSync) ||
            !_directory.TryGetActorObservationSync(targetLife, out var targetSync)) return false;
        var source = birth.Source?.Summary;
        if (source == null || !ReferenceEquals(currentNpc.GameAggroFacts, birth.Source) || !source.Value.Capturing ||
            source.Value.Unsynced || !source.Value.AuthorityAttached || source.Value.StreamId != birth.Stream) return false;
        var scope = new GameActorObservationScopeLab(Ticket.Mapping.RuntimeWorldId, Ticket.Mapping.TransformInstanceId, Ticket.Mapping.SpatialZoneId);
        var n = GameActorObservationLab.Capture(currentNpc, scope);
        var p = GameActorObservationLab.Capture(currentPlayer, scope);
        var nv = SceneObservation(n); var pv = SceneObservation(p);
        if (!casterSync.MatchesValue(nv) || !targetSync.MatchesValue(pv)) return false;
        lock (_gate)
            if (!_births.TryGetValue(birth.Id, out var current) || !ReferenceEquals(current, birth) || !birth.Live ||
                birth.RetireRequested || birth.Retiring || !ReferenceEquals(birth.Npc, currentNpc)) return false;
        RequirePlayerTicket(expectedTicket);
        if (!_directory.TryGetActorObservationSync(casterLife, out var currentCasterSync) || currentCasterSync != casterSync ||
            !_directory.TryGetActorObservationSync(targetLife, out var currentTargetSync) || currentTargetSync != targetSync) return false;
        var nd = GoSceneActionProtocolWire.ActorBaselineDigest(Ticket.ActorAssignment.Epoch, Ticket.ActorAssignment.Endpoint,
            SceneLife(casterLife), casterSync.WorldStateRevision, nv);
        var pd = GoSceneActionProtocolWire.ActorBaselineDigest(Ticket.ActorAssignment.Epoch, Ticket.ActorAssignment.Endpoint,
            SceneLife(targetLife), targetSync.WorldStateRevision, pv);
        pair = new(GoZoneActionTicket.From(Ticket), SceneLife(casterLife), SceneLife(targetLife),
            casterSync.WorldStateRevision, targetSync.WorldStateRevision, GoSceneActionProtocolWire.PairBaselineDigest(nd, pd));
        npc = currentNpc; player = currentPlayer; npcObservation = n; playerObservation = p;
        return true;
    }

    private static GoWorldActorAimSphereLab Shape(GameActorAimSphereLabValue s) =>
        new(s.ModelId, s.ActorModelId, s.DefinitionHeightWord, s.DefinitionRadiusWord,
            BitConverter.SingleToUInt32Bits(s.Center.X), BitConverter.SingleToUInt32Bits(s.Center.Y),
            BitConverter.SingleToUInt32Bits(s.Center.Z), BitConverter.SingleToUInt32Bits(s.Radius), s.PoseDomain, s.ModelPosture, s.AnimActionId);
}
