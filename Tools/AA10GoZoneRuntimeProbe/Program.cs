using System.Collections.Concurrent;
using System.Diagnostics;
using System.Net;
using System.Net.Sockets;
using System.Reflection;
using System.Runtime.CompilerServices;
using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Commons.Network;
using AAEmu.Commons.Network.Core;
using AAEmu.Game;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.World;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Relay;
using AAEmu.World.Core.Relay.GoActors;
using AAEmu.World.Core.Zone;

// Only original packet handlers, factory, Unit methods and production Go run
// here. Content/manager dictionaries and the serial World scheduler are DATA
// seams; there is no DB/login/Main, visibility consumer or productive scheduler.
static class Probe
{
    static int checks, observedBirths;
    static readonly JsonSerializerOptions Json = new() { WriteIndented = true };
    static readonly List<object> ledger = [];
    static readonly List<WeakReference> retiredUnits = [], retiredSources = [];
    static readonly List<Task> retainedRetirements = [];
    static readonly Dictionary<uint, HashSet<GoWorldDirectLifeHandle>> recordedLives = [];
    sealed class Identity(long value) { internal long Value = value; }
    static readonly ConditionalWeakTable<Unit, Identity> identities = new();
    static long nextIdentity;
    static long IdentityOf(Unit unit) => identities.GetValue(unit, _ => new(Interlocked.Increment(ref nextIdentity))).Value;
    static int Authorities => (int)typeof(WorldIntegration).GetField("_gameAggroFactsAuthorities", BindingFlags.NonPublic | BindingFlags.Static)!.GetValue(null)!;
    static void Check(bool condition, string why) { if (!condition) throw new Exception(why); checks++; }
    static async Task WaitUntil(Func<bool> value, string why)
    {
        var deadline = Stopwatch.StartNew();
        while (!value()) { if (deadline.Elapsed > TimeSpan.FromSeconds(6)) throw new TimeoutException(why); await Task.Delay(5); }
        checks++;
    }
    static async Task Reject(Func<Task> operation, string why)
    {
        try { await operation().WaitAsync(TimeSpan.FromSeconds(5)); }
        catch (Exception e) when (e is InvalidOperationException or IOException or OperationCanceledException) { checks++; return; }
        throw new Exception("expected rejection: " + why);
    }
    static GoActorEndpoint Endpoint(uint instance) => new(129, instance);
    static GoZoneBackendMapping Mapping(uint instance) => new(129, instance, instance, instance, 129, instance);
    static string Hash(byte[] bytes) => Convert.ToHexString(SHA256.HashData(bytes)).ToLowerInvariant();
    static void Save(string path, object value) => File.WriteAllText(path, JsonSerializer.Serialize(value, Json));
    // Explicit wire names for the production JSONL control API.
    static object Control(GoZoneBackendTicket t, int slot, ulong? generation = null) => new {
        command = "request_birth", owner_zone_id = t.Key.OwnerZoneId, normal_instance_id = t.Key.JoinInstanceId,
        actor_instance_id = t.ActorAssignment.Endpoint.InstanceId, runtime_world_id = t.Mapping.RuntimeWorldId,
        transform_instance_id = t.Mapping.TransformInstanceId, spatial_zone_id = t.Mapping.SpatialZoneId,
        world_spawn_route_instance_id = t.Mapping.WorldSpawnRouteInstanceId, normal_session_id = t.NormalSessionId,
        generation = generation ?? t.Generation, control_serial = t.ControlSerial, actor_epoch = t.ActorAssignment.Epoch, slot };

