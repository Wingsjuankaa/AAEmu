using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Commons.Network;
using AAEmu.Game.Models.Game.Units.Movements;
using AAEmu.World.Core.Relay.GoActors;

static class WireVectors
{
    internal const string CorpusSha = "381f86c29874b67ef11106a3fbb0e531535ab2b69b3089a06764476559681ee7";
    static float Float(JsonElement value) => BitConverter.UInt32BitsToSingle(value.GetUInt32());
    static GoActorObservationVector Vector(JsonElement array) => new(Float(array[0]), Float(array[1]), Float(array[2]));
    internal static int Verify(string path, string reportPath)
    {
        var checks = 0;
        var originalWriterReports = new List<object>();
        void Check(bool condition, string why) { if (!condition) throw new Exception(why); checks++; }
        var raw = File.ReadAllBytes(path);
        Check(Convert.ToHexString(SHA256.HashData(raw)).ToLowerInvariant() == CorpusSha, "independent Python corpus SHA");
        using var document = JsonDocument.Parse(raw);
        foreach (var c in document.RootElement.GetProperty("cases").EnumerateArray())
        {
            var name = c.GetProperty("name").GetString();
            var requestBytes = Convert.FromHexString(c.GetProperty("request_hex").GetString()!);
            var ackBytes = Convert.FromHexString(c.GetProperty("ack_hex").GetString()!);
            var request = GoZoneActionProtocolWire.DecodeRequest(requestBytes);
            var ack = GoZoneActionProtocolWire.DecodeAck(ackBytes);
            Check(GoZoneActionProtocolWire.EncodeRequest(request).SequenceEqual(requestBytes), "request exact Python bytes: " + name);
            Check(GoZoneActionProtocolWire.EncodeAck(ack).SequenceEqual(ackBytes), "ACK exact Python bytes: " + name);
            Check(ack.RequestSha256 == GoActorDigest.Hash(requestBytes) && ack.Life == request.Life &&
                ack.Ticket == request.Ticket && ack.Sequence == request.Sequence, "ACK identity/SHA echoes: " + name);
            Check(ack.BaselineRevision == request.BaselineRevision && ack.BaselineDigest == request.BaselineDigest,
                "ACK baseline exact echo in every status: " + name);
            Check((int)ack.Status == c.GetProperty("ack_status").GetInt32() && (int)ack.Effects == c.GetProperty("ack_effects").GetInt32(),
                "status/effects from independent fixture: " + name);
            var pose = c.GetProperty("ack_world_position_bits"); var rotation = c.GetProperty("ack_rotation");
            Check(BitConverter.SingleToUInt32Bits(ack.WorldPosition.X) == pose[0].GetUInt32() &&
                BitConverter.SingleToUInt32Bits(ack.WorldPosition.Y) == pose[1].GetUInt32() &&
                BitConverter.SingleToUInt32Bits(ack.WorldPosition.Z) == pose[2].GetUInt32() &&
                ack.RotationX == rotation[0].GetInt32() && ack.RotationY == rotation[1].GetInt32() && ack.RotationZ == rotation[2].GetInt32(),
                "current pose and signed rotation bit exact: " + name);
            if (request.Kind == GoZoneActionKind.Move)
            {
                var body = Convert.FromHexString(c.GetProperty("move_body_hex").GetString()!);
                Check(GoZoneActionProtocolWire.EncodeMoveBody(request.Move, request.Life.ObjId).SequenceEqual(body),
                    "new codec preserves captured raw40 without re-rounding: " + name);
                var reader = new PacketStream { StrictReads = true }; reader.Replace(body);
                Check(reader.ReadUInt32() == 1 && reader.ReadBc() == request.Life.ObjId && reader.ReadByte() == 1,
                    "original movement prefix matches independent fixture: " + name);
                var originalMove = new UnitMoveType { Type = MoveTypeEnum.Unit }; originalMove.Read(reader);
                Check(!reader.Overran && reader.LeftBytes == 0, "original UnitMoveType.Read consumes complete independent body: " + name);
                var writer = new PacketStream(); writer.Write(1); writer.WriteBc(request.Life.ObjId); writer.Write((byte)1); originalMove.Write(writer);
                Check(writer.Count == 40, "original UnitMoveType.Write simple size: " + name);
                originalWriterReports.Add(new { name, independent_body_hex = Convert.ToHexString(body),
                    original_rewritten_body_hex = Convert.ToHexString(writer.GetBytes()), byte_equal = writer.GetBytes().SequenceEqual(body),
                    original_decoded_position_bits = new[] { BitConverter.SingleToUInt32Bits(originalMove.X),
                        BitConverter.SingleToUInt32Bits(originalMove.Y), BitConverter.SingleToUInt32Bits(originalMove.Z) },
                    input_position_bits = c.GetProperty("move").GetProperty("position_bits").Clone(),
                    scope = "original reader/writer crosscheck, quantization differences retained rather than assumed away" });
                if (request.BaselineRevision > 0)
                {
                    var s = c.GetProperty("baseline_state");
                    var state = new GoActorObservationValue(s.GetProperty("runtime_world_id").GetUInt32(),
                        s.GetProperty("coordinate_frame").GetUInt32(), (GoActorObservationFlags)s.GetProperty("flags").GetUInt32(),
                        s.GetProperty("hp").GetInt32(), s.GetProperty("mp").GetInt32(), Float(s.GetProperty("scale_bits")),
                        Vector(s.GetProperty("position_bits")), Vector(s.GetProperty("rotation_bits")));
                    var canonical = Convert.FromHexString(c.GetProperty("baseline_hex").GetString()!);
                    Check(canonical.Length == 128 && GoActorDigest.Hash(canonical) == request.BaselineDigest &&
                        GoZoneActionProtocolWire.BaselineDigest(request.Ticket.ActorEpoch,
                            new(checked((int)request.Ticket.OwnerZoneId), request.Ticket.ActorInstanceId), request.Life,
                            request.BaselineRevision, state) == request.BaselineDigest,
                        "canonical baseline128 from original i32 HP/MP and float bits: " + name);
                }
                else Check(ack.Status == GoZoneActionStatus.RejectedBeforeCommit, "absent baseline is wire-valid and World rejection fixture");
            }
            else Check(request.BaselineRevision == 0 && request.BaselineDigest == default && ack.WorldPosition == default,
                "remove zero baseline and current-pose union: " + name);
        }
        foreach (var c in document.RootElement.GetProperty("malformed").EnumerateArray())
        {
            var body = Convert.FromHexString(c.GetProperty("hex").GetString()!);
            try
            {
                if (c.GetProperty("target").GetString() == "request") GoZoneActionProtocolWire.DecodeRequest(body);
                else GoZoneActionProtocolWire.DecodeAck(body);
            }
            catch (GoActorProtocolException) { checks++; continue; }
            throw new Exception("malformed independent fixture accepted: " + c.GetProperty("name").GetString());
        }
        var removeExample = document.RootElement.GetProperty("cases").EnumerateArray().First(c => c.GetProperty("kind").GetInt32() == 2);
        var removeAck = GoZoneActionProtocolWire.DecodeAck(Convert.FromHexString(removeExample.GetProperty("ack_hex").GetString()!));
        var noChange = removeAck with { Status = GoZoneActionStatus.NoChange, Effects = GoZoneActionEffects.None };
        Check(GoZoneActionProtocolWire.DecodeAck(GoZoneActionProtocolWire.EncodeAck(noChange)) == noChange,
            "general ACK codec admits structurally valid Remove NoChange; actual producer semantics are separate");
        var upperZ = new GoZoneWorldMove(100, 2, 1, 1, BitConverter.UInt32BitsToSingle(0x457fffff),
            0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0);
        try { GoZoneActionProtocolWire.EncodeMoveBody(upperZ, 1); }
        catch (GoActorProtocolException)
        {
            checks++;
            Directory.CreateDirectory(Path.GetDirectoryName(reportPath)!);
            File.WriteAllText(reportPath, JsonSerializer.Serialize(new { passed = true, checks, original_writer_crosschecks = originalWriterReports },
                new JsonSerializerOptions { WriteIndented = true }));
            return checks;
        }
        throw new Exception("f32 upperZ that rounds qZ to2^22 must reject before original writer wrap");
    }
}
