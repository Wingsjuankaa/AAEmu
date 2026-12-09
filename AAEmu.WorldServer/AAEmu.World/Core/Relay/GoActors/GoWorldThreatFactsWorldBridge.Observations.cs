#nullable enable
using AAEmu.Game.Models.Game.Units;

namespace AAEmu.World.Core.Relay.GoActors;

public readonly record struct GoActorObservationPumpResult(int AcknowledgedActors, bool Busy, bool Closed, string Error);

public sealed partial class GoWorldThreatFactsWorldBridge
{
    // H4-only round robin references existing bindings. Each pump copies at most
    // its explicit batch, rather than cloning the complete actor dictionary.
    private Queue<ActorBinding>? _observationActors;
    private readonly record struct CapturedObservation(ActorBinding Binding, GoActorObservationValue Value, ulong Revision);

    private static GoActorObservationValue ObservationValue(GameActorObservationLabValue sample)
    {
        var flags = GoActorObservationFlags.None;
        if (sample.Dead) flags |= GoActorObservationFlags.Dead;
        if (sample.Visible) flags |= GoActorObservationFlags.Visible;
        if (sample.Stealth) flags |= GoActorObservationFlags.Stealth;
        if (sample.NoFight) flags |= GoActorObservationFlags.NoFight;
        if (sample.Returning) flags |= GoActorObservationFlags.Returning;
        return new(sample.Scope.RuntimeWorldId, GoActorObservationProtocolWire.WorldCoordinateFrame,
            flags, sample.Hp, sample.Mp, sample.Scale,
            new(sample.WorldPosition.X, sample.WorldPosition.Y, sample.WorldPosition.Z),
            new(sample.WorldRotationRadians.X, sample.WorldRotationRadians.Y, sample.WorldRotationRadians.Z));
    }