    static void Config(string path, int normalPort, int actorPort, bool both)
    {
        var spawn = new { spawner_id = 100200u, spawner_type = 9075u, template_id = RuntimeGameFixtures.TemplateId,
            scale = 1.25f, x = -123.25f, y = 456.5f, z = 78.125f };
        var instances = both ? new uint[] { 7, 8 } : new uint[] { 7 };
        Save(path, new { profile = "go-zone-runtime-lab-v1", normal_endpoint = "127.0.0.1:" + normalPort,
            actor_endpoint = "127.0.0.1:" + actorPort, handshake_timeout_ms = 5000, write_timeout_ms = 2000,
            read_timeout_ms = 30000, birth_timeout_ms = 5000, max_held_bytes = 16384,
            world_threat_facts_limits = new { max_owners = 4, max_rows_per_owner = 8, max_relations = 16 },
            catalog = new { path = "/catalog.zgpack", sha256 = "62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485" },
            zones = instances.Select(i => new { owner_zone_id = 129, normal_instance_id = i, actor_instance_id = i,
                runtime_world_id = i, transform_instance_id = i, spatial_zone_id = 129, world_spawn_route_instance_id = i,
                capacity = 2, expected_npc_spawns = new[] { spawn, spawn } }).ToArray() });
    }

    static async Task<ZoneConnection> ExactJoined(Server server, GoZoneBackendProtocolHandler handler, uint instance)
    {
        ZoneConnection? found = null;
        await WaitUntil(() => {
            var values = server.GetSessions().Select(s => handler.TryGetConnection(s, out var c) ? c : null)
                .Where(c => c != null && c.ZoneId == 129 && c.InstanceId == instance && c.State == ZoneConnectionState.Joined).ToArray();
            if (values.Length != 1) return false;
            found = values[0];
            return ReferenceEquals(ZoneSession.Instance.GetJoinedByZoneInstance(129, instance), found);
        }, "original Join finishes and exact logical index agrees");
        return found!;
    }
    static async Task<GoZoneBackendOwner> Bind(RuntimeWorkerProcess worker, uint instance,
        GoZoneBackendReservation reservation, GoZoneBackendRegistry registry, GoPrivateActorDirectory directory,
        Server server, GoZoneBackendProtocolHandler handler)
    {
        await worker.WaitFor("runtime_transports_ready", instance);
        var normal = await ExactJoined(server, handler, instance);
        var assignment = await directory.WaitForAssignmentAsync(Endpoint(instance)).WaitAsync(TimeSpan.FromSeconds(5));
        Check(normal.LoadedAtUtc == null && normal.Units.Count == 0, "Joined never implies Loaded/population");
        var owner = registry.Bind(reservation, normal, directory, assignment);
        await worker.Control(owner.Ticket.Activation);
        await worker.WaitFor("owner_activated", instance);
        await worker.WaitWhere(e => e.GetProperty("kind").GetString() == "bootstrap" &&
            e.GetProperty("normal_instance_id").GetUInt32() == instance &&
            e.GetProperty("summary").GetProperty("Bootstrap").GetProperty("complete").GetBoolean(), "original complete bootstrap");
        Check(owner.Summary.Live == 0 && owner.Summary.Births == 0, "no automatic birth before explicit request");
        return owner;
    }
    static (Npc Npc, GoWorldDirectLifeHandle Life) Live(GoZoneBackendOwner owner, WorldInstance world, uint? except = null)
    {
        var candidates = world.GetAllUnits().OfType<Npc>().Where(n => n.ObjId != except && owner.TryGetNpc(n.ObjId, out _, out _)).ToArray();
        if (candidates.Length != 1) throw new Exception("expected one exact live NPC candidate");
        var npc = candidates[0]; Check(owner.TryGetNpc(npc.ObjId, out var exact, out var life) && ReferenceEquals(npc, exact), "manager, World index and owner share ONE NPC");
        return (npc, life);
    }
    static async Task DuplicateJoin(string output, GoZoneBackendOwner owner, Npc survivor,
        WorldInstance world, FixtureWorldDispatcher dispatch, RuntimeTcpProxy normal,
        GoPrivateActorDirectory directory)
    {
        var original = normal.Frames.Single(f => f.Direction == "go_to_world" && f.Opcode == 0 && f.ObservedInstanceId == 7);
        var frame = Convert.FromHexString(original.Hex);
        var indexed = ZoneSession.Instance.GetJoinedByZoneInstance(129, 7)
            ?? throw new Exception("duplicate Join requires its genuine indexed normal peer");
        Check(indexed.State == ZoneConnectionState.Joined, "duplicate Join starts with a genuine joined normal index");
        await owner.DrainAsync();
        var summary = owner.Summary; var authorities = Authorities;
        using var duplicate = new TcpClient { NoDelay = true };
        await duplicate.ConnectAsync(IPAddress.Loopback, 38112);
        await duplicate.GetStream().WriteAsync(frame);
        var eof = false; var rejection = "EOF";
        try { eof = await duplicate.GetStream().ReadAsync(new byte[1]).AsTask().WaitAsync(TimeSpan.FromSeconds(4)) == 0; }
        catch (IOException) { eof = true; rejection = "socket reset"; }
        Check(eof, "second real TCP peer replaying the original Join receives no bootstrap reply");
        var ready = directory.TryGetReady(Endpoint(7), out var current);
        Check(ReferenceEquals(ZoneSession.Instance.GetJoinedByZoneInstance(129, 7), indexed) &&
            ready && current == owner.Ticket.ActorAssignment,
            "duplicate logical Join cannot replace the live normal index/H4 assignment");
        await dispatch.Dispatch(() => Check(ReferenceEquals(world.GetUnit(survivor.ObjId), survivor) &&
            owner.Summary == summary && Authorities == authorities,
            "duplicate peer neither resets nor deletes original World population/authority"));
        Save(Path.Combine(output, "duplicate-join-replay.json"), new { original_frame_sequence = original.Sequence,
            original_connection_serial_observational = original.ConnectionSerial, original_full_frame_hex = original.Hex,
            replayed_full_frame_hex = Convert.ToHexString(frame).ToLowerInvariant(), eof, rejection,
            key = owner.Ticket.Key, normal_session_id = indexed.Id, preserved_exact_index_reference = true,
            preserved_world_unit_identity = IdentityOf(survivor), preserved_actor_assignment = current,
            scope = "second real peer, duplicate logical Join; not a SessionId hash-collision seam or an old-ticket test" });
    }
    static void RecordBirth(string scenario, int cycle, GoZoneBackendOwner owner, Npc npc, GoWorldDirectLifeHandle life,
        RuntimeTcpProxy normal, RuntimeTcpProxy actor, int freeIds)
    {
        var normalBodies = normal.Frames.Where(f => f.Direction == "world_to_go" && f.Opcode == 2 && f.ObservedInstanceId == owner.Ticket.Key.JoinInstanceId)
            .Select(f => Convert.FromHexString(f.Hex)[4..]).Where(b => GoActorDigest.Hash(b) == life.SnapshotSha256).ToArray();
        var actorBodies = actor.Frames.Where(f => f.Direction == "world_to_go" && f.Opcode == 2 && f.ObservedInstanceId == owner.Ticket.Mapping.RuntimeWorldId)
            .Select(f => Convert.FromHexString(f.Hex)[4..]).Where(b => GoActorDigest.Hash(b) == life.SnapshotSha256).ToArray();
        Check(normalBodies.Length > 0 && actorBodies.Length > 0 && normalBodies[^1].SequenceEqual(actorBodies[^1]), "normal WZ2 and H4 body are BYTE EXACT");
        Check(GoActorDigest.Hash(normalBodies[^1]) == life.SnapshotSha256, "BEGIN life SHA matches single original body");
        Check(npc.TemplateId == RuntimeGameFixtures.TemplateId && npc.GameAggroFacts != null && npc.HasWorldAggroAuthority && !npc.GameActorLifeEnded,
            "original factory NPC has early canonical facts authority");
        observedBirths++;
        if (!recordedLives.TryGetValue(npc.ObjId, out var lives)) recordedLives[npc.ObjId] = lives = [];
        Check(lives.Add(life), "one RecordBirth observation per exact admitted life");
        ledger.Add(new { scenario, cycle, id = npc.ObjId, identity = IdentityOf(npc), life, template = npc.TemplateId,
            normal_body_sha256 = Hash(normalBodies[^1]), actor_body_sha256 = Hash(actorBodies[^1]),
            source_stream = npc.GameAggroFacts!.Summary.StreamId, free_ids = freeIds, ticket = owner.Ticket.Activation,
            observed_new_world_object = true, creation_path = "original MirrorZoneNpcSpawn -> NpcManager.Create -> scoped before-Spawn hook" });
    }

