#nullable enable
using System.Net;
using System.Text.Json;
using AAEmu.Commons.Network.Core;
using AAEmu.Game;
using AAEmu.Game.Core.Managers.World;
using AAEmu.Game.Core.Network.Connections;
using AAEmu.Game.Models.Game.World;
using AAEmu.Game.Models.Game.Char;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Zone;
using AAEmu.World.Models;

namespace AAEmu.World.Core.Relay.GoActors;

public readonly record struct GoZoneBackendHostBirth(uint ObjId, GoWorldDirectLifeHandle Life, JsonElement ActorRef);

// One explicitly selected cold Main0 backend. This host owns transport/process
// resources, never the World, its durable Characters or a second actor store.
public sealed class GoZoneBackendHost : IAsyncDisposable
{
    private readonly object _gate = new();
    private readonly GoZoneBackendHostConfig _config;
    private readonly Func<Action, Task>? _providedDispatcher;
    private readonly Action<JsonElement>? _eventObserver;
    private readonly Action<object>? _controlObserver;
    private readonly Func<GameConnection, Character, IGameCharacterBackendSession> _factory;
    private Func<GameConnection, Character, IGameCharacterBackendSession>? _priorFactory;
    private Func<Action, Task>? _dispatch;
    private WorldInstance? _world;
    private Server? _normal;
    private GoPrivateActorNetwork? _actor;
    private Task? _startTask, _stopTask, _workerMonitor;
    private Task<GoZoneBackendHostBirth>? _birthTask;
    private Exception? _workerFailure;
    private bool _started, _stopping, _stopped, _factoryInstalled;

    public GoZoneBackendHost(GoZoneBackendHostConfig config, Func<Action, Task>? dispatcher = null,
        Action<JsonElement>? eventObserver = null, Action<object>? controlObserver = null)
    {
        ArgumentNullException.ThrowIfNull(config);
        _config = config; _providedDispatcher = dispatcher;
        _eventObserver = eventObserver; _controlObserver = controlObserver;
        _factory = PreparePlayer;
    }

    public GoZoneBackendRegistry Registry { get; private set; } = null!;
    public GoPrivateActorDirectory Directory { get; private set; } = null!;
    public GoZoneBackendOwner Owner { get; private set; } = null!;
    public GoZoneBackendReservation Reservation { get; private set; } = null!;
    public GoZoneWorldCaptureSchedule CaptureSchedule { get; private set; } = null!;
    public GoZoneWorkerProcess Worker { get; private set; } = null!;
    public GoZoneBackendHostPlan Plan { get; private set; } = null!;
    public bool IsStarted { get { lock (_gate) return _started; } }
    public bool IsStopped { get { lock (_gate) return _stopped; } }

    public Task StartAsync(WorldInstance exactMain0, CancellationToken ct = default)
    {
        ArgumentNullException.ThrowIfNull(exactMain0);
        if (WorldMutationGate.IsAnyEnteredByCurrentThread) throw new InvalidOperationException("Backend startup must run outside World mutation gates");
        TaskCompletionSource completion;
        lock (_gate)
        {
            if (_startTask != null)
            {
                if (!ReferenceEquals(_world, exactMain0)) throw new InvalidOperationException("Host start World changed");
                return _startTask;
            }
            if (_stopping || _stopped) throw new InvalidOperationException("Host already stopping/stopped");
            completion = new(TaskCreationOptions.RunContinuationsAsynchronously);
            _world = exactMain0; _startTask = completion.Task;
        }
        _ = StartAndCompleteAsync(exactMain0, ct, completion);
        return completion.Task;
    }

