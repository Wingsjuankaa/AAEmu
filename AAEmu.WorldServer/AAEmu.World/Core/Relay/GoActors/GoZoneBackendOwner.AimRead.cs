#nullable enable
namespace AAEmu.World.Core.Relay.GoActors;

public sealed partial class GoZoneBackendOwner
{
    private IDisposable? _aimReadSubscription;
    internal void AttachAimReadHandler()
    {
        if (Ticket.ActorAssignment.Profile != GoActorProfile.SceneV6) return;
        var registration = _directory.RegisterAimReadHandler(Ticket.ActorAssignment, ReadActorAimPairAsync);
        lock (_gate)
        {
            if (!_revoking && !_closed) { _aimReadSubscription = registration; return; }
        }
        registration.Dispose(); throw new InvalidOperationException("Backend revoked during Aim read binding");
    }
    private void DisposeAimReadHandler()
    {
        IDisposable? registration; lock (_gate) { registration = _aimReadSubscription; _aimReadSubscription = null; }
        registration?.Dispose();
    }
    private async Task<GoActorAimPairResponseLab> ReadActorAimPairAsync(GoActorAimPairRequestLab request)
    {
        RequireCurrent(); GoActorAimProtocolWireLab.ValidateRequest(request);
        if (Ticket.ActorAssignment.Profile != GoActorProfile.SceneV6 || request.Ticket != GoZoneActionTicket.From(Ticket))
            throw new GoActorProtocolException("Aim read requires exact Scene backend ticket");
        var hash = GoActorDigest.Hash(GoActorAimProtocolWireLab.EncodeRequest(request));
        var assignment = Ticket.ActorAssignment;
        static GoWorldDirectLifeHandle Life(GoPrivateAssignment assignment, GoWorldThreatLife life) =>
            new(assignment, life.ObjId, life.Kind, life.Token, life.SnapshotSha256);
        var pair = await CaptureActorAimPairAsync(Ticket, Life(assignment, request.Caster), Life(assignment, request.Target)).ConfigureAwait(false);
        RequireCurrent();
        // A still-live pair may have advanced H4 before the dispatcher ran.
        // Never publish new shapes under the caller's old baseline or copy them
        // into the unavailable arm. Go also fences its local pair on receipt/use.
        if (!pair.Available || pair.Ticket != request.Ticket || pair.Caster != request.Caster || pair.Target != request.Target ||
            pair.CasterRevision != request.CasterRevision || pair.TargetRevision != request.TargetRevision || pair.PairBaselineDigest != request.PairBaselineDigest)
            return new(request, hash, false, default, default);
        return new(request, hash, true, pair.CasterSphere, pair.TargetSphere);
    }
}
