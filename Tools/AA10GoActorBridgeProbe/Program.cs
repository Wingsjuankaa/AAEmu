using System.Buffers.Binary;
using System.Net;
using System.Net.Sockets;
using System.Reflection;
using System.Runtime.Loader;
using System.Text.Json;
using AAEmu.Commons.Network.Core;
using AAEmu.World.Core.Relay.GoActors;

internal static class Program
{
    private static async Task<int> Main(string[] args)
    {
        try
        {
            const string directory = "/repo/AAEmu.Commons/bin/Release/net10.0";
            AssemblyLoadContext.Default.Resolving += (_, name) => File.Exists(directory + "/" + name.Name + ".dll")
                ? AssemblyLoadContext.Default.LoadFromAssemblyPath(directory + "/" + name.Name + ".dll") : null;
            AssemblyLoadContext.Default.LoadFromAssemblyPath(directory + "/AAEmu.Commons.dll");
            await Probe.Run(args); return 0;
        }
        catch (Exception e) { Console.Error.WriteLine(e); return 1; }
    }
}

internal sealed record BodyFixture(string Name, GoActorKind Kind, uint Id, byte[] Body);
internal sealed class SessionTransport(ISession session) : IGoActorBatchTransport
{
    public void SendBatch(byte[] encodedBatch) => session.SendPacket(encodedBatch);
    public void Close() => session.Close();
}
internal sealed class FakeSession : ISession
{
    private int _inside;
    public readonly List<byte[]> Batches = [];
    public bool Closed, ThrowAfterAccept;
    public int MaxConcurrentCalls;
    public IPAddress Ip => IPAddress.Loopback;
    public uint SessionId => 77;
    public Socket Socket => null!; // No real socket in this explicit FakeSession.
    private readonly Dictionary<string, object> _attributes = [];
    public void SendPacket(byte[] packet)
    {
        var inside = Interlocked.Increment(ref _inside);
        MaxConcurrentCalls = Math.Max(MaxConcurrentCalls, inside);
        try
        {
            Thread.Yield();
            lock (Batches) Batches.Add((byte[])packet.Clone());
            if (ThrowAfterAccept) throw new IOException("injected void-send failure after possible acceptance");
        }
        finally { Interlocked.Decrement(ref _inside); }
    }
    public void Close() => Closed = true;
    public void AddAttribute(string name, object attribute) => _attributes.Add(name, attribute);
    public object GetAttribute(string name) => _attributes.GetValueOrDefault(name)!;
    public void ClearAttribute(string name) => _attributes.Remove(name);
}

