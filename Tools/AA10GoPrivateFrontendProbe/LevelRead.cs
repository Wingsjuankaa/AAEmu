using System.Buffers.Binary;
using System.Net;
using System.Net.Sockets;
using System.Reflection;
using System.Text.Json;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Relay.GoActors;

static partial class Probe
{
    static void BadLevel(Action call)
    {
        try { call(); } catch (GoActorProtocolException) { Check(true, "Level malformed value rejected"); return; }
        throw new Exception("malformed Level value accepted");
    }
    static IDisposable LevelHandler(GoPrivateActorDirectory d, GoPrivateAssignment assignment,
        Func<GoActorLevelPairRequestLab, Task<GoActorLevelPairResponseLab>> handler) =>
        (IDisposable)typeof(GoPrivateActorDirectory).GetMethod("RegisterLevelReadHandler", BindingFlags.NonPublic | BindingFlags.Instance)!
            .Invoke(d, [assignment, handler])!;
    static async Task LevelReadControls(string goldenPath)
    {
        // This existing probe uses an explicit handler seam to prove the actual
        // Commons TCP transport. It does not cllevel a World actor/level capture.
        using var json = JsonDocument.Parse(File.ReadAllText(goldenPath));
        var qraw = Convert.FromHexString(json.RootElement.GetProperty("request_hex").GetString()!);
        var araw = Convert.FromHexString(json.RootElement.GetProperty("available_hex").GetString()!);
        var uraw = Convert.FromHexString(json.RootElement.GetProperty("unavailable_hex").GetString()!);
        var q = GoActorLevelProtocolWireLab.DecodeRequest(qraw);
        var a = GoActorLevelProtocolWireLab.DecodeResponse(araw);
        var u = GoActorLevelProtocolWireLab.DecodeResponse(uraw);
        Check(qraw.SequenceEqual(GoActorLevelProtocolWireLab.EncodeRequest(q)) &&
            araw.SequenceEqual(GoActorLevelProtocolWireLab.EncodeResponse(a)) && uraw.SequenceEqual(GoActorLevelProtocolWireLab.EncodeResponse(u)),
            "independent Python golden Level bytes round trip");
        Check(a.Request == q && u.Request == q && a.Available && !u.Available && u.Value == default,
            "Level explicit available/unavailable arms");
        foreach (var offset in new[] { 0, 8, 10, 12, 93, 141 })
        {
            var bad = (byte[])qraw.Clone(); bad[offset] ^= 1; BadLevel(() => GoActorLevelProtocolWireLab.DecodeRequest(bad));
        }
        BadLevel(() => GoActorLevelProtocolWireLab.DecodeRequest(qraw[..^1]));
        BadLevel(() => GoActorLevelProtocolWireLab.DecodeRequest([.. qraw, 0]));
        foreach (var offset in new[] { 10, 224, 256, 257, 258, 259, 263 })
        {
            var bad = (byte[])araw.Clone(); bad[offset] ^= 0xff; BadLevel(() => GoActorLevelProtocolWireLab.DecodeResponse(bad));
        }
        var zeroHash = (byte[])araw.Clone(); Array.Clear(zeroHash, 224, 32); BadLevel(() => GoActorLevelProtocolWireLab.DecodeResponse(zeroHash));
        var leaked = (byte[])uraw.Clone(); leaked[256] = 1; BadLevel(() => GoActorLevelProtocolWireLab.DecodeResponse(leaked));
        var options = Options() with { ActionTimeout = TimeSpan.FromMilliseconds(250) };
        GoActorLevelPairRequestLab Assigned(GoPrivateAssignment assignment) => new(q.Pair with
        {
            Sequence = 1, Ticket = q.Pair.Ticket with { OwnerZoneId = (uint)E.ZoneId, SpatialZoneId = (uint)E.ZoneId,
                NormalInstanceId = E.InstanceId, ActorInstanceId = E.InstanceId, RuntimeWorldId = E.InstanceId,
                TransformInstanceId = E.InstanceId, WorldSpawnRouteInstanceId = E.InstanceId, ActorEpoch = assignment.Epoch }
        });
        GoActorLevelPairResponseLab Reply(GoActorLevelPairRequestLab request, bool available) => new(request,
            GoActorDigest.Hash(GoActorLevelProtocolWireLab.EncodeRequest(request)), available,
            available ? a.Value : default);
        async Task Send(NetworkStream stream, GoActorLevelPairRequestLab request) =>
            await stream.WriteAsync(GoActorProtocolWire.Frame(GoActorLevelProtocolWireLab.RequestOpcode, GoActorLevelProtocolWireLab.EncodeRequest(request)));
        {
            var d = new GoPrivateActorDirectory([E], 3100, GoActorProfile.SceneV6);
            using var network = new GoPrivateActorNetwork(IPAddress.Loopback, 38063, d, options); network.Start();
            using var c = await Connect(38063); var assignment = await AimHandshake(d, c); var request = Assigned(assignment);
            var calls = 0; var delayed = new TaskCompletionSource<GoActorLevelPairResponseLab>(TaskCreationOptions.RunContinuationsAsynchronously);
            using var registration = LevelHandler(d, assignment, r => { Interlocked.Increment(ref calls); return r.Pair.Sequence == 1 ? delayed.Task : Task.FromResult(Reply(r, false)); });
            var frame = GoActorProtocolWire.Frame(GoActorLevelProtocolWireLab.RequestOpcode, GoActorLevelProtocolWireLab.EncodeRequest(request));
            foreach (var value in frame) await c.GetStream().WriteAsync(new byte[] { value });
            await Until(() => Volatile.Read(ref calls) == 1); await Send(c.GetStream(), request);
            // Receive remains live while the separate read waits: pending replay
            // is idempotent and must not invoke the read handler a second time.
            await Task.Delay(20); Check(calls == 1, "Level bounded pending duplicate coalesced");
            delayed.SetResult(Reply(request, true)); var responseFrame = await Frame(c.GetStream());
            Check(BinaryPrimitives.ReadUInt16LittleEndian(responseFrame) == GoActorLevelProtocolWireLab.ResponseOpcode &&
                GoActorLevelProtocolWireLab.DecodeResponse(responseFrame.AsSpan(2)) == Reply(request, true), "Level async real TCP available response");
            var next = request with { Pair = request.Pair with { Sequence = 2 } }; await Send(c.GetStream(), next); responseFrame = await Frame(c.GetStream());
            Check(GoActorLevelProtocolWireLab.DecodeResponse(responseFrame.AsSpan(2)) == Reply(next, false) && calls == 2,
                "Level unavailable retains exact pending identity and zero levels");
            await Send(c.GetStream(), next); await Eof(c); await Until(() => network.Frontend.Summary.Connections == 0);
            Check(!d.TryGetReady(E, out _), "Level completed replay revokes assignment");
        }
        foreach (var mode in new[] { "conflict", "timeout", "unbind" })
        {
            var d = new GoPrivateActorDirectory([E], 3200, GoActorProfile.SceneV6);
            using var network = new GoPrivateActorNetwork(IPAddress.Loopback, 38063, d, options); network.Start();
            using var c = await Connect(38063); var assignment = await AimHandshake(d, c); var request = Assigned(assignment);
            var entered = new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);
            var delayed = new TaskCompletionSource<GoActorLevelPairResponseLab>(TaskCreationOptions.RunContinuationsAsynchronously);
            using var registration = LevelHandler(d, assignment, _ => { entered.TrySetResult(true); return delayed.Task; });
            if (mode == "unbind") registration.Dispose();
            await Send(c.GetStream(), request);
            if (mode != "unbind") await entered.Task.WaitAsync(TimeSpan.FromSeconds(2));
            if (mode == "conflict") await Send(c.GetStream(), request with { Pair = request.Pair with { Sequence = 2 } });
            await Eof(c); await Until(() => network.Frontend.Summary.Connections == 0);
            delayed.TrySetResult(Reply(request, true));
            Check(!d.TryGetReady(E, out _) && d.Summary.LiveActors == 0, "Level " + mode + " terminates without late send or live assignment");
        }
        {
            var d = new GoPrivateActorDirectory([E], 3300, GoActorProfile.WorldActionsV5);
            using var network = new GoPrivateActorNetwork(IPAddress.Loopback, 38063, d, options); network.Start();
            using var c = await Connect(38063); var assignment = await AimHandshake(d, c, GoActorProfile.WorldActionsV5);
            await Send(c.GetStream(), Assigned(assignment)); await Eof(c);
            Check(!d.TryGetReady(E, out _), "H5 rejects Scene Level read extension");
        }
        Console.WriteLine(JsonSerializer.Serialize(new { scope = "Level SceneV6 private read golden and Commons TCP seam; no World capture cllevel", passed = true }));
    }
}
