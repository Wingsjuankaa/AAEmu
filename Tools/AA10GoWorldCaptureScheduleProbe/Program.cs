using System.Diagnostics;
using System.Net;
using System.Text.Json;
using AAEmu.Commons.Network;
using AAEmu.Commons.Network.Core;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.World;
using AAEmu.World.Core.Network;
using AAEmu.World.Core.Relay.GoActors;
using AAEmu.World.Core.Zone;

static partial class Probe
{
    static int checks;
    static readonly JsonSerializerOptions Json = new() { WriteIndented = true };
    static void Check(bool ok, string why) { if (!ok) throw new Exception(why); Interlocked.Increment(ref checks); }
    static void Save(string path, object value) => File.WriteAllText(path, JsonSerializer.Serialize(value, Json));
    static async Task Until(Func<bool> predicate, string why)
    {
        var timer = Stopwatch.StartNew();
        while (!predicate()) { if (timer.Elapsed > TimeSpan.FromSeconds(6)) throw new TimeoutException(why); await Task.Delay(5); }
        Interlocked.Increment(ref checks);
    }
    static void Reject<T>(Action action, string why) where T : Exception
    { try { action(); } catch (T) { Interlocked.Increment(ref checks); return; } throw new Exception(why); }
    static GoActorEndpoint Endpoint(uint instance) => new(129, instance);
    static GoZoneBackendMapping Mapping(uint instance) => new(129, instance, instance, instance, 129, instance);
    static readonly GoZoneWorldCaptureOptions Options = new(TimeSpan.FromMilliseconds(80), 1, TimeSpan.FromSeconds(3));
    readonly record struct Birth(uint Id, GoWorldDirectLifeHandle Life, JsonElement GoReference);

    sealed class Scene : IAsyncDisposable
    {
        internal readonly RuntimeGameFixtures.Context Data;
        internal readonly OriginalGuardData.Provision? Original;
        internal readonly uint SpatialZoneId;
        internal readonly bool WholeJourney;
        internal readonly bool WorldMutations;
        internal readonly bool FactoryMainWorld;
        internal readonly WorldInstance[] AllWorlds;
        internal GoZoneBackendOwner[] Owners { get; private set; } = [];
        internal uint PrimaryRuntime => Data.First.Id;
        internal WorldInstance? OtherWorld => AllWorlds.Length > 1 ? AllWorlds[1] : null;
        internal readonly FixtureWorldDispatcher World;
        internal MutationActionHold? PendingMutationHold;
        internal MutationTeardownHold? PendingTeardownHold;
        internal int CleanupRejectionsRemaining, CleanupRejectionCount;
        internal readonly TaskCompletionSource<object> CleanupRejected = new(TaskCreationOptions.RunContinuationsAsynchronously);
        internal readonly GoPrivateActorDirectory Directory;
        internal readonly Dictionary<GoZoneBackendKey, GoZoneBackendReservation> Reservations = [];
        internal readonly List<GoZoneWorldCaptureSchedule> Schedules = [];
        internal readonly List<object> Observations = [];
        internal readonly List<object> Controls = [];
        internal readonly HashSet<GoZoneWorldCaptureSchedule> ExpectedFaults = [];
        internal TaskCompletionSource<bool>? DispatchBlock;
        internal TaskCompletionSource<bool>? DispatchEntered;
        internal TaskCompletionSource<bool>? DispatchRelease;
        internal uint DispatchTarget;
        internal readonly string Output;
        internal GoPrivateActorNetwork Network = null!;
        internal GoZoneBackendRegistry Registry = null!;
        internal GoZoneBackendProtocolHandler Handler = null!;
        internal Server NormalServer = null!;
        internal ActionsTcpProxy Normal = null!, Actor = null!;
        internal RuntimeWorkerProcess Worker = null!;
        bool workerDisposed;
        bool originalSchedulerStarted;
        internal GoZoneBackendOwner First = null!, Second = null!;

