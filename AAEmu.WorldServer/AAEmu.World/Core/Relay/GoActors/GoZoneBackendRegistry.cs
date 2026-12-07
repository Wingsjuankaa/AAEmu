#nullable enable
using AAEmu.Commons.Network.Core;
using AAEmu.Game;
using AAEmu.Game.Models.Game.World;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Zone;

namespace AAEmu.World.Core.Relay.GoActors;

public sealed class GoZoneBackendRegistry : IAsyncDisposable
{
    private readonly object _gate = new();
    private readonly ZoneSession _sessions;
    private readonly int _maxKeys;
    private readonly Dictionary<GoZoneBackendKey, GoZoneBackendReservation> _entries = [];
    private ulong _generation, _control;
    private bool _disposed, _detached;

    public GoZoneBackendRegistry(ZoneSession sessions, int maxKeys = 128)
    {
        ArgumentNullException.ThrowIfNull(sessions);
        if (!ReferenceEquals(sessions, ZoneSession.Instance))
            throw new ArgumentException("The original normal protocol uses ZoneSession.Instance", nameof(sessions));
        if (maxKeys is < 1 or > 1024) throw new ArgumentOutOfRangeException(nameof(maxKeys));
        _sessions = sessions; _maxKeys = maxKeys; sessions.AttachGoBackends(this);
    }

    public GoZoneBackendReservation Reserve(GoZoneBackendKey key, WorldInstance exactWorld,
        GoZoneBackendMapping mapping, Func<Action, Task> dispatchWorld, GoZoneBackendOptions? options = null)
    {
        ArgumentNullException.ThrowIfNull(dispatchWorld); options ??= new();
        if (key.OwnerZoneId != mapping.OwnerZoneId || key.JoinInstanceId != mapping.JoinInstanceId ||
            options.Capacity is < 1 or > 10000 || options.QueueCapacity is < 1 or > 16 ||
            options.OutboxCapacity is < 1 or > 128 || options.MaxRows is < 1 or > 128)
            throw new ArgumentOutOfRangeException(nameof(mapping));
        VerifyMapping(exactWorld, mapping);
        // Never appropriate an existing native population or allocator state.
        if (_sessions.All.Any(c => c.ZoneId == key.OwnerZoneId && c.GoBackendSelection == null && c.Units.Count != 0 &&
            (c.InstanceId == key.JoinInstanceId || (c.InstanceId != 0 ? c.InstanceId == mapping.RuntimeWorldId :
                ReferenceEquals(WorldIntegration.ResolveWorldForZone(c.ZoneId, 0), exactWorld)))))
            throw new InvalidOperationException("Existing native population must be deprovisioned before opt-in selection");
        lock (_gate)
        {
            if (_disposed || (_entries.TryGetValue(key, out var old) && !old.Closed) ||
                (!_entries.ContainsKey(key) && _entries.Count >= _maxKeys) ||
                _generation >= long.MaxValue || _control >= long.MaxValue)
                throw new InvalidOperationException("Go backend key is active/full or generation exhausted");
            // Join 0 may name the same actual World as its positive runtime id.
            // Distinct wire keys must not create two owners of that population.
            foreach (var prior in _entries.Values)
                if (!prior.Closed && prior.Mapping.SpatialZoneId == mapping.SpatialZoneId &&
                    prior.Mapping.RuntimeWorldId == mapping.RuntimeWorldId && ReferenceEquals(prior.World, exactWorld))
                    throw new InvalidOperationException("Go backend runtime scope already reserved through another join key");
            var reservation = new GoZoneBackendReservation(this, key, exactWorld, mapping,
                ++_generation, ++_control, dispatchWorld, options);
            _entries[key] = reservation;
            return reservation;
        }
    }

    private static void VerifyMapping(WorldInstance world, GoZoneBackendMapping m)
        => WorldIntegration.ValidateGoZoneBackendMappingLab(world, m.OwnerZoneId, m.JoinInstanceId,
            m.RuntimeWorldId, m.TransformInstanceId, m.SpatialZoneId, m.WorldSpawnRouteInstanceId);

