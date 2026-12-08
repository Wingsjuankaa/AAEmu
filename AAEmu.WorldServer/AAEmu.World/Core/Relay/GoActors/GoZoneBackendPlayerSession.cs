#nullable enable
using AAEmu.Game.Core.Network.Connections;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.World;

namespace AAEmu.World.Core.Relay.GoActors;

/// <summary>
/// One connection's exact prepared Character. World remains canonical; the
/// directory/bridge remain the only actor binding stores. No BEGIN precedes
/// Spawn and no network receipt is awaited under a World or session gate.
/// </summary>
public sealed class GoZoneBackendPlayerSession : IGameCharacterBackendSession
{
    private readonly object _gate = new();
    private readonly TaskCompletionSource<bool> _admission = new(TaskCreationOptions.RunContinuationsAsynchronously);
    private TaskCompletionSource<bool>? _retirement, _cleanup;
    private GameConnection? _connection;
    private Character? _character;
    private GoZoneBackendOwner? _owner;
    private GoZoneBackendReservation? _reservation;
    private readonly GoZoneBackendTicket _ticket;
    private GoWorldDirectLifeHandle _life;
    private bool _spawned, _leaving, _safeToCleanup, _cleanupSucceeded, _releasing, _released;

    internal GoZoneBackendPlayerSession(GameConnection connection, Character character,
        GoZoneBackendOwner owner, GoZoneBackendReservation reservation)
    {
        _connection = connection; _character = character; _owner = owner; _reservation = reservation;
        _ticket = owner.Ticket;
    }

    public Character Character { get { lock (_gate) return _character ?? throw new ObjectDisposedException(nameof(GoZoneBackendPlayerSession)); } }
    public Task Admission => _admission.Task;

    public void NotifySpawned()
    {
        lock (_gate)
        {
            if (_released) throw new ObjectDisposedException(nameof(GoZoneBackendPlayerSession));
            if (_spawned || _leaving) return;
            _spawned = true;
        }
        // A GamePacket may still hold the physical World gate here. Its worker
        // must enter from another thread rather than synchronously start a FIFO.
        _ = Task.Run(AdmitAsync);
    }

    private async Task AdmitAsync()
    {
        Exception? failure = null;
        GoZoneBackendOwner? owner = null;
        GoZoneBackendReservation? reservation = null;
        Character? character = null;
        GameConnection? connection = null;
        try
        {
            lock (_gate) { owner = _owner!; reservation = _reservation!; character = _character!; connection = _connection!; }
            await reservation.DispatchWorld(() => ValidateIdentity(connection, character, reservation.World, _ticket.Mapping.SpatialZoneId, true)).ConfigureAwait(false);
            var life = await owner.AdmitPlayerAsync(_ticket, character).ConfigureAwait(false);
            await reservation.DispatchWorld(() =>
            {
                ValidateIdentity(connection, character, reservation.World, _ticket.Mapping.SpatialZoneId, true);
                if (life.Assignment != _ticket.ActorAssignment || life.ObjId != character.ObjId || life.Kind != GoActorKind.Player)
                    throw new GoActorProtocolException("Player admission returned a different exact life");
                lock (_gate) _life = life;
            }).ConfigureAwait(false);
        }
        catch (Exception error)
        {
            failure = error;
            try
            {
                if (owner == null) throw new InvalidOperationException("Player admission lost its owner");
                await CloseAndDrainAsync(owner).ConfigureAwait(false);
                lock (_gate) _safeToCleanup = true;
            }
            catch (Exception cleanupError) { failure = new AggregateException("Player admission and owner cleanup failed", error, cleanupError); }
        }
        finally { owner = null; reservation = null; character = null; connection = null; }
        // Clear worker references before exposing its terminal public Task.
        if (failure == null) _admission.TrySetResult(true);
        else { _admission.TrySetException(failure); _ = _admission.Task.Exception; }
    }

    public Task RetireAsync()
    {
        Task result;
        bool start;
        lock (_gate)
        {
            if (_released) throw new ObjectDisposedException(nameof(GoZoneBackendPlayerSession));
            if (_retirement != null) return _retirement.Task;
            _leaving = true;
            _retirement = new(TaskCreationOptions.RunContinuationsAsynchronously);
            result = _retirement.Task;
            start = _spawned;
            if (!start)
            {
                // Nothing was sent, so neither a BEGIN nor a RETIRE is invented.
                _safeToCleanup = true;
                _admission.TrySetException(new GoPrivateActorClosedException("Prepared Player retired before Spawn"));
                _ = _admission.Task.Exception;
                _retirement.TrySetResult(true);
            }
        }
        if (start) _ = Task.Run(RetireCoreAsync);
        return result;
    }