        internal Scene(string output, OriginalGuardData.Provision? original = null, bool wholeJourney = false, bool worldMutations = false,
            WorldInstance[]? actualWorlds = null, bool factoryMainWorld = false)
        {
            Output = output; System.IO.Directory.CreateDirectory(output);
            Original = original;
            WholeJourney = wholeJourney;
            WorldMutations = worldMutations;
            FactoryMainWorld = factoryMainWorld;
            // Choosing original DATA must precede any synthetic initializer:
            // FormulaManager has process-wide loaded state.
            Data = original?.WorldData ?? RuntimeGameFixtures.Initialize();
            AllWorlds = actualWorlds ?? [Data.First, Data.Second];
            DispatchTarget = PrimaryRuntime;
            if (factoryMainWorld)
                Check(wholeJourney && worldMutations && AllWorlds.Length == 1 &&
                    ReferenceEquals(AllWorlds[0], Data.First) && PrimaryRuntime == 0 && Data.Second == null &&
                    Data.Worlds.GetWorlds().Length == 1 && ReferenceEquals(Data.Worlds.GetWorld(0), AllWorlds[0]),
                    "factory scene has exactly one actual indexed Main0 World, with a null legacy Context.Second adapter");
            if (worldMutations)
            {
                Check(AllWorlds.All(w => w.MutationGate != null),
                    "mutation exclusion is selected at construction for every actual World");
                Check(typeof(WorldInstance).GetConstructor(new[] { typeof(WorldTemplate), typeof(uint), typeof(bool), typeof(uint) }) != null &&
                    typeof(WorldInstance).GetProperty(nameof(WorldInstance.MutationGate))!.SetMethod == null,
                    "legacy constructor remains public and the constructed gate has no hot-attach setter");
                World = new(action => WorldMutationGate.Run(Data.First, action));
            }
            else World = new();
            SpatialZoneId = original?.SpatialZoneId ?? 129;
            Directory = new(AllWorlds.Select(w => SceneEndpoint(w.Id)).ToArray(), 68000,
                wholeJourney ? GoActorProfile.SceneV6 : GoActorProfile.WorldActionsV5);
        }
        internal GoActorEndpoint SceneEndpoint(uint instance) => new(checked((int)SpatialZoneId), instance);
        internal GoZoneBackendMapping SceneMapping(uint instance) => new(SpatialZoneId, instance, instance, instance, SpatialZoneId, instance);
        internal async Task Open(string binary, int seconds, int expectedNpcSlots = 2)
        {
            if (expectedNpcSlots is < 1 or > 2) throw new ArgumentOutOfRangeException(nameof(expectedNpcSlots));
            Network = new(IPAddress.Loopback, 38412, Directory, new() {
                ActorCapacity = 2, HelloTimeout = TimeSpan.FromSeconds(5), ReceiptTimeout = TimeSpan.FromSeconds(5), ActionTimeout = TimeSpan.FromSeconds(5) });
            Network.Start();
            Registry = new(ZoneSession.Instance);
            foreach (var world in AllWorlds)
                Reservations[new(SpatialZoneId, world.Id)] = Registry.Reserve(new(SpatialZoneId, world.Id), world, SceneMapping(world.Id), a => DispatchProvisioned(world.Id, a), new(Capacity: 2, MaxRows: 8));
            Handler = new(Registry, (_, key) => Reservations[key]);
            NormalServer = Handler.CreateServer(IPAddress.Loopback, 38410); NormalServer.Start();
            Normal = new(38411, 38410, "normal", WholeJourney ? 16384 : 2048); Normal.Start();
            Actor = new(38413, 38412, "actor", WholeJourney ? 16384 : 2048); Actor.Start();
            var config = Path.Combine(Output, "runtime-capture.json");
            var spawn = new { spawner_id = Original?.SpawnerId ?? 100200u, spawner_type = Original?.SpawnerType ?? 9075u,
                template_id = Original?.TemplateId ?? RuntimeGameFixtures.TemplateId, scale = Original?.Scale ?? 1.25f,
                x = Original?.LocalSpawn.X ?? -64.125f, y = Original?.LocalSpawn.Y ?? 456.5f, z = Original?.LocalSpawn.Z ?? 78.125f,
                heading = Original?.Heading ?? 0f };
            var configuration = new { profile = "go-zone-actions-lab-v1", normal_endpoint = "127.0.0.1:38411", actor_endpoint = "127.0.0.1:38413",
                handshake_timeout_ms = 5000, write_timeout_ms = 2000, read_timeout_ms = WholeJourney ? 180000 : 60000, birth_timeout_ms = 5000,
                action_timeout_ms = 5000, max_held_bytes = 16384,
                world_threat_facts_limits = new { max_owners = 4, max_rows_per_owner = 8, max_relations = 16 },
                catalog = new { path = "/catalog.zgpack", sha256 = Original == null ? "62cc7387c641d78ba2676d0aadda65471494ee1b5ebedf0652738bb3ea5a8485" : "3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7" },
                zones = AllWorlds.Select(w => w.Id).Select(i => new { owner_zone_id = SpatialZoneId, normal_instance_id = i, actor_instance_id = i,
                    runtime_world_id = i, transform_instance_id = i, spatial_zone_id = SpatialZoneId, world_spawn_route_instance_id = i,
                    capacity = 2, expected_npc_spawns = Enumerable.Repeat(spawn, expectedNpcSlots).ToArray() }).ToArray() };
            if (WholeJourney)
            {
                var node = JsonSerializer.SerializeToNode(configuration)!.AsObject();
                node["profile"] = "go-zone-scene-lab-v1";
                node["scene"] = JsonSerializer.SerializeToNode(WholeJourneyConfiguration());
                Save(config, node);
            }
            else Save(config, configuration);
            Worker = new(binary, config, Output, seconds, WholeJourney ? 16384 : 4096);
            await BindActualOwners();
            if (WholeJourney)
            {
                TaskManager.Instance.Start(); TickManager.Instance.Initialize();
                originalSchedulerStarted = true;
            }
        }
        async Task BindActualOwners()
        {
            Owners = [];
            foreach (var world in AllWorlds)
            {
                await Bind(world.Id);
            }
            if (FactoryMainWorld)
            {
                Check(Owners.Length == 1 && First.Ticket.Key.OwnerZoneId == 179 && First.Ticket.Mapping.RuntimeWorldId == 0 &&
                    First.Ticket.Mapping.TransformInstanceId == 0 && First.Ticket.Mapping.WorldSpawnRouteInstanceId == 0 &&
                    First.Ticket.ActorAssignment.Endpoint == SceneEndpoint(0) && First.Ticket.Key.JoinInstanceId == 0 && Second == null,
                    "factory scene binds exactly one real owner and its normal/runtime mapping is Main0");
                Save(Path.Combine(Output, "main-world-bootstrap.json"), new { actual_world_ids = AllWorlds.Select(w => w.Id).ToArray(),
                    actual_owner_tickets = Owners.Select(o => o.Ticket).ToArray(), legacy_Context_Second = "null, not a second World or owner",
                    factory = Original!.SourceDiagnostics, indexed_world_ids = Data.Worlds.GetWorlds().Select(w => w.Id).ToArray(),
                    MainWorld_exact = ReferenceEquals(Data.Worlds.MainWorld, Data.First),
                    original_factory_manager_types = new[] { Data.First.SphereQuestManager.GetType().FullName, Data.First.SpawnManager.GetType().FullName,
                        Data.First.GimmickManager.GetType().FullName, Data.First.SlaveManager.GetType().FullName,
                        Data.First.MateManager.GetType().FullName, Data.First.TransferManager.GetType().FullName },
                    original_tasks_before_scheduler_start = TaskManager.Instance.GetQueueCount() });
            }
        }
        internal async Task<GoZoneBackendOwner> Bind(uint instance)
        {
            await Worker.WaitFor("runtime_transports_ready", instance);
            ZoneConnection? exact = null;
            await Until(() => {
                var candidates = NormalServer.GetSessions().Select(s => Handler.TryGetConnection(s, out var c) ? c : null)
                    .Where(c => c != null && c.ZoneId == SpatialZoneId && c.InstanceId == instance && c.State == ZoneConnectionState.Joined).ToArray();
                if (candidates.Length != 1) return false; exact = candidates[0];
                return ReferenceEquals(ZoneSession.Instance.GetJoinedByZoneInstance(SpatialZoneId, instance), exact);
            }, "original exact joined connection before capture bind");
            var assignment = await Directory.WaitForAssignmentAsync(SceneEndpoint(instance)).WaitAsync(TimeSpan.FromSeconds(5));
            var owner = Registry.Bind(Reservations[new(SpatialZoneId, instance)], exact!, Directory, assignment);
            // Register the actual owner before network activation can fail, so
            // cleanup joins even a partially activated membership before stop.
            Owners = [.. Owners, owner];
            if (Owners.Length == 1) First = owner;
            else if (Owners.Length == 2) Second = owner;
            await Control(owner.Ticket.Activation);
            await Worker.WaitFor("owner_activated", instance);
            await Worker.WaitWhere(e => e.GetProperty("kind").GetString() == "bootstrap" && e.GetProperty("normal_instance_id").GetUInt32() == instance &&
                e.GetProperty("summary").GetProperty("Bootstrap").GetProperty("complete").GetBoolean(), "original bootstrap completes");
            return owner;
        }
        internal async Task RestartWorker(string binary)
        {
            await Worker.DisposeAsync(); // Preserve first JSONL before replacing the process reference.
            workerDisposed = true;
            await Until(() => AllWorlds.All(w => ZoneSession.Instance.GetJoinedByZoneInstance(SpatialZoneId, w.Id) == null),
                "old exact normal indices removed before new peer");
            foreach (var world in AllWorlds)
                Reservations[new(SpatialZoneId, world.Id)] = Registry.Reserve(new(SpatialZoneId, world.Id), world, SceneMapping(world.Id), a => DispatchProvisioned(world.Id, a), new(Capacity: 2, MaxRows: 8));
            var next = Path.Combine(Output, "new-ticket-worker"); System.IO.Directory.CreateDirectory(next);
            Worker = new(binary, Path.Combine(Output, "runtime-capture.json"), next, 4);
            workerDisposed = false;
            await BindActualOwners();
        }
        internal Task Control(object value) { Controls.Add(value); return Worker.Control(value); }
        static string? OriginalGoClosureMethod(Action provisioned, string method = "ExecuteActionAsync")
        {
            // The productive reservation wraps the original closure in its own
            // World gate. Inspect identity only; always invoke that WHOLE wrapper.
            if (provisioned.Method.DeclaringType?.DeclaringType != typeof(GoZoneBackendReservation) || provisioned.Target == null)
                return null;
            var field = provisioned.Target.GetType().GetField("action",
                System.Reflection.BindingFlags.Instance | System.Reflection.BindingFlags.Public | System.Reflection.BindingFlags.NonPublic);
            if (field?.GetValue(provisioned.Target) is not Action inner ||
                inner.Method.DeclaringType?.DeclaringType != typeof(GoZoneBackendOwner) ||
                !inner.Method.Name.StartsWith("<" + method + ">", StringComparison.Ordinal)) return null;
            return inner.Method.DeclaringType.FullName + "." + inner.Method.Name;
        }
        async Task DispatchProvisioned(uint runtime, Action action)
        {
            if (WorldMutations)
            {
                var world = AllWorlds.SingleOrDefault(w => w.Id == runtime) ??
                    throw new InvalidOperationException("unprovisioned mutation World");
                var cleanupMethod = runtime == Data.First.Id ? OriginalGoClosureMethod(action, "CleanupAsync") : null;
                if (cleanupMethod != null && Interlocked.CompareExchange(ref CleanupRejectionsRemaining, 0, 1) == 1)
                {
                    Interlocked.Increment(ref CleanupRejectionCount);
                    CleanupRejected.TrySetResult(new { runtime, cleanup_method = cleanupMethod,
                        before_Action_and_World_gate = true, any_gate_entered = WorldMutationGate.IsAnyEnteredByCurrentThread,
                        timestamp_ticks = Stopwatch.GetTimestamp() });
                    throw new InjectedCleanupDispatchFailure();
                }
                var originalGoMethod = runtime == Data.First.Id ? OriginalGoClosureMethod(action) : null;
                var hold = originalGoMethod != null
                    ? Interlocked.Exchange(ref PendingMutationHold, null) : null;
                var teardown = originalGoMethod != null
                    ? Interlocked.Exchange(ref PendingTeardownHold, null) : null;
                if (hold != null && teardown != null) throw new InvalidOperationException("only one World callback hold is admitted");
                await WorldMutationGate.Dispatch(world, () => {
                    if (teardown != null) teardown.Run(world, action, originalGoMethod!);
                    else if (hold != null) hold.Run(world, action, originalGoMethod!);
                    else action();
                });
                return;
            }
            var block = runtime == DispatchTarget ? Interlocked.Exchange(ref DispatchBlock, null) : null;
            if (block != null) { DispatchEntered!.TrySetResult(true); await block.Task; }
            await World.Dispatch(action);
        }
        internal async Task<Birth> Spawn(GoZoneBackendOwner owner, int slot, int occurrence)
        {
            var raw = JsonSerializer.SerializeToElement(owner.Ticket.Activation);
            var command = raw.EnumerateObject().ToDictionary(p => p.Name, p => (object?)p.Value.Clone());
            command["command"] = "request_birth"; command["slot"] = slot; await Control(command);
            var e = await Worker.WaitFor("birth_committed", owner.Ticket.Key.JoinInstanceId, occurrence);
            var reference = e.GetProperty("actor").GetProperty("Actor").GetProperty("Ref").Clone(); var id = reference.GetProperty("ID").GetUInt32();
            await Until(() => owner.TryGetNpc(id, out _, out _), "factory birth available after actual receipt");
            return await World.Read(() => {
                Check(owner.TryGetNpc(id, out var npc, out var life) && ReferenceEquals(npc.ParentWorld.GetUnit(id), npc), "original factory/owner/index share one NPC");
                Check(npc.ParentWorld.Id == owner.Ticket.Key.JoinInstanceId && npc.Transform.InstanceId == npc.ParentWorld.Id,
                    "normal/runtime instance IDs are exact actual World IDs, with no alias inference");
                return new Birth(id, life, reference);
            });
        }
        internal GoZoneWorldCaptureSchedule Start(GoZoneBackendOwner owner, GoZoneWorldCaptureOptions? options = null, TimeProvider? time = null)
        { var schedule = owner.StartCaptureSchedule(owner.Ticket, options ?? Options, time); Schedules.Add(schedule); return schedule; }
        internal int ObservationCount(uint instance) => Actor.Frames.Count(f => f.Opcode == GoActorObservationProtocolWire.ObservationOpcode &&
            f.Direction == "world_to_go" && f.ObservedInstanceId == instance);
        internal async Task Record(string phase)
        {
            object[] units;
            if (WorldMutations)
            {
                var snapshots = new List<object>();
                foreach (var w in AllWorlds)
                    WorldMutationGate.Run(w, () => snapshots.Add(new { runtime = w.Id,
                        units = w.GetAllUnits().OfType<Npc>().Select(n => new { n.ObjId, n.Hp, n.Mp,
                            x = n.Transform.World.Position.X, y = n.Transform.World.Position.Y, z = n.Transform.World.Position.Z,
                            n.GameActorLifeEnded }).ToArray() }));
                units = snapshots.ToArray();
            }
            else units = await World.Read(() => AllWorlds.Select(w => (object)new { runtime = w.Id,
                units = w.GetAllUnits().OfType<Npc>().Select(n => new { n.ObjId, n.Hp, n.Mp,
                    x = n.Transform.World.Position.X, y = n.Transform.World.Position.Y, z = n.Transform.World.Position.Z,
                    n.GameActorLifeEnded }).ToArray() }).ToArray());
            Observations.Add(new { phase, timestamp_ticks = Stopwatch.GetTimestamp(), timestamp_frequency = Stopwatch.Frequency, units,
                first = First.Summary, second = Second?.Summary, schedules = Schedules.Select(s => s.Summary).ToArray(),
                actual_owners = Owners.Select(o => o.Summary).ToArray() });
        }
        internal async Task AssertWorldsEmpty()
        {
            if (!WorldMutations)
            {
                await World.Dispatch(() => Check(AllWorlds.All(w => !w.GetAllUnits().Any()), "original cleanup removes all indexed Units"));
                return;
            }
            foreach (var world in AllWorlds)
                WorldMutationGate.Run(world, () => Check(!world.GetAllUnits().Any(), "exact World gate observes empty cleanup"));
        }
        internal async Task Finish(int exit)
        {
            await Worker.WaitForExit(exit, 20);
            await Until(() => Owners.All(o => o.Summary.Closed), "all actual owners terminal after current peer close");
            foreach (var owner in Owners) await owner.DrainAsync();
            await AssertWorldsEmpty();
        }
        public async ValueTask DisposeAsync()
        {
            var failures = new List<Exception>();
            DispatchRelease?.TrySetResult(true);
            Normal?.Release(); Actor?.Release();
            foreach (var s in Schedules) s.Stop();
            foreach (var owner in Owners)
                try { owner.Revoke("capture fixture cleanup"); } catch (Exception e) { failures.Add(e); }
            foreach (var s in Schedules) try { await s.DisposeAsync(); } catch (Exception e) { if (!ExpectedFaults.Contains(s)) failures.Add(e); }
            var allOwnerDrainsSucceeded = true;
            foreach (var owner in Owners)
                try { await owner.DrainAsync(); } catch (Exception e) { allOwnerDrainsSucceeded = false; failures.Add(e); }
            var ownersAfterDrain = Owners.Select(o => o.Summary).ToArray();
            // Summary.Error also contains the normal Revoke reason. The actual
            // cleanup barrier is successful Drain plus terminal Closed.
            var activePlayerSessionLeases = Registry?.PlayerSessionCount ?? 0;
            var mayDisposeFactoryWorld = allOwnerDrainsSucceeded && ownersAfterDrain.All(o => o.Closed) && activePlayerSessionLeases == 0;
            if (FactoryMainWorld && mayDisposeFactoryWorld)
                foreach (var world in AllWorlds)
                    try { world.Dispose(); } catch (Exception e) { failures.Add(e); }
            else if (FactoryMainWorld)
                failures.Add(new InvalidOperationException("Factory World retained: owner or Player session cleanup has not successfully joined"));
            if (originalSchedulerStarted || FactoryMainWorld)
            {
                try { await TaskManager.Instance.StopAsync(CancellationToken.None); }
                catch (Exception e) { failures.Add(e); }
                finally { TickManager.Instance.Stop(); originalSchedulerStarted = false; }
            }
            if (FactoryMainWorld)
                Save(Path.Combine(Output, "main-world-lifecycle.json"), new { actual_worlds = AllWorlds.Select(w => new { w.Id,
                    w.IsDisposed, units = w.GetAllUnits().Count(), gate_present = w.MutationGate != null }).ToArray(),
                    actual_owners = Owners.Select(o => o.Summary).ToArray(), original_tasks_after_StopAsync = TaskManager.Instance.GetQueueCount(),
                    all_owner_drains_succeeded = allOwnerDrainsSucceeded, owners_after_drain = ownersAfterDrain,
                    active_Player_session_leases = activePlayerSessionLeases,
                    World_dispose_admitted = mayDisposeFactoryWorld, World_retained_for_owner_cleanup_failure = !mayDisposeFactoryWorld,
                    indexed_world_ids_after_Dispose = Data.Worlds.GetWorlds().Select(w => w.Id).ToArray(),
                    Dispose_removes_WorldManager_index_claimed = false, respawn_Join_API_claimed = false,
                    cleanup_errors = failures.Select(e => e.ToString()).ToArray() });
            Save(Path.Combine(Output, "world-observations.json"), Observations); Save(Path.Combine(Output, "controls.json"), Controls);
            if (Actor != null) Save(Path.Combine(Output, "actor-frames.json"), Actor.Frames);
            if (Normal != null) Save(Path.Combine(Output, "normal-frames.json"), Normal.Frames);
            try { if (Worker != null && !workerDisposed) await Worker.DisposeAsync(); } catch (Exception e) { failures.Add(e); }
            try { if (Registry != null) await Registry.DisposeAsync(); } catch (Exception e) { failures.Add(e); }
            try { NormalServer?.Stop(); } catch (Exception e) { failures.Add(e); }
            try { Network?.Stop(); } catch (Exception e) { failures.Add(e); }
            try { if (Normal != null) await Normal.DisposeAsync(); } catch (Exception e) { failures.Add(e); }
            try { if (Actor != null) await Actor.DisposeAsync(); } catch (Exception e) { failures.Add(e); }
            try { World.Dispose(); } catch (Exception e) { failures.Add(e); }
            if (failures.Count > 0) throw new AggregateException("capture fixture cleanup errors", failures);
        }
    }

