using System.Diagnostics;
using System.Text.Json;
using AAEmu.Game;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Relay.GoActors;

static class MirrorRecovery
{
    static int checks;
    static void Check(bool value, string why) { if (!value) throw new Exception(why); checks++; }
    static async Task<T> Wait<T>(Task<T> task) => await task.WaitAsync(TimeSpan.FromSeconds(5));
    static GoWorldDirectLifeHandle Life(GoPrivateActorCompletion completion) => GoWorldDirectLifeHandle.From(completion.Live!.Value);
    static GoActorStatContext Stats(Unit unit) => GoActorStatContext.FromWorldGetters(unit.AggroMul, unit.IncomingAggroMul);
    static Process Start(string binary, string output, int port, int seconds, string suffix)
    {
        var config = Path.Combine(output, "recovery-" + suffix + ".json");
        File.WriteAllText(config, JsonSerializer.Serialize(new { profile = "go-private-world-threat-facts-lab-v3", world_endpoint = "127.0.0.1:" + port,
            handshake_timeout_ms = 2000, write_timeout_ms = 2000, read_timeout_ms = 20000,
            world_threat_facts_limits = new { max_owners = 4, max_rows_per_owner = 8, max_relations = 16 },
            catalog = new { path = "/catalog.zgpack", sha256 = "62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485" },
            zones = new[] { new { zone_id = 129, instance_id = 7, capacity = 8, expected_npc_spawns = new[] { new { spawner_id = 100200u, spawner_type = 9075u, template_id = 0xf0e1d2c3u, scale = 1.25f, x = -123.25f, y = 456.5f, z = 78.125f } } } } }));
        var process = new Process { StartInfo = new(binary) { UseShellExecute = false, RedirectStandardOutput = true, RedirectStandardError = true } };
        process.StartInfo.ArgumentList.Add("--lab-actor-config"); process.StartInfo.ArgumentList.Add(config); process.StartInfo.ArgumentList.Add("--run-seconds"); process.StartInfo.ArgumentList.Add(seconds.ToString());
        if (!process.Start()) throw new Exception("recovery Go process failed to start"); return process;
    }
    public static async Task Run(string binary, string output)
    {
        Directory.CreateDirectory(output); var records = new List<object>();
        var world = OriginalGameFixtures.Initialize(); var packets = new OriginalGameFixtures.PacketCapture();
        var npc = OriginalGameFixtures.Npc(world); var player = OriginalGameFixtures.Player(world, packets);
        var endpoint = new GoActorEndpoint(129, 7); GameAggroFactsSource? source = null; ulong registeredOldStream = 0;
        var oldDirectory = new GoPrivateActorDirectory([endpoint], 17000, GoActorProfile.WorldThreatFactsV3);
        using var oldNetwork = new GoPrivateActorNetwork(System.Net.IPAddress.Loopback, 38072, oldDirectory, new() { ActorCapacity = 8, ReceiptTimeout = TimeSpan.FromSeconds(3) });
        oldNetwork.Start(); MirrorTcpProxy? oldProxy = new(38073, 38072); oldProxy.Start();
        using var first = Start(binary, output, 38073, 20, "old"); var firstOut = first.StandardOutput.ReadToEndAsync(); var firstErr = first.StandardError.ReadToEndAsync();
        GoWorldThreatFactsWorldBridge? oldBridge = null, newBridge = null;
        GoPrivateActorNetwork? newNetwork = null; MirrorTcpProxy? newProxy = null; Process? second = null; Task<string>? secondOut = null, secondErr = null;
        var oldZone = WorldIntegration.ZoneAuthority; var oldRelay = WorldIntegration.RelayNpcAggroToZone; int relays = 0, quests = 0;
        player.Events.OnAggro += (_, _) => quests++;
        try
        {
            var oldAssignment = await Wait(oldDirectory.WaitForAssignmentAsync(endpoint));
            var oldOwnerLife = Life(await Wait(oldDirectory.BeginAsync(oldAssignment, GoActorKind.Npc, npc.ObjId, OriginalGameFixtures.NpcBody(npc), Stats(npc))));
            var oldPlayerLife = Life(await Wait(oldDirectory.BeginAsync(oldAssignment, GoActorKind.Player, player.ObjId, OriginalGameFixtures.PlayerBody(player), Stats(player))));
            oldBridge = new(oldDirectory, oldAssignment, new(7, 7, 129), 8, 4);
            oldBridge.RegisterActor(npc, oldOwnerLife); oldBridge.RegisterActor(player, oldPlayerLife);
            source = npc.AttachGameAggroFacts(new(16, 8)); oldBridge.RegisterSource(npc, source); registeredOldStream = source.Summary.StreamId;
            var baseline = await Wait(oldBridge.PumpAsync()); Check(!baseline.Closed && baseline.AcknowledgedOwners == 1, "old empty baseline");
            OriginalGameFixtures.Bonus(player, 90, 50); OriginalGameFixtures.Bonus(npc, 62, 25);
            WorldIntegration.ZoneAuthority = true; WorldIntegration.RelayNpcAggroToZone = _ => relays++;
            var held = oldProxy.ArmHold(); OriginalGameFixtures.Direct(npc, player, 7);
            var pending = oldBridge.PumpAsync(); await Wait(held.ContinueWith(_ => true, TaskScheduler.Default));
            Check(npc.AggroTable[player.ObjId].DirectAggro == 12 && quests == 1 && !pending.IsCompleted, "World commits12 before held real ACK");
            var beforeCut = source.Summary;
            await oldProxy.DisposeAsync(); oldProxy = null;
            var failed = await Wait(pending);
            Check(failed.Closed && source.Summary.Unsynced && source.Summary.Capturing && npc.AggroTable[player.ObjId].DirectAggro == 12,
                "link cut marks replica unsynced without stopping local authority or rolling back");
            Check(!oldDirectory.TryGetReady(endpoint, out _) && !oldDirectory.TryGetWorldThreatSync(oldOwnerLife, out _), "old Go replica revoked");
            OriginalGameFixtures.Direct(npc, player, 2);
            Check(npc.AggroTable[player.ObjId].DirectAggro == 15 && quests == 2 && relays == 0 && OriginalGameFixtures.FirstHitPackets(packets) == 1,
                "following effect remains World-local once with ZoneAuthority and no native/V2 fallback");
            records.Add(new { label = "after-link-cut-local-effect", beforeCut, failed, facts = source.Summary, Direct = 15, quests, relays, WorldHp = npc.Hp });
            await oldBridge.DrainAsync(); oldNetwork.Stop();
            await first.WaitForExitAsync().WaitAsync(TimeSpan.FromSeconds(5)); Check(first.ExitCode == 1, "old Go EOF is expected peer fault exit1");
            File.WriteAllText(Path.Combine(output, "go-recovery-old.jsonl"), await firstOut); File.WriteAllText(Path.Combine(output, "go-recovery-old.stderr.log"), await firstErr);

            var oldStream = source.Summary.StreamId; source.ResyncBaseline(); var resynced = source.Summary;
            Check(resynced.StreamId != oldStream && resynced.WorldRevision > beforeCut.WorldRevision && resynced.Capturing && !resynced.Unsynced && resynced.AuthorityAttached,
                "source resync keeps local authority, new stream and nonzero advanced World revision");
            var newDirectory = new GoPrivateActorDirectory([endpoint], 17001, GoActorProfile.WorldThreatFactsV3);
            newNetwork = new(System.Net.IPAddress.Loopback, 38074, newDirectory, new() { ActorCapacity = 8, ReceiptTimeout = TimeSpan.FromSeconds(3) });
            newNetwork.Start(); newProxy = new(38075, 38074); newProxy.Start();
            second = Start(binary, output, 38075, 8, "new"); secondOut = second.StandardOutput.ReadToEndAsync(); secondErr = second.StandardError.ReadToEndAsync();
            var newAssignment = await Wait(newDirectory.WaitForAssignmentAsync(endpoint));
            var newOwnerLife = Life(await Wait(newDirectory.BeginAsync(newAssignment, GoActorKind.Npc, npc.ObjId, OriginalGameFixtures.NpcBody(npc), Stats(npc))));
            var newPlayerLife = Life(await Wait(newDirectory.BeginAsync(newAssignment, GoActorKind.Player, player.ObjId, OriginalGameFixtures.PlayerBody(player), Stats(player))));
            newBridge = new(newDirectory, newAssignment, new(7, 7, 129), 8, 4); newBridge.RegisterActor(npc, newOwnerLife); newBridge.RegisterActor(player, newPlayerLife); newBridge.RegisterSource(npc, source);
            Check(newAssignment.Epoch != oldAssignment.Epoch && newOwnerLife != oldOwnerLife, "new epoch and admitted lives for new replica");
            // A disposed old bridge must not stop or detach the transferred stream.
            await oldBridge.DisposeAsync();
            try { oldBridge.DetachGameAuthorityAfterQuiescence(); throw new Exception("stale stream detach was accepted"); }
            catch (InvalidOperationException) { checks++; }
            Check(source.Summary.Capturing && source.Summary.StreamId == resynced.StreamId && ReferenceEquals(npc.GameAggroFacts, source), "old bridge disposal/deprovision cannot affect new stream");
            var recovered = await Wait(newBridge.PumpAsync());
            Check(!recovered.Closed && recovered.AcknowledgedOwners == 1 && newDirectory.TryGetWorldThreatSync(newOwnerLife, out var sync) &&
                sync.WorldRevision == resynced.WorldRevision && sync.State == GoWorldThreatSyncState.Confirmed, "new baseline confirms already committed score");
            var sent = newProxy.Snapshots.Single();
            Check(sent.Flags == GoWorldThreatFactsFlags.Baseline && sent.PreviousRevision == 0 && sent.WorldRevision > 1 && sent.Rows.Single().Direct == 15,
                "recovery sends absolute15 at noninitial WorldRev without factor replay");
            Check(npc.AggroTable[player.ObjId].DirectAggro == 15 && quests == 2 && relays == 0 && npc.Hp == 1000, "recovery ACK does not rerun gameplay or damage");
            records.Add(new { label = "recovered-new-epoch", oldAssignment, newAssignment, facts = source.Summary, recovered, snapshot = sent, Direct = npc.AggroTable[player.ObjId].DirectAggro, quests, relays });
            await second.WaitForExitAsync().WaitAsync(TimeSpan.FromSeconds(15)); Check(second.ExitCode == 0, "new Go own duration exits cleanly");
            File.WriteAllText(Path.Combine(output, "go-recovery-new.jsonl"), await secondOut); File.WriteAllText(Path.Combine(output, "go-recovery-new.stderr.log"), await secondErr);
            File.WriteAllText(Path.Combine(output, "recovery-proxy-snapshots.json"), JsonSerializer.Serialize(newProxy.Snapshots, new JsonSerializerOptions { WriteIndented = true }));
            File.WriteAllText(Path.Combine(output, "recovery-csharp-acks.json"), JsonSerializer.Serialize(newProxy.Acks, new JsonSerializerOptions { WriteIndented = true }));
            File.WriteAllText(Path.Combine(output, "recovery.json"), JsonSerializer.Serialize(new { passed = true, checks, records,
                scope = "Original World synchronous effects survive failed replica, no relay/retry; new epoch/stream baseline recovers committed values using production Go, no gameplay/AI readiness grant" }, new JsonSerializerOptions { WriteIndented = true }));
            Console.WriteLine(JsonSerializer.Serialize(new { passed = true, recoveryChecks = checks, oldExit = first.ExitCode, newExit = second.ExitCode }));
        }
        finally
        {
            if (oldProxy != null) await oldProxy.DisposeAsync();
            if (!first.HasExited) { first.Kill(); await first.WaitForExitAsync(); }
            File.WriteAllText(Path.Combine(output, "go-recovery-old.jsonl"), await firstOut); File.WriteAllText(Path.Combine(output, "go-recovery-old.stderr.log"), await firstErr);
            if (second != null)
            {
                if (!second.HasExited) { second.Kill(); await second.WaitForExitAsync(); }
                File.WriteAllText(Path.Combine(output, "go-recovery-new.jsonl"), await secondOut!); File.WriteAllText(Path.Combine(output, "go-recovery-new.stderr.log"), await secondErr!);
            }
            File.WriteAllText(Path.Combine(output, "recovery-observations.json"), JsonSerializer.Serialize(records, new JsonSerializerOptions { WriteIndented = true }));
            if (newBridge != null) await newBridge.DisposeAsync(); newNetwork?.Stop();
            if (newBridge != null) newBridge.DetachGameAuthorityAfterQuiescence();
            if (oldBridge != null)
            {
                await oldBridge.DisposeAsync(); oldNetwork.Stop();
                try { oldBridge.DetachGameAuthorityAfterQuiescence(); }
                catch (InvalidOperationException) when (source != null && registeredOldStream != 0 && source.Summary.StreamId != registeredOldStream) { /* Only the attested stale lease; fresh detach above is never suppressed. */ }
            }
            if (newProxy != null) await newProxy.DisposeAsync(); second?.Dispose();
            WorldIntegration.ZoneAuthority = oldZone; WorldIntegration.RelayNpcAggroToZone = oldRelay;
        }
    }
}
