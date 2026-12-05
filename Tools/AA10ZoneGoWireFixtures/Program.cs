using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Commons.Network;
using AAEmu.World.Core.Packets;
using AAEmu.World.Core.Packets.Wz;
using AAEmu.World.Core.Packets.Zw;

// Sentinel values are synthetic, not account credentials or a native capture.
var join = new RawPacket(0, s =>
{
    s.Write(0x11223344u);
    s.Write(0x55667788u);
    s.Write(-17);
    s.Write(0x01020304u);
    s.Write((ushort)0x1234);
    s.Write(0xFEDCBA9876543210ul);
    s.Write(0x89ABCDEFu);
    s.Write((byte)1);
}).Encode();
var decoded = ZWJoinPacket.Read(new PacketStream(join[4..]));
if (decoded.PFrom != 0x11223344u || decoded.PTo != 0x55667788u || decoded.Id != -17 ||
    decoded.Ip != 0x01020304u || decoded.Port != 0x1234 ||
    decoded.AccountId != 0xFEDCBA9876543210ul || decoded.InstanceId != 0x89ABCDEFu || !decoded.Dev)
    throw new InvalidOperationException("Production C# Join reader differs from sentinel fixture");

var features = new byte[31];
features[0] = 0x31;
features[60 / 8] |= 1 << (60 % 8);
features[177 / 8] |= 1 << (177 % 8);
var response = new WZJoinResponsePacket(features).Encode();
var fixtures = new[]
{
    new { name = "join-signed-and-wide", direction = "ZW", frame_hex = Convert.ToHexString(join).ToLowerInvariant() },
    new { name = "join-response-production", direction = "WZ", frame_hex = Convert.ToHexString(response).ToLowerInvariant() },
    new { name = "heartbeat-empty-csharp-envelope", direction = "ZW", frame_hex = Convert.ToHexString(new RawPacket(0x003c, _ => { }).Encode()).ToLowerInvariant() }
};
var assembly = typeof(PacketStream).Assembly.Location;
var output = new
{
    schema_version = 1,
    evidence = "Synthetic sentinels encoded by production C# ZonePacket/JoinResponse and decoded by ZWJoinPacket; not native traffic",
    commons_assembly_sha256 = Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(assembly))).ToLowerInvariant(),
    fixtures
};
var json = JsonSerializer.Serialize(output, new JsonSerializerOptions { WriteIndented = true }) + "\n";
if (args.Length != 1)
    throw new ArgumentException("Pass one output JSON path");
File.WriteAllText(args[0], json);
Console.WriteLine($"Emitted {fixtures.Length} C# fixtures ({json.Length} chars); no services contacted");

sealed class RawPacket(ushort opcode, Action<PacketStream> body) : ZonePacket(opcode)
{
    protected override void WriteBody(PacketStream stream) => body(stream);
}