    static async Task<int> Main(string[] args)
    {
        if (args.Length is not (3 or 4 or 6)) throw new ArgumentException("production Go ELF, output directory, mode, optional selected DATA roots required");
        var factory = args[2] is "guard-world-factory-gated" or "guard-world-factory-legacy";
        var mainWorld = args[2] == "guard-main-world";
        var teardown = args[2] is "guard-world-revoke" or "guard-world-quarantine";
        var scene = args[2] is "guard-scene" or "guard-routing" or "guard-player-move" or "guard-world-mutations" || teardown || mainWorld;
        var input = args[2] is "guard-player-move" or "guard-world-mutations" || teardown || mainWorld;
        var routing = args[2] is "guard-routing" or "guard-player-move" or "guard-world-mutations";
        var mutations = args[2] == "guard-world-mutations" || teardown || mainWorld;
        if ((args[2] == "guard-setup" || scene || factory) && args.Length != 6) throw new ArgumentException("guard modes require content, extracted assets and route paths");
        if (Environment.GetEnvironmentVariable("AAEMU_ZONE_OBJID_HOLD_MS") != "0") throw new Exception("lab hold0 explicit; default60s not accepted");
        System.IO.Directory.CreateDirectory(args[1]);
        if (factory)
        {
            Save(Path.Combine(args[1], "factory-case.json"), await OriginalGuardData.RunColdFactory(args[1], args[3], args[4],
                args[2] == "guard-world-factory-gated", Check));
            Save(Path.Combine(args[1], "result.json"), new { passed = true, mode = args[2], checks,
                cold_original_Main0_factory = true, synthetic_DATA129 = false, original_DATA = true,
                autonomous_movement = false, Go_worker_executed = false, scene_or_gameplay_executed = false,
                persistent_doodads_loaded = false, gameplay_ready = false });
            Console.WriteLine("PASS World cold factory " + args[2] + ": " + checks); return 0;
        }
        if (scene)
            await RunGuardScene(args[0], args[1], args[3], args[4], routingChecks: routing,
                playerInput: input, routePath: input ? args[5] : null, worldMutations: mutations,
                teardownCase: teardown ? args[2] : null, mainWorldFactory: mainWorld);
        else if (args[2] == "guard-setup") await RunOriginalGuardSetup(args[0], args[1], args[3], args[4], args[5]);
        else if (args[2] == "player-scene") await RunPlayerScene(args[0], args[1]);
        else if (args[2] is "eligibility" or "stop-drain") await RunSupplement(args[0], args[1], args[2], args.Length == 4 ? args[3] : "");
        else await Run(args[0], args[1], args[2]);
        Save(Path.Combine(args[1], "result.json"), new { passed = true, mode = args[2], checks,
            geometry_positive = scene ? "ConfiguredStaticSourceOnly" : "BlockedGeometry",
            autonomous_movement = scene, synthetic_DATA129 = args[2] != "guard-setup" && !scene,
            routing_APIs_tested = routing, Native_TCP_server_tested = false, Program_executed = false,
            real_Player_CS_input = input, productive_World_exclusion_tested = mutations, gameplay_ready = false,
            no_manual_movement_control = !input, no_manual_NPC_movement_control = true,
            teardown_while_gate_held = teardown, owner_quarantine_repair = args[2] == "guard-world-quarantine",
            full_positive_journey_repeated = scene && !teardown, actual_Main0_factory_journey = mainWorld });
        Console.WriteLine("PASS World capture producer " + args[2] + ": " + checks); return 0;
    }
}
