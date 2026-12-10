#nullable enable
using System.Diagnostics;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;
using AAEmu.World.Core.Relay;

namespace AAEmu.World.Core.Relay.GoActors;

// One bounded operator value per owner; never a movement grant or Unit graph.
public readonly record struct GoSceneMoveDecisionReport(ulong Sequence, GoWorldThreatLife Life,
    ulong RequestedRevision, ulong CurrentRevision, string Reason);

public sealed partial class GoZoneBackendOwner
{
    private GoSceneMoveDecisionReport _lastSceneMoveDecision;
    public GoSceneMoveDecisionReport LastSceneMoveDecision { get { lock (_gate) return _lastSceneMoveDecision; } }
    private void RecordSceneMoveDecision(GoZoneActionRequest request, string reason, ulong currentRevision = 0)
    {
        if (Ticket.ActorAssignment.Profile != GoActorProfile.SceneV6) return;
        lock (_gate) _lastSceneMoveDecision = new(request.Sequence, request.Life, request.BaselineRevision, currentRevision, reason);
    }
    private IDisposable? _actionSubscription;
    private TaskCompletionSource<GoZoneActionAck>? _actionCompletion;
    private ulong _lastActionSequence;
    private GoActorDigest _lastActionHash;
    private GoZoneActionAck _lastActionAck;
    private GoActorDigest _pendingActionHash;
    private ulong _pendingActionSequence;

