using System.Numerics;
using System.Reflection;
using System.Runtime.Loader;
using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Commons.Network;

if (args.Length != 2) throw new ArgumentException("Pass repository root and output JSON");
var repo = Path.GetFullPath(args[0]);
var gameDirectory = Path.Combine(repo, "AAEmu.Game/bin/Release/net10.0");
var worldDirectory = Path.Combine(repo, "AAEmu.WorldServer/AAEmu.World/bin/Release/net10.0");
AssemblyLoadContext.Default.Resolving += (_, name) =>
{
    foreach (var directory in new[] { gameDirectory, worldDirectory })
    {
        var path = Path.Combine(directory, name.Name + ".dll");
        if (File.Exists(path)) return AssemblyLoadContext.Default.LoadFromAssemblyPath(path);
    }
    return null;
};
var game = AssemblyLoadContext.Default.LoadFromAssemblyPath(Path.Combine(gameDirectory, "AAEmu.Game.dll"));
var world = AssemblyLoadContext.Default.LoadFromAssemblyPath(Path.Combine(worldDirectory, "AAEmu.World.dll"));
object New(string name, params object[] values) => Activator.CreateInstance(game.GetType(name, true)!, values)!;
var template = New("AAEmu.Game.Models.Game.NPChar.NpcTemplate");
Set(template, "Scale", 1.25f);
var npc = New("AAEmu.Game.Models.Game.NPChar.Npc");
Set(npc, "Template", template); Set(npc, "ObjId", 0x112233u); Set(npc, "TemplateId", 0xf0e1d2c3u);
Set(npc, "Name", "NPC ñ"); Set(npc, "Hp", 12345); Set(npc, "Mp", 6789); Set(npc, "Level", (byte)55);
Set(npc, "UnitStateWorldId", (sbyte)-1); Set(npc, "UnitStateRegionId", (sbyte)-2);
Set(npc, "ModelId", 0x88776655u);
var packet = New("AAEmu.Game.Core.Packets.G2C.SCUnitStatePacket", npc);
var fixtures = new List<object>();
for (byte ext = 0; ext <= 3; ext++)
{
    var modelType = game.GetType("AAEmu.Game.Models.Game.Units.UnitCustomModelType", true)!;
    var model = New("AAEmu.Game.Models.Game.Units.UnitCustomModelParams", Enum.ToObject(modelType, ext));
    Set(model, "HairColor", 0xf1e2d3c4u); Set(model, "TwoToneFirstWidth", 0.25f);
    Set(model, "SkinColorId", 0x12345678u); Set(model, "BodyWeight", 1.5f);
    Set(npc, "ModelParams", model);
    var stream = new PacketStream();
    stream.Write(100200u); stream.Write((byte)2); stream.Write((byte)3); stream.Write((ushort)0x4567);
    stream.Write((byte)0); stream.Write(0xfedcba9876543210ul); stream.Write(0x0123456789abcdeful);
    stream.Write(true); stream.Write(false); stream.Write(4.5f); stream.Write((sbyte)0);
    packet.GetType().GetMethod("WriteWzUnitStateAndBuffs")!.Invoke(packet, [stream, new Vector3(-123.25f, 456.5f, 78.125f), null]);
    stream.Write(0.75f); stream.Write(3u); stream.Write(0xabcdef12u); stream.Write((byte)4);
    fixtures.Add(new { name = "npc-appearance-" + ext, opcode = 2, body_hex = Convert.ToHexString(stream.GetBytes()).ToLowerInvariant() });
}
var equipment = npc.GetType().GetProperty("Equipment")!.GetValue(npc)!;
var equipmentItems = (System.Collections.IList)equipment.GetType().GetProperty("Items")!.GetValue(equipment)!;
foreach (var slot in new[] {27,31,32,33})
foreach (var variant in new[] {"equipment","base","empty"})
{
    equipmentItems.Clear();
    var item = New("AAEmu.Game.Models.Game.Items." + (variant == "equipment" ? "EquipItem" : "Item"));
    Set(item,"Slot",slot); Set(item,"TemplateId",variant == "empty" ? 0u : 0x55667788u);
    Set(item,"Id",0xfedcba9876543210ul); Set(item,"Grade",(byte)13); Set(item,"Count",3);
    Set(item,"WorldId",(byte)7); Set(item,"LifespanMins",-17); Set(item,"MadeUnitId",0xf0e1d2c3u);
    Set(item,"CreateTime",new DateTime(2024,1,2,3,4,5,DateTimeKind.Utc));
    Set(item,"UnsecureTime",DateTime.MinValue); Set(item,"UnpackTime",DateTime.UnixEpoch);
    Set(item,"ChargeUseSkillTime",new DateTime(2024,1,3,3,4,5,DateTimeKind.Utc));
    if (variant == "equipment")
    {
        Set(item,"Durability",(byte)127); Set(item,"ChargeCount",0xbeef);
        Set(item,"ChargeStartTime",new DateTime(2023,1,2,3,4,5,DateTimeKind.Utc));
        Set(item,"ScaledA",(ushort)0x1234); Set(item,"EvolveChance",(ushort)0xabcd);
        Set(item,"ChargeProcTime",new DateTime(2023,2,2,3,4,5,DateTimeKind.Utc));
        Set(item,"MappingFailBonus",(byte)201); Set(item,"ElementLevel",(byte)202);
        Set(item,"ImageItemTemplateId",0x10203040u);
        Set(item,"GemData",Enumerable.Range(0,18).Select(i=> (i%4) switch {0=>0x11u,1=>0x2233u,2=>0x445566u,_=>0x89abcdefu}).ToArray());
    }
    equipmentItems.Add(item);
    var stream = new PacketStream();
    stream.Write(100200u); stream.Write((byte)2); stream.Write((byte)3); stream.Write((ushort)0x4567);
    stream.Write((byte)0); stream.Write(0xfedcba9876543210ul); stream.Write(0x0123456789abcdeful);
    stream.Write(true); stream.Write(false); stream.Write(4.5f); stream.Write((sbyte)0);
    packet.GetType().GetMethod("WriteWzUnitStateAndBuffs")!.Invoke(packet,[stream,new Vector3(-123.25f,456.5f,78.125f),null]);
    stream.Write(0.75f); stream.Write(3u); stream.Write(0xabcdef12u); stream.Write((byte)4);
    fixtures.Add(new {name=$"npc-full-{variant}-{slot}",opcode=2,body_hex=Convert.ToHexString(stream.GetBytes()).ToLowerInvariant()});
}
equipmentItems.Clear();
var ambient = new PacketStream();
ambient.Write(100200u); ambient.Write(9075u); ambient.Write((byte)0); ambient.Write((byte)0); ambient.Write((ushort)0);
ambient.Write(8172u); ambient.Write(0u); ambient.Write(0u); ambient.Write((byte)0);
ambient.Write(1387.93f); ambient.Write(1768.73f); ambient.Write(126.146f); ambient.Write(-3.03687f); ambient.Write(1.25f);
ambient.Write((byte)0); ambient.Write(0ul); ambient.Write(0ul); ambient.Write(""); ambient.Write("");
ambient.Write(0u); ambient.Write((sbyte)0); ambient.Write(false); ambient.Write(false); ambient.Write(0f); ambient.Write(false);
var ambientBody = ambient.GetBytes();
var parsed = world.GetType("AAEmu.World.Core.Relay.ZwSpawnNpcParser", true)!.GetMethod("TryParse")!.Invoke(null, [ambientBody]);
if (parsed is null) throw new InvalidDataException("Production ZWSpawnNpc parser rejected ambient fixture");
fixtures.Add(new { name = "ambient-spawn-production-parser-accepted", opcode = 2, body_hex = Convert.ToHexString(ambientBody).ToLowerInvariant() });
File.WriteAllText(args[1], JsonSerializer.Serialize(new
{
    schema_version = 1, evidence = "Synthetic NPC sentinels encoded by production UnitState serializer; ambient validated by production ZW parser. Not native captures.",
    game_assembly_sha256 = Hash(Path.Combine(gameDirectory, "AAEmu.Game.dll")),
    world_assembly_sha256 = Hash(Path.Combine(worldDirectory, "AAEmu.World.dll")), fixtures
}, new JsonSerializerOptions { WriteIndented = true }) + "\n");
Console.WriteLine($"Generated {fixtures.Count} entity fixtures; no services started or Game runtime copied");

static void Set(object target, string name, object value)
{
    var property = target.GetType().GetProperty(name)!;
    property.SetValue(target, value);
}
static string Hash(string path) { using var f = File.OpenRead(path); return Convert.ToHexString(SHA256.HashData(f)).ToLowerInvariant(); }
