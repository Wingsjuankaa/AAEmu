namespace AAEmu.World.Core.Relay.GoActors;

public readonly record struct GoPrivateAssignment(long Directory, ulong ConnectionSerial, GoActorEndpoint Endpoint, ulong Epoch, GoActorProfile Profile = GoActorProfile.ActorV1);
public readonly record struct GoPrivateLiveLease(GoPrivateAssignment Assignment, uint ObjId, GoActorKind Kind, ulong Token, ulong Revision, GoActorDigest SnapshotSha256);
public readonly record struct GoPrivateActorCompletion(GoActorContext Context, GoPrivateLiveLease? Live, bool Retired);
public readonly record struct GoPrivateActorOperation(GoActorContext Context, Task<GoPrivateActorCompletion> Completion);
public readonly record struct GoPrivateActorReplacement(GoPrivateActorOperation Current, GoPrivateActorOperation PreviousRetirement);
public readonly record struct GoPrivateDirectorySummary(int ReservedPeers, int ReadyPeers, int LiveActors, bool Stopped);
public sealed class GoPrivateActorClosedException(string reason) : IOException(reason);
public sealed class GoPrivateActorSupersededException() : IOException("private actor operation superseded");

internal interface IGoPrivateActorOwner
{
    GoPrivateActorOperation Begin(GoPrivateAssignment ticket, GoActorKind kind, uint id, byte[] body, float outgoing, float incoming);
    GoPrivateActorReplacement Replace(GoPrivateAssignment ticket, GoActorKind kind, uint id, byte[] body, float outgoing, float incoming);
    GoPrivateActorOperation Update(GoPrivateAssignment ticket, GoActorKind kind, uint id, float outgoing, float incoming);
    GoPrivateActorOperation Retire(GoPrivateAssignment ticket, GoActorKind kind, uint id);
}

// This directory is separate from ZoneSession, ZoneConnection and Units. A
// ready assignment permits sending; only a matching receipt publishes Live.
// No owner/transport/user code is called while the directory gate is held.
public sealed partial class GoPrivateActorDirectory
{
    private sealed class Entry(IGoPrivateActorOwner owner, GoPrivateAssignment ticket)
    {
        public readonly IGoPrivateActorOwner Owner = owner;
        public readonly GoPrivateAssignment Ticket = ticket;
        public bool Ready;
        public readonly Dictionary<uint, GoPrivateLiveLease> Live = [];
    }
    private static long _lastDirectory;
    private readonly long _identity;
    private readonly object _gate = new();
    private readonly HashSet<GoActorEndpoint> _allowed;
    private readonly Dictionary<GoActorEndpoint, Entry> _entries = [];
    private readonly Dictionary<GoActorEndpoint, TaskCompletionSource<GoPrivateAssignment>> _ready = [];
    private ulong _nextEpoch;
    private bool _stopped;
    public GoActorProfile Profile { get; }

