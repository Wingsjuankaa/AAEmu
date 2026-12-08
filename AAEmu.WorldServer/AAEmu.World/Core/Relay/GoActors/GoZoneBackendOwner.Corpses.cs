#nullable enable
using System.Diagnostics;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.World;
using AAEmu.World.Core.Packets.Wz;

namespace AAEmu.World.Core.Relay.GoActors;

public readonly record struct GoZoneBackendCorpseSummary(int Count, int Retired, int Pending,
    long Expired, GoWorldDirectLifeHandle LastExpiredLife);
public readonly record struct GoZoneBackendCorpseSnapshot(GoWorldDirectLifeHandle Life, DateTime Despawn,
    DateTime DeathCompletedUtc, long DeathCompletedTimestamp, ulong DeadObservationRevision,
    bool GoReplicaRetired, bool GameLifeEnded, bool Released);

public sealed partial class GoZoneBackendOwner
{
    // One bounded World ownership ledger, not another Go actor/replica store.
    // The original Birth remains the sole ObjectId release owner until expiry.
    private sealed class CorpseWorldLease(Birth birth, DateTime despawn)
    {
        internal readonly Birth Birth = birth;
        internal readonly GoWorldDirectLifeHandle Life = birth.Life;
        internal readonly DateTime DeathCompletedUtc = DateTime.UtcNow;
        internal readonly long DeathCompletedTimestamp = Stopwatch.GetTimestamp();
        internal DateTime Despawn = despawn;
        internal ulong DeadObservationRevision;
        internal bool GoReplicaRetired, WorldLifeEnded;
    }
    private readonly Dictionary<GoWorldDirectLifeHandle, CorpseWorldLease> _corpses = [];
    private readonly Queue<CorpseWorldLease> _corpseOrder = new();
    private bool _corpseFaultQueued;
    private long _corpsesExpired;
    private GoWorldDirectLifeHandle _lastExpiredCorpse;
    private int CorpseCapacity => _reservation.Options.CorpseCapacity == 0 ? _reservation.Options.Capacity : _reservation.Options.CorpseCapacity;

    public GoZoneBackendCorpseSummary CorpseSummary
    {
        get { lock (_gate) { var retired = _corpses.Values.Count(c => c.GoReplicaRetired);
            return new(_corpses.Count, retired, _corpses.Count - retired, _corpsesExpired, _lastExpiredCorpse); } }
    }
    public GoZoneBackendCorpseSnapshot[] GetCorpseSnapshots()
    {
        lock (_gate) return _corpses.Values.Select(c => new GoZoneBackendCorpseSnapshot(c.Life, c.Despawn,
            c.DeathCompletedUtc, c.DeathCompletedTimestamp, c.DeadObservationRevision,
            c.GoReplicaRetired, c.WorldLifeEnded, c.Birth.Released)).ToArray();
    }
    public bool HasClaimedNpcCorpse(GoWorldDirectLifeHandle life)
    { lock (_gate) return _corpses.ContainsKey(life); }
    internal bool TryGetOperationallyRetiredCorpse(GoWorldDirectLifeHandle life, out Npc exactNpc)
    {
        lock (_gate)
            if (_corpses.TryGetValue(life, out var corpse) && corpse.GoReplicaRetired && !corpse.WorldLifeEnded &&
                !corpse.Birth.Released && corpse.Birth.Npc is { } npc)
            { exactNpc = npc; return true; }
        exactNpc = null!; return false;
    }

    // Host captures this already-reserved Work synchronously at the completed
    // Game tail, before full removal can forget the bounded corpse lease.
    internal bool TryGetForcedNpcCorpseRetirement(GoWorldDirectLifeHandle life, out Task exactRetirement)
    {
        lock (_gate)
            if (_corpses.TryGetValue(life, out var corpse) && corpse.Life == life && corpse.Birth.Life == life &&
                !corpse.GoReplicaRetired && !corpse.WorldLifeEnded && !corpse.Birth.Released &&
                corpse.Birth.ForcedFullRetirement && corpse.Birth.FullWorldRetirementTask is { IsCompleted: false } retirement &&
                _births.TryGetValue(life.ObjId, out var birth) && ReferenceEquals(birth, corpse.Birth))
            { exactRetirement = retirement; return true; }
        exactRetirement = null!; return false;
    }

