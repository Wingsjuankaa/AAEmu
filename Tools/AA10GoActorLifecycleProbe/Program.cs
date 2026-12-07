using System.Diagnostics;
using System.Net;
using System.Reflection;
using System.Runtime.CompilerServices;
using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Game;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.StaticValues;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Relay.GoActors;

static partial class LifecycleProbe
{
    static int checks, relays;
    static readonly List<object> records = [];
    static void Check(bool value, string why) { if (!value) throw new Exception(why); checks++; }
    static async Task<T> Wait<T>(Task<T> task) => await task.WaitAsync(TimeSpan.FromSeconds(6));
    static T Sync<T>(Task<T> task) => Wait(task).GetAwaiter().GetResult();
    static void Reject(Action action)
    {
        try { action(); } catch (Exception e) when (e is GoActorProtocolException or InvalidOperationException) { checks++; return; }
        throw new Exception("missing lifecycle rejection");
    }
    static GoActorStatContext Stats(Unit unit) => GoActorStatContext.FromWorldGetters(unit.AggroMul, unit.IncomingAggroMul);
    static GoWorldDirectLifeHandle Life(GoPrivateActorCompletion result) => GoWorldDirectLifeHandle.From(result.Live!.Value);
    static int Authorities => (int)typeof(WorldIntegration).GetField("_gameAggroFactsAuthorities", BindingFlags.Static | BindingFlags.NonPublic)!.GetValue(null)!;
    static object[] Rows(Unit unit) => unit.AggroTable.Values.Select(row => (object)new { sourceId = row.Owner.ObjId, components = row.GetComponents() }).ToArray();
    static object Method(MethodInfo m) => new { name = m.DeclaringType!.FullName + "." + m.Name, m.MetadataToken, MVID = m.Module.ModuleVersionId,
        IL_SHA256 = Convert.ToHexString(SHA256.HashData(m.GetMethodBody()!.GetILAsByteArray()!)).ToLowerInvariant() };
    sealed record WeakOutcome(WeakReference<Unit>[] Units, WeakReference<GameAggroFactsSource>[] Sources,
        Task<GoActorBridgeRetirementResult>[] KeptCompletedTasks);