    // The trusted caller supplies the first epoch. Subsequent values are
    // internal, increasing and bounded; no injected callback runs under lock.
    // Durable epoch allocation across World restarts is outside this slice.
    public GoPrivateActorDirectory(IEnumerable<GoActorEndpoint> assignments, ulong firstEpoch, GoActorProfile profile = GoActorProfile.ActorV1)
    {
        ArgumentNullException.ThrowIfNull(assignments);
        _allowed = assignments.ToHashSet();
        if (_allowed.Count is < 1 or > 1024 || _allowed.Any(e => e.ZoneId <= 0) || firstEpoch == 0 || firstEpoch > GoActorProtocolWire.MaxSequence)
            throw new GoActorProtocolException("private assignment/epoch domain");
        _identity = Interlocked.Increment(ref _lastDirectory);
        if (_identity <= 0) throw new GoActorProtocolException("directory identity exhausted");
        if (profile is not (GoActorProfile.ActorV1 or GoActorProfile.WorldDirectV2 or GoActorProfile.WorldThreatFactsV3 or GoActorProfile.WorldStateV4)) throw new GoActorProtocolException("unknown directory profile");
        Profile = profile; _nextEpoch = firstEpoch;
        foreach (var key in _allowed) _ready.Add(key, NewReady());
    }
    private static TaskCompletionSource<GoPrivateAssignment> NewReady() => new(TaskCreationOptions.RunContinuationsAsynchronously);
    public GoPrivateDirectorySummary Summary
    {
        get { lock (_gate) return new(_entries.Count, _entries.Values.Count(e => e.Ready), _entries.Values.Sum(e => e.Live.Count), _stopped); }
    }
    public Task<GoPrivateAssignment> WaitForAssignmentAsync(GoActorEndpoint endpoint)
    {
        lock (_gate)
        {
            RequireRunning();
            if (!_allowed.Contains(endpoint)) throw new GoActorProtocolException("assignment not provisioned");
            if (_entries.TryGetValue(endpoint, out var e) && e.Ready) return Task.FromResult(e.Ticket);
            return _ready[endpoint].Task;
        }
    }
    public bool TryGetReady(GoActorEndpoint endpoint, out GoPrivateAssignment ticket)
    {
        lock (_gate)
        {
            if (!_stopped && _entries.TryGetValue(endpoint, out var e) && e.Ready) { ticket = e.Ticket; return true; }
            ticket = default; return false;
        }
    }
    public bool TryGetLive(GoActorEndpoint endpoint, uint id, out GoPrivateLiveLease lease)
    {
        lock (_gate)
        {
            if (!_stopped && _entries.TryGetValue(endpoint, out var e) && e.Ready && e.Live.TryGetValue(id, out lease)) return true;
            lease = default; return false;
        }
    }
    public bool IsLive(GoPrivateLiveLease lease) => TryGetLive(lease.Assignment.Endpoint, lease.ObjId, out var current) && current == lease;
    public GoPrivateActorOperation Begin(GoPrivateAssignment ticket, GoActorKind kind, uint id, byte[] snapshot, float outgoing, float incoming)
    { ArgumentNullException.ThrowIfNull(snapshot); return Find(ticket).Begin(ticket, kind, id, snapshot, outgoing, incoming); }
    public GoPrivateActorReplacement Replace(GoPrivateAssignment ticket, GoActorKind kind, uint id, byte[] snapshot, float outgoing, float incoming)
    { ArgumentNullException.ThrowIfNull(snapshot); return Find(ticket).Replace(ticket, kind, id, snapshot, outgoing, incoming); }
    public GoPrivateActorOperation Update(GoPrivateAssignment ticket, GoActorKind kind, uint id, float outgoing, float incoming) => Find(ticket).Update(ticket, kind, id, outgoing, incoming);
    public GoPrivateActorOperation Retire(GoPrivateAssignment ticket, GoActorKind kind, uint id) => Find(ticket).Retire(ticket, kind, id);
    private IGoPrivateActorOwner Find(GoPrivateAssignment ticket, bool allowV2 = false)
    {
        lock (_gate)
        {
            RequireRunning();
            if (!_entries.TryGetValue(ticket.Endpoint, out var e) || !e.Ready || e.Ticket != ticket) throw new GoPrivateActorClosedException("stale assignment ticket");
            if (ticket.Profile != GoActorProfile.ActorV1 && !allowV2) throw new GoActorProtocolException("profile actor operations require the bounded async queue");
            return e.Owner;
        }
    }
    internal GoPrivateAssignment Bind(IGoPrivateActorOwner owner, ulong serial, GoActorEndpoint endpoint)
    {
        lock (_gate)
        {
            RequireRunning();
            if (!_allowed.Contains(endpoint) || _entries.ContainsKey(endpoint) || serial == 0 || _nextEpoch == 0 || _nextEpoch > GoActorProtocolWire.MaxSequence)
                throw new GoActorProtocolException("assignment unavailable/unprovisioned/epoch exhausted");
            var ticket = new GoPrivateAssignment(_identity, serial, endpoint, _nextEpoch, Profile);
            _nextEpoch = _nextEpoch == GoActorProtocolWire.MaxSequence ? 0 : _nextEpoch + 1;
            _entries.Add(endpoint, new(owner, ticket)); return ticket;
        }
    }
    internal bool IsCurrent(IGoPrivateActorOwner owner, GoPrivateAssignment ticket)
    {
        lock (_gate) return Current(owner, ticket, out _);
    }
    private bool Current(IGoPrivateActorOwner owner, GoPrivateAssignment ticket, out Entry? entry)
    {
        if (!_stopped && _entries.TryGetValue(ticket.Endpoint, out var e) && ReferenceEquals(e.Owner, owner) && e.Ticket == ticket) { entry = e; return true; }
        entry = null; return false;
    }
    internal Action MarkReady(IGoPrivateActorOwner owner, GoPrivateAssignment ticket)
    {
        lock (_gate)
        {
            if (!Current(owner, ticket, out var e)) throw new GoPrivateActorClosedException("assignment retired during Hello");
            e!.Ready = true; var waiter = _ready[ticket.Endpoint]; return () => waiter.TrySetResult(ticket);
        }
    }
    internal bool Publish(IGoPrivateActorOwner owner, GoPrivateAssignment ticket, GoActorContext context, out GoPrivateLiveLease lease)
    {
        lock (_gate)
        {
            if (Current(owner, ticket, out var e) && e!.Ready)
            {
                lease = new(ticket, context.ObjId, context.ActorKind, context.Token, context.Revision, context.BodySha256);
                e.Live[context.ObjId] = lease; return true;
            }
            lease = default; return false;
        }
    }
    internal void Withdraw(IGoPrivateActorOwner owner, GoPrivateAssignment ticket, uint id, ulong? token = null)
    {
        lock (_gate)
        {
            if (Current(owner, ticket, out var e) && e!.Live.TryGetValue(id, out var live) && (token == null || live.Token == token)) e.Live.Remove(id);
        }
    }
    internal Action? Revoke(IGoPrivateActorOwner owner, GoPrivateAssignment ticket)
    {
        lock (_gate)
        {
            if (!Current(owner, ticket, out _)) return null;
            var prior = _ready[ticket.Endpoint];
            _entries.Remove(ticket.Endpoint);
            _ready[ticket.Endpoint] = NewReady();
            return () => { prior.TrySetException(new GoPrivateActorClosedException("assignment owner retired")); NotifyBackendAssignmentLost(ticket); };
        }
    }
    internal void Stop()
    {
        TaskCompletionSource<GoPrivateAssignment>[] waiters;
        GoPrivateAssignment[] tickets;
        lock (_gate)
        {
            if (_stopped) return;
            _stopped = true; tickets = _entries.Values.Select(entry => entry.Ticket).ToArray();
            _entries.Clear(); waiters = _ready.Values.ToArray();
        }
        foreach (var waiter in waiters) waiter.TrySetException(new GoPrivateActorClosedException("private frontend stopped"));
        foreach (var ticket in tickets) NotifyBackendAssignmentLost(ticket);
    }
    private void RequireRunning() { if (_stopped) throw new GoPrivateActorClosedException("private directory stopped"); }
}
