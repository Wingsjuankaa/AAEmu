#nullable enable
using System.Text.Json;
using AAEmu.Game;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.World;

namespace AAEmu.World.Core.Relay.GoActors;

public sealed partial class GoZoneBackendHost
{
    private readonly Func<Npc, DateTime, bool, bool> _corpseHandler;
    private Func<Npc, DateTime, bool, bool>? _priorCorpseHandler;
    private bool _corpseHandlerInstalled;

    private void InstallCorpseHandlerLocked()
    {
        _priorCorpseHandler = WorldIntegration.TryHandleGoZoneNpcCorpse;
        WorldIntegration.TryHandleGoZoneNpcCorpse = _corpseHandler;
        _corpseHandlerInstalled = true;
    }

    private void ValidateCorpseHandlerOwnership()
    {
        if (_corpseHandlerInstalled && !ReferenceEquals(WorldIntegration.TryHandleGoZoneNpcCorpse, _corpseHandler))
            throw new InvalidOperationException("Backend corpse handler was replaced before registry detach");
    }

    private void RestoreCorpseHandler()
    {
        ValidateCorpseHandlerOwnership();
        if (!_corpseHandlerInstalled) return;
        WorldIntegration.TryHandleGoZoneNpcCorpse = _priorCorpseHandler;
        _priorCorpseHandler = null; _corpseHandlerInstalled = false;
    }

    private bool HandleNpcCorpse(Npc npc, DateTime originalDeadline, bool deathCompleted)
    {
        var world = npc.ParentWorld;
        if ((!ReferenceEquals(world, _world) || npc.Transform.ZoneId != Plan.Mapping.SpatialZoneId) &&
            !Registry.IsRuntimeScopeFenced(npc.Transform.ZoneId, world?.Id ?? npc.Transform.InstanceId))
            return _priorCorpseHandler?.Invoke(npc, originalDeadline, deathCompleted) ?? false;
        // A stopped/revoking Go scope is still claimed. Its exact owner keeps
        // cleanup or quarantine ownership; it must never fall back to Native.
        if (!ReferenceEquals(world, _world) || !Owner.TryHandleNpcCorpse(npc, originalDeadline, deathCompleted))
            throw new GoActorProtocolException("Fenced NPC corpse was not claimed by its exact World owner");
        return true;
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
        BirthRequest request;
        lock (_gate)
        {
            if (!_started || _stopping || _stopped || _workerFailure != null || !Plan.DeathRespawn)
                throw new GoPrivateActorClosedException("Automatic birth observer is not active");
            if (slot < 0 || slot >= Plan.InitialNpcSlots || !_birthTasks.TryGetValue(slot, out var existing))
                throw new ArgumentOutOfRangeException(nameof(slot));
            if (existing.Automatic && existing.Predecessor is { } predecessor && predecessor == previous)
                return existing.Completion.Task.WaitAsync(ct);
            if (existing.Published is not { } published || published != previous ||
                previous.Life.Assignment != Owner.Ticket.ActorAssignment || !Owner.HasClaimedNpcCorpse(previous.Life))
                throw new InvalidOperationException("Automatic birth requires the exact published life and completed Game corpse claim");
            request = new() { Automatic = true, Predecessor = previous, PreviousOperation = existing,
                ObservedReceipt = new(TaskCreationOptions.RunContinuationsAsynchronously) };
            _birthTasks[slot] = request;
        }
        _ = BirthAndCompleteAsync(slot, _birthStop.Token, request);
        _ = ObserveAutomaticBirthCompletionAsync(request.Completion.Task);
        return request.Completion.Task.WaitAsync(ct);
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
                    .Where(item => item.Value.Published is { } birth && SameObservedRef(actorRef, birth.ActorRef))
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
        _eventObserver?.Invoke(value);
    }

    private static bool SameObservedRef(JsonElement left, JsonElement right)
    {
        foreach (var key in new[] { "Epoch", "WorldToken", "Generation", "LocalSession", "ZoneID", "InstanceID", "ID", "Kind" })
            if (left.GetProperty(key).GetUInt64() != right.GetProperty(key).GetUInt64()) return false;
        return true;
    }
}
