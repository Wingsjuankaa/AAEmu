using System.Buffers.Binary;
using System.Net;
using System.Net.Sockets;
using System.Threading.Channels;
using AAEmu.Commons.Network.Core;
using AAEmu.World.Core.Relay.GoActors;

// Explicit test implementation of ISession's void-send shape. It uses an
// actual private TCP socket but does not claim NetCoreServer queue equivalence.
internal sealed class QueuedSocketSession : ISession
{
    private readonly TcpClient _client;
    private readonly Channel<byte[]> _queue = Channel.CreateBounded<byte[]>(new BoundedChannelOptions(64) { SingleReader = true });
    private readonly Task _writer;
    private readonly Dictionary<string, object> _attributes = [];
    public int Calls, Chunks;
    public IPAddress Ip => IPAddress.Loopback;
    public uint SessionId => 78;
    public Socket Socket => _client.Client;
    public QueuedSocketSession(TcpClient client)
    {
        _client = client;
        _writer = Task.Run(async () =>
        {
            await foreach (var batch in _queue.Reader.ReadAllAsync())
            {
                for (var at = 0; at < batch.Length;)
                {
                    // Split even the first u16 prefix. Later chunks can span
                    // frame boundaries; frame reads must never assume packets.
                    var n = Math.Min(at == 0 ? 1 : 17, batch.Length - at);
                    await _client.GetStream().WriteAsync(batch.AsMemory(at, n));
                    Interlocked.Increment(ref Chunks); at += n; await Task.Yield();
                }
            }
        });
    }
    public void SendPacket(byte[] packet)
    {
        if (!_queue.Writer.TryWrite((byte[])packet.Clone())) throw new IOException("bounded private send queue unavailable");
        Interlocked.Increment(ref Calls);
    }
    public async Task FinishAsync() { _queue.Writer.TryComplete(); await _writer.WaitAsync(TimeSpan.FromSeconds(10)); }
    public void Close() { _queue.Writer.TryComplete(); _client.Dispose(); }
    public void AddAttribute(string name, object attribute) => _attributes.Add(name, attribute);
    public object GetAttribute(string name) => _attributes.GetValueOrDefault(name)!;
    public void ClearAttribute(string name) => _attributes.Remove(name);
}

