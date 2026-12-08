#nullable enable
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.NPChar;

namespace AAEmu.World.Core.Relay.GoActors;

public enum GoActorBridgeRetireMode { ReplicaOnly, WorldLifeEnded }
public readonly record struct GoActorBridgeRetirementResult(GoWorldDirectLifeHandle Life,
    GoActorBridgeRetireMode Mode, ulong SourceStream, bool Retired);
public readonly record struct GoActorBridgeLifecycleSummary(bool Retiring, int QuarantinedBindings);

public sealed partial class GoWorldThreatFactsWorldBridge
{
    internal Action<Unit, GoWorldDirectLifeHandle>? BeforeWorldObservationCapture { get; set; }
    public GoActorBridgeLifecycleSummary LifecycleSummary
    {
        get { lock (_gate) return new(_retirement != null, _actors.Values.Count(actor => actor.Quarantined)); }
    }
    private bool MembershipInterrupted(ulong serial)
    {
        lock (_gate) return _closed || _membershipSerial != serial;
    }

    private void AdvanceMembershipLocked()
    {
        if (_membershipSerial >= long.MaxValue)
            throw new GoActorProtocolException("World bridge membership revision exhausted");
        ++_membershipSerial;
    }

    // Intentionally NOT async: all canonical Game work runs on the caller's
    // quiescent World scheduler before this method returns its transport Task.
    // The asynchronous continuation receives no Unit/Source/snapshot argument.
    public Task<GoActorBridgeRetirementResult> RetireActorAsync(Unit exactUnit,
        GoWorldDirectLifeHandle expectedLife, GoActorBridgeRetireMode mode)
    {
        ArgumentNullException.ThrowIfNull(exactUnit);
        if (mode is not (GoActorBridgeRetireMode.ReplicaOnly or GoActorBridgeRetireMode.WorldLifeEnded))
            throw new ArgumentOutOfRangeException(nameof(mode));
        ActorBinding binding;
        SourceBinding? ownedSource;
        SourceBinding[] cohort;
        ulong before;
        lock (_gate)
        {
            if (_closed || _retirement != null || !_actors.TryGetValue(exactUnit, out binding!) || binding.Life != expectedLife)
                throw new GoActorProtocolException("World actor retirement requires an idle exact binding/life");
            before = _membershipSerial;
            _sources.TryGetValue(exactUnit, out ownedSource);
            cohort = _sources.Values.ToArray();
        }

        Validate(binding, binding.ObjId);
        if (exactUnit.GameActorLifeUnavailable)
            throw new GoActorProtocolException("World actor life already ending/finalized");
        var stream = ownedSource?.RegisteredStream ?? 0;
        var sourceStatus = ownedSource?.Source.Summary;
        if ((ownedSource == null && exactUnit.GameAggroFacts != null) ||
            (ownedSource != null && (!ReferenceEquals(exactUnit.GameAggroFacts, ownedSource.Source) ||
                sourceStatus!.Value.StreamId != stream || !sourceStatus.Value.AuthorityAttached ||
                (mode == GoActorBridgeRetireMode.ReplicaOnly && !sourceStatus.Value.Capturing))))
            throw new GoActorProtocolException("World actor retirement source reference/stream changed");

        foreach (var owner in cohort)
            if (!owner.Source.IsQuiescentForLifecycle(owner.RegisteredStream))
                throw new GoActorProtocolException("World actor retirement requires quiescent current source leases");

        // Replica membership is not permission to erase canonical credit. No
        // rows are silently omitted, and this rejection occurs before mutation.
        if (mode == GoActorBridgeRetireMode.ReplicaOnly)
            foreach (var owner in cohort)
                if (!ReferenceEquals(owner.Owner.Unit, exactUnit) && owner.Owner.Unit.HasExactGameAggroRelationship(exactUnit))
                    throw new GoActorProtocolException("ReplicaOnly retirement has a surviving canonical source dependency");

        Task pump;
        TaskCompletionSource<GoActorBridgeRetirementResult> completion;
        lock (_gate)
        {
            if (_closed || _retirement != null || _membershipSerial != before ||
                !_actors.TryGetValue(exactUnit, out var current) || !ReferenceEquals(current, binding))
                throw new GoActorProtocolException("World actor membership changed before retirement");
            AdvanceMembershipLocked();
            binding.Retiring = true;
            _retirement = completion = new(TaskCreationOptions.RunContinuationsAsynchronously);
            pump = _pump?.Task ?? Task.CompletedTask;
        }

        try
        {
            if (mode == GoActorBridgeRetireMode.WorldLifeEnded)
            {
                // Fence BEFORE any canonical callback can reenter Add/Copy.
                if (!exactUnit.TryBeginGameActorLifeEnd(stream))
                    throw new GoActorProtocolException("World life changed before ending fence");
                CleanupWorldLife(exactUnit, stream, cohort);
            }
            else if (ownedSource != null && !ownedSource.Source.TryMarkUnsynced(stream, "actor-replica-retired"))
                throw new GoActorProtocolException("World source stream changed before replica retirement");

            // Capture surviving owners now, on the SAME scheduler. These full
            // snapshots own fresh revisions and release superseded queue refs.
            // Directory retirement conservatively invalidates their diagnostics.
            foreach (var owner in cohort)
                if (!ReferenceEquals(owner.Owner.Unit, exactUnit) && !owner.Source.RequestCurrentSnapshot(owner.RegisteredStream))
                    throw new GoActorProtocolException("Surviving World source cannot publish a current snapshot");

            lock (_gate)
            {
                if (mode == GoActorBridgeRetireMode.ReplicaOnly && ownedSource != null)
                    _hasTransferredSources = true; // A caller-owned World corpse lease keeps the authority.
                UnlinkRetiredBindingLocked(binding);
            }
            // Do not pass binding, exactUnit, ownedSource or cohort into this
            // async state machine. Completed retirement Tasks retain no Unit.
            _ = FinishRetirementAsync(expectedLife, mode, stream, pump, completion);
        }
        catch (Exception e)
        {
            ownedSource?.Source.TryMarkUnsynced(stream, "actor-retirement-preparation-failed");
            Close("World actor retirement preparation failed: " + e.GetType().Name);
            lock (_gate)
            {
                // If cleanup really failed to remove rows/handlers, retain
                // bounded explicit repair ownership. Never orphan a reserved
                // source by pretending this life was successfully finalized.
                if (mode == GoActorBridgeRetireMode.WorldLifeEnded && exactUnit.GameActorLifeEnding && !exactUnit.GameActorLifeEnded)
                    binding.Quarantined = true;
                else if (mode == GoActorBridgeRetireMode.WorldLifeEnded && exactUnit.GameActorLifeEnded)
                    UnlinkRetiredBindingLocked(binding);
                _retirement = null;
                completion.TrySetException(e);
            }
        }
        return completion.Task;
    }

