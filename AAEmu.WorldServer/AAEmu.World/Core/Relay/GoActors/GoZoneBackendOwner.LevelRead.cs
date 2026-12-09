#nullable enable
namespace AAEmu.World.Core.Relay.GoActors;

public readonly record struct GoWorldActorLevelPairLab(bool Available, GoZoneActionTicket Ticket,
    GoWorldThreatLife Caster, GoWorldThreatLife Target, ulong CasterRevision, ulong TargetRevision,
    GoActorDigest PairBaselineDigest, GoActorLevelPairValueLab Value = default);

public sealed partial class GoZoneBackendOwner
{
    private IDisposable? _levelReadSubscription;
    internal void AttachLevelReadHandler()
    {
        if (Ticket.ActorAssignment.Profile != GoActorProfile.SceneV6) return;
        var registration = _directory.RegisterLevelReadHandler(Ticket.ActorAssignment, ReadActorLevelPairAsync);
        lock (_gate)
        {
            if (!_revoking && !_closed) { _levelReadSubscription = registration; return; }
        }
        registration.Dispose(); throw new InvalidOperationException("Backend revoked during level read binding");
    }
    private void DisposeLevelReadHandler()
    {
        IDisposable? registration; lock (_gate) { registration = _levelReadSubscription; _levelReadSubscription = null; }
        registration?.Dispose();
    }

    // UnitState primary level -> native live UnitData+0x40, not heir/+0x41
    // or override/+0x42. Current World serializer's checked sbyte domain is 0..127.
    // Zero is a value; absence is the separate Available arm.
    public async Task<GoWorldActorLevelPairLab> CaptureActorLevelPairAsync(GoZoneBackendTicket expectedTicket,
        GoWorldDirectLifeHandle casterLife, GoWorldDirectLifeHandle targetLife)
    {
        RequireScenePairLives(expectedTicket, casterLife, targetLife);
        GoWorldActorLevelPairLab result = default;
        await _reservation.DispatchWorld(() =>
        {
            if (!TryCaptureActorPairWorld(expectedTicket, casterLife, targetLife, out var npc, out var player,
                out _, out _, out var pair) || npc.Level > 127 || player.Level > 127) return;
            result = new(true, pair.Ticket, pair.Caster, pair.Target, pair.CasterRevision, pair.TargetRevision,
                pair.PairBaselineDigest, new(GoActorLevelProtocolWireLab.WorldUnitStateDomain, npc.Level, player.Level));
        }).ConfigureAwait(false);
        return result;
    }

    // This observation is not a lease: a later level-only change need not advance
    // H4. Any consuming World mutation must requalify the pair AND these bytes
    // inside that same serialized mutation, rather than trusting a prior Task.
    public async Task<bool> IsActorLevelPairCurrentAsync(GoZoneBackendTicket expectedTicket, GoWorldActorLevelPairLab expected)
    {
        if (!expected.Available || expected.Ticket != GoZoneActionTicket.From(expectedTicket)) return false;
        GoActorLevelProtocolWireLab.ValidateValue(expected.Value);
        var a = expectedTicket.ActorAssignment;
        var current = await CaptureActorLevelPairAsync(expectedTicket,
            new(a, expected.Caster.ObjId, expected.Caster.Kind, expected.Caster.Token, expected.Caster.SnapshotSha256),
            new(a, expected.Target.ObjId, expected.Target.Kind, expected.Target.Token, expected.Target.SnapshotSha256)).ConfigureAwait(false);
        return current.Available && current == expected;
    }

    private async Task<GoActorLevelPairResponseLab> ReadActorLevelPairAsync(GoActorLevelPairRequestLab request)
    {
        RequireCurrent(); GoActorLevelProtocolWireLab.ValidateRequest(request);
        var q = request.Pair;
        if (Ticket.ActorAssignment.Profile != GoActorProfile.SceneV6 || q.Ticket != GoZoneActionTicket.From(Ticket))
            throw new GoActorProtocolException("Level read requires exact Scene backend ticket");
        var hash = GoActorDigest.Hash(GoActorLevelProtocolWireLab.EncodeRequest(request));
        var assignment = Ticket.ActorAssignment;
        static GoWorldDirectLifeHandle Life(GoPrivateAssignment a, GoWorldThreatLife l) => new(a, l.ObjId, l.Kind, l.Token, l.SnapshotSha256);
        var pair = await CaptureActorLevelPairAsync(Ticket, Life(assignment, q.Caster), Life(assignment, q.Target)).ConfigureAwait(false);
        RequireCurrent();
        if (!pair.Available || pair.Ticket != q.Ticket || pair.Caster != q.Caster || pair.Target != q.Target ||
            pair.CasterRevision != q.CasterRevision || pair.TargetRevision != q.TargetRevision || pair.PairBaselineDigest != q.PairBaselineDigest)
            return new(request, hash, false, default);
        return new(request, hash, true, pair.Value);
    }
}
