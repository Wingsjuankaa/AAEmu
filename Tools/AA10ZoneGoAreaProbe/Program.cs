using System.Buffers.Binary;
using System.Collections.Concurrent;
using System.Numerics;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using AAEmu.Commons.Exceptions;
using AAEmu.Game.Models.CryEngine.Mission;
using AAEmu.Game.Models.CryEngine.Readers;
using AAEmuGeoData.Scripts.CryEngine.Mission;

if (args.Length is < 3 or > 4 || (args.Length == 4 && args[3] != "--measure"))
    throw new ArgumentException("Pass project root, independent area-records JSON, output JSON, optional --measure");
if (!OperatingSystem.IsLinux()) throw new PlatformNotSupportedException("Run only in Linux Docker");
var started = DateTimeOffset.UtcNow;
var root = Path.GetFullPath(args[0]);
using var reference = JsonDocument.Parse(File.ReadAllText(args[1]));
Require(reference.RootElement.GetProperty("profile").GetString() == "native-area-four-section-prefix-v1", "reference profile");
var sourceResults = reference.RootElement.GetProperty("results").EnumerateArray().ToArray();
Require(sourceResults.Length == 3, "expected exactly three retail sources");
var cases = new List<object>();
var retail = new List<object>();
var failures = 0;
var measuredPaths = new List<byte[]>();
foreach (var expected in sourceResults)
{
    var entry = expected.GetProperty("source_entry").GetString();
    var path = entry switch
    {
        "game/worlds/main_world/paths/061_060/areasmission0.bai" => "artifacts/zonego/assets-179/extracted/" + entry,
        "game/worlds/main_world/paths/061_058/areasmission0.bai" => "artifacts/zonego/native-navigation/area-assets/" + entry,
        "game/worlds/instance_training_camp_1on1_ga/zone/406/areasmission0.bai" => "forensics/output/aa10-client-forensics/sandbox-zone-separate-20261029/assets/donor-ga/worlds/instance_training_camp_1on1_ga/zone/406/areasmission0.bai",
        _ => throw new InvalidDataException("unexpected retail source")
    };
    var data = File.ReadAllBytes(Path.Combine(root, path));
    Require(data.Length == expected.GetProperty("input_bytes").GetInt32() &&
        Sha(data) == expected.GetProperty("input_sha256").GetString(), "retail source identity");
    var isZonePrefix = entry.Contains("/zone/");
    if (!isZonePrefix) measuredPaths.Add(data);
    RunCase("retail/" + entry, () =>
    {
        var (reader, consumed) = Parse(data);
        var sections = expected.GetProperty("sections").EnumerateArray().ToArray();
        var shapes = new[] { reader.ForbiddenAreasList, reader.DesignerForbiddenAreasList, reader.ForbiddenBoundariesList };
        for (var i = 0; i < shapes.Length; i++)
            CompareShapes(shapes[i], sections[i == 0 ? 0 : i + 1]);
        var modifiers = sections[1].GetProperty("records").EnumerateArray().ToArray();
        Require(reader.NavigationModifiers.Count == modifiers.Length, "modifier count");
        for (var i = 0; i < modifiers.Length; i++) CompareModifier(reader.NavigationModifiers[i], modifiers[i]);
        Require(consumed == expected.GetProperty("bytes_consumed").GetInt32(), "four-section stop offset");
        Require(data.Length - consumed == expected.GetProperty("bytes_remaining").GetInt32(), "opaque remainder size");
        Require(Sha(data.AsSpan((int)consumed)) == expected.GetProperty("opaque_remainder_sha256").GetString(), "opaque remainder hash");
        if (isZonePrefix) Require(consumed == 20 && data.Length == 40, "donor must remain an explicit 20/40 prefix");
        else Require(consumed == data.Length, "observed paths EOF");
        retail.Add(new
        {
            entry, bytes = data.Length, sha256 = Sha(data), consumed, remaining = data.Length - consumed,
            reader_zone_id = 0, interpretation = isZonePrefix ? "four_section_prefix_only_not_complete_zone" : "paths_four_sections",
            modifier_count = reader.NavigationModifiers.Count,
            modifiers = reader.NavigationModifiers.Select(m => new
            {
                m.Name, mission_type_low_u32 = unchecked((uint)m.MissionType),
                waypoint_connections_low_u32 = unchecked((uint)m.WaypointConnections), m.Altered,
                m.Height, m.NodeAutoConnectDistance, m.MaxZ, m.MinZ, archive_building_id = m.BuildingId,
                light = (int)m.AiLightLevel, points = m.Points.Count, point_sha256 = PointsSha(m.Points)
            })
        });
    });
}

