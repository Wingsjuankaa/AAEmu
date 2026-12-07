// H5/H6 observation proxy derived from the accepted66 helper. Earlier proof
// sources remain archived; only the explicit H6 lab asks for larger counts.
using System.Buffers.Binary;
using System.Net;
using System.Net.Sockets;
using AAEmu.Commons.Network;
using AAEmu.World.Core.Packets.Zw;
using AAEmu.World.Core.Relay.GoActors;

// Observation/ordering only. Join/Hello ORIGINAL decoders label each stream;
// the local serial is observational, never connection-order authorization.
sealed class ActionsTcpProxy(int listenPort, int destinationPort, string channel, int maxFrames = 2048) : IAsyncDisposable
{
    internal readonly record struct CapturedFrame(long Sequence, long GlobalObservationSequence,
        long ConnectionSerial, string Channel, string Direction, int? ObservedZoneId, uint? ObservedInstanceId,
        ushort Opcode, string Hex, bool Held, bool Deferred, bool Injected, string InjectionReason);
    sealed class Pair(long serial, TcpClient go)
    {
        internal readonly long Serial = serial;
        internal readonly TcpClient Go = go;
        internal TcpClient? World;
        internal GoActorEndpoint? Scope;
        internal readonly CancellationTokenSource Stop = new();
        internal readonly SemaphoreSlim ToWorld = new(1), ToGo = new(1);
        internal Task? Run;
        internal bool Closed;
        internal void Close() { Stop.Cancel(); Go.Dispose(); World?.Dispose(); }
    }
    readonly TcpListener listener = new(IPAddress.Loopback, listenPort);
    readonly int frameLimit = maxFrames is > 0 and <= 16384 ? maxFrames : throw new ArgumentOutOfRangeException(nameof(maxFrames));
    readonly CancellationTokenSource stop = new();
    readonly object gate = new();
    readonly List<CapturedFrame> frames = [];
    readonly List<Pair> pairs = [];
    Task? accept;
    (string Direction, ushort Opcode, GoActorEndpoint Scope)? hold;
    TaskCompletionSource<bool>? held, release;
    bool deferHold;
    (Pair Pair, string Direction, byte[] Frame)? deferred;
    static readonly Task DeferredMarker = Task.FromResult(73);
    long bytes;
    static long globalObservationSequence;
    static TaskCompletionSource<bool> NewSignal() => new(TaskCreationOptions.RunContinuationsAsynchronously);
    internal CapturedFrame[] Frames { get { lock (gate) return frames.ToArray(); } }
    internal void Start() { listener.Start(); accept = Accept(); }
    internal Task Arm(string direction, ushort opcode, GoActorEndpoint scope) => ArmCore(direction, opcode, scope, false);
    Task ArmCore(string direction, ushort opcode, GoActorEndpoint scope, bool defer)
    {
        if (direction is not ("world_to_go" or "go_to_world")) throw new ArgumentOutOfRangeException(nameof(direction));
        lock (gate)
        {
            if (stop.IsCancellationRequested || hold != null || release != null) throw new InvalidOperationException("one held frame per channel");
            hold = (direction, opcode, scope); deferHold = defer; held = NewSignal(); release = NewSignal(); return held.Task;
        }
    }
    // Deliberate bounded reordering seam: retain ONE request, but continue
    // forwarding subsequent frames so H4 ACKs/RETIRE can make progress.
    internal Task ArmDeferred(string direction, ushort opcode, GoActorEndpoint scope)
    {
        return ArmCore(direction, opcode, scope, true);
    }
    internal async Task ReleaseDeferredAsync()
    {
        (Pair Pair, string Direction, byte[] Frame) value;
        TaskCompletionSource<bool>? signal;
        lock (gate)
        {
            value = deferred ?? throw new InvalidOperationException("no deferred frame");
            deferred = null; hold = null; deferHold = false; signal = release; release = null;
        }
        signal?.TrySetResult(true);
        var output = value.Direction == "go_to_world" ? value.Pair.World!.GetStream() : value.Pair.Go.GetStream();
        var writer = value.Direction == "go_to_world" ? value.Pair.ToWorld : value.Pair.ToGo;
        await Write(output, writer, value.Frame, value.Pair.Stop.Token);
    }
    internal void Release()
    {
        TaskCompletionSource<bool>? signal;
        lock (gate) { hold = null; deferred = null; deferHold = false; signal = release; release = null; }
        signal?.TrySetResult(true);
    }
    Pair ExactPair(GoActorEndpoint scope)
    {
        lock (gate)
        {
            var matching = pairs.Where(p => !p.Closed && p.Scope == scope).ToArray();
            if (matching.Length != 1) throw new InvalidOperationException("proxy requires one exact live handshake scope");
            return matching[0];
        }
    }
    internal void BreakLink(GoActorEndpoint scope) => ExactPair(scope).Close();
    // Explicit negative input only; never manufacture receipts or attribute
    // injected packets to production Go or an original gameplay effect.
    internal async Task InjectToWorld(GoActorEndpoint scope, byte[] fullFrame, string reason)
    {
        if (fullFrame.Length < 4 || BinaryPrimitives.ReadUInt16LittleEndian(fullFrame) != fullFrame.Length - 2 || fullFrame.Length > 16386)
            throw new ArgumentException("negative frame shape");
        var p = ExactPair(scope);
        _ = Capture(p, "go_to_world", BinaryPrimitives.ReadUInt16LittleEndian(fullFrame.AsSpan(2)), fullFrame, true, reason);
        await Write(p.World!.GetStream(), p.ToWorld, fullFrame, p.Stop.Token);
    }
    async Task Accept()
    {
        try
        {
            while (!stop.IsCancellationRequested)
            {
                var go = await listener.AcceptTcpClientAsync(stop.Token); go.NoDelay = true;
                Pair p;
                lock (gate)
                {
                    if (pairs.Count >= 16 || pairs.Count(v => !v.Closed) >= 2) { go.Dispose(); throw new IOException("proxy connection budget"); }
                    p = new(pairs.Count + 1, go); pairs.Add(p);
                }
                p.Run = Run(p);
            }
        }
        catch (Exception e) when (e is IOException or SocketException or OperationCanceledException or ObjectDisposedException) { }
    }
    async Task Run(Pair p)
    {
        try
        {
            p.World = new() { NoDelay = true }; await p.World.ConnectAsync(IPAddress.Loopback, destinationPort, p.Stop.Token);
            var a = Pipe(p, p.Go.GetStream(), p.World.GetStream(), p.ToWorld, "go_to_world");
            var b = Pipe(p, p.World.GetStream(), p.Go.GetStream(), p.ToGo, "world_to_go");
            await Task.WhenAny(a, b); p.Close(); await Task.WhenAll(a, b);
        }
        catch (Exception e) when (e is IOException or SocketException or OperationCanceledException or ObjectDisposedException)
        {
            TaskCompletionSource<bool>? signal = null;
            lock (gate) { if (hold is { } target && p.Scope == target.Scope) signal = held; }
            signal?.TrySetException(e);
        }
        finally { p.Close(); lock (gate) p.Closed = true; }
    }
    void ObserveHandshake(Pair p, string direction, ushort opcode, byte[] rest)
    {
        if (direction != "go_to_world" || p.Scope != null) return;
        GoActorEndpoint scope;
        if (channel == "normal" && opcode == ZwOpcodes.Join)
        {
            var body = new PacketStream(); body.Replace(rest, 2, rest.Length - 2);
            var join = ZWJoinPacket.Read(body); scope = new(join.Id, join.InstanceId);
        }
        else if (channel == "actor" && opcode == GoActorProtocolWire.HelloOpcode)
        {
            var hello = rest.AsSpan(2);
            scope = hello.Length >= 8 && hello[..8].SequenceEqual("AA10GOH6"u8)
                ? GoSceneActionProtocolWire.ReadHello(hello).Endpoint
                : GoZoneActionProtocolWire.ReadHello(hello).Endpoint;
        }
        else return;
        lock (gate) p.Scope = scope;
    }
    Task? Capture(Pair p, string direction, ushort opcode, byte[] frame, bool injected, string reason)
    {
        lock (gate)
        {
            if (frames.Count >= frameLimit || bytes + frame.Length > 4 * 1024 * 1024) throw new IOException("fixture transcript budget");
            bytes += frame.Length;
            var holding = !injected && hold is { } target && target.Direction == direction && target.Opcode == opcode && p.Scope == target.Scope;
            frames.Add(new(frames.Count + 1, Interlocked.Increment(ref globalObservationSequence), p.Serial,
                channel, direction, p.Scope?.ZoneId, p.Scope?.InstanceId, opcode, Convert.ToHexString(frame).ToLowerInvariant(), holding,
                holding && deferHold, injected, reason));
            if (!holding) return null;
            hold = null; held!.TrySetResult(true);
            if (deferHold) { deferHold = false; deferred = (p, direction, frame); return DeferredMarker; }
            return release!.Task;
        }
    }
    async Task Pipe(Pair p, NetworkStream input, NetworkStream output, SemaphoreSlim writer, string direction)
    {
        while (!p.Stop.IsCancellationRequested)
        {
            var prefix = new byte[2]; await input.ReadExactlyAsync(prefix, p.Stop.Token);
            var length = BinaryPrimitives.ReadUInt16LittleEndian(prefix);
            if (length is < 2 or > 16384) throw new IOException("fixture frame budget");
            var rest = new byte[length]; await input.ReadExactlyAsync(rest, p.Stop.Token);
            var opcode = BinaryPrimitives.ReadUInt16LittleEndian(rest); ObserveHandshake(p, direction, opcode, rest);
            var frame = new byte[length + 2]; prefix.CopyTo(frame, 0); rest.CopyTo(frame, 2);
            var waiting = Capture(p, direction, opcode, frame, false, "");
            if (ReferenceEquals(waiting, DeferredMarker)) continue;
            if (waiting != null) await waiting.WaitAsync(p.Stop.Token);
            await Write(output, writer, frame, p.Stop.Token);
        }
    }
    static async Task Write(NetworkStream output, SemaphoreSlim writer, byte[] frame, CancellationToken token)
    {
        await writer.WaitAsync(token);
        try { await output.WriteAsync(frame.AsMemory(0, 1), token); await output.WriteAsync(frame.AsMemory(1), token); }
        finally { writer.Release(); }
    }
    public async ValueTask DisposeAsync()
    {
        Release(); stop.Cancel(); listener.Stop();
        Pair[] copy; lock (gate) copy = pairs.ToArray(); foreach (var p in copy) p.Close();
        if (accept != null) await accept;
        lock (gate) copy = pairs.ToArray(); foreach (var p in copy) p.Close();
        await Task.WhenAll(copy.Select(p => p.Run ?? Task.CompletedTask));
        foreach (var p in copy) { p.Stop.Dispose(); p.ToGo.Dispose(); p.ToWorld.Dispose(); }
        stop.Dispose();
    }
}
