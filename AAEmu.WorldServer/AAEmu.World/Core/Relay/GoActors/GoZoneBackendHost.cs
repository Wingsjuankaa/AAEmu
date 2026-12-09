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

// Explicit cold Main0 owners share one process, registry and transport pair. This host owns transport/process
// resources, never the World, its durable Characters or a second actor store.
public sealed partial class GoZoneBackendHost : IAsyncDisposable
{
    private sealed class BirthRequest
    {
        internal readonly TaskCompletionSource<GoZoneBackendHostBirth> Completion = new(TaskCreationOptions.RunContinuationsAsynchronously);
        internal readonly TaskCompletionSource Finished = new(TaskCreationOptions.RunContinuationsAsynchronously);
        internal GoZoneBackendHostBirth? Published, Predecessor;
        internal BirthRequest? PreviousOperation;
        internal bool Automatic;
        internal TaskCompletionSource<JsonElement>? ObservedReceipt;
        internal Task? ForcedWorldRetirement;
    }
    private readonly GoZoneBackendHost _resourceRoot;
    private IReadOnlyList<GoZoneBackendHost> _zoneHosts;
    private readonly Dictionary<GoZoneBackendKey, GoZoneBackendHost> _zonesByKey = [];
    private readonly Dictionary<uint, GoZoneBackendHost> _zonesBySpatial = [];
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
    private readonly Dictionary<int, BirthRequest> _birthTasks = [];
    private readonly SemaphoreSlim _birthSerial = new(1, 1);
    private readonly CancellationTokenSource _birthStop = new();
    private Exception? _workerFailure;
    private bool _started, _stopping, _stopped, _factoryInstalled;

    public GoZoneBackendHost(GoZoneBackendHostConfig config, Func<Action, Task>? dispatcher = null,
        Action<JsonElement>? eventObserver = null, Action<object>? controlObserver = null)
    {
        ArgumentNullException.ThrowIfNull(config);
        _config = config; _providedDispatcher = dispatcher;
        _resourceRoot = this; _zoneHosts = Array.AsReadOnly(new[] { this });
        _eventObserver = eventObserver; _controlObserver = controlObserver;
        _factory = PreparePlayer;
        _corpseHandler = HandleNpcCorpse;
        _fullRetirementObserver = HandleFullWorldRetirementReservation;
    }

