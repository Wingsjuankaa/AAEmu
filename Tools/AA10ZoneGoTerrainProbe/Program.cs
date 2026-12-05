using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Game.Models.ClientData;

if (args.Length != 2) throw new ArgumentException("Pass input heightmap and output JSON paths");
using var stream = File.OpenRead(args[0]);
using var reader = new RecordingReader(stream);
var hmap = new Hmap();
if (hmap.Read(reader, false) < 0 || stream.Position != stream.Length)
    throw new InvalidDataException("Production terrain reader failed");
using var hash = IncrementalHash.CreateHash(HashAlgorithmName.SHA256);
using var buffer = new MemoryStream();
using var writer = new BinaryWriter(buffer);
writer.Write(hmap.Version); writer.Write(hmap.Dummy); writer.Write(hmap.Flags); writer.Write(hmap.Flags2);
writer.Write(hmap.ChunkSize); writer.Write(hmap.HeightMapSizeInUnits); writer.Write(hmap.UnitSizeInMeters);
writer.Write(hmap.SectorSizeInMeters); writer.Write(hmap.SectorsTableSizeInSectors);
writer.Write(hmap.HeightmapZRatio); writer.Write(hmap.OceanWaterLevel);
var at = 0;
foreach (var node in hmap.Nodes)
{
    writer.Write(node.Version); writer.Write(node.Dummy); writer.Write(node.Flags); writer.Write(node.Flags2);
    writer.Write(node.BoxHeightmap.Min.X); writer.Write(node.BoxHeightmap.Min.Y); writer.Write(node.BoxHeightmap.Min.Z);
    writer.Write(node.BoxHeightmap.Max.X); writer.Write(node.BoxHeightmap.Max.Y); writer.Write(node.BoxHeightmap.Max.Z);
    writer.Write(node.bHasHoles); writer.Write(node.fOffset); writer.Write(node.fRange); writer.Write(node.nSize);
    for (var i = 0; i < node.nSize * node.nSize; i++) writer.Write(reader.OriginalSamples[at++]);
}
if (at != reader.OriginalSamples.Count) throw new InvalidDataException("Unmatched original sample reads");
writer.Flush();
hash.AppendData(buffer.GetBuffer(), 0, checked((int)buffer.Length));
var result = new
{
    profile = "heightmap-v24-node5-production-reader-raw-samples",
    input_sha256 = Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(args[0]))).ToLowerInvariant(),
    reader_assembly_sha256 = Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(typeof(Hmap).Assembly.Location))).ToLowerInvariant(),
    canonical_sha256 = Convert.ToHexString(hash.GetHashAndReset()).ToLowerInvariant(),
    node_count = hmap.Nodes.Count,
    sample_count = at,
    node_sizes = hmap.Nodes.GroupBy(n => n.nSize).ToDictionary(g => g.Key.ToString(), g => g.Count()),
    capture = "BinaryReader.ReadUInt16 override captures source samples before production rescale/upscale",
    gameplay_ready = false
};
File.WriteAllText(args[1], JsonSerializer.Serialize(result, new JsonSerializerOptions { WriteIndented = true }) + "\n");
Console.WriteLine($"Production terrain reference: {hmap.Nodes.Count} nodes, {at} original samples; no services started");

sealed class RecordingReader(Stream input) : BinaryReader(input)
{
    public List<ushort> OriginalSamples { get; } = [];
    public override ushort ReadUInt16()
    {
        var value = base.ReadUInt16();
        OriginalSamples.Add(value);
        return value;
    }
}