    [MethodImpl(MethodImplOptions.NoInlining)]
    static async Task Churn(int cycle, RuntimeWorkerProcess worker, GoZoneBackendOwner owner, Npc survivor,
        WorldInstance world, FixtureWorldDispatcher dispatch, RuntimeGameFixtures.Context data,
        RuntimeTcpProxy normal, RuntimeTcpProxy actor)
    {
        var current = await dispatch.Read(() => Live(owner, world, survivor.ObjId));
        var id = current.Npc.ObjId; var identity = IdentityOf(current.Npc); var source = current.Npc.GameAggroFacts!;
        var free = await dispatch.Read(() => RuntimeGameFixtures.FreeIds(data.ObjectIds));
        var held = actor.Arm("go_to_world", GoActorProtocolWire.ReceiptOpcode, Endpoint(7));
        var task = owner.RetireNpcAsync(owner.Ticket, current.Npc, current.Life); retainedRetirements.Add(task);
        await held.WaitAsync(TimeSpan.FromSeconds(5));
        Check(!task.IsCompleted, "RETIRE task remains pending until exact ACK");
        await dispatch.Dispatch(() => {
            Check(world.GetUnit(id) == null && current.Npc.GameActorLifeEnded && current.Npc.GameAggroFacts == null, "original delete and authority release BEFORE held ACK");
            Check(RuntimeGameFixtures.FreeIds(data.ObjectIds) == free + 1, "World releases object ID exactly once before ACK");
            Check(ReferenceEquals(world.GetUnit(survivor.ObjId), survivor), "other original World NPC survives retirement");
        });
        actor.Release(); await task.WaitAsync(TimeSpan.FromSeconds(5)); await owner.DrainAsync();
        await worker.Control(Control(owner.Ticket, 1));
        await WaitUntil(() => owner.Summary.Live == 2, "replacement original factory birth");
        var fresh = await dispatch.Read(() => Live(owner, world, survivor.ObjId));
        Check(fresh.Npc.ObjId == id && !ReferenceEquals(fresh.Npc, current.Npc) && fresh.Life.Token != current.Life.Token,
            "released ID reused by NEW original NPC/new token, never old reference");
        await Reject(() => owner.RetireNpcAsync(owner.Ticket, current.Npc, fresh.Life), "old Unit cannot retire new life on same ID");
        await dispatch.Dispatch(() => {
            Check(IdentityOf(fresh.Npc) != identity && RuntimeGameFixtures.FreeIds(data.ObjectIds) == free, "one allocation balances exactly one release");
            RecordBirth("churn", cycle, owner, fresh.Npc, fresh.Life, normal, actor, free);
        });
        retiredUnits.Add(new(current.Npc)); retiredSources.Add(new(source));
        ledger.Add(new { scenario = "retirement", cycle, id, identity, life = current.Life, ended_before_ack = true,
            original_world_delete = true, world_release_count = 1, retained_task = true });
    }