    // Called ONLY on Game's World thread, at the completed DoDie tail or its
    // original loot deadline update. Never start a consumer or await here:
    // original Game fact mutation scopes may still be active on this stack.
    public bool TryHandleNpcCorpse(Npc exactNpc, DateTime originalDespawn, bool deathCompleted = true)
    {
        ArgumentNullException.ThrowIfNull(exactNpc);
        if (Ticket.ActorAssignment.Profile != GoActorProfile.SceneV6) return false;
        lock (_gate)
        {
            var old = _corpses.Values.FirstOrDefault(c => ReferenceEquals(c.Birth.Npc, exactNpc));
            if (old != null)
            {
                if (!_revoking && !old.WorldLifeEnded && !old.Birth.Released)
                {
                    try
                    {
                        if (_reservation.World.MutationGate?.IsEnteredByCurrentThread != true || originalDespawn.Kind != DateTimeKind.Utc ||
                            originalDespawn == DateTime.MinValue || originalDespawn == DateTime.MaxValue)
                            throw new GoActorProtocolException("Corpse deadline update requires its original World admission");
                        ValidateCorpseOnWorld(old);
                        old.Despawn = originalDespawn;
                    }
                    catch (Exception error) { QueueCorpseFailureLocked(old.Birth, error); }
                }
                return true; // Ownership never falls back while stopping/ending.
            }
            if (!_births.TryGetValue(exactNpc.ObjId, out var birth) || !ReferenceEquals(birth.Npc, exactNpc)) return false;
            if (_revoking || _closed) { birth.RetireRequested = true; return true; }
            // DropLoot can update an empty container inside base.DoDie, before
            // the outer NPC reward/cleanup tail has completed. Claim the scope
            // but do not invent a completed death/deadline or enqueue it yet.
            if (!deathCompleted) return true;
            try
            {
                var forcedFull = birth.ForcedFullRetirement && birth.RetireRequested &&
                    birth.FullWorldRetirementTask is { IsCompleted: false };
                if (!WorldMutationGate.IsAnyEnteredByCurrentThread || _reservation.World.MutationGate?.IsEnteredByCurrentThread != true ||
                    !birth.Live || !birth.Bound || (!forcedFull && (birth.Retiring || birth.RetireRequested)) || birth.Source == null ||
                    birth.Life.Assignment != Ticket.ActorAssignment || birth.Life.Kind != GoActorKind.Npc ||
                    !ReferenceEquals(exactNpc.ParentWorld, _reservation.World) ||
                    !ReferenceEquals(_reservation.World.GetBaseUnit(birth.Id), exactNpc) ||
                    !ReferenceEquals(exactNpc.GameAggroFacts, birth.Source) || birth.Source.Summary.StreamId != birth.Stream ||
                    exactNpc.GameActorLifeUnavailable || exactNpc.Hp > 0 || originalDespawn == DateTime.MinValue ||
                    originalDespawn == DateTime.MaxValue || originalDespawn.Kind != DateTimeKind.Utc)
                    throw new GoActorProtocolException("Game corpse claim requires the exact completed dead World NPC/source/life");
                if (_corpses.Count >= CorpseCapacity) throw new GoActorProtocolException("Bounded World corpse ownership is full");
                var corpse = new CorpseWorldLease(birth, originalDespawn);
                // An explicit full-removal Work already owns the FIFO position.
                // Do not enqueue a second retirement or downgrade it to ReplicaOnly.
                if (!forcedFull)
                    _ = QueueWorkLocked(() => RetireCorpseReplicaAsync(corpse), false, out _, deferStart: true);
                _corpses.Add(corpse.Life, corpse); _corpseOrder.Enqueue(corpse);
                birth.Corpse = corpse; birth.RetireRequested = true;
            }
            catch (Exception error)
            {
                // Still claim the Go scope. One reserved failure follows older
                // admitted work and revokes outside the Game mutation stack.
                QueueCorpseFailureLocked(birth, error);
            }
            return true;
        }
    }
    private void QueueCorpseFailureLocked(Birth birth, Exception error)
    {
        if (!_corpseFaultQueued)
        {
            _ = QueueWorkLocked(() => Task.FromException(error), true, out _, deferStart: true);
            _corpseFaultQueued = true;
        }
        birth.RetireRequested = true;
    }