    // Caller owns scheduler quiescence during synchronous capture. No Unit is
    // mutated and no world/gameplay continuation is performed after the ACK.
    // This is the same pump ownership/drain boundary as threat-facts transport.
    public Task<GoActorObservationPumpResult> PumpObservationsAsync(int maxActors = 16)
        => PumpObservationsCoreAsync(maxActors, null);
    internal Task<GoActorObservationPumpResult> PumpObservationsAsync(int maxActors,
        Func<Unit, GoWorldDirectLifeHandle, ulong, GoActorObservationValue, Task> confirmed)
        => PumpObservationsCoreAsync(maxActors, confirmed);
    private async Task<GoActorObservationPumpResult> PumpObservationsCoreAsync(int maxActors,
        Func<Unit, GoWorldDirectLifeHandle, ulong, GoActorObservationValue, Task>? confirmed)
    {
        if (maxActors is < 1 or > 10000) throw new ArgumentOutOfRangeException(nameof(maxActors));
        ActorBinding[] selected;
        TaskCompletionSource<bool> pump;
        ulong membership;
        lock (_gate)
        {
            if (!GoActorProfiles.WorldState(_assignment.Profile) || _observationActors == null)
                throw new GoActorProtocolException("actor observations require an H4 bridge");
            if (_closed) return new(0, false, true, _error);
            if (_pump != null || _retirement != null) return new(0, true, false, "");
            membership = _membershipSerial;
            var count = Math.Min(maxActors, _observationActors.Count);
            if (count == 0) return new(0, false, false, "");
            selected = new ActorBinding[count];
            for (var i = 0; i < count; i++)
            {
                selected[i] = _observationActors.Dequeue();
                _observationActors.Enqueue(selected[i]);
            }
            _pump = pump = new(TaskCreationOptions.RunContinuationsAsynchronously);
        }
        var acknowledged = 0;
        var transportPending = false;
        CapturedObservation[]? captured = null;
        try
        {
            // Capture the complete bounded batch on the caller's scheduler
            // before the first await can resume execution on a network thread.
            captured = new CapturedObservation[selected.Length];
            for (var i = 0; i < selected.Length; i++)
            {
                var binding = selected[i];
                if (MembershipInterrupted(membership)) break;
                Validate(binding, binding.ObjId);
                BeforeWorldObservationCapture?.Invoke(binding.Unit, binding.Life);
                var sample = GameActorObservationLab.Capture(binding.Unit,
                    new(_scope.ParentWorldId, _scope.TransformInstanceId, checked((uint)_scope.ZoneId)));
                var kind = sample.Kind switch
                {
                    GameActorObservationKindLab.Player => GoActorKind.Player,
                    GameActorObservationKindLab.Npc => GoActorKind.Npc,
                    _ => throw new GoActorProtocolException("unsupported captured actor kind")
                };
                if (kind != binding.Life.Kind || sample.ObjId != binding.ObjId)
                    throw new GoActorProtocolException("captured observation life changed");
                Validate(binding, sample.ObjId);
                var value = ObservationValue(sample);
                ulong revision;
                lock (_gate)
                {
                    if (_closed || _membershipSerial != membership) break;
                    if (binding.ObservationRevision >= long.MaxValue)
                        throw new GoActorProtocolException("World observation revision exhausted");
                    revision = ++binding.ObservationRevision;
                }
                captured[i] = new(binding, value, revision);
            }
            foreach (var item in captured)
            {
                if (MembershipInterrupted(membership)) break;
                var binding = item.Binding;
                var value = item.Value;
                var revision = item.Revision;
                if (MembershipInterrupted(membership)) break;
                Validate(binding, binding.ObjId);
                transportPending = true;
                var ack = await _directory.ApplyActorObservationAsync(binding.Life, revision, value).ConfigureAwait(false);
                transportPending = false;
                if (MembershipInterrupted(membership)) break;
                Validate(binding, binding.ObjId);
                var life = new GoWorldThreatLife(binding.Life.Token, binding.ObjId, binding.Life.Kind, binding.Life.SnapshotSha256);
                if (ack.Life != life || ack.Epoch != _assignment.Epoch || ack.Endpoint != _assignment.Endpoint ||
                    ack.WorldStateRevision != revision || ack.RuntimeWorldId != value.RuntimeWorldId || ack.CoordinateFrame != value.CoordinateFrame ||
                    !_directory.TryGetActorObservationSync(binding.Life, out var sync) || sync.State != GoWorldThreatSyncState.Confirmed ||
                    sync.WorldStateRevision != revision || sync.Sequence != ack.Sequence || sync.ObservationSha256 != ack.ObservationSha256)
                    throw new GoActorProtocolException("actor observation confirmation withdrawn or mismatched");
                lock (_gate)
                {
                    if (_closed || _membershipSerial != membership) break;
                    acknowledged++;
                }
            }
            // Publish the complete bounded H4 batch BEFORE any decision fence.
            // Otherwise a proposal using the current Player revision is queued
            // behind this pump, which then advances that Player before commit.
            // Exact pair checks correctly reject every such acquisition.
            if (confirmed != null)
            {
                foreach (var item in captured)
                {
                    if (MembershipInterrupted(membership)) break;
                    var binding = item.Binding;
                    Validate(binding, binding.ObjId);
                    await confirmed(binding.Unit, binding.Life, item.Revision, item.Value).ConfigureAwait(false);
                    if (MembershipInterrupted(membership)) break;
                    Validate(binding, binding.ObjId);
                }
            }
        }
        catch (Exception e)
        {
            if (transportPending || !MembershipInterrupted(membership)) Close(e.GetType().Name + ": " + e.Message);
        }
        finally
        {
            Array.Clear(selected);
            if (captured != null) Array.Clear(captured);
            confirmed = null;
            lock (_gate)
            {
                pump.TrySetResult(true);
                _pump = null;
            }
        }
        lock (_gate) return new(acknowledged, false, _closed, _error);
    }
}
