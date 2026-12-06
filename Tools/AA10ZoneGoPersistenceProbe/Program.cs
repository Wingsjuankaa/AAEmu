using System.Buffers.Binary;
using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Game.Core.Managers.World;
using AAEmu.Game.GameData;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Packets.Wz;
using AAEmu.World.Core.Relay;
using Entry = AAEmu.World.Core.Relay.ZoneNpcSpawnerCatalog.PersistentSpawnerEntry;

if (args.Length != 2) throw new ArgumentException("Pass repository root and output JSON");
var checks = 0;
void Check(bool ok, string message)
{
    if (!ok) throw new InvalidOperationException(message);
    checks++;
}
var temp = Path.Combine(Path.GetTempPath(), "zonego-persistence-" + Guid.NewGuid().ToString("N"));
Directory.CreateDirectory(temp);
try
{
    ZoneGameDataRootResolver.Root = temp;
    WorldManager.Instance.Worlds[900] = new("probe", new(1));
    WorldManager.Instance.Worlds[901] = new("probe", new(1));
    WorldManager.Instance.Worlds[179] = new("main_world", new(0));
    WorldManager.Instance.Worlds[902] = new("local_without_indun_catalog", new(0));
    WorldManager.Instance.Worlds[903] = new("main_world", new(1));
    WorldManager.Instance.Worlds[904] = new("another_local_world", new(0));
    var templates = NpcGameData.Instance.Templates;
    templates[400] = new() { Npcs = [new(101, "Npc"), new(202, "Npc")] };
    templates[401] = new() { SaveIndun = false, Npcs = [new(101, "Npc")] };
    templates[402] = new() { MaxPopulation = 2, Npcs = [new(101, "Npc")] };
    templates[403] = new() { Npcs = [new(101, "NpcGroup")] };
    templates[404] = new() { ActivationState = false, Npcs = [new(202, "Npc")] };
    foreach (var zone in new[] { 900, 901, 902, 903, 904, 179 })
    {
        var name = WorldManager.Instance.Worlds[(uint)zone].Name;
        var path = Path.Combine(temp, $"worlds/{name}/level_design/zone/{zone}/zone_server");
        Directory.CreateDirectory(path);
        File.WriteAllText(Path.Combine(path, "npc_spawners.g"),
            string.Join("", Enumerable.Range(0, 6).Select(i => $"spawner\nspawnerId {70+i}\nspawnerType {400+i}\n")));
    }
    var a = new ZoneConnection { ZoneId = 900, InstanceId = 7 };
    var b = new ZoneConnection { ZoneId = 900, InstanceId = 8 };
    var c = new ZoneConnection { ZoneId = 901, InstanceId = 7 };
    Entry Row(ZoneConnection connection, uint id = 70) =>
        ZoneNpcSpawnerCatalog.GetPersistentSpawners(connection.ZoneId, connection.InstanceId).Single(e => e.Id == id);
    ZwSpawnNpcParsed Spawn(uint npc, uint type = 400, uint id = 70) =>
        new() { SpawnerId = id, SpawnerType = type, TemplateId = npc };
    Check(ZoneNpcSpawnerCatalog.GetPersistentSpawners(900, 7).Count == 2, "eligibility gates changed");
    Check(ZoneNpcSpawnerCatalog.GetPersistentSpawners(902, 7).Count == 2, "dedicated local world with XML=0 excluded");
    Check(ZoneNpcSpawnerCatalog.GetPersistentSpawners(903, 7).Count == 0, "XML=1 or nonzero instance ID overrode main-world mode");
    Check(ZoneNpcSpawnerCatalog.GetPersistentSpawners(904, 7).Count == 2, "dedicated local mode incorrectly required an IndunZone catalog row");
    Check(ZoneNpcSpawnerCatalog.GetPersistentSpawners(999, 7).Count == 0, "unresolved world acquired persistence");
    Check(Row(a) == new Entry(70, 0, 1), "initial type must not force the spawner descriptor as an NPC");
    Check(Row(a, 74) == new Entry(74, 0, 0), "inactive seed changed");
    Check(ZoneNpcSpawnerCatalog.SetState(a, Spawn(202), true), "weighted NPC member rejected");
    Check(Row(a) == new Entry(70, 202, 1), "selected NPC identity was not retained");
    Check(Row(b).Type == 0 && Row(c).Type == 0, "state leaked between instances/zones");
    foreach (var invalid in new[] { Spawn(0), Spawn(999), Spawn(101, 401), Spawn(101, 400, 71), Spawn(101, 400, 999) })
    {
        Check(!ZoneNpcSpawnerCatalog.SetState(a, invalid, false), "unknown placement/descriptor/member accepted");
        Check(Row(a) == new Entry(70, 202, 1), "rejection mutated saved identity");
    }
    // Actual raw parser + catalog route used by MarkUnitDead.
    var raw = new byte[78];
    BinaryPrimitives.WriteUInt32LittleEndian(raw, 70);
    BinaryPrimitives.WriteUInt32LittleEndian(raw.AsSpan(4), 400);
    BinaryPrimitives.WriteUInt32LittleEndian(raw.AsSpan(12), 202);
    a.Units.Rows[99] = raw;
    Check(ZoneNpcSpawnerCatalog.MarkUnitDead(a, 99), "tracked death rejected");
    Check(Row(a) == new Entry(70, 202, 0), "death lost NPC identity");
    Check(!ZoneNpcSpawnerCatalog.MarkUnitDead(a, 98), "missing unit accepted");
    Check(ZoneNpcSpawnerCatalog.SetState(b, Spawn(101), true), "second instance spawn rejected");
    ZoneNpcSpawnerCatalog.RemoveInstance(7);
    Check(Row(a) == new Entry(70, 0, 1) && Row(c) == new Entry(70, 0, 1), "recycled instance retained previous run");
    Check(Row(b) == new Entry(70, 101, 1), "instance removal affected another instance");
    ZoneNpcSpawnerCatalog.Invalidate(900);
    Check(Row(b) == new Entry(70, 0, 1), "zone invalidation retained state");
    Check(ZoneNpcSpawnerCatalog.GetPersistentSpawners(179, 7).Count == 0, "open world accepted persistence");
    Check(ZoneNpcSpawnerCatalog.GetPersistentSpawners(0, 7).Count == 0, "zero zone accepted");
    Environment.SetEnvironmentVariable("AAEMU_WZ_EMPTY_SPAWNER_LIST", "1");
    Check(ZoneNpcSpawnerCatalog.GetPersistentSpawners(900, 7).Count == 0, "explicit opt-out ignored");
    Environment.SetEnvironmentVariable("AAEMU_WZ_EMPTY_SPAWNER_LIST", null);

    // Deliberately unsorted and with distinct NPC/spawner namespaces and high bits.
    // State=2 is retained on wire; native AddPersistentSpawners treats only 1 as active.
    var entries = Enumerable.Range(0, 201).Select(i => new Entry((uint)(9000-i), 0xf0000000u+(uint)i, (byte)(i%3))).ToArray();
    WZSpawnerListPacket.SendAll(a, entries);
    Check(a.Frames.Count == 3, "201 entries did not produce 3 chunks");
    var cursor = 0;
    for (var i = 0; i < a.Frames.Count; i++)
    {
        var frame = a.Frames[i];
        var count = Math.Min(100, entries.Length-cursor);
        Check(BinaryPrimitives.ReadUInt16LittleEndian(frame) == 4+count*9 &&
            BinaryPrimitives.ReadUInt16LittleEndian(frame.AsSpan(2)) == 5 &&
            frame[4] == (i==2 ? 1 : 0) && frame[5] == count && frame.Length == 6+count*9, "chunk envelope differs");
        for (var j = 0; j < count; j++)
        {
            var at = 6+j*9;
            var expected = entries[cursor++];
            Check(BinaryPrimitives.ReadUInt32LittleEndian(frame.AsSpan(at)) == expected.Id &&
                BinaryPrimitives.ReadUInt32LittleEndian(frame.AsSpan(at+4)) == expected.Type &&
                frame[at+8] == expected.State, "chunk field/order differs");
        }
    }
    var empty = new ZoneConnection();
    WZSpawnerListPacket.SendAll(empty, []);
    Check(empty.Frames.Count == 1 && Convert.ToHexString(empty.Frames[0]) == "040005000100", "empty final gate differs");
    Check(ZoneNpcSpawnerCatalog.SetState(a, Spawn(202), false), "saved dead entry rejected");
    var saved = new WZSpawnerListPacket([Row(a)], true).Encode();
    string[] sources = [
        "Tools/AA10ZoneGoPersistenceProbe/Program.cs", "Tools/AA10ZoneGoPersistenceProbe/Stubs.cs",
        "Tools/AA10ZoneGoPersistenceProbe/AA10ZoneGoPersistenceProbe.csproj",
        "AAEmu.WorldServer/AAEmu.World/Core/Relay/ZoneNpcSpawnerCatalog.cs",
        "AAEmu.WorldServer/AAEmu.World/Core/Relay/ZwSpawnNpcParser.cs",
        "AAEmu.WorldServer/AAEmu.World/Core/Packets/ZonePacket.cs",
        "AAEmu.WorldServer/AAEmu.World/Core/Packets/Wz/WzOpcodes.cs",
        "AAEmu.WorldServer/AAEmu.World/Core/Packets/Wz/WZSpawnerListPacket.cs",
        "AAEmu.Game/Models/Game/Units/BaseUnitType.cs", "AAEmu.Commons/bin/Release/net10.0/AAEmu.Commons.dll"
    ];
    var manifest = new {
        schema_version = 1, scope = "linked production catalog/parser/packet; synthetic data and connection stubs; no live instance restoration",
        checks, production_source_sha256 = sources.ToDictionary(p => p, p => Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(Path.Combine(args[0], p)))).ToLowerInvariant()),
        fixtures = a.Frames.Select((frame, i) => new { name = $"chunk-{i}", frame_hex = Convert.ToHexString(frame).ToLowerInvariant() }),
        saved_dead_frame_hex = Convert.ToHexString(saved).ToLowerInvariant(),
        empty_frame_hex = Convert.ToHexString(empty.Frames[0]).ToLowerInvariant()
    };
    File.WriteAllText(args[1], JsonSerializer.Serialize(manifest, new JsonSerializerOptions { WriteIndented = true }) + "\n");
    Console.WriteLine(JsonSerializer.Serialize(new { persistence_probe = "passed", checks, chunks = a.Frames.Count, entries = entries.Length }));
}
finally
{
    Environment.SetEnvironmentVariable("AAEMU_WZ_EMPTY_SPAWNER_LIST", null);
    ZoneNpcSpawnerCatalog.Invalidate();
    ZoneGameDataRootResolver.Root = null;
    Directory.Delete(temp, true);
}