    private void ValidateCorpseOnWorld(CorpseWorldLease corpse)
    {
        var birth = corpse.Birth; var npc = birth.Npc;
        if (npc == null || birth.Source == null || birth.Life != corpse.Life || birth.Id != corpse.Life.ObjId ||
            !ReferenceEquals(npc.ParentWorld, _reservation.World) || !ReferenceEquals(_reservation.World.GetBaseUnit(birth.Id), npc) ||
            !ReferenceEquals(npc.GameAggroFacts, birth.Source) || birth.Source.Summary.StreamId != birth.Stream ||
            !birth.Source.Summary.AuthorityAttached || !birth.Source.Summary.OwnerDead || npc.Hp > 0)
            throw new GoActorProtocolException("World corpse exact reference/source/life changed");
        lock (_gate)
            if (!_corpses.TryGetValue(corpse.Life, out var current) || !ReferenceEquals(current, corpse))
                throw new GoActorProtocolException("World corpse lease no longer owned");
    }
    private void ValidateDeathClaimOnWorld(Unit unit, GoWorldDirectLifeHandle life)
    {
        if (unit is not Npc npc || npc.Hp > 0) return;
        lock (_gate)
            if (!_corpses.TryGetValue(life, out var corpse) || corpse.Birth.Life != life ||
                !ReferenceEquals(corpse.Birth.Npc, npc) || corpse.Birth.Source == null ||
                !ReferenceEquals(npc.GameAggroFacts, corpse.Birth.Source))
                throw new GoActorProtocolException("Dead Scene NPC has no exact completed Game death/corpse claim");
    }

    private async Task RetireCorpseReplicaAsync(CorpseWorldLease corpse)
    {
        var birth = corpse.Birth;
        RequireCurrent();
        await CancelSceneSkillAsync(birth).ConfigureAwait(false);
        Task<GoActorObservationAck>? observation = null;
        await _reservation.DispatchWorld(() => {
            RequireCurrent(); ValidateCorpseOnWorld(corpse);
            observation = _bridge.ObserveFinalNpcDeathAsync(birth.Npc!, corpse.Life);
        }).ConfigureAwait(false);
        var dead = await observation!.ConfigureAwait(false);
        RequireCurrent();
        lock (_gate) { corpse.DeadObservationRevision = dead.WorldStateRevision; birth.Retiring = true; }
        Task<GoActorBridgeRetirementResult>? retirement = null;
        await _reservation.DispatchWorld(() => {
            RequireCurrent(); ValidateCorpseOnWorld(corpse);
            var npc = birth.Npc!;
            if (!npc.AggroTable.IsEmpty) throw new GoActorProtocolException("Game death left canonical outgoing aggro");
            // Game DoDie cleared rows/reverse links. Release only the dead
            // caster's Scene references, never the canonical Character target.
            if (npc.CurrentAggroTarget != null) npc.CurrentAggroTarget = null;
            if (npc.CurrentTarget != null) npc.SetTarget(null);
            npc.IsInBattle = false;
            birth.SceneTarget = default; birth.SceneTargetActive = false;
            retirement = _bridge.RetireActorAsync(npc, corpse.Life, GoActorBridgeRetireMode.ReplicaOnly);
        }).ConfigureAwait(false);
        var result = await retirement!.ConfigureAwait(false);
        RequireCurrent();
        if (!result.Retired || result.Life != corpse.Life || result.Mode != GoActorBridgeRetireMode.ReplicaOnly ||
            result.SourceStream != birth.Stream || _directory.TryGetLive(Ticket.ActorAssignment.Endpoint, birth.Id, out _))
            throw new GoActorProtocolException("Corpse operational retirement receipt changed");
        lock (_gate)
        {
            if (_revoking || _closed || !_births.TryGetValue(birth.Id, out var current) || !ReferenceEquals(current, birth))
                throw new GoPrivateActorClosedException("Corpse operational retirement lost its current owner");
            _births.Remove(birth.Id); --_reservedBirths;
            if (birth.PendingDescriptor) _descriptors.Remove(birth.Descriptor);
            birth.PendingDescriptor = false; // The corpse can never clear a later birth's pending descriptor.
            corpse.GoReplicaRetired = true;
            // The lease keeps birth.Npc/source/ObjectId. Do NOT Forget/Delete,
            // remove normal bookkeeping or finalize Game life at replica ACK.
        }
    }

