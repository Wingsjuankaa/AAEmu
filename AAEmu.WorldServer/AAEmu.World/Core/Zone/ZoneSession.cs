using AAEmu.Commons.Utils;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Relay.GoActors;

namespace AAEmu.World.Core.Zone;

/// <summary>
/// All TCP Zone connections. Indexed by session id and by (zoneId, instanceId).
/// </summary>
public class ZoneSession : Singleton<ZoneSession>
{
    private readonly ZoneConnectionRegistry _registry = new();
    private readonly object _goIdentityGate = new();
    private GoZoneBackendRegistry? _goBackends;
    [ThreadStatic] private static ExactConnectionScope? _exact;
    public GoZoneBackendRegistry? GoBackends => Volatile.Read(ref _goBackends);

    internal void AttachGoBackends(GoZoneBackendRegistry registry)
    {
        if (Interlocked.CompareExchange(ref _goBackends, registry, null) != null)
            throw new InvalidOperationException("Only one opt-in backend registry may own a ZoneSession");
    }
    internal void DetachGoBackends(GoZoneBackendRegistry registry)
        => Interlocked.CompareExchange(ref _goBackends, null, registry);

    public void Add(ZoneConnection connection)
    {
        ZoneConnection? old;
        lock (_goIdentityGate) old = _registry.ReplaceSession(connection);
        if (old != null && !ReferenceEquals(old, connection)) old.GoBackendSelection?.Registry.NormalLost(old, "normal session identity replaced");
    }

    public void Remove(uint sessionId)
    {
        if (_exact is { } scope && ReferenceEquals(scope.Sessions, this) && scope.Connection.Id == sessionId)
            RemoveExact(scope.Connection);
        else lock (_goIdentityGate) _registry.Remove(sessionId);
    }

    public bool RemoveExact(ZoneConnection connection)
    {
        bool removed;
        lock (_goIdentityGate) removed = _registry.RemoveExact(connection);
        if (removed) connection.GoBackendSelection?.Registry.NormalLost(connection, "normal connection removed");
        return removed;
    }

    /// <summary>
    /// Bind connection after ZWJoin (and refresh on ZoneLoaded). Key is zone id plus join instance id.
    /// </summary>
    public void IndexByZoneId(ZoneConnection connection)
    {
        try
        {
            lock (_goIdentityGate)
            {
                if (connection.IsGoBackendSelected && (connection.GoBackendSelection == null ||
                    !ReferenceEquals(_registry.Get(connection.Id), connection)))
                    throw new InvalidOperationException("Opt-in normal Join was not selected/current before metadata reset");
                _registry.Index(connection);
            }
        }
        finally
        {
            if (_exact is { } scope && ReferenceEquals(scope.Sessions, this) && ReferenceEquals(scope.Connection, connection))
                scope.ReleaseJoinIdentity();
        }
        GoBackends?.NormalIndexed(connection);
    }

    public ZoneConnection? Get(uint sessionId) =>
        _exact is { } scope && ReferenceEquals(scope.Sessions, this) && scope.Connection.Id == sessionId
            ? scope.Connection : _registry.Get(sessionId);
    internal ZoneConnection? GetUnscoped(uint sessionId) => _registry.Get(sessionId);

    public IDisposable UseExactConnection(ZoneConnection connection)
    {
        ArgumentNullException.ThrowIfNull(connection);
        if (!connection.IsGoBackendSelected) throw new InvalidOperationException("Exact connection scope is opt-in only");
        return new ExactConnectionScope(this, connection);
    }

    internal void PrepareExactGoJoin(uint zoneId, uint instanceId)
    {
        if (_exact is { } scope && ReferenceEquals(scope.Sessions, this))
        {
            // Resolve the trusted provisioned selector OUTSIDE the transaction.
            var reservation = scope.Connection.ResolveGoJoin(zoneId, instanceId);
            if (reservation == null) return;
            scope.AcquireJoinIdentity();
            try { reservation.Registry.SelectNormal(scope.Connection, reservation); }
            catch { scope.ReleaseJoinIdentity(); throw; }
            // Held only through the two original metadata resets and Index.
            // Index or the exact scope's finally releases before bootstrap I/O.
        }
    }

    internal void CommitGoNormalSelection(ZoneConnection exact, Action commit)
    {
        lock (_goIdentityGate)
        {
            if (!ReferenceEquals(_registry.Get(exact.Id), exact))
                throw new InvalidOperationException("Normal session identity was replaced before selection");
            commit(); // internal CAS/registry mutation only; no transport/user callbacks
        }
    }

    private sealed class ExactConnectionScope : IDisposable
    {
        internal readonly ZoneSession Sessions;
        internal readonly ZoneConnection Connection;
        private readonly ExactConnectionScope? _prior;
        private readonly int _thread = Environment.CurrentManagedThreadId;
        private bool _disposed;
        private bool _joinIdentity;
        internal ExactConnectionScope(ZoneSession sessions, ZoneConnection connection)
        { Sessions = sessions; Connection = connection; _prior = _exact; _exact = this; }
        internal void AcquireJoinIdentity()
        {
            if (_joinIdentity) throw new InvalidOperationException("Nested normal Join transaction");
            Monitor.Enter(Sessions._goIdentityGate); _joinIdentity = true;
        }
        internal void ReleaseJoinIdentity()
        {
            if (!_joinIdentity) return;
            _joinIdentity = false; Monitor.Exit(Sessions._goIdentityGate);
        }
        public void Dispose()
        {
            if (_disposed) return;
            if (_thread != Environment.CurrentManagedThreadId || !ReferenceEquals(_exact, this))
                throw new InvalidOperationException("Exact Zone session scope cannot cross await/thread or end out of order");
            ReleaseJoinIdentity(); _exact = _prior; _disposed = true;
        }
    }

    /// <summary>ZoneLoaded connection for this exact copy, or null.</summary>
    public ZoneConnection? GetByZoneInstance(uint zoneId, uint instanceId) =>
        _registry.GetLoaded(zoneId, instanceId);

    /// <summary>
    /// Unique ZoneLoaded host for a zone key. Several copies of the same dungeon return instance 0
    /// if present, otherwise null.
    /// </summary>
    public ZoneConnection? GetByZoneId(uint zoneId) => _registry.GetUniqueLoaded(zoneId);

    /// <summary>Joined (or loaded) connection for this copy.</summary>
    public ZoneConnection? GetJoinedByZoneInstance(uint zoneId, uint instanceId) =>
        _registry.GetJoined(zoneId, instanceId);

    /// <summary>Joined unique host for a zone key — not enter-ready unless ZoneLoaded.</summary>
    public ZoneConnection? GetJoinedByZoneId(uint zoneId) =>
        _registry.GetUnique(zoneId, ZoneConnectionState.Joined);

    public IEnumerable<ZoneConnection> All => _registry.All;

    public int LoadedCount => _registry.LoadedCount;
}