    internal void AttachActionHandler()
    {
        if (!GoActorProfiles.Actions(Ticket.ActorAssignment.Profile)) return;
        var registration = _directory.RegisterActionHandler(Ticket.ActorAssignment, ApplyActionAsync);
        lock (_gate)
        {
            if (!_revoking && !_closed) { _actionSubscription = registration; return; }
        }
        registration.Dispose(); throw new InvalidOperationException("Backend revoked during action binding");
    }
    private void DisposeActionHandler()
    {
        IDisposable? registration; lock (_gate) { registration = _actionSubscription; _actionSubscription = null; }
        registration?.Dispose();
    }
    public Task<GoZoneActionAck> ApplyActionAsync(GoZoneActionRequest request)
    {
        RequireCurrent();
        if (!GoActorProfiles.Actions(Ticket.ActorAssignment.Profile) || request.Ticket != GoZoneActionTicket.From(Ticket))
            throw new GoActorProtocolException("action requires exact H5 backend ticket");
        var scene = Ticket.ActorAssignment.Profile == GoActorProfile.SceneV6;
        var encoded = scene ? GoSceneActionProtocolWire.EncodeRequest(request) : GoZoneActionProtocolWire.EncodeRequest(request);
        request = scene ? GoSceneActionProtocolWire.DecodeRequest(encoded) : GoZoneActionProtocolWire.DecodeRequest(encoded); // A direct caller obeys exactly the same quantized wire contract.
        var hash = GoActorDigest.Hash(encoded);
        TaskCompletionSource<GoZoneActionAck> pending;
        bool start;
        lock (_gate)
        {
            if (_revoking || _closed) throw new GoPrivateActorClosedException("action backend revoked");
            if (_lastActionSequence != 0 && request.Sequence == _lastActionSequence)
            {
                if (hash != _lastActionHash) throw new GoActorProtocolException("action replay hash conflict");
                return Task.FromResult(_lastActionAck);
            }
            if (_actionCompletion is { } active)
            {
                if (_pendingActionSequence == request.Sequence && _pendingActionHash == hash) return active.Task;
                throw new GoActorProtocolException("action already pending");
            }
            if (_lastActionSequence == GoActorProtocolWire.MaxSequence || request.Sequence != _lastActionSequence + 1)
                throw new GoActorProtocolException("action sequence must be exact next");
            var birth = ExactBirthLocked(request);
            if (birth.RetireRequested || birth.Retiring)
            {
                // The ordered actor transport admits an in-flight old-life
                // proposal before its RETIRE receipt can complete Forget.
                // Consume it without World work or reading an ending Unit.
                // Zero pose is an explicit absent diagnostic, never current
                // World state or a movement/observation authority grant.
                var rejected = ActionAck(request, hash, GoZoneActionStatus.RejectedBeforeCommit);
                CacheActionLocked(request, hash, rejected);
                return Task.FromResult(rejected);
            }
            pending = new(TaskCreationOptions.RunContinuationsAsynchronously);
            // Reserve the FIFO position before publishing admission/retirement
            // intent. Queue rejection leaves neither flag nor pending action.
            Func<Task> action = scene && request.Kind == GoZoneActionKind.UseBasicSkill
                ? () => BeginSceneBasicActionAsync(birth, request, hash, pending)
                : () => RunAdmittedActionAsync(birth, request, hash, pending);
            _ = QueueWorkLocked(action, false, out start);
            if (request.Kind == GoZoneActionKind.Remove && request.RemoveDelayMs <= 0)
                birth.RetireRequested = true;
            _actionCompletion = pending; _pendingActionSequence = request.Sequence; _pendingActionHash = hash;
        }
        if (start) _ = RunQueueAsync();
        return pending.Task;
    }
    private async Task RunAdmittedActionAsync(Birth birth, GoZoneActionRequest request, GoActorDigest hash,
        TaskCompletionSource<GoZoneActionAck> pending)
    {
        try
        {
            var result = await ExecuteActionAsync(birth, request, hash).ConfigureAwait(false);
            lock (_gate)
            {
                if (_revoking || _closed) throw new GoPrivateActorClosedException("action backend lost before result");
                CacheActionLocked(request, hash, result);
                if (ReferenceEquals(_actionCompletion, pending)) { _actionCompletion = null; _pendingActionHash = default; _pendingActionSequence = 0; }
                pending.TrySetResult(result);
            }
        }
        catch (Exception e)
        {
            lock (_gate)
            {
                if (ReferenceEquals(_actionCompletion, pending)) { _actionCompletion = null; _pendingActionHash = default; _pendingActionSequence = 0; }
                pending.TrySetException(e);
            }
            _ = pending.Task.Exception; throw;
        }
        finally
        {
            lock (_gate)
                if (ReferenceEquals(_actionCompletion, pending)) { _actionCompletion = null; _pendingActionHash = default; _pendingActionSequence = 0; }
        }
    }
    private Birth ExactBirthLocked(GoZoneActionRequest request)
    {
        if (!_births.TryGetValue(request.Life.ObjId, out var birth) || !birth.Live || birth.Npc == null ||
            birth.Life.Token != request.Life.Token || birth.Life.Kind != request.Life.Kind || birth.Life.SnapshotSha256 != request.Life.SnapshotSha256 ||
            birth.Life.Assignment != Ticket.ActorAssignment)
            throw new GoActorProtocolException("action exact life no longer owned");
        return birth;
    }
    private void ValidateAdmittedActionBirthLocked(Birth birth, GoZoneActionRequest request)
    {
        // Only the Work reserved during admission holds this exact Birth. A
        // later retirement request cannot overtake it or authorize a new action.
        if (!_births.TryGetValue(request.Life.ObjId, out var current) || !ReferenceEquals(current, birth) ||
            !birth.Live || birth.Retiring || birth.Npc == null || birth.Life.Token != request.Life.Token ||
            birth.Life.Kind != request.Life.Kind || birth.Life.SnapshotSha256 != request.Life.SnapshotSha256 ||
            birth.Life.Assignment != Ticket.ActorAssignment)
            throw new GoActorProtocolException("admitted action exact life no longer owned");
    }
    private void ValidateActionUnit(Birth birth, Npc npc)
    {
        RequireCurrent();
        lock (_gate)
            if (!_births.TryGetValue(birth.Id, out var current) || !ReferenceEquals(current, birth) || !ReferenceEquals(birth.Npc, npc) || !birth.Live || birth.Retiring)
                throw new GoActorProtocolException("action Unit/life changed");
        if (npc.ObjId != birth.Id || !ReferenceEquals(npc.ParentWorld, _reservation.World) ||
            !ReferenceEquals(_reservation.World.GetBaseUnit(birth.Id), npc) || npc.Transform == null ||
            npc.ParentWorld.Id != Ticket.Mapping.RuntimeWorldId || npc.Transform.InstanceId != Ticket.Mapping.TransformInstanceId || npc.Transform.ZoneId != Ticket.Mapping.SpatialZoneId ||
            !_directory.TryGetLive(Ticket.ActorAssignment.Endpoint, birth.Id, out var live) || live.Assignment != birth.Life.Assignment ||
            live.Token != birth.Life.Token || live.Kind != birth.Life.Kind || live.SnapshotSha256 != birth.Life.SnapshotSha256)
            throw new GoActorProtocolException("action exact runtime/life changed");
    }
    private static GoActorObservationValue CaptureActionObservation(Npc npc, GoZoneBackendMapping mapping)
    {
        var s = GameActorObservationLab.Capture(npc, new(mapping.RuntimeWorldId, mapping.TransformInstanceId, mapping.SpatialZoneId));
        var flags = (s.Dead ? GoActorObservationFlags.Dead : 0) | (s.Visible ? GoActorObservationFlags.Visible : 0) |
            (s.Stealth ? GoActorObservationFlags.Stealth : 0) | (s.NoFight ? GoActorObservationFlags.NoFight : 0) | (s.Returning ? GoActorObservationFlags.Returning : 0);
        return new(s.Scope.RuntimeWorldId, 1, flags, s.Hp, s.Mp, s.Scale,
            new(s.WorldPosition.X, s.WorldPosition.Y, s.WorldPosition.Z), new(s.WorldRotationRadians.X, s.WorldRotationRadians.Y, s.WorldRotationRadians.Z));
    }
    private static (GoActorObservationVector Position, sbyte X, sbyte Y, sbyte Z) CaptureActionPose(Npc npc)
    {
        // Caller has already checked exact identity and scheduler ownership.
        // Guard the original recursive getter before considering a parented
        // (unsupported) move; a cycle must not recurse into a stack overflow.
        if (npc.Transform.Parent != null)
            GameActorObservationLab.Capture(npc, new(npc.ParentWorld.Id, npc.Transform.InstanceId, npc.Transform.ZoneId));
        var world = npc.Transform.World; var p = world.Position; var r = world.Rotation;
        if (!float.IsFinite(p.X) || !float.IsFinite(p.Y) || !float.IsFinite(p.Z) || !float.IsFinite(r.X) || !float.IsFinite(r.Y) || !float.IsFinite(r.Z))
            throw new GoActorProtocolException("no finite current pose for action response");
        var (x, y, z) = world.ToRollPitchYawSBytesMovement(); return (new(p.X, p.Y, p.Z), x, y, z);
    }
    private GoZoneActionAck ActionAck(GoZoneActionRequest r, GoActorDigest hash, GoZoneActionStatus status,
        GoActorObservationVector position = default, sbyte rx = 0, sbyte ry = 0, sbyte rz = 0)
        => new(r.Kind, r.Ticket, r.Sequence, r.Life, hash, r.BaselineRevision, r.BaselineDigest, status,
            status == GoZoneActionStatus.Applied ? r.Kind switch
            { GoZoneActionKind.Move => GoZoneActionEffects.WorldPoseCommitted, GoZoneActionKind.Remove => GoZoneActionEffects.RetireCompleted,
                GoZoneActionKind.SetTarget => GoZoneActionEffects.TargetCommitted, GoZoneActionKind.ClearTarget => GoZoneActionEffects.TargetCleared,
                GoZoneActionKind.DefaultPosture => GoZoneActionEffects.PostureCommitted,
                _ => GoZoneActionEffects.SkillAccepted } : GoZoneActionEffects.None,
            position, rx, ry, rz);
    private void CacheActionLocked(GoZoneActionRequest request, GoActorDigest hash, GoZoneActionAck ack)
    { _lastActionSequence = request.Sequence; _lastActionHash = hash; _lastActionAck = ack; }