    public void SelectNormal(ZoneConnection exact, GoZoneBackendReservation reservation)
    {
        ArgumentNullException.ThrowIfNull(exact); ArgumentNullException.ThrowIfNull(reservation);
        _sessions.CommitGoNormalSelection(exact, () =>
        {
            lock (_gate)
            {
                if (!ReservedLocked(reservation) || reservation.Normal != null || exact.State != ZoneConnectionState.Connected ||
                    !exact.SelectGoBackend(reservation))
                    throw new InvalidOperationException("Go backend normal selection requires a fresh exact reservation/connection");
                reservation.Normal = exact;
            }
        });
    }

    public GoZoneBackendOwner Bind(GoZoneBackendReservation reservation, ZoneConnection exact,
        GoPrivateActorDirectory directory, GoPrivateAssignment assignment)
    {
        ArgumentNullException.ThrowIfNull(directory);
        VerifyMapping(reservation.World, reservation.Mapping);
        if (!GoActorProfiles.WorldState(directory.Profile) || assignment.Profile != directory.Profile ||
            assignment.Endpoint.ZoneId != reservation.Mapping.SpatialZoneId || assignment.Endpoint.InstanceId != reservation.Mapping.RuntimeWorldId ||
            !directory.TryGetReady(assignment.Endpoint, out var current) || current != assignment ||
            !ReferenceEquals(_sessions.GetUnscoped(exact.Id), exact) ||
            !ReferenceEquals(_sessions.GetJoinedByZoneInstance(reservation.Key.OwnerZoneId, reservation.Key.JoinInstanceId), exact) ||
            exact.State != ZoneConnectionState.Joined || exact.LoadedAtUtc != null ||
            exact.ZoneId != reservation.Key.OwnerZoneId || exact.InstanceId != reservation.Key.JoinInstanceId)
            throw new InvalidOperationException("Go backend requires exact joined normal/bootstrap and ready H4 assignment");
        var owner = new GoZoneBackendOwner(this, reservation, exact, directory, assignment);
        var subscription = directory.ObserveBackendAssignmentLoss(assignment, () => owner.Revoke("actor peer lost"));
        owner.AttachAssignmentSubscription(subscription);
        lock (_gate)
        {
            if (!ReservedLocked(reservation) || !ReferenceEquals(reservation.Normal, exact) || reservation.Owner != null ||
                _entries.Values.Any(r => r.Owner != null && !r.Closed && r.Owner.Ticket.ActorAssignment == assignment) ||
                !directory.TryGetReady(assignment.Endpoint, out current) || current != assignment)
            {
                subscription.Dispose();
                throw new InvalidOperationException("Go backend reservation changed or actor assignment already owned");
            }
            reservation.Owner = owner;
        }
        try { owner.AttachActionHandler(); }
        catch { owner.Revoke("H5 action binding failed"); throw; }
        return owner;
    }