    // Caller-owned World scheduler only. One failure must not abandon other
    // owners/remaining rows. Removed rows are never replayed to repeat callbacks.
    private static void CleanupWorldLife(Unit unit, ulong stream, SourceBinding[] cohort)
    {
        var errors = new List<Exception>();
        foreach (var owner in cohort)
        {
            if (ReferenceEquals(owner.Owner.Unit, unit)) continue;
            try
            {
                if (owner.Owner.Unit.HasExactGameAggroRelationship(unit)) owner.Owner.Unit.ClearAggroOfUnit(unit);
            }
            catch (Exception e) { errors.Add(e); }
        }
        try { unit.CleanupEndingGameActorRelationships(); }
        catch (Exception e) { errors.Add(e); }
        var incomingRemain = false;
        foreach (var owner in cohort)
        {
            if (ReferenceEquals(owner.Owner.Unit, unit)) continue;
            try { incomingRemain |= owner.Owner.Unit.HasExactGameAggroRelationship(unit); }
            catch (Exception e) { incomingRemain = true; errors.Add(e); }
        }
        try
        {
            if (incomingRemain) throw new GoActorProtocolException("Canonical incoming relationships remain after World cleanup");
            if (!unit.TryFinalizeGameActorLife(stream))
                throw new GoActorProtocolException("World source stream changed before life finalization");
        }
        catch (Exception e) { errors.Add(e); }
        if (errors.Count != 0) throw new AggregateException("World life cleanup completed with errors", errors);
    }

