#nullable enable
using System.Text.Json;
using AAEmu.Game;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.World;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.Char;

namespace AAEmu.World.Core.Relay.GoActors;

public sealed partial class GoZoneBackendHost
{
    private readonly Func<Npc, DateTime, bool, bool> _corpseHandler;
    private Func<Npc, DateTime, bool, bool>? _priorCorpseHandler;
    private bool _corpseHandlerInstalled;
    private readonly Action<GoWorldDirectLifeHandle, Task> _fullRetirementObserver;
    private bool _fullRetirementObserverInstalled;

    private void InstallCorpseHandlerLocked()
    {
        _priorCorpseHandler = WorldIntegration.TryHandleGoZoneNpcCorpse;
        WorldIntegration.TryHandleGoZoneNpcCorpse = _corpseHandler;
        _corpseHandlerInstalled = true;
        foreach (var zone in _zoneHosts.Where(z => z.Plan.DeathRespawn))
        {
            if (zone.Owner.FullWorldRetirementObserver != null)
                throw new InvalidOperationException("Backend owner retirement observer is already claimed");
            zone.Owner.FullWorldRetirementObserver = zone._fullRetirementObserver;
            zone._fullRetirementObserverInstalled = true;
        }
    }

    private void ValidateCorpseHandlerOwnership()
    {
        if (_zoneHosts.Any(z => z._fullRetirementObserverInstalled && !ReferenceEquals(z.Owner.FullWorldRetirementObserver, z._fullRetirementObserver)))
            throw new InvalidOperationException("Backend retirement observer was replaced before registry detach");
        if (_corpseHandlerInstalled && !ReferenceEquals(WorldIntegration.TryHandleGoZoneNpcCorpse, _corpseHandler))
            throw new InvalidOperationException("Backend corpse handler was replaced before registry detach");
    }

    private void RestoreCorpseHandler()
    {
        ValidateCorpseHandlerOwnership();
        foreach (var zone in _zoneHosts.Where(z => z._fullRetirementObserverInstalled))
        {
            zone.Owner.FullWorldRetirementObserver = null;
            zone._fullRetirementObserverInstalled = false;
        }
        if (!_corpseHandlerInstalled) return;
        WorldIntegration.TryHandleGoZoneNpcCorpse = _priorCorpseHandler;
        _priorCorpseHandler = null; _corpseHandlerInstalled = false;
    }

    private bool HandleNpcCorpse(Npc npc, DateTime originalDeadline, bool deathCompleted)
    {
        if (ReferenceEquals(npc.ParentWorld, _world) && _zonesBySpatial.TryGetValue(npc.Transform.ZoneId, out var zone))
            return zone.HandleZoneNpcCorpse(npc, originalDeadline, deathCompleted);
        if (Registry.IsRuntimeScopeFenced(npc.Transform.ZoneId, npc.ParentWorld?.Id ?? npc.Transform.InstanceId))
            throw new GoActorProtocolException("Fenced NPC corpse World changed");
        return _priorCorpseHandler?.Invoke(npc, originalDeadline, deathCompleted) ?? false;
    }

    private bool HandleZoneNpcCorpse(Npc npc, DateTime originalDeadline, bool deathCompleted)
    {
        var world = npc.ParentWorld;
        if ((!ReferenceEquals(world, _world) || npc.Transform.ZoneId != Plan.Mapping.SpatialZoneId) &&
            !Registry.IsRuntimeScopeFenced(npc.Transform.ZoneId, world?.Id ?? npc.Transform.InstanceId))
            return _priorCorpseHandler?.Invoke(npc, originalDeadline, deathCompleted) ?? false;
        // A stopped/revoking Go scope is still claimed. Its exact owner keeps
        // cleanup or quarantine ownership; it must never fall back to Native.
        if (!ReferenceEquals(world, _world) || !Owner.TryHandleNpcCorpse(npc, originalDeadline, deathCompleted))
            throw new GoActorProtocolException("Fenced NPC corpse was not claimed by its exact World owner");
        // Capture the exact pending full-retirement Task while the certified
        // death tail still owns World. Its lease can disappear before stdout
        // reports H4. Only the bounded request cache is installed synchronously;
        // BirthAndCompleteAsync yields before any dispatcher/transport wait.
        if (deathCompleted && Plan.DeathRespawn)
        {
            List<(int Slot, GoZoneBackendHostBirth Birth)> candidates;
            lock (_gate)
                candidates = !_started || _stopping ? [] : _birthTasks
                    .Where(item => Plan.IsDeathRespawnSlot(item.Key) && item.Value.Published is { } birth && birth.ObjId == npc.ObjId)
                    .Select(item => (item.Key, item.Value.Published!.Value)).ToList();
            foreach (var (slot, birth) in candidates)
                if (Owner.HasClaimedNpcCorpse(birth.Life))
                    try { _ = BeginAutomaticNpcBirthAsync(slot, birth); }
                    catch (GoPrivateActorClosedException)
                    {
                        lock (_gate) if (!_stopping && !_stopped) throw;
                    }
        }
        return true;
    }

