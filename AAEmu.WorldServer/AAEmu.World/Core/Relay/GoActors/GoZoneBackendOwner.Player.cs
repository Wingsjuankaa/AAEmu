#nullable enable
using AAEmu.Commons.Network;
using AAEmu.Game.Core.Packets.G2C;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.Units;

namespace AAEmu.World.Core.Relay.GoActors;

public sealed partial class GoZoneBackendOwner
{
    // Only queued/in-flight operations hold this reference. The bridge remains
    // the single actor binding store; completed public Tasks contain values.
    private sealed class PlayerOperation(Character unit)
    {
        internal Character? Unit = unit;
    }

    public Task<GoWorldDirectLifeHandle> AdmitPlayerAsync(GoZoneBackendTicket expectedTicket, Character exactCharacter)
    {
        ArgumentNullException.ThrowIfNull(exactCharacter);
        RequirePlayerTicket(expectedTicket);
        var operation = new PlayerOperation(exactCharacter);
        var completion = new TaskCompletionSource<GoWorldDirectLifeHandle>(TaskCreationOptions.RunContinuationsAsynchronously);
        try { _ = Enqueue(() => AdmitPlayerCoreAsync(expectedTicket, operation, completion)); }
        catch { operation.Unit = null; throw; }
        return completion.Task;
    }

    private async Task AdmitPlayerCoreAsync(GoZoneBackendTicket expectedTicket, PlayerOperation operation,
        TaskCompletionSource<GoWorldDirectLifeHandle> completion)
    {
        byte[]? body = null;
        uint id = 0;
        GoActorStatContext stats = default;
        GoWorldDirectLifeHandle result = default;
        Exception? failure = null;
        var transportStarted = false;
        var failOwner = false;
        try
        {
            await _reservation.DispatchWorld(() =>
            {
                RequirePlayerTicket(expectedTicket);
                var player = operation.Unit ?? throw new GoActorProtocolException("Player operation released");
                var captured = CaptureBackendPlayer(player);
                _bridge.PreflightActorAdmission(player);
                if (_directory.TryGetLive(Ticket.ActorAssignment.Endpoint, captured.ObjId, out _))
                    throw new GoActorProtocolException("Player id already has an actor life");
                id = captured.ObjId;
                var stream = new PacketStream();
                // Explicit WORLD placement from the ORIGINAL current transform,
                // not a fixture placement, normal-channel shift or template pose.
                new SCUnitStatePacket(player).WriteWzBody(stream, captured.WorldPosition, null);
                if (stream.Count is < 1 or > GoActorProtocolWire.MaxBodyBytes)
                    throw new GoActorProtocolException("Player original snapshot frame budget");
                body = stream.GetBytes();
                stats = GoActorStatContext.FromWorldGetters(player.AggroMul, player.IncomingAggroMul);
                GoActorProtocolWire.ValidateStats(stats);
                if (CaptureBackendPlayer(player).ObjId != id)
                    throw new GoActorProtocolException("Player identity changed during original serialization");
            }).ConfigureAwait(false);
            RequirePlayerTicket(expectedTicket);
            transportStarted = true;
            var admitted = await _directory.BeginAsync(Ticket.ActorAssignment, GoActorKind.Player, id, body!, stats).ConfigureAwait(false);
            if (admitted.Live is not { } live || admitted.Retired || live.Assignment != Ticket.ActorAssignment ||
                live.ObjId != id || live.Kind != GoActorKind.Player || live.Token == 0 ||
                live.SnapshotSha256 != GoActorDigest.Hash(body!))
                throw new GoActorProtocolException("Player admission receipt does not confirm this snapshot/life");
            result = GoWorldDirectLifeHandle.From(live);
            await _reservation.DispatchWorld(() =>
            {
                RequirePlayerTicket(expectedTicket);
                var player = operation.Unit ?? throw new GoActorProtocolException("Player operation released");
                ValidateBackendPlayerLife(player, result);
                _bridge.RegisterActor(player, result);
                // No source, authority reservation, second Player store, normal
                // spawn frame or Game mutation is created for this Character.
                RequirePlayerTicket(expectedTicket);
            }).ConfigureAwait(false);
        }
        catch (Exception error) { failure = error; failOwner = transportStarted || error is not GoActorProtocolException; }
        finally { operation.Unit = null; body = null; }

        lock (_gate)
        {
            if (failure == null && (_revoking || _closed)) failure = new GoPrivateActorClosedException("Backend revoked before Player publication");
            if (failure == null) completion.TrySetResult(result);
        }
        if (failure != null)
        {
            completion.TrySetException(failure);
            _ = completion.Task.Exception;
            // Before BEGIN, invalid scope/capacity/duplicate input is a local
            // rejection. An uncertain admission after BEGIN revokes the owner.
            if (failOwner || transportStarted) System.Runtime.ExceptionServices.ExceptionDispatchInfo.Capture(failure).Throw();
        }
    }

    public Task<GoActorBridgeRetirementResult> RetirePlayerAsync(GoZoneBackendTicket expectedTicket,
        Character exactCharacter, GoWorldDirectLifeHandle exactLife)
    {
        ArgumentNullException.ThrowIfNull(exactCharacter);
        RequirePlayerTicket(expectedTicket);
        if (exactLife.Assignment != Ticket.ActorAssignment || exactLife.Kind != GoActorKind.Player || exactLife.ObjId != exactCharacter.ObjId)
            throw new GoActorProtocolException("Player retirement requires this exact assignment/kind/id");
        var operation = new PlayerOperation(exactCharacter);
        var completion = new TaskCompletionSource<GoActorBridgeRetirementResult>(TaskCreationOptions.RunContinuationsAsynchronously);
        try { _ = Enqueue(() => RetirePlayerCoreAsync(expectedTicket, operation, exactLife, completion)); }
        catch { operation.Unit = null; throw; }
        return completion.Task;
    }

