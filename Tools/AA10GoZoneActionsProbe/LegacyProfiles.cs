using System.Buffers.Binary;
using System.Net;
using System.Net.Sockets;
using System.Text.Json;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Relay.GoActors;

static partial class Probe
{
    static async Task LegacyProfiles(string output, string corpus)
    {
        Directory.CreateDirectory(output);
        using var document = JsonDocument.Parse(File.ReadAllBytes(corpus));
        var action = Convert.FromHexString(document.RootElement.GetProperty("cases")[0].GetProperty("request_hex").GetString()!);
        var rows = new List<object>();
        foreach (var profile in new[] { GoActorProfile.ActorV1, GoActorProfile.WorldDirectV2,
            GoActorProfile.WorldThreatFactsV3, GoActorProfile.WorldStateV4 })
        {
            var version = (int)profile + 1; var endpoint = new GoActorEndpoint(129, 7);
            var features = profile switch { GoActorProfile.ActorV1 => 0xfu, GoActorProfile.WorldDirectV2 => 0x1fu,
                GoActorProfile.WorldThreatFactsV3 => 0x2fu, _ => 0x6fu };
            var request = new GoActorHello(1, endpoint, features, 0);
            var hello = profile switch { GoActorProfile.ActorV1 => GoActorProtocolWire.EncodeHello(request),
                GoActorProfile.WorldDirectV2 => GoWorldDirectProtocolWire.EncodeHello(request),
                GoActorProfile.WorldThreatFactsV3 => GoWorldThreatFactsProtocolWire.EncodeHello(request),
                _ => GoActorObservationProtocolWire.EncodeHello(request) };
            var expected = new byte[32]; System.Text.Encoding.ASCII.GetBytes("AA10GOH" + version).CopyTo(expected, 0);
            BinaryPrimitives.WriteUInt16LittleEndian(expected.AsSpan(8), (ushort)version);
            BinaryPrimitives.WriteUInt16LittleEndian(expected.AsSpan(10), 1);
            BinaryPrimitives.WriteInt32LittleEndian(expected.AsSpan(12), 129);
            BinaryPrimitives.WriteUInt32LittleEndian(expected.AsSpan(16), 7);
            BinaryPrimitives.WriteUInt32LittleEndian(expected.AsSpan(20), features);
            Check(hello.SequenceEqual(expected), "H1-H4 original tuple remains byte exact: " + profile);
            var directory = new GoPrivateActorDirectory([endpoint], (ulong)(62000 + version), profile);
            using var network = new GoPrivateActorNetwork(IPAddress.Loopback, 38300 + version, directory);
            network.Start();
            using var peer = new TcpClient { NoDelay = true };
            await peer.ConnectAsync(IPAddress.Loopback, 38300 + version);
            await peer.GetStream().WriteAsync(GoActorProtocolWire.Frame(GoActorProtocolWire.HelloOpcode, hello));
            var prefix = new byte[2]; await peer.GetStream().ReadExactlyAsync(prefix).AsTask().WaitAsync(TimeSpan.FromSeconds(4));
            var length = BinaryPrimitives.ReadUInt16LittleEndian(prefix); Check(length == 34, "legacy Hello ACK exact32 body");
            var ack = new byte[length]; await peer.GetStream().ReadExactlyAsync(ack).AsTask().WaitAsync(TimeSpan.FromSeconds(4));
            Check(BinaryPrimitives.ReadUInt16LittleEndian(ack) == GoActorProtocolWire.HelloOpcode && ack.AsSpan(2, 8).SequenceEqual(expected.AsSpan(0, 8)), "actual Commons preserves selected legacy Hello");
            await directory.WaitForAssignmentAsync(endpoint).WaitAsync(TimeSpan.FromSeconds(4));
            await peer.GetStream().WriteAsync(GoActorProtocolWire.Frame(GoZoneActionProtocolWire.RequestOpcode, action));
            var eof = false;
            try { eof = await peer.GetStream().ReadAsync(new byte[1]).AsTask().WaitAsync(TimeSpan.FromSeconds(4)) == 0; }
            catch (IOException) { eof = true; }
            Check(eof, "legacy profile cannot silently gain H5 actions: " + profile);
            await Until(() => !directory.TryGetReady(endpoint, out _), "legacy forbidden opcode revokes assignment");
            rows.Add(new { profile, hello_request_hex = Convert.ToHexString(hello), hello_ack_frame_payload_hex = Convert.ToHexString(ack), eof,
                scope = "controlled peer to real Commons frontend, no World Unit or Go CLI admission" });
            network.Stop();
        }
        Save(Path.Combine(output, "legacy-profiles.json"), rows);
    }
}