    private void HandleFullWorldRetirementReservation(GoWorldDirectLifeHandle life, Task exactRetirement)
    {
        ArgumentNullException.ThrowIfNull(exactRetirement);
        int slot; GoZoneBackendHostBirth previous;
        lock (_gate)
        {
            // Stop owns the queued retirement through Owner.Drain. Declining a
            // new automatic observer must not fault its readiness barrier and
            // close TCP before Worker.Stop has sent its graceful cancellation.
            if (_stopping || _stopped) return;
            if (!_started || _workerFailure != null || !Plan.DeathRespawn || life.Assignment != Owner.Ticket.ActorAssignment)
                throw new GoPrivateActorClosedException("Backend retirement observation is not active");
            var candidates = _birthTasks.Where(item => item.Value.Published is { } birth && birth.Life == life ||
                item.Value.Automatic && item.Value.Predecessor is { } old && old.Life == life).ToArray();
            if (candidates.Length != 1)
                throw new GoActorProtocolException("Full retirement requires one exact published slot life");
            slot = candidates[0].Key;
            if (!Plan.IsDeathRespawnSlot(slot)) return;
            previous = candidates[0].Value.Automatic && candidates[0].Value.Predecessor is { } predecessor && predecessor.Life == life
                ? predecessor : candidates[0].Value.Published!.Value;
        }
        // Owner invokes this outside its monitor, before the reserved Work may
        // enter RetireAsync. Install the bounded cache synchronously; the existing
        // Automatic continuation yields before dispatching or awaiting anything.
        try { _ = BeginAutomaticNpcBirthAsync(slot, previous, exactRetirement); }
        catch (GoPrivateActorClosedException)
        {
            lock (_gate) if (!_stopping && !_stopped) throw;
        }
    }

    // This observes a birth issued by Go's native-qualified population queue.
    // No request_birth control is sent, and caller cancellation cancels only
    // that caller's wait. The tracked operation remains joined by Stop.
    public Task<GoZoneBackendHostBirth> WaitForAutomaticNpcBirthAsync(int slot, GoZoneBackendHostBirth previous,
        CancellationToken ct = default)
    {
        if (WorldMutationGate.IsAnyEnteredByCurrentThread)
            throw new InvalidOperationException("Automatic birth observation must run outside World mutation gates");
        ct.ThrowIfCancellationRequested();
        return BeginAutomaticNpcBirthAsync(slot, previous).WaitAsync(ct);
    }

    // Internal certified-tail/reserved-Work admission may run under World; no
    // World mutation or await runs inline. Public waits remain outside gates.
    private Task<GoZoneBackendHostBirth> BeginAutomaticNpcBirthAsync(int slot, GoZoneBackendHostBirth previous,
        Task? reservedFullRetirement = null)
    {
        BirthRequest request;
        lock (_gate)
        {
            if (!_started || _stopping || _stopped || _workerFailure != null || !Plan.DeathRespawn)
                throw new GoPrivateActorClosedException("Automatic birth observer is not active");
            if (!Plan.IsDeathRespawnSlot(slot) || !_birthTasks.TryGetValue(slot, out var existing))
                throw new ArgumentOutOfRangeException(nameof(slot));
            if (existing.Automatic && existing.Predecessor is { } predecessor && predecessor == previous)
                return existing.Completion.Task;
            if (existing.Published is not { } published || published != previous ||
                previous.Life.Assignment != Owner.Ticket.ActorAssignment ||
                (reservedFullRetirement == null && !Owner.HasClaimedNpcCorpse(previous.Life)))
                throw new InvalidOperationException("Automatic birth requires exact published life and certified corpse or reserved full-retirement Work");
            var fullRetirement = reservedFullRetirement;
            if (fullRetirement == null) _ = Owner.TryGetForcedNpcCorpseRetirement(previous.Life, out fullRetirement);
            request = new() { Automatic = true, Predecessor = previous, PreviousOperation = existing,
                ForcedWorldRetirement = fullRetirement,
                ObservedReceipt = new(TaskCreationOptions.RunContinuationsAsynchronously) };
            _birthTasks[slot] = request;
        }
        _ = BirthAndCompleteAsync(slot, _birthStop.Token, request);
        _ = ObserveAutomaticBirthCompletionAsync(request.Completion.Task);
        return request.Completion.Task;
    }