    private async Task ExpireCorpsesAsync(int maxActors)
    {
        CorpseWorldLease[] selected;
        lock (_gate)
        {
            var count = Math.Min(maxActors, _corpseOrder.Count);
            selected = new CorpseWorldLease[count];
            for (var i = 0; i < count; ++i) selected[i] = _corpseOrder.Dequeue();
        }
        try
        {
            if (selected.Length == 0) return;
            await _reservation.DispatchWorld(() => {
                RequireCurrent();
                foreach (var corpse in selected)
                {
                    lock (_gate) if (!_corpses.ContainsKey(corpse.Life)) continue;
                    ValidateCorpseOnWorld(corpse);
                    var npc = corpse.Birth.Npc!;
                    lock (_gate) corpse.Despawn = npc.Despawn; // Honor the actual original loot-updated deadline.
                    if (!corpse.GoReplicaRetired || npc.Despawn > DateTime.UtcNow) continue;
                    FinalizeCorpseOnWorld(corpse, peerLost: false);
                }
            }).ConfigureAwait(false);
        }
        finally
        {
            lock (_gate)
                foreach (var corpse in selected)
                    if (_corpses.TryGetValue(corpse.Life, out var current) && ReferenceEquals(current, corpse)) _corpseOrder.Enqueue(corpse);
            Array.Clear(selected);
        }
    }

    private void FinalizeCorpseOnWorld(CorpseWorldLease corpse, bool peerLost)
    {
        var birth = corpse.Birth;
        if (!birth.Released)
        {
            var npc = birth.Npc ?? throw new GoActorProtocolException("Corpse Unit released before World cleanup");
            if (!npc.GameActorLifeEnded)
            {
                ValidateCorpseOnWorld(corpse);
                try { _bridge.FinalizeRetiredCorpseWorldLife(npc, birth.Source!, corpse.Life, birth.Stream, corpse.GoReplicaRetired, peerLost); }
                finally { lock (_gate) corpse.WorldLifeEnded = npc.GameActorLifeEnded; }
            }
            if (!npc.GameActorLifeEnded) throw new GoActorProtocolException("Corpse World life did not finalize");
            lock (_gate) corpse.WorldLifeEnded = true;
            ClearSceneReferencesAfterNpcLifeEnd(birth);
            DeleteAndRelease(birth);
            if (!peerLost) _normal.SendPacket(new WZUnitRemovedPacket(birth.Id));
        }
        lock (_gate)
        {
            _corpses.Remove(corpse.Life);
            if (!peerLost)
            {
                if (_corpsesExpired < long.MaxValue) ++_corpsesExpired;
                _lastExpiredCorpse = corpse.Life;
            }
        }
        Forget(birth); // Last exact references disappear only after World delete/release.
    }

    private void CompleteForcedCorpseRetirement(CorpseWorldLease corpse)
    {
        lock (_gate)
        {
            var birth = corpse.Birth;
            if (!birth.ForcedFullRetirement || birth.FullWorldRetirementTask == null || !corpse.WorldLifeEnded ||
                !birth.Released || corpse.GoReplicaRetired || !_corpses.TryGetValue(corpse.Life, out var current) ||
                !ReferenceEquals(current, corpse))
                throw new GoActorProtocolException("Forced corpse completion lost its exact full-removal ownership");
            _corpses.Remove(corpse.Life);
            // ExpireCorpses may hold this lease outside the physical queue. Its
            // finally requeues only still-owned leases, so no tombstone remains.
            var count = _corpseOrder.Count;
            for (var i = 0; i < count; ++i)
            {
                var queued = _corpseOrder.Dequeue();
                if (!ReferenceEquals(queued, corpse)) _corpseOrder.Enqueue(queued);
            }
            // Explicit full removal is not natural corpse expiry.
        }
    }

    private async Task CleanupCorpsesAsync(List<Exception> failures)
    {
        CorpseWorldLease[] corpses; lock (_gate) corpses = _corpses.Values.ToArray();
        try
        {
            if (corpses.Length == 0) return;
            await _reservation.DispatchWorld(() => {
                foreach (var corpse in corpses)
                    try { FinalizeCorpseOnWorld(corpse, peerLost: true); }
                    catch (Exception error) { failures.Add(error); } // Keep exact repair ownership.
            }).ConfigureAwait(false);
        }
        finally
        {
            Array.Clear(corpses);
            lock (_gate) { _corpseOrder.Clear(); foreach (var corpse in _corpses.Values) _corpseOrder.Enqueue(corpse); }
        }
    }
}
