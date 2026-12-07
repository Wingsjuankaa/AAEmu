namespace AAEmu.World.Core.Relay.GoActors;

// Confirmation of one observed sample, never a lease-freshness or AI grant.
// It retains no pose, HP or Unit graph on the World side.
public readonly record struct GoActorObservationSync(GoWorldDirectLifeHandle Life, ulong WorldStateRevision,
    ulong Sequence, GoActorDigest ObservationSha256, GoWorldThreatSyncState State);

internal interface IGoActorObservationOwner
{
    Task<GoActorObservationAck> ObservationQueued(GoWorldDirectLifeHandle life, ulong revision, GoActorObservationValue value);
    bool TryGetObservationSync(GoWorldDirectLifeHandle life, out GoActorObservationSync sync);
}

public sealed partial class GoPrivateActorDirectory
{
    private IGoActorObservationOwner ObservationOwner(GoPrivateAssignment assignment)
    {
        if (assignment.Profile != GoActorProfile.WorldStateV4) throw new GoActorProtocolException("actor observations require H4 assignment");
        return (IGoActorObservationOwner)Find(assignment, true);
    }
    public Task<GoActorObservationAck> ApplyActorObservationAsync(GoWorldDirectLifeHandle life, ulong worldStateRevision, GoActorObservationValue value)
        => ObservationOwner(life.Assignment).ObservationQueued(life, worldStateRevision, value);
    public bool TryGetActorObservationSync(GoWorldDirectLifeHandle life, out GoActorObservationSync sync)
    {
        try { return ObservationOwner(life.Assignment).TryGetObservationSync(life, out sync); }
        catch (GoPrivateActorClosedException) { sync = default; return false; }
    }
}