    // The complete local scope, including completed pump Tasks and selected
    // capture arrays, disappears on return. Only weak references and scalar
    // retirement-result Tasks escape. NoInline prevents a vacuous GC check.
    [MethodImpl(MethodImplOptions.NoInlining)]
    static WeakOutcome Churn(int cycle, AAEmu.Game.Models.Game.World.WorldInstance world,
        GoPrivateActorDirectory directory, GoPrivateAssignment assignment, GoWorldThreatFactsWorldBridge bridge,
        LifecycleTcpProxy proxy, Npc survivor, GoWorldDirectLifeHandle survivorLife,
        GoWorldDirectLifeHandle p1, GoWorldDirectLifeHandle p2)
    {
        const uint id = 0x112233;
        var npc = OriginalGameFixtures.Npc(world, id); world.AddObject(npc);
        Check(ReferenceEquals(world.GetUnit(id), npc), "original World.AddObject owns the current NPC life");
        var originalBody = OriginalGameFixtures.NpcBody(npc);
        var life = Life(Sync(directory.BeginAsync(assignment, GoActorKind.Npc, id, originalBody, Stats(npc))));
        var firstDigest = life.SnapshotSha256;
        if (cycle == 0)
        {
            var survivorSource = survivor.GameAggroFacts!;
            Check(survivorSource.RequestCurrentSnapshot(survivorSource.Summary.StreamId), "fresh survivor facts before registration race");
            var held = proxy.Arm(GoWorldThreatFactsProtocolWire.AckOpcode, survivorLife); var pendingPump = bridge.PumpAsync();
            Sync(held.ContinueWith(_ => true, TaskScheduler.Default));
            Reject(() => bridge.RegisterActor(npc, life));
            Check(bridge.Summary.ActorBindings == 3 && bridge.Summary.Sources == 1 && !bridge.Summary.Closed && npc.GameAggroFacts == null,
                "RegisterActor while awaiting ACK rejects before membership or Game changes");
            proxy.Release(); Check(!Sync(pendingPump).Closed, "original pending snapshot survives rejected registration");
        }
        bridge.RegisterActor(npc, life); var source = npc.AttachGameAggroFacts(new(16, 8));
        if (cycle == 0)
        {
            var beforePending = source.Summary.Pending; var survivorSource = survivor.GameAggroFacts!;
            Check(beforePending == 1 && survivorSource.RequestCurrentSnapshot(survivorSource.Summary.StreamId), "new Source baseline remains queued before registration");
            var held = proxy.Arm(GoWorldThreatFactsProtocolWire.AckOpcode, survivorLife); var pendingPump = bridge.PumpAsync();
            Sync(held.ContinueWith(_ => true, TaskScheduler.Default));
            Reject(() => bridge.RegisterSource(npc, source));
            Check(bridge.Summary.Sources == 1 && bridge.Summary.ActorBindings == 4 && source.Summary.Pending == beforePending && !source.Summary.Unsynced,
                "RegisterSource while awaiting ACK rejects without consuming its baseline");
            proxy.Release(); Check(!Sync(pendingPump).Closed, "pending owner snapshot survives rejected Source registration");
        }
        bridge.RegisterSource(npc, source);
        Check(bridge.Summary.ActorBindings == 4 && bridge.Summary.Sources == 2 && Authorities == 2, "current capacity/reservations recovered: cycle" + cycle);
        npc.AddUnitAggro(AggroKind.Etc, survivor, 7); // Original method; NPC source avoids Player quest roots on the retiring owner.
        Check(!Sync(bridge.PumpAsync()).Closed && !Sync(bridge.PumpObservationsAsync(4)).Closed, "initial real facts/observation batch");
        var lookalike = OriginalGameFixtures.Npc(world, id);
        Reject(() => bridge.RetireActorAsync(lookalike, life, GoActorBridgeRetireMode.WorldLifeEnded));
        Check(!lookalike.GameActorLifeEnded && !npc.GameActorLifeEnded, "wrong reference with same ID mutates neither Unit");
        var tasks = new List<Task<GoActorBridgeRetirementResult>>();
        if (cycle == 0)
        {
            var oldLife = life; var oldStream = source.Summary.StreamId;
            var replica = bridge.RetireActorAsync(npc, life, GoActorBridgeRetireMode.ReplicaOnly); var rr = Sync(replica); tasks.Add(replica);
            Check(rr.Retired && !npc.GameActorLifeEnded && npc.HasWorldAggroAuthority && source.Summary.Capturing && source.Summary.Unsynced && Authorities == 2, "ReplicaOnly retains canonical authority");
            Check(source.TryResyncBaseline(oldStream), "same alive Unit obtains lease-checked new baseline stream");
            var freshStream = source.Summary.StreamId;
            Check(freshStream != oldStream && !source.TryMarkUnsynced(oldStream, "old-cleanup") && !source.TryStopCapturing(oldStream) &&
                !source.TryDequeue(oldStream, out var stale) && stale == null && !source.DetachAuthority(oldStream, true) && !source.TryResyncBaseline(oldStream), "old stream cannot consume/stop/detach/rebase new stream");
            life = Life(Sync(directory.BeginAsync(assignment, GoActorKind.Npc, id, OriginalGameFixtures.NpcBody(npc), Stats(npc))));
            bridge.RegisterActor(npc, life); bridge.RegisterSource(npc, source);
            Check(life.Token != oldLife.Token && !directory.TryGetActorObservationSync(life, out _) && !directory.TryGetActorObservationSync(oldLife, out _), "same Unit new Go life begins without old observation");
            Reject(() => bridge.RetireActorAsync(npc, oldLife, GoActorBridgeRetireMode.WorldLifeEnded));
            Check(source.Summary.StreamId == freshStream && source.Summary.Capturing && !source.Summary.Unsynced, "stale life cleanup does not withdraw current source");
            Check(!Sync(bridge.PumpAsync()).Closed && !Sync(bridge.PumpObservationsAsync(4)).Closed, "new stream/new life accepted on same assignment");
        }
        survivor.AddUnitAggro(AggroKind.Etc, npc, 5); npc.AddUnitAggro(AggroKind.Etc, survivor, 1);
        if (cycle == 0)
        {
            Reject(() => bridge.RetireActorAsync(npc, life, GoActorBridgeRetireMode.ReplicaOnly));
            Check(!npc.GameActorLifeEnded && survivor.HasExactGameAggroRelationship(npc), "ReplicaOnly dependency reject preserves canonical rows");
        }
        Check(!Sync(bridge.PumpAsync()).Closed, "incoming canonical dependency published");
        // This extra ordinary NPC is explicitly outside bridge membership.
        // Retirement cannot claim global cleanup; the original exact-reference
        // cleanup API must still be able to remove its old relationship later.
        Npc? unscopedObserver = null;
        if (cycle == 0)
        {
            unscopedObserver = OriginalGameFixtures.Npc(world, 0x334455);
            unscopedObserver.AddUnitAggro(AggroKind.Etc, npc, 4);
        }
        Task<GoWorldThreatFactsPumpResult>? interrupted = null;
        if (cycle is 0 or 1)
        {
            if (cycle == 0) Check(source.RequestCurrentSnapshot(source.Summary.StreamId), "fresh sample for held facts ACK");
            var held = proxy.Arm(cycle == 0 ? GoWorldThreatFactsProtocolWire.AckOpcode : GoActorObservationProtocolWire.AckOpcode, life);
            if (cycle == 0) interrupted = bridge.PumpAsync();
            else interrupted = bridge.PumpObservationsAsync(4).ContinueWith(t =>
                new GoWorldThreatFactsPumpResult(t.GetAwaiter().GetResult().AcknowledgedActors, 0,
                    t.Result.Busy, t.Result.Closed, t.Result.Error), TaskScheduler.Default);
            Sync(held.ContinueWith(_ => true, TaskScheduler.Default));
            Check(!interrupted.IsCompleted, "actual Go " + (cycle == 0 ? "facts" : "observation") + " ACK held before retirement");
        }
        var stream = source.Summary.StreamId; var retirement = bridge.RetireActorAsync(npc, life, GoActorBridgeRetireMode.WorldLifeEnded);
        tasks.Add(retirement);
        npc.Delete();
        Check(world.GetUnit(id) == null && ReferenceEquals(world.GetUnit(survivor.ObjId), survivor), "original Npc.Delete removes only retired World membership before RETIRE await");
        Check(npc.GameActorLifeEnded && npc.HasWorldAggroAuthority && npc.GameAggroFacts == null && npc.AggroTable.IsEmpty &&
            !survivor.HasExactGameAggroRelationship(npc) && Authorities == 1 && !source.Summary.AuthorityAttached && !source.Summary.Capturing, "World cleanup/fence/reservation release synchronous before Task await");
        if (cycle is 0 or 1)
        {
            Check(!retirement.IsCompleted && Sync(bridge.PumpObservationsAsync()).Busy && !bridge.Summary.Closed && directory.TryGetReady(assignment.Endpoint, out _), "membership barrier waits old ACK without closing assignment");
            proxy.Release(); Check(!Sync(interrupted!).Closed, "expected pump interruption does not close healthy transport");
        }
        var ended = Sync(retirement);
        Check(ended.Retired && ended.Life == life && ended.SourceStream == stream && !bridge.Summary.Pumping &&
            bridge.Summary.ActorBindings == 3 && bridge.Summary.Sources == 1 && !directory.TryGetLive(assignment.Endpoint, id, out _), "RETIRE ACK terminal and capacity physically released");
        Check(directory.TryGetLive(assignment.Endpoint, survivor.ObjId, out var remaining) && GoWorldDirectLifeHandle.From(remaining) == survivorLife &&
            directory.TryGetLive(assignment.Endpoint, p1.ObjId, out _) && directory.TryGetLive(assignment.Endpoint, p2.ObjId, out _), "other original lives survive");
        var beforeRelays = relays;
        OriginalGameFixtures.Direct(npc, survivor, 9);
        Check(npc.AggroTable.IsEmpty && relays == beforeRelays, "ended reference cannot return to legacy or recreate aggro");
        Reject(() => npc.AttachGameAggroFacts(new(16, 8)));
        Check(!source.TryStopCapturing(stream) && !source.DetachAuthority(stream, true) && Authorities == 1, "duplicate old source cleanup cannot release another authority");
        Check(!Sync(bridge.PumpAsync()).Closed, "survivor full snapshots restore diagnostics without baseline reset");
        if (unscopedObserver != null)
        {
            Check(unscopedObserver.HasExactGameAggroRelationship(npc), "outside-cohort relationship is not falsely claimed globally cleaned");
            unscopedObserver.ClearAggroOfUnit(npc);
            Check(unscopedObserver.AggroTable.IsEmpty, "exact old SourceEnded relationship remains explicitly cleanable");
        }

        var freshId = cycle % 2 == 0 ? id : 0x112244u + (uint)cycle;
        var fresh = OriginalGameFixtures.Npc(world, freshId); world.AddObject(fresh);
        Check(ReferenceEquals(world.GetUnit(freshId), fresh), "fresh Unit registers in original World after old deletion");
        var freshBody = OriginalGameFixtures.NpcBody(fresh);
        var freshLife = Life(Sync(directory.BeginAsync(assignment, GoActorKind.Npc, freshId, freshBody, Stats(fresh))));
        if (freshId == id) Check(freshLife.SnapshotSha256 == firstDigest, "new Unit same ID can have identical admission bytes");
        Check(freshLife.Token != life.Token, "new Unit requires fresh World token");
        if (unscopedObserver != null)
        {
            unscopedObserver.AddUnitAggro(AggroKind.Etc, fresh, 6);
            unscopedObserver.ClearAggroOfUnit(npc);
            Check(unscopedObserver.HasExactGameAggroRelationship(fresh) && unscopedObserver.AggroTable[freshId].DirectAggro == 6, "old reference cannot clear new Unit same ID even on legacy owner without Source");
            unscopedObserver.ClearAggroOfUnit(fresh);
            Check(unscopedObserver.AggroTable.IsEmpty, "exact fresh relationship cleanup succeeds");
        }
        if (freshId == id) Reject(() => bridge.RegisterActor(npc, freshLife));
        bridge.RegisterActor(fresh, freshLife); var freshSource = fresh.AttachGameAggroFacts(new(16, 8)); bridge.RegisterSource(fresh, freshSource);
        Check(!directory.TryGetActorObservationSync(freshLife, out _) && !Sync(bridge.PumpAsync()).Closed && !Sync(bridge.PumpObservationsAsync(4)).Closed, "fresh NPC new Go life/baseline/sample on reused authorized slot");
        var freshRetire = bridge.RetireActorAsync(fresh, freshLife, GoActorBridgeRetireMode.WorldLifeEnded); tasks.Add(freshRetire);
        fresh.Delete(); Check(world.GetUnit(freshId) == null, "fresh original Npc.Delete precedes RETIRE await"); Sync(freshRetire);
        Check(Authorities == 1 && !Sync(bridge.PumpAsync()).Closed && !bridge.Summary.Closed, "fresh NPC retirement preserves survivor source");
        records.Add(new { cycle, oldLife = life, freshLife, freshId, counts = bridge.Summary, authorityCount = Authorities, survivorRows = Rows(survivor), tasks = tasks.Count });
        return new([new(npc), new(fresh)], [new(source), new(freshSource)], tasks.ToArray());
    }

