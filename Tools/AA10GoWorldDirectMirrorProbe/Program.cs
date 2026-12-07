using System.Buffers.Binary;
using System.Net;
using System.Net.Sockets;
using System.Security.Cryptography;
using System.Text.Json;
using System.Threading.Channels;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Relay.GoActors;

static class Probe
{
    static int checks;
    static readonly GoActorEndpoint Endpoint = new(129, 7);
    static void Check(bool condition, string message) { if (!condition) throw new Exception(message); checks++; }
    static async Task<T> Wait<T>(Task<T> task) => await task.WaitAsync(TimeSpan.FromSeconds(4));
    static async Task Fault(Task task)
    {
        if (await Task.WhenAny(task, Task.Delay(TimeSpan.FromSeconds(4))) != task) throw new Exception("orphaned operation waiter");
        try { await task; } catch { checks++; return; }
        throw new Exception("expected operation failure");
    }
    static GoActorStatContext Stats => GoActorStatContext.FromWorldGetters(100, 100);
    static byte[] PlayerBody(uint id)
    {
        // Frontend-controlled profile only: receipt bookkeeping does not decode
        // WZ7. The original Game/body/worker slice uses a separate mode below.
        return [(byte)id, (byte)(id >> 8), (byte)(id >> 16), 0x55];
    }
    static GoWorldDirectLifeHandle Life(GoPrivateActorCompletion completion) => GoWorldDirectLifeHandle.From(completion.Live!.Value);
    static GoWorldThreatAck Ack(GoWorldThreatSnapshot snapshot, ReadOnlySpan<byte> body) => new(snapshot.Epoch, snapshot.Sequence,
        snapshot.Endpoint, snapshot.WorldRevision, snapshot.PreviousRevision, GoActorDigest.Hash(body), snapshot.Owner, (uint)snapshot.Rows.Count, snapshot.Flags);
    sealed class Peer : IAsyncDisposable
    {
        readonly TcpClient client = new();
        readonly CancellationTokenSource stop = new();
        readonly Channel<(GoWorldThreatSnapshot Snapshot, byte[] Body)> snapshots = Channel.CreateBounded<(GoWorldThreatSnapshot, byte[])>(32);
        Task? loop;
        public volatile bool Hold;
        public int Commands;
        public async Task Connect(int port)
        {
            await client.ConnectAsync(IPAddress.Loopback, port);
            var hello = GoActorProtocolWire.Frame(GoActorProtocolWire.HelloOpcode, GoWorldThreatFactsProtocolWire.EncodeHello(new(1, Endpoint, GoWorldThreatFactsProtocolWire.Features, 0)));
            // Deliberately segment the actual Commons TCP Hello.
            await client.GetStream().WriteAsync(hello.AsMemory(0, 1)); await client.GetStream().WriteAsync(hello.AsMemory(1));
            var frame = await Read(); Check(frame.Op == GoActorProtocolWire.HelloOpcode, "H3 Hello opcode");
            var ack = GoWorldThreatFactsProtocolWire.ReadHello(frame.Body); Check(ack.Kind == 2 && ack.Epoch != 0, "H3 assigned epoch");
            loop = Run();
        }
        async Task<(ushort Op, byte[] Body)> Read()
        {
            var prefix = new byte[2]; await client.GetStream().ReadExactlyAsync(prefix, stop.Token);
            var n = BinaryPrimitives.ReadUInt16LittleEndian(prefix); if (n < 2) throw new Exception("peer frame");
            var rest = new byte[n]; await client.GetStream().ReadExactlyAsync(rest, stop.Token);
            return (BinaryPrimitives.ReadUInt16LittleEndian(rest), rest[2..]);
        }
        async Task Run()
        {
            try
            {
                while (!stop.IsCancellationRequested)
                {
                    var frame = await Read();
                    if (frame.Op == GoActorProtocolWire.ContextOpcode)
                    {
                        var c = GoActorProtocolWire.ReadContext(frame.Body);
                        await Send(GoActorProtocolWire.ReceiptOpcode, GoActorProtocolWire.EncodeReceipt(new(c.Operation, c.Epoch, c.Token, c.Revision, c.ObjId, c.ActorKind, GoActorReceiptStatus.Accepted, c.BodySha256)));
                    }
                    else if (frame.Op == GoWorldThreatFactsProtocolWire.SnapshotOpcode)
                    {
                        Commands++; var snapshot = GoWorldThreatFactsProtocolWire.DecodeWorldThreatSnapshot(frame.Body);
                        await snapshots.Writer.WriteAsync((snapshot, frame.Body), stop.Token);
                        if (!Hold) await SendAck(snapshot, frame.Body);
                    }
                    // Actual WZ body frames are opaque to this controlled peer.
                }
            }
            catch (Exception e) when (e is IOException or OperationCanceledException or SocketException) { snapshots.Writer.TryComplete(); }
        }
        public async Task Send(ushort opcode, byte[] body)
        {
            var frame = GoActorProtocolWire.Frame(opcode, body);
            // ACK also traverses a real fragmented TCP stream.
            await client.GetStream().WriteAsync(frame.AsMemory(0, 3), stop.Token);
            await client.GetStream().WriteAsync(frame.AsMemory(3), stop.Token);
        }
        public Task SendAck(GoWorldThreatSnapshot snapshot, byte[] body) => Send(GoWorldThreatFactsProtocolWire.AckOpcode, GoWorldThreatFactsProtocolWire.EncodeWorldThreatAck(Ack(snapshot, body)));
        public Task<(GoWorldThreatSnapshot Snapshot, byte[] Body)> Next() => snapshots.Reader.ReadAsync(stop.Token).AsTask().WaitAsync(TimeSpan.FromSeconds(4));
        public async ValueTask DisposeAsync() { stop.Cancel(); client.Dispose(); if (loop != null) await loop; stop.Dispose(); }
    }
    static void Codec()
    {
        var life = new GoWorldThreatLife(1, 0x112233, GoActorKind.Npc, GoActorDigest.Hash("owner"u8));
        var source = new GoWorldThreatLife(2, 1698, GoActorKind.Player, GoActorDigest.Hash("source"u8));
        var snapshot = new GoWorldThreatSnapshot(7, 1, Endpoint, 19, 0, GoWorldThreatFactsFlags.Baseline, life,
            Array.AsReadOnly(new[] { new GoWorldThreatRow(source, int.MaxValue, 2, -7) }));
        var body = GoWorldThreatFactsProtocolWire.EncodeWorldThreatSnapshot(snapshot);
        Check(body.Length == 172 && BinaryPrimitives.ReadInt32LittleEndian(body.AsSpan(160)) == int.MaxValue, "H3 row Damage offset");
        var decoded = GoWorldThreatFactsProtocolWire.DecodeWorldThreatSnapshot(body);
        Check(decoded.Owner == life && decoded.Rows[0] == snapshot.Rows[0] && decoded.Rows[0].Total == unchecked(int.MaxValue + 2 - 7), "H3 signed values/wrap");
        Check(GoWorldThreatFactsProtocolWire.DecodeWorldThreatAck(GoWorldThreatFactsProtocolWire.EncodeWorldThreatAck(Ack(snapshot, body))) == Ack(snapshot, body), "ACK all fields roundtrip");
        foreach (var n in new[] { 0, 7, 31, 111, 112, 171, 173 })
        {
            var truncated = new byte[n]; body.AsSpan(0, Math.Min(n, body.Length)).CopyTo(truncated);
            try { GoWorldThreatFactsProtocolWire.DecodeWorldThreatSnapshot(truncated); throw new Exception("bad extent accepted"); } catch (GoActorProtocolException) { checks++; }
        }
        foreach (var at in new[] { 0, 8, 10, 12, 56, 77, 125 })
        {
            var bad = body.ToArray(); bad[at] ^= 0x80;
            try { GoWorldThreatFactsProtocolWire.DecodeWorldThreatSnapshot(bad); throw new Exception("corruption accepted at " + at); } catch (GoActorProtocolException) { checks++; }
        }
        var terminal = snapshot with { Flags = GoWorldThreatFactsFlags.Baseline | GoWorldThreatFactsFlags.OwnerDead, Rows = Array.Empty<GoWorldThreatRow>() };
        Check(GoWorldThreatFactsProtocolWire.EncodeWorldThreatSnapshot(terminal).Length == 112, "terminal empty");
        foreach (var encode in new Func<byte[]>[] {
            () => GoWorldThreatFactsProtocolWire.EncodeWorldThreatSnapshot(snapshot with { Flags = GoWorldThreatFactsFlags.OwnerDead }),
            () => GoWorldThreatFactsProtocolWire.EncodeWorldThreatSnapshot(snapshot with { Rows = new[] { snapshot.Rows[0], snapshot.Rows[0] } }),
            () => GoWorldThreatFactsProtocolWire.EncodeWorldThreatSnapshot(snapshot with { Rows = new[] { snapshot.Rows[0] with { Source = source with { Token = life.Token } } } }),
            () => GoWorldThreatFactsProtocolWire.EncodeWorldThreatSnapshot(snapshot with { Rows = new[] { snapshot.Rows[0], snapshot.Rows[0] with { Source = source with { ObjId = source.ObjId + 1 } } } }),
            () => GoWorldThreatFactsProtocolWire.EncodeHello(new(1, Endpoint, GoWorldDirectProtocolWire.Features, 0)),
            () => GoActorProtocolWire.EncodeHello(new(1, Endpoint, GoWorldThreatFactsProtocolWire.Features, 0)),
            () => GoWorldDirectProtocolWire.EncodeHello(new(1, Endpoint, GoWorldThreatFactsProtocolWire.Features, 0)) })
        { try { encode(); throw new Exception("invalid/profile crossover accepted"); } catch (GoActorProtocolException) { checks++; } }
        var maximum = Enumerable.Range(1, 128).Select(i => new GoWorldThreatRow(new((ulong)i + 1, (uint)i, GoActorKind.Player, default), i, -i, 0)).ToArray();
        Check(GoWorldThreatFactsProtocolWire.EncodeWorldThreatSnapshot(snapshot with { Rows = maximum }).Length == 7792, "128 row exact byte cap");
        try { GoWorldThreatFactsProtocolWire.EncodeWorldThreatSnapshot(snapshot with { Rows = maximum.Append(maximum[0]).ToArray() }); throw new Exception("129 rows accepted"); }
        catch (GoActorProtocolException) { checks++; }
        var badOwnerAlias = body.ToArray(); BinaryPrimitives.WriteUInt64LittleEndian(badOwnerAlias.AsSpan(112), life.Token);
        try { GoWorldThreatFactsProtocolWire.DecodeWorldThreatSnapshot(badOwnerAlias); throw new Exception("decoded owner token alias"); }
        catch (GoActorProtocolException) { checks++; }
        var duplicateToken = GoWorldThreatFactsProtocolWire.EncodeWorldThreatSnapshot(snapshot with { Rows = new[] { snapshot.Rows[0], snapshot.Rows[0] with { Source = source with { Token = source.Token + 1, ObjId = source.ObjId + 1 } } } });
        BinaryPrimitives.WriteUInt64LittleEndian(duplicateToken.AsSpan(172), source.Token);
        try { GoWorldThreatFactsProtocolWire.DecodeWorldThreatSnapshot(duplicateToken); throw new Exception("decoded duplicate source tokens"); }
        catch (GoActorProtocolException) { checks++; }
    }
    static async Task Controlled()
    {
        var directory = new GoPrivateActorDirectory([Endpoint], 12000, GoActorProfile.WorldThreatFactsV3);
        using var network = new GoPrivateActorNetwork(IPAddress.Loopback, 38067, directory, new() { ActorCapacity = 8, ReceiptTimeout = TimeSpan.FromSeconds(2) });
        network.Start(); await using var peer = new Peer(); await peer.Connect(38067);
        var assignment = await Wait(directory.WaitForAssignmentAsync(Endpoint));
        var owner = Life(await Wait(directory.BeginAsync(assignment, GoActorKind.Npc, 0x112233, [1, 2, 3], Stats)));
        var source = Life(await Wait(directory.BeginAsync(assignment, GoActorKind.Player, 1698, PlayerBody(1698), Stats)));
        peer.Hold = true;
        var rows = new[] { new GoWorldThreatFactsRow(source, 11, 6, -7) };
        var pending = directory.ApplyWorldThreatSnapshotAsync(owner, 19, GoWorldThreatFactsFlags.Baseline, rows);
        rows[0] = new(source, 999, 999, 999);
        var first = await peer.Next();
        Check(first.Snapshot.WorldRevision == 19 && first.Snapshot.PreviousRevision == 0 && first.Snapshot.Rows[0].Damage == 11, "baseline revision gap/owned input");
        Check(!pending.IsCompleted && directory.TryGetWorldThreatSync(owner, out var waiting) && waiting.State == GoWorldThreatSyncState.Pending, "send is not confirmed");
        await peer.SendAck(first.Snapshot, first.Body); var ack = await Wait(pending);
        Check(ack.WorldRevision == 19 && directory.TryGetWorldThreatSync(owner, out var sync) && sync.State == GoWorldThreatSyncState.Confirmed, "exact ACK publishes metadata");
        await peer.SendAck(first.Snapshot, first.Body); // Exact duplicate cannot execute any gameplay.
        var secondPending = directory.ApplyWorldThreatSnapshotAsync(owner, 27, GoWorldThreatFactsFlags.None, Array.Empty<GoWorldThreatFactsRow>());
        var second = await peer.Next(); Check(second.Snapshot.PreviousRevision == 19 && second.Snapshot.Rows.Count == 0, "absolute empty table and monotone gap");
        await peer.SendAck(second.Snapshot, second.Body); await Wait(secondPending);
        await Wait(directory.UpdateAsync(source, () => Task.FromResult(Stats)));
        Check(directory.TryGetWorldThreatSync(owner, out sync) && sync.WorldRevision == 27 && sync.State == GoWorldThreatSyncState.Confirmed, "H3 UPDATE preserves facts independent of stats/context revision");
        var terminalPending = directory.ApplyWorldThreatSnapshotAsync(owner, 31, GoWorldThreatFactsFlags.OwnerDead, Array.Empty<GoWorldThreatFactsRow>());
        var terminal = await peer.Next(); Check(terminal.Snapshot.PreviousRevision == 27, "terminal previous revision survives invalidation");
        await peer.SendAck(terminal.Snapshot, terminal.Body); await Wait(terminalPending);
        Check(directory.TryGetWorldThreatSync(owner, out sync) && sync.OwnerDead, "terminal latch metadata");
        await Fault(directory.ApplyWorldThreatSnapshotAsync(owner, 32, GoWorldThreatFactsFlags.None, Array.Empty<GoWorldThreatFactsRow>()));
        Check(!directory.TryGetReady(Endpoint, out _) && !directory.TryGetWorldThreatSync(owner, out _) && network.Frontend.Summary.PendingOperations == 0, "alive after terminal fail-closes only replica");
    }
    static async Task AckCorrelationFailures()
    {
        var variants = new Func<GoWorldThreatAck, GoWorldThreatAck>[] {
            a => a with { Epoch = a.Epoch + 1 }, a => a with { Sequence = a.Sequence + 1 },
            a => a with { Endpoint = a.Endpoint with { InstanceId = a.Endpoint.InstanceId + 1 } },
            a => a with { WorldRevision = a.WorldRevision + 1 },
            a => a with { SnapshotSha256 = GoActorDigest.Hash("wrong snapshot"u8) },
            a => a with { Owner = a.Owner with { Token = a.Owner.Token + 1 } },
            a => a with { Owner = a.Owner with { SnapshotSha256 = GoActorDigest.Hash("wrong life"u8) } },
            a => a with { RowCount = 1 },
            a => a with { Flags = GoWorldThreatFactsFlags.Baseline | GoWorldThreatFactsFlags.OwnerDead }
        };
        foreach (var alter in variants)
        {
            var directory = new GoPrivateActorDirectory([Endpoint], 13000, GoActorProfile.WorldThreatFactsV3);
            using var network = new GoPrivateActorNetwork(IPAddress.Loopback, 38068, directory, new() { ActorCapacity = 4, ReceiptTimeout = TimeSpan.FromSeconds(2) });
            network.Start(); await using var peer = new Peer { Hold = true }; await peer.Connect(38068);
            var assignment = await Wait(directory.WaitForAssignmentAsync(Endpoint));
            var owner = Life(await Wait(directory.BeginAsync(assignment, GoActorKind.Npc, 0x112233, [1, 2, 3], Stats)));
            var pending = directory.ApplyWorldThreatSnapshotAsync(owner, 3, GoWorldThreatFactsFlags.Baseline, Array.Empty<GoWorldThreatFactsRow>());
            var sent = await peer.Next();
            await peer.Send(GoWorldThreatFactsProtocolWire.AckOpcode, GoWorldThreatFactsProtocolWire.EncodeWorldThreatAck(alter(Ack(sent.Snapshot, sent.Body))));
            await Fault(pending);
            Check(!directory.TryGetReady(Endpoint, out _) && !directory.TryGetWorldThreatSync(owner, out _) && network.Frontend.Summary.PendingOperations == 0, "mismatched ACK revokes replica and waiter");
        }
    }
    static async Task QueueAndLifecycleFailures()
    {
        foreach (var mode in new[] { "queue", "retire", "timeout", "stop", "baseline" })
        {
            var directory = new GoPrivateActorDirectory([Endpoint], 14000, GoActorProfile.WorldThreatFactsV3);
            using var network = new GoPrivateActorNetwork(IPAddress.Loopback, 38069, directory, new() { ActorCapacity = 4, ReceiptTimeout = mode == "timeout" ? TimeSpan.FromMilliseconds(500) : TimeSpan.FromSeconds(2) });
            network.Start(); await using var peer = new Peer { Hold = true }; await peer.Connect(38069);
            var assignment = await Wait(directory.WaitForAssignmentAsync(Endpoint));
            var owner = Life(await Wait(directory.BeginAsync(assignment, GoActorKind.Npc, 0x112233, [1, 2, 3], Stats)));
            var source = Life(await Wait(directory.BeginAsync(assignment, GoActorKind.Player, 1698, PlayerBody(1698), Stats)));
            var pending = directory.ApplyWorldThreatSnapshotAsync(owner, 3, GoWorldThreatFactsFlags.Baseline, new[] { new GoWorldThreatFactsRow(source, 1, 2, 3) });
            var sent = await peer.Next();
            if (mode == "queue")
            {
                var queued = Enumerable.Range(0, 16).Select(i => directory.ApplyWorldThreatSnapshotAsync(owner, (ulong)i + 4, GoWorldThreatFactsFlags.None, Array.Empty<GoWorldThreatFactsRow>())).ToArray();
                await Fault(directory.ApplyWorldThreatSnapshotAsync(owner, 30, GoWorldThreatFactsFlags.None, Array.Empty<GoWorldThreatFactsRow>()));
                foreach (var work in queued) await Fault(work);
            }
            else if (mode == "retire") await Fault(directory.RetireAsync(source));
            else if (mode == "stop") network.Stop();
            else if (mode == "baseline")
            {
                await peer.SendAck(sent.Snapshot, sent.Body); await Wait(pending);
                pending = directory.ApplyWorldThreatSnapshotAsync(owner, 5, GoWorldThreatFactsFlags.Baseline, Array.Empty<GoWorldThreatFactsRow>());
            }
            await Fault(pending);
            Check(!directory.TryGetReady(Endpoint, out _) && !directory.TryGetWorldThreatSync(owner, out _) && network.Frontend.Summary.PendingOperations == 0, "queue/lifecycle/timeout/stop/baseline fail-close: " + mode);
        }
    }
    sealed class ChangingCount<T>(T row, int firstCount = 1) : IReadOnlyList<T>
    {
        public int CountReads, IndexReads;
        public int Count => Interlocked.Increment(ref CountReads) == 1 ? firstCount : 129;
        public T this[int index] => index == 0 ? Read() : throw new IndexOutOfRangeException("only captured index0 is valid");
        T Read() { if (++IndexReads != 1) throw new Exception("caller row read twice"); return row; }
        public IEnumerator<T> GetEnumerator() => throw new NotSupportedException("caller collection must not be enumerated");
        System.Collections.IEnumerator System.Collections.IEnumerable.GetEnumerator() => GetEnumerator();
    }
    static async Task CopyBudget(string output)
    {
        var wireOwner = new GoWorldThreatLife(1, 0x112233, GoActorKind.Npc, default);
        var wireSource = new GoWorldThreatLife(2, 1698, GoActorKind.Player, default);
        var codecRows = new ChangingCount<GoWorldThreatRow>(new(wireSource, 3, -2, 7));
        var snapshot = new GoWorldThreatSnapshot(18000, 1, Endpoint, 1, 0, GoWorldThreatFactsFlags.Baseline, wireOwner, codecRows);
        var encoded = GoWorldThreatFactsProtocolWire.EncodeWorldThreatSnapshot(snapshot);
        var decoded = GoWorldThreatFactsProtocolWire.DecodeWorldThreatSnapshot(encoded);
        Check(codecRows.CountReads == 1 && codecRows.IndexReads == 1 && encoded.Length == 172 && decoded.Rows.Single() is { Damage: 3, Heal: -2, Direct: 7 },
            "public codec captures Count and each indexed row once without enumeration");
        foreach (var invalidCount in new[] { -1, 129 })
        {
            var bad = new ChangingCount<GoWorldThreatRow>(new(wireSource, 3, -2, 7), invalidCount);
            try { GoWorldThreatFactsProtocolWire.EncodeWorldThreatSnapshot(snapshot with { Rows = bad }); throw new Exception("invalid initial count accepted"); }
            catch (GoActorProtocolException) { checks++; }
            Check(bad.CountReads == 1 && bad.IndexReads == 0, "invalid initial Count rejects before indexing/allocation");
        }
        var directory = new GoPrivateActorDirectory([Endpoint], 18000, GoActorProfile.WorldThreatFactsV3);
        using var network = new GoPrivateActorNetwork(IPAddress.Loopback, 38076, directory, new() { ActorCapacity = 4, ReceiptTimeout = TimeSpan.FromSeconds(2) });
        network.Start(); await using var peer = new Peer(); await peer.Connect(38076);
        var assignment = await Wait(directory.WaitForAssignmentAsync(Endpoint));
        var owner = Life(await Wait(directory.BeginAsync(assignment, GoActorKind.Npc, 0x112233, [1, 2, 3], Stats)));
        var source = Life(await Wait(directory.BeginAsync(assignment, GoActorKind.Player, 1698, PlayerBody(1698), Stats)));
        var rows = new ChangingCount<GoWorldThreatFactsRow>(new(source, 3, -2, 7));
        var ack = await Wait(directory.ApplyWorldThreatSnapshotAsync(owner, 1, GoWorldThreatFactsFlags.Baseline, rows));
        var sent = await peer.Next();
        Check(rows.CountReads == 1 && rows.IndexReads == 1, "public caller Count is captured once and only index0 is read");
        Check(sent.Snapshot.Rows.Count == 1 && sent.Snapshot.Rows[0] is { Damage: 3, Heal: -2, Direct: 7 }, "exact single-row shape from captured budget");
        Check(ack.RowCount == 1 && directory.TryGetWorldThreatSync(owner, out var sync) && sync.State == GoWorldThreatSyncState.Confirmed && peer.Commands == 1, "changing Count input confirms one row over actual Commons TCP");
        Directory.CreateDirectory(output);
        var result = new { passed = true, checks, rows.CountReads, rows.IndexReads, CodecCountReads = codecRows.CountReads, CodecIndexReads = codecRows.IndexReads,
            EncodedBytes = encoded.Length, InvalidInitialCounts = new[] { -1, 129 }, sent.Snapshot, ack, scope = "copy-budget delta only, actual Commons TCP controlled C# peer; no Go/Game suite or positive/recovery rerun" };
        File.WriteAllText(Path.Combine(output, "copy-budget.json"), JsonSerializer.Serialize(result, new JsonSerializerOptions { WriteIndented = true }));
        Console.WriteLine(JsonSerializer.Serialize(new { passed = true, copyBudgetChecks = checks, rows.CountReads, rows.IndexReads }));
    }
    public static async Task Main(string[] args)
    {
        if (args.Length == 2 && args[0] == "--copy-budget") { await CopyBudget(args[1]); return; }
        if (args.Length == 3 && args[0] == "--recovery") { Codec(); await MirrorRecovery.Run(args[1], args[2]); return; }
        if (args.Length == 3 && args[0] == "--original") { Codec(); await MirrorOriginal.Run(args[1], args[2]); return; }
        Codec(); await Controlled(); await AckCorrelationFailures(); await QueueAndLifecycleFailures();
        var report = new { passed = true, checks, scope = "H3 codec and real Commons TCP with controlled C# peer; no Game mirror/Go worker acceptance" };
        Console.WriteLine(JsonSerializer.Serialize(report));
        if (args.Length > 0) File.WriteAllText(Path.Combine(args[0], "frontend-controlled.json"), JsonSerializer.Serialize(report, new JsonSerializerOptions { WriteIndented = true }));
    }
}