    // A failed replica is closed, but a malformed/throwing Game cleanup may
    // still own a source reservation. Repair only at explicit World quiescence;
    // it never reopens the replica or acknowledges an unsuccessful RETIRE.
    public void RepairWorldLifeEnd(Unit exactUnit, GoWorldDirectLifeHandle expectedLife)
    {
        ArgumentNullException.ThrowIfNull(exactUnit);
        ActorBinding binding;
        SourceBinding? source;
        SourceBinding[] cohort;
        lock (_gate)
        {
            if (!_closed || !_closeFinished || _pump != null || _retirement != null ||
                !_actors.TryGetValue(exactUnit, out binding!) || binding.Life != expectedLife || !binding.Quarantined)
                throw new InvalidOperationException("World life repair requires a closed drained exact quarantined binding");
            _sources.TryGetValue(exactUnit, out source);
            cohort = _sources.Values.ToArray();
        }
        var stream = source?.RegisteredStream ?? 0;
        if (exactUnit.ObjId != binding.ObjId || !exactUnit.GameActorLifeEnding || exactUnit.GameActorLifeEnded ||
            (source != null && (!ReferenceEquals(exactUnit.GameAggroFacts, source.Source) ||
                !source.Source.IsQuiescentForLifecycle(stream))))
            throw new InvalidOperationException("World life repair source lease/identity changed");
        try { CleanupWorldLife(exactUnit, stream, cohort); }
        finally
        {
            if (exactUnit.GameActorLifeEnded)
                lock (_gate) UnlinkRetiredBindingLocked(binding);
        }
    }

    // Peer-loss teardown cannot require a Directory life that has already been
    // revoked. It remains exact-reference/local-World cleanup, not a successful
    // RETIRE receipt or permission to transfer authority back to legacy.
    public void DeprovisionWorldLifeAfterPeerLoss(Unit exactUnit, GoWorldDirectLifeHandle expectedLife)
    {
        ArgumentNullException.ThrowIfNull(exactUnit);
        if (_directory.TryGetReady(_assignment.Endpoint, out var liveAssignment) && liveAssignment == _assignment)
            throw new InvalidOperationException("Local peer-loss deprovision requires the old actor assignment to be withdrawn");
        ActorBinding binding;
        SourceBinding? source;
        SourceBinding[] cohort;
        lock (_gate)
        {
            if (!_closed || !_closeFinished || !_actors.TryGetValue(exactUnit, out binding!) || binding.Life != expectedLife)
                throw new InvalidOperationException("Peer-loss cleanup requires a closed exact actor binding");
            _sources.TryGetValue(exactUnit, out source);
            cohort = _sources.Values.ToArray();
            AdvanceMembershipLocked(); binding.Retiring = true;
        }
        var stream = source?.RegisteredStream ?? 0;
        if (exactUnit.ObjId != binding.ObjId || (source != null &&
            (!ReferenceEquals(exactUnit.GameAggroFacts, source.Source) || !source.Source.IsQuiescentForLifecycle(stream))))
            throw new InvalidOperationException("Peer-loss cleanup source reference/stream changed");
        try
        {
            if (!exactUnit.GameActorLifeUnavailable && !exactUnit.TryBeginGameActorLifeEnd(stream))
                throw new InvalidOperationException("Peer-loss World ending fence failed");
            if (!exactUnit.GameActorLifeEnded) CleanupWorldLife(exactUnit, stream, cohort);
        }
        finally
        {
            lock (_gate)
            {
                if (exactUnit.GameActorLifeEnded) UnlinkRetiredBindingLocked(binding);
                else binding.Quarantined = true;
            }
        }
    }

