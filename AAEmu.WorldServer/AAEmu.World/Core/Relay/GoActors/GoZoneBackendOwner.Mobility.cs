#nullable enable
using System.Diagnostics;
using AAEmu.Commons.Network;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.StaticValues;
using AAEmu.World.Core.Relay;

namespace AAEmu.World.Core.Relay.GoActors;

public sealed partial class GoZoneBackendOwner
{
    // No new actor store: only this in-flight holder may retain a Unit, and it
    // is cleared before the transport wait and on every terminal path.
    private sealed class MobilityCapture(Npc npc) { internal Npc? Unit = npc; }
    private Task SendConfirmedNpcMobilityAsync(Unit unit, GoWorldDirectLifeHandle life, ulong revision, GoActorObservationValue confirmed)
        => unit is Npc npc ? SendConfirmedNpcMobilityCoreAsync(new(npc), life, revision, confirmed) : Task.CompletedTask;

    private async Task SendConfirmedNpcMobilityCoreAsync(MobilityCapture operation, GoWorldDirectLifeHandle life,
        ulong revision, GoActorObservationValue confirmed)
    {
        GoNpcMobility? value = null;
        try
        {
            await _reservation.DispatchWorld(() =>
            {
                RequireCurrent(); var npc = operation.Unit ?? throw new GoPrivateActorClosedException("mobility capture released");
                Birth birth;
                lock (_gate)
                {
                    if (!_births.TryGetValue(life.ObjId, out birth!) || birth.Life != life || !ReferenceEquals(birth.Npc, npc))
                        throw new GoActorProtocolException("mobility exact birth lost");
                }
                ValidateActionUnit(birth, npc);
                if (!_directory.TryGetActorObservationSync(life, out var sync) || sync.State != GoWorldThreatSyncState.Confirmed || sync.WorldStateRevision != revision) return;
                var wireLife = new GoWorldThreatLife(life.Token, life.ObjId, life.Kind, life.SnapshotSha256);
                var digest = GoZoneActionProtocolWire.BaselineDigest(life.Assignment.Epoch, life.Assignment.Endpoint, wireLife, revision, confirmed);
                try
                {
                    var current = CaptureActionObservation(npc, Ticket.Mapping);
                    if (GoZoneActionProtocolWire.BaselineDigest(life.Assignment.Epoch, life.Assignment.Endpoint, wireLife, revision, current) != digest) return;
                    if (!TryCaptureSceneMobility(npc, wireLife, revision, digest, out var captured)) return;
                    current = CaptureActionObservation(npc, Ticket.Mapping);
                    if (GoZoneActionProtocolWire.BaselineDigest(life.Assignment.Epoch, life.Assignment.Endpoint, wireLife, revision, current) != digest) return;
                    ValidateActionUnit(birth, npc); value = captured;
                }
                catch (InvalidOperationException) { } // Unsupported getter/model state is not normalized or sent.
            }).ConfigureAwait(false);
            operation.Unit = null;
            RequireCurrent();
            if (value is { } captured) await _directory.SendNpcMobilityAsync(life, captured).ConfigureAwait(false);
            RequireCurrent();
        }
        finally { operation.Unit = null; }
    }

    private static bool SceneMovementAllowed(GameNpcMovementEligibilityLabValue v) => v.KnownActorModel && v.KnownStance && v.GroundModel &&
        !v.Dead && !v.LifeUnavailable && !v.Stun && !v.Sleep && !v.Root && !v.Knockdown && !v.Fastened && !v.Shackle && !v.Snare && !v.ControllerRunning &&
        float.IsFinite(v.BaseMoveSpeed) && v.BaseMoveSpeed >= 0 && float.IsFinite(v.MoveSpeedMul) && v.MoveSpeedMul > 0 &&
        float.IsFinite(v.EffectiveMoveSpeed) && v.EffectiveMoveSpeed > 0;

    private bool TryCaptureSceneMobility(Npc npc, GoWorldThreatLife life, ulong revision, GoActorDigest digest, out GoNpcMobility value)
    {
        value = default;
        var v = GameNpcMovementEligibilityLab.Capture(npc,
            new(Ticket.Mapping.RuntimeWorldId, Ticket.Mapping.TransformInstanceId, Ticket.Mapping.SpatialZoneId));
        if (!v.KnownActorModel || !v.KnownStance || v.TemplateModelId != npc.ModelId || (int)v.Stance is < 0 or > 127 ||
            !float.IsFinite(v.BaseMoveSpeed) || v.BaseMoveSpeed < 0 || !float.IsFinite(v.MoveSpeedMul) || v.MoveSpeedMul <= 0 ||
            !float.IsFinite(v.EffectiveMoveSpeed) || v.EffectiveMoveSpeed < 0) return false;
        var raw = npc.CalculateWithBonuses(0, UnitAttribute.AggroRangeMul);
        var projection = (float)raw;
        if (!double.IsFinite(raw) || !float.IsFinite(projection) || (double)projection != raw ||
            Math.Truncate(raw) != raw || projection < -2147483648f || projection >= 2147483648f) return false;
        var turn = (IsOriginalReactiveTemplate(npc) || GoSceneAggressiveRoamingTemplateGuard.Matches(npc)) && v.KnownActorModel && v.GroundModel && v.TurnFactsCaptured
            ? GoNpcMobilityFlags.TurnFactsKnown | (v.CanTurn ? GoNpcMobilityFlags.CanTurn : 0) : GoNpcMobilityFlags.None;
        value = new(Ticket.ActorAssignment.Epoch, life, revision, digest, npc.ModelId, unchecked((sbyte)v.Stance), (byte)npc.CurrentAlertness,
            turn | (v.InBattle ? GoNpcMobilityFlags.InBattle : 0) | (SceneMovementAllowed(v) && MovementRelay.SupportsExactWorldUnitMove(npc) ? GoNpcMobilityFlags.MovementAllowed : 0),
            BitConverter.SingleToUInt32Bits(v.BaseMoveSpeed), BitConverter.SingleToUInt32Bits(v.MoveSpeedMul), BitConverter.SingleToUInt32Bits(v.EffectiveMoveSpeed),
            BitConverter.SingleToUInt32Bits(projection), (int)projection);
        GoNpcMobilityProtocolWire.Validate(value); return true;
    }

