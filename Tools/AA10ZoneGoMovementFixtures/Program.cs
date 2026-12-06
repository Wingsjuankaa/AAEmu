using System.Reflection;
using System.Runtime.Loader;
using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Commons.Network;

if (args.Length != 2) throw new ArgumentException("Pass repo root and output JSON");
var directory = Path.Combine(Path.GetFullPath(args[0]), "AAEmu.Game/bin/Release/net10.0");
AssemblyLoadContext.Default.Resolving += (_, name) =>
{
    var path = Path.Combine(directory, name.Name + ".dll");
    return File.Exists(path) ? AssemblyLoadContext.Default.LoadFromAssemblyPath(path) : null;
};
var gamePath = Path.Combine(directory, "AAEmu.Game.dll");
var game = AssemblyLoadContext.Default.LoadFromAssemblyPath(gamePath);
var type = game.GetType("AAEmu.Game.Models.Game.Units.Movements.UnitMoveType", true)!;
var fixtures = new List<object>();
foreach (var (name, actorFlags, flags) in new (string, ushort, byte)[]
         { ("ground", 4, 2), ("fall", 0x80, 2), ("ground-object", 0x20, 2),
           ("hanging-controller", 0x40, 0x10), ("pushed", 0x100, 4), ("all-readable-arms", 0x1ff, 0x12) })
{
    var movement = Activator.CreateInstance(type)!;
    Set(movement, "Time", 0xfedcba98u); Set(movement, "Flags", flags); Set(movement, "ScType", 0x89abcdefu); Set(movement, "Phase", (byte)5);
    Set(movement, "X", -123.25f); Set(movement, "Y", 456.5f); Set(movement, "Z", 78.125f);
    Set(movement, "VelX", (short)1024); Set(movement, "VelY", (short)-512); Set(movement, "VelZ", (short)17);
    Set(movement, "RotationX", (sbyte)-127); Set(movement, "RotationY", (sbyte)126); Set(movement, "RotationZ", (sbyte)-31);
    Set(movement, "DeltaMovement", new sbyte[] { 7, -8, 9 }); Set(movement, "Stance", (byte)1); Set(movement, "Alertness", (byte)2);
    Set(movement, "ActorFlags", actorFlags); Set(movement, "FallVel", (ushort)0xfedc);
    Set(movement, "GcFlags", (byte)3); Set(movement, "GcPart", (ushort)0x3456); Set(movement, "GcPartId", (ushort)0x789a);
    Set(movement, "X2", 12.75f); Set(movement, "Y2", -3.5f); Set(movement, "Z2", -10.25f);
    Set(movement, "RotationX2", (sbyte)11); Set(movement, "RotationY2", (sbyte)-22); Set(movement, "RotationZ2", (sbyte)33);
    Set(movement, "GcId", 0x76543210u); Set(movement, "ClimbData", 0xf1e2d3c4u); Set(movement, "MaxPushedUnitId", 0xdeadbeefu);
    var stream = new PacketStream(); stream.Write(1); stream.WriteBc(0x112233u); stream.Write((byte)1);
    type.GetMethod("Write")!.Invoke(movement, [stream]);
    var body = stream.GetBytes();
    var decoder = new PacketStream(); decoder.Insert(0, body); decoder.ReadInt32(); decoder.ReadBc(); decoder.ReadByte();
    var decoded = Activator.CreateInstance(type)!; type.GetMethod("Read")!.Invoke(decoded, [decoder]);
    if (decoder.Pos != body.Length || decoder.Overran) throw new InvalidDataException("Production movement reader did not consume fixture");
    fixtures.Add(new { name, actor_flags = actorFlags, flags, body_hex = Convert.ToHexString(body).ToLowerInvariant(),
        x = (float)type.GetProperty("X")!.GetValue(decoded)!, y = (float)type.GetProperty("Y")!.GetValue(decoded)!, z = (float)type.GetProperty("Z")!.GetValue(decoded)! });
}
File.WriteAllText(args[1], JsonSerializer.Serialize(new { schema_version = 1,
    evidence = "Synthetic sentinels from production UnitMoveType writer and reader; not native captures",
    game_assembly_sha256 = Hash(gamePath), fixtures }, new JsonSerializerOptions { WriteIndented = true }) + "\n");
Console.WriteLine($"Generated {fixtures.Count} production movement fixtures; no services started");

static void Set(object target, string name, object value)
{
    var property = target.GetType().GetProperty(name)!;
    property.SetValue(target, property.PropertyType.IsEnum ? Enum.ToObject(property.PropertyType, value) : value);
}
static string Hash(string path) { using var f = File.OpenRead(path); return Convert.ToHexString(SHA256.HashData(f)).ToLowerInvariant(); }