    // Capture one final dead observation on World, before retiring the replica.
    // The asynchronous half retains values only; it does not own a Unit graph.
    internal Task<GoActorObservationAck> ObserveFinalNpcDeathAsync(Npc exactNpc, GoWorldDirectLifeHandle life)
    {
        ActorBinding binding;
        ulong membership;
        lock (_gate)
        {
            if (_closed || _pump != null || _retirement != null || !_actors.TryGetValue(exactNpc, out binding!) ||
                binding.Life != life || binding.Retiring || life.Kind != GoActorKind.Npc)
                throw new GoActorProtocolException("Final death observation requires an idle exact NPC binding");
            membership = _membershipSerial;
        }
        Validate(binding, exactNpc.ObjId);
        BeforeWorldObservationCapture?.Invoke(exactNpc, life);
        var value = ObservationValue(GameActorObservationLab.Capture(exactNpc,
            new(_scope.ParentWorldId, _scope.TransformInstanceId, checked((uint)_scope.ZoneId))));
        if (value.Hp > 0 || (value.Flags & GoActorObservationFlags.Dead) == 0 || exactNpc.GameActorLifeUnavailable)
            throw new GoActorProtocolException("Final NPC observation requires actual Game death before World life end");
        TaskCompletionSource<bool> pump; ulong revision;
        lock (_gate)
        {
            if (_closed || _pump != null || _retirement != null || _membershipSerial != membership ||
                !_actors.TryGetValue(exactNpc, out var current) || !ReferenceEquals(current, binding) ||
                binding.ObservationRevision >= long.MaxValue)
                throw new GoActorProtocolException("Final NPC observation membership changed");
            revision = ++binding.ObservationRevision;
            _pump = pump = new(TaskCreationOptions.RunContinuationsAsynchronously);
        }
        return ConfirmFinalNpcDeathAsync(life, revision, value, membership, pump);
    }
    private async Task<GoActorObservationAck> ConfirmFinalNpcDeathAsync(GoWorldDirectLifeHandle life, ulong revision,
        GoActorObservationValue value, ulong membership, TaskCompletionSource<bool> pump)
    {
        try
        {
            var ack = await _directory.ApplyActorObservationAsync(life, revision, value).ConfigureAwait(false);
            if (MembershipInterrupted(membership) || ack.Epoch != _assignment.Epoch || ack.Endpoint != _assignment.Endpoint ||
                ack.Life != new GoWorldThreatLife(life.Token, life.ObjId, life.Kind, life.SnapshotSha256) ||
                ack.WorldStateRevision != revision || ack.RuntimeWorldId != value.RuntimeWorldId || ack.CoordinateFrame != value.CoordinateFrame ||
                !_directory.TryGetActorObservationSync(life, out var sync) || sync.State != GoWorldThreatSyncState.Confirmed ||
                sync.WorldStateRevision != revision || sync.Sequence != ack.Sequence || sync.ObservationSha256 != ack.ObservationSha256)
                throw new GoActorProtocolException("Final dead NPC H4 acknowledgement changed");
            return ack;
        }
        catch (Exception error) { Close("Final NPC death observation failed: " + error.GetType().Name); throw; }
        finally
        {
            lock (_gate)
            {
                if (ReferenceEquals(_pump, pump)) _pump = null;
                pump.TrySetResult(true);
            }
        }
    }