// Distinct low/high halves expose width, endian, narrowing and Altered offset.
foreach (var version in new[] { 21, 22 })
foreach (var high in new uint[] { 0, 0x01020304, 0x80000000, uint.MaxValue })
foreach (var altered in new byte[] { 0, 1, 255 })
{
    RunCase($"synthetic/v{version}/high{high:x8}/altered{altered}", () =>
    {
        var data = Fixture(version, high, altered);
        var (reader, consumed) = Parse(data);
        Require(consumed == data.Length, "synthetic trailing section offsets");
        Require(reader.ForbiddenAreasList.Single().Name == "before" &&
            reader.DesignerForbiddenAreasList.Single().Name == "after" &&
            reader.ForbiddenBoundariesList.Single().Name == "boundary", "surrounding section records");
        var m = reader.NavigationModifiers.Single();
        Require(unchecked((uint)m.MissionType) == 0x89abcdef, "mission low32/endian/narrowing");
        Require(unchecked((uint)m.WaypointConnections) == 0x76543210, "connections low32/endian/narrowing");
        Require(m.Altered == (altered != 0), "Altered byte16");
        Require(m.Height == 1.25 && m.NodeAutoConnectDistance == 2.5 && m.MaxZ == 9.75 && m.MinZ == -3.5 &&
            m.BuildingId == -1234567 && (int)m.AiLightLevel == 0xa5, "subsequent scalar offsets");
        Require(m.Points.SequenceEqual(new[] { new Vector3(-1.25f, 2.5f, 3.75f), new Vector3(4.5f, -5.25f, 6.125f) }), "point offsets");
    });
}
RunCase("synthetic/reader_point_offset", () =>
{
    var offset = new Vector3(100, -200, 300);
    var (reader, _) = Parse(Fixture(22, 0xaabbccdd, 255), offset);
    Require(reader.NavigationModifiers.Single().Points[0] == new Vector3(98.75f, -197.5f, 303.75f), "modifier point offset");
    Require(reader.ForbiddenAreasList.Single().Points[0] == new Vector3(101, -198, 303), "shape point offset");
});
RunCase("synthetic/every_truncation", () =>
{
    var full = Fixture(22, 0xaabbccdd, 255);
    for (var length = 0; length < full.Length; length++)
    {
        var rejected = false;
        try { Parse(full[..length]); }
        catch (GameException) { rejected = true; }
        Require(rejected, $"accepted truncated prefix {length}/{full.Length}");
    }
});
RunCase("synthetic/version_policy_unchanged", () =>
{
    foreach (var version in new[] { 20, 23 })
    {
        var rejected = false;
        try { Parse(Fixture(version, 0, 0)); }
        catch (GameException) { rejected = true; }
        Require(rejected, "C# version policy changed");
    }
});
object measurement = null;
if (args.Length == 4)
{
    // Warm up the real reader before observing isolated retained allocations.
    foreach (var data in measuredPaths) Parse(data);
    AreasMissionReader.UsedAreaNames = new ConcurrentBag<string>();
    var baseline = GC.GetTotalMemory(forceFullCollection: true);
    var allocatedBefore = GC.GetTotalAllocatedBytes(precise: true);
    var held = new List<AreasMissionReader>();
    foreach (var data in measuredPaths) held.Add(Parse(data).Reader);
    var allocatedBytes = GC.GetTotalAllocatedBytes(precise: true) - allocatedBefore;
    var retained = GC.GetTotalMemory(forceFullCollection: true);
    measurement = new
    {
        scope = "isolated_CSharp_reader_two_paths_already_loaded_input_arrays",
        process_architecture = System.Runtime.InteropServices.RuntimeInformation.ProcessArchitecture.ToString(),
        runtime = System.Runtime.InteropServices.RuntimeInformation.FrameworkDescription,
        baseline_managed_bytes = baseline, retained_managed_bytes = retained,
        managed_delta_bytes = retained - baseline, allocated_bytes = allocatedBytes,
        held_readers = held.Count, held_modifiers = held.Sum(r => r.NavigationModifiers.Count),
        held_points = held.Sum(r => r.NavigationModifiers.Sum(m => m.Points.Count) + r.ForbiddenAreasList.Sum(s => s.Points.Count) +
            r.DesignerForbiddenAreasList.Sum(s => s.Points.Count) + r.ForbiddenBoundariesList.Sum(s => s.Points.Count)),
        includes_process_native_memory = false, functional_zone_memory_measurement = false
    };
    GC.KeepAlive(held);
}
var report = new
{
    profile = "csharp_real_area_reader_native_header_v1", started_utc = started,
    completed_utc = DateTimeOffset.UtcNow, tests = cases, failed_tests = failures, retail,
    reference_sha256 = Sha(File.ReadAllBytes(args[1])),
    assembly_sha256 = Sha(File.ReadAllBytes(typeof(AreasMissionReader).Assembly.Location)),
    dependency_stubs = new[] { "NLog logging only", "GameException message wrapper" },
    real_readers_and_area_types_linked = true, duplicate_name_filter_disabled_for_record_comparison = true,
    donor_full_zone_parsed = false, runtime_building_ids_resolved = false, gameplay_ready = false,
    measurement
};
File.WriteAllText(args[2], JsonSerializer.Serialize(report, new JsonSerializerOptions { WriteIndented = true }) + "\n");
Console.WriteLine(JsonSerializer.Serialize(new { cases = cases.Count, failed_tests = failures, retail_files = retail.Count, output = args[2] }));
return failures == 0 ? 0 : 1;

