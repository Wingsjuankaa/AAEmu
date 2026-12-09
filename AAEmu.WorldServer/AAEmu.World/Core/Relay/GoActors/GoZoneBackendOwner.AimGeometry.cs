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
    // In-process read capability, not an AI/Use grant or a Scene wire extension.
    // This World host owns no native skeleton instances. Its explicit pose
    // projection follows the original no-character branch; unsupported models,
    // parents, non-actor postures or non-yaw rotations produce an unavailable value.
    public async Task<GoWorldActorAimPairLab> CaptureActorAimPairAsync(GoZoneBackendTicket expectedTicket,
        GoWorldDirectLifeHandle casterLife, GoWorldDirectLifeHandle targetLife)
    {
        RequirePlayerTicket(expectedTicket);
        if (Ticket.ActorAssignment.Profile != GoActorProfile.SceneV6 ||
            casterLife.Assignment != Ticket.ActorAssignment || casterLife.Kind != GoActorKind.Npc ||
            targetLife.Assignment != Ticket.ActorAssignment || targetLife.Kind != GoActorKind.Player)
            throw new GoActorProtocolException("Aim capture requires the exact Scene NPC and Player lives");
        GoWorldActorAimPairLab result = default;
        await _reservation.DispatchWorld(() =>
        {
            RequirePlayerTicket(expectedTicket);
            Birth birth;
            lock (_gate)
                if (!_births.TryGetValue(casterLife.ObjId, out birth!) || birth.Life != casterLife ||
                    !birth.Live || birth.RetireRequested || birth.Retiring || birth.Npc == null) return;
            var npc = birth.Npc!;
            if (npc.GameActorLifeUnavailable || !ReferenceEquals(npc.ParentWorld, _reservation.World) ||
                !ReferenceEquals(_reservation.World.GetBaseUnit(npc.ObjId), npc) ||
                !_directory.TryGetLive(Ticket.ActorAssignment.Endpoint, npc.ObjId, out var liveNpc) || GoWorldDirectLifeHandle.From(liveNpc) != casterLife ||
                !_bridge.TryGetSceneActorReference(targetLife.Token, targetLife.ObjId, targetLife.Kind, out var target, out var actualTargetLife) ||
                actualTargetLife != targetLife || target is not Character player || player.GameActorLifeUnavailable ||
                !ReferenceEquals(player.ParentWorld, _reservation.World) || !ReferenceEquals(_reservation.World.GetBaseUnit(player.ObjId), player) ||
                !_directory.TryGetLive(Ticket.ActorAssignment.Endpoint, player.ObjId, out var livePlayer) || GoWorldDirectLifeHandle.From(livePlayer) != targetLife ||
                !_directory.TryGetActorObservationSync(casterLife, out var casterSync) ||
                !_directory.TryGetActorObservationSync(targetLife, out var targetSync)) return;
            var source = birth.Source?.Summary;
            if (source == null || !ReferenceEquals(npc.GameAggroFacts, birth.Source) || !source.Value.Capturing ||
                source.Value.Unsynced || !source.Value.AuthorityAttached || source.Value.StreamId != birth.Stream) return;
            var scope = new GameActorObservationScopeLab(Ticket.Mapping.RuntimeWorldId, Ticket.Mapping.TransformInstanceId, Ticket.Mapping.SpatialZoneId);
            var n = GameActorObservationLab.Capture(npc, scope);
            var p = GameActorObservationLab.Capture(player, scope);
            var nv = SceneObservation(n); var pv = SceneObservation(p);
            if (!casterSync.MatchesValue(nv) || !targetSync.MatchesValue(pv) ||
                !GameActorAimSphereLab.TryCapture(npc, n, GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw, out var ns) ||
                !GameActorAimSphereLab.TryCapture(player, p, GameActorAimPoseDomainLab.WorldNoCharacterInstanceYaw, out var ps)) return;
            lock (_gate)
                if (!_births.TryGetValue(birth.Id, out var current) || !ReferenceEquals(current, birth) || !birth.Live ||
                    birth.RetireRequested || birth.Retiring || !ReferenceEquals(birth.Npc, npc)) return;
            RequirePlayerTicket(expectedTicket);
            if (!_directory.TryGetActorObservationSync(casterLife, out var currentCasterSync) || currentCasterSync != casterSync ||
                !_directory.TryGetActorObservationSync(targetLife, out var currentTargetSync) || currentTargetSync != targetSync) return;
            var nd = GoSceneActionProtocolWire.ActorBaselineDigest(Ticket.ActorAssignment.Epoch, Ticket.ActorAssignment.Endpoint,
                SceneLife(casterLife), casterSync.WorldStateRevision, nv);
            var pd = GoSceneActionProtocolWire.ActorBaselineDigest(Ticket.ActorAssignment.Epoch, Ticket.ActorAssignment.Endpoint,
                SceneLife(targetLife), targetSync.WorldStateRevision, pv);
            result = new(true, GoZoneActionTicket.From(Ticket), SceneLife(casterLife), SceneLife(targetLife),
                casterSync.WorldStateRevision, targetSync.WorldStateRevision, GoSceneActionProtocolWire.PairBaselineDigest(nd, pd), Shape(ns), Shape(ps));
        }).ConfigureAwait(false);
        return result;
    }

    private static GoWorldActorAimSphereLab Shape(GameActorAimSphereLabValue s) =>
        new(s.ModelId, s.ActorModelId, s.DefinitionHeightWord, s.DefinitionRadiusWord,
            BitConverter.SingleToUInt32Bits(s.Center.X), BitConverter.SingleToUInt32Bits(s.Center.Y),
            BitConverter.SingleToUInt32Bits(s.Center.Z), BitConverter.SingleToUInt32Bits(s.Radius), s.PoseDomain, s.ModelPosture, s.AnimActionId);
}