    private async Task<GoZoneActionAck> ExecuteActionAsync(Birth birth, GoZoneActionRequest request, GoActorDigest hash)
    {
        lock (_gate) ValidateAdmittedActionBirthLocked(birth, request);
        if (Ticket.ActorAssignment.Profile == GoActorProfile.SceneV6 && request.Kind == GoZoneActionKind.ClearTarget)
            await CancelSceneSkillAsync(birth).ConfigureAwait(false);
        var npc = birth.Npc!; GoZoneActionAck result = default; var retire = false;
        await _reservation.DispatchWorld(() =>
        {
            ValidateActionUnit(birth, npc);
            try
            {
                if (npc.GameActorLifeUnavailable) throw new GoActorProtocolException("action life is Ending/Ended");
                if (request.Kind == GoZoneActionKind.Remove)
                {
                    if (request.RemoveDelayMs > 0) { result = ActionAck(request, hash, GoZoneActionStatus.RejectedBeforeCommit); return; }
                    retire = true; return;
                }
                if (Ticket.ActorAssignment.Profile == GoActorProfile.SceneV6 && request.Kind == GoZoneActionKind.DefaultPosture)
                { result = ExecuteScenePostureAction(birth, npc, request, hash); return; }
                if (Ticket.ActorAssignment.Profile == GoActorProfile.SceneV6 && request.Kind is GoZoneActionKind.SetTarget or GoZoneActionKind.ClearTarget or GoZoneActionKind.UseBasicSkill)
                { result = ExecuteSceneTargetAction(birth, npc, request, hash); return; }
                var currentPose = CaptureActionPose(npc);
                result = ActionAck(request, hash, GoZoneActionStatus.RejectedBeforeCommit, currentPose.Position, currentPose.X, currentPose.Y, currentPose.Z);
                if (!MovementRelay.SupportsExactWorldUnitMove(npc)) { RecordSceneMoveDecision(request,"unsupported-relay"); return; }
                if (request.BaselineRevision == 0) { RecordSceneMoveDecision(request,"missing-baseline"); return; }
                if (!_directory.TryGetActorObservationSync(birth.Life, out var sync)) { RecordSceneMoveDecision(request,"missing-observation"); return; }
                if (sync.State != GoWorldThreatSyncState.Confirmed) { RecordSceneMoveDecision(request,"unconfirmed-observation",sync.WorldStateRevision); return; }
                if (sync.WorldStateRevision != request.BaselineRevision) { RecordSceneMoveDecision(request,"observation-revision",sync.WorldStateRevision); return; }
                GoActorObservationValue sample;
                try { sample = CaptureActionObservation(npc, Ticket.Mapping); }
                catch (InvalidOperationException) { RecordSceneMoveDecision(request,"unsupported-observation",sync.WorldStateRevision); return; }
                var baseline = GoZoneActionProtocolWire.BaselineDigest(Ticket.ActorAssignment.Epoch, Ticket.ActorAssignment.Endpoint, request.Life, request.BaselineRevision, sample);
                if (baseline != request.BaselineDigest) { RecordSceneMoveDecision(request,"observation-digest",sync.WorldStateRevision); return; }
                var scene = Ticket.ActorAssignment.Profile == GoActorProfile.SceneV6;
                var translation = false;
                try
                {
                    if (scene ? !SceneMoveAllowed(birth, npc, request, out translation, out _) : !AutonomousMovementAllowed(npc, request.Move)) return;
                }
                catch (InvalidOperationException) { RecordSceneMoveDecision(request,"unsupported-mobility",sync.WorldStateRevision); return; }
                ValidateActionUnit(birth, npc);
                MovementRelay.ApplyExactWorldUnitMove(npc, request.Move, status =>
                {
                    ValidateActionUnit(birth, npc);
                    var pose = CaptureActionPose(npc);
                    result = ActionAck(request, hash, status, pose.Position, pose.X, pose.Y, pose.Z);
                    RecordSceneMoveDecision(request,status == GoZoneActionStatus.Applied ? "applied" :
                        status == GoZoneActionStatus.NoChange ? "no-change" : "relay-rejected",sync.WorldStateRevision);
                    lock (_gate)
                    {
                        if (_revoking || _closed) throw new GoPrivateActorClosedException("action lost owner during commit");
                        if (scene && translation && status == GoZoneActionStatus.Applied)
                        { birth.LastSceneTranslation = Stopwatch.GetTimestamp(); birth.HasSceneTranslation = true; }
                        CacheActionLocked(request, hash, result);
                    }
                }, scene);
            }
            finally { if (!retire) ValidateActionUnit(birth, npc); }
        }).ConfigureAwait(false);
        if (retire)
        {
            await RetireAsync(birth).ConfigureAwait(false); // Core receive remains free for its H4 RETIRE receipt.
            result = ActionAck(request, hash, GoZoneActionStatus.Applied);
        }
        return result;
    }
}