    private bool ReservedLocked(GoZoneBackendReservation r) => !_disposed && ReferenceEquals(r.Registry, this) &&
        !r.Revoked && _entries.TryGetValue(r.Key, out var current) && ReferenceEquals(current, r);
    internal bool IsCurrent(GoZoneBackendReservation r, ZoneConnection normal)
    {
        lock (_gate)
            if (!ReservedLocked(r) || !ReferenceEquals(r.Normal, normal)) return false;
        return ReferenceEquals(_sessions.GetUnscoped(normal.Id), normal) &&
            ReferenceEquals(_sessions.GetJoinedByZoneInstance(r.Key.OwnerZoneId, r.Key.JoinInstanceId), normal) &&
            normal.ZoneId == r.Key.OwnerZoneId && normal.InstanceId == r.Key.JoinInstanceId && normal.State == ZoneConnectionState.Joined;
    }
    public bool IsKeyFenced(GoZoneBackendKey key) { lock (_gate) return !_detached && _entries.ContainsKey(key); }
    // Routing fence, not actor identity or gameplay readiness. Revoked/Closed
    // entries keep fencing until successful registry disposal joins cleanup.
    public bool IsRuntimeScopeFenced(uint spatialZoneId, uint runtimeWorldId)
    {
        lock (_gate)
        {
            if (_detached) return false;
            bool Matches(GoZoneBackendKey key) => _entries.TryGetValue(key, out var r) &&
                r.Mapping.SpatialZoneId == spatialZoneId && r.Mapping.RuntimeWorldId == runtimeWorldId;
            return Matches(new(spatialZoneId, runtimeWorldId)) || Matches(new(spatialZoneId, 0));
        }
    }
    public bool IsLegacyKeyFenced(GoZoneBackendKey key)
    {
        lock (_gate)
        {
            if (_detached || _entries.Count == 0) return false;
            if (_entries.ContainsKey(key)) return true;
        }
        // Only Join 0 is an alias. Resolving a missing positive copy through
        // ResolveWorldForZone would incorrectly fall back to the main World.
        var runtime = key.JoinInstanceId;
        if (runtime == 0)
        {
            var world = WorldIntegration.ResolveWorldForZone(key.OwnerZoneId, 0);
            if (world == null) return false;
            runtime = world.Id;
        }
        return IsRuntimeScopeFenced(key.OwnerZoneId, runtime);
    }
    internal GoZoneBackendOwner? BoundOwner(GoZoneBackendReservation r)
    { lock (_gate) return ReservedLocked(r) ? r.Owner : null; }
    internal bool AllowsReceive(GoZoneBackendReservation r, ZoneConnection exact)
    { lock (_gate) return ReservedLocked(r) && ReferenceEquals(r.Normal, exact) && r.Key == new GoZoneBackendKey(exact.ZoneId, exact.InstanceId); }

    internal void NormalIndexed(ZoneConnection connection)
    {
        GoZoneBackendReservation? prior;
        lock (_gate) _entries.TryGetValue(new(connection.ZoneId, connection.InstanceId), out prior);
        if (prior == null)
        {
            if (!connection.IsGoBackendSelected && IsLegacyKeyFenced(new(connection.ZoneId, connection.InstanceId)))
                connection.Close(); // A different Join key can still alias a reserved runtime scope.
            return;
        }
        if (ReferenceEquals(prior.Normal, connection)) return;
        if (prior.Normal != null) NormalLost(prior.Normal, "normal logical index replaced");
        if (!ReferenceEquals(connection.GoBackendSelection, prior)) connection.Close();
    }
    internal void NormalLost(ZoneConnection exact, string reason)
    {
        var r = exact.GoBackendSelection;
        GoZoneBackendOwner? owner;
        lock (_gate)
        {
            if (r == null || !ReferenceEquals(r.Registry, this) || !ReferenceEquals(r.Normal, exact) || r.Revoked) return;
            r.Revoked = true; owner = r.Owner;
            if (owner == null) r.Closed = true;
        }
        owner?.Revoke(reason);
    }
    internal void Revoke(GoZoneBackendReservation r)
    { lock (_gate) r.Revoked = true; }
    internal void Closed(GoZoneBackendReservation r)
    { lock (_gate) r.Closed = true; }

    public async ValueTask DisposeAsync()
    {
        GoZoneBackendOwner[] owners;
        ZoneConnection[] unbound;
        lock (_gate)
        {
            if (_detached) return;
            _disposed = true;
            foreach (var r in _entries.Values) { r.Revoked = true; if (r.Owner == null) r.Closed = true; }
            owners = _entries.Values.Where(r => r.Owner != null).Select(r => r.Owner!).ToArray();
            unbound = _entries.Values.Where(r => r.Owner == null && r.Normal != null).Select(r => r.Normal!).ToArray();
        }
        foreach (var connection in unbound) connection.Close();
        foreach (var owner in owners) owner.Revoke("backend registry disposed");
        await Task.WhenAll(owners.Select(owner => owner.DrainAsync())).ConfigureAwait(false);
        // If a drain faults, retain quarantined owners and the registry fence.
        // After explicit owner repair a repeated Dispose completes this phase.
        lock (_gate) { _entries.Clear(); _detached = true; }
        _sessions.DetachGoBackends(this);
    }
}
