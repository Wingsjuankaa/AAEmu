using System.Buffers.Binary;
using System.Net;
using System.Net.Sockets;
using AAEmu.World.Core.Relay.GoActors;

// Bounded test transport only. It never changes or manufactures a wire body.
sealed class LifecycleTcpProxy(int port, int destination) : IAsyncDisposable
{
    readonly TcpListener listener = new(IPAddress.Loopback, port);
    readonly CancellationTokenSource stop = new();
    readonly object gate = new();
    readonly List<object> frames = [];
    Task? run;
    TcpClient? client, server;
    (ushort Opcode, uint Id, ulong Token, ushort? Operation)? hold;
    TaskCompletionSource<bool>? held, release;
    static TaskCompletionSource<bool> New() => new(TaskCreationOptions.RunContinuationsAsynchronously);
    public object[] Frames { get { lock (gate) return frames.ToArray(); } }
    public void Start() { listener.Start(); run = Run(); }
    public Task Arm(ushort opcode, GoWorldDirectLifeHandle life, ushort? operation = null)
    {
        lock (gate)
        {
            if (hold != null || release != null) throw new InvalidOperationException("only one held ACK");
            hold = (opcode, life.ObjId, life.Token, operation); held = New(); release = New(); return held.Task;
        }
    }
    public void Release()
    {
        TaskCompletionSource<bool>? value; lock (gate) { hold = null; value = release; release = null; } value?.TrySetResult(true);
    }
    bool Matches(ushort opcode, ReadOnlySpan<byte> body)
    {
        if (hold is not { } expected || opcode != expected.Opcode) return false;
        int token, id;
        if (opcode == GoActorProtocolWire.ReceiptOpcode) { token = 24; id = 40; }
        else if (opcode == GoWorldThreatFactsProtocolWire.AckOpcode) { token = 88; id = 96; }
        else if (opcode == GoActorObservationProtocolWire.AckOpcode) { token = 56; id = 64; }
        else throw new IOException("unsupported held ACK opcode");
        return body.Length >= id + 4 && BinaryPrimitives.ReadUInt64LittleEndian(body[token..]) == expected.Token &&
            BinaryPrimitives.ReadUInt32LittleEndian(body[id..]) == expected.Id &&
            (expected.Operation == null || BinaryPrimitives.ReadUInt16LittleEndian(body[10..]) == expected.Operation);
    }
    async Task Run()
    {
        try
        {
            client = await listener.AcceptTcpClientAsync(stop.Token); client.NoDelay = true;
            server = new() { NoDelay = true }; await server.ConnectAsync(IPAddress.Loopback, destination, stop.Token);
            await Task.WhenAll(Pipe(client.GetStream(), server.GetStream(), false), Pipe(server.GetStream(), client.GetStream(), true));
        }
        catch (Exception e) when (e is IOException or SocketException or OperationCanceledException or ObjectDisposedException) { }
    }
    async Task Pipe(NetworkStream input, NetworkStream output, bool worldToGo)
    {
        while (!stop.IsCancellationRequested)
        {
            var prefix = new byte[2]; await input.ReadExactlyAsync(prefix, stop.Token); var n = BinaryPrimitives.ReadUInt16LittleEndian(prefix);
            if (n < 2 || n > 10000) throw new IOException("bounded lifecycle frame");
            var rest = new byte[n]; await input.ReadExactlyAsync(rest, stop.Token); var opcode = BinaryPrimitives.ReadUInt16LittleEndian(rest);
            var frame = new byte[n + 2]; prefix.CopyTo(frame, 0); rest.CopyTo(frame, 2); Task? wait = null;
            lock (gate)
            {
                if (frames.Count >= 1024) throw new IOException("lifecycle transcript budget");
                var holding = !worldToGo && Matches(opcode, rest.AsSpan(2));
                frames.Add(new { direction = worldToGo ? "world_to_go" : "go_to_world", opcode, hex = Convert.ToHexString(frame).ToLowerInvariant(), ACKHeld = holding });
                if (holding) { hold = null; held!.TrySetResult(true); wait = release!.Task; }
            }
            if (wait != null) await wait.WaitAsync(stop.Token);
            await output.WriteAsync(frame.AsMemory(0, 1), stop.Token); await output.WriteAsync(frame.AsMemory(1), stop.Token);
        }
    }
    public async ValueTask DisposeAsync()
    {
        Release(); stop.Cancel(); listener.Stop(); client?.Dispose(); server?.Dispose(); if (run != null) await run; stop.Dispose();
    }
}
