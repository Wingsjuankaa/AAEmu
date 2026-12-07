using System.Buffers.Binary;
using System.Net;
using System.Net.Sockets;
using AAEmu.World.Core.Relay.GoActors;

// Test transport only: observes canonical bytes, holds one ACK and replays one
// exact request. It neither synthesizes a state nor alters a Game/Go payload.
sealed class ObservationTcpProxy(int port, int destination) : IAsyncDisposable
{
    readonly TcpListener listener = new(IPAddress.Loopback, port);
    readonly CancellationTokenSource stop = new();
    readonly object gate = new();
    Task? run;
    TcpClient? incoming, outgoing;
    bool duplicate, hold;
    uint heldActor;
    TaskCompletionSource<bool>? held, release;
    readonly List<object> frames = [];
    public object[] Frames { get { lock (gate) return frames.ToArray(); } }
    public void Start() { listener.Start(); run = Run(); }
    public void DuplicateNext() { lock (gate) duplicate = true; }
    public Task HoldNextAck(uint actorId) { lock (gate) { hold = true; heldActor = actorId; held = New(); release = New(); return held.Task; } }
    static TaskCompletionSource<bool> New() => new(TaskCreationOptions.RunContinuationsAsynchronously);
    public void Release() { TaskCompletionSource<bool>? value; lock (gate) { hold = false; value = release; release = null; } value?.TrySetResult(true); }
    async Task Run()
    {
        try
        {
            incoming = await listener.AcceptTcpClientAsync(stop.Token); incoming.NoDelay = true;
            outgoing = new() { NoDelay = true }; await outgoing.ConnectAsync(IPAddress.Loopback, destination, stop.Token);
            await Task.WhenAll(Pipe(incoming.GetStream(), outgoing.GetStream(), false), Pipe(outgoing.GetStream(), incoming.GetStream(), true));
        }
        catch (Exception e) when (e is IOException or SocketException or OperationCanceledException or ObjectDisposedException) { }
    }
    async Task Pipe(NetworkStream source, NetworkStream target, bool worldToGo)
    {
        while (!stop.IsCancellationRequested)
        {
            var prefix = new byte[2]; await source.ReadExactlyAsync(prefix, stop.Token);
            var size = BinaryPrimitives.ReadUInt16LittleEndian(prefix); if (size < 2 || size > 10000) throw new IOException("proxy bounded frame");
            var suffix = new byte[size]; await source.ReadExactlyAsync(suffix, stop.Token);
            var opcode = BinaryPrimitives.ReadUInt16LittleEndian(suffix);
            var frame = new byte[size + 2]; prefix.CopyTo(frame, 0); suffix.CopyTo(frame, 2);
            bool repeat = false; Task? wait = null;
            lock (gate)
            {
                if (frames.Count >= 256) throw new IOException("proxy capture budget");
                if (worldToGo && opcode == GoActorObservationProtocolWire.ObservationOpcode && duplicate) { duplicate = false; repeat = true; }
                frames.Add(new { direction = worldToGo ? "world_to_go" : "go_to_world", opcode, hex = Convert.ToHexString(frame).ToLowerInvariant(), exact_replay_follows = repeat });
                if (!worldToGo && opcode == GoActorObservationProtocolWire.AckOpcode && hold && size == GoActorObservationProtocolWire.AckBytes + 2 &&
                    BinaryPrimitives.ReadUInt32LittleEndian(suffix.AsSpan(2 + 64, 4)) == heldActor)
                {
                    hold = false; held!.TrySetResult(true); wait = release!.Task;
                }
            }
            if (wait != null) await wait.WaitAsync(stop.Token);
            // Real TCP fragmentation; the receiver must reassemble one frame.
            await target.WriteAsync(frame.AsMemory(0, 1), stop.Token); await target.WriteAsync(frame.AsMemory(1), stop.Token);
            if (repeat) await target.WriteAsync(frame, stop.Token);
        }
    }
    public async ValueTask DisposeAsync()
    {
        Release(); stop.Cancel(); listener.Stop(); incoming?.Dispose(); outgoing?.Dispose(); if (run != null) await run; stop.Dispose();
    }
}
