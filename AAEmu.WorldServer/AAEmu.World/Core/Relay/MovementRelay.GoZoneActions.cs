#nullable enable
using AAEmu.Commons.Network;
using AAEmu.Game;
using AAEmu.Game.Core.Packets.G2C;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.Units.Movements;
using AAEmu.Game.Utils;
using AAEmu.World.Core.Packets.Wz;
using AAEmu.World.Core.Relay.GoActors;

namespace AAEmu.World.Core.Relay;

public partial class MovementRelay
{
    // Common original fanout. The legacy caller supplies null and retains the
    // exact previous lookup/filter path; H5 supplies its already validated Unit.
    private static int FanoutMovementEntries(List<(uint BcId, MoveTypeEnum Type, byte[] Body)> entries,
        Dictionary<uint, float>? tracedZ, Unit? exactUnit)
    {
        var sentClients = 0;
        WorldIntegration.ForEachReadyConnection((connection, character) =>
        {
            try
            {
                // A client integrates its own character locally and reports the finished state
                // through CSMoveUnit, so the zone's copy of it is not streamed back.
                //
                // The vehicle it steers is only suppressed for the wheeled types (2 and 3), where
                // VehicleMoveType carries the position the client itself authored and echoing the
                // zone's copy would fight it. A ship is the opposite: ShipRequestMoveType holds
                // nothing but throttle and steering, so the driver has asked the server where the
                // hull goes and has no answer until the Ship body comes back. Filtering type 4
                // here leaves the helm live and the boat motionless for whoever is steering it.
                var ownObjId = character.ObjId;
                var drivenObjId = DrivenSlaveObjId(character);

                var visible = entries
                    .Where(entry => entry.BcId != ownObjId)
                    .Where(entry => entry.BcId != drivenObjId || !IsClientAuthoredVehicleMove(entry.Type))
                    .Where(entry => exactUnit == null ? WorldIntegration.IsStreamedUnitForClient(character, entry.BcId) : WorldIntegration.IsStreamedUnitForClient(character, exactUnit))
                    .ToList();

                if (tracedZ != null)
                {
                    foreach (var (bcId, z) in tracedZ)
                    {
                        NpcHeightDiagnostics.RecordRelay(
                            bcId, character.Name, z, visible.Any(entry => entry.BcId == bcId));
                    }
                }

                if (visible.Count == 0)
                    return;

                for (var offset = 0; offset < visible.Count; offset += ScMaxUnits)
                {
                    var n = Math.Min(ScMaxUnits, visible.Count - offset);
                    var sc = new PacketStream();
                    sc.Write((ushort)n);
                    for (var j = 0; j < n; j++)
                        sc.Write(visible[offset + j].Body, false);
                    connection.SendPacket(new SCOpaquePacket(SCOffsets.SCUnitMovementsPacket, sc.GetBytes()));
                }

                sentClients++;
            }
            catch (Exception ex)
            {
                Logger.Warn(ex, "ZWUnitMovements relay failed for connection {0}", connection.Id);
            }
        });


        return sentClients;
    }

    internal static bool SupportsExactWorldUnitMove(Npc npc)
    {
        var t = npc.Transform;
        return WorldIntegration.ZoneAuthority && !DisableHullPositionSync &&
            !string.Equals(Environment.GetEnvironmentVariable("AAEMU_DISABLE_ZONE_MOVE_RELAY"), "1", StringComparison.Ordinal) &&
            npc.IsZoneMirror && !npc.GameActorLifeUnavailable && npc.Hp > 0 && !npc.CanFly && !npc.IsSwimmer &&
            !npc.DisabledSetPosition && t != null && t.Parent == null && t.StickyParent == null && !t.HasAttachedChildren;
    }

    // Runs on the injected quiescent World scheduler, after exact ticket/life
    // and fresh baseline checks. All packet construction is before any write.
    internal static GoZoneActionStatus ApplyExactWorldUnitMove(Npc exactNpc, in GoZoneWorldMove move, Action<GoZoneActionStatus> committed, bool scene = false)
    {
        if (scene) GoSceneActionProtocolWire.ValidateMove(move); else GoZoneActionProtocolWire.ValidateMove(move);
        if (!SupportsExactWorldUnitMove(exactNpc)) return GoZoneActionStatus.RejectedBeforeCommit;
        var original = move.ToOriginal();
        var rewritten = new PacketStream(); rewritten.WriteBc(exactNpc.ObjId); rewritten.Write((byte)MoveTypeEnum.Unit); original.Write(rewritten);
        if (rewritten.Count != 36) throw new GoActorProtocolException("simple SC movement writer size");
        var body = rewritten.GetBytes();
        var suppress = ShouldSuppressIdleUnitMove(exactNpc, original);
        RememberRelayedMotion(exactNpc, original);
        if (suppress) { committed(GoZoneActionStatus.NoChange); return GoZoneActionStatus.NoChange; }
        exactNpc.Transform.Local.SetPosition(original.X, original.Y, original.Z,
            (float)MathUtil.ConvertDirectionToRadian(original.RotationX),
            (float)MathUtil.ConvertDirectionToRadian(original.RotationY),
            (float)MathUtil.ConvertDirectionToRadian(original.RotationZ));
        exactNpc.Transform.FinalizeTransform();
        NpcHeightDiagnostics.ObserveMove(exactNpc.ObjId, original.X, original.Y, original.Z);
        committed(GoZoneActionStatus.Applied); // Cache the result before fanout/ACK.
        FanoutMovementEntries([(exactNpc.ObjId, MoveTypeEnum.Unit, body)],
            NpcHeightDiagnostics.IsTracing(exactNpc.ObjId) ? new() { [exactNpc.ObjId] = original.Z } : null, exactNpc);
        return GoZoneActionStatus.Applied;
    }
}