    private async Task RetireCoreAsync()
    {
        Exception? failure = null;
        GoZoneBackendOwner? owner = null;
        Character? character = null;
        try
        {
            // Even a failed admission completes its owner-drain attempt before
            // publishing Admission. Never race a pending BEGIN with deletion.
            try { await _admission.Task.ConfigureAwait(false); } catch { }
            GoWorldDirectLifeHandle life;
            bool alreadySafe;
            lock (_gate) { owner = _owner!; character = _character!; life = _life; alreadySafe = _safeToCleanup; }
            if (!alreadySafe)
            {
                if (life.Token == 0) throw new GoPrivateActorClosedException("Player has no admitted life to retire");
                var receipt = await owner.RetirePlayerAsync(_ticket, character, life).ConfigureAwait(false);
                if (!receipt.Retired || receipt.Life != life || receipt.Mode != GoActorBridgeRetireMode.ReplicaOnly)
                    throw new GoActorProtocolException("Player retirement receipt changed its exact life");
            }
            lock (_gate) _safeToCleanup = true;
        }
        catch (Exception error)
        {
            try
            {
                if (owner == null) throw new InvalidOperationException("Player retirement lost its owner");
                await CloseAndDrainAsync(owner).ConfigureAwait(false);
                // This means safe local cleanup after owner closure, NOT a
                // successful RETIRE receipt or erased canonical dependencies.
                lock (_gate) _safeToCleanup = true;
            }
            catch (Exception cleanupError)
            {
                failure = new AggregateException("Player retirement and owner cleanup failed", error, cleanupError);
            }
        }
        finally { owner = null; character = null; }
        if (failure == null) _retirement!.TrySetResult(true);
        else { _retirement!.TrySetException(failure); _ = _retirement.Task.Exception; }
    }

    private static async Task CloseAndDrainAsync(GoZoneBackendOwner? owner)
    {
        try
        {
            owner!.Revoke("Player backend session could not preserve exact membership");
            await owner.DrainAsync().ConfigureAwait(false);
            if (!owner.Summary.Closed) throw new InvalidOperationException("Player backend owner did not close after drain");
        }
        finally { owner = null; }
    }

    public Task DispatchCleanupAsync(Action cleanup)
    {
        ArgumentNullException.ThrowIfNull(cleanup);
        Task result;
        lock (_gate)
        {
            if (_released) throw new ObjectDisposedException(nameof(GoZoneBackendPlayerSession));
            if (!_safeToCleanup || _retirement?.Task.IsCompletedSuccessfully != true)
                throw new InvalidOperationException("Player cleanup requires successfully joined retirement or owner closure");
            if (_cleanup != null) return _cleanup.Task;
            _cleanup = new(TaskCreationOptions.RunContinuationsAsynchronously);
            result = _cleanup.Task;
        }
        _ = Task.Run(() => CleanupAsync(cleanup));
        return result;
    }

    private async Task CleanupAsync(Action? cleanup)
    {
        Exception? failure = null;
        GoZoneBackendOwner? owner = null;
        GoZoneBackendReservation? reservation = null;
        Character? character = null;
        GameConnection? connection = null;
        try
        {
            bool spawned;
            lock (_gate) { owner = _owner!; reservation = _reservation!; character = _character!; connection = _connection!; spawned = _spawned; }
            await reservation.DispatchWorld(() =>
            {
                ValidateIdentity(connection, character, reservation.World, _ticket.Mapping.SpatialZoneId, spawned);
                cleanup!();
            }).ConfigureAwait(false);
            lock (_gate) _cleanupSucceeded = true;
        }
        catch (Exception error)
        {
            failure = error;
            // Dispatch has completed/faulted: never wait for owner teardown
            // inside the canonical cleanup Action or under a World gate.
            // A partially executed original logout is not retried or marked
            // successful even if closing the replica itself succeeds.
            try
            {
                if (owner == null) throw new InvalidOperationException("Player cleanup lost its owner");
                await CloseAndDrainAsync(owner).ConfigureAwait(false);
            }
            catch (Exception cleanupError)
            { failure = new AggregateException("Player canonical cleanup and owner cleanup failed", error, cleanupError); }
        }
        finally { cleanup = null; owner = null; reservation = null; character = null; connection = null; }
        if (failure == null) _cleanup!.TrySetResult(true);
        else { _cleanup!.TrySetException(failure); _ = _cleanup.Task.Exception; }
    }

    private static void ValidateIdentity(GameConnection connection, Character character, WorldInstance world, uint zone, bool indexed)
    {
        var current = world.GetBaseUnit(character.ObjId);
        if (!ReferenceEquals(connection.ActiveChar, character) || !ReferenceEquals(character.Connection, connection) ||
            !ReferenceEquals(character.ParentWorld, world) || world.IsDisposed || character.Transform.InstanceId != world.Id ||
            character.Transform.ZoneId != zone ||
            (indexed ? !ReferenceEquals(current, character) : current != null && !ReferenceEquals(current, character)))
            throw new GoActorProtocolException("Player connection or canonical World reference changed before dispatch");
    }

    public void Release()
    {
        GoZoneBackendReservation reservation;
        lock (_gate)
        {
            if (_released || _releasing) return;
            // A preparation that lost its connection publication CAS has never
            // emitted BEGIN or acquired canonical cleanup ownership. Its caller
            // may discard it after joining the no-Spawn retirement. Published,
            // spawned sessions still require successful original Game cleanup.
            var unspawned = !_spawned && _safeToCleanup && _retirement?.Task.IsCompletedSuccessfully == true && _cleanup == null;
            if (!unspawned && (!_cleanupSucceeded || _cleanup?.Task.IsCompletedSuccessfully != true))
                throw new InvalidOperationException("Player references must remain until exact cleanup succeeds");
            reservation = _reservation ?? throw new InvalidOperationException("Player session lost its counted reservation");
            _releasing = true;
        }
        // No Registry gate is entered while holding the session gate. Prepare
        // constructs sessions under Registry's gate but never takes this gate.
        try { reservation.Registry.ReleasePlayerSession(reservation); }
        catch { lock (_gate) _releasing = false; throw; }
        lock (_gate)
        {
            _released = true;
            _releasing = false;
            _connection = null; _character = null; _owner = null; _reservation = null;
        }
    }
}
