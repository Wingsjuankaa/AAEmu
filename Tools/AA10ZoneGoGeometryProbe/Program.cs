using System.Numerics;
using System.Security.Cryptography;
using System.Text.Json;
using System.Text;
using AAEmu.Game.Models.CryEngine.Readers;

if (args.Length is not (2 or 3 or 5))
    throw new ArgumentException("Pass input NetMission, output JSON, optional zone ID (default 406), and optional vertices input/output pair");
using var input = File.OpenRead(args[0]);
var zoneId = args.Length >= 3 ? uint.Parse(args[2]) : 406u;
var reader = new NetMissionReader(input, zoneId);
reader.ReadFile();
var nodes = reader.NodeDescriptorList.Values.OrderBy(n => n.Id).ToArray();
var edges = reader.LinkDescriptorList;
var selectedNodes = new[] { 0, nodes.Length / 2, nodes.Length - 1 }.Distinct().Where(i => i >= 0 && i < nodes.Length);
var selectedLinks = new[] { 0, edges.Count / 2, edges.Count - 1 }.Distinct().Where(i => i >= 0 && i < edges.Count);
using var hash = SHA256.Create();
using var hashing = new CryptoStream(Stream.Null, hash, CryptoStreamMode.Write);
using var writer = new BinaryWriter(hashing, Encoding.UTF8, leaveOpen: true);
writer.Write(55);
WriteVector(writer, reader.BBox.Min);
WriteVector(writer, reader.BBox.Max);
writer.Write(nodes.Length);
foreach (var node in nodes)
{
    writer.Write(node.Id);
    WriteVector(writer, node.Dir); WriteVector(writer, node.Up); WriteVector(writer, node.Pos);
    writer.Write(node.Index);
    foreach (var obstacle in node.Obstacle) writer.Write(obstacle);
    writer.Write(node.Type); writer.Write(node.Unk1); writer.Write(node.BitField0); writer.Write(node.Bitfield1);
}
writer.Write(edges.Count);
foreach (var edge in edges)
{
    writer.Write((uint)edge.SourceNode); writer.Write((uint)edge.TargetNode);
    WriteVector(writer, edge.EdgeCenter);
    writer.Write((float)edge.MaxPassRadius); writer.Write((float)edge.Exposure);
    writer.Write((float)edge.Length); writer.Write((float)edge.MaxWaterDepth); writer.Write((float)edge.MinWaterDepth);
    writer.Write(edge.StartIndex); writer.Write(edge.EndIndex);
    writer.Write(edge.IsPureTriangularLink); writer.Write(edge.SimplePassabilityCheck);
}
writer.Flush();
hashing.FlushFinalBlock();
var output = new
{
    profile = "geometry-format-spike-csharp-reference",
    zone_id = zoneId,
    canonical_sha256 = Convert.ToHexString(hash.Hash!).ToLowerInvariant(),
    input_sha256 = Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(args[0]))).ToLowerInvariant(),
    reader_assembly_sha256 = Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(typeof(NetMissionReader).Assembly.Location))).ToLowerInvariant(),
    node_count = nodes.Length,
    link_count = edges.Count,
    bounds_min = Bits(reader.BBox.Min),
    bounds_max = Bits(reader.BBox.Max),
    node_samples = selectedNodes.Select(i => nodes[i]).Select(n => new
    {
        id = n.Id, dir = Bits(n.Dir), up = Bits(n.Up), pos = Bits(n.Pos), index = n.Index,
        obstacles = n.Obstacle, flags = new int[] { n.Type, n.Unk1, n.BitField0, n.Bitfield1 }
    }),
    link_samples = selectedLinks.Select(i => new
    {
        row = i, source = edges[i].SourceNode, target = edges[i].TargetNode,
        center = Bits(edges[i].EdgeCenter),
        metric_bits = new[] { edges[i].MaxPassRadius, edges[i].Exposure, edges[i].Length, edges[i].MaxWaterDepth, edges[i].MinWaterDepth }
            .Select(v => BitConverter.SingleToUInt32Bits((float)v)),
        start = edges[i].StartIndex, end = edges[i].EndIndex,
        pure_triangular = edges[i].IsPureTriangularLink,
        simple_passability = edges[i].SimplePassabilityCheck
    }),
    gameplay_ready = false
};
File.WriteAllText(args[1], JsonSerializer.Serialize(output, new JsonSerializerOptions { WriteIndented = true }) + "\n");
Console.WriteLine($"Read-only C# geometry reference: {nodes.Length} nodes, {edges.Count} links; no World started");
if (args.Length == 5)
{
    using var verticesInput = File.OpenRead(args[3]);
    var vertices = new VertexMissionReader(verticesInput, zoneId);
    vertices.ReadFile();
    using var canonical = new MemoryStream();
    using var vertexWriter = new BinaryWriter(canonical, Encoding.UTF8, leaveOpen: true);
    vertexWriter.Write(2);
    vertexWriter.Write(vertices.ObstacleDataDescriptorList.Count);
    foreach (var vertex in vertices.ObstacleDataDescriptorList)
    {
        WriteVector(vertexWriter, vertex.Pos); WriteVector(vertexWriter, vertex.Dir);
        vertexWriter.Write((float)vertex.ApproxRadius);
        vertexWriter.Write(vertex.Flags); vertexWriter.Write(vertex.ApproxHeight);
        vertexWriter.Write(vertex.Unk1); vertexWriter.Write(vertex.Unk2);
    }
    vertexWriter.Flush();
    File.WriteAllText(args[4], JsonSerializer.Serialize(new {
        profile = "vertices-format-csharp-reference", zone_id = zoneId,
        vertex_count = vertices.ObstacleDataDescriptorList.Count,
        input_sha256 = Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(args[3]))).ToLowerInvariant(),
        canonical_sha256 = Convert.ToHexString(SHA256.HashData(canonical.ToArray())).ToLowerInvariant(),
        reader_assembly_sha256 = Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(typeof(VertexMissionReader).Assembly.Location))).ToLowerInvariant(),
        gameplay_ready = false
    }, new JsonSerializerOptions {WriteIndented=true}) + "\n");
}

static uint[] Bits(Vector3 v) => [BitConverter.SingleToUInt32Bits(v.X), BitConverter.SingleToUInt32Bits(v.Y), BitConverter.SingleToUInt32Bits(v.Z)];
static void WriteVector(BinaryWriter writer, Vector3 v) { writer.Write(v.X); writer.Write(v.Y); writer.Write(v.Z); }