    private async Task ObserveAutomaticBirthCompletionAsync(Task<GoZoneBackendHostBirth> completion)
    {
        try { await completion.ConfigureAwait(false); }
        catch (Exception failure)
        {
            lock (_gate)
                if (!_stopping && !_stopped) _workerFailure ??= failure;
        }
    }

    private async Task WaitForForcedWorldRetirementAsync(GoZoneBackendHostBirth previous, Task exactRetirement, CancellationToken ct)
    {
        // This is the original queued RetireNpcAsync operation, captured from
        // its exact reservation or the completed-death lease. Success includes World life end,
        // normal removal, exact RETIRE ACK and lease unlink; no terminal ledger.
        await exactRetirement.WaitAsync(ct).ConfigureAwait(false);
        while (true)
        {
            ct.ThrowIfCancellationRequested(); ThrowWorkerFailure();
            var ready = false;
            await DispatchAsync(() =>
            {
                var normal = Reservation.Normal;
                if (normal == null || !Registry.IsCurrent(Reservation, normal) || Owner.HasClaimedNpcCorpse(previous.Life))
                    throw new GoActorProtocolException("Forced predecessor did not finish exact World ownership cleanup");
                var hasLive = Directory.TryGetLive(previous.Life.Assignment.Endpoint, previous.ObjId, out var live);
                if (hasLive && (live.Assignment != previous.Life.Assignment || live.Token <= previous.Life.Token))
                    throw new GoActorProtocolException("Forced predecessor still resolves its old actor life");
                var unit = _world!.GetBaseUnit(previous.ObjId);
                if (unit == null && !hasLive && !normal.Units.TryGet(previous.ObjId, out _)) { ready = true; return; }
                if (unit is Unit ended && ended.GameActorLifeEnded)
                    throw new GoActorProtocolException("Ended predecessor remains indexed after full retirement");
                // The allocator may already have reused the number for B (or
                // another admitted actor). Require a newer exact live binding,
                // never insist that the integer remain unused until this wait.
                if (hasLive && unit is Unit current && ReferenceEquals(current.ParentWorld, _world) && !current.GameActorLifeUnavailable)
                {
                    var fresh = GoWorldDirectLifeHandle.From(live);
                    if ((unit is Npc && fresh.Kind == GoActorKind.Npc) || (unit is Character && fresh.Kind == GoActorKind.Player))
                    {
                        if (unit is Npc && (!normal.Units.TryGet(previous.ObjId, out var raw) || raw == null || raw.Length != 78)) return;
                        ready = true;
                    }
                }
            }).ConfigureAwait(false);
            if (ready) return;
            var state = Owner.Summary;
            if (state.Revoking || state.Closed) throw new GoPrivateActorClosedException("Backend closed while full predecessor retirement published");
            await Task.Delay(5, ct).ConfigureAwait(false);
        }
    }