    static async Task Run(string binary, string output)
    {
        Directory.CreateDirectory(output); var world = OriginalGameFixtures.Initialize();
        var npc2 = OriginalGameFixtures.Npc(world, 0x223344); world.AddObject(npc2);
        Check(ReferenceEquals(world.GetUnit(npc2.ObjId), npc2), "survivor is genuinely registered in original World");
        var p1 = OriginalGameFixtures.Player(world, new()); var p2 = OriginalGameFixtures.Player(world, new(), 1699); p2.Id++;
        var endpoint = new GoActorEndpoint(129, 7); var directory = new GoPrivateActorDirectory([endpoint], 25000, GoActorProfile.WorldStateV4);
        using var network = new GoPrivateActorNetwork(IPAddress.Loopback, 38092, directory, new() { ActorCapacity = 4, ReceiptTimeout = TimeSpan.FromSeconds(4), HelloTimeout = TimeSpan.FromSeconds(3) }); network.Start();
        await using var proxy = new LifecycleTcpProxy(38093, 38092); proxy.Start();
        var spawn = new { spawner_id = 100200u, spawner_type = 9075u, template_id = 0xf0e1d2c3u, scale = 1.25f, x = -123.25f, y = 456.5f, z = 78.125f };
        var config = Path.Combine(output, "actors-lifecycle.json");
        File.WriteAllText(config, JsonSerializer.Serialize(new { profile = "go-private-world-state-lab-v4", world_endpoint = "127.0.0.1:38093", handshake_timeout_ms = 2000, write_timeout_ms = 2000, read_timeout_ms = 30000,
            world_threat_facts_limits = new { max_owners = 4, max_rows_per_owner = 8, max_relations = 16 }, catalog = new { path = "/catalog.zgpack", sha256 = "62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485" },
            zones = new[] { new { zone_id = 129, instance_id = 7, capacity = 4, reuse_npc_slots = true, expected_npc_spawns = new[] { spawn, spawn } } } }));
        using var process = new Process { StartInfo = new(binary) { UseShellExecute = false, RedirectStandardOutput = true, RedirectStandardError = true } };
        process.StartInfo.ArgumentList.Add("--lab-actor-config"); process.StartInfo.ArgumentList.Add(config); process.StartInfo.ArgumentList.Add("--run-seconds"); process.StartInfo.ArgumentList.Add("20");
        if (!process.Start()) throw new Exception("Go reusable NPC worker failed to start"); var stdout = process.StandardOutput.ReadToEndAsync(); var stderr = process.StandardError.ReadToEndAsync();
        GoWorldThreatFactsWorldBridge? bridge = null;
        var oldZone = WorldIntegration.ZoneAuthority; var oldRelay = WorldIntegration.RelayNpcAggroToZone;
        try
        {
            Check(Authorities == 0, "previous authority regressions leave no reservation");
            var assignment = await Wait(directory.WaitForAssignmentAsync(endpoint));
            var nl = Life(await Wait(directory.BeginAsync(assignment, GoActorKind.Npc, npc2.ObjId, OriginalGameFixtures.NpcBody(npc2), Stats(npc2))));
            var pl1 = Life(await Wait(directory.BeginAsync(assignment, GoActorKind.Player, p1.ObjId, OriginalGameFixtures.PlayerBody(p1), Stats(p1))));
            var pl2 = Life(await Wait(directory.BeginAsync(assignment, GoActorKind.Player, p2.ObjId, OriginalGameFixtures.PlayerBody(p2), Stats(p2))));
            bridge = new(directory, assignment, new(7, 7, 129), 4, 2); bridge.RegisterActor(npc2, nl); bridge.RegisterActor(p1, pl1); bridge.RegisterActor(p2, pl2);
            var source = npc2.AttachGameAggroFacts(new(16, 8)); bridge.RegisterSource(npc2, source);
            npc2.AddUnitAggro(AggroKind.Etc, p1, 3); npc2.AddUnitAggro(AggroKind.Etc, p2, 11);
            Check(!(await Wait(bridge.PumpAsync())).Closed, "surviving owner canonical components published");
            Reject(() => bridge.RetireActorAsync(p1, pl1, GoActorBridgeRetireMode.ReplicaOnly));
            Check(p1.GameActorLifeEnded == false && npc2.HasExactGameAggroRelationship(p1), "Player dependency reject changes no Game state");
            WorldIntegration.ZoneAuthority = true; WorldIntegration.RelayNpcAggroToZone = _ => relays++;
            var outcomes = new List<WeakOutcome>();
            for (var cycle = 0; cycle < 8; cycle++) outcomes.Add(Churn(cycle, world, directory, assignment, bridge, proxy, npc2, nl, pl1, pl2));
            var completed = outcomes.SelectMany(value => value.KeptCompletedTasks).ToArray();
            for (var gc = 0; gc < 8; gc++) { GC.Collect(); GC.WaitForPendingFinalizers(); GC.Collect(); await Task.Delay(20); }
            Check(outcomes.All(value => value.Units.All(w => !w.TryGetTarget(out _)) && value.Sources.All(w => !w.TryGetTarget(out _))), "old Units/Sources collectible with completed retirement Tasks and live bridge/survivors retained");
            Check(completed.All(task => task.IsCompletedSuccessfully) && Authorities == 1 && bridge.Summary.ActorBindings == 3 && bridge.Summary.Sources == 1, "churn exceeds historical maxBindings without reservation/binding leak");
            Check(npc2.AggroTable[p1.ObjId].DirectAggro == 3 && npc2.AggroTable[p2.ObjId].DirectAggro == 11 && relays == 0, "survivor canonical rows unchanged/no native relay");
            await Wait(bridge.RetireActorAsync(p1, pl1, GoActorBridgeRetireMode.WorldLifeEnded));
            Check(!npc2.HasExactGameAggroRelationship(p1) && npc2.AggroTable[p2.ObjId].DirectAggro == 11, "source removal preserves the other Player row");
            Check(!(await Wait(bridge.PumpAsync())).Closed && directory.TryGetReady(endpoint, out var same) && same == assignment, "same epoch/assignment survives source retirement");
            await Wait(bridge.RetireActorAsync(p2, pl2, GoActorBridgeRetireMode.WorldLifeEnded));
            var survivorRetire = bridge.RetireActorAsync(npc2, nl, GoActorBridgeRetireMode.WorldLifeEnded);
            npc2.Delete(); Check(world.GetUnit(npc2.ObjId) == null, "survivor original World deletion"); await Wait(survivorRetire);
            Check(Authorities == 0 && bridge.Summary.ActorBindings == 0 && bridge.Summary.Sources == 0 && !(await Wait(bridge.PumpObservationsAsync())).Closed, "all retired without Directory.Stop and authorities returned to zero");
            GC.KeepAlive(completed); GC.KeepAlive(outcomes); GC.KeepAlive(npc2); GC.KeepAlive(p1); GC.KeepAlive(p2); GC.KeepAlive(bridge); GC.KeepAlive(directory);
            await process.WaitForExitAsync().WaitAsync(TimeSpan.FromSeconds(28)); Check(process.ExitCode == 0, "Go own-duration exits normally");
            File.WriteAllText(Path.Combine(output, "lifecycle.json"), JsonSerializer.Serialize(new { passed = true, checks, npcWorldEnds = 17, playerWorldEnds = 2, cycles = 8, keptCompletedTasks = completed.Length, records,
                scope = "Original Units/Npc/writers and current bridge/Game with reusable private Go NPC slots; weakref roots controlled, no Zone RAM/AI/gameplay-total claim" }));
        }
        finally
        {
            proxy.Release(); WorldIntegration.ZoneAuthority = oldZone; WorldIntegration.RelayNpcAggroToZone = oldRelay;
            if (!process.HasExited) { process.Kill(); await process.WaitForExitAsync(); }
            File.WriteAllText(Path.Combine(output, "go-lifecycle.jsonl"), await stdout); File.WriteAllText(Path.Combine(output, "go-lifecycle.stderr.log"), await stderr);
            File.WriteAllText(Path.Combine(output, "lifecycle-frames.json"), JsonSerializer.Serialize(proxy.Frames));
            File.WriteAllText(Path.Combine(output, "current-methods.json"), JsonSerializer.Serialize(new[] {
                Method(typeof(Unit).GetMethod(nameof(Unit.AddUnitAggro))!), Method(typeof(Unit).GetMethod(nameof(Unit.TryFinalizeGameActorLife))!),
                Method(typeof(GoWorldThreatFactsWorldBridge).GetMethod(nameof(GoWorldThreatFactsWorldBridge.RetireActorAsync))!),
                Method(typeof(Npc).GetMethod(nameof(Npc.Delete))!),
                Method(typeof(AAEmu.Game.Models.Game.World.GameObject).GetMethod("Delete")!),
                Method(typeof(AAEmu.Game.Models.Game.World.WorldInstance).GetMethod("AddObject")!),
                Method(typeof(AAEmu.Game.Models.Game.World.WorldInstance).GetMethod("RemoveObject")!) }));
            if (bridge != null) await bridge.DisposeAsync();
        }
    }

