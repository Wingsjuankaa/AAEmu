using System.Runtime.CompilerServices;
using System.Runtime.Loader;
using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Game;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;
using AAEmu.World.Core.Packets.Wz;

if (args.Length != 2) throw new ArgumentException("Pass repository root and output JSON");
var repo = Path.GetFullPath(args[0]);
var gameDirectory = Path.Combine(repo, "AAEmu.Game/bin/Release/net10.0");
AssemblyLoadContext.Default.Resolving += (_, name) =>
{
    var path = Path.Combine(gameDirectory, name.Name + ".dll");
    return File.Exists(path) ? AssemblyLoadContext.Default.LoadFromAssemblyPath(path) : null;
};
AssemblyLoadContext.Default.LoadFromAssemblyPath(Path.Combine(gameDirectory, "AAEmu.Game.dll"));
Generate(repo, args[1]);

// Keep Game-dependent JIT after the read-only resolver and explicit load above.
[MethodImpl(MethodImplOptions.NoInlining)]
static void Generate(string root, string output)
{
    var fixtures = new List<object>();
    foreach (var creatorType in new[] { BaseUnitType.Character, BaseUnitType.Npc })
    foreach (var code in new[] { 0,1,2,3,4,5,6,7,8,9,255 })
    foreach (var trailingType in new[] { 0,1,2,4 })
    {
        var request = new WorldNpcSpawnerEventRequest(
            0x123456u, creatorType, 0xfedcba9876543210ul, unchecked((long)0x89abcdef01234567ul),
            0x76543210u, 0x10203040aabbccddul, 0xa5, 113075u,
            unchecked((NpcSpawnerEvent)code), (NpcSpawnerEventType)trailingType, 1.25f,
            (code & 1) != 0, (code & 2) != 0);
        var frame = new WZNpcSpawnerEventPacket(request).Encode();
        if (frame.Length != 37) throw new InvalidDataException("Default-reason frame width changed");
        fixtures.Add(new { name = $"{creatorType}-{code}-{trailingType}", creator_type = (byte)creatorType,
            code, trailing_type = trailingType, frame_hex = Convert.ToHexString(frame).ToLowerInvariant() });
    }
    var files = new[] {
        "AAEmu.WorldServer/AAEmu.World/Core/Packets/ZonePacket.cs",
        "AAEmu.WorldServer/AAEmu.World/Core/Packets/Wz/WZNpcSpawnerEventPacket.cs",
        "AAEmu.WorldServer/AAEmu.World/Core/Packets/Wz/WzOpcodes.cs",
        "AAEmu.Game/WorldIntegration.cs",
        "AAEmu.Game/Models/Game/NPChar/NpcSpawnerEvent.cs",
        "AAEmu.Game/Models/Game/Units/BaseUnitType.cs" };
    var hashes = files.ToDictionary(p => p, p => Hash(Path.Combine(root, p)));
    File.WriteAllText(output, JsonSerializer.Serialize(new {
        schema_version = 1,
        evidence = "Synthetic sentinels from current linked production packet writer and existing compiled Game request record; not native traffic",
        game_assembly_sha256 = Hash(Path.Combine(root, "AAEmu.Game/bin/Release/net10.0/AAEmu.Game.dll")),
        source_files = hashes, fixtures
    }, new JsonSerializerOptions { WriteIndented = true })+"\n");
    Console.WriteLine($"Generated {fixtures.Count} current-writer spawner event fixtures; Game loaded read-only in place");
}
static string Hash(string path) { using var f = File.OpenRead(path); return Convert.ToHexString(SHA256.HashData(f)).ToLowerInvariant(); }
