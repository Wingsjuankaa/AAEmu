// Data/connection surfaces only. Catalog loading, saved state, raw SpawnNpc
// parsing, packet chunking and encoding come from linked production sources.
namespace AAEmu.Game.Models.Game.NPChar
{
    public sealed class NpcSpawnerTemplate
    {
        public bool SaveIndun { get; set; } = true;
        public uint MaxPopulation { get; set; } = 1;
        public bool ActivationState { get; set; } = true;
        public List<NpcSpawnerNpc> Npcs { get; set; } = [];
    }
    public sealed record NpcSpawnerNpc(uint MemberId, string MemberType);
}
namespace AAEmu.Game.GameData
{
    public sealed class NpcGameData
    {
        public static NpcGameData Instance { get; } = new();
        public Dictionary<uint, Models.Game.NPChar.NpcSpawnerTemplate> Templates { get; } = [];
        public Models.Game.NPChar.NpcSpawnerTemplate? GetNpcSpawnerTemplate(uint id) => Templates.GetValueOrDefault(id);
    }
}
namespace AAEmu.Game.Core.Managers.World
{
    public sealed record XmlWorld(uint IsInstance);
    public sealed record WorldTemplate(string Name, XmlWorld XmlWorld);
    public sealed class WorldManager
    {
        public static WorldManager Instance { get; } = new();
        public Dictionary<uint, WorldTemplate> Worlds { get; } = [];
        public WorldTemplate? GetWorldTemplateByZoneKey(uint id) => Worlds.GetValueOrDefault(id);
    }
}
namespace AAEmu.World.Core.Network
{
    public sealed class Units
    {
        public Dictionary<uint, byte[]> Rows { get; } = [];
        public bool TryGet(uint id, out byte[]? raw) => Rows.TryGetValue(id, out raw);
    }
    public sealed class ZoneConnection
    {
        public uint ZoneId { get; init; }
        public uint InstanceId { get; init; }
        public Units Units { get; } = new();
        public List<byte[]> Frames { get; } = [];
        public void SendPacket(Packets.ZonePacket packet) => Frames.Add(packet.Encode());
    }
}
namespace AAEmu.World.Core.Relay
{
    public static class ZoneGameDataRootResolver
    {
        public static string? Root { get; set; }
        public static string? TryGetRoot() => Root;
    }
}