void RunCase(string name, Action action)
{
    try { action(); cases.Add(new { name, passed = true, error = (string)null }); }
    catch (Exception error) { failures++; cases.Add(new { name, passed = false, error = error.Message }); }
}
static void Require(bool value, string message)
{
    if (!value) throw new InvalidDataException(message);
}
static string Sha(ReadOnlySpan<byte> bytes) => Convert.ToHexString(SHA256.HashData(bytes)).ToLowerInvariant();
static (AreasMissionReader Reader, long Consumed) Parse(byte[] data, Vector3 offset = default)
{
    AreasMissionReader.IgnoreDuplicateAreaNames = false;
    AreasMissionReader.UsedAreaNames = new ConcurrentBag<string>();
    using var stream = new MemoryStream(data, writable: false);
    var reader = new AreasMissionReader(stream, 0) { ReaderPointOffset = offset };
    reader.ReadFile();
    return (reader, stream.Position);
}
static string PointsSha(List<Vector3> points)
{
    using var digest = IncrementalHash.CreateHash(HashAlgorithmName.SHA256);
    Span<byte> raw = stackalloc byte[12];
    foreach (var p in points)
    {
        BinaryPrimitives.WriteSingleLittleEndian(raw, p.X);
        BinaryPrimitives.WriteSingleLittleEndian(raw[4..], p.Y);
        BinaryPrimitives.WriteSingleLittleEndian(raw[8..], p.Z);
        digest.AppendData(raw);
    }
    return Convert.ToHexString(digest.GetHashAndReset()).ToLowerInvariant();
}
static void CompareNameAndPoints(Mission actual, List<Vector3> points, JsonElement expected)
{
    Require(Convert.ToHexString(Encoding.UTF8.GetBytes(actual.Name)).ToLowerInvariant() ==
        expected.GetProperty("name").GetProperty("raw_hex").GetString(), "retail name bytes");
    var p = expected.GetProperty("points");
    Require(points.Count == p.GetProperty("count").GetInt32() && PointsSha(points) == p.GetProperty("raw_xyz_sha256").GetString(), "all retail point bytes");
}
static void CompareShapes(List<AiShape> actual, JsonElement section)
{
    var expected = section.GetProperty("records").EnumerateArray().ToArray();
    Require(actual.Count == expected.Length, "shape count");
    for (var i = 0; i < actual.Count; i++) CompareNameAndPoints(actual[i], actual[i].Points, expected[i]);
}
static void CompareModifier(SpecialArea actual, JsonElement expected)
{
    CompareNameAndPoints(actual, actual.Points, expected);
    Require(unchecked((uint)actual.MissionType) == expected.GetProperty("mission_type_low_u32").GetUInt32(), "retail mission low32");
    Require(unchecked((uint)actual.WaypointConnections) == expected.GetProperty("waypoint_connections_low_u32").GetUInt32(),
        $"retail connections: actual {(int)actual.WaypointConnections}, expected {expected.GetProperty("waypoint_connections_low_u32").GetUInt32()}");
    Require(actual.Altered == expected.GetProperty("altered_nonzero").GetBoolean(), "retail Altered");
    foreach (var (value, key) in new[] { (actual.Height, "height_f32"), (actual.NodeAutoConnectDistance, "node_auto_connect_distance_f32"),
        (actual.MaxZ, "max_z_f32"), (actual.MinZ, "min_z_f32") })
        Require(BitConverter.SingleToUInt32Bits((float)value) == BitConverter.SingleToUInt32Bits(expected.GetProperty(key).GetSingle()), "retail scalar bits: " + key);
    Require(actual.BuildingId == expected.GetProperty("archive_building_id_i32").GetInt32() &&
        (int)actual.AiLightLevel == expected.GetProperty("light_raw_u8").GetInt32(), "retail building/light");
}
static byte[] Fixture(int version, uint high, byte altered)
{
    using var stream = new MemoryStream();
    using var w = new BinaryWriter(stream, Encoding.UTF8, leaveOpen: true);
    void Name(string name) { var b = Encoding.ASCII.GetBytes(name); w.Write(b.Length); w.Write(b); }
    void Shape(string name) { w.Write(1); Name(name); w.Write(1); w.Write(1f); w.Write(2f); w.Write(3f); }
    w.Write(version);
    Shape("before");
    w.Write(1); Name("modifier");
    w.Write(0x89abcdefu); w.Write(high); w.Write(0x76543210u); w.Write(~high); w.Write(altered);
    w.Write(1.25f); w.Write(2.5f); w.Write(9.75f); w.Write(-3.5f); w.Write(-1234567); w.Write((byte)0xa5);
    w.Write(2); w.Write(-1.25f); w.Write(2.5f); w.Write(3.75f); w.Write(4.5f); w.Write(-5.25f); w.Write(6.125f);
    Shape("after"); Shape("boundary");
    w.Flush(); return stream.ToArray();
}
