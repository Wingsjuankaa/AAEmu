using AAEmu.Game.Models.Game.Units;

namespace AAEmu.World.Core.Relay.GoActors;

[Flags]
public enum GoWorldThreatFactsFlags : uint { None = 0, Baseline = 1, OwnerDead = 2 }
public readonly record struct GoWorldThreatFactsRow(GoWorldDirectLifeHandle Source, int Damage, int Heal, int Direct, GameAggroRowEvidenceLab? AdditionEvidence = null)
{
    public int Total => unchecked(Damage + Heal + Direct);
}
public enum GoWorldThreatSyncState { Pending, Confirmed, Unsynced }
// Diagnostics for replication only. Confirmed never grants World/AI readiness.
// No row or Unit graph is retained by this metadata value.
public readonly record struct GoWorldThreatSync(GoWorldDirectLifeHandle Owner, ulong WorldRevision,
    ulong Sequence, GoActorDigest SnapshotSha256, bool OwnerDead, GoWorldThreatSyncState State);

internal interface IGoWorldThreatFactsOwner
{
    Task<GoWorldThreatAck> WorldThreatSnapshotQueued(GoWorldDirectLifeHandle owner, ulong worldRevision,
        GoWorldThreatFactsFlags flags, IReadOnlyList<GoWorldThreatFactsRow> rows);
    bool TryGetWorldThreatSync(GoWorldDirectLifeHandle owner, out GoWorldThreatSync sync);
    void MarkWorldThreatUnsynced(string reason);
}

public sealed partial class GoPrivateActorDirectory
{
    private IGoWorldThreatFactsOwner WorldFactsOwner(GoPrivateAssignment ticket)
    {
        if (!GoActorProfiles.WorldFacts(ticket.Profile)) throw new GoActorProtocolException("World facts require H3/H4 assignment");
        return (IGoWorldThreatFactsOwner)Find(ticket, true);
    }
    // World has already committed the supplied absolute values. This API does
    // not execute gameplay callbacks, sample stats, calculate aggro or roll back.
    public Task<GoWorldThreatAck> ApplyWorldThreatSnapshotAsync(GoWorldDirectLifeHandle owner, ulong worldRevision,
        GoWorldThreatFactsFlags flags, IReadOnlyList<GoWorldThreatFactsRow> rows)
    {
        ArgumentNullException.ThrowIfNull(rows);
        return WorldFactsOwner(owner.Assignment).WorldThreatSnapshotQueued(owner, worldRevision, flags, rows);
    }
    public bool TryGetWorldThreatSync(GoWorldDirectLifeHandle owner, out GoWorldThreatSync sync)
    {
        try { return WorldFactsOwner(owner.Assignment).TryGetWorldThreatSync(owner, out sync); }
        catch (GoPrivateActorClosedException) { sync = default; return false; }
    }
    public void MarkWorldThreatUnsynced(GoPrivateAssignment assignment, string reason)
    {
        ArgumentNullException.ThrowIfNull(reason);
        try { WorldFactsOwner(assignment).MarkWorldThreatUnsynced(reason); }
        catch (GoPrivateActorClosedException) { /* Already revoked; never reopen. */ }
    }
}
