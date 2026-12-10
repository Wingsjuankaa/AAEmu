#nullable enable
using System.Security.Cryptography;
using AAEmu.Game;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.World;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Packets.Wz;

namespace AAEmu.World.Core.Relay.GoActors;

// One selected normal connection and one exact H4 assignment. All Game work is
// dispatched through the caller's serial World scheduler, never Task.Run.
public sealed partial class GoZoneBackendOwner
{
    private sealed class Birth(uint id, string descriptor)
    {
        internal readonly uint Id = id;
        internal readonly string Descriptor = descriptor;
        internal Npc? Npc;
        internal GameAggroFactsSource? Source;
        internal ulong Stream;
        internal GoWorldDirectLifeHandle Life;
        internal bool Live, RetireRequested, Retiring, Bound, Released, PendingDescriptor = true;
        internal bool HasSceneTranslation;
        internal long LastSceneTranslation;
        internal GoWorldThreatLife SceneTarget;
        internal bool SceneTargetActive;
        internal GoSceneBasicSkillLease? SceneSkill;
        internal readonly Dictionary<GoWorldSkillExecutionFamily, GoWorldThreatLife> SkillFamilies = [];
        internal CorpseWorldLease? Corpse;
        internal bool ForcedFullRetirement;
        internal Task? FullWorldRetirementTask;
    }
    private sealed record Work(Func<Task> Body, TaskCompletionSource<bool> Completion, bool Cleanup);
    private readonly object _gate = new();
    private readonly GoZoneBackendRegistry _registry;
    private readonly GoZoneBackendReservation _reservation;
    private readonly ZoneConnection _normal;
    private readonly GoPrivateActorDirectory _directory;
    private readonly GoWorldThreatFactsWorldBridge _bridge;
    private readonly Dictionary<uint, Birth> _births = [];
    private readonly HashSet<string> _descriptors = [];
    private readonly Queue<Work> _queue = new();
    private readonly CancellationTokenSource _stop = new();
    private readonly TaskCompletionSource<bool> _revocationReady = new(TaskCreationOptions.RunContinuationsAsynchronously);
    private IDisposable? _subscription;
    private TaskCompletionSource<bool> _drained = Completed();
    private bool _processing, _consumerRunning, _revoking, _closed;
    private int _reservedBirths;
    private Exception? _cleanupError;
    private string _error = "";
    private Action<GoWorldDirectLifeHandle, Task>? _fullWorldRetirementObserver;
    public GoZoneBackendTicket Ticket { get; }

    // Host installs/removes its exact observer with its owner lifecycle. The
    // callback must return without awaiting this retirement or entering World.
    internal Action<GoWorldDirectLifeHandle, Task>? FullWorldRetirementObserver
    {
        get { lock (_gate) return _fullWorldRetirementObserver; }
        set { lock (_gate) _fullWorldRetirementObserver = value; }
    }