    private async Task StartAndCompleteAsync(WorldInstance world, CancellationToken ct, TaskCompletionSource completion)
    {
        try
        {
            // No listeners, registry, process or hooks before complete local validation.
            Plan = _config.ReadPlan();
            ct.ThrowIfCancellationRequested();
            VerifyWorld(world);
            _dispatch = _providedDispatcher ?? (action => WorldMutationGate.Dispatch(world, action));
            Registry = new(ZoneSession.Instance);
            Reservation = Registry.Reserve(Plan.Key, world, Plan.Mapping, _dispatch,
                new(Capacity: Plan.Capacity, MaxRows: 8));
            var endpoint = new GoActorEndpoint(checked((int)Plan.Mapping.SpatialZoneId), Plan.Mapping.RuntimeWorldId);
            Directory = new([endpoint], _config.ActorEpoch, GoActorProfile.SceneV6);
            var normalHandler = new GoZoneBackendProtocolHandler(Registry, (_, key) =>
                key == Plan.Key ? Reservation : throw new InvalidOperationException("Unprovisioned backend key"));
            _normal = normalHandler.CreateServer(Plan.NormalDialEndpoint.Address, _config.NormalListenPort);
            _actor = new(Plan.ActorDialEndpoint.Address, _config.ActorListenPort, Directory, new() {
                ActorCapacity = Plan.Capacity, PersistentSendQueue = true, HelloTimeout = TimeSpan.FromSeconds(5),
                ReceiptTimeout = TimeSpan.FromSeconds(5), ActionTimeout = TimeSpan.FromSeconds(5) });
            if (!_normal.Start()) throw new IOException("Backend normal listener did not start");
            _actor.Start();
            Worker = new(_config.WorkerExecutable, _config.WorkerSha256, _config.RuntimeConfigPath, 0, _eventObserver);
            Worker.Start();
            _workerMonitor = ObserveWorkerAsync();
            using var startup = CancellationTokenSource.CreateLinkedTokenSource(ct);
            startup.CancelAfter(_config.StartupTimeoutMilliseconds);
            ZoneConnection? normal;
            while ((normal = ZoneSession.Instance.GetJoinedByZoneInstance(Plan.Key.OwnerZoneId, Plan.Key.JoinInstanceId)) == null)
            {
                ThrowWorkerFailure();
                await Task.Delay(5, startup.Token).ConfigureAwait(false);
            }
            var assignment = await Directory.WaitForAssignmentAsync(endpoint).WaitAsync(startup.Token).ConfigureAwait(false);
            Owner = Registry.Bind(Reservation, normal, Directory, assignment);
            await SendControlAsync(Owner.Ticket.Activation, startup.Token).ConfigureAwait(false);
            await Worker.WaitForEventAsync("owner_activated", Plan.Key.JoinInstanceId, startup.Token).ConfigureAwait(false);
            await Worker.WaitForEventAsync("bootstrap", Plan.Key.JoinInstanceId, startup.Token,
                e => e.GetProperty("summary").GetProperty("Bootstrap").GetProperty("complete").GetBoolean()).ConfigureAwait(false);
            startup.Token.ThrowIfCancellationRequested();
            ThrowWorkerFailure();
            await DispatchAsync(() =>
            {
                VerifyWorld(world);
                lock (_gate)
                {
                    if (_stopping || _workerFailure != null) throw new InvalidOperationException("Host stopped during startup");
                    _priorFactory = WorldIntegration.PreparePlayerBackendSession;
                    WorldIntegration.PreparePlayerBackendSession = _factory;
                    _factoryInstalled = true;
                }
            }).ConfigureAwait(false);
            CaptureSchedule = Owner.StartCaptureSchedule(Owner.Ticket, new(
                TimeSpan.FromMilliseconds(_config.CapturePeriodMilliseconds), _config.MaxActorsPerPump,
                TimeSpan.FromMilliseconds(_config.CaptureTimeoutMilliseconds)));
            lock (_gate)
            {
                if (_stopping || _workerFailure != null) throw new InvalidOperationException("Host stopped during startup");
                _started = true;
            }
            completion.TrySetResult();
        }
        catch (Exception failure)
        {
            lock (_gate) { _started = false; _stopping = true; }
            // Cancellation of the caller cannot abandon a partially created backend.
            try
            {
                await StopResourcesAsync().ConfigureAwait(false);
            }
            catch (Exception cleanupFailure) { failure = new AggregateException("Backend startup and cleanup failed", failure, cleanupFailure); }
            completion.TrySetException(failure);
        }
    }

    private void VerifyWorld(WorldInstance world)
    {
        if (world.IsDisposed || world.Id != 0 || world.MutationGate == null || world.Template.Id != 0 || world.Template.Name != "main_world" ||
            !ReferenceEquals(WorldManager.Instance.MainWorld, world) || !ReferenceEquals(WorldManager.Instance.GetWorld(0), world) ||
            !world.Template.XmlWorldZones.ContainsKey(Plan.Mapping.SpatialZoneId))
            throw new InvalidOperationException("Backend host requires the exact indexed cold-gated original Main0");
        WorldIntegration.ValidateGoZoneBackendMappingLab(world, Plan.Mapping.OwnerZoneId, Plan.Mapping.JoinInstanceId,
            Plan.Mapping.RuntimeWorldId, Plan.Mapping.TransformInstanceId, Plan.Mapping.SpatialZoneId, Plan.Mapping.WorldSpawnRouteInstanceId);
    }

