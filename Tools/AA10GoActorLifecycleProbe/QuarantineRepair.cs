using System.Diagnostics;
using System.Net;
using System.Text.Json;
using AAEmu.Game;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.StaticValues;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Relay.GoActors;

static partial class LifecycleProbe
{
    static async Task QuarantineRepair(string binary, string output)
    {
        Directory.CreateDirectory(output); var world = OriginalGameFixtures.Initialize();
        var owner = OriginalGameFixtures.Npc(world); var survivor = OriginalGameFixtures.Npc(world, 0x223344);
        var player = OriginalGameFixtures.Player(world, new());
        var endpoint = new GoActorEndpoint(129, 7); var directory = new GoPrivateActorDirectory([endpoint], 27000, GoActorProfile.WorldStateV4);
        using var network = new GoPrivateActorNetwork(IPAddress.Loopback, 38095, directory, new() { ActorCapacity = 3, ReceiptTimeout = TimeSpan.FromSeconds(3) }); network.Start();
        var spawn = new { spawner_id = 100200u, spawner_type = 9075u, template_id = 0xf0e1d2c3u, scale = 1.25f, x = -123.25f, y = 456.5f, z = 78.125f };
        var config = Path.Combine(output, "actors-quarantine.json");
        File.WriteAllText(config, JsonSerializer.Serialize(new { profile = "go-private-world-state-lab-v4", world_endpoint = "127.0.0.1:38095", handshake_timeout_ms = 2000, write_timeout_ms = 2000, read_timeout_ms = 10000,
            world_threat_facts_limits = new { max_owners = 2, max_rows_per_owner = 8, max_relations = 16 }, catalog = new { path = "/catalog.zgpack", sha256 = "62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485" },
            zones = new[] { new { zone_id = 129, instance_id = 7, capacity = 3, reuse_npc_slots = true, expected_npc_spawns = new[] { spawn, spawn } } } }));
        using var process = new Process { StartInfo = new(binary) { UseShellExecute = false, RedirectStandardOutput = true, RedirectStandardError = true } };
        process.StartInfo.ArgumentList.Add("--lab-actor-config"); process.StartInfo.ArgumentList.Add(config); process.StartInfo.ArgumentList.Add("--run-seconds"); process.StartInfo.ArgumentList.Add("10");
        if (!process.Start()) throw new Exception("quarantine Go worker start"); var stdout = process.StandardOutput.ReadToEndAsync(); var stderr = process.StandardError.ReadToEndAsync();
        GoWorldThreatFactsWorldBridge? bridge = null;
        try
        {
            Check(Authorities == 0, "quarantine case starts without old reservations");
            var assignment = await Wait(directory.WaitForAssignmentAsync(endpoint));
            var ol = Life(await Wait(directory.BeginAsync(assignment, GoActorKind.Npc, owner.ObjId, OriginalGameFixtures.NpcBody(owner), Stats(owner))));
            var sl = Life(await Wait(directory.BeginAsync(assignment, GoActorKind.Npc, survivor.ObjId, OriginalGameFixtures.NpcBody(survivor), Stats(survivor))));
            var pl = Life(await Wait(directory.BeginAsync(assignment, GoActorKind.Player, player.ObjId, OriginalGameFixtures.PlayerBody(player), Stats(player))));
            bridge = new(directory, assignment, new(7, 7, 129), 3, 2); bridge.RegisterActor(owner, ol); bridge.RegisterActor(survivor, sl); bridge.RegisterActor(player, pl);
            var source = owner.AttachGameAggroFacts(new(8, 8)); bridge.RegisterSource(owner, source);
            var survivorSource = survivor.AttachGameAggroFacts(new(8, 8)); bridge.RegisterSource(survivor, survivorSource);
            owner.AddUnitAggro(AggroKind.Etc, survivor, 7); survivor.AddUnitAggro(AggroKind.Etc, player, 11);
            Check(!(await Wait(bridge.PumpAsync())).Closed, "valid baseline precedes intentional public-map corruption");
            Reject(() => bridge.RepairWorldLifeEnd(owner, ol));

            // Explicit adversarial bypass of the public Game map. This is not
            // an original gameplay mutation, and is never sent as a valid fact.
            const uint malformedKey = 0x445566;
            Check(owner.AggroTable.TryAdd(malformedKey, new Aggro(null!)), "inject malformed Aggro owner through public map only");
            var failed = bridge.RetireActorAsync(owner, ol, GoActorBridgeRetireMode.WorldLifeEnded);
            try { await Wait(failed); throw new Exception("missing malformed-cleanup failure"); }
            catch (AggregateException) { checks++; }
            Check(bridge.Summary.Closed && bridge.LifecycleSummary.QuarantinedBindings == 1 && !bridge.LifecycleSummary.Retiring &&
                owner.GameActorLifeEnding && !owner.GameActorLifeEnded && ReferenceEquals(owner.GameAggroFacts, source) &&
                source.Summary.AuthorityAttached && Authorities == 2 && owner.AggroTable.Count == 1 && owner.AggroTable[malformedKey].Owner == null,
                "failed cleanup retains explicit bounded repair ownership/reservation, not successful retirement");
            Check(survivorSource.Summary.AuthorityAttached && survivor.AggroTable[player.ObjId].DirectAggro == 11,
                "quarantine does not erase the survivor's canonical row or authority");
            var endingStream = source.Summary.StreamId;
            Reject(() => source.TryResyncBaseline(endingStream));
            Check(source.Summary.StreamId == endingStream && source.Summary.AuthorityAttached && Authorities == 2 && !source.RequestCurrentSnapshot(endingStream),
                "ENDING quarantine cannot change repair lease or publish a new snapshot");
            await process.WaitForExitAsync().WaitAsync(TimeSpan.FromSeconds(6)); Check(process.ExitCode == 1, "quarantined replica fail-closes actual Go peer");
            await bridge.DisposeAsync();
            Check(bridge.LifecycleSummary.QuarantinedBindings == 1 && bridge.Summary.ActorBindings == 1 && bridge.Summary.Sources == 2,
                "Dispose unlinks normal actor roots but retains quarantined repair ownership and stopped source leases");
            Reject(() => bridge.RepairWorldLifeEnd(OriginalGameFixtures.Npc(world, owner.ObjId), ol));
            Reject(() => bridge.RepairWorldLifeEnd(owner, sl));
            Check(owner.AggroTable.TryRemove(malformedKey, out var removed) && removed.Owner == null, "explicit quiescent repair removes only injected malformed entry");
            bridge.RepairWorldLifeEnd(owner, ol);
            Check(owner.GameActorLifeEnded && !owner.GameActorLifeEnding && owner.GameAggroFacts == null && !source.Summary.AuthorityAttached &&
                Authorities == 1 && bridge.LifecycleSummary.QuarantinedBindings == 0 && bridge.Summary.ActorBindings == 0 && bridge.Summary.Sources == 1 &&
                bridge.Summary.Closed && failed.IsFaulted, "repair releases exact reservation/unlinks roots without reopening or changing failed result");
            Check(survivorSource.Summary.AuthorityAttached && ReferenceEquals(survivor.GameAggroFacts, survivorSource) && survivor.AggroTable[player.ObjId].DirectAggro == 11,
                "repair preserves surviving source and committed component");
            Reject(() => bridge.RepairWorldLifeEnd(owner, ol));
            Check(Authorities == 1, "duplicate repair cannot release survivor reservation");
            File.WriteAllText(Path.Combine(output, "quarantine-repair.json"), JsonSerializer.Serialize(new { passed = true,
                owner.GameActorLifeEnded, owner.GameActorLifeEnding, malformedKey, replicaClosed = bridge.Summary.Closed,
                lifecycle = bridge.LifecycleSummary, authorityCount = Authorities, failedRetirementAcknowledged = failed.IsCompletedSuccessfully,
                survivorRows = Rows(survivor), scope = "Malformed public AggroTable test injection after baseline; exact quiescent repair, no fabricated gameplay mutation" }));
        }
        finally
        {
            if (!process.HasExited) { process.Kill(); await process.WaitForExitAsync(); }
            File.WriteAllText(Path.Combine(output, "go-quarantine.jsonl"), await stdout); File.WriteAllText(Path.Combine(output, "go-quarantine.stderr.log"), await stderr);
            if (bridge != null) await bridge.DisposeAsync(); network.Stop();
            if (bridge != null) bridge.DetachGameAuthorityAfterQuiescence();
            Check(Authorities == 0, "quarantine repair final cleanup releases remaining survivor reservation");
        }
    }
}
