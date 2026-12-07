using System.Buffers.Binary;
using System.Net;
using System.Net.Sockets;
using System.Text.Json;
using System.Diagnostics;
using AAEmu.Commons.Network.Core;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Relay.GoActors;

static class Probe
{
    static int checks;
    static readonly GoActorEndpoint E = new(129, 7), E2 = new(129, 8);
    static byte[] Body = [];
    const uint Id = 1698;
    static void Check(bool yes, string why) { if (!yes) throw new Exception(why); Interlocked.Increment(ref checks); }
    static async Task Until(Func<bool> condition) { using var c = new CancellationTokenSource(3000); while (!condition()) await Task.Delay(5, c.Token); }
    static async Task Fault(Task task) { try { await task.WaitAsync(TimeSpan.FromSeconds(3)); } catch { Check(task.IsCompleted && !task.IsCompletedSuccessfully, "terminal failed task"); return; } throw new Exception("expected task failure"); }
    static byte[] Hello(GoActorEndpoint e) => GoActorProtocolWire.Frame(GoActorProtocolWire.HelloOpcode, GoActorProtocolWire.EncodeHello(new(1, e, 15, 0)));
    static byte[] Receipt(GoActorContext c, GoActorReceiptStatus status = GoActorReceiptStatus.Accepted) => GoActorProtocolWire.Frame(GoActorProtocolWire.ReceiptOpcode, GoActorProtocolWire.EncodeReceipt(new(c.Operation, c.Epoch, c.Token, c.Revision, c.ObjId, c.ActorKind, status, c.BodySha256)));
    static async Task<byte[]> Frame(NetworkStream stream)
    {
        using var timeout = new CancellationTokenSource(3000);
        byte[] prefix = new byte[2]; await stream.ReadExactlyAsync(prefix, timeout.Token);
        var n = BinaryPrimitives.ReadUInt16LittleEndian(prefix); byte[] rest = new byte[n]; await stream.ReadExactlyAsync(rest, timeout.Token); return rest;
    }
    static async Task<GoActorContext> Context(NetworkStream s) { var f = await Frame(s); Check(BinaryPrimitives.ReadUInt16LittleEndian(f) == GoActorProtocolWire.ContextOpcode, "context opcode"); return GoActorProtocolWire.ReadContext(f.AsSpan(2)); }
    static async Task Eof(TcpClient c)
    {
        try { using var timeout = new CancellationTokenSource(3000); var b = new byte[1]; Check(await c.GetStream().ReadAsync(b, timeout.Token) == 0, "early rejection EOF"); }
        catch (IOException) { Check(true, "rejected socket reset"); }
    }
    static async Task<TcpClient> Connect(int port) { var c = new TcpClient(); await c.ConnectAsync(IPAddress.Loopback, port); return c; }
    static GoPrivateActorOptions Options(int capacity = 4, int budget = 1048576) => new() { MaxConnections = capacity, LifetimeSendBytes = budget, HelloTimeout = TimeSpan.FromMilliseconds(800), ReceiptTimeout = TimeSpan.FromMilliseconds(500), DeadlinePoll = TimeSpan.FromMilliseconds(10) };
    static async Task<GoPrivateAssignment> Handshake(GoPrivateActorDirectory d, TcpClient c, GoActorEndpoint e, bool split = false)
    {
        var waiting = d.WaitForAssignmentAsync(e); var h = Hello(e); var s = c.GetStream();
        if (split) foreach (var b in h) await s.WriteAsync(new byte[] { b }); else await s.WriteAsync(h);
        var ack = await Frame(s); Check(BinaryPrimitives.ReadUInt16LittleEndian(ack) == GoActorProtocolWire.HelloOpcode, "ack opcode");
        var a = GoActorProtocolWire.ReadHello(ack.AsSpan(2)); var ticket = await waiting.WaitAsync(TimeSpan.FromSeconds(3));
        Check(a.Kind == 2 && a.Endpoint == e && a.Epoch == ticket.Epoch, "exact ready assignment"); return ticket;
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
        f = new(d, Options(), (session, batch) =>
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
        var rejectedD = new GoPrivateActorDirectory([E], 400); using (var bad = new GoPrivateActorFrontend(rejectedD, Options(), (_, _) => false))
        { var ready = rejectedD.WaitForAssignmentAsync(E); var a = new Fake(); bad.OnConnect(a); var h = Hello(E); bad.OnReceive(a, h, 0, h.Length); await Fault(ready); Check(bad.Summary.Connections == 0, "false SendAsync fails Hello/ready waiter"); }
        var goneD = new GoPrivateActorDirectory([E], 500); GoPrivateActorFrontend? gone = null;
        gone = new(goneD, Options(), (session, _) => { gone!.OnDisconnect(session); return true; });
        using (gone) { var ready = goneD.WaitForAssignmentAsync(E); var a = new Fake(); gone.OnConnect(a); var h = Hello(E); gone.OnReceive(a, h, 0, h.Length); await Fault(ready); var again = goneD.WaitForAssignmentAsync(E); gone.Stop(); await Fault(again); }
        var budgetD = new GoPrivateActorDirectory([E], 600); using (var budget = new GoPrivateActorFrontend(budgetD, Options(budget: 36), (_, _) => true))
        { var a = new Fake(); budget.OnConnect(a); var h = Hello(E); budget.OnReceive(a, h, 0, h.Length); var t = await budgetD.WaitForAssignmentAsync(E); try { budgetD.Begin(t, GoActorKind.Player, Id, Body, 100, 100); throw new Exception("TX budget accepted"); } catch (IOException) { Check(budget.Summary.Connections == 0, "TX budget closes uncertain owner"); } }
        // Race Stop against an applied receipt repeatedly: every returned Task,
        // not merely the pending counter, must become terminal.
        for (int i = 0; i < 100; i++)
        {
            var rd = new GoPrivateActorDirectory([E], 700); using var rf = new GoPrivateActorFrontend(rd, Options(), (_, _) => true); var a = new Fake(); rf.OnConnect(a); var h = Hello(E); rf.OnReceive(a, h, 0, h.Length); var t = await rd.WaitForAssignmentAsync(E);
            var operation = rd.Begin(t, GoActorKind.Player, Id, Body, 100, 100); var r = Receipt(operation.Context);
            await Task.WhenAll(Task.Run(() => rf.OnReceive(a, r, 0, r.Length)), Task.Run(rf.Stop));
            try { await operation.Completion.WaitAsync(TimeSpan.FromSeconds(3)); } catch (GoPrivateActorClosedException) { }
            Check(operation.Completion.IsCompleted && rf.Summary.PendingOperations == 0 && rd.Summary.LiveActors == 0, "Stop/receipt task cannot orphan");
        }
        var absolute = Options() with { HelloTimeout = TimeSpan.FromMilliseconds(30), ReceiptTimeout = TimeSpan.FromMilliseconds(30), DeadlinePoll = TimeSpan.FromSeconds(1) };
        var hd = new GoPrivateActorDirectory([E], 800); using (var hf = new GoPrivateActorFrontend(hd, absolute, (_, _) => true))
        { var a = new Fake(); hf.OnConnect(a); await Task.Delay(80); var h = Hello(E); hf.OnReceive(a, h, 0, h.Length); Check(!hd.TryGetReady(E, out _) && hf.Summary.Connections == 0, "Hello absolute deadline before poll"); }
        var pd = new GoPrivateActorDirectory([E], 900); using (var pf = new GoPrivateActorFrontend(pd, absolute, (_, _) => true))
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
        await ControlledTcp(); await DeadlinesAndCapacity(); await Seams(); await StopRaces();
        Console.WriteLine(JsonSerializer.Serialize(new { scope = "Commons.Server/Session real; controlled C# peer and explicit seams; no Go peer claim", checks, passed = true }));
    }
}