    // No second RETIRE: ReplicaOnly already removed the transport binding.
    // The caller's bounded corpse lease is the exact local authority owner.
    internal void FinalizeRetiredCorpseWorldLife(Npc exactNpc, GameAggroFactsSource exactSource,
        GoWorldDirectLifeHandle life, ulong stream, bool replicaRetired, bool peerLost)
    {
        bool bound;
        lock (_gate)
        {
            bound = _actors.TryGetValue(exactNpc, out var binding);
            if (bound && binding!.Life != life) throw new GoActorProtocolException("Corpse binding life changed");
        }
        if (bound)
        {
            if (!peerLost) throw new GoActorProtocolException("Operational corpse retirement is not complete");
            DeprovisionWorldLifeAfterPeerLoss(exactNpc, life);
            return;
        }
        SourceBinding[] cohort;
        lock (_gate)
        {
            if ((!peerLost && (_closed || !replicaRetired || _pump != null || _retirement != null)) ||
                (peerLost && (!_closed || !_closeFinished)) || _sources.ContainsKey(exactNpc))
                throw new GoActorProtocolException("Corpse finalization requires transferred drained ownership");
            cohort = _sources.Values.ToArray();
        }
        if (life.Assignment != _assignment || life.Kind != GoActorKind.Npc || exactNpc.ObjId != life.ObjId || Scope(exactNpc) != _scope ||
            !ReferenceEquals(exactNpc.ParentWorld?.GetBaseUnit(life.ObjId), exactNpc) ||
            !ReferenceEquals(exactNpc.GameAggroFacts, exactSource) || !exactSource.Summary.OwnerDead ||
            exactSource.Summary.StreamId != stream || !exactSource.Summary.AuthorityAttached ||
            !exactSource.IsQuiescentForLifecycle(stream) || exactNpc.Hp > 0 ||
            (!peerLost && _directory.TryGetLive(_assignment.Endpoint, life.ObjId, out _)))
            throw new GoActorProtocolException("Corpse finalization exact Unit/source/life changed");
        if (peerLost && _directory.TryGetReady(_assignment.Endpoint, out var ready) && ready == _assignment)
            throw new GoActorProtocolException("Peer-loss corpse cleanup requires the old assignment withdrawn");
        foreach (var owner in cohort)
            if (!owner.Source.IsQuiescentForLifecycle(owner.RegisteredStream))
                throw new GoActorProtocolException("Corpse finalization requires quiescent surviving source leases");
        if (!exactNpc.GameActorLifeUnavailable && !exactNpc.TryBeginGameActorLifeEnd(stream))
            throw new GoActorProtocolException("Corpse cannot enter exact World ending state");
        if (!exactNpc.GameActorLifeEnded) CleanupWorldLife(exactNpc, stream, cohort);
    }

    private void UnlinkRetiredBindingLocked(ActorBinding binding)
    {
        _sources.Remove(binding.Unit);
        _actors.Remove(binding.Unit);
        // Bounded physical unlink on retirement only. Each normal pump copies
        // O(batch) references and never clones the complete cohort.
        var count = _sourceOrder.Count;
        for (var i = 0; i < count; ++i)
        {
            var source = _sourceOrder.Dequeue();
            if (!ReferenceEquals(source.Owner, binding)) _sourceOrder.Enqueue(source);
        }
        if (_observationActors == null) return;
        count = _observationActors.Count;
        for (var i = 0; i < count; ++i)
        {
            var actor = _observationActors.Dequeue();
            if (!ReferenceEquals(actor, binding)) _observationActors.Enqueue(actor);
        }
    }

    private async Task FinishRetirementAsync(GoWorldDirectLifeHandle life, GoActorBridgeRetireMode mode,
        ulong sourceStream, Task pump, TaskCompletionSource<GoActorBridgeRetirementResult> completion)
    {
        try
        {
            // The existing transport bounds this wait. No new pump can start
            // behind the membership barrier, and no monitor crosses an await.
            await pump.ConfigureAwait(false);
            lock (_gate)
                if (_closed) throw new GoPrivateActorClosedException("World bridge closed while retirement drained");
            var retired = await _directory.RetireAsync(life).ConfigureAwait(false);
            var context = retired.Context;
            if (!retired.Retired || retired.Live != null || context.Operation != GoActorOperation.Retire ||
                context.Epoch != life.Assignment.Epoch || context.Token != life.Token || context.ObjId != life.ObjId ||
                context.ActorKind != life.Kind || context.BodySha256 != life.SnapshotSha256)
                throw new GoActorProtocolException("World actor retirement receipt/life disagreement");
            lock (_gate)
            {
                if (_closed) throw new GoPrivateActorClosedException("World bridge closed before retirement publication");
                if (ReferenceEquals(_retirement, completion)) _retirement = null;
                completion.TrySetResult(new(life, mode, sourceStream, true));
            }
        }
        catch (Exception e)
        {
            Close("World actor retirement failed: " + e.GetType().Name);
            lock (_gate)
            {
                if (ReferenceEquals(_retirement, completion)) _retirement = null;
                completion.TrySetException(e);
            }
        }
        finally
        {
            lock (_gate)
                if (ReferenceEquals(_retirement, completion)) _retirement = null;
        }
    }
}