    private Task DispatchAsync(Action action) => _dispatch!(() => WorldMutationGate.Run(_world, action));

    private IGameCharacterBackendSession PreparePlayer(GameConnection connection, Character character)
    {
        var world = character.ParentWorld;
        if (!(character.Transform.ZoneId == Plan.Mapping.SpatialZoneId &&
              (world?.Id ?? character.Transform.InstanceId) == Plan.Mapping.RuntimeWorldId) &&
            !Registry.IsRuntimeScopeFenced(character.Transform.ZoneId, world?.Id ?? character.Transform.InstanceId))
            return _priorFactory?.Invoke(connection, character)!; // Existing Game API uses null for an unselected Native scope.
        if (!ReferenceEquals(world, _world)) throw new GoActorProtocolException("Backend Player World changed");
        IGameCharacterBackendSession? session = null;
        // World -> host -> registry. Holding the host gate until the counted
        // claim closes the race with Stop's count preflight; never acquire a
        // World gate for the first time while holding the host gate.
        WorldMutationGate.Run(world, () =>
        {
            lock (_gate)
            {
                if (!_started || _stopping || _workerFailure != null)
                    throw new GoPrivateActorClosedException("Backend host no longer admits Players");
                session = Registry.PreparePlayerSession(connection, character)
                    ?? throw new GoActorProtocolException("Fenced Player unexpectedly selected Native");
            }
        });
        return session!;
    }

    public Task<GoZoneBackendHostBirth> RequestInitialNpcAsync(int slot, CancellationToken ct = default)
    {
        if (WorldMutationGate.IsAnyEnteredByCurrentThread) throw new InvalidOperationException("Backend birth control must run outside World mutation gates");
        ct.ThrowIfCancellationRequested();
        TaskCompletionSource<GoZoneBackendHostBirth> completion;
        lock (_gate)
        {
            if (!_started || _stopping || _stopped || _workerFailure != null) throw new InvalidOperationException("Backend host is not active");
            if (slot != 0 || slot >= Plan.InitialNpcSlots) throw new ArgumentOutOfRangeException(nameof(slot));
            if (_birthTask != null) return _birthTask;
            completion = new(TaskCreationOptions.RunContinuationsAsynchronously); _birthTask = completion.Task;
        }
        _ = BirthAndCompleteAsync(slot, ct, completion);
        return completion.Task;
    }

    private async Task BirthAndCompleteAsync(int slot, CancellationToken ct, TaskCompletionSource<GoZoneBackendHostBirth> completion)
    {
        try
        {
            using var timeout = CancellationTokenSource.CreateLinkedTokenSource(ct);
            timeout.CancelAfter(_config.StartupTimeoutMilliseconds);
            var command = JsonSerializer.SerializeToElement(Owner.Ticket.Activation).EnumerateObject()
                .ToDictionary(p => p.Name, p => (object?)p.Value.Clone());
            command["command"] = "request_birth"; command["slot"] = slot;
            await SendControlAsync(command, timeout.Token).ConfigureAwait(false);
            var receipt = await Worker.WaitForEventAsync("birth_committed", Plan.Key.JoinInstanceId, timeout.Token).ConfigureAwait(false);
            var actorRef = receipt.GetProperty("actor").GetProperty("Actor").GetProperty("Ref").Clone();
            var id = actorRef.GetProperty("ID").GetUInt32();
            GoZoneBackendHostBirth? birth = null;
            // The Go event proves its commit, not completion of the return ACK
            // and World publication. Owner.SpawnAsync must still register both
            // actor/source on the World dispatcher before publishing birth.Live.
            // Wait only for that publication; every success guard stays exact.
            while (!birth.HasValue)
            {
                timeout.Token.ThrowIfCancellationRequested();
                ThrowWorkerFailure();
                await DispatchAsync(() =>
                {
                    lock (_gate) if (!_started || _stopping || _workerFailure != null) throw new InvalidOperationException("Backend closed during birth");
                    if (!Owner.TryGetNpc(id, out var npc, out var life)) return;
                    if (life.Assignment != Owner.Ticket.ActorAssignment ||
                        life.Kind != GoActorKind.Npc || actorRef.GetProperty("Epoch").GetUInt64() != life.Assignment.Epoch ||
                        actorRef.GetProperty("WorldToken").GetUInt64() != life.Token || actorRef.GetProperty("Kind").GetByte() != (byte)life.Kind ||
                        actorRef.GetProperty("ZoneID").GetInt32() != life.Assignment.Endpoint.ZoneId ||
                        actorRef.GetProperty("InstanceID").GetUInt32() != life.Assignment.Endpoint.InstanceId ||
                        !Directory.TryGetLive(life.Assignment.Endpoint, id, out var live) || live.Token != life.Token ||
                        live.Assignment != life.Assignment || live.SnapshotSha256 != life.SnapshotSha256 ||
                        !ReferenceEquals(npc.ParentWorld, _world) || !ReferenceEquals(_world!.GetBaseUnit(id), npc))
                        throw new InvalidOperationException("Birth receipt does not identify the exact current World NPC");
                    birth = new(id, life, actorRef);
                }).ConfigureAwait(false);
                if (!birth.HasValue)
                {
                    var state = Owner.Summary;
                    if (state.Revoking || state.Closed) throw new GoPrivateActorClosedException("Backend closed before World birth publication");
                    await Task.Delay(5, timeout.Token).ConfigureAwait(false);
                }
            }
            timeout.Token.ThrowIfCancellationRequested();
            completion.TrySetResult(birth.Value);
        }
        catch (Exception failure)
        {
            // A sent birth cannot be rolled back by merely cancelling its waiter.
            try { Owner.Revoke("Initial backend birth failed"); }
            catch (Exception cleanupFailure) { failure = new AggregateException("Initial backend birth and revocation failed", failure, cleanupFailure); }
            completion.TrySetException(failure);
        }
    }

