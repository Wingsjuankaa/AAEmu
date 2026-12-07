namespace AAEmu.World.Core.Relay.GoActors;

internal interface IGoWorldDirectOwner
{
    Task<GoPrivateActorCompletion> BeginQueued(GoPrivateAssignment ticket, GoActorKind kind, uint id, byte[] body, GoActorStatContext stats);
    Task<GoPrivateActorCompletion> ReplaceQueued(GoWorldDirectLifeHandle old, GoActorKind kind, byte[] body, GoActorStatContext stats);
    Task<GoPrivateActorCompletion> UpdateQueued(GoWorldDirectLifeHandle life, Func<Task<GoActorStatContext>> capture);
    Task<GoPrivateActorCompletion> RetireQueued(GoWorldDirectLifeHandle life);
    Task<GoWorldDirectResult> DirectQueued(GoWorldDirectLifeHandle owner, GoWorldDirectLifeHandle source, int amount, Func<Task<GoWorldDirectStatsSample>> capture);
    bool TryGetDirect(GoWorldDirectLifeHandle owner, GoWorldDirectLifeHandle source, out GoWorldDirectViewRow row);
}

public sealed partial class GoPrivateActorDirectory
{
    private IGoWorldDirectOwner DirectOwner(GoPrivateAssignment ticket)
    {
        if (ticket.Profile is not (GoActorProfile.WorldDirectV2 or GoActorProfile.WorldThreatFactsV3 or GoActorProfile.WorldStateV4)) throw new GoActorProtocolException("queued actor operations require V2/V3/V4 assignment");
        return (IGoWorldDirectOwner)Find(ticket, true);
    }
    public Task<GoPrivateActorCompletion> BeginAsync(GoPrivateAssignment ticket, GoActorKind kind, uint id, byte[] body, GoActorStatContext stats)
    { ArgumentNullException.ThrowIfNull(body); return DirectOwner(ticket).BeginQueued(ticket, kind, id, body, stats); }
    public Task<GoPrivateActorCompletion> ReplaceAsync(GoWorldDirectLifeHandle old, GoActorKind newKind, byte[] body, GoActorStatContext stats)
    { ArgumentNullException.ThrowIfNull(body); return DirectOwner(old.Assignment).ReplaceQueued(old, newKind, body, stats); }
    // The injected provider must dispatch to the actual World scheduler and
    // capture there. It is invoked from the serial queue WITHOUT any gate.
    public Task<GoPrivateActorCompletion> UpdateAsync(GoWorldDirectLifeHandle life, Func<Task<GoActorStatContext>> captureOnWorldThread)
    { ArgumentNullException.ThrowIfNull(captureOnWorldThread); return DirectOwner(life.Assignment).UpdateQueued(life, captureOnWorldThread); }
    public Task<GoPrivateActorCompletion> RetireAsync(GoWorldDirectLifeHandle life) => DirectOwner(life.Assignment).RetireQueued(life);
    public Task<GoWorldDirectResult> ApplyDirectAsync(GoWorldDirectLifeHandle owner, GoWorldDirectLifeHandle source, int amount, Func<Task<GoWorldDirectStatsSample>> captureOnWorldThread)
    {
        ArgumentNullException.ThrowIfNull(captureOnWorldThread);
        if (owner.Assignment.Profile != GoActorProfile.WorldDirectV2) throw new GoActorProtocolException("WorldDirect requires V2 assignment");
        if (owner.Assignment != source.Assignment) throw new GoActorProtocolException("Direct cross-assignment");
        return DirectOwner(owner.Assignment).DirectQueued(owner, source, amount, captureOnWorldThread);
    }
    public bool TryGetDirect(GoWorldDirectLifeHandle owner, GoWorldDirectLifeHandle source, out GoWorldDirectViewRow row)
    {
        if (owner.Assignment != source.Assignment) { row = default; return false; }
        try { return DirectOwner(owner.Assignment).TryGetDirect(owner, source, out row); }
        catch (GoPrivateActorClosedException) { row = default; return false; }
    }
}
