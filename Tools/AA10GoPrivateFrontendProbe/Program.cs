using System.Buffers.Binary;
using System.Net;
using System.Net.NetworkInformation;
using System.Net.Sockets;
using System.Text.Json;
using System.Diagnostics;
using System.Reflection;
using System.Runtime.ExceptionServices;
using System.Security.Cryptography;
using AAEmu.Commons.Network.Core;
using AAEmu.Game.Core.Network.Connections;
using AAEmu.Game.Core.Network.Game;
using AAEmu.Game.Core.Network.Stream;
using AAEmu.Game.Models;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Relay.GoActors;

static partial class Probe
{
    static int checks;
    static readonly GoActorEndpoint E = new(129, 7), E2 = new(129, 8);
    static byte[] Body = [];
    static readonly List<object> SendQueueEvidence = [];
    static readonly List<object> NativeBindEvidence = [];
    const uint Id = 1698;
    static void Check(bool yes, string why) { if (!yes) throw new Exception(why); Interlocked.Increment(ref checks); }
    static async Task Until(Func<bool> condition) { using var c = new CancellationTokenSource(3000); while (!condition()) await Task.Delay(5, c.Token); }
    static async Task Fault(Task task) { try { await task.WaitAsync(TimeSpan.FromSeconds(3)); } catch { Check(task.IsCompleted && !task.IsCompletedSuccessfully, "terminal failed task"); return; } throw new Exception("expected task failure"); }
    static byte[] Hello(GoActorEndpoint e) => GoActorProtocolWire.Frame(GoActorProtocolWire.HelloOpcode, GoActorProtocolWire.EncodeHello(new(1, e, 15, 0)));
    static byte[] Receipt(GoActorContext c, GoActorReceiptStatus status = GoActorReceiptStatus.Accepted) => GoActorProtocolWire.Frame(GoActorProtocolWire.ReceiptOpcode, GoActorProtocolWire.EncodeReceipt(new(c.Operation, c.Epoch, c.Token, c.Revision, c.ObjId, c.ActorKind, status, c.BodySha256)));
    static async Task<byte[]> Frame(NetworkStream stream, Action<byte[]>? observed = null)
    {
        using var timeout = new CancellationTokenSource(3000);
        byte[] prefix = new byte[2]; await stream.ReadExactlyAsync(prefix, timeout.Token);
        var n = BinaryPrimitives.ReadUInt16LittleEndian(prefix); byte[] rest = new byte[n]; await stream.ReadExactlyAsync(rest, timeout.Token);
        if (observed != null) { var full = new byte[n + 2]; prefix.CopyTo(full, 0); rest.CopyTo(full, 2); observed(full); }
        return rest;
    }
    static async Task<GoActorContext> Context(NetworkStream s, Action<byte[]>? observed = null) { var f = await Frame(s, observed); Check(BinaryPrimitives.ReadUInt16LittleEndian(f) == GoActorProtocolWire.ContextOpcode, "context opcode"); return GoActorProtocolWire.ReadContext(f.AsSpan(2)); }
    static async Task Eof(TcpClient c)
    {
        try { using var timeout = new CancellationTokenSource(3000); var b = new byte[1]; Check(await c.GetStream().ReadAsync(b, timeout.Token) == 0, "early rejection EOF"); }
        catch (IOException) { Check(true, "rejected socket reset"); }
    }
    static async Task<TcpClient> Connect(int port) { var c = new TcpClient(AddressFamily.InterNetwork) { NoDelay = true }; await c.ConnectAsync(IPAddress.Loopback, port); return c; }
    static GoPrivateActorOptions Options(int capacity = 4, int budget = 1048576) => new() { MaxConnections = capacity, LifetimeSendBytes = budget, HelloTimeout = TimeSpan.FromMilliseconds(800), ReceiptTimeout = TimeSpan.FromMilliseconds(500), DeadlinePoll = TimeSpan.FromMilliseconds(10) };
    static async Task<GoPrivateAssignment> Handshake(GoPrivateActorDirectory d, TcpClient c, GoActorEndpoint e, bool split = false, Action<byte[]>? observed = null)
    {
        var waiting = d.WaitForAssignmentAsync(e); var h = Hello(e); var s = c.GetStream();
        if (split) foreach (var b in h) await s.WriteAsync(new byte[] { b }); else await s.WriteAsync(h);
        var ack = await Frame(s, observed); Check(BinaryPrimitives.ReadUInt16LittleEndian(ack) == GoActorProtocolWire.HelloOpcode, "ack opcode");
        var a = GoActorProtocolWire.ReadHello(ack.AsSpan(2)); var ticket = await waiting.WaitAsync(TimeSpan.FromSeconds(3));
        Check(a.Kind == 2 && a.Endpoint == e && a.Epoch == ticket.Epoch, "exact ready assignment"); return ticket;
    }
    // Historical explicit send seams remain test-only. Referencing the actual
    // World assembly replaces duplicate source links, not production visibility.
    static GoPrivateActorFrontend Seam(GoPrivateActorDirectory directory, GoPrivateActorOptions options,
        Func<ISession, byte[], bool> send)
    {
        var ctor = typeof(GoPrivateActorFrontend).GetConstructor(BindingFlags.Instance | BindingFlags.NonPublic,
            null, [typeof(GoPrivateActorDirectory), typeof(GoPrivateActorOptions), typeof(Func<ISession, byte[], bool>)], null)
            ?? throw new MissingMethodException("exact historical frontend send-seam constructor");
        try { return (GoPrivateActorFrontend)ctor.Invoke([directory, options, send]); }
        catch (TargetInvocationException error) when (error.InnerException != null)
        { ExceptionDispatchInfo.Capture(error.InnerException).Throw(); throw; }
    }
    static async Task<Session> ExactTcpSession(GoPrivateActorNetwork network, TcpClient client)
    {
        var server = (Server)typeof(GoPrivateActorNetwork).GetField("_server", BindingFlags.Instance | BindingFlags.NonPublic)!
            .GetValue(network)!;
        Session? actual = null;
        await Until(() => {
            var matches = server.GetSessions().Where(s => s.RemoteEndPoint.Equals(client.Client.LocalEndPoint)).ToArray();
            if (matches.Length != 1) return false; actual = matches[0]; return true;
        });
        return actual!;
    }
    static async Task MinimumGameStreamBindControls()
    {
        var configuration = AppConfiguration.Instance;
        var priorGame = configuration.Network; var priorStream = configuration.StreamNetwork;
        var game = GameNetwork.Instance; var stream = StreamNetwork.Instance;
        Check(GameConnectionTable.Instance.GetConnections().Count == 0, "bind controls start without any Game clients");
        Exception? primary = null;
        try
        {
            foreach (var isGame in new[] { true, false })
            {
                var label = isGame ? "Game" : "Stream";
                var network = isGame ? (object)game : stream;
                var serverField = network.GetType().GetField("_server", BindingFlags.Instance | BindingFlags.NonPublic)
                    ?? throw new MissingFieldException(label, "_server");
                var busy = new TcpListener(IPAddress.Loopback, 0);
                try
                {
                    busy.Start(); var endpoint = (IPEndPoint)busy.LocalEndpoint; var port = checked((ushort)endpoint.Port);
                    if (isGame) configuration.Network = new() { Host = "127.0.0.1", Port = port };
                    else configuration.StreamNetwork = new() { Host = "127.0.0.1", Port = port };
                    var expected = label + " listener did not bind 127.0.0.1:" + port;
                    var rejected = false;
                    try { if (isGame) game.Start(); else stream.Start(); }
                    catch (IOException error) when (error.Message == expected) { rejected = true; }
                    Check(rejected && serverField.GetValue(network) == null && busy.Server.IsBound &&
                        ((IPEndPoint)busy.LocalEndpoint).Equals(endpoint) && GameConnectionTable.Instance.GetConnections().Count == 0,
                        label + " original Start rejects the real bind collision without publishing a server or touching the owning listener");
                    busy.Stop(); // Reuse precisely the released kernel port, without a new free-port race.
                    if (isGame) game.Start(); else stream.Start();
                    var actual = serverField.GetValue(network) as Server;
                    Check(actual is { IsStarted: true } && actual.Endpoint.Equals(endpoint) &&
                        IPGlobalProperties.GetIPGlobalProperties().GetActiveTcpListeners().Any(e => e.Equals(endpoint)) && actual.GetSessions().Count == 0 &&
                        GameConnectionTable.Instance.GetConnections().Count == 0,
                        label + " original retry really binds the same released loopback endpoint without accepting a Game client");
                    if (isGame) await game.StopAsync(CancellationToken.None); else stream.Stop();
                    Check(!actual!.IsStarted && GameConnectionTable.Instance.GetConnections().Count == 0,
                        label + " original stop joins the empty Game session set and stops its listener");
                    var rebound = new TcpListener(IPAddress.Loopback, port);
                    try
                    {
                        rebound.Start();
                        Check(rebound.Server.IsBound, label + " stopped listener releases its real kernel port");
                    }
                    finally { rebound.Stop(); }
                    NativeBindEvidence.Add(new { control = label + "-bind-collision-retry-stop", port, expected_exception = expected,
                        collision_rejected = rejected, server_null_after_failed_bind = true, busy_listener_preserved = true,
                        retry_real_endpoint_bound = true, original_stop_completed = true, kernel_port_rebound = true,
                        Game_clients_accepted = 0, SQL_World_or_login_called = false,
                        logging_scope = "real occupied-port SocketError expected; no logger interception or Ready inference" });
                }
                finally { busy.Stop(); }
            }
        }
        catch (Exception error) { primary = error; throw; }
        finally
        {
            var failures = new List<Exception>();
            try { await game.StopAsync(CancellationToken.None); } catch (Exception error) { failures.Add(error); }
            try { stream.Stop(); } catch (Exception error) { failures.Add(error); }
            configuration.Network = priorGame; configuration.StreamNetwork = priorStream;
            if (failures.Count != 0)
                throw new AggregateException("native bind control primary/cleanup failures", primary == null ? failures : failures.Prepend(primary));
        }
    }
    static async Task SendLifetimeControl(bool persistent)
    {
        var d = new GoPrivateActorDirectory([E], persistent ? 3000ul : 4000ul);
        var options = Options(1) with { PersistentSendQueue = persistent, ReceiptTimeout = TimeSpan.FromSeconds(3) };
        using var network = new GoPrivateActorNetwork(IPAddress.Loopback, persistent ? 38063 : 38064, d, options); network.Start();
        using var client = await Connect(persistent ? 38063 : 38064); var stream = client.GetStream();
        using var hash = IncrementalHash.CreateHash(HashAlgorithmName.SHA256);
        long bytesRead = 0;
        void Observe(byte[] frame) { bytesRead += frame.Length; hash.AppendData(frame); }
        var ticket = await Handshake(d, client, E, observed: Observe);
        var session = await ExactTcpSession(network, client); session.Socket.NoDelay = true;
        if (persistent) Check(session.OptionSendBufferLimit == GoPrivateActorOptions.PersistentBufferLimit, "persistent real Session configures the hard main-buffer cap");
        else Check(!options.PersistentSendQueue && options.LifetimeSendBytes == 1048576, "historical default lifetime cap remains one MiB");
        var begin = d.Begin(ticket, GoActorKind.Player, Id, Body, 100, 100);
        var context = await Context(stream, Observe); var snapshot = await Frame(stream, Observe);
        Check(context == begin.Context && snapshot.AsSpan(2).SequenceEqual(Body), "TX control retains the exact original fixture body");
        await stream.WriteAsync(Receipt(context)); var live = (await begin.Completion.WaitAsync(TimeSpan.FromSeconds(3))).Live!.Value;
        var rounds = 0; string? rejection = null;
        while (bytesRead <= 1048576 + 65536 && rounds < 4096)
        {
            GoPrivateActorReplacement replace;
            try { replace = d.Replace(ticket, GoActorKind.Player, Id, Body, 100, 100); }
            catch (IOException error) when (!persistent && error.Message == "private lifetime TX budget/closed")
            { rejection = error.Message; break; }
            var old = await Context(stream, Observe); var fresh = await Context(stream, Observe); snapshot = await Frame(stream, Observe);
            Check(old == replace.PreviousRetirement.Context && fresh == replace.Current.Context &&
                fresh.Token != old.Token && snapshot.AsSpan(2).SequenceEqual(Body), "TX bytes preserve exact contexts, new token and original snapshot");
            await stream.WriteAsync(GoActorProtocolWire.Batch(Receipt(old), Receipt(fresh)));
            await replace.PreviousRetirement.Completion.WaitAsync(TimeSpan.FromSeconds(3));
            live = (await replace.Current.Completion.WaitAsync(TimeSpan.FromSeconds(3))).Live!.Value; rounds++;
        }
        if (persistent)
        {
            await Until(() => session.BytesPending == 0 && session.BytesSending == 0);
            Check(bytesRead > 1048576 && rejection == null && d.IsLive(live) && d.TryGetReady(E, out var same) && same == ticket &&
                network.Frontend.Summary.Connections == 1 && session.IsConnected, "more than one MiB is actually received, acknowledged and drained without closing persistent transport");
            var retire = d.Retire(ticket, GoActorKind.Player, Id); context = await Context(stream, Observe);
            await stream.WriteAsync(Receipt(context)); Check((await retire.Completion.WaitAsync(TimeSpan.FromSeconds(3))).Retired, "persistent transfer ends with the exact acknowledged retirement");
        }
        else
        {
            Check(rejection != null && bytesRead <= 1048576 && bytesRead > 1048576 - 65536, "default lifetime rejection occurs at the original budget, not an idle/receipt timeout");
            await Until(() => network.Frontend.Summary.Connections == 0 && !d.TryGetReady(E, out _)); await Eof(client);
        }
        SendQueueEvidence.Add(new { control = persistent ? "persistent-drained-over-one-MiB" : "default-lifetime-one-MiB",
            persistent, received_full_frame_bytes = bytesRead, received_SHA256 = Convert.ToHexString(hash.GetHashAndReset()).ToLowerInvariant(),
            rounds, rejection, original_body_SHA256 = Convert.ToHexString(SHA256.HashData(Body)).ToLowerInvariant(),
            same_assignment = ticket, pending = session.BytesPending, sending = session.BytesSending,
            send_buffer_limit = session.OptionSendBufferLimit, frontend = network.Frontend.Summary,
            metrics_are_nonatomic_snapshots = true, socket_or_process_RAM_claimed = false, controlled_CSharp_peer_not_Go = true });
    }
    static async Task SaturatedPersistentQueue()
    {
        var d = new GoPrivateActorDirectory([E], 5000);
        var options = Options(1) with { PersistentSendQueue = true, ActorCapacity = 8192,
            ReceiptTimeout = TimeSpan.FromSeconds(10), DeadlinePoll = TimeSpan.FromSeconds(1) };
        using var network = new GoPrivateActorNetwork(IPAddress.Loopback, 38065, d, options); network.Start();
        using var client = new TcpClient(AddressFamily.InterNetwork) { NoDelay = true, ReceiveBufferSize = 1024 };
        await client.ConnectAsync(IPAddress.Loopback, 38065);
        var ticket = await Handshake(d, client, E); var session = await ExactTcpSession(network, client);
        session.Socket.SendBufferSize = 1024; session.Socket.NoDelay = true;
        var actualServerSendBuffer = session.Socket.SendBufferSize;
        Check(session.OptionSendBufferLimit == 524288, "slow real peer retains the exact persistent buffer cap");
        var operations = new List<Task>(); string? rejection = null; long largestPending = 0, largestSending = 0;
        for (uint i = 1; i <= 8192; i++)
        {
            largestPending = Math.Max(largestPending, session.BytesPending); largestSending = Math.Max(largestSending, session.BytesSending);
            var body = Body.ToArray(); body[0] = (byte)i; body[1] = (byte)(i >> 8); body[2] = (byte)(i >> 16);
            // Only this bounded transport-control fixture varies the body ID.
            // No Game Unit, Go actor engine or original World producer exists here.
            try { operations.Add(d.Begin(ticket, GoActorKind.Player, i, body, 100, 100).Completion); }
            catch (IOException error) when (error.Message is "private persistent TX pending queue budget" or "Session.SendAsync returned false")
            { rejection = error.Message; break; }
        }
        Check(rejection != null && largestPending + largestSending > 0 && operations.Count < 8192,
            "real non-reading peer reaches a queue/SendAsync cap, never actor capacity or receipt timeout");
        try { await Task.WhenAll(operations).WaitAsync(TimeSpan.FromSeconds(3)); }
        catch (GoPrivateActorClosedException) { }
        Check(operations.Count > 0 && operations.All(t => t.IsCompleted && !t.IsCompletedSuccessfully), "queue closure fails and joins every actually pending receipt");
        await Until(() => network.Frontend.Summary.Connections == 0 && !d.TryGetReady(E, out _));
        using var timeout = new CancellationTokenSource(3000);
        var buffer = new byte[8192]; long drainedAfterClose = 0;
        try
        {
            while (true)
            {
                var n = await client.GetStream().ReadAsync(buffer, timeout.Token); if (n == 0) break;
                drainedAfterClose += n; Check(drainedAfterClose <= 8 * 1024 * 1024, "closed slow-peer residual read bound");
            }
        }
        catch (IOException) { } // The production socket close may reset its unsent bytes.
        Check(network.Frontend.Summary.PendingOperations == 0 && d.Summary.LiveActors == 0, "saturated queue leaves no ready assignment, pending waiter or Live actor");
        SendQueueEvidence.Add(new { control = "persistent-real-slow-peer-queue-cap", rejection, pending_operations_failed = operations.Count,
            largest_pending_snapshot = largestPending, largest_sending_snapshot = largestSending,
            snapshots_not_an_atomic_sum = true, main_and_flush_each_hard_limit = 524288, logical_queue_bound_from_source = 1048576,
            drainedAfterClose, server_socket_send_buffer = actualServerSendBuffer,
            frontend = network.Frontend.Summary, directory = d.Summary, no_receipt_timeout_or_actor_capacity_accepted = true,
            no_send_seam = true, no_Game_or_Go_engine_admission = true, RSS_or_kernel_buffer_bound_claimed = false });
    }
    static async Task ControlledTcp()
    {
        var d = new GoPrivateActorDirectory([E, E2], 100);
        using var network = new GoPrivateActorNetwork(IPAddress.Loopback, 38060, d, Options()); network.Start();
        using var c = await Connect(38060); var t = await Handshake(d, c, E, true); var s = c.GetStream();
        Check(d.Summary.LiveActors == 0, "Hello is not Live");
        var begin = d.Begin(t, GoActorKind.Player, Id, Body, 100, 100); var ctx = await Context(s); var snapshot = await Frame(s);
        Check(ctx == begin.Context && snapshot.AsSpan(2).SequenceEqual(Body) && BinaryPrimitives.ReadUInt16LittleEndian(snapshot) == 7, "atomic context/full snapshot");
        Check(!begin.Completion.IsCompleted && !d.TryGetLive(E, Id, out _), "send true remains pending");
        var r = Receipt(ctx); await s.WriteAsync(r.AsMemory(0, 3)); await s.WriteAsync(r.AsMemory(3));
        var live = (await begin.Completion.WaitAsync(TimeSpan.FromSeconds(3))).Live!.Value; Check(d.IsLive(live), "receipt publishes Live");
        try { d.Update(t, GoActorKind.Player, Id, float.NaN, 100); throw new Exception("NaN accepted"); } catch (GoActorProtocolException) { Check(d.IsLive(live), "invalid presend restores Live"); }
        var update = d.Update(t, GoActorKind.Player, Id, 150, 100); ctx = await Context(s);
        Check(!d.IsLive(live) && ctx.Stats == GoActorStatContext.FromWorldGetters(150, 100), "update withdraws stale facts");
        await s.WriteAsync(Receipt(ctx)); live = (await update.Completion.WaitAsync(TimeSpan.FromSeconds(3))).Live!.Value;
        var replace = d.Replace(t, GoActorKind.Player, Id, Body, 100, 100); var old = await Context(s); var fresh = await Context(s); await Frame(s);
        Check(old.Operation == GoActorOperation.Retire && fresh.Token != old.Token && !d.IsLive(live), "replace tagged old/new batch");
        await s.WriteAsync(GoActorProtocolWire.Batch(Receipt(fresh), Receipt(old, GoActorReceiptStatus.Rejected)));
        var newest = (await replace.Current.Completion.WaitAsync(TimeSpan.FromSeconds(3))).Live!.Value; await Fault(replace.PreviousRetirement.Completion);
        Check(d.IsLive(newest), "old rejected retirement cannot revoke new token");
        await s.WriteAsync(Receipt(old)); await Task.Delay(20); Check(d.IsLive(newest), "stale old ACK harmless");
        using var duplicate = await Connect(38060); await duplicate.GetStream().WriteAsync(Hello(E)); await Eof(duplicate); Check(d.IsLive(newest), "duplicate assignment no takeover");
        using var c2 = await Connect(38060); var t2 = await Handshake(d, c2, E2); Check(t2.Epoch > t.Epoch && t2.ConnectionSerial != t.ConnectionSerial, "separate exact instance/serial");
        var retired = d.Retire(t, GoActorKind.Player, Id); ctx = await Context(s); await s.WriteAsync(Receipt(ctx)); Check((await retired.Completion.WaitAsync(TimeSpan.FromSeconds(3))).Retired && !d.TryGetLive(E, Id, out _), "retire publication removed");
        var pending = d.Begin(t, GoActorKind.Player, Id, Body, 100, 100); await Context(s); await Frame(s); c.Dispose(); await Fault(pending.Completion);
        await Until(() => !d.TryGetReady(E, out _)); Check(!d.IsLive(newest), "disconnect invalidates all tickets");
        var waiting = d.WaitForAssignmentAsync(E); network.Stop(); await Fault(waiting); Check(network.Frontend.Summary.Connections == 0 && d.Summary.Stopped, "Stop purges owners/waiters");
    }
    static async Task DeadlinesAndCapacity()
    {
        var d = new GoPrivateActorDirectory([E], 200); using var network = new GoPrivateActorNetwork(IPAddress.Loopback, 38061, d, Options(1)); network.Start();
        using var first = await Connect(38061); await Until(() => network.Frontend.Summary.Connections == 1);
        using var rejected = await Connect(38061); await Eof(rejected); Check(network.Frontend.Summary.Connections == 1, "early OnConnecting capacity rejection");
        await Eof(first); await Until(() => network.Frontend.Summary.Connections == 0);
        using var c = await Connect(38061); var t = await Handshake(d, c, E); var s = c.GetStream();
        var b = d.Begin(t, GoActorKind.Player, Id, Body, 100, 100); await Context(s); await Frame(s); await s.WriteAsync(Receipt(b.Context)); await b.Completion;
        var replacement = d.Replace(t, GoActorKind.Player, Id, Body, 100, 100); await Context(s); await Context(s); await Frame(s); await s.WriteAsync(Receipt(replacement.Current.Context));
        var live = (await replacement.Current.Completion.WaitAsync(TimeSpan.FromSeconds(3))).Live!.Value; await Fault(replacement.PreviousRetirement.Completion);
        Check(d.IsLive(live) && network.Frontend.Summary.Connections == 1, "old retirement timeout preserves current Live");
        var u = d.Update(t, GoActorKind.Player, Id, 150, 100); await Context(s); await Fault(u.Completion); await Eof(c); Check(!d.IsLive(live), "current receipt timeout closes owner");
    }
    sealed class Fake : ISession
    {
        public IPAddress Ip => IPAddress.Loopback; public uint SessionId => 42; public Socket Socket => null!;
        public void SendPacket(byte[] p) => throw new Exception("void send must not be used"); public void Close() { }
        public void AddAttribute(string n, object a) { } public object GetAttribute(string n) => null!; public void ClearAttribute(string n) { }
    }
    static async Task Seams()
    {
        var d = new GoPrivateActorDirectory([E, E2], 300); GoPrivateActorFrontend? f = null;
        f = Seam(d, Options(), (session, batch) =>
        {
            for (var at = 0; at < batch.Length;)
            {
                var n = BinaryPrimitives.ReadUInt16LittleEndian(batch.AsSpan(at)); var op = BinaryPrimitives.ReadUInt16LittleEndian(batch.AsSpan(at + 2));
                if (op == GoActorProtocolWire.ContextOpcode) { var c = GoActorProtocolWire.ReadContext(batch.AsSpan(at + 4, n - 2)); var r = Receipt(c); f!.OnReceive(session, r, 0, r.Length); }
                at += n + 2;
            }
            return true;
        });
        using (f)
        {
            var a = new Fake(); var b = new Fake(); f.OnConnect(a); f.OnConnect(b); var h = Hello(E); f.OnReceive(a, h, 0, h.Length); h = Hello(E2); f.OnReceive(b, h, 0, h.Length);
            var ta = await d.WaitForAssignmentAsync(E); var tb = await d.WaitForAssignmentAsync(E2); Check(ta.ConnectionSerial != tb.ConnectionSerial && f.Summary.Connections == 2, "SessionId collisions isolated by reference");
            var x = d.Begin(ta, GoActorKind.Player, Id, Body, 100, 100); Check((await x.Completion.WaitAsync(TimeSpan.FromSeconds(3))).Live.HasValue, "inline receipt queued before waiter registration");
        }
        var rejectedD = new GoPrivateActorDirectory([E], 400); using (var bad = Seam(rejectedD, Options(), (_, _) => false))
        { var ready = rejectedD.WaitForAssignmentAsync(E); var a = new Fake(); bad.OnConnect(a); var h = Hello(E); bad.OnReceive(a, h, 0, h.Length); await Fault(ready); Check(bad.Summary.Connections == 0, "false SendAsync fails Hello/ready waiter"); }
        var goneD = new GoPrivateActorDirectory([E], 500); GoPrivateActorFrontend? gone = null;
        gone = Seam(goneD, Options(), (session, _) => { gone!.OnDisconnect(session); return true; });
        using (gone) { var ready = goneD.WaitForAssignmentAsync(E); var a = new Fake(); gone.OnConnect(a); var h = Hello(E); gone.OnReceive(a, h, 0, h.Length); await Fault(ready); var again = goneD.WaitForAssignmentAsync(E); gone.Stop(); await Fault(again); }
        var budgetD = new GoPrivateActorDirectory([E], 600); using (var budget = Seam(budgetD, Options(budget: 36), (_, _) => true))
        { var a = new Fake(); budget.OnConnect(a); var h = Hello(E); budget.OnReceive(a, h, 0, h.Length); var t = await budgetD.WaitForAssignmentAsync(E); try { budgetD.Begin(t, GoActorKind.Player, Id, Body, 100, 100); throw new Exception("TX budget accepted"); } catch (IOException) { Check(budget.Summary.Connections == 0, "TX budget closes uncertain owner"); } }
        // Race Stop against an applied receipt repeatedly: every returned Task,
        // not merely the pending counter, must become terminal.
        for (int i = 0; i < 100; i++)
        {
            var rd = new GoPrivateActorDirectory([E], 700); using var rf = Seam(rd, Options(), (_, _) => true); var a = new Fake(); rf.OnConnect(a); var h = Hello(E); rf.OnReceive(a, h, 0, h.Length); var t = await rd.WaitForAssignmentAsync(E);
            var operation = rd.Begin(t, GoActorKind.Player, Id, Body, 100, 100); var r = Receipt(operation.Context);
            await Task.WhenAll(Task.Run(() => rf.OnReceive(a, r, 0, r.Length)), Task.Run(rf.Stop));
            try { await operation.Completion.WaitAsync(TimeSpan.FromSeconds(3)); } catch (GoPrivateActorClosedException) { }
            Check(operation.Completion.IsCompleted && rf.Summary.PendingOperations == 0 && rd.Summary.LiveActors == 0, "Stop/receipt task cannot orphan");
        }
        var absolute = Options() with { HelloTimeout = TimeSpan.FromMilliseconds(30), ReceiptTimeout = TimeSpan.FromMilliseconds(30), DeadlinePoll = TimeSpan.FromSeconds(1) };
        var hd = new GoPrivateActorDirectory([E], 800); using (var hf = Seam(hd, absolute, (_, _) => true))
        { var a = new Fake(); hf.OnConnect(a); await Task.Delay(80); var h = Hello(E); hf.OnReceive(a, h, 0, h.Length); Check(!hd.TryGetReady(E, out _) && hf.Summary.Connections == 0, "Hello absolute deadline before poll"); }
        var pd = new GoPrivateActorDirectory([E], 900); using (var pf = Seam(pd, absolute, (_, _) => true))
        { var a = new Fake(); pf.OnConnect(a); var h = Hello(E); pf.OnReceive(a, h, 0, h.Length); var t = await pd.WaitForAssignmentAsync(E); var op = pd.Begin(t, GoActorKind.Player, Id, Body, 100, 100); await Task.Delay(80); var r = Receipt(op.Context); pf.OnReceive(a, r, 0, r.Length); await Fault(op.Completion); Check(pd.Summary.LiveActors == 0 && pf.Summary.Connections == 0, "receipt absolute deadline before poll"); }
    }
    static async Task StopRaces()
    {
        for (int i = 0; i < 20; i++)
        {
            var d = new GoPrivateActorDirectory([E], 1000); using var n = new GoPrivateActorNetwork(IPAddress.Loopback, 38062, d, Options()); n.Start();
            using var c = new TcpClient(); await c.ConnectAsync(IPAddress.Loopback, 38062); await Until(() => n.Frontend.Summary.Connections == 1); n.Stop(); await Eof(c);
            Check(n.Frontend.Summary.Connections == 0 && d.Summary.Stopped, "Stop/OnConnect no escaped owner");
        }
    }
    static async Task GoWorker(string binary, string output, string npcFixture)
    {
        var d = new GoPrivateActorDirectory([E, E2], 2000); using var n = new GoPrivateActorNetwork(IPAddress.Loopback, 38060, d, Options() with { HelloTimeout = TimeSpan.FromSeconds(3), ReceiptTimeout = TimeSpan.FromSeconds(3) }); n.Start();
        var config = "/tmp/actors.json";
        File.WriteAllText(config, JsonSerializer.Serialize(new { profile = "go-private-actors-lab-v1", world_endpoint = "127.0.0.1:38060", handshake_timeout_ms = 2000, write_timeout_ms = 2000, read_timeout_ms = 10000,
            catalog = new { path = "/catalog.zgpack", sha256 = "62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485" },
            zones = new object[] { new { zone_id = 129, instance_id = 7, capacity = 8, expected_npc_spawns = new[] { new { spawner_id = 100200u, spawner_type = 9075u, template_id = 0xf0e1d2c3u, scale = 1.25f, x = -123.25f, y = 456.5f, z = 78.125f } } }, new { zone_id = 129, instance_id = 8, capacity = 8 } } }));
        using var p = new Process { StartInfo = new(binary) { RedirectStandardOutput = true, RedirectStandardError = true, UseShellExecute = false } };
        p.StartInfo.ArgumentList.Add("--lab-actor-config"); p.StartInfo.ArgumentList.Add(config); p.StartInfo.ArgumentList.Add("--run-seconds"); p.StartInfo.ArgumentList.Add("3");
        Check(p.Start(), "real production Go CLI started"); var stdout = p.StandardOutput.ReadToEndAsync(); var stderr = p.StandardError.ReadToEndAsync();
        var t = await d.WaitForAssignmentAsync(E).WaitAsync(TimeSpan.FromSeconds(3)); var t2 = await d.WaitForAssignmentAsync(E2).WaitAsync(TimeSpan.FromSeconds(3));
        var b = d.Begin(t, GoActorKind.Player, Id, Body, 100, 100); var first = (await b.Completion.WaitAsync(TimeSpan.FromSeconds(3))).Live!.Value;
        Check(d.IsLive(first), "actual Go receipt admitted Player");
        using var npcJson = JsonDocument.Parse(File.ReadAllText(npcFixture)); var getter = npcJson.RootElement.GetProperty("getter150"); var outgoing = getter.GetProperty("Out").GetSingle(); var incoming = getter.GetProperty("In").GetSingle();
        var u = d.Update(t, GoActorKind.Player, Id, outgoing, incoming); var updated = (await u.Completion.WaitAsync(TimeSpan.FromSeconds(3))).Live!.Value; Check(updated.Revision == 2 && !d.IsLive(first), "actual Go updates managed getter facts");
        var replace = d.Replace(t, GoActorKind.Player, Id, Body, 100, 100); await replace.PreviousRetirement.Completion.WaitAsync(TimeSpan.FromSeconds(3)); var next = (await replace.Current.Completion.WaitAsync(TimeSpan.FromSeconds(3))).Live!.Value; Check(next.Token != first.Token && d.IsLive(next), "actual Go ordered replacement");
        var other = d.Begin(t2, GoActorKind.Player, Id, Body, 100, 100); Check((await other.Completion.WaitAsync(TimeSpan.FromSeconds(3))).Live!.Value.Assignment.Endpoint == E2, "same ObjID separate instance");
        var npcSource = npcJson.RootElement.GetProperty("npc"); var npcBody = Convert.FromHexString(npcSource.GetProperty("body_hex").GetString()!);
        var npc = d.Begin(t, GoActorKind.Npc, 0x112233, npcBody, npcSource.GetProperty("Out").GetSingle(), npcSource.GetProperty("In").GetSingle()); var npcLive = (await npc.Completion.WaitAsync(TimeSpan.FromSeconds(3))).Live!.Value;
        Check(d.IsLive(npcLive) && npcLive.Kind == GoActorKind.Npc, "actual Go NPC pool accepts original managed body");
        var npcUpdated = await d.Update(t, GoActorKind.Npc, 0x112233, outgoing, incoming).Completion.WaitAsync(TimeSpan.FromSeconds(3)); Check(npcUpdated.Live!.Value.Revision == 2 && !d.IsLive(npcLive), "actual Go NPC getter update");
        await d.Retire(t, GoActorKind.Npc, 0x112233).Completion.WaitAsync(TimeSpan.FromSeconds(3)); Check(!d.IsLive(npcLive), "actual Go NPC tagged retirement");
        await d.Retire(t, GoActorKind.Player, Id).Completion.WaitAsync(TimeSpan.FromSeconds(3)); Check(!d.TryGetLive(E, Id, out _) && d.TryGetLive(E2, Id, out _), "actual tagged retirement isolated");
        await p.WaitForExitAsync().WaitAsync(TimeSpan.FromSeconds(8)); var lines = await stdout; File.WriteAllText(Path.Combine(output, "go-events.jsonl"), lines); File.WriteAllText(Path.Combine(output, "go-stderr.log"), await stderr);
        Check(p.ExitCode == 0, "worker deadline clean exit"); await Until(() => d.Summary.LiveActors == 0 && n.Frontend.Summary.Connections == 0);
        Check(!d.IsLive(next) && !d.TryGetReady(E2, out _), "worker disconnect revokes directory");
        Console.WriteLine(JsonSerializer.Serialize(new { scope = "production zoneworker Go client to new C# Commons server", passed = true, checks, worker_exit = p.ExitCode }));
    }
    public static async Task Main(string[] args)
    {
        var fixture = JsonDocument.Parse(File.ReadAllText(args[0])); Body = Convert.FromHexString(fixture.RootElement.GetProperty("fixtures")[0].GetProperty("body_hex").GetString()!);
        if (args.Length > 1) { await GoWorker(args[1], args[2], args[3]); return; }
        await AimReadControls(Path.Combine(Path.GetDirectoryName(args[0])!, "scene-aim-pair-lab.json"));
        await LevelReadControls(Path.Combine(Path.GetDirectoryName(args[0])!, "scene-level-pair-lab.json"));
        await MinimumGameStreamBindControls();
        await ControlledTcp(); await DeadlinesAndCapacity(); await Seams(); await StopRaces();
        await SendLifetimeControl(true); await SendLifetimeControl(false); await SaturatedPersistentQueue();
        Console.WriteLine(JsonSerializer.Serialize(new { scope = "Commons.Server/Session real; controlled C# peer and explicit seams; no Go peer claim", checks, passed = true, send_queue_controls = SendQueueEvidence, native_bind_controls = NativeBindEvidence }));
    }
}