internal static class NetworkProbe
{
    private static async Task<(ushort Opcode, byte[] Body)> Read(NetworkStream stream, CancellationToken token)
    {
        var header = new byte[2]; await stream.ReadExactlyAsync(header, token);
        var n = BinaryPrimitives.ReadUInt16LittleEndian(header);
        if (n < 2) throw new InvalidDataException("private frame length");
        var payload = new byte[n]; await stream.ReadExactlyAsync(payload, token);
        return (BinaryPrimitives.ReadUInt16LittleEndian(payload), payload[2..]);
    }
    public static async Task<object> Run(BodyFixture player, BodyFixture npc)
    {
        using var timeout = new CancellationTokenSource(TimeSpan.FromSeconds(20)); var ct = timeout.Token;
        using var listener = new TcpListener(IPAddress.Loopback, 0); listener.Start();
        try
        {
            using var worldSocket = new TcpClient();
            await worldSocket.ConnectAsync(IPAddress.Loopback, ((IPEndPoint)listener.LocalEndpoint).Port, ct);
            using var contractReceiverSocket = await listener.AcceptTcpClientAsync(ct);
            worldSocket.NoDelay = true; contractReceiverSocket.NoDelay = true;
            var world = worldSocket.GetStream(); var receiver = contractReceiverSocket.GetStream();
            var session = new QueuedSocketSession(worldSocket);
            using var peer = new GoPeerSession(Probe.Endpoint, Probe.Epoch, 4, new SessionTransport(session));
            var bridge = new GoActorLeaseBridge(peer, Probe.Endpoint);
            await receiver.WriteAsync(GoActorProtocolWire.Frame(GoActorProtocolWire.HelloOpcode, Probe.HelloBody()), ct);
            var hello = await Read(world, ct); Probe.Check(hello.Opcode == 0x7f00, "private client Hello"); peer.AcceptHello(hello.Body);
            var ack = await Read(receiver, ct); var ackBody = GoActorProtocolWire.ReadHello(ack.Body);
            Probe.Check(ack.Opcode == 0x7f00 && ackBody.Kind == 2 && ackBody.Epoch == Probe.Epoch && ackBody.Endpoint == Probe.Endpoint, "private World capability Ack");
            var seen = new TaskCompletionSource(TaskCreationOptions.RunContinuationsAsynchronously);
            var release = new TaskCompletionSource(TaskCreationOptions.RunContinuationsAsynchronously);
            var admitted = new Dictionary<uint, GoActorContext>(); var receivedOpcodes = new List<ushort>();
            var testReceiver = Task.Run(async () =>
            {
                async Task<GoActorContext> Context()
                {
                    var f = await Read(receiver, ct); receivedOpcodes.Add(f.Opcode);
                    Probe.Check(f.Opcode == 0x7f01, "no raw WZ8 or untagged snapshot");
                    var c = GoActorProtocolWire.ReadContext(f.Body); Probe.Check(c.Epoch == Probe.Epoch, "receiver epoch"); return c;
                }
                async Task<GoActorContext> Create(BodyFixture expected)
                {
                    var c = await Context(); var f = await Read(receiver, ct); receivedOpcodes.Add(f.Opcode);
                    Probe.Check(c.Operation == GoActorOperation.Begin && c.ObjId == expected.Id && c.ActorKind == expected.Kind &&
                        f.Opcode == (expected.Kind == GoActorKind.Player ? 7 : 2) && f.Body.SequenceEqual(expected.Body) && c.BodySha256 == GoActorDigest.Hash(f.Body) && !admitted.ContainsKey(c.ObjId),
                        "typed source fixture/digest/occupancy before receipt");
                    admitted.Add(c.ObjId, c); return c;
                }
                async Task<GoActorContext> Retire()
                {
                    var c = await Context();
                    Probe.Check(c.Operation == GoActorOperation.Retire && admitted.TryGetValue(c.ObjId, out var old) && old.Token == c.Token && old.ActorKind == c.ActorKind && old.BodySha256 == c.BodySha256 && c.Revision > old.Revision, "tagged receiver retirement");
                    admitted.Remove(c.ObjId); return c;
                }
                Task Send(GoActorContext c) => receiver.WriteAsync(GoActorProtocolWire.Frame(0x7f02,
                    GoActorProtocolWire.EncodeReceipt(Probe.Receipt(c))), ct).AsTask();
                var first = await Create(player); seen.SetResult(); await release.Task.WaitAsync(ct); await Send(first);
                var n = await Create(npc); await Send(n);
                var oldRetire = await Retire(); var replacement = await Create(player);
                // Two receipts coalesced in one write, newest admission first.
                await receiver.WriteAsync(GoActorProtocolWire.Batch(
                    GoActorProtocolWire.Frame(0x7f02, GoActorProtocolWire.EncodeReceipt(Probe.Receipt(replacement))),
                    GoActorProtocolWire.Frame(0x7f02, GoActorProtocolWire.EncodeReceipt(Probe.Receipt(oldRetire)))), ct);
                var update = await Context();
                Probe.Check(update.Operation == GoActorOperation.Update && update.Token == replacement.Token && update.Revision == replacement.Revision + 1, "receiver Update matching lease");
                admitted[update.ObjId] = update; await Send(update);
                var retired = await Retire(); await Send(retired);
                await Send(first); // delayed receipt after replacement + retirement
                var npcRetire = await Retire(); await Send(npcRetire);
                Probe.Check(admitted.Count == 0, "contract receiver retired both typed fixtures");
            }, ct);
            async Task<GoReceiptDisposition> ReceiveReceipt()
            {
                var frame = await Read(world, ct); Probe.Check(frame.Opcode == 0x7f02, "receipt envelope"); return peer.ApplyReceipt(frame.Body);
            }
            var first = bridge.Begin(player.Kind, player.Id, player.Body, 100, 100);
            await seen.Task.WaitAsync(ct);
            Probe.Check(peer.TryGetActor(player.Id, out var view) && view.Status == GoActorLeaseStatus.PendingBegin && view.Acknowledged == null, "real TCP arrival before delayed receipt is not Live");
            release.SetResult(); Probe.Check(await ReceiveReceipt() == GoReceiptDisposition.Accepted, "first TCP receipt");
            Probe.Check(peer.TryGetActor(player.Id, out view) && view.Status == GoActorLeaseStatus.Live, "Live after TCP receipt");
            bridge.Begin(npc.Kind, npc.Id, npc.Body, 100, 100); await ReceiveReceipt();
            var replacement = bridge.Replace(player.Kind, player.Id, player.Body, 150, -50);
            await ReceiveReceipt();
            Probe.Check(peer.TryGetActor(player.Id, out view) && view.Status == GoActorLeaseStatus.Live && view.Acknowledged!.Value.Token == replacement.Token && peer.OldRetirementCount == 1, "new TCP receipt before old retirement");
            await ReceiveReceipt();
            Probe.Check(peer.TryGetActor(player.Id, out view) && view.Acknowledged!.Value.Token == replacement.Token && peer.OldRetirementCount == 0, "old TCP retirement cannot erase replacement");
            bridge.Update(player.Kind, player.Id, -50, 100); await ReceiveReceipt();
            bridge.Retire(player.Kind, player.Id); await ReceiveReceipt();
            Probe.Check(await ReceiveReceipt() == GoReceiptDisposition.IgnoredStale && !peer.TryGetActor(player.Id, out _), "late old TCP admission cannot resurrect actor");
            bridge.Retire(npc.Kind, npc.Id); await ReceiveReceipt();
            await testReceiver.WaitAsync(ct); await session.FinishAsync();
            Probe.Check(peer.ActorCount == 0 && session.Calls == 7 && session.Chunks > session.Calls && receivedOpcodes.All(op => op != 8), "private send calls/chunks/no untagged8");
            return new
            {
                private_loopback_only = true, backend = "C# contract receiver test double, not Go actor runtime",
                World_ISession_SendPacket_void_calls = session.Calls, World_TCP_write_chunks = session.Chunks,
                receiver_opcodes = receivedOpcodes, matching_receipts = 7, ignored_stale_receipts = 1,
                delayed_receipt_pending_observed = true, replacement_new_ACK_before_old_ACK = true,
                coalesced_receipt_frames_in_one_write = 2, Player_Npc_fixtures_byte_exact = true,
                untagged_WZ8_emitted = 0, typed_receiver_final_live_count = admitted.Count,
                NetCoreServer_queue_internals_proved = false, Go_registry_or_World_readiness_proved = false
            };
        }
        finally { listener.Stop(); }
    }
}