    // Fault isolation is deliberate: a callback failure closes this replica,
    // whereas the preceding churn must preserve its healthy assignment.
    static async Task ReentrantClear(string binary, string output)
    {
        Directory.CreateDirectory(output); var world = OriginalGameFixtures.Initialize();
        var owner = OriginalGameFixtures.Npc(world); var other = OriginalGameFixtures.Npc(world, 0x223344);
        var endpoint = new GoActorEndpoint(129, 7); var directory = new GoPrivateActorDirectory([endpoint], 26000, GoActorProfile.WorldStateV4);
        using var network = new GoPrivateActorNetwork(IPAddress.Loopback, 38094, directory, new() { ActorCapacity = 2, ReceiptTimeout = TimeSpan.FromSeconds(3) }); network.Start();
        var spawn = new { spawner_id = 100200u, spawner_type = 9075u, template_id = 0xf0e1d2c3u, scale = 1.25f, x = -123.25f, y = 456.5f, z = 78.125f };
        var config = Path.Combine(output, "actors-reentrant.json");
        File.WriteAllText(config, JsonSerializer.Serialize(new { profile = "go-private-world-state-lab-v4", world_endpoint = "127.0.0.1:38094", handshake_timeout_ms = 2000, write_timeout_ms = 2000, read_timeout_ms = 10000,
            world_threat_facts_limits = new { max_owners = 2, max_rows_per_owner = 8, max_relations = 16 }, catalog = new { path = "/catalog.zgpack", sha256 = "62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485" },
            zones = new[] { new { zone_id = 129, instance_id = 7, capacity = 2, reuse_npc_slots = true, expected_npc_spawns = new[] { spawn, spawn } } } }));
        using var process = new Process { StartInfo = new(binary) { UseShellExecute = false, RedirectStandardOutput = true, RedirectStandardError = true } };
        process.StartInfo.ArgumentList.Add("--lab-actor-config"); process.StartInfo.ArgumentList.Add(config); process.StartInfo.ArgumentList.Add("--run-seconds"); process.StartInfo.ArgumentList.Add("10");
        if (!process.Start()) throw new Exception("reentrant Go worker start"); var stdout = process.StandardOutput.ReadToEndAsync(); var stderr = process.StandardError.ReadToEndAsync();
        GoWorldThreatFactsWorldBridge? bridge = null;
        var oldZone = WorldIntegration.ZoneAuthority; var oldClear = WorldIntegration.RelayCombatClearedToZone;
        var callbacks = 0;
        try
        {
            Check(Authorities == 0, "fault case starts without authority reservations");
            var assignment = await Wait(directory.WaitForAssignmentAsync(endpoint));
            var ol = Life(await Wait(directory.BeginAsync(assignment, GoActorKind.Npc, owner.ObjId, OriginalGameFixtures.NpcBody(owner), Stats(owner))));
            var sl = Life(await Wait(directory.BeginAsync(assignment, GoActorKind.Npc, other.ObjId, OriginalGameFixtures.NpcBody(other), Stats(other))));
            bridge = new(directory, assignment, new(7, 7, 129), 2, 2); bridge.RegisterActor(owner, ol); bridge.RegisterActor(other, sl);
            var source = owner.AttachGameAggroFacts(new(8, 8)); bridge.RegisterSource(owner, source);
            var otherSource = other.AttachGameAggroFacts(new(8, 8)); bridge.RegisterSource(other, otherSource);
            owner.AddUnitAggro(AggroKind.Etc, other, 7); other.AddUnitAggro(AggroKind.Etc, owner, 5);
            Check(!(await Wait(bridge.PumpAsync())).Closed, "fault case publishes original canonical row first");
            owner.IsInBattle = true; WorldIntegration.ZoneAuthority = true;
            WorldIntegration.RelayCombatClearedToZone = id =>
            {
                if (id != owner.ObjId) return;
                callbacks++; Check(owner.GameActorLifeEnding && !owner.GameActorLifeEnded, "ENDING fence precedes original combat-cleared callback");
                owner.AddUnitAggro(AggroKind.Etc, other, 99); other.AddUnitAggro(AggroKind.Etc, owner, 99);
                owner.CopyAggroFrom(other); other.CopyAggroFrom(owner); owner.ApplyAggroReset(1, 1, 1, 99);
                OriginalGameFixtures.Direct(owner, other, 99); OriginalGameFixtures.Direct(other, owner, 99);
                Check(owner.AggroTable.IsEmpty && other.AggroTable.IsEmpty, "reentrant Add/Copy/Reset/Effect cannot reattach ENDING relationships");
                Reject(() => owner.AttachGameAggroFacts(new(8, 8)));
                throw new InvalidOperationException("intentional original combat-cleared callback failure");
            };
            var retirement = bridge.RetireActorAsync(owner, ol, GoActorBridgeRetireMode.WorldLifeEnded);
            try { await Wait(retirement); throw new Exception("missing callback failure"); }
            catch (AggregateException) { checks++; }
            Check(callbacks == 1 && owner.GameActorLifeEnded && !owner.GameActorLifeEnding && owner.HasWorldAggroAuthority && owner.GameAggroFacts == null &&
                owner.AggroTable.IsEmpty && other.AggroTable.IsEmpty && !source.Summary.AuthorityAttached && otherSource.Summary.AuthorityAttached && Authorities == 1, "callback failure finalized exact source once without resurrected rows or releasing the survivor reservation");
            Check(bridge.Summary.Closed && !retirement.IsCompletedSuccessfully, "fault is not published as successful retirement");
            await process.WaitForExitAsync().WaitAsync(TimeSpan.FromSeconds(6)); Check(process.ExitCode == 1, "failed replica closes actual Go peer");
            File.WriteAllText(Path.Combine(output, "reentrant-clear.json"), JsonSerializer.Serialize(new { passed = true, callbacks,
                owner.GameActorLifeEnded, owner.GameActorLifeEnding, authorityCount = Authorities, ownerRows = Rows(owner), otherRows = Rows(other), bridge = bridge.Summary,
                scope = "Original Npc.ClearAllAggro/Unit combat-cleared transport callback; deliberate callback failure, not a gameplay manager substitute" }));
        }
        finally
        {
            WorldIntegration.ZoneAuthority = oldZone; WorldIntegration.RelayCombatClearedToZone = oldClear;
            if (!process.HasExited) { process.Kill(); await process.WaitForExitAsync(); }
            File.WriteAllText(Path.Combine(output, "go-reentrant.jsonl"), await stdout); File.WriteAllText(Path.Combine(output, "go-reentrant.stderr.log"), await stderr);
            if (bridge != null) await bridge.DisposeAsync();
            network.Stop();
            if (bridge != null) bridge.DetachGameAuthorityAfterQuiescence();
            Check(Authorities == 0, "fault replica cleanup releases its remaining stopped source");
        }
    }
    public static async Task Main(string[] args)
    {
        Directory.CreateDirectory(args[1]);
        await CurrentAuthorityRegression.Run(args[0], Path.Combine(args[1], "authority-current"));
        await MirrorRecovery.Run(args[0], Path.Combine(args[1], "recovery-current"));
        await Run(args[0], args[1]);
        await ReentrantClear(args[0], Path.Combine(args[1], "reentrant-clear"));
        await QuarantineRepair(args[0], Path.Combine(args[1], "quarantine-repair"));
        Console.WriteLine(JsonSerializer.Serialize(new { passed = true, lifecycleChecks = checks }));
    }
}