    static async Task Scenario(string name, string binary, string output, bool both, string failure,
        RuntimeGameFixtures.Context data, FixtureWorldDispatcher dispatch, GoZoneBackendRegistry registry,
        GoPrivateActorDirectory directory, GoZoneBackendProtocolHandler handler, Server server,
        RuntimeTcpProxy normal, RuntimeTcpProxy actor, ConcurrentDictionary<GoZoneBackendKey, GoZoneBackendReservation> selections,
        GoZoneBackendTicket? priorTicket)
    {
        Directory.CreateDirectory(output);
        var instances = both ? new uint[] { 7, 8 } : new uint[] { 7 };
        foreach (var i in instances) selections[new(129, i)] = registry.Reserve(new(129, i), i == 7 ? data.First : data.Second,
            Mapping(i), dispatch.Dispatch, new(Capacity: 2, QueueCapacity: 16, OutboxCapacity: 16, MaxRows: 8));
        var config = Path.Combine(output, "actors-runtime.json"); Config(config, 38113, 38115, both);
        var freeBefore = await dispatch.Read(() => RuntimeGameFixtures.FreeIds(data.ObjectIds));
        var birthsBefore = observedBirths;
        var checksBefore = checks; var ledgerBefore = ledger.Count;
        var normalStart = normal.Frames.Length; var actorStart = actor.Frames.Length;
        await using var worker = new RuntimeWorkerProcess(binary, config, output, failure == "" ? 18 : 20);
        var owners = new List<GoZoneBackendOwner>();
        try
        {
            foreach (var i in instances) owners.Add(await Bind(worker, i, selections[new(129, i)], registry, directory, server, handler));
            Check(await dispatch.Read(() => !data.First.GetAllUnits().Any() && !data.Second.GetAllUnits().Any()), "two actual Worlds remain empty until request");
            var first = owners[0];
            if (priorTicket is { } old)
            {
                Check(first.Ticket.Generation > old.Generation && first.Ticket.ActorAssignment.Epoch > old.ActorAssignment.Epoch, "rejoin exact key gets new generation and epoch");
                await worker.Control(Control(old, 0)); await worker.WaitFor("control_rejected", 7);
                Check(first.Summary.Births == 0, "old peer ticket cannot birth into new generation");
            }
            await worker.Control(Control(first.Ticket, 0, first.Ticket.Generation + 1));
            await worker.WaitWhere(e => e.GetProperty("kind").GetString() == "control_rejected" && e.GetProperty("normal_instance_id").GetUInt32() == 7,
                "stale scalar control rejected");
            Check(first.Summary.Births == 0 && RuntimeGameFixtures.FreeIds(data.ObjectIds) == freeBefore, "bad ticket does not call factory/allocate ID");

            if (failure == "")
            {
                var heldActor = actor.Arm("world_to_go", 2, Endpoint(7));
                await worker.Control(Control(first.Ticket, 0)); await heldActor.WaitAsync(TimeSpan.FromSeconds(5));
                await worker.WaitFor("normal_birth_matched", 7);
                await dispatch.Dispatch(() => {
                    var pending = data.First.GetAllUnits().OfType<Npc>().Single();
                    Check(pending.GameAggroFacts != null && pending.HasWorldAggroAuthority && first.Summary.Live == 0,
                        "normal-first factory object has authority before H4 body/ACK");
                });
                actor.Release(); await WaitUntil(() => first.Summary.Live == 1, "normal-first ACK publishes live");
                var survivor = await dispatch.Read(() => Live(first, data.First));
                await dispatch.Dispatch(() => RecordBirth(name, 0, first, survivor.Npc, survivor.Life, normal, actor, RuntimeGameFixtures.FreeIds(data.ObjectIds)));
                var heldNormal = normal.Arm("world_to_go", 2, Endpoint(7));
                await worker.Control(Control(first.Ticket, 1)); await heldNormal.WaitAsync(TimeSpan.FromSeconds(5));
                var heldEvent = await worker.WaitFor("actor_birth_held", 7);
                Check(heldEvent.GetProperty("summary").GetProperty("HeldBytes").GetInt32() > 0 && first.Summary.Live == 1,
                    "H4-first retains bounded body without publishing second NPC");
                normal.Release(); await WaitUntil(() => first.Summary.Live == 2, "normal completion ACK routed to ACTOR");
                var second = await dispatch.Read(() => Live(first, data.First, survivor.Npc.ObjId));
                await dispatch.Dispatch(() => RecordBirth(name, 1, first, second.Npc, second.Life, normal, actor, RuntimeGameFixtures.FreeIds(data.ObjectIds)));
                foreach (var owner in owners.Skip(1))
                {
                    for (var slot = 0; slot < 2; slot++) { await worker.Control(Control(owner.Ticket, slot)); await WaitUntil(() => owner.Summary.Live == slot + 1, "second instance original birth"); }
                    await dispatch.Dispatch(() => {
                        foreach (var npc in data.Second.GetAllUnits().OfType<Npc>()) {
                            Check(owner.TryGetNpc(npc.ObjId, out var exact, out var life) && ReferenceEquals(npc, exact), "second runtime exact manager identity");
                            RecordBirth(name, 2, owner, npc, life, normal, actor, RuntimeGameFixtures.FreeIds(data.ObjectIds));
                        }
                    });
                }
                await dispatch.Dispatch(() => {
                    survivor.Npc.AddUnitAggro(AggroKind.Etc, second.Npc, 37);
                    Check(survivor.Npc.AggroTable.Count == 1 && Authorities == 4, "canonical real World aggro and four facts owners");
                });
                foreach (var owner in owners) await owner.PumpWorldAsync();
                await DuplicateJoin(output, first, survivor.Npc, data.First, dispatch, normal, directory);
                // Do not retain old Unit/Source through locals of this long task.
                second = default;
                for (var cycle = 0; cycle < 8; cycle++) await Churn(cycle, worker, first, survivor.Npc, data.First, dispatch, data, normal, actor);
                await first.PumpWorldAsync();
                await dispatch.Dispatch(() => Check(survivor.Npc.AggroTable.IsEmpty && Authorities == 4,
                    "retiring source purges survivor row without ending survivor authority"));
                for (var i = 0; i < 3; i++) { GC.Collect(); GC.WaitForPendingFinalizers(); GC.Collect(); await Task.Delay(10); }
                Check(retiredUnits.All(w => !w.IsAlive) && retiredSources.All(w => !w.IsAlive), "retired Units/Sources collectible while completed Tasks and survivors remain live");
                Check(retainedRetirements.Count == 8 && retainedRetirements.All(t => t.IsCompletedSuccessfully), "retained completed retirement Tasks hold no old Unit graph");
                await worker.WaitForExit(0, 25); // own deadline closes normally; never close World TCP early.
            }
            else
            {
                await worker.Control(Control(first.Ticket, 0)); await WaitUntil(() => first.Summary.Live == 1, "negative case starts with actual original live NPC");
                var current = await dispatch.Read(() => Live(first, data.First));
                await dispatch.Dispatch(() => RecordBirth(name, 0, first, current.Npc, current.Life, normal, actor, RuntimeGameFixtures.FreeIds(data.ObjectIds)));
                if (failure == "normal_eof") normal.BreakLink(Endpoint(7));
                else if (failure == "actor_eof")
                {
                    var exactNormal = ZoneSession.Instance.GetJoinedByZoneInstance(129, 7);
                    Check(exactNormal != null, "actor-loss case starts with exact indexed normal peer");
                    actor.BreakLink(Endpoint(7));
                    await WaitUntil(() => !directory.TryGetReady(Endpoint(7), out _), "real actor EOF revokes Directory assignment");
                    await WaitUntil(() => !ReferenceEquals(ZoneSession.Instance.GetJoinedByZoneInstance(129, 7), exactNormal),
                        "actor loss also removes exact normal peer");
                    // Root's Go failfast may concurrently close normal. The
                    // recorded owner reason exposes the winning notification;
                    // no claim that only one callback path ran is made.
                }
                else
                {
                    Check(recordedLives[current.Npc.ObjId].Count >= 2, "ID-only replay target has an earlier distinct life on the reused ID");
                    // A VALID legacy shape constructed with the original Bc
                    // writer/parser. Explicit injection, not captured Go output.
                    var packet = new PacketStream(); packet.WriteBc(current.Npc.ObjId); packet.Write(250);
                    var raw = packet.GetBytes(); var parsed = ZwRemoveNpcParser.TryParse(raw);
                    Check(raw.Length == 7 && parsed?.NpcId == current.Npc.ObjId && parsed?.RemoveDelayMilliseconds == 250,
                        "legacy remove body is original U24+i32delay, seven bytes");
                    await normal.InjectToWorld(Endpoint(7), GoActorProtocolWire.Frame(3, raw),
                        "constructed valid legacy7B ID-only late remove after ID reuse; no life authority");
                }
                await worker.WaitForExit(1, 10);
            }
            foreach (var owner in owners) { await WaitUntil(() => owner.Summary.Closed, "disconnect revokes owner and finishes local cleanup"); await owner.DrainAsync(); }
            await dispatch.Dispatch(() => {
                Check(!data.First.GetAllUnits().Any() && !data.Second.GetAllUnits().Any() && Authorities == 0, "both channels loss drains original World population/authority");
                Check(RuntimeGameFixtures.FreeIds(data.ObjectIds) == freeBefore, "all World ID releases balanced exactly once");
            });
            Check(owners.All(o => o.Summary.Live == 0 && o.Summary.Births == 0) && directory.Summary.LiveActors == 0, "single owner store purged, no ghost duplicate NPC");
            Save(Path.Combine(output, "scenario-result.json"), new { passed = true, scenario = name,
                checks = checks - checksBefore, cumulative_checks = checks,
                expected_exit = failure == "" ? 0 : 1, tickets = owners.Select(o => o.Ticket.Activation), owners = owners.Select(o => o.Summary),
                free_before = freeBefore, free_after = RuntimeGameFixtures.FreeIds(data.ObjectIds), authority_count = Authorities,
                observed_new_world_objects = observedBirths - birthsBefore, birth_ledger_scope = "RecordBirth entries only, original factory path + World identity; not an instrumented global Create counter",
                weak_units = retiredUnits.Select(w => w.IsAlive), weak_sources = retiredSources.Select(w => w.IsAlive),
                held_order_scope = "normal-first and H4-first by original Join/Hello scope", gameplay_ready = false });
            if (name == "scenario-main") SavedTicket = first.Ticket;
        }
        finally
        {
            normal.Release(); actor.Release();
            foreach (var owner in owners) owner.Revoke("fixture final cleanup");
            foreach (var owner in owners) await owner.DrainAsync().WaitAsync(TimeSpan.FromSeconds(6));
            Save(Path.Combine(output, "normal-frames.json"), normal.Frames.Skip(normalStart).ToArray());
            Save(Path.Combine(output, "actor-frames.json"), actor.Frames.Skip(actorStart).ToArray());
            Save(Path.Combine(output, "birth-ledger.json"), ledger.Skip(ledgerBefore).ToArray());
        }
    }
    static GoZoneBackendTicket SavedTicket;
    static void Methods(string output)
    {
        var types = new[] { typeof(WorldIntegration), typeof(AAEmu.Game.Core.Managers.UnitManagers.NpcManager), typeof(Npc), typeof(Unit), typeof(WorldInstance), typeof(GoZoneBackendOwner) };
        var names = new HashSet<string> { "CreateGoZoneBackendNpcLab", "MirrorZoneNpcSpawn", "BuildGoZoneBackendNpcBodyLab", "DeleteGoZoneBackendNpcLab", "Create", "CreateCore", "Spawn", "Delete", "AddObject", "RemoveObject", "RetireNpcAsync", "AddUnitAggro" };
        Save(Path.Combine(output, "current-methods.json"), types.SelectMany(t => t.GetMethods(BindingFlags.Public | BindingFlags.NonPublic | BindingFlags.Static | BindingFlags.Instance | BindingFlags.DeclaredOnly)
            .Where(m => names.Contains(m.Name)).Select(m => new { type = t.FullName, method = m.ToString(), token = m.MetadataToken,
                mvid = m.Module.ModuleVersionId, il_sha256 = Hash(m.GetMethodBody()?.GetILAsByteArray() ?? []),
                assembly_sha256 = Hash(File.ReadAllBytes(m.Module.Assembly.Location)) })).ToArray());
    }
    static async Task<int> Main(string[] args)
    {
        if (args.Length != 2) throw new ArgumentException("production Go ELF and output directory required");
        if (Environment.GetEnvironmentVariable("AAEMU_ZONE_OBJID_HOLD_MS") != "0")
            throw new InvalidOperationException("This immediate-reuse fixture requires its explicit hold=0 lab environment; default60s is not tested");
        var output = args[1]; Directory.CreateDirectory(output);
        var data = RuntimeGameFixtures.Initialize(); using var dispatch = new FixtureWorldDispatcher();
        var directory = new GoPrivateActorDirectory([Endpoint(7), Endpoint(8)], 41000, GoActorProfile.WorldStateV4);
        using var network = new GoPrivateActorNetwork(IPAddress.Loopback, 38114, directory,
            new() { ActorCapacity = 2, ReceiptTimeout = TimeSpan.FromSeconds(6), HelloTimeout = TimeSpan.FromSeconds(5) }); network.Start();
        await using var registry = new GoZoneBackendRegistry(ZoneSession.Instance);
        var selections = new ConcurrentDictionary<GoZoneBackendKey, GoZoneBackendReservation>();
        var handler = new GoZoneBackendProtocolHandler(registry, (_, key) => selections.TryGetValue(key, out var exact) ? exact : throw new InvalidOperationException("unprovisioned exact Join key"));
        using var server = handler.CreateServer(IPAddress.Loopback, 38112); server.Start();
        await using var normal = new RuntimeTcpProxy(38113, 38112, "normal"); normal.Start();
        await using var actor = new RuntimeTcpProxy(38115, 38114, "actor"); actor.Start();
        try
        {
            Methods(output);
            await Scenario("scenario-main", args[0], Path.Combine(output, "scenario-main"), true, "", data, dispatch, registry, directory, handler, server, normal, actor, selections, null);
            await Scenario("scenario-normal-eof", args[0], Path.Combine(output, "scenario-normal-eof"), true, "normal_eof", data, dispatch, registry, directory, handler, server, normal, actor, selections, SavedTicket);
            await Scenario("scenario-actor-eof", args[0], Path.Combine(output, "scenario-actor-eof"), true, "actor_eof", data, dispatch, registry, directory, handler, server, normal, actor, selections, SavedTicket);
            await Scenario("scenario-id-only-remove", args[0], Path.Combine(output, "scenario-id-only-remove"), false, "id_only", data, dispatch, registry, directory, handler, server, normal, actor, selections, SavedTicket);
            Save(Path.Combine(output, "result.json"), new { passed = true, checks, processes = 4, cycles = 8, retained_tasks = retainedRetirements.Count,
                normal_connections = normal.Frames.Where(f => f.Opcode == 0 && f.Direction == "go_to_world").Select(f => f.ConnectionSerial).Distinct().Count(),
                actor_connections = actor.Frames.Where(f => f.Opcode == GoActorProtocolWire.HelloOpcode && f.Direction == "go_to_world").Select(f => f.ConnectionSerial).Distinct().Count(),
                scope = "original normal bootstrap + original relay/factory + same-body H4 + controlled failures; no ZoneLoaded/movement/AI/productive scheduler" });
            Console.WriteLine("PASS zone runtime original factory: " + checks + " checks"); return 0;
        }
        finally { normal.Release(); actor.Release(); server.Stop(); network.Stop(); }
    }
}
