using System.Buffers.Binary;
using System.Collections.Concurrent;
using System.Net;
using System.Net.Sockets;
using System.Security.Cryptography;
using AAEmu.World.Core.Relay.GoActors;

// Private loopback transport observer. The production Go worker remains the
// receiver and produces every ACK; this proxy never fabricates an acceptance.
sealed class MirrorTcpProxy : IAsyncDisposable
{
    readonly TcpListener listener;
    readonly int worldPort;
    readonly CancellationTokenSource stop = new();
    readonly object gate = new();
    TcpClient? go, world;
    Task? run;
    bool holdNext;
    TaskCompletionSource<bool>? held, release;
    int duplicateNext;
    public readonly ConcurrentQueue<object> Frames = new();
    public readonly ConcurrentQueue<GoWorldThreatSnapshot> Snapshots = new();
    public readonly ConcurrentQueue<GoWorldThreatAck> Acks = new();
    public MirrorTcpProxy(int port, int worldPort) { listener = new(IPAddress.Loopback, port); this.worldPort = worldPort; }
    public void Start() { listener.Start(); run = Run(); }
    public Task ArmHold()
    {
        lock (gate)
        {
            if (held != null) throw new Exception("one ACK hold at a time");
            holdNext = true; held = new(TaskCreationOptions.RunContinuationsAsynchronously); release = new(TaskCreationOptions.RunContinuationsAsynchronously); return held.Task;
        }
    }
    public void Release() { lock (gate) { holdNext = false; release?.TrySetResult(true); held = null; release = null; } }
    public void DuplicateNextSnapshot() => Interlocked.Exchange(ref duplicateNext, 1);
    async Task Run()
    {
        try
        {
            go = await listener.AcceptTcpClientAsync(stop.Token); go.NoDelay = true;
            world = new() { NoDelay = true }; await world.ConnectAsync(IPAddress.Loopback, worldPort, stop.Token);
            await Task.WhenAll(Forward(world.GetStream(), go.GetStream(), false), Forward(go.GetStream(), world.GetStream(), true));
        }
        catch (Exception e) when (e is IOException or SocketException or OperationCanceledException or ObjectDisposedException) { }
        finally { go?.Dispose(); world?.Dispose(); }
    }
    async Task Forward(NetworkStream source, NetworkStream target, bool fromGo)
    {
        try
        {
            while (!stop.IsCancellationRequested)
            {
                var prefix = new byte[2]; await source.ReadExactlyAsync(prefix, stop.Token);
                var size = BinaryPrimitives.ReadUInt16LittleEndian(prefix); if (size < 2) throw new IOException("proxy frame size");
                var frame = new byte[size + 2]; prefix.CopyTo(frame, 0); await source.ReadExactlyAsync(frame.AsMemory(2), stop.Token);
                var op = BinaryPrimitives.ReadUInt16LittleEndian(frame.AsSpan(2));
                if (Frames.Count >= 256) throw new IOException("proxy proof frame budget");
                Frames.Enqueue(new { fromGo, opcode = op, bytes = frame.Length, sha256 = Convert.ToHexString(SHA256.HashData(frame)).ToLowerInvariant() });
                if (!fromGo && op == GoWorldThreatFactsProtocolWire.SnapshotOpcode)
                    Snapshots.Enqueue(GoWorldThreatFactsProtocolWire.DecodeWorldThreatSnapshot(frame.AsSpan(4)));
                Task? pause = null;
                if (fromGo && op == GoWorldThreatFactsProtocolWire.AckOpcode)
                {
                    Acks.Enqueue(GoWorldThreatFactsProtocolWire.DecodeWorldThreatAck(frame.AsSpan(4)));
                    lock (gate)
                    {
                        if (holdNext) { holdNext = false; pause = release!.Task; held!.TrySetResult(true); }
                    }
                }
                if (pause != null) await pause.WaitAsync(stop.Token);
                await target.WriteAsync(frame.AsMemory(0, 1), stop.Token); await target.WriteAsync(frame.AsMemory(1), stop.Token);
                if (!fromGo && op == GoWorldThreatFactsProtocolWire.SnapshotOpcode && Interlocked.Exchange(ref duplicateNext, 0) != 0)
                    await target.WriteAsync(frame, stop.Token); // Exact original bytes/sequence; real Go replay path.
            }
        }
        catch (Exception e) when (e is IOException or SocketException or OperationCanceledException or ObjectDisposedException) { go?.Dispose(); world?.Dispose(); }
    }
    public async ValueTask DisposeAsync()
    {
        stop.Cancel(); listener.Stop(); go?.Dispose(); world?.Dispose(); if (run != null) await run; stop.Dispose();
    }
}