    // Per-zone controllers share these process resources. Only the root may
    // Start/Stop/Dispose them. Each controller retains its own exact owner,
    // birth operations and capture schedule; no mutable current-owner selector.
    private GoZoneBackendHost(GoZoneBackendHost root, GoZoneBackendHostPlan plan) : this(root._config,
        controlObserver: root._controlObserver)
    {
        _resourceRoot = root; Plan = plan; _world = root._world; _dispatch = root._dispatch;
        Registry = root.Registry; Directory = root.Directory;
    }
    public IReadOnlyList<GoZoneBackendHost> ZoneHosts => _resourceRoot._zoneHosts;
    public GoZoneBackendHost ForZone(uint spatialZoneId) => _resourceRoot._zonesBySpatial.TryGetValue(spatialZoneId, out var zone)
        ? zone : throw new ArgumentOutOfRangeException(nameof(spatialZoneId));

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
        if (!ReferenceEquals(_resourceRoot, this)) throw new InvalidOperationException("Only the root owns shared backend startup");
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
            var plans = _config.ReadPlans();
            Plan = plans[0];
            ct.ThrowIfCancellationRequested();
            foreach (var plan in plans) VerifyWorld(world, plan);
            _dispatch = _providedDispatcher ?? (action => WorldMutationGate.Dispatch(world, action));
            Registry = new(ZoneSession.Instance);
            Directory = new(plans.Select(p => new GoActorEndpoint(checked((int)p.Mapping.SpatialZoneId), p.Mapping.RuntimeWorldId)),
                _config.ActorEpoch, GoActorProfile.SceneV6);
            var hosts = new List<GoZoneBackendHost>(plans.Count) { this };
            hosts.AddRange(plans.Skip(1).Select(plan => new GoZoneBackendHost(this, plan)));
            _zoneHosts = hosts.AsReadOnly();
            foreach (var zone in _zoneHosts)
            {
                _zonesByKey.Add(zone.Plan.Key, zone); _zonesBySpatial.Add(zone.Plan.Mapping.SpatialZoneId, zone);
                zone.Reservation = Registry.Reserve(zone.Plan.Key, world, zone.Plan.Mapping, _dispatch,
                    new(Capacity: zone.Plan.Capacity, MaxRows: 8, CorpseCapacity: zone.Plan.CorpseCapacity));
            }
            var normalHandler = new GoZoneBackendProtocolHandler(Registry, (_, key) =>
                _zonesByKey.TryGetValue(key, out var zone) ? zone.Reservation : throw new InvalidOperationException("Unprovisioned backend key"));
            _normal = normalHandler.CreateServer(Plan.NormalDialEndpoint.Address, _config.NormalListenPort);
            _actor = new(Plan.ActorDialEndpoint.Address, _config.ActorListenPort, Directory, new() {
                ActorCapacity = plans.Max(p => p.Capacity), PersistentSendQueue = true, HelloTimeout = TimeSpan.FromSeconds(5),
                ReceiptTimeout = TimeSpan.FromSeconds(5), ActionTimeout = TimeSpan.FromSeconds(5) });
            if (!_normal.Start()) throw new IOException("Backend normal listener did not start");
            _actor.Start();
            Worker = new(_config.WorkerExecutable, _config.WorkerSha256, _config.RuntimeConfigPath, 0, ObserveWorkerEvent);
            foreach (var zone in _zoneHosts) zone.Worker = Worker;
            Worker.Start();
            _workerMonitor = ObserveWorkerAsync();
            using var startup = CancellationTokenSource.CreateLinkedTokenSource(ct);
            startup.CancelAfter(_config.StartupTimeoutMilliseconds);
            foreach (var zone in _zoneHosts)
            {
                ZoneConnection? normal;
                while ((normal = ZoneSession.Instance.GetJoinedByZoneInstance(zone.Plan.Key.OwnerZoneId, zone.Plan.Key.JoinInstanceId)) == null)
                {
                    ThrowWorkerFailure();
                    await Task.Delay(5, startup.Token).ConfigureAwait(false);
                }
                var endpoint = new GoActorEndpoint(checked((int)zone.Plan.Mapping.SpatialZoneId), zone.Plan.Mapping.RuntimeWorldId);
                var assignment = await Directory.WaitForAssignmentAsync(endpoint).WaitAsync(startup.Token).ConfigureAwait(false);
                zone.Owner = Registry.Bind(zone.Reservation, normal, Directory, assignment);
                await SendControlAsync(zone.Owner.Ticket.Activation, startup.Token).ConfigureAwait(false);
                await Worker.WaitForEventAsync("owner_activated", zone.Plan.Key.JoinInstanceId, startup.Token,
                    zone.MatchesZoneEvent).ConfigureAwait(false);
                await Worker.WaitForEventAsync("bootstrap", zone.Plan.Key.JoinInstanceId, startup.Token,
                    e => zone.MatchesZoneEvent(e) && e.GetProperty("summary").GetProperty("Bootstrap").GetProperty("complete").GetBoolean()).ConfigureAwait(false);
            }
            startup.Token.ThrowIfCancellationRequested();
            ThrowWorkerFailure();
            await DispatchAsync(() =>
            {
                foreach (var zone in _zoneHosts) VerifyWorld(world, zone.Plan);
                lock (_gate)
                {
                    if (_stopping || _workerFailure != null) throw new InvalidOperationException("Host stopped during startup");
                    _priorFactory = WorldIntegration.PreparePlayerBackendSession;
                    WorldIntegration.PreparePlayerBackendSession = _factory;
                    _factoryInstalled = true;
                    InstallCorpseHandlerLocked();
                }
            }).ConfigureAwait(false);
            foreach (var zone in _zoneHosts)
                zone.CaptureSchedule = zone.Owner.StartCaptureSchedule(zone.Owner.Ticket, new(
                    TimeSpan.FromMilliseconds(_config.CapturePeriodMilliseconds), _config.MaxActorsPerPump,
                    TimeSpan.FromMilliseconds(_config.CaptureTimeoutMilliseconds)));
            foreach (var zone in _zoneHosts)
                lock (zone._gate)
                {
                    if (zone._stopping || _workerFailure != null) throw new InvalidOperationException("Host stopped during startup");
                    zone._started = true;
                }
            completion.TrySetResult();
        }
        catch (Exception failure)
        {
            foreach (var zone in _zoneHosts) lock (zone._gate) { zone._started = false; zone._stopping = true; }
            // Cancellation of the caller cannot abandon a partially created backend.
            try
            {
                await StopResourcesAsync().ConfigureAwait(false);
            }
            catch (Exception cleanupFailure) { failure = new AggregateException("Backend startup and cleanup failed", failure, cleanupFailure); }
            completion.TrySetException(failure);
        }
    }

    private static void VerifyWorld(WorldInstance world, GoZoneBackendHostPlan plan)
    {
        if (world.IsDisposed || world.Id != 0 || world.MutationGate == null || world.Template.Id != 0 || world.Template.Name != "main_world" ||
            !ReferenceEquals(WorldManager.Instance.MainWorld, world) || !ReferenceEquals(WorldManager.Instance.GetWorld(0), world) ||
            !world.Template.XmlWorldZones.ContainsKey(plan.Mapping.SpatialZoneId))
            throw new InvalidOperationException("Backend host requires the exact indexed cold-gated original Main0");
        WorldIntegration.ValidateGoZoneBackendMappingLab(world, plan.Mapping.OwnerZoneId, plan.Mapping.JoinInstanceId,
            plan.Mapping.RuntimeWorldId, plan.Mapping.TransformInstanceId, plan.Mapping.SpatialZoneId, plan.Mapping.WorldSpawnRouteInstanceId);
    }

    private bool MatchesZoneEvent(JsonElement value) => value.TryGetProperty("owner_zone_id", out var owner) &&
        owner.GetUInt32() == Plan.Key.OwnerZoneId && value.GetProperty("normal_instance_id").GetUInt32() == Plan.Key.JoinInstanceId;

    private Task DispatchAsync(Action action) => _dispatch!(() => WorldMutationGate.Run(_world, action));

    private IGameCharacterBackendSession PreparePlayer(GameConnection connection, Character character)
    {
        var world = character.ParentWorld;
        if (!(_zonesBySpatial.ContainsKey(character.Transform.ZoneId) &&
              (world?.Id ?? character.Transform.InstanceId) == 0) &&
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
        BirthRequest request;
        lock (_gate)
        {
            if (!_started || _stopping || _stopped || _workerFailure != null) throw new InvalidOperationException("Backend host is not active");
            if (slot < 0 || slot >= Plan.InitialNpcSlots || slot >= Plan.InitialNpcSpawns.Count) throw new ArgumentOutOfRangeException(nameof(slot));
            if (_birthTasks.TryGetValue(slot, out var existing)) return existing.Completion.Task;
            request = new(); _birthTasks.Add(slot, request);
        }
        _ = BirthAndCompleteAsync(slot, ct, request);
        return request.Completion.Task;
    }

    // Explicit retirement is owned by Owner.RetireNpcAsync(ticket, exact Unit,
    // exact life). This method never discovers a Unit by ID in order to kill it.
    public Task<GoZoneBackendHostBirth> RecreateNpcAsync(int slot, GoZoneBackendHostBirth retired, CancellationToken ct = default)
    {
        if (WorldMutationGate.IsAnyEnteredByCurrentThread) throw new InvalidOperationException("Backend rebirth control must run outside World mutation gates");
        ct.ThrowIfCancellationRequested();
        BirthRequest request;
        lock (_gate)
        {
            if (!_started || _stopping || _stopped || _workerFailure != null) throw new GoPrivateActorClosedException("Backend host is not active");
            if (slot < 0 || slot >= Plan.InitialNpcSlots || !_birthTasks.TryGetValue(slot, out var previous))
                throw new ArgumentOutOfRangeException(nameof(slot));
            if (previous.Predecessor is { } replaced && replaced == retired) return previous.Completion.Task;
            if (previous.Published is not { } published || published != retired || retired.ObjId != retired.Life.ObjId ||
                retired.Life.Assignment != Owner.Ticket.ActorAssignment)
                throw new InvalidOperationException("Rebirth requires the exact last published slot/life receipt");
            // Stop sees the new operation before it can wait or send anything.
            // Joining it also joins its predecessor's actual Finished boundary.
            request = new() { Predecessor = retired, PreviousOperation = previous };
            _birthTasks[slot] = request;
        }
        _ = BirthAndCompleteAsync(slot, ct, request);
        return request.Completion.Task;
    }

    private async Task BirthAndCompleteAsync(int slot, CancellationToken ct, BirthRequest request)
    {
        // Event observers must return to the bounded stdout reader without
        // acquiring World or waiting for the subsequent birth event inline.
        if (request.Automatic) await Task.Yield();
        var completion = request.Completion;
        var entered = false;
        var sendAttempted = false;
        Exception? terminalFailure = null;
        var previous = request.PreviousOperation;
        request.PreviousOperation = null; // No chain of prior operation objects is retained per slot.
        try
        {
            // A successful public result can precede its finally by one turn.
            // Finish is unconditional; joining it makes replacement/Stop exact.
            if (previous != null) await previous.Finished.Task.ConfigureAwait(false);
            // Queueing is bounded by the configured slot count and the same
            // request deadline. One control birth runs through World Live
            // publication before another slot may consume its single pending.
            using var timeout = CancellationTokenSource.CreateLinkedTokenSource(ct, _birthStop.Token);
            timeout.CancelAfter(request.Automatic ? _config.AutomaticBirthTimeoutMilliseconds : _config.StartupTimeoutMilliseconds);
            if (!request.Automatic)
            {
                await _birthSerial.WaitAsync(timeout.Token).ConfigureAwait(false); entered = true;
            }
            lock (_gate)
                if (!_started || _stopping || _stopped || _workerFailure != null)
                    throw new GoPrivateActorClosedException("Backend stopped before queued birth control");
            if (Owner.Summary is { Revoking: true } or { Closed: true }) throw new GoPrivateActorClosedException("Backend owner no longer admits births");
            if (request.Predecessor is { } retired)
            {
                if (request.Automatic)
                {
                    // The native scheduler is already authorized by a completed
                    // Game death. Cancelling this observer cannot roll it back.
                    sendAttempted = true;
                    if (request.ForcedWorldRetirement is { } fullRetirement)
                    {
                        request.ForcedWorldRetirement = null;
                        await WaitForForcedWorldRetirementAsync(retired, fullRetirement, timeout.Token).ConfigureAwait(false);
                    }
                    else await WaitForOperationalCorpseAsync(slot, retired, timeout.Token).ConfigureAwait(false);
                }
                else
                {
                await Reservation.DispatchWorld(() =>
                {
                    lock (_gate)
                        if (!_started || _stopping || _stopped || _workerFailure != null)
                            throw new GoPrivateActorClosedException("Backend stopped before rebirth preflight");
                    var normal = Reservation.Normal;
                    if (Owner.Summary is { Revoking: true } or { Closed: true } ||
                        Owner.TryGetNpc(retired.ObjId, out _, out _) || _world!.GetBaseUnit(retired.ObjId) != null ||
                        Directory.TryGetLive(retired.Life.Assignment.Endpoint, retired.ObjId, out _) ||
                        normal == null || !Registry.IsCurrent(Reservation, normal) || normal.Units.TryGet(retired.ObjId, out _))
                        throw new InvalidOperationException("Rebirth requires completed exact World/Directory/normal retirement");
                }).ConfigureAwait(false);
                timeout.Token.ThrowIfCancellationRequested();
                }
            }
            var expected = Plan.InitialNpcSpawns[slot];
            var descriptorHash = expected.RequestSha256();
            if (!request.Automatic)
            {
                var command = JsonSerializer.SerializeToElement(Owner.Ticket.Activation).EnumerateObject()
                    .ToDictionary(p => p.Name, p => (object?)p.Value.Clone());
                command["command"] = "request_birth"; command["slot"] = slot;
                sendAttempted = true;
                await SendControlAsync(command, timeout.Token).ConfigureAwait(false);
            }
            var receipt = request.Automatic
                ? await request.ObservedReceipt!.Task.WaitAsync(timeout.Token).ConfigureAwait(false)
                : await Worker.WaitForEventAsync("birth_committed", Plan.Key.JoinInstanceId, timeout.Token,
                    value => MatchesBirthReceipt(value, slot, expected, descriptorHash, request.Predecessor)).ConfigureAwait(false);
            // The per-slot cache retains only the published identity, not actor JSON.
            lock (_gate) request.ObservedReceipt = null;
            var actor = receipt.GetProperty("actor").GetProperty("Actor");
            var actorRef = actor.GetProperty("Ref").Clone();
            var context = actor.GetProperty("Context");
            var id = actorRef.GetProperty("ID").GetUInt32();
            var snapshotHash = ReadBirthDigest(context.GetProperty("SnapshotSHA256"));
            if (id is 0 or > 0xffffff || actor.GetProperty("NPC").GetProperty("TemplateID").GetUInt32() != expected.TemplateId ||
                context.GetProperty("Operation").GetUInt16() != (ushort)GoActorOperation.Begin || context.GetProperty("Revision").GetUInt64() != 1 ||
                context.GetProperty("ID").GetUInt32() != id || context.GetProperty("Kind").GetByte() != (byte)GoActorKind.Npc ||
                context.GetProperty("Epoch").GetUInt64() != Owner.Ticket.ActorAssignment.Epoch ||
                context.GetProperty("Token").GetUInt64() != actorRef.GetProperty("WorldToken").GetUInt64() ||
                actorRef.GetProperty("Generation").GetUInt64() is 0 or > long.MaxValue ||
                actorRef.GetProperty("LocalSession").GetUInt64() is 0 or > long.MaxValue)
                throw new GoActorProtocolException("Birth receipt context/descriptor identity disagreement");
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
                    lock (_gate) if (!_started || _stopping || _workerFailure != null) throw new GoPrivateActorClosedException("Backend closed during birth");
                    if (!Owner.TryGetNpc(id, out var npc, out var life)) return;
                    if (life.Assignment != Owner.Ticket.ActorAssignment ||
                        life.SnapshotSha256 != snapshotHash || npc.TemplateId != expected.TemplateId ||
                        life.Kind != GoActorKind.Npc || actorRef.GetProperty("Epoch").GetUInt64() != life.Assignment.Epoch ||
                        actorRef.GetProperty("WorldToken").GetUInt64() != life.Token || actorRef.GetProperty("Kind").GetByte() != (byte)life.Kind ||
                        actorRef.GetProperty("ZoneID").GetInt32() != life.Assignment.Endpoint.ZoneId ||
                        actorRef.GetProperty("InstanceID").GetUInt32() != life.Assignment.Endpoint.InstanceId ||
                        !Directory.TryGetLive(life.Assignment.Endpoint, id, out var live) || live.Token != life.Token ||
                        live.Assignment != life.Assignment || live.SnapshotSha256 != life.SnapshotSha256 ||
                        !ReferenceEquals(npc.ParentWorld, _world) || !ReferenceEquals(_world!.GetBaseUnit(id), npc))
                        throw new InvalidOperationException("Birth receipt does not identify the exact current World NPC");
                    var normal = Reservation.Normal;
                    if (normal == null || !Registry.IsCurrent(Reservation, normal) || !normal.Units.TryGet(id, out var raw) ||
                        raw == null || raw.Length != 78 || GoActorDigest.Hash(raw) != descriptorHash)
                        throw new GoActorProtocolException("Birth receipt does not match the exact World-registered spawn descriptor");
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
            lock (_gate)
            {
                if (!_started || _stopping || _workerFailure != null) throw new GoPrivateActorClosedException("Backend stopped before birth result publication");
                if (_birthTasks.Any(item => item.Key != slot && item.Value.Published is { } other && other.Life == birth.Value.Life))
                    throw new GoActorProtocolException("One World NPC life cannot satisfy two configured slots");
                request.Published = birth.Value;
                completion.TrySetResult(birth.Value);
            }
        }
        catch (Exception failure)
        {
            // A sent control or native-scheduled birth cannot be rolled back by
            // merely cancelling its observer.
            bool expectedHostStop;
            lock (_gate)
                expectedHostStop = _stopping && _workerFailure == null &&
                    ((failure is OperationCanceledException && _birthStop.IsCancellationRequested) ||
                     failure is GoPrivateActorClosedException);
            // Stop owns Worker.Stop -> Owner.Revoke/Drain. Revoking here for
            // its expected cancellation would close the actor socket before
            // SIGTERM and turn a graceful worker shutdown into transport EOF.
            // Protocol/identity/IO errors and cancellation outside Stop remain
            // fatal; every operation still publishes its original failure and
            // Finished boundary for the caller and Stop to observe/join.
            if (sendAttempted && !expectedHostStop)
                try { Owner.Revoke("Initial backend birth failed"); }
                catch (Exception cleanupFailure) { failure = new AggregateException("Initial backend birth and revocation failed", failure, cleanupFailure); }
            terminalFailure = failure;
        }
        finally
        {
            try { if (entered) _birthSerial.Release(); }
            finally
            {
                lock (_gate)
                {
                    request.ObservedReceipt = null; request.ForcedWorldRetirement = null;
                    if (terminalFailure != null) completion.TrySetException(terminalFailure);
                    request.Finished.TrySetResult();
                    // Restore only after BOTH terminal boundaries/resources.
                    // Stop snapshots under the same gate and cannot miss a
                    // still-running failed preflight operation after replacement.
                    if (terminalFailure != null && !sendAttempted && previous != null && !_stopping && !_stopped &&
                        _birthTasks.TryGetValue(slot, out var current) && ReferenceEquals(current, request))
                        _birthTasks[slot] = previous;
                }
            }
        }
    }

    private bool MatchesBirthReceipt(JsonElement value, int slot, GoZoneBackendHostSpawn expected, GoActorDigest descriptorHash, GoZoneBackendHostBirth? predecessor)
    {
        var ticket = Owner.Ticket;
        if (!value.TryGetProperty("ticket", out var t) ||
            t.GetProperty("owner_zone_id").GetUInt32() != ticket.Key.OwnerZoneId ||
            t.GetProperty("normal_instance_id").GetUInt32() != ticket.Key.JoinInstanceId ||
            t.GetProperty("actor_instance_id").GetUInt32() != ticket.ActorAssignment.Endpoint.InstanceId ||
            t.GetProperty("runtime_world_id").GetUInt32() != ticket.Mapping.RuntimeWorldId ||
            t.GetProperty("transform_instance_id").GetUInt32() != ticket.Mapping.TransformInstanceId ||
            t.GetProperty("spatial_zone_id").GetUInt32() != ticket.Mapping.SpatialZoneId ||
            t.GetProperty("world_spawn_route_instance_id").GetUInt32() != ticket.Mapping.WorldSpawnRouteInstanceId ||
            t.GetProperty("normal_session_id").GetUInt32() != ticket.NormalSessionId ||
            t.GetProperty("generation").GetUInt64() != ticket.Generation || t.GetProperty("control_serial").GetUInt64() != ticket.ControlSerial ||
            t.GetProperty("actor_epoch").GetUInt64() != ticket.ActorAssignment.Epoch) return false;
        var birth = value.GetProperty("birth");
        if (birth.GetProperty("slot").GetInt32() != slot) return false;
        if (predecessor is { } old)
        {
            // The bounded ring can still contain the same slot/descriptor's
            // old birth, even when the allocator reuses both ID and raw body.
            var current = value.GetProperty("actor").GetProperty("Actor").GetProperty("Ref");
            if (current.GetProperty("WorldToken").GetUInt64() <= old.Life.Token ||
                current.GetProperty("Generation").GetUInt64() <= old.ActorRef.GetProperty("Generation").GetUInt64()) return false;
            if (current.GetProperty("LocalSession").GetUInt64() != old.ActorRef.GetProperty("LocalSession").GetUInt64())
                throw new GoActorProtocolException("Rebirth changed its original Go local session");
        }
        if (!expected.Matches(GoZoneBackendHostSpawn.Read(birth.GetProperty("descriptor"))) ||
            ReadBirthDigest(birth.GetProperty("request_sha256")) != descriptorHash)
            throw new GoActorProtocolException("Committed birth slot has a different configured descriptor");
        return true;
    }

    private static GoActorDigest ReadBirthDigest(JsonElement value)
    {
        if (value.ValueKind != JsonValueKind.Array || value.GetArrayLength() != 32)
            throw new GoActorProtocolException("Birth digest must contain exactly32 bytes");
        return GoActorDigest.Read(value.EnumerateArray().Select(item => item.GetByte()).ToArray());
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
        foreach (var zone in _zoneHosts)
        {
            lock (zone._gate) { zone._workerFailure = _workerFailure; zone._started = false; }
            Attempt(() => zone._birthStop.Cancel());
            Attempt(() => zone.CaptureSchedule?.Stop());
            Attempt(() => zone.Owner?.Revoke("Backend worker exited unexpectedly"));
        }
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
                        !_zonesBySpatial.ContainsKey(character.Transform.ZoneId) || connection.BackendSession is not { } session)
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
        if (!ReferenceEquals(_resourceRoot, this)) throw new InvalidOperationException("Only the root owns shared backend Stop");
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
        foreach (var zone in _zoneHosts)
            lock (zone._gate) { zone._stopping = true; zone._started = false; }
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
        foreach (var zone in _zoneHosts)
        {
            try { zone._birthStop.Cancel(); } catch (Exception error) { failures.Add(error); }
            if (zone.CaptureSchedule == null) continue;
            zone.CaptureSchedule.Stop();
            try { await zone.CaptureSchedule.DisposeAsync().ConfigureAwait(false); }
            catch (Exception error) { failures.Add(error); }
        }
        if (Worker != null)
        {
            try { await Worker.StopAsync(CancellationToken.None).ConfigureAwait(false); }
            catch (Exception error) { failures.Add(error); }
        }
        foreach (var zone in _zoneHosts)
        {
            if (zone.Owner != null)
            {
                try { zone.Owner.Revoke("Backend host stopped"); }
                catch (Exception error) { failures.Add(error); }
                try { await zone.Owner.DrainAsync().ConfigureAwait(false); }
                catch (Exception error) { failures.Add(error); }
            }
            BirthRequest[] births;
            lock (zone._gate) births = zone._birthTasks.Values.ToArray();
            try
            {
                foreach (var request in births)
                {
                    await request.Finished.Task.ConfigureAwait(false);
                    try { await request.Completion.Task.ConfigureAwait(false); }
                    catch { } // Each slot caller retains its original failure.
                }
            }
            finally { Array.Clear(births); }
        }
        // Never detach a registry while its actor/process cleanup is quarantined.
        if (Worker != null && !Worker.HasExited)
            throw new AggregateException("Backend worker has not joined", failures.Append(new InvalidOperationException("Worker is still alive")));
        if (_zoneHosts.Any(zone => zone.Owner != null && !zone.Owner.Summary.Closed))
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
                ValidateCorpseHandlerOwnership();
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
                RestoreCorpseHandler();
            }).ConfigureAwait(false);
        }
        foreach (var zone in _zoneHosts) lock (zone._gate) { zone._started = false; zone._stopped = true; }
    }

    public ValueTask DisposeAsync() => new(StopAsync());
}