    private async Task SendControlAsync(object command, CancellationToken ct)
    {
        _controlObserver?.Invoke(command);
        await Worker.SendControlAsync(command, ct).ConfigureAwait(false);
    }

    private void ThrowWorkerFailure()
    {
        lock (_gate)
        {
            if (_workerFailure != null) throw new InvalidOperationException("Backend worker exited unexpectedly", _workerFailure);
            if (Worker.HasExited) throw new InvalidOperationException("Backend worker exited before startup completed");
        }
    }

    private async Task ObserveWorkerAsync()
    {
        Exception? failure = null;
        try { await Worker.Completion.ConfigureAwait(false); }
        catch (Exception error) { failure = error; }
        lock (_gate)
        {
            if (_stopping) return;
            _workerFailure = failure ?? new IOException("Backend worker exited unexpectedly");
            _started = false;
        }
        var failures = new List<Exception>();
        void Attempt(Action action)
        {
            try { action(); }
            catch (Exception error) { failures.Add(error); }
        }
        Attempt(() => CaptureSchedule?.Stop());
        Attempt(() => Owner?.Revoke("Backend worker exited unexpectedly"));
        // Snapshot references only for this synchronous close operation. The
        // connection owns canonical logout; no fallback or automatic restart.
        var closing = new List<GameConnection>();
        try
        {
            await DispatchAsync(() =>
            {
                foreach (var connection in GameConnectionTable.Instance.GetConnections())
                {
                    var character = connection.ActiveChar;
                    if (character == null || !ReferenceEquals(character.ParentWorld, _world) ||
                        character.Transform.ZoneId != Plan.Mapping.SpatialZoneId || connection.BackendSession is not { } session)
                        continue;
                    try { if (ReferenceEquals(session.Character, character)) closing.Add(connection); }
                    catch (ObjectDisposedException) { } // A concurrently released session owns no live Character lease.
                }
            }).ConfigureAwait(false);
        }
        catch (Exception error) { failures.Add(error); }
        try
        {
            foreach (var connection in closing) Attempt(connection.Shutdown);
        }
        finally
        {
            closing.Clear();
            if (failures.Count != 0)
                lock (_gate) _workerFailure = new AggregateException("Worker exit and backend close failures", failures.Prepend(_workerFailure!));
        }
    }

    public Task StopAsync(CancellationToken ct = default)
    {
        if (WorldMutationGate.IsAnyEnteredByCurrentThread) throw new InvalidOperationException("Backend stop must run outside World mutation gates");
        TaskCompletionSource completion;
        Task? start;
        lock (_gate)
        {
            // Preflight is deliberately retryable after normal Player EOF.
            if (Registry != null && Registry.PlayerSessionCount != 0)
                throw new InvalidOperationException("Backend host retains active Player session leases");
            if (_stopTask != null) return WaitForStopAsync(_stopTask, ct);
            if (_stopped) return Task.CompletedTask;
            completion = new(TaskCreationOptions.RunContinuationsAsynchronously);
            _stopTask = completion.Task; _stopping = true; _started = false; start = _startTask;
        }
        _ = StopAndCompleteAsync(start, completion);
        return WaitForStopAsync(completion.Task, ct);
    }