    // Explicit Scene policy, not a native cadence claim. Time never accrues a
    // larger displacement allowance. Comparisons use f64 over actual f32 poses.
    private bool SceneMoveAllowed(Birth birth, Npc npc, GoZoneActionRequest request, out bool translation, out long now)
    {
        translation = false; now = Stopwatch.GetTimestamp();
        if (!TryCaptureSceneMobility(npc, request.Life, request.BaselineRevision, request.BaselineDigest, out var fresh))
        { RecordSceneMoveDecision(request,"missing-mobility"); return false; }
        if ((fresh.Flags & GoNpcMobilityFlags.MovementAllowed) == 0) { RecordSceneMoveDecision(request,"movement-ineligible"); return false; }
        if (request.Move.Stance != fresh.Stance) { RecordSceneMoveDecision(request,"stance"); return false; }
        if (request.Move.Alertness != fresh.Alertness) { RecordSceneMoveDecision(request,"alertness"); return false; }
        if (((request.Move.Flags & 8) != 0) != ((fresh.Flags & GoNpcMobilityFlags.InBattle) != 0))
        { RecordSceneMoveDecision(request,"battle-state"); return false; }
        var p = npc.Transform.World.Position;
        var m = request.Move;
        if ((fresh.Flags & GoNpcMobilityFlags.TurnFactsKnown) != 0 && (fresh.Flags & GoNpcMobilityFlags.CanTurn) == 0)
        {
            // CC/controller may change without changing the H4 pose digest.
            // A current no-turn fact permits preserving the exact current yaw,
            // never applying a stale body-facing proposal based on an old grant.
            var currentRotation = npc.Transform.World.ToRollPitchYawSBytesMovement();
            if (m.RotationX != currentRotation.Item1 || m.RotationY != currentRotation.Item2 || m.RotationZ != currentRotation.Item3)
            { RecordSceneMoveDecision(request,"turn-ineligible"); return false; }
        }
        try { GoZoneActionProtocolWire.ValidateMove(m with { Flags = 4, X = p.X, Y = p.Y, Z = p.Z, WireBody = default }); }
        catch (GoActorProtocolException) { RecordSceneMoveDecision(request,"unrepresentable-pose"); return false; }
        if ((m.Flags & 7) == 4)
        {
            if (m.VelX != 0 || m.VelY != 0 || m.VelZ != 0 || m.DeltaX != 0 || m.DeltaY != 0 || m.DeltaZ != 0)
            { RecordSceneMoveDecision(request,"stop-motion"); return false; }
            var writer = new PacketStream(); writer.WritePosition(p.X, p.Y, p.Z);
            var reader = new PacketStream(writer.GetBytes()) { StrictReads = true }; var q = reader.ReadPosition();
            var same = BitConverter.SingleToUInt32Bits(m.X) == BitConverter.SingleToUInt32Bits(q.Item1) &&
                BitConverter.SingleToUInt32Bits(m.Y) == BitConverter.SingleToUInt32Bits(q.Item2) &&
                BitConverter.SingleToUInt32Bits(m.Z) == BitConverter.SingleToUInt32Bits(q.Item3);
            if (!same) RecordSceneMoveDecision(request,"stop-pose");
            return same;
        }
        var dx = (double)m.X - p.X; var dy = (double)m.Y - p.Y; var dz = (double)m.Z - p.Z;
        var squared = dx * dx + dy * dy + dz * dz;
        var limit = (double)BitConverter.UInt32BitsToSingle(fresh.EffectiveSpeedBits) * .05d;
        if (squared > limit * limit) { RecordSceneMoveDecision(request,"travel-budget"); return false; }
        translation = squared > 0;
        var due = !translation || !birth.HasSceneTranslation || (double)(now - birth.LastSceneTranslation) / Stopwatch.Frequency >= .05d;
        if (!due) RecordSceneMoveDecision(request,"translation-cadence");
        return due;
    }
}
