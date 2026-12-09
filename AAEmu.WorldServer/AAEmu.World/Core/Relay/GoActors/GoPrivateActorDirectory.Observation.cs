namespace AAEmu.World.Core.Relay.GoActors;

// Confirmation of one observed sample, never a lease-freshness or AI grant.
// It retains no pose, HP or Unit graph on the World side.
public readonly record struct GoActorObservationSync(GoWorldDirectLifeHandle Life, ulong WorldStateRevision,
    ulong Sequence, GoActorDigest ObservationSha256, GoWorldThreatSyncState State, ulong PreviousStateRevision = 0)
{
    // Metadata only: no retained pose/Unit. Reconstruct the exact acknowledged
    // H4 body, including a predecessor that need not be revision-1 after a
    // membership interruption. Confirmed does not make changed values current.
    public bool MatchesValue(GoActorObservationValue value)
    {
        if (State != GoWorldThreatSyncState.Confirmed || WorldStateRevision == 0 || Sequence == 0) return false;
        var body = GoActorObservationProtocolWire.EncodeObservation(new(Life.Assignment.Epoch, Sequence,
            Life.Assignment.Endpoint, WorldStateRevision, PreviousStateRevision,
            new(Life.Token, Life.ObjId, Life.Kind, Life.SnapshotSha256), value));
        return GoActorDigest.Hash(body) == ObservationSha256;
    }
}

internal interface IGoActorObservationOwner
{
    Task<GoActorObservationAck> ObservationQueued(GoWorldDirectLifeHandle life, ulong revision, GoActorObservationValue value);
    bool TryGetObservationSync(GoWorldDirectLifeHandle life, out GoActorObservationSync sync);
}

public sealed partial class GoPrivateActorDirectory
{
    private IGoActorObservationOwner ObservationOwner(GoPrivateAssignment assignment)
    {
        if (!GoActorProfiles.WorldState(assignment.Profile)) throw new GoActorProtocolException("actor observations require H4 assignment");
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