    private async Task WaitForOperationalCorpseAsync(int slot, GoZoneBackendHostBirth previous, CancellationToken ct)
    {
        while (true)
        {
            ct.ThrowIfCancellationRequested(); ThrowWorkerFailure();
            var ready = false;
            await DispatchAsync(() =>
            {
                if (!Owner.HasClaimedNpcCorpse(previous.Life))
                    throw new GoActorProtocolException("Automatic predecessor lost its exact World corpse lease");
                if (!Owner.TryGetOperationallyRetiredCorpse(previous.Life, out var corpse)) return;
                if (corpse.ObjId != previous.ObjId || !corpse.IsDead || corpse.GameActorLifeEnded ||
                    !ReferenceEquals(corpse.ParentWorld, _world) || !ReferenceEquals(_world!.GetBaseUnit(previous.ObjId), corpse) ||
                    Directory.TryGetLive(previous.Life.Assignment.Endpoint, previous.ObjId, out _))
                    throw new GoActorProtocolException("Automatic predecessor is not an exact retained World-only corpse");
                var normal = Reservation.Normal;
                if (normal == null || !Registry.IsCurrent(Reservation, normal) || !normal.Units.TryGet(previous.ObjId, out var raw) || raw == null || raw.Length != 78 ||
                    GoActorDigest.Hash(raw) != Plan.InitialNpcSpawns[slot].RequestSha256())
                    throw new GoActorProtocolException("Automatic predecessor lost its retained normal corpse body");
                ready = true;
            }).ConfigureAwait(false);
            if (ready) return;
            await Task.Delay(5, ct).ConfigureAwait(false);
        }
    }

    private void ObserveWorkerEvent(JsonElement value)
    {
        // A shared stdout ring is routed by exact owner key before inspecting a
        // zone-local slot. Slot0 is independent for every admitted owner.
        if (value.TryGetProperty("owner_zone_id", out var owner) &&
            value.TryGetProperty("normal_instance_id", out var instance) &&
            _zonesByKey.TryGetValue(new(owner.GetUInt32(), instance.GetUInt32()), out var zone))
            zone.ObserveZoneWorkerEvent(value);
        _eventObserver?.Invoke(value);
    }

    private void ObserveZoneWorkerEvent(JsonElement value)
    {
        // Detached diagnostic input can wake an observer, not authorize World
        // mutation. Completed Game claim, full Life, ticket and raw publication
        // are checked independently before any receipt is published.
        if (Plan.DeathRespawn && value.TryGetProperty("actor", out var actor) &&
            actor.TryGetProperty("HasObservation", out var has) && has.ValueKind == JsonValueKind.True &&
            actor.TryGetProperty("Observation", out var observation) &&
            ((GoActorObservationFlags)observation.GetProperty("State").GetProperty("Flags").GetUInt32() & GoActorObservationFlags.Dead) != 0)
        {
            var actorRef = actor.GetProperty("Actor").GetProperty("Ref");
            List<(int Slot, GoZoneBackendHostBirth Birth)> candidates;
            lock (_gate)
                candidates = !_started || _stopping ? [] : _birthTasks
                    .Where(item => Plan.IsDeathRespawnSlot(item.Key) && item.Value.Published is { } birth && SameObservedRef(actorRef, birth.ActorRef))
                    .Select(item => (item.Key, item.Value.Published!.Value)).ToList();
            foreach (var (slot, birth) in candidates)
                if (Owner.HasClaimedNpcCorpse(birth.Life))
                    try { _ = WaitForAutomaticNpcBirthAsync(slot, birth, CancellationToken.None); }
                    catch (GoPrivateActorClosedException)
                    {
                        lock (_gate) if (!_stopping && !_stopped) throw;
                    }
        }
        if (Plan.DeathRespawn && value.TryGetProperty("kind", out var kind) && kind.GetString() == "birth_committed")
        {
            lock (_gate)
            {
                var slot = value.GetProperty("birth").GetProperty("slot").GetInt32();
                if (!_stopping && !_stopped && _birthTasks.TryGetValue(slot, out var request) &&
                    request.Automatic && request.ObservedReceipt is { } observed &&
                    MatchesBirthReceipt(value, slot, Plan.InitialNpcSpawns[slot], Plan.InitialNpcSpawns[slot].RequestSha256(), request.Predecessor))
                    observed.TrySetResult(value.Clone());
            }
        }
    }

    private static bool SameObservedRef(JsonElement left, JsonElement right)
    {
        foreach (var key in new[] { "Epoch", "WorldToken", "Generation", "LocalSession", "ZoneID", "InstanceID", "ID", "Kind" })
            if (left.GetProperty(key).GetUInt64() != right.GetProperty(key).GetUInt64()) return false;
        return true;
    }
}
