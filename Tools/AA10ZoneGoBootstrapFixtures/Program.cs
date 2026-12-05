using System.Collections;
using System.Reflection;
using System.Runtime.Loader;
using System.Security.Cryptography;
using System.Text.Json;

// Invoke only existing packet constructors/encoders; never start Game/World.
// Load Game read-only in place, without copying its transitive dependencies.
if (args.Length != 2) throw new ArgumentException("Pass repository root and output JSON");
var repo = Path.GetFullPath(args[0]);
var gameDirectory = Path.Combine(repo, "AAEmu.Game/bin/Release/net10.0");
var worldDirectory = Path.Combine(repo, "AAEmu.WorldServer/AAEmu.World/bin/Release/net10.0");
AssemblyLoadContext.Default.Resolving += (_, name) =>
{
    foreach (var directory in new[] { gameDirectory, worldDirectory })
    {
        var file = Path.Combine(directory, name.Name + ".dll");
        if (File.Exists(file)) return AssemblyLoadContext.Default.LoadFromAssemblyPath(file);
    }
    return null;
};
var game = AssemblyLoadContext.Default.LoadFromAssemblyPath(Path.Combine(gameDirectory, "AAEmu.Game.dll"));
var world = AssemblyLoadContext.Default.LoadFromAssemblyPath(Path.Combine(worldDirectory, "AAEmu.World.dll"));
var factionType = game.GetType("AAEmu.Game.Models.Game.Faction.SystemFaction", throwOnError: true)!;
var relationType = game.GetType("AAEmu.Game.Models.Game.Faction.FactionRelation", throwOnError: true)!;
var first = Activator.CreateInstance(factionType)!;
Set(first, "Id", 148u); Set(first, "MotherId", 3u); Set(first, "Name", "Facción ñ");
Set(first, "OwnerId", 0xfedcba98u); Set(first, "OwnerName", "Propietario");
Set(first, "UnitOwnerType", (sbyte)-2); Set(first, "PoliticalSystem", (byte)7);
Set(first, "Created", DateTime.UnixEpoch.AddSeconds(0x11223344));
Set(first, "AggroLink", true); Set(first, "DiplomacyTarget", false);
Set(first, "AllowChangeName", (byte)2); Set(first, "RenameTime", DateTime.UnixEpoch.AddSeconds(0x55667788));
Set(first, "IntegrationFaction", true);
var second = Activator.CreateInstance(factionType)!;
Set(second, "Id", 149u); Set(second, "Name", "Otra"); Set(second, "OwnerName", "");
var relation = Activator.CreateInstance(relationType)!;
Set(relation, "Id", 149u); Set(relation, "Id2", 148u); Set(relation, "State", (byte)3);
Set(relation, "NextState", (byte)4); Set(relation, "UpdaterId", 0xf0e1d2c3u);
Set(relation, "UpdaterName", "Actualizador ñ"); Set(relation, "ConfirmerId", 0x12345678u); Set(relation, "ConfirmerName", "Confirmador");
Set(relation, "UpdateTime", DateTime.UnixEpoch.AddSeconds(123456)); Set(relation, "ChangeTime", DateTime.UnixEpoch.AddSeconds(654321));
var fixtures = new List<object>();
Add("faction-first", ListPacket("WZFactionListPacket", factionType, 2, first));
Add("faction-last", ListPacket("WZFactionListPacket", factionType, 2, second));
Add("relation", ListPacket("WZFactionRelationListPacket", relationType, 1, relation));
Add("spawner-empty-final", Packet("WZSpawnerListPacket"));
Add("time-of-day", Packet("WZTimeOfDayPacket", 6.25f));
Add("detailed-time", Packet("WZDetailedTimeOfDayPacket", 6.25f, 0.0012f, 0f, 24f));
Add("world-time", Packet("WZWorldGameTimePacket", 45555u));
Add("world-owned-gimmick-movement", Packet("WZGimmickMovementPacket", -17, -2,
    0xfedcba9876543210ul, 0x0123456789abcdeful, 12.5f,
    0.1f,0.2f,0.3f,0.4f, 1f,2f,3f, 4f,5f,6f, 1.25f));
File.WriteAllText(args[1], JsonSerializer.Serialize(new
{
    schema_version = 1, evidence = "Synthetic sentinels encoded by existing compiled C# packet producers; not native traffic",
    game_assembly_sha256 = Hash(Path.Combine(gameDirectory, "AAEmu.Game.dll")),
    world_assembly_sha256 = Hash(Path.Combine(worldDirectory, "AAEmu.World.dll")), fixtures
}, new JsonSerializerOptions { WriteIndented = true }) + "\n");
Console.WriteLine($"Generated {fixtures.Count} production-encoder bootstrap fixtures; no services started");

void Set(object target, string property, object value)
{
    var field = target.GetType().GetProperty(property)!;
    field.SetValue(target, field.PropertyType.IsEnum ? Enum.ToObject(field.PropertyType, value) : value);
}
object Packet(string name, params object[] arguments) => Activator.CreateInstance(
    world.GetType("AAEmu.World.Core.Packets.Wz." + name, throwOnError: true)!, arguments)!;
object ListPacket(string name, Type entryType, uint total, params object[] entries)
{
    var list = (IList)Activator.CreateInstance(typeof(List<>).MakeGenericType(entryType))!;
    foreach (var entry in entries) list.Add(entry);
    var type = world.GetType("AAEmu.World.Core.Packets.Wz." + name, throwOnError: true)!;
    return type.GetConstructors(BindingFlags.Instance | BindingFlags.NonPublic).Single(c => c.GetParameters().Length == 2)
        .Invoke([total, list]);
}
void Add(string name, object packet)
{
    var frame = (byte[])packet.GetType().GetMethod("Encode")!.Invoke(packet, null)!;
    fixtures.Add(new { name, frame_hex = Convert.ToHexString(frame).ToLowerInvariant() });
}
static string Hash(string path) { using var f = File.OpenRead(path); return Convert.ToHexString(SHA256.HashData(f)).ToLowerInvariant(); }
