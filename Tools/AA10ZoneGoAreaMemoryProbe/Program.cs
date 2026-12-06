using System.Collections.Concurrent;
using System.Runtime.CompilerServices;
using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Game.Models.CryEngine.Readers;

if (!OperatingSystem.IsLinux() || args.Length != 4) throw new ArgumentException("Linux: path0 SHA0 path1 SHA1");
var paths = new[] { args[0], args[2] };
var hashes = new[] { args[1], args[3] };
Warmup(paths, hashes);
AreasMissionReader.UsedAreaNames = new ConcurrentBag<string>();
Collect();
var result = Measure(paths, hashes);
Console.WriteLine(JsonSerializer.Serialize(result));

static void Collect()
{
    GC.Collect(GC.MaxGeneration, GCCollectionMode.Forced, blocking: true, compacting: true);
    GC.WaitForPendingFinalizers();
    GC.Collect(GC.MaxGeneration, GCCollectionMode.Forced, blocking: true, compacting: true);
}

[MethodImpl(MethodImplOptions.NoInlining)]
static void Warmup(string[] paths, string[] hashes)
{
    var held = Load(paths, hashes);
    Counts(held);
    GC.KeepAlive(held);
}

[MethodImpl(MethodImplOptions.NoInlining)]
static Held[] Load(string[] paths, string[] hashes)
{
    var held = new Held[2];
    for (var i = 0; i < 2; i++)
    {
        var raw = File.ReadAllBytes(paths[i]);
        if (Convert.ToHexString(SHA256.HashData(raw)).ToLowerInvariant() != hashes[i]) throw new InvalidDataException("input SHA");
        AreasMissionReader.IgnoreDuplicateAreaNames = false;
        AreasMissionReader.UsedAreaNames = new ConcurrentBag<string>();
        using var stream = new MemoryStream(raw, writable: false);
        var reader = new AreasMissionReader(stream, 0);
        reader.ReadFile();
        if (stream.Position != raw.Length) throw new InvalidDataException("paths EOF");
        held[i] = new Held(raw, reader);
    }
    // Exclude the process-wide duplicate-name bookkeeping from both baselines.
    // Lists still retain every record because filtering was explicitly disabled.
    AreasMissionReader.UsedAreaNames = new ConcurrentBag<string>();
    Counts(held);
    return held;
}

static (int Records, int Points, int Modifiers) Counts(Held[] held)
{
    var records = 0; var points = 0; var modifiers = 0;
    foreach (var h in held)
    {
        var r = h.Reader;
        records += r.ForbiddenAreasList.Count + r.NavigationModifiers.Count + r.DesignerForbiddenAreasList.Count + r.ForbiddenBoundariesList.Count;
        modifiers += r.NavigationModifiers.Count;
        foreach (var x in r.ForbiddenAreasList) points += x.Points.Count;
        foreach (var x in r.NavigationModifiers) points += x.Points.Count;
        foreach (var x in r.DesignerForbiddenAreasList) points += x.Points.Count;
        foreach (var x in r.ForbiddenBoundariesList) points += x.Points.Count;
    }
    if (records != 349 || points != 9404 || modifiers != 13) throw new InvalidDataException("record/point/modifier counts");
    return (records, points, modifiers);
}

[MethodImpl(MethodImplOptions.NoInlining)]
static object Measure(string[] paths, string[] hashes)
{
    Collect();
    var baseline = GC.GetTotalMemory(false);
    var allocated = GC.GetTotalAllocatedBytes(precise: true);
    var held = Load(paths, hashes);
    var allocatedBytes = GC.GetTotalAllocatedBytes(precise: true) - allocated;
    Collect();
    var retained = GC.GetTotalMemory(false);
    var counts = Counts(held);
    var result = new
    {
        language = "CSharp", runtime = System.Runtime.InteropServices.RuntimeInformation.FrameworkDescription,
        baseline_heap_bytes = baseline, retained_heap_bytes = retained, retained_delta_bytes = retained - baseline,
        allocated_bytes = allocatedBytes, input_bytes = held.Sum(h => h.Raw.Length), held_readers = held.Length,
        records = counts.Records, points = counts.Points, modifiers = counts.Modifiers,
        input_sha256 = hashes, includes_input_arrays = true, duplicate_name_filter_disabled = true,
        duplicate_name_static_bag_cleared = true, assembly_sha256 = Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(typeof(AreasMissionReader).Assembly.Location))).ToLowerInvariant(),
        dependency_stubs = new[] { "NLog logging only", "GameException message wrapper" },
        rss_or_zone_memory = false
    };
    GC.KeepAlive(held);
    return result;
}

sealed record Held(byte[] Raw, AreasMissionReader Reader);
