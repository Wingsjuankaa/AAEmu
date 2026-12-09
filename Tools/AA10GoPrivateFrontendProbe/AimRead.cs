using System.Buffers.Binary;
using System.Net;
using System.Net.Sockets;
using System.Reflection;
using System.Text.Json;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Relay.GoActors;

static partial class Probe
{
    static void BadAim(Action call)
    {
        try { call(); } catch (GoActorProtocolException) { Check(true, "Aim malformed value rejected"); return; }
        throw new Exception("malformed Aim value accepted");
    }
    static IDisposable AimHandler(GoPrivateActorDirectory d, GoPrivateAssignment assignment,
        Func<GoActorAimPairRequestLab, Task<GoActorAimPairResponseLab>> handler) =>
        (IDisposable)typeof(GoPrivateActorDirectory).GetMethod("RegisterAimReadHandler", BindingFlags.NonPublic | BindingFlags.Instance)!
            .Invoke(d, [assignment, handler])!;
    static async Task<GoPrivateAssignment> AimHandshake(GoPrivateActorDirectory d, TcpClient c, GoActorProfile profile = GoActorProfile.SceneV6)
    {
        var pending = d.WaitForAssignmentAsync(E);
        var body = profile == GoActorProfile.SceneV6 ? GoSceneActionProtocolWire.EncodeHello(new(1, E, GoSceneActionProtocolWire.Features, 0)) :
            GoZoneActionProtocolWire.EncodeHello(new(1, E, GoZoneActionProtocolWire.Features, 0));
        await c.GetStream().WriteAsync(GoActorProtocolWire.Frame(GoActorProtocolWire.HelloOpcode, body));
        var ack = await Frame(c.GetStream());
        Check(BinaryPrimitives.ReadUInt16LittleEndian(ack) == GoActorProtocolWire.HelloOpcode, "Aim Scene Hello opcode");
        var result = await pending.WaitAsync(TimeSpan.FromSeconds(3));
        var hello = profile == GoActorProfile.SceneV6 ? GoSceneActionProtocolWire.ReadHello(ack.AsSpan(2)) : GoZoneActionProtocolWire.ReadHello(ack.AsSpan(2));
        Check(hello.Epoch == result.Epoch && result.Profile == profile, "Aim current Scene assignment"); return result;
    }
    static async Task AimReadControls(string goldenPath)
    {
        // This existing probe uses an explicit handler seam to prove the actual
        // Commons TCP transport. It does not claim a World actor/shape capture.
        using var json = JsonDocument.Parse(File.ReadAllText(goldenPath));
        var qraw = Convert.FromHexString(json.RootElement.GetProperty("request_hex").GetString()!);
        var araw = Convert.FromHexString(json.RootElement.GetProperty("available_hex").GetString()!);
        var uraw = Convert.FromHexString(json.RootElement.GetProperty("unavailable_hex").GetString()!);
        var q = GoActorAimProtocolWireLab.DecodeRequest(qraw);
        var a = GoActorAimProtocolWireLab.DecodeResponse(araw);
        var u = GoActorAimProtocolWireLab.DecodeResponse(uraw);
        Check(qraw.SequenceEqual(GoActorAimProtocolWireLab.EncodeRequest(q)) &&
            araw.SequenceEqual(GoActorAimProtocolWireLab.EncodeResponse(a)) && uraw.SequenceEqual(GoActorAimProtocolWireLab.EncodeResponse(u)),
            "independent Python golden Aim bytes round trip");
        Check(a.Request == q && u.Request == q && a.Available && !u.Available && u.CasterSphere == default && u.TargetSphere == default,
            "Aim explicit available/unavailable arms");
        foreach (var offset in new[] { 0, 8, 10, 12, 93, 141 })
        {
            var bad = (byte[])qraw.Clone(); bad[offset] ^= 1; BadAim(() => GoActorAimProtocolWireLab.DecodeRequest(bad));
        }
        BadAim(() => GoActorAimProtocolWireLab.DecodeRequest(qraw[..^1]));
        BadAim(() => GoActorAimProtocolWireLab.DecodeRequest([.. qraw, 0]));
        foreach (var offset in new[] { 10, 224, 290, 330 })
        {
            var bad = (byte[])araw.Clone(); bad[offset] ^= 0xff; BadAim(() => GoActorAimProtocolWireLab.DecodeResponse(bad));
        }
        var zeroHash = (byte[])araw.Clone(); Array.Clear(zeroHash, 224, 32); BadAim(() => GoActorAimProtocolWireLab.DecodeResponse(zeroHash));
        var leaked = (byte[])uraw.Clone(); leaked[256] = 1; BadAim(() => GoActorAimProtocolWireLab.DecodeResponse(leaked));
        var options = Options() with { ActionTimeout = TimeSpan.FromMilliseconds(250) };
        GoActorAimPairRequestLab Assigned(GoPrivateAssignment assignment) => q with
        {
            Sequence = 1, Ticket = q.Ticket with { OwnerZoneId = (uint)E.ZoneId, SpatialZoneId = (uint)E.ZoneId,
                NormalInstanceId = E.InstanceId, ActorInstanceId = E.InstanceId, RuntimeWorldId = E.InstanceId,
                TransformInstanceId = E.InstanceId, WorldSpawnRouteInstanceId = E.InstanceId, ActorEpoch = assignment.Epoch }
        };
        GoActorAimPairResponseLab Reply(GoActorAimPairRequestLab request, bool available) => new(request,
            GoActorDigest.Hash(GoActorAimProtocolWireLab.EncodeRequest(request)), available,
            available ? a.CasterSphere : default, available ? a.TargetSphere : default);
        async Task Send(NetworkStream stream, GoActorAimPairRequestLab request) =>
            await stream.WriteAsync(GoActorProtocolWire.Frame(GoActorAimProtocolWireLab.RequestOpcode, GoActorAimProtocolWireLab.EncodeRequest(request)));
        {
            var d = new GoPrivateActorDirectory([E], 3100, GoActorProfile.SceneV6);
            using var network = new GoPrivateActorNetwork(IPAddress.Loopback, 38063, d, options); network.Start();
            using var c = await Connect(38063); var assignment = await AimHandshake(d, c); var request = Assigned(assignment);
            var calls = 0; var delayed = new TaskCompletionSource<GoActorAimPairResponseLab>(TaskCreationOptions.RunContinuationsAsynchronously);
            using var registration = AimHandler(d, assignment, r => { Interlocked.Increment(ref calls); return r.Sequence == 1 ? delayed.Task : Task.FromResult(Reply(r, false)); });
            var frame = GoActorProtocolWire.Frame(GoActorAimProtocolWireLab.RequestOpcode, GoActorAimProtocolWireLab.EncodeRequest(request));
            foreach (var value in frame) await c.GetStream().WriteAsync(new byte[] { value });
            await Until(() => Volatile.Read(ref calls) == 1); await Send(c.GetStream(), request);
            // Receive remains live while the separate read waits: pending replay
            // is idempotent and must not invoke the read handler a second time.
            await Task.Delay(20); Check(calls == 1, "Aim bounded pending duplicate coalesced");
            delayed.SetResult(Reply(request, true)); var responseFrame = await Frame(c.GetStream());
            Check(BinaryPrimitives.ReadUInt16LittleEndian(responseFrame) == GoActorAimProtocolWireLab.ResponseOpcode &&
                GoActorAimProtocolWireLab.DecodeResponse(responseFrame.AsSpan(2)) == Reply(request, true), "Aim async real TCP available response");
            var next = request with { Sequence = 2 }; await Send(c.GetStream(), next); responseFrame = await Frame(c.GetStream());
            Check(GoActorAimProtocolWireLab.DecodeResponse(responseFrame.AsSpan(2)) == Reply(next, false) && calls == 2,
                "Aim unavailable retains exact pending identity and zero shapes");
            await Send(c.GetStream(), next); await Eof(c); await Until(() => network.Frontend.Summary.Connections == 0);
            Check(!d.TryGetReady(E, out _), "Aim completed replay revokes assignment");
        }
        foreach (var mode in new[] { "conflict", "timeout", "unbind" })
        {
            var d = new GoPrivateActorDirectory([E], 3200, GoActorProfile.SceneV6);
            using var network = new GoPrivateActorNetwork(IPAddress.Loopback, 38063, d, options); network.Start();
            using var c = await Connect(38063); var assignment = await AimHandshake(d, c); var request = Assigned(assignment);
            var entered = new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously);
            var delayed = new TaskCompletionSource<GoActorAimPairResponseLab>(TaskCreationOptions.RunContinuationsAsynchronously);
            using var registration = AimHandler(d, assignment, _ => { entered.TrySetResult(true); return delayed.Task; });
            if (mode == "unbind") registration.Dispose();
            await Send(c.GetStream(), request);
            if (mode != "unbind") await entered.Task.WaitAsync(TimeSpan.FromSeconds(2));
            if (mode == "conflict") await Send(c.GetStream(), request with { Sequence = 2 });
            await Eof(c); await Until(() => network.Frontend.Summary.Connections == 0);
            delayed.TrySetResult(Reply(request, true));
            Check(!d.TryGetReady(E, out _) && d.Summary.LiveActors == 0, "Aim " + mode + " terminates without late send or live assignment");
        }
        {
            var d = new GoPrivateActorDirectory([E], 3300, GoActorProfile.WorldActionsV5);
            using var network = new GoPrivateActorNetwork(IPAddress.Loopback, 38063, d, options); network.Start();
            using var c = await Connect(38063); var assignment = await AimHandshake(d, c, GoActorProfile.WorldActionsV5);
            await Send(c.GetStream(), Assigned(assignment)); await Eof(c);
            Check(!d.TryGetReady(E, out _), "H5 rejects Scene Aim read extension");
        }
        Console.WriteLine(JsonSerializer.Serialize(new { scope = "Aim SceneV6 private read golden and Commons TCP seam; no World capture claim", passed = true }));
    }
}