internal static class Probe
{
    public static readonly GoActorEndpoint Endpoint = new(129, 7);
    public const ulong Epoch = 0x0102030405060708;
    public static int Assertions;
    public static readonly List<string> Tests = [];
    public static void Check(bool ok, string message)
    {
        Interlocked.Increment(ref Assertions);
        if (!ok) throw new InvalidOperationException(message);
    }
    private static void Reject(Action action, string message)
    {
        try { action(); } catch (GoActorProtocolException) { Assertions++; return; }
        throw new InvalidOperationException("expected GoActorProtocolException: " + message);
    }
    private static void Case(string name, Action action) { action(); Tests.Add(name); }
    public static GoActorReceipt Receipt(GoActorContext c, GoActorReceiptStatus status = GoActorReceiptStatus.Accepted) =>
        new(c.Operation, c.Epoch, c.Token, c.Revision, c.ObjId, c.ActorKind, status, c.BodySha256);
    public static byte[] HelloBody() => GoActorProtocolWire.EncodeHello(new(1, Endpoint, GoActorProtocolWire.RequiredFeatures, 0));
    private static (FakeSession Transport, GoPeerSession Peer, GoActorLeaseBridge Bridge) Ready(int capacity = 4)
    {
        var fake = new FakeSession(); var peer = new GoPeerSession(Endpoint, Epoch, capacity, new SessionTransport(fake));
        peer.AcceptHello(HelloBody()); return (fake, peer, new(peer, Endpoint));
    }
    public static List<(ushort Opcode, byte[] Body)> Frames(byte[] batch)
    {
        var frames = new List<(ushort, byte[])>();
        for (var at = 0; at < batch.Length;)
        {
            Check(batch.Length - at >= 4, "complete batch header");
            var length = BinaryPrimitives.ReadUInt16LittleEndian(batch.AsSpan(at));
            Check(length >= 2 && length + 2 <= batch.Length - at, "complete batch body");
            frames.Add((BinaryPrimitives.ReadUInt16LittleEndian(batch.AsSpan(at + 2)), batch.AsSpan(at + 4, length - 2).ToArray()));
            at += length + 2;
        }
        return frames;
    }
    private static byte[] ManualContext(GoActorContext c)
    {
        var b = new byte[96]; "AA10AGC1"u8.CopyTo(b);
        void U16(int at, ushort v) => BinaryPrimitives.WriteUInt16LittleEndian(b.AsSpan(at), v);
        void U32(int at, uint v) => BinaryPrimitives.WriteUInt32LittleEndian(b.AsSpan(at), v);
        void U64(int at, ulong v) => BinaryPrimitives.WriteUInt64LittleEndian(b.AsSpan(at), v);
        U16(8, 1); U16(10, (ushort)c.Operation); U32(12, 96); U64(16, c.Epoch); U64(24, c.Token); U64(32, c.Revision);
        U32(40, c.ObjId); b[44] = (byte)c.ActorKind;
        // The independent expected digest bytes come from SHA256 of the fixture.
        System.Security.Cryptography.SHA256.HashData(CurrentPlayer.Body).CopyTo(b, 48);
        U32(80, c.Stats.AggroGetter); U32(84, c.Stats.IncomingGetter); U32(88, c.Stats.AggroFactor); U32(92, c.Stats.IncomingFactor);
        return b;
    }
    private static BodyFixture CurrentPlayer = null!;
    private static object GoldenContext(string name, GoActorContext c) => new
    {
        name, opcode = GoActorProtocolWire.ContextOpcode, body_hex = Convert.ToHexString(GoActorProtocolWire.EncodeContext(c)).ToLowerInvariant(),
        operation = (ushort)c.Operation, epoch = c.Epoch, token = c.Token, revision = c.Revision, obj_id = c.ObjId, actor_type = (byte)c.ActorKind,
        body_sha256 = Convert.ToHexString(System.Security.Cryptography.SHA256.HashData(CurrentPlayer.Body)).ToLowerInvariant(),
        getter_words = new[] { c.Stats.AggroGetter, c.Stats.IncomingGetter }, factor_words = new[] { c.Stats.AggroFactor, c.Stats.IncomingFactor }
    };