    private async Task RetirePlayerCoreAsync(GoZoneBackendTicket expectedTicket, PlayerOperation operation,
        GoWorldDirectLifeHandle exactLife, TaskCompletionSource<GoActorBridgeRetirementResult> completion)
    {
        Task<GoActorBridgeRetirementResult>? retirement = null;
        GoActorBridgeRetirementResult result = default;
        Exception? failure = null;
        var failOwner = false;
        try
        {
            if (Ticket.ActorAssignment.Profile == GoActorProfile.SceneV6)
            {
                await _reservation.DispatchWorld(() =>
                {
                    RequirePlayerTicket(expectedTicket);
                    var player = operation.Unit ?? throw new GoActorProtocolException("Player operation released");
                    ValidateBackendPlayerLife(player, exactLife);
                    PreflightSceneTargetsForPlayerRetirement(player, exactLife);
                }).ConfigureAwait(false);
                await CancelSceneSkillsForTargetAsync(SceneLife(exactLife)).ConfigureAwait(false);
            }
            await _reservation.DispatchWorld(() =>
            {
                RequirePlayerTicket(expectedTicket);
                var player = operation.Unit ?? throw new GoActorProtocolException("Player operation released");
                ValidateBackendPlayerLife(player, exactLife);
                ClearSceneTargetsForPlayerRetirement(player, exactLife);
                // Synchronous bridge preflight rejects canonical relationships
                // before unlink/RETIRE. Never erase World credit to make it fit.
                retirement = _bridge.RetireActorAsync(player, exactLife, GoActorBridgeRetireMode.ReplicaOnly);
            }).ConfigureAwait(false);
            // ReplicaOnly has synchronously unlinked the exact binding. Its
            // continuation needs only life values; release our Unit before ACK.
            operation.Unit = null;
            result = await retirement!.ConfigureAwait(false);
            RequirePlayerTicket(expectedTicket);
            if (!result.Retired || result.Life != exactLife || result.Mode != GoActorBridgeRetireMode.ReplicaOnly || result.SourceStream != 0 ||
                _directory.TryGetLive(Ticket.ActorAssignment.Endpoint, exactLife.ObjId, out _))
                throw new GoActorProtocolException("Player replica retirement receipt/life disagreement");
        }
        catch (Exception error) { failure = error; failOwner = retirement != null || error is not GoActorProtocolException; }
        finally { operation.Unit = null; }

        lock (_gate)
        {
            if (failure == null && (_revoking || _closed)) failure = new GoPrivateActorClosedException("Backend revoked before Player retirement publication");
            if (failure == null) completion.TrySetResult(result);
        }
        if (failure != null)
        {
            completion.TrySetException(failure);
            _ = completion.Task.Exception;
            // A synchronous preflight rejection has no replica side effects.
            // A failed asynchronous retirement is uncertain and fails closed.
            if (failOwner || retirement != null) System.Runtime.ExceptionServices.ExceptionDispatchInfo.Capture(failure).Throw();
        }
    }

    private void RequirePlayerTicket(GoZoneBackendTicket expectedTicket)
    {
        RequireCurrent();
        if (expectedTicket != Ticket || !GoActorProfiles.WorldState(Ticket.ActorAssignment.Profile))
            throw new GoActorProtocolException("Player operation requires the exact current World-state backend ticket");
    }

    // Caller: the provisioned serial World dispatcher, at Character quiescence.
    // Identity checks detect changed state; they do not lock arbitrary writers.
    private GameActorObservationLabValue CaptureBackendPlayer(Character player)
    {
        if (player.GameActorLifeUnavailable || !ReferenceEquals(player.ParentWorld, _reservation.World) ||
            !ReferenceEquals(_reservation.World.GetBaseUnit(player.ObjId), player))
            throw new GoActorProtocolException("Player requires an available exact registered World reference");
        GameActorObservationLabValue value;
        try
        {
            value = GameActorObservationLab.Capture(player,
                new(Ticket.Mapping.RuntimeWorldId, Ticket.Mapping.TransformInstanceId, Ticket.Mapping.SpatialZoneId));
        }
        catch (Exception error) when (error is ArgumentException or InvalidOperationException)
        { throw new GoActorProtocolException("Player capture rejected: " + error.Message); }
        if (value.Kind != GameActorObservationKindLab.Player || player.GameActorLifeUnavailable ||
            !ReferenceEquals(player.ParentWorld, _reservation.World) || !ReferenceEquals(_reservation.World.GetBaseUnit(value.ObjId), player))
            throw new GoActorProtocolException("Player World identity changed during capture");
        return value;
    }

    private void ValidateBackendPlayerLife(Character player, GoWorldDirectLifeHandle life)
    {
        var current = CaptureBackendPlayer(player);
        if (current.ObjId != life.ObjId || life.Kind != GoActorKind.Player || life.Assignment != Ticket.ActorAssignment ||
            !_directory.TryGetLive(Ticket.ActorAssignment.Endpoint, current.ObjId, out var live) || GoWorldDirectLifeHandle.From(live) != life)
            throw new GoActorProtocolException("Player exact reference/ticket/life changed");
    }
}
