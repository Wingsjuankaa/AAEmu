using System.Buffers.Binary;
using System.Net;
using System.Net.Sockets;
using System.Security.Cryptography;
using System.Text.Json;
using System.Threading.Channels;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Relay.GoActors;

static partial class Probe
{
    static int checks;
    static readonly GoActorEndpoint Endpoint = new(129, 0); // Zero is a valid runtime instance.
    static void Check(bool condition, string why) { if (!condition) throw new Exception(why); checks++; }
    static async Task<T> Wait<T>(Task<T> task) => await task.WaitAsync(TimeSpan.FromSeconds(4));
    static async Task Fault(Task task)
    {
        if (await Task.WhenAny(task, Task.Delay(TimeSpan.FromSeconds(4))) != task) throw new Exception("orphaned waiter");
        try { await task; } catch { checks++; return; } throw new Exception("expected failure");
    }
    static void Throws(Action action) { try { action(); } catch (GoActorProtocolException) { checks++; return; } throw new Exception("expected protocol rejection"); }
    static GoActorStatContext Stats => GoActorStatContext.FromWorldGetters(100, 100);
    static GoWorldDirectLifeHandle Life(GoPrivateActorCompletion result) => GoWorldDirectLifeHandle.From(result.Live!.Value);
    static GoActorObservationValue Value(int hp = 100) => new(0, 1, hp <= 0 ? GoActorObservationFlags.Dead | GoActorObservationFlags.Visible : GoActorObservationFlags.Visible,
        hp, -7, 1.25f, new(1, -2, 3), new(0, -0f, .25f));
    static byte[] Player(uint id) => [(byte)id, (byte)(id >> 8), (byte)(id >> 16), 0x55]; // Controlled peer only, not a WZ7 decoder claim.
    static GoActorObservationAck Ack(GoActorObservation value, ReadOnlySpan<byte> body) => new(value.Epoch, value.Sequence, value.Endpoint,
        value.WorldStateRevision, value.PreviousStateRevision, value.Life, GoActorDigest.Hash(body), value.Value.RuntimeWorldId, value.Value.CoordinateFrame);
    sealed class Peer : IAsyncDisposable
    {
        readonly TcpClient client = new() { NoDelay = true };
        readonly CancellationTokenSource stop = new();
        readonly SemaphoreSlim writes = new(1, 1);
        readonly Channel<(GoActorObservation Value, byte[] Body)> observations = Channel.CreateBounded<(GoActorObservation, byte[])>(32);
        Task? loop;
        public volatile bool Hold;
        public int ObservationCommands, FactsCommands;
        public async Task Connect(int port, GoActorProfile profile = GoActorProfile.WorldStateV4)
        {
            await client.ConnectAsync(IPAddress.Loopback, port);
            var request = new GoActorHello(1, Endpoint, profile == GoActorProfile.WorldStateV4 ? GoActorObservationProtocolWire.Features : GoWorldThreatFactsProtocolWire.Features, 0);
            await Send(GoActorProtocolWire.HelloOpcode, profile == GoActorProfile.WorldStateV4 ? GoActorObservationProtocolWire.EncodeHello(request) : GoWorldThreatFactsProtocolWire.EncodeHello(request));
            var hello = await Read(); var value = profile == GoActorProfile.WorldStateV4 ? GoActorObservationProtocolWire.ReadHello(hello.Body) : GoWorldThreatFactsProtocolWire.ReadHello(hello.Body);
            Check(hello.Opcode == GoActorProtocolWire.HelloOpcode && value.Kind == 2 && value.Epoch != 0, "profile-specific actual TCP Hello"); loop = Run();
        }
        async Task<(ushort Opcode, byte[] Body)> Read()
        {
            var prefix = new byte[2]; await client.GetStream().ReadExactlyAsync(prefix, stop.Token); var length = BinaryPrimitives.ReadUInt16LittleEndian(prefix);
            if (length < 2) throw new IOException("peer prefix"); var bytes = new byte[length]; await client.GetStream().ReadExactlyAsync(bytes, stop.Token);
            return (BinaryPrimitives.ReadUInt16LittleEndian(bytes), bytes[2..]);
        }
        async Task Run()
        {
            try
            {
                while (!stop.IsCancellationRequested)
                {
                    var frame = await Read();
                    if (frame.Opcode == GoActorProtocolWire.ContextOpcode)
                    {
                        var c = GoActorProtocolWire.ReadContext(frame.Body);
                        await Send(GoActorProtocolWire.ReceiptOpcode, GoActorProtocolWire.EncodeReceipt(new(c.Operation, c.Epoch, c.Token, c.Revision, c.ObjId, c.ActorKind, GoActorReceiptStatus.Accepted, c.BodySha256)));
                    }
                    else if (frame.Opcode == GoActorObservationProtocolWire.ObservationOpcode)
                    {
                        ObservationCommands++; var value = GoActorObservationProtocolWire.DecodeObservation(frame.Body);
                        await observations.Writer.WriteAsync((value, frame.Body), stop.Token); if (!Hold) await SendAck(value, frame.Body);
                    }
                    else if (frame.Opcode == GoWorldThreatFactsProtocolWire.SnapshotOpcode)
                    {
                        FactsCommands++; var s = GoWorldThreatFactsProtocolWire.DecodeWorldThreatSnapshot(frame.Body);
                        await Send(GoWorldThreatFactsProtocolWire.AckOpcode, GoWorldThreatFactsProtocolWire.EncodeWorldThreatAck(new(s.Epoch, s.Sequence, s.Endpoint,
                            s.WorldRevision, s.PreviousRevision, GoActorDigest.Hash(frame.Body), s.Owner, (uint)s.Rows.Count, s.Flags)));
                    }
                }
            }
            catch (Exception e) when (e is IOException or SocketException or OperationCanceledException or ObjectDisposedException) { observations.Writer.TryComplete(); }
        }
        public async Task Send(ushort opcode, byte[] body)
        {
            var bytes = GoActorProtocolWire.Frame(opcode, body);
            await writes.WaitAsync(stop.Token);
            try { await client.GetStream().WriteAsync(bytes.AsMemory(0, 1), stop.Token); await client.GetStream().WriteAsync(bytes.AsMemory(1), stop.Token); }
            finally { writes.Release(); }
        }
        public Task SendAck(GoActorObservation value, byte[] body) => Send(GoActorObservationProtocolWire.AckOpcode, GoActorObservationProtocolWire.EncodeAck(Ack(value, body)));
        public Task<(GoActorObservation Value, byte[] Body)> Next() => observations.Reader.ReadAsync(stop.Token).AsTask().WaitAsync(TimeSpan.FromSeconds(4));
        public async ValueTask DisposeAsync() { stop.Cancel(); client.Dispose(); if (loop != null) await loop; stop.Dispose(); }
    }
    static async Task ControlledFailures()
    {
        // Every malformed ACK is tested against a fresh real Commons session.
        foreach (var scenario in new[] { "digest", "revision", "token", "sequence", "timeout", "retire", "queue" })
        {
            var d = new GoPrivateActorDirectory([Endpoint], 21000, GoActorProfile.WorldStateV4);
            using var n = new GoPrivateActorNetwork(IPAddress.Loopback, 38081, d,
                new() { ActorCapacity = 2, ReceiptTimeout = TimeSpan.FromMilliseconds(500), DeadlinePoll = TimeSpan.FromMilliseconds(10) }); n.Start();
            await using var peer = new Peer { Hold = true }; await peer.Connect(38081);
            var ticket = await Wait(d.WaitForAssignmentAsync(Endpoint));
            var life = Life(await Wait(d.BeginAsync(ticket, GoActorKind.Player, 1698, Player(1698), Stats)));
            var pending = d.ApplyActorObservationAsync(life, 3, Value()); var sent = await peer.Next();
            var tasks = new List<Task> { pending };
            if (scenario == "retire") tasks.Add(d.RetireAsync(life));
            else if (scenario == "queue")
            {
                for (ulong i = 4; i < 23; i++)
                {
                    try { tasks.Add(d.ApplyActorObservationAsync(life, i, Value())); }
                    catch (GoPrivateActorClosedException) { checks++; break; }
                }
            }
            else if (scenario != "timeout")
            {
                var ack = Ack(sent.Value, sent.Body);
                ack = scenario switch {
                    "digest" => ack with { ObservationSha256 = GoActorDigest.Hash([0x55]) },
                    "revision" => ack with { WorldStateRevision = 4 },
                    "token" => ack with { Life = ack.Life with { Token = ack.Life.Token + 1 } },
                    _ => ack with { Sequence = ack.Sequence + 1 }
                };
                await peer.Send(GoActorObservationProtocolWire.AckOpcode, GoActorObservationProtocolWire.EncodeAck(ack));
            }
            foreach (var task in tasks) await Fault(task);
            Check(!d.TryGetReady(Endpoint, out _) && n.Frontend.Summary.PendingOperations == 0 && !d.TryGetActorObservationSync(life, out _), "failure revokes assignment/no orphan/no stale metadata: " + scenario);
        }
        var old = new GoPrivateActorDirectory([Endpoint], 22000, GoActorProfile.WorldThreatFactsV3);
        using var legacy = new GoPrivateActorNetwork(IPAddress.Loopback, 38082, old); legacy.Start();
        await using var oldPeer = new Peer(); await oldPeer.Connect(38082, GoActorProfile.WorldThreatFactsV3);
        var oldTicket = await Wait(old.WaitForAssignmentAsync(Endpoint));
        var oldLife = Life(await Wait(old.BeginAsync(oldTicket, GoActorKind.Player, 1698, Player(1698), Stats)));
        Throws(() => old.ApplyActorObservationAsync(oldLife, 1, Value()));
        Check(old.TryGetReady(Endpoint, out _) && oldPeer.ObservationCommands == 0, "H3 never emits observation commands");
        var impossible = new GoActorObservation(22000, 1, Endpoint, 1, 0, new(oldLife.Token, oldLife.ObjId, oldLife.Kind, oldLife.SnapshotSha256), Value());
        var bytes = GoActorObservationProtocolWire.EncodeObservation(impossible);
        await oldPeer.SendAck(impossible, bytes); await Task.Delay(40);
        Check(!old.TryGetReady(Endpoint, out _), "H3 rejects observation ACK opcode rather than treating it as facts");
    }
    static void Vectors(string path)
    {
        var raw = File.ReadAllBytes(path); Check(Convert.ToHexString(SHA256.HashData(raw)).ToLowerInvariant() == "928aa04eadef6d9d4e35ec86228be0f22b984fed7092c9993535638429d7f52b", "independent Python vector pin");
        using var document = JsonDocument.Parse(raw);
        foreach (var c in document.RootElement.GetProperty("cases").EnumerateArray())
        {
            var body = Convert.FromHexString(c.GetProperty("observation_hex").GetString()!); var ack = Convert.FromHexString(c.GetProperty("ack_hex").GetString()!);
            var value = GoActorObservationProtocolWire.DecodeObservation(body); var decodedAck = GoActorObservationProtocolWire.DecodeAck(ack);
            Check(GoActorObservationProtocolWire.EncodeObservation(value).SequenceEqual(body), "Python observation roundtrip");
            Check(GoActorObservationProtocolWire.EncodeAck(decodedAck).SequenceEqual(ack) && decodedAck == Ack(value, body), "Python ACK all fields/SHA");
            Check(value.Value.Hp == c.GetProperty("hp").GetInt32() && value.Value.Mp == c.GetProperty("mp").GetInt32(), "raw signed HP/MP without x100");
            Check(value.Epoch == c.GetProperty("epoch").GetUInt64() && value.Sequence == c.GetProperty("sequence").GetUInt64() && value.Endpoint.ZoneId == c.GetProperty("zone_id").GetInt32() &&
                value.Endpoint.InstanceId == c.GetProperty("instance_id").GetUInt32() && value.WorldStateRevision == c.GetProperty("state_revision").GetUInt64() &&
                value.PreviousStateRevision == c.GetProperty("previous_revision").GetUInt64(), "Python scope and revision semantic offsets");
            var expectedLife = c.GetProperty("life");
            Check(value.Life.Token == expectedLife.GetProperty("token").GetUInt64() && value.Life.ObjId == expectedLife.GetProperty("obj_id").GetUInt32() &&
                (int)value.Life.Kind == expectedLife.GetProperty("kind").GetInt32() && value.Life.SnapshotSha256 == GoActorDigest.Read(Convert.FromHexString(expectedLife.GetProperty("snapshot_sha256").GetString()!)), "Python life semantic offsets");
            var positions = c.GetProperty("position_bits").EnumerateArray().Select(x => x.GetUInt32()).ToArray();
            var rotations = c.GetProperty("rotation_bits").EnumerateArray().Select(x => x.GetUInt32()).ToArray();
            var s = value.Value;
            Check(s.RuntimeWorldId == c.GetProperty("runtime_world_id").GetUInt32() && s.CoordinateFrame == c.GetProperty("coordinate_frame").GetUInt32() &&
                (uint)s.Flags == c.GetProperty("flags").GetUInt32() && BitConverter.SingleToUInt32Bits(s.Scale) == c.GetProperty("scale_bits").GetUInt32() &&
                new[] { s.WorldPosition.X, s.WorldPosition.Y, s.WorldPosition.Z }.Select(BitConverter.SingleToUInt32Bits).SequenceEqual(positions) &&
                new[] { s.WorldRotation.X, s.WorldRotation.Y, s.WorldRotation.Z }.Select(BitConverter.SingleToUInt32Bits).SequenceEqual(rotations), "Python state/XYZ/radians bits semantic offsets including signed zero");
            foreach (var n in new[] { 0, 7, 55, 103, 151, 153 })
            {
                var bad = new byte[n]; body.AsSpan(0, Math.Min(body.Length, n)).CopyTo(bad); Throws(() => GoActorObservationProtocolWire.DecodeObservation(bad));
            }
            foreach (var n in new[] { 0, 7, 55, 103, 143, 145 })
            {
                var bad = new byte[n]; ack.AsSpan(0, Math.Min(ack.Length, n)).CopyTo(bad); Throws(() => GoActorObservationProtocolWire.DecodeAck(bad));
            }
        }
        var l = new GoWorldThreatLife(1, 1698, GoActorKind.Player, default); var original = new GoActorObservation(1, 1, Endpoint, 1, 0, l, Value());
        var valid = GoActorObservationProtocolWire.EncodeObservation(original);
        foreach (var at in new[] { 0, 8, 10, 12, 69 }) { var bad = valid.ToArray(); bad[at] ^= 0x80; Throws(() => GoActorObservationProtocolWire.DecodeObservation(bad)); }
        foreach (var changed in new[] {
            original with { WorldStateRevision = 0 }, original with { PreviousStateRevision = 1 }, original with { Life = l with { Token = 0 } },
            original with { Value = Value() with { RuntimeWorldId = 1 } }, original with { Value = Value() with { CoordinateFrame = 0 } },
            original with { Value = Value() with { Flags = (GoActorObservationFlags)32 } }, original with { Value = Value() with { Hp = 0 } },
            original with { Value = Value() with { Scale = 0 } }, original with { Value = Value() with { Scale = -0f } },
            original with { Value = Value() with { Scale = float.NaN } }, original with { Value = Value() with { WorldPosition = new(float.PositiveInfinity, 0, 0) } },
            original with { Value = Value() with { WorldRotation = new(0, float.NaN, 0) } },
            original with { Endpoint = new(129, uint.MaxValue), Value = Value() with { RuntimeWorldId = uint.MaxValue } }
        }) Throws(() => GoActorObservationProtocolWire.EncodeObservation(changed));
        Throws(() => GoActorObservationProtocolWire.EncodeHello(new(1, Endpoint, GoWorldThreatFactsProtocolWire.Features, 0)));
        Throws(() => GoWorldThreatFactsProtocolWire.EncodeHello(new(1, Endpoint, GoActorObservationProtocolWire.Features, 0)));
        var h4 = GoActorObservationProtocolWire.EncodeHello(new(1, Endpoint, GoActorObservationProtocolWire.Features, 0));
        foreach (var hello in new[] { GoActorProtocolWire.EncodeHello(new(1, Endpoint, GoActorProtocolWire.RequiredFeatures, 0)),
            GoWorldDirectProtocolWire.EncodeHello(new(1, Endpoint, GoWorldDirectProtocolWire.Features, 0)),
            GoWorldThreatFactsProtocolWire.EncodeHello(new(1, Endpoint, GoWorldThreatFactsProtocolWire.Features, 0)) })
            Throws(() => GoActorObservationProtocolWire.ReadHello(hello));
        Throws(() => GoActorProtocolWire.ReadHello(h4)); Throws(() => GoWorldDirectProtocolWire.ReadHello(h4)); Throws(() => GoWorldThreatFactsProtocolWire.ReadHello(h4));
        var json = JsonSerializer.Serialize(Value()); Check(json.Contains("\"X\":1") && json.Contains("\"Y\":-2") && json.Contains("\"Z\":3"), "record-vector properties survive default JSON");
    }
    static async Task Controlled()
    {
        var d = new GoPrivateActorDirectory([Endpoint], 20000, GoActorProfile.WorldStateV4);
        using var n = new GoPrivateActorNetwork(IPAddress.Loopback, 38080, d, new() { ActorCapacity = 4, ReceiptTimeout = TimeSpan.FromSeconds(2) }); n.Start();
        await using var peer = new Peer { Hold = true }; await peer.Connect(38080); var ticket = await Wait(d.WaitForAssignmentAsync(Endpoint));
        var npc = Life(await Wait(d.BeginAsync(ticket, GoActorKind.Npc, 0x112233, [1, 2, 3], Stats)));
        var player = Life(await Wait(d.BeginAsync(ticket, GoActorKind.Player, 1698, Player(1698), Stats)));
        var numericCaptures = 0;
        Throws(() => d.ApplyDirectAsync(npc, player, 1, () => { numericCaptures++; throw new Exception("H4 must not capture numeric stats"); }));
        Check(numericCaptures == 0, "H4 excludes Direct V2 before any stats provider");
        Check(!d.TryGetActorObservationSync(npc, out _), "absent sample has no BEGIN fallback");
        var sample = Value(); var pending = d.ApplyActorObservationAsync(npc, 5, sample); sample = Value(9) with { WorldPosition = new(999, 999, 999) };
        var sent = await peer.Next(); Check(!pending.IsCompleted && sent.Value.Value.Hp == 100 && sent.Value.Value.WorldPosition.X == 1, "value detached on enqueue; pending is not confirmation");
        await peer.SendAck(sent.Value, sent.Body); await Wait(pending); await peer.SendAck(sent.Value, sent.Body);
        var facts = await Wait(d.ApplyWorldThreatSnapshotAsync(npc, 7, GoWorldThreatFactsFlags.Baseline, [new(player, 3, -2, 7)]));
        Check(facts.Sequence == 1 && sent.Value.Sequence == 1 && n.Frontend.Summary.FrameBufferBytes == 148, "H3 facts and observations independent sequences/shared H4 framer");
        await Wait(d.UpdateAsync(npc, () => Task.FromResult(Stats)));
        Check(d.TryGetActorObservationSync(npc, out var sync) && sync.WorldStateRevision == 5 && sync.State == GoWorldThreatSyncState.Confirmed && d.TryGetWorldThreatSync(npc, out var fs) && fs.State == GoWorldThreatSyncState.Confirmed, "stats UPDATE preserves observations/facts");
        peer.Hold = false; await Wait(d.ApplyActorObservationAsync(npc, 8, Value(0))); await peer.Next();
        await Wait(d.ApplyWorldThreatSnapshotAsync(npc, 9, GoWorldThreatFactsFlags.OwnerDead, Array.Empty<GoWorldThreatFactsRow>()));
        await Wait(d.ApplyActorObservationAsync(npc, 10, Value(33))); await peer.Next();
        Check(d.TryGetWorldThreatSync(npc, out fs) && fs.OwnerDead && d.TryGetActorObservationSync(npc, out sync) && sync.WorldStateRevision == 10, "sample dead/alive does not revive H3 terminal facts");
        await Wait(d.RetireAsync(npc)); Check(!d.TryGetActorObservationSync(npc, out _), "retire removes observation confirmation");
        var replacement = Life(await Wait(d.BeginAsync(ticket, GoActorKind.Npc, 0x112233, [1, 2, 4], Stats)));
        Check(replacement.Token != npc.Token && !d.TryGetActorObservationSync(replacement, out _), "same ID new life starts absent");
        await peer.SendAck(sent.Value, sent.Body); await Task.Delay(30);
        Check(!d.TryGetReady(Endpoint, out _) && n.Frontend.Summary.PendingOperations == 0, "old observation ACK cannot publish a replacement life");
    }
    public static async Task Main(string[] args)
    {
        Vectors(args[0]); await Controlled(); await ControlledFailures();
        var result = new { passed = true, checks, scope = "H4 wire Python vectors and actual Commons TCP controlled CSharp peer only; original Game/Go is a separate result" };
        Console.WriteLine(JsonSerializer.Serialize(result)); if (args.Length > 1) File.WriteAllText(Path.Combine(args[1], "controlled.json"), JsonSerializer.Serialize(result));
        if (args.Length > 2) await Original(args[2], args[1]);
    }
}
