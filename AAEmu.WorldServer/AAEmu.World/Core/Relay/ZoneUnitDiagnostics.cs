using AAEmu.Game;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.World.Core.Zone;

namespace AAEmu.World.Core.Relay;

/// <summary>Read-only observation; ownership comes from the connection registry.</summary>
public static class ZoneUnitDiagnostics
{
    public static IReadOnlyList<WorldZoneUnitSnapshot> Snapshot(uint zoneId, uint instanceId, int limit)
    {
        if (zoneId == 0 || limit is < 1 or > 1024)
            throw new ArgumentOutOfRangeException(nameof(limit));
        var source = ZoneSession.Instance.GetJoinedByZoneInstance(zoneId, instanceId);
        if (source is null)
            return [];

        var result = new List<WorldZoneUnitSnapshot>(Math.Min(limit, source.Units.Count));
        foreach (var entry in source.Units.Snapshot().OrderBy(pair => pair.Key))
        {
            if (WorldIntegration.FindUnitAcrossWorlds(entry.Key) is not Npc npc || npc.Transform is null)
                continue;
            var position = npc.Transform.World.Position;
            result.Add(new WorldZoneUnitSnapshot(
                source.Id, source.ZoneId, source.InstanceId, npc.ObjId, npc.TemplateId,
                npc.Transform.ZoneId, npc.Transform.InstanceId,
                position.X, position.Y, position.Z, npc.Hp, npc.Mp,
                npc.IsZoneMirror, npc.LastRelayedZoneMoveWasStationary));
            if (result.Count == limit)
                break;
        }
        return result;
    }
}