    public static async Task Run(string[] args)
    {
        if (args.Length != 3) throw new ArgumentException("Player fixture, NPC fixture, output directory");
        using var playerJson = JsonDocument.Parse(File.ReadAllBytes(args[0]));
        using var npcJson = JsonDocument.Parse(File.ReadAllBytes(args[1]));
        var players = playerJson.RootElement.GetProperty("fixtures").EnumerateArray().Select(f => new BodyFixture(
            f.GetProperty("name").GetString()!, GoActorKind.Player, f.GetProperty("expected").GetProperty("obj_id").GetUInt32(),
            Convert.FromHexString(f.GetProperty("body_hex").GetString()!))).ToArray();
        var npc = npcJson.RootElement.GetProperty("fixtures").EnumerateArray().First(f => f.GetProperty("name").GetString() == "npc-appearance-0");
        var npcBody = new BodyFixture("npc-appearance-0", GoActorKind.Npc, 0x112233, Convert.FromHexString(npc.GetProperty("body_hex").GetString()!));
        CurrentPlayer = players[0]; var body = CurrentPlayer.Body;
        Check(players.Length == 11, "11 source-linked managed Player bodies");
        var stats = GoActorStatContext.FromWorldGetters(100, 100);
        var context = new GoActorContext(GoActorOperation.Begin, Epoch, 1, 1, CurrentPlayer.Id, GoActorKind.Player, GoActorDigest.Hash(body), stats);
        var update = context with { Operation = GoActorOperation.Update, Revision = 2, Stats = GoActorStatContext.FromWorldGetters(150, 100) };
        var retire = context with { Operation = GoActorOperation.Retire, Revision = 3, Stats = default };
        Case("ProtocolManualOffsetsAndRoundTrip", () =>
        {
            Check(Convert.ToHexString(HelloBody()).ToLowerInvariant() == "41413130474f48310100010081000000070000000f0000000000000000000000", "Hello32 manual bytes");
            foreach (var c in new[] { context, update, retire })
            {
                var b = GoActorProtocolWire.EncodeContext(c);
                Check(b.SequenceEqual(ManualContext(c)) && GoActorProtocolWire.ReadContext(b) == c, "Context96 manual offsets/roundtrip");
                var receipt = Receipt(c); var r = GoActorProtocolWire.EncodeReceipt(receipt);
                Check(r.Length == 80 && BinaryPrimitives.ReadUInt64LittleEndian(r.AsSpan(16)) == Epoch && r[45] == 1 &&
                    r.AsSpan(48).SequenceEqual(System.Security.Cryptography.SHA256.HashData(body)) && GoActorProtocolWire.ReadReceipt(r) == receipt, "Receipt80 offsets/roundtrip");
            }
            foreach (var s in playerJson.RootElement.GetProperty("stat_cases").EnumerateArray())
            {
                var c = GoActorStatContext.FromWorldGetters(BitConverter.UInt32BitsToSingle(s.GetProperty("outgoing_percent_bits").GetUInt32()),
                    BitConverter.UInt32BitsToSingle(s.GetProperty("incoming_percent_bits").GetUInt32()));
                GoActorProtocolWire.ValidateStats(c);
                Check(c.AggroFactor == s.GetProperty("outgoing_factor_bits").GetUInt32() && c.IncomingFactor == s.GetProperty("incoming_factor_bits").GetUInt32(), "actual managed getter bits/factor agreement");
            }
            Check(stats.AggroGetter == 0x42c80000 && stats.AggroFactor == 0x3f800000, "baseline100 means factor1");
            GoActorProtocolWire.ValidateStats(GoActorStatContext.FromWorldGetters(-50, -0f));
        });
        Case("ProtocolAllTruncationsAndNegativeFields", () =>
        {
            var variants = new[] { HelloBody(), GoActorProtocolWire.EncodeContext(context), GoActorProtocolWire.EncodeReceipt(Receipt(context)) };
            for (var which = 0; which < variants.Length; which++)
            {
                var source = variants[which];
                for (var n = 0; n < source.Length; n++) { var b = source[..n]; var k = which; Reject(() => Read(k, b), "truncated packet"); }
                var extra = source.Concat(new byte[1]).ToArray(); var index = which; Reject(() => Read(index, extra), "trailing byte");
            }
            foreach (var mutation in new Action<byte[]>[] { b => b[0] ^= 1, b => b[8] = 2, b => b[10] = 3,
                b => b[12] = 0, b => b[43] = 1, b => b[44] = 2, b => b[45] = 1, b => b[46] = 1,
                b => BinaryPrimitives.WriteUInt64LittleEndian(b.AsSpan(24), 0), b => BinaryPrimitives.WriteUInt64LittleEndian(b.AsSpan(32), 0),
                b => BinaryPrimitives.WriteUInt64LittleEndian(b.AsSpan(16), ulong.MaxValue), b => b[88] ^= 1 })
            {
                var b = GoActorProtocolWire.EncodeContext(context); mutation(b);
                Reject(() => GoActorProtocolWire.ReadContext(b), "context corruption");
            }
            Reject(() => GoActorProtocolWire.EncodeContext(update with { Revision = 1 }), "Update rev1");
            Reject(() => GoActorProtocolWire.EncodeReceipt(Receipt(retire with { Revision = 1 })), "Retire receipt rev1");
            Reject(() => GoActorProtocolWire.EncodeContext(update with { Revision = GoActorProtocolWire.MaxSequence }), "reserved revision");
            GoActorProtocolWire.EncodeContext(retire with { Revision = GoActorProtocolWire.MaxSequence });
            Reject(() => GoActorProtocolWire.EncodeContext(retire with { Stats = new(0x80000000, 0, 0, 0) }), "Retire negative zero");
            Reject(() => GoActorProtocolWire.ValidateStats(GoActorStatContext.FromWorldGetters(float.NaN, 100)), "NaN getter");
            Reject(() => GoActorProtocolWire.ValidateStats(GoActorStatContext.FromWorldGetters(100, float.PositiveInfinity)), "Inf getter");
            Reject(() => GoActorProtocolWire.EncodeHello(new(1, Endpoint, 0, 0)), "missing capabilities");
            Reject(() => GoActorProtocolWire.EncodeHello(new(1, Endpoint, 15, 1)), "client epoch must zero");
            Reject(() => GoActorProtocolWire.EncodeHello(new(2, Endpoint, 15, 0)), "World epoch nonzero");
            Reject(() => GoActorProtocolWire.Frame(7, new byte[65534]), "native frame budget unchanged");
        });
        Case("PendingReceiptUpdateAndSnapshotOwnership", () =>
        {
            var (fake, peer, bridge) = Ready(); using var held = peer;
            var input = (byte[])body.Clone(); var begin = bridge.Begin(GoActorKind.Player, CurrentPlayer.Id, input, 100, 100);
            input[0] ^= 255;
            Check(peer.TryGetActor(begin.ObjId, out var v) && v.Status == GoActorLeaseStatus.PendingBegin && v.Acknowledged == null, "void-send is not ActorLive");
            var frames = Frames(fake.Batches[^1]); Check(frames.Count == 2 && frames[0].Opcode == 0x7f01 && frames[1].Opcode == 7 && frames[1].Body.SequenceEqual(body), "owned one-call Begin batch");
            foreach (var bad in new[] { Receipt(begin) with { Token = 99 }, Receipt(begin) with { Epoch = Epoch + 1 }, Receipt(begin) with { ActorKind = GoActorKind.Npc }, Receipt(begin) with { BodySha256 = default } })
                Check(peer.ApplyReceipt(GoActorProtocolWire.EncodeReceipt(bad)) == GoReceiptDisposition.IgnoredStale, "receipt exact match");
            peer.ApplyReceipt(GoActorProtocolWire.EncodeReceipt(Receipt(begin)));
            Check(peer.TryGetActor(begin.ObjId, out v) && v.Status == GoActorLeaseStatus.Live, "accepted Begin promotes");
            var u = bridge.Update(GoActorKind.Player, begin.ObjId, 150, -50);
            Check(peer.TryGetActor(begin.ObjId, out v) && v.Status == GoActorLeaseStatus.PendingUpdate && v.Acknowledged!.Value.Stats == stats && v.Pending!.Value.Stats.AggroFactor == 0x3fc00000, "no unacknowledged stat publication");
            Check(peer.ApplyReceipt(GoActorProtocolWire.EncodeReceipt(Receipt(begin))) == GoReceiptDisposition.IgnoredStale, "late duplicate Begin");
            peer.ApplyReceipt(GoActorProtocolWire.EncodeReceipt(Receipt(u)));
            Check(peer.TryGetActor(u.ObjId, out v) && v.Status == GoActorLeaseStatus.Live && v.Acknowledged!.Value == u, "Update ACK promotes exact factors");
        });
        Case("ReplaceOldReceiptsCannotMutateNewActorAndBound", () =>
        {
            var (fake, peer, bridge) = Ready(1); using var held = peer;
            var first = bridge.Begin(GoActorKind.Player, CurrentPlayer.Id, body, 100, 100);
            var second = bridge.Replace(GoActorKind.Player, CurrentPlayer.Id, body, 150, 100);
            var frames = Frames(fake.Batches[^1]); var old = GoActorProtocolWire.ReadContext(frames[0].Body);
            Check(frames.Count == 3 && old.Operation == GoActorOperation.Retire && old.Token == first.Token && old.Stats == default && second.Token > first.Token && peer.OldRetirementCount == 1, "Replace tagged batch and separate old pending");
            Check(peer.ApplyReceipt(GoActorProtocolWire.EncodeReceipt(Receipt(first))) == GoReceiptDisposition.IgnoredStale, "old Begin cannot promote replacement");
            var calls = fake.Batches.Count; Reject(() => bridge.Replace(GoActorKind.Player, CurrentPlayer.Id, body, 100, 100), "bounded old retirements");
            Check(fake.Batches.Count == calls, "capacity reject precedes send");
            peer.ApplyReceipt(GoActorProtocolWire.EncodeReceipt(Receipt(second)));
            peer.ApplyReceipt(GoActorProtocolWire.EncodeReceipt(Receipt(old, GoActorReceiptStatus.Rejected)));
            Check(!peer.Closed && peer.TryGetActor(second.ObjId, out var v) && v.Status == GoActorLeaseStatus.Live && v.Acknowledged == second && peer.OldRetirementCount == 0, "rejected old Retire cannot erase new lease");
            var third = bridge.Replace(GoActorKind.Player, CurrentPlayer.Id, body, 100, 100);
            Check(third.Token == second.Token + 1, "failed validation consumed no token");
            var old2 = GoActorProtocolWire.ReadContext(Frames(fake.Batches[^1])[0].Body);
            peer.ApplyReceipt(GoActorProtocolWire.EncodeReceipt(Receipt(old2)));
            Check(peer.TryGetActor(third.ObjId, out v) && v.Status == GoActorLeaseStatus.PendingBegin, "accepted old Retire cannot erase/promote new pending");
        });
        Case("RetireSupersedesPendingAndReuse", () =>
        {
            var (fake, peer, bridge) = Ready(); using var held = peer;
            var first = bridge.Begin(GoActorKind.Player, CurrentPlayer.Id, body, 100, 100);
            var r = bridge.Retire(GoActorKind.Player, first.ObjId);
            Check(Frames(fake.Batches[^1]).Select(f => f.Opcode).SequenceEqual(new ushort[] { 0x7f01 }) && peer.TryGetActor(first.ObjId, out var v) && v.Status == GoActorLeaseStatus.PendingRetire && v.Acknowledged == null, "Retire never raw8/Live");
            Check(peer.ApplyReceipt(GoActorProtocolWire.EncodeReceipt(Receipt(first))) == GoReceiptDisposition.IgnoredStale, "superseded Begin receipt");
            Reject(() => bridge.Begin(GoActorKind.Player, first.ObjId, body, 100, 100), "wait Retire ACK or explicit Replace");
            peer.ApplyReceipt(GoActorProtocolWire.EncodeReceipt(Receipt(r))); Check(peer.ActorCount == 0, "Retire ACK releases");
            var next = bridge.Begin(GoActorKind.Player, first.ObjId, body, 100, 100);
            Check(next.Token > first.Token && peer.ApplyReceipt(GoActorProtocolWire.EncodeReceipt(Receipt(r))) == GoReceiptDisposition.IgnoredStale, "old Retire after ObjID reuse");
            peer.ApplyReceipt(GoActorProtocolWire.EncodeReceipt(Receipt(next)));
            var u = bridge.Update(GoActorKind.Player, next.ObjId, -50, 100); r = bridge.Retire(GoActorKind.Player, next.ObjId);
            Check(r.Revision == u.Revision + 1 && peer.ApplyReceipt(GoActorProtocolWire.EncodeReceipt(Receipt(u))) == GoReceiptDisposition.IgnoredStale, "Retire supersedes Update");
        });
        Case("SessionScopeSendFailureAndCounterBounds", () =>
        {
            var fake = new FakeSession(); using var peer = new GoPeerSession(Endpoint, Epoch, 1, new SessionTransport(fake)); var bridge = new GoActorLeaseBridge(peer, Endpoint);
            Reject(() => bridge.Begin(GoActorKind.Player, CurrentPlayer.Id, body, 100, 100), "no Hello");
            Reject(() => peer.AcceptHello(GoActorProtocolWire.EncodeHello(new(1, Endpoint with { InstanceId = 8 }, 15, 0))), "exact instance");
            Reject(() => new GoActorLeaseBridge(peer, Endpoint with { ZoneId = 130 }), "exact injected owner");
            peer.AcceptHello(HelloBody()); Reject(() => peer.AcceptHello(HelloBody()), "no re-Hello epoch reset");
            var calls = fake.Batches.Count;
            Reject(() => bridge.Begin(GoActorKind.Player, CurrentPlayer.Id + 1, body, 100, 100), "Player source identity mismatch");
            Reject(() => bridge.Begin(GoActorKind.Player, CurrentPlayer.Id, body, float.NaN, 100), "reject before mutation");
            Check(peer.ActorCount == 0 && calls == fake.Batches.Count, "validation atomicity");
            typeof(GoPeerSession).GetField("_lastToken", BindingFlags.Instance | BindingFlags.NonPublic)!.SetValue(peer, GoActorProtocolWire.MaxSequence);
            Reject(() => bridge.Begin(GoActorKind.Player, CurrentPlayer.Id, body, 100, 100), "token exhaustion");
            Check(peer.ActorCount == 0 && calls == fake.Batches.Count, "counter reject atomicity");
            var (f2, p2, b2) = Ready(); using var h2 = p2; f2.ThrowAfterAccept = true;
            try { b2.Begin(GoActorKind.Player, CurrentPlayer.Id, body, 100, 100); throw new InvalidOperationException("send failure expected"); } catch (IOException) { }
            Check(p2.Closed && p2.ActorCount == 0 && f2.Closed, "uncertain void-send poisons session");
            var (f3, p3, b3) = Ready(); using var h3 = p3; var c = b3.Begin(GoActorKind.Player, CurrentPlayer.Id, body, 100, 100);
            Check(p3.ApplyReceipt(GoActorProtocolWire.EncodeReceipt(Receipt(c, GoActorReceiptStatus.Rejected))) == GoReceiptDisposition.Rejected && p3.Closed && p3.ActorCount == 0, "matching rejection cannot claim live");
        });
        Case("ConcurrentOneCallBatchesAndAllManagedBodies", () =>
        {
            var (fake, peer, bridge) = Ready(32); using var held = peer;
            Parallel.For(0, 20, i =>
            {
                var b = (byte[])body.Clone(); var id = (uint)(2000 + i); b[0] = (byte)id; b[1] = (byte)(id >> 8); b[2] = (byte)(id >> 16);
                bridge.Begin(GoActorKind.Player, id, b, 100, 100);
            });
            Check(fake.MaxConcurrentCalls == 1 && fake.Batches.Count == 21 && peer.ActorCount == 20, "single gate around void send");
            foreach (var batch in fake.Batches.Skip(1))
            {
                var frames = Frames(batch); var c = GoActorProtocolWire.ReadContext(frames[0].Body);
                Check(frames.Count == 2 && c.BodySha256 == GoActorDigest.Hash(frames[1].Body), "no batch/hash interleaving");
            }
            foreach (var f in players.Append(npcBody))
            {
                var (_, p, b) = Ready(); using var held2 = p; var c = b.Begin(f.Kind, f.Id, f.Body, 100, 100);
                Check(p.TryGetActor(f.Id, out var v) && v.Status == GoActorLeaseStatus.PendingBegin, "all managed bodies remain pending");
                p.ApplyReceipt(GoActorProtocolWire.EncodeReceipt(Receipt(c)));
                Check(p.TryGetActor(f.Id, out v) && v.Status == GoActorLeaseStatus.Live && v.Acknowledged!.Value.ActorKind == f.Kind, "typed managed source, not NPC dummy");
            }
        });
        var tcp = await NetworkProbe.Run(CurrentPlayer, npcBody);
        Tests.Add("PrivateLoopbackVoidQueueFragmentsCoalescedBatchesAndDelayedReceipts");
        var golden = new
        {
            schema_version = 1, classification = "experimental Go-only managed protocol; not native captures or Go actor admission",
            hello = new[] { new { name = "client", opcode = 0x7f00, body_hex = Convert.ToHexString(HelloBody()).ToLowerInvariant() },
                new { name = "WorldAck", opcode = 0x7f00, body_hex = Convert.ToHexString(GoActorProtocolWire.EncodeHello(new(2, Endpoint, 15, Epoch))).ToLowerInvariant() } },
            contexts = new[] { GoldenContext("Begin", context), GoldenContext("Update", update), GoldenContext("Retire", retire) },
            receipts = new[] { Receipt(context), Receipt(update), Receipt(retire), Receipt(context, GoActorReceiptStatus.Rejected) }.Select(r => new
            { operation = (ushort)r.Operation, status = (byte)r.Status, opcode = 0x7f02, body_hex = Convert.ToHexString(GoActorProtocolWire.EncodeReceipt(r)).ToLowerInvariant() }),
            expected_scope = new { zone_id = 129, instance_id = 7, epoch = Epoch, features = 15, actor_id = CurrentPlayer.Id },
            malformed_packets_tests_only = true
        };
        var options = new JsonSerializerOptions { WriteIndented = true };
        File.WriteAllText(Path.Combine(args[2], "protocol-golden.v1.json"), JsonSerializer.Serialize(golden, options) + "\n");
        var result = new { succeeded = true, tests = Tests, top_level_tests = Tests.Count, assertions = Assertions, managed_player_bodies = 11, managed_npc_bodies = 1,
            protocol_sizes = new[] { 32, 96, 80 }, tcp, existing_World_services_started = false, production_routing_installed = false,
            Go_runtime_or_native_AI_admission_proved = false, NetCoreServer_internal_queue_proved = false };
        File.WriteAllText(Path.Combine(args[2], "probe-result.json"), JsonSerializer.Serialize(result, options) + "\n");
        Console.WriteLine(JsonSerializer.Serialize(result, options));
    }
    private static void Read(int kind, byte[] b)
    {
        switch (kind) { case 0: GoActorProtocolWire.ReadHello(b); break; case 1: GoActorProtocolWire.ReadContext(b); break; default: GoActorProtocolWire.ReadReceipt(b); break; }
    }
}