    private Task WaitForStopAsync(Task stop, CancellationToken ct) =>
        stop.WaitAsync(TimeSpan.FromMilliseconds(_config.StopTimeoutMilliseconds), ct);

    private async Task StopAndCompleteAsync(Task? start, TaskCompletionSource completion)
    {
        try
        {
            if (start != null) { try { await start.ConfigureAwait(false); } catch { } }
            await StopResourcesAsync().ConfigureAwait(false);
            completion.TrySetResult();
        }
        catch (Exception failure)
        {
            lock (_gate) if (ReferenceEquals(_stopTask, completion.Task)) _stopTask = null;
            completion.TrySetException(failure);
        }
    }

    private async Task StopResourcesAsync()
    {
        if (Registry != null && Registry.PlayerSessionCount != 0)
            throw new InvalidOperationException("Backend host retains active Player session leases");
        // Faults are retained; unsafe World cleanup never detaches its fence or factory.
        var failures = new List<Exception>();
        if (CaptureSchedule != null)
        {
            CaptureSchedule.Stop();
            try { await CaptureSchedule.DisposeAsync().ConfigureAwait(false); }
            catch (Exception error) { failures.Add(error); }
        }
        if (Worker != null)
        {
            try { await Worker.StopAsync(CancellationToken.None).ConfigureAwait(false); }
            catch (Exception error) { failures.Add(error); }
        }
        if (Owner != null)
        {
            try { Owner.Revoke("Backend host stopped"); }
            catch (Exception error) { failures.Add(error); }
            try { await Owner.DrainAsync().ConfigureAwait(false); }
            catch (Exception error) { failures.Add(error); }
        }
        if (_birthTask != null)
        {
            // Revoke/worker stop above wakes any pending receipt. Do not leave
            // even the initial control/World validation operation unjoined.
            try { await _birthTask.ConfigureAwait(false); }
            catch { } // The birth caller retains its original failure.
        }
        // Never detach a registry while its actor/process cleanup is quarantined.
        if (Worker != null && !Worker.HasExited)
            throw new AggregateException("Backend worker has not joined", failures.Append(new InvalidOperationException("Worker is still alive")));
        if (Owner != null && !Owner.Summary.Closed)
        {
            if (failures.Count == 0) failures.Add(new InvalidOperationException("Owner not closed"));
            throw new AggregateException("Backend host cleanup remains quarantined", failures);
        }
        if (failures.Count != 0) throw new AggregateException("Backend host cleanup remains fenced", failures);
        try { _normal?.Stop(); } catch (Exception error) { failures.Add(error); }
        try { _actor?.Dispose(); } catch (Exception error) { failures.Add(error); }
        try { _normal?.Dispose(); } catch (Exception error) { failures.Add(error); }
        if (Worker != null)
        {
            try { await Worker.DisposeAsync().ConfigureAwait(false); }
            catch (Exception error) { failures.Add(error); }
        }
        if (_workerMonitor != null)
        {
            try { await _workerMonitor.ConfigureAwait(false); }
            catch (Exception error) { failures.Add(error); }
        }
        if (failures.Count != 0) throw new AggregateException("Backend host resources did not close cleanly", failures);
        // The host can retain its fence after every fallible resource close.
        // Check exact factory ownership before detaching that fence as well.
        if (_factoryInstalled)
            await DispatchAsync(() =>
            {
                if (!ReferenceEquals(WorldIntegration.PreparePlayerBackendSession, _factory))
                    throw new InvalidOperationException("Backend factory was replaced before registry detach");
            }).ConfigureAwait(false);
        if (Registry != null)
            await Registry.DisposeAsync().ConfigureAwait(false);
        if (_factoryInstalled)
        {
            await DispatchAsync(() =>
            {
                if (!ReferenceEquals(WorldIntegration.PreparePlayerBackendSession, _factory))
                    throw new InvalidOperationException("Backend factory was replaced before safe host disposal");
                WorldIntegration.PreparePlayerBackendSession = _priorFactory;
                _factoryInstalled = false; _priorFactory = null;
            }).ConfigureAwait(false);
        }
        lock (_gate) { _started = false; _stopped = true; }
    }

    public ValueTask DisposeAsync() => new(StopAsync());
}
