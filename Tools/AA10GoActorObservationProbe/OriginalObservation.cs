using System.Diagnostics;
using System.Reflection;
using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.StaticValues;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Relay.GoActors;

static partial class Probe
{
    static GoActorObservationValue Map(GameActorObservationLabValue value) => new(value.Scope.RuntimeWorldId, 1,
        (value.Dead ? GoActorObservationFlags.Dead : 0) | (value.Visible ? GoActorObservationFlags.Visible : 0) |
        (value.Stealth ? GoActorObservationFlags.Stealth : 0) | (value.NoFight ? GoActorObservationFlags.NoFight : 0) | (value.Returning ? GoActorObservationFlags.Returning : 0),
        value.Hp, value.Mp, value.Scale, new(value.WorldPosition.X, value.WorldPosition.Y, value.WorldPosition.Z),
        new(value.WorldRotationRadians.X, value.WorldRotationRadians.Y, value.WorldRotationRadians.Z));
    static object Captured(Unit unit, GoWorldDirectLifeHandle life, string label)
    {
        var capture = GameActorObservationLab.Capture(unit, new(7, 7, 129));
        var kind = capture.Kind switch { GameActorObservationKindLab.Player => GoActorKind.Player, GameActorObservationKindLab.Npc => GoActorKind.Npc,
            _ => throw new Exception("unsupported neutral Game kind") };
        Check(kind == life.Kind && capture.ObjId == life.ObjId,
            "neutral Game kind mapped explicitly to wire kind, same Unit/life");
        return new { label, life, state = Map(capture), game_kind = (int)capture.Kind };
    }
    static object Method(MethodInfo m) => new { name = m.DeclaringType!.FullName + "." + m.Name, m.MetadataToken, MVID = m.Module.ModuleVersionId,
        IL_SHA256 = Convert.ToHexString(SHA256.HashData(m.GetMethodBody()!.GetILAsByteArray()!)).ToLowerInvariant() };
    static async Task Original(string binary, string output)
    {
        var before = checks; var records = new List<object>(); var samples = new List<object>();
        var world = OriginalGameFixtures.Initialize(); var packets = new OriginalGameFixtures.PacketCapture();
        var npc = OriginalGameFixtures.Npc(world); var player = OriginalGameFixtures.Player(world, packets);
        npc.IsVisible = true; player.IsVisible = false;
        var npcBody = OriginalGameFixtures.NpcBody(npc); var playerBody = OriginalGameFixtures.PlayerBody(player);
        var endpoint = new GoActorEndpoint(129, 7);
        var d = new GoPrivateActorDirectory([endpoint], 23000, GoActorProfile.WorldStateV4);
        using var n = new GoPrivateActorNetwork(System.Net.IPAddress.Loopback, 38083, d,
            new() { ActorCapacity = 8, HelloTimeout = TimeSpan.FromSeconds(3), ReceiptTimeout = TimeSpan.FromSeconds(3) }); n.Start();
        await using var proxy = new ObservationTcpProxy(38084, 38083); proxy.Start();
        var config = Path.Combine(output, "actors-v4.json");
        // Filled with the exact production CLI H4 schema before the single run.
        File.WriteAllText(config, JsonSerializer.Serialize(new { profile = "go-private-world-state-lab-v4", world_endpoint = "127.0.0.1:38084",
            handshake_timeout_ms = 2000, write_timeout_ms = 2000, read_timeout_ms = 20000,
            world_threat_facts_limits = new { max_owners = 4, max_rows_per_owner = 8, max_relations = 16 },
            catalog = new { path = "/catalog.zgpack", sha256 = "62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485" },
            zones = new[] { new { zone_id = 129, instance_id = 7, capacity = 8, expected_npc_spawns = new[] { new {
                spawner_id = 100200u, spawner_type = 9075u, template_id = 0xf0e1d2c3u, scale = 1.25f, x = -123.25f, y = 456.5f, z = 78.125f } } } } }));
        using var process = new Process { StartInfo = new(binary) { UseShellExecute = false, RedirectStandardOutput = true, RedirectStandardError = true } };
        process.StartInfo.ArgumentList.Add("--lab-actor-config"); process.StartInfo.ArgumentList.Add(config); process.StartInfo.ArgumentList.Add("--run-seconds"); process.StartInfo.ArgumentList.Add("12");
        if (!process.Start()) throw new Exception("Go H4 worker did not start");
        var stdout = process.StandardOutput.ReadToEndAsync(); var stderr = process.StandardError.ReadToEndAsync();
        GoWorldThreatFactsWorldBridge? bridge = null;
        try
        {
            var assignment = await Wait(d.WaitForAssignmentAsync(endpoint));
            var nl = Life(await Wait(d.BeginAsync(assignment, GoActorKind.Npc, npc.ObjId, npcBody, GoActorStatContext.FromWorldGetters(npc.AggroMul, npc.IncomingAggroMul))));
            var pl = Life(await Wait(d.BeginAsync(assignment, GoActorKind.Player, player.ObjId, playerBody, GoActorStatContext.FromWorldGetters(player.AggroMul, player.IncomingAggroMul))));
            bridge = new(d, assignment, new(7, 7, 129), maxBindings: 8, maxSources: 4); bridge.RegisterActor(npc, nl); bridge.RegisterActor(player, pl);
            Check(!d.TryGetActorObservationSync(nl, out _) && !d.TryGetActorObservationSync(pl, out _), "real Go actors admitted without an observation fallback");
            async Task Pump(string label)
            {
                // Same owning thread, quiescent synthetic scenario, no concurrent buff/pose writer.
                samples.Add(Captured(npc, nl, label)); samples.Add(Captured(player, pl, label));
                var result = await Wait(bridge.PumpObservationsAsync(2));
                Check(!result.Closed && !result.Busy && result.AcknowledgedActors == 2, "real Game/bridge observations " + label + ": " + result.Error);
                var hasNpc = d.TryGetActorObservationSync(nl, out var ns); var hasPlayer = d.TryGetActorObservationSync(pl, out var ps);
                Check(hasNpc && ns.State == GoWorldThreatSyncState.Confirmed && hasPlayer && ps.State == GoWorldThreatSyncState.Confirmed, "only ACK confirms current samples " + label);
                records.Add(new { label, npc = ns, player = ps, npcHp = npc.Hp, playerHp = player.Hp });
            }
            proxy.DuplicateNext(); await Pump("initial-exact-replay");
            npc.Transform.Local.Position = new(15.5f, -25.25f, 3.125f); npc.Transform.Local.Rotation = new(.1f, -.2f, .3f); npc.Hp = 0; npc.Mp = -9;
            player.Transform.Local.Position = new(-9f, 8f, 7f); player.Transform.Local.Rotation = new(-.5f, .25f, .125f); player.Hp = 321; player.Mp = -5;
            var held = proxy.HoldNextAck(npc.ObjId); samples.Add(Captured(npc, nl, "held-dead")); samples.Add(Captured(player, pl, "held-dead"));
            var pending = bridge.PumpObservationsAsync(2); await Wait(held.ContinueWith(_ => true, TaskScheduler.Default));
            Check(!pending.IsCompleted && d.TryGetActorObservationSync(nl, out var sent) && sent.State == GoWorldThreatSyncState.Pending, "held Go ACK does not confirm pending observation");
            npc.Hp = 33; npc.Transform.Local.Position = new(99, 88, 77);
            npc.IsVisible = false; player.IsVisible = true;
            Check(!pending.IsCompleted && npc.Hp == 33, "World may update HP/pose while detached sample awaits ACK");
            proxy.Release(); var completed = await Wait(pending); Check(!completed.Closed && completed.AcknowledgedActors == 2, "held observation finishes with exact prior sample");
            await Wait(d.ApplyWorldThreatSnapshotAsync(nl, 42, GoWorldThreatFactsFlags.Baseline | GoWorldThreatFactsFlags.OwnerDead, Array.Empty<GoWorldThreatFactsRow>()));
            player.Scale = 1.75f; npc.Transform.Parent = player.Transform; npc.Transform.Local.Position = new(2, 3, 4);
            var parented = GameActorObservationLab.Capture(npc, new(7, 7, 129));
            Check(parented.WorldPosition != npc.Transform.Local.Position, "capture composes original parent transform instead of publishing child-local coordinates");
            using (OriginalGameFixtures.StateTag(player, (uint)TagsEnum.Stealth))
            using (OriginalGameFixtures.StateTag(player, (uint)TagsEnum.NoFight))
            using (OriginalGameFixtures.StateTag(npc, (uint)TagsEnum.Returning)) await Pump("revived-parented-tags-terminal-facts");
            Check(d.TryGetWorldThreatSync(nl, out var fs) && fs.OwnerDead && fs.WorldRevision == 42, "alive actor sample never revives terminal H3 facts");
            Check(d.TryGetActorObservationSync(nl, out var prior), "pre UPDATE observation metadata");
            await Wait(d.UpdateAsync(nl, () => Task.FromResult(Stats)));
            Check(d.TryGetActorObservationSync(nl, out var updated) && updated == prior && d.TryGetWorldThreatSync(nl, out fs) && fs.OwnerDead, "stats UPDATE preserves both observations/facts");
            await Pump("tags-cleared-same-lives");
            await Wait(d.RetireAsync(nl)); await Wait(d.RetireAsync(pl));
            Check(!d.TryGetActorObservationSync(nl, out _) && !d.TryGetActorObservationSync(pl, out _), "real RETIRE removes per-life sample metadata");
            await process.WaitForExitAsync().WaitAsync(TimeSpan.FromSeconds(20)); Check(process.ExitCode == 0, "production H4 worker own duration closes cleanly");
            File.WriteAllText(Path.Combine(output, "original.json"), JsonSerializer.Serialize(new { passed = true, checks = checks - before, records,
                scope = "Actual Character/Npc/Game Capture, controlled synthetic data/packet sink, original writers, production bridge/frontend/Go worker; no DB/Main/World readiness or fresh sample claim" }));
        }
        finally
        {
            proxy.Release(); if (!process.HasExited) { process.Kill(); await process.WaitForExitAsync(); }
            File.WriteAllText(Path.Combine(output, "go-original.jsonl"), await stdout); File.WriteAllText(Path.Combine(output, "go-original.stderr.log"), await stderr);
            File.WriteAllText(Path.Combine(output, "transport-frames.json"), JsonSerializer.Serialize(proxy.Frames));
            File.WriteAllText(Path.Combine(output, "game-captures.json"), JsonSerializer.Serialize(samples));
            File.WriteAllText(Path.Combine(output, "original-methods.json"), JsonSerializer.Serialize(new[] { Method(typeof(GameActorObservationLab).GetMethod(nameof(GameActorObservationLab.Capture))!),
                Method(typeof(GoWorldThreatFactsWorldBridge).GetMethod(nameof(GoWorldThreatFactsWorldBridge.PumpObservationsAsync))!) }));
            if (bridge != null) await bridge.DisposeAsync();
        }
    }
}