    internal GoZoneBackendOwner(GoZoneBackendRegistry registry, GoZoneBackendReservation reservation,
        ZoneConnection normal, GoPrivateActorDirectory directory, GoPrivateAssignment assignment)
    {
        _registry = registry; _reservation = reservation; _normal = normal; _directory = directory;
        Ticket = new(reservation.Key, reservation.Generation, reservation.ControlSerial, normal.Id, assignment, reservation.Mapping);
        _bridge = new(directory, assignment, new(reservation.Mapping.RuntimeWorldId,
            reservation.Mapping.TransformInstanceId, checked((int)reservation.Mapping.SpatialZoneId)),
            reservation.Options.Capacity, reservation.Options.Capacity);
        if (assignment.Profile == GoActorProfile.SceneV6) _bridge.BeforeWorldObservationCapture = ValidateDeathClaimOnWorld;
    }
    private static TaskCompletionSource<bool> Completed()
    { var value = new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously); value.SetResult(true); return value; }
    internal void AttachAssignmentSubscription(IDisposable subscription)
    {
        lock (_gate)
        {
            if (_revoking) { subscription.Dispose(); return; }
            _subscription = subscription;
        }
    }
    public GoZoneBackendSummary Summary
    { get { lock (_gate) return new(_births.Count, _births.Values.Count(b => b.Live && !b.RetireRequested && !b.Retiring), _queue.Count + (_processing ? 1 : 0), _revoking, _closed, _error); } }
    private void RequireCurrent()
    {
        _stop.Token.ThrowIfCancellationRequested();
        lock (_gate) if (_revoking || _closed) throw new InvalidOperationException("Backend owner revoked");
        if (!_registry.IsCurrent(_reservation, _normal) || !_directory.TryGetReady(Ticket.ActorAssignment.Endpoint, out var ready) || ready != Ticket.ActorAssignment)
            throw new InvalidOperationException("Backend exact connection/generation/assignment changed");
    }
    private Task Enqueue(Func<Task> action, bool cleanup = false)
    {
        bool start; Task result;
        lock (_gate) result = QueueWorkLocked(action, cleanup, out start);
        if (start) _ = RunQueueAsync();
        return result;
    }
    // Admission and its FIFO position share this lock. This method never runs
    // the delegate; its caller starts the consumer only after releasing _gate.
    private Task QueueWorkLocked(Func<Task> action, bool cleanup, out bool start, bool deferStart = false)
    {
        if ((!cleanup && (_revoking || _closed)) || (!cleanup && _queue.Count >= _reservation.Options.QueueCapacity))
            throw new InvalidOperationException("Backend owner closed or bounded queue full");
        var completion = new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);
        _queue.Enqueue(new(action, completion, cleanup));
        if (!_processing) { _processing = true; _drained = new(TaskCreationOptions.RunContinuationsAsynchronously); }
        start = !_consumerRunning && !deferStart && !WorldMutationGate.IsAnyEnteredByCurrentThread;
        if (start) _consumerRunning = true;
        return completion.Task;
    }
    private void KickDeferredQueue()
    {
        if (WorldMutationGate.IsAnyEnteredByCurrentThread) return;
        bool start;
        lock (_gate)
        {
            start = _processing && !_consumerRunning && _queue.Count != 0;
            if (start) _consumerRunning = true;
        }
        if (start) _ = RunQueueAsync();
    }
    private async Task RunQueueAsync()
    {
        while (true)
        {
            Work work;
            lock (_gate)
            {
                if (_queue.Count == 0)
                {
                    _processing = false; _consumerRunning = false;
                    if (_cleanupError != null) _drained.TrySetException(_cleanupError);
                    else _drained.TrySetResult(true);
                    return;
                }
                work = _queue.Dequeue();
            }
            try { await work.Body().ConfigureAwait(false); work.Completion.TrySetResult(true); }
            catch (Exception e)
            {
                if (work.Cleanup) lock (_gate) _cleanupError = e;
                work.Completion.TrySetException(e);
                // Every queued operation has its fault observed even when a
                // normal packet caller has no Task-returning protocol callback.
                _ = work.Completion.Task.Exception;
                try { Revoke("backend operation failed: " + e.GetType().Name + ": " + (e.Message.Length > 512 ? e.Message[..512] : e.Message)); }
                catch (Exception closeError) { lock (_gate) _error += "; close fault: " + closeError.GetType().Name; }
            }
        }
    }
    public Task DrainAsync()
    {
        KickDeferredQueue();
        lock (_gate)
            return Ticket.ActorAssignment.Profile == GoActorProfile.SceneV6
                ? DrainSceneOwnerAsync(this, _drained.Task, _actionCompletion?.Task) : _drained.Task;
    }
    private static async Task DrainSceneOwnerAsync(GoZoneBackendOwner? owner, Task queue, Task? action)
    {
        try
        {
            Exception? cleanup = null, actionError = null;
            try { await queue.ConfigureAwait(false); } catch (Exception e) { cleanup = e; }
            if (action != null)
                try { await action.ConfigureAwait(false); } catch (Exception e) { actionError = e; }
            try { await owner!.DrainOriginalSkillFamiliesAsync().ConfigureAwait(false); }
            catch (Exception e) { cleanup ??= e; }
            // Failure reserves revocation cleanup BEFORE publishing the action
            // terminal. Join that current queue too: the earlier queue may have
            // been empty while the original application was still pending.
            Task current; bool closing;
            lock (owner!._gate) { current = owner._drained.Task; closing = owner._revoking || owner._closed; }
            try { await current.ConfigureAwait(false); } catch (Exception e) { cleanup ??= e; }
            if (cleanup != null) System.Runtime.ExceptionServices.ExceptionDispatchInfo.Capture(cleanup).Throw();
            if (actionError != null && !closing) System.Runtime.ExceptionServices.ExceptionDispatchInfo.Capture(actionError).Throw();
        }
        finally { owner = null; }
    }

    public void QueueSpawn(byte[] raw)
    {
        ArgumentNullException.ThrowIfNull(raw);
        RequireCurrent();
        var parsed = ZwSpawnNpcParser.TryParse(raw) ?? throw new InvalidOperationException("Malformed backend spawn");
        // The first vertical admits only the proven ambient original factory
        // path. Creator/skill/fly profiles require separate contracts.
        if (raw.Length != ZwSpawnNpcParser.AmbientBodyLength || parsed.DespawnOnCreatorDeath || parsed.UseSummonerAggroTarget || parsed.LifeTime != 0)
            throw new InvalidOperationException("Backend spawn context outside ambient profile");
        // AmbientFrame's creator, two empty names, trailing faction, default
        // reason, flags/lifetime and permission are exactly 33 zero bytes. The
        // legacy parser is intentionally permissive; this opt-in profile isn't.
        if (raw.AsSpan(45).IndexOfAnyExcept((byte)0) >= 0)
            throw new InvalidOperationException("Backend ambient spawn requires its canonical zero context tail");
        if (NpcSpawnRelay.IsGoBackendSpawnClosed(_normal, parsed)) throw new InvalidOperationException("Original schedule/conflict gate refused spawn");
        var descriptor = Convert.ToHexString(SHA256.HashData(raw));
        lock (_gate)
        {
            if (_descriptors.Contains(descriptor)) throw new InvalidOperationException("Identical descriptor already has an unresolved birth");
            if (_reservedBirths >= _reservation.Options.Capacity) throw new InvalidOperationException("Backend birth capacity");
            _descriptors.Add(descriptor);
            ++_reservedBirths;
        }
        try
        {
            var owned = (byte[])raw.Clone();
            _ = Enqueue(() => SpawnAsync(owned, parsed, descriptor));
        }
        catch { lock (_gate) { if (_descriptors.Remove(descriptor)) --_reservedBirths; } throw; }
    }
    private async Task SpawnAsync(byte[] raw, ZwSpawnNpcParsed parsed, string descriptor)
    {
        RequireCurrent();
        Birth? birth = null;
        byte[]? body = null;
        GoActorStatContext stats = default;
        int factionId = 0;
        await _reservation.DispatchWorld(() =>
        {
            RequireCurrent();
            if (NpcSpawnRelay.IsGoBackendSpawnClosed(_normal, parsed)) throw new InvalidOperationException("Spawn gate changed before World dispatch");
            var id = _normal.Units.Register(raw);
            if (id == 0) throw new InvalidOperationException("World ObjectId allocation failed");
            birth = new(id, descriptor);
            lock (_gate) _births.Add(id, birth);
            var npc = WorldIntegration.CreateGoZoneBackendNpcLab(_reservation.World, Ticket.Key.OwnerZoneId,
                Ticket.Key.JoinInstanceId, id, parsed.TemplateId, parsed.X, parsed.Y, parsed.Z, parsed.ZRot, parsed.Scale,
                created =>
                {
                    birth.Npc = created;
                    if (created.IsOffGround) throw new InvalidOperationException("Flying/swimming backend profile not admitted");
                    birth.Source = created.AttachGameAggroFacts(new(_reservation.Options.OutboxCapacity, _reservation.Options.MaxRows,
                        CaptureAdditionEvidence: Ticket.ActorAssignment.Profile == GoActorProfile.SceneV6,
                        FreshUngroupedOwner: Ticket.ActorAssignment.Profile == GoActorProfile.SceneV6 &&
                            parsed.GroupType == 0 && parsed.GroupId == 0 && parsed.GroupMemberIdx == 0));
                    birth.Stream = birth.Source.Summary.StreamId;
                });
            if (npc.IsOffGround) throw new InvalidOperationException("Flying/swimming backend profile not admitted");
            RequireCurrent();
            body = WorldIntegration.BuildGoZoneBackendNpcBodyLab(npc, parsed.SpawnerId, parsed.MemberIdx, parsed.PartIdx,
                parsed.TableIdx, parsed.GroupType, parsed.GroupId, parsed.GroupMemberIdx, parsed.X, parsed.Y, parsed.Z);
            stats = GoActorStatContext.FromWorldGetters(npc.AggroMul, npc.IncomingAggroMul);
            factionId = npc.Faction == null ? 0 : (int)npc.Faction.Id;
        }).ConfigureAwait(false);
        RequireCurrent();
        // Normal proof and H4 BEGIN/body are enqueued before awaiting H4 Live.
        // This is exactly one serialization of the original World NPC.
        _normal.SendPacket(new WZNpcStatePacket(body!));
        var liveTask = _directory.BeginAsync(Ticket.ActorAssignment, GoActorKind.Npc, birth!.Id, body!, stats);
        if (factionId != 0)
            _normal.SendPacket(new WZUnitFactionChangedPacket(birth.Id, 0, factionId, false));
        var completed = await liveTask.ConfigureAwait(false);
        if (completed.Live == null) throw new InvalidOperationException("NPC admission did not publish a live lease");
        await _reservation.DispatchWorld(() =>
        {
            RequireCurrent();
            var life = GoWorldDirectLifeHandle.From(completed.Live.Value);
            _bridge.RegisterActor(birth.Npc, life);
            birth.Life = life;
            _bridge.RegisterSource(birth.Npc, birth.Source!);
            lock (_gate)
            {
                birth.Bound = true;
                if (_revoking) throw new InvalidOperationException("Backend revoked before birth publication");
                birth.Live = true; birth.PendingDescriptor = false; _descriptors.Remove(descriptor);
            }
        }).ConfigureAwait(false);
    }

    public bool TryGetNpc(uint id, out Npc npc, out GoWorldDirectLifeHandle life)
    {
        lock (_gate)
        {
            if (!_revoking && _births.TryGetValue(id, out var b) && b.Live && !b.RetireRequested && !b.Retiring && b.Npc != null)
            { npc = b.Npc; life = b.Life; return true; }
        }
        npc = null!; life = default; return false;
    }
    public Task RetireNpcAsync(GoZoneBackendTicket expectedTicket, Npc exactNpc, GoWorldDirectLifeHandle expectedLife)
    {
        ArgumentNullException.ThrowIfNull(exactNpc); RequireCurrent();
        bool start; Task result;
        Action<GoWorldDirectLifeHandle, Task>? observer;
        TaskCompletionSource<bool>? observationReady = null;
        lock (_gate)
        {
            if (expectedTicket != Ticket || !_births.TryGetValue(exactNpc.ObjId, out var birth) ||
                !ReferenceEquals(birth.Npc, exactNpc) || birth.Life != expectedLife || !birth.Live || birth.RetireRequested || birth.Retiring)
                throw new InvalidOperationException("NPC retirement requires exact owner ticket/Unit/life");
            observer = _fullWorldRetirementObserver;
            if (observer == null)
                result = QueueWorkLocked(() => RetireAsync(birth), false, out start);
            else
            {
                var ready = new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);
                observationReady = ready;
                // An already-running consumer may dequeue immediately after
                // _gate is released. It cannot retire/Forget before Host is armed.
                result = QueueWorkLocked(() => RetireAfterObservationAsync(birth, ready.Task), false, out start);
            }
            // The reserved Work, not generic Requested state, owns this full removal.
            birth.FullWorldRetirementTask = result;
            birth.ForcedFullRetirement = true;
            birth.RetireRequested = true;
        }
        if (observer != null)
        {
            try
            {
                observer(expectedLife, result);
                observationReady!.TrySetResult(true);
            }
            catch (Exception failure)
            {
                // Admission already owns the Work/Task. Its normal FIFO fault
                // path observes this failure and revokes; never lose that Task.
                observationReady!.TrySetException(failure);
            }
        }
        if (start) _ = RunQueueAsync();
        return result;
    }
    private async Task RetireAfterObservationAsync(Birth birth, Task observationReady)
    {
        await observationReady.ConfigureAwait(false);
        await RetireAsync(birth).ConfigureAwait(false);
    }
    private async Task RetireAsync(Birth birth)
    {
        // Every action admitted before the retirement reservation has already
        // left the FIFO. Long Basic callbacks are joined below before life end.
        lock (_gate)
        {
            if (!_births.TryGetValue(birth.Id, out var current) || !ReferenceEquals(current, birth) || !birth.Live || birth.Retiring)
                throw new GoActorProtocolException("NPC retirement lost its exact queued life");
            birth.RetireRequested = true;
            birth.Retiring = true;
        }
        await CancelSceneSkillAsync(birth).ConfigureAwait(false);
        Task<GoActorBridgeRetirementResult>? retirement = null;
        Task<GoActorObservationAck>? finalDeath = null;
        CorpseWorldLease? corpse = null;
        void BeginFullWorldRemoval()
        {
            try
            {
                retirement = _bridge.RetireActorAsync(birth.Npc!, birth.Life, GoActorBridgeRetireMode.WorldLifeEnded);
                // The Game ending/cleanup is synchronous before transport ACK.
                if (!birth.Npc!.GameActorLifeEnded) throw new InvalidOperationException("NPC World cleanup did not finalize");
                ClearSceneReferencesAfterNpcLifeEnd(birth);
                DeleteAndRelease(birth);
                _normal.SendPacket(new WZUnitRemovedPacket(birth.Id));
            }
            finally
            {
                if (corpse != null)
                    lock (_gate) corpse.WorldLifeEnded = birth.Npc!.GameActorLifeEnded;
            }
        }
        await _reservation.DispatchWorld(() =>
        {
            RequireCurrent();
            if (birth.Corpse is { } claimed)
            {
                if (!birth.ForcedFullRetirement || birth.FullWorldRetirementTask == null)
                    throw new GoActorProtocolException("Full retirement does not own the completed corpse claim");
                ValidateCorpseOnWorld(claimed);
                corpse = claimed;
                finalDeath = _bridge.ObserveFinalNpcDeathAsync(birth.Npc!, birth.Life);
            }
            else
            {
                if (Ticket.ActorAssignment.Profile == GoActorProfile.SceneV6 && birth.Npc!.Hp <= 0)
                    throw new GoActorProtocolException("Full retirement cannot certify an incomplete Game death");
                // Alive decision and full removal share this one World admission.
                BeginFullWorldRemoval();
            }
        }).ConfigureAwait(false);
        if (finalDeath != null)
        {
            // Completed Game death must reach Go before full World removal.
            var dead = await finalDeath.ConfigureAwait(false);
            RequireCurrent();
            await _reservation.DispatchWorld(() =>
            {
                RequireCurrent(); ValidateCorpseOnWorld(corpse!);
                lock (_gate) corpse!.DeadObservationRevision = dead.WorldStateRevision;
                BeginFullWorldRemoval();
            }).ConfigureAwait(false);
        }
        var result = await retirement!.ConfigureAwait(false);
        if (corpse != null)
        {
            RequireCurrent();
            if (!result.Retired || result.Life != corpse.Life || result.Mode != GoActorBridgeRetireMode.WorldLifeEnded ||
                result.SourceStream != birth.Stream || _directory.TryGetLive(Ticket.ActorAssignment.Endpoint, birth.Id, out _))
                throw new GoActorProtocolException("Forced corpse full retirement receipt changed");
            CompleteForcedCorpseRetirement(corpse);
        }
        Forget(birth);
    }
    public void QueueRemove(byte[] raw)
    {
        RequireCurrent();
        // A stale ID-only frame may arrive AFTER reuse, so capturing the current
        // lookup here cannot prove its intended life. World-authorized retirement
        // uses RetireNpcAsync(ticket, exactNpc, life); no ID lookup occurs here.
        throw new InvalidOperationException("Combined backend rejects ID-only normal removal until a life-aware envelope exists");
    }
    private async Task PumpWorldCoreAsync(int maxActors)
    {
        RequireCurrent();
        Task? facts = null;
        await _reservation.DispatchWorld(() => { RequireCurrent(); facts = _bridge.PumpAsync(maxActors); }).ConfigureAwait(false);
        await facts!.ConfigureAwait(false);
        Task? observations = null;
        await _reservation.DispatchWorld(() => {
            RequireCurrent();
            observations = Ticket.ActorAssignment.Profile == GoActorProfile.SceneV6
                ? _bridge.PumpObservationsAsync(maxActors, SendConfirmedNpcMobilityAsync)
                : _bridge.PumpObservationsAsync(maxActors);
        }).ConfigureAwait(false);
        await observations!.ConfigureAwait(false);
        RequireCurrent(); // Revocation while awaiting ACK must not publish a healthy pump.
        if (_bridge.Summary.Closed) throw new InvalidOperationException("Backend World bridge failed");
        await ExpireCorpsesAsync(maxActors).ConfigureAwait(false);
    }
    private void DeleteAndRelease(Birth birth)
    {
        if (birth.Released) return;
        if (birth.Npc != null)
        {
            if (birth.Npc.ObjId != birth.Id || !ReferenceEquals(birth.Npc.ParentWorld, _reservation.World))
                throw new InvalidOperationException("NPC identity/runtime world changed before delete");
            WorldIntegration.DeleteGoZoneBackendNpcLab(birth.Npc);
        }
        if (WorldIntegration.FindUnitAcrossWorlds(birth.Id) != null) throw new InvalidOperationException("World still owns NPC id after delete");
        _normal.Units.TryRemove(birth.Id);
        birth.Released = true;
        NpcSpawnRelay.ReleaseGoBackendObjectId(birth.Id);
    }
    private void Forget(Birth birth)
    {
        lock (_gate)
        {
            if (_births.Remove(birth.Id)) --_reservedBirths;
            if (birth.PendingDescriptor) _descriptors.Remove(birth.Descriptor);
            birth.ForcedFullRetirement = false; birth.FullWorldRetirementTask = null;
        }
        birth.Npc = null; birth.Source = null; birth.Corpse = null;
    }
    public void Revoke(string reason)
    {
        ArgumentException.ThrowIfNullOrEmpty(reason);
        IDisposable? subscription;
        bool start;
        lock (_gate)
        {
            if (_revoking) return;
            _revoking = true; _error = reason; subscription = _subscription; _subscription = null;
            // Publish a pending drain atomically with revocation. A caller can
            // never observe the previous completed drain while cleanup has not
            // yet been enqueued. The reserved cleanup item is outside admission
            // capacity and waits for all close attempts without holding a gate.
            _ = QueueWorkLocked(async () =>
            {
                await _revocationReady.Task.ConfigureAwait(false);
                await CleanupAsync().ConfigureAwait(false);
            }, true, out start);
        }
        if (start) _ = RunQueueAsync();
        void Attempt(Action close)
        {
            try { close(); }
            catch (Exception e)
            {
                lock (_gate)
                {
                    var detail = _error + "; close fault: " + e.GetType().Name;
                    _error = detail.Length > 1024 ? detail[..1024] : detail;
                }
            }
        }
        try
        {
            Attempt(() => _registry.Revoke(_reservation));
            Attempt(() => subscription?.Dispose());
            Attempt(DisposeActionHandler);
            Attempt(DisposeAimReadHandler);
        Attempt(DisposeLevelReadHandler);
            Attempt(StopCaptureSchedule);
            Attempt(_stop.Cancel);
            Attempt(() => _bridge.Close(reason));
            Attempt(() => _directory.MarkWorldThreatUnsynced(Ticket.ActorAssignment, reason));
            Attempt(_normal.Close);
        }
        finally { _revocationReady.TrySetResult(true); }
    }
    // Explicit operator repair, on the same injected World dispatcher. Failed
    // cleanup remains bounded/quarantined and Drain faults until this succeeds.
    public Task RepairCleanupAsync()
    {
        lock (_gate)
        {
            if (!_revoking || _closed || _processing || _cleanupError == null)
                throw new InvalidOperationException("Repair requires a revoked drained quarantined owner");
            _cleanupError = null;
        }
        return Enqueue(CleanupAsync, cleanup: true);
    }
    private async Task CleanupAsync()
    {
        // FIFO follows every admitted World operation. Directory close wakes
        // blocked ACK waits first. No ACK is needed for local World teardown.
        // Every admitted pump precedes this FIFO item. Its public completion is
        // terminal before its Work returns, so the schedule cannot wait on this
        // cleanup through its pump. Observe the producer before releasing Units.
        try { await DrainCaptureScheduleAsync().ConfigureAwait(false); }
        catch { /* Producer faults already revoke this owner; local cleanup must continue. */ }
        await CancelAllSceneSkillsAsync().ConfigureAwait(false);
        try { await _bridge.DrainAsync().ConfigureAwait(false); }
        catch { /* Terminal transport failure does not prevent exact local World cleanup. */ }
        Birth[] births; lock (_gate) births = _births.Values.ToArray();
        var failures = new List<Exception>();
        await _reservation.DispatchWorld(() =>
        {
            foreach (var birth in births)
            {
                if (birth.Corpse != null) continue; // The corpse lease is the sole local cleanup owner.
                try
                {
                    if (birth.Npc is { } npc && !npc.GameActorLifeEnded)
                    {
                        if (birth.Bound) _bridge.DeprovisionWorldLifeAfterPeerLoss(npc, birth.Life);
                        else
                        {
                            if (!npc.GameActorLifeUnavailable && !npc.TryBeginGameActorLifeEnd(birth.Stream))
                                throw new InvalidOperationException("Pending NPC cannot enter World ending fence");
                            foreach (var other in births)
                                if (other.Npc is { } owner && !ReferenceEquals(owner, npc) && owner.HasExactGameAggroRelationship(npc)) owner.ClearAggroOfUnit(npc);
                            npc.CleanupEndingGameActorRelationships();
                            if (!npc.TryFinalizeGameActorLife(birth.Stream)) throw new InvalidOperationException("Pending NPC cannot finalize");
                        }
                    }
                    ClearSceneReferencesAfterNpcLifeEnd(birth);
                    DeleteAndRelease(birth); Forget(birth);
                }
                catch (Exception e) { failures.Add(e); } // Keep bounded failed birth/source for explicit repair.
            }
        }).ConfigureAwait(false);
        await CleanupCorpsesAsync(failures).ConfigureAwait(false);
        if (failures.Count != 0) throw new AggregateException("Backend World cleanup quarantined", failures);
        await _bridge.DisposeAsync().ConfigureAwait(false);
        _bridge.BeforeWorldObservationCapture = null;
        lock (_gate) { _closed = true; _descriptors.Clear(); _reservedBirths = 0; }
        _registry.Closed(_reservation);
    }
}
