#nullable enable
using System.Diagnostics;
using System.Net;
using System.Net.Sockets;
using System.Numerics;
using System.Reflection;
using System.Runtime.InteropServices;
using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Commons.Network.Core;
using AAEmu.Commons.Utils;
using AAEmu.Game;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Core.Managers.World;
using AAEmu.Game.Core.Network.Game;
using AAEmu.Game.Core.Network.Connections;
using AAEmu.Game.Core.Network.Stream;
using AAEmu.Game.Models;
using AAEmu.Game.IO;
using AAEmu.Game.Models.Game.World;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.World.Core.Relay.GoActors;
using Microsoft.Extensions.Hosting;

// Test-only fresh-process entry into the ACTUAL application consumer. No Scene,
// OriginalGuardData, singleton installation, hook replacement or manual World disposal.
static class ApplicationBootstrap
{
    [DllImport("libc", EntryPoint = "kill", SetLastError = true)]
    static extern int Kill(int pid, int signal);
    static readonly JsonSerializerOptions Json = new() { WriteIndented = true };

    internal static async Task RunAsync(string output, Action<bool, string> check)
    {
        Directory.CreateDirectory(output);
        var multiGuard = Environment.GetEnvironmentVariable("AAEMU_ZONEGO_MULTI_GUARD") == "1";
        var repeatGuard = Environment.GetEnvironmentVariable("AAEMU_ZONEGO_REPEAT_GUARD") == "1";
        if (multiGuard && repeatGuard) throw new ArgumentException("Repeated encounters and simultaneous two-guard cohorts are distinct bounded consumers");
        var path = Path.Combine(output, "application-bootstrap.json");
        var watch = Stopwatch.StartNew();
        const int timelineLimit = 32;
        var timeline = new List<object>(timelineLimit);
        var timelineDropped = 0;
        var processId = Environment.ProcessId;
        DateTime? processStartUtc = null;
        try
        {
            using var process = Process.GetCurrentProcess();
            processStartUtc = process.StartTime.ToUniversalTime();
        }
        catch (Exception error) when (error is InvalidOperationException or System.ComponentModel.Win32Exception or PlatformNotSupportedException)
        {
            // Optional identity metadata only; the external sampler owns process metrics.
        }
        var facts = new Dictionary<string, object?> {
            ["scope"] = "actual World.Program -> Game.Program -> GameService, Linux isolated bootstrap",
            ["ApplicationStarted"] = false, ["passed"] = false, ["multi_guard"] = multiGuard, ["repeat_guard"] = repeatGuard,
            ["login_accepted"] = false, ["Character_provisioned"] = false,
            ["global_gameplay_readiness"] = false, ["functional_RAM_saving"] = false };
        Exception? primary = null;
        var cleanup = new List<Exception>();
        Task<int>? main = null;
        IHostApplicationLifetime? lifetime = null;
        CancellationToken started = default, stopping = default, stopped = default;
        GoZoneBackendHost? backend = null;
        WorldInstance? mainWorld = null;
        WorldManager? worlds = null;
        Server? game = null, stream = null;
        HostedWorkerView? workerView = null;
        int? exit = null;
        bool signalSent = false;
        var beforePlayer = WorldIntegration.PreparePlayerBackendSession;
        var beforePrepare = WorldIntegration.PrepareWorldBackends;
        var beforeStart = WorldIntegration.StartWorldBackendsBeforeGameListenersAsync;
        var beforeStop = WorldIntegration.StopWorldBackendsAfterGameSessionsAsync;

        void Save(string phase)
        {
            var seconds = watch.Elapsed.TotalSeconds; var utc = DateTime.UtcNow;
            facts["phase"] = phase; facts["seconds"] = seconds;
            if (timeline.Count < timelineLimit)
                timeline.Add(new { phase, seconds, utc, process_id = processId, process_start_utc = processStartUtc,
                    managed_memory = ObserveManagedMemory() });
            else ++timelineDropped;
            facts["timeline"] = timeline; facts["timeline_limit"] = timelineLimit; facts["timeline_dropped"] = timelineDropped;
            facts["primary_error"] = primary?.ToString();
            facts["cleanup_errors"] = cleanup.Select(e => e.ToString()).ToArray();
            facts["WorldMain_completed"] = main?.IsCompleted;
            facts["WorldMain_exit"] = exit;
            facts["ApplicationStarted"] = started.IsCancellationRequested;
            facts["ApplicationStopping"] = stopping.IsCancellationRequested;
            facts["ApplicationStopped"] = stopped.IsCancellationRequested;
            facts["signal_sent"] = signalSent;
            File.WriteAllText(path, JsonSerializer.Serialize(facts, Json));
        }
        async Task Wait(Func<bool> condition, CancellationToken ct)
        {
            while (!condition())
            {
                if (main!.IsCompleted)
                {
                    exit = await main.ConfigureAwait(false);
                    throw new InvalidOperationException("World.Program completed before the expected bootstrap observation; exit=" + exit);
                }
                await Task.Delay(25, ct).ConfigureAwait(false);
            }
        }
        async Task<int> JoinMain()
        {
            try { return await main!.WaitAsync(TimeSpan.FromSeconds(30)).ConfigureAwait(false); }
            catch (TimeoutException error)
            {
                // Preserve a failed 30s teardown deadline, but NEVER abandon
                // the real Main task or manufacture a successful kill fallback.
                cleanup.Add(error);
                Save("teardown-timeout-still-joining-real-Main");
                lifetime?.StopApplication();
                return await main!.ConfigureAwait(false);
            }
        }

        try
        {
            check(OperatingSystem.IsLinux(), "application bootstrap signal probe requires Linux");
            check(SingletonContainer.ServiceProvider == null, "fresh process has not installed fixture singleton services");
            Save("before-World.Program.Main");
            using var startup = new CancellationTokenSource(TimeSpan.FromSeconds(180));
            main = AAEmu.World.Program.Main([]);
            await Wait(() => SingletonContainer.ServiceProvider?.GetService(typeof(IHostApplicationLifetime)) is IHostApplicationLifetime,
                startup.Token).ConfigureAwait(false);
            lifetime = (IHostApplicationLifetime)SingletonContainer.ServiceProvider!.GetService(typeof(IHostApplicationLifetime))!;
            started = lifetime.ApplicationStarted; stopping = lifetime.ApplicationStopping; stopped = lifetime.ApplicationStopped;
            await Wait(() => started.IsCancellationRequested, startup.Token).ConfigureAwait(false);
            check(!main.IsCompleted && !stopping.IsCancellationRequested, "real DI lifetime reached ApplicationStarted with Main still running");
            // Startup and the live consumer are distinct bounded phases. A full
            // original data load already consumed116s in the combat run; using
            // its180s startup token also cut off a progressing original return.
            // Keep the75s per-phase journey guards and the unchanged host joins.
            var consumerSeconds = repeatGuard ? 180 : 90;
            using var consumer = new CancellationTokenSource(TimeSpan.FromSeconds(consumerSeconds));
            facts["canonical_consumer_timeout_seconds_after_ApplicationStarted"] = consumerSeconds;
            facts["startup_seconds"] = watch.Elapsed.TotalSeconds;
            Save("ApplicationStarted");
            facts["Client_original_assets"] = new[] {
                ObserveClientAsset("game/worlds/main_world/world.xml", "83b94752055ff1750a3af8cb49fd5c57a5ac0afca8a82c419655904e6665005b", check),
                ObserveClientAsset("game/worlds/main_world/cells/015_014/client/terrain/heightmap.dat", "a84ba94deddb4d742af000139c6684879b62d7b071aa9171d986eedf5e27cec5", check) };
            Save("ApplicationStarted-original-client-assets-verified");

            backend = WorldIntegration.PreparePlayerBackendSession?.Target as GoZoneBackendHost;
            check(backend != null && backend.IsStarted && !backend.IsStopped, "the installed Player factory belongs to the real Program-owned backend host");
            workerView = new HostedWorkerView(output);
            workerView.AttachReadOnlyRing(backend!.Worker);
            worlds = WorldManager.Instance;
            mainWorld = worlds.MainWorld;
            check(mainWorld is { Id: 0, MutationGate: not null, IsDisposed: false } &&
                ReferenceEquals(worlds.GetWorld(0), mainWorld), "real bootstrap published exact gated Main0");
            var birth = await backend!.RequestInitialNpcAsync(0, startup.Token).ConfigureAwait(false);
            var again = await backend.RequestInitialNpcAsync(0, startup.Token).ConfigureAwait(false);
            check(birth == again, "initial birth call reuses the Program-issued idempotent receipt");
            var births = new List<GoZoneBackendHostBirth> { birth };
            if (multiGuard)
            {
                check(backend.Plan.InitialNpcSlots == 2 && backend.Plan.InitialNpcSpawns.Count == 2,
                    "multi-guard consumes exactly two original descriptors in the same production host");
                var secondTask = backend.RequestInitialNpcAsync(1, startup.Token);
                var duplicateTask = backend.RequestInitialNpcAsync(1, startup.Token);
                check(ReferenceEquals(secondTask, duplicateTask), "concurrent duplicate slot1 requests retain the same productive receipt Task");
                var second = await secondTask.ConfigureAwait(false);
                check(second == await duplicateTask.ConfigureAwait(false) && second.ObjId != birth.ObjId && second.Life != birth.Life,
                    "slot1 yields one distinct exact NPC life without duplicating its birth");
                births.Add(second);
                var receipts = new List<JsonElement>();
                for (var slot = 0; slot < births.Count; slot++)
                {
                    var exactSlot = slot; var expectedBirth = births[slot];
                    var receipt = await backend.Worker.WaitForEventAsync("birth_committed", 0, startup.Token, e =>
                        e.TryGetProperty("birth", out var b) && b.GetProperty("slot").GetInt32() == exactSlot &&
                        Probe.SameCanonicalGoRef(e.GetProperty("actor").GetProperty("Actor").GetProperty("Ref"), expectedBirth.ActorRef)).ConfigureAwait(false);
                    receipts.Add(receipt.Clone());
                }
                facts["exact_slot_birth_receipts"] = receipts;
                WorldMutationGate.Run(mainWorld, () => {
                    facts["multi_guard_World_births"] = births.Select((b, slot) => {
                        check(backend.Owner.TryGetNpc(b.ObjId, out var npc, out var life) && life == b.Life &&
                            ReferenceEquals(npc.ParentWorld, mainWorld) && ReferenceEquals(mainWorld.GetBaseUnit(b.ObjId), npc),
                            "each configured slot has its own original factory NPC, exact life and canonical World index");
                        return new { slot, descriptor = backend.Plan.InitialNpcSpawns[slot], b.ObjId, b.Life, b.ActorRef,
                            NPC = OriginalGuardData.Describe(npc), height_taken_from_actual_factory_not_descriptor_override = true };
                    }).ToArray();
                });
            }
            WorldMutationGate.Run(mainWorld, () =>
            {
                check(backend.Owner.TryGetNpc(birth.ObjId, out var npc, out var life) && life == birth.Life &&
                    ReferenceEquals(npc.ParentWorld, mainWorld) && ReferenceEquals(mainWorld.GetBaseUnit(birth.ObjId), npc),
                    "actual Program birth identifies the exact Main0 NPC and full live life");
                check(backend.Owner.Summary.Births == births.Count && backend.Owner.Summary.Live == births.Count && backend.Registry.PlayerSessionCount == 0,
                    "the actual owner contains exactly its configured NPC slots and no fixture Character lease");
                facts["World_live"] = new { mainWorld.Id, template_id = mainWorld.Template.Id, mainWorld.Template.Name,
                    gate_present = mainWorld.MutationGate != null, actual_world_ids = worlds.GetWorlds().Select(w => w.Id).ToArray(),
                    units = mainWorld.GetAllUnits().Count(), npcs = mainWorld.GetAllNpcs().Count(),
                    original_housing_or_other_units_not_deleted = true, birth.ObjId, birth.Life, birth.ActorRef, births = births.ToArray(),
                    npc_template = npc.TemplateId, npc.Hp, npc.Mp,
                    pose = new[] { npc.Transform.World.Position.X, npc.Transform.World.Position.Y, npc.Transform.World.Position.Z } };
            });
            game = ServerOf(GameNetwork.Instance);
            stream = ServerOf(StreamNetwork.Instance);
            facts["Game_TCP"] = await ObserveListener(game, AppConfiguration.Instance.Network, startup.Token, check, observeGuestAccount: true).ConfigureAwait(false);
            facts["Stream_TCP"] = await ObserveListener(stream, AppConfiguration.Instance.StreamNetwork, startup.Token, check).ConfigureAwait(false);
            var observation = await backend.Worker.WaitForEventAsync("actor", 0, startup.Token, e =>
            {
                if (!e.TryGetProperty("actor", out var actor) || actor.GetProperty("Kind").GetString() != "actor_observation" ||
                    !actor.GetProperty("HasObservation").GetBoolean()) return false;
                var ack = actor.GetProperty("ObservationAck");
                return ack.GetProperty("Epoch").GetUInt64() == birth.Life.Assignment.Epoch &&
                    ack.GetProperty("Actor").GetProperty("Token").GetUInt64() == birth.Life.Token &&
                    ack.GetProperty("Actor").GetProperty("ID").GetUInt32() == birth.ObjId &&
                    ack.GetProperty("Actor").GetProperty("Kind").GetByte() == (byte)birth.Life.Kind &&
                    ack.GetProperty("RuntimeWorldID").GetUInt32() == 0 && ack.GetProperty("InstanceID").GetUInt32() == 0;
            }).ConfigureAwait(false);
            var ackValue = observation.GetProperty("actor").GetProperty("ObservationAck");
            check(GoActorDigest.Read(ackValue.GetProperty("Actor").GetProperty("SnapshotSHA256").EnumerateArray().Select(x => x.GetByte()).ToArray()) == birth.Life.SnapshotSha256 &&
                ackValue.GetProperty("WorldStateRevision").GetUInt64() > 0, "real H4 observation ACK identifies the same full birth and snapshot");
            var mobility = await backend.Worker.WaitForEventAsync("npc_mobility", 0, startup.Token, e =>
                e.GetProperty("actor_epoch").GetUInt64() == birth.Life.Assignment.Epoch &&
                e.GetProperty("summary").GetProperty("Actors").GetProperty("LastWorldToken").GetUInt64() == births[^1].Life.Token &&
                e.GetProperty("summary").GetProperty("Actors").GetProperty("NPCs").GetInt32() == births.Count).ConfigureAwait(false);
            facts["H4_observation_event"] = observation.Clone();
            if (multiGuard)
            {
                var second = births[1];
                facts["second_H4_observation_event"] = (await backend.Worker.WaitForEventAsync("actor", 0, startup.Token, e =>
                    e.TryGetProperty("actor", out var a) && a.TryGetProperty("HasObservation", out var h) && h.GetBoolean() &&
                    Probe.SameCanonicalGoRef(a.GetProperty("Actor").GetProperty("Ref"), second.ActorRef) &&
                    a.GetProperty("ObservationAck").GetProperty("Actor").GetProperty("Token").GetUInt64() == second.Life.Token &&
                    GoActorDigest.Read(a.GetProperty("ObservationAck").GetProperty("Actor").GetProperty("SnapshotSHA256").EnumerateArray().Select(x => x.GetByte()).ToArray()) == second.Life.SnapshotSha256)
                    .ConfigureAwait(false)).Clone();
            }
            facts["mobility_accepted_event"] = mobility.Clone();
            facts["mobility_has_separate_ACK_wire"] = false;
            Save("original-host-observed-before-canonical-Character");
            facts["metrics_idle_window_seconds"] = 5;
            // Observe five idle seconds before Create/4C, consuming no LoggedOn immunity.
            Save("metrics-idle-before-Character");
            await Task.Delay(TimeSpan.FromSeconds(5), consumer.Token).ConfigureAwait(false);
            Save("metrics-Character-start");
            var repeatProgress = new Dictionary<string, object?> { ["passed"] = false, ["completed_sessions"] = 0 };
            if (repeatGuard) facts["repeated_guard_lifecycle_progress"] = repeatProgress;
            var canonical = repeatGuard
                ? await RunRepeatedGuardCharactersAsync(output, game, backend, mainWorld!, birth, workerView, consumer.Token, check, repeatProgress).ConfigureAwait(false)
                : multiGuard
                ? await RunMultiGuardCharactersAsync(output, game, backend, mainWorld!, births.ToArray(), workerView, consumer.Token, check).ConfigureAwait(false)
                : await CanonicalCharacterSession.RunAsync(output, game, backend, mainWorld!, birth, consumer.Token, check,
                    workerView, "/guard-route.json").ConfigureAwait(false);
            check(canonical["passed"] is true, "canonical Character entry, configured combat journey and actual EOF completed through the original consumers");
            facts["canonical_character"] = canonical;
            facts["Character_provisioned"] = true;
            // Observe five seconds with the real host/capture live after joined EOF/return.
            Save("metrics-idle-after-return");
            await Task.Delay(TimeSpan.FromSeconds(5), consumer.Token).ConfigureAwait(false);
            Save("metrics-idle-after-return-finished");
            await workerView.StopReadOnlyRingAsync().ConfigureAwait(false);
            facts["worker_event_observer"] = new { read_only_original_ring = true, events = workerView.Events.Length,
                no_ring_overrun = true, scope = "bounded observations through canonical combat/return; not raw private TCP or worker EOF" };
            facts["capture_before_stop"] = backend.CaptureSchedule.Summary;
            facts["worker_pid"] = backend.Worker.ProcessId;
            facts["owner_before_stop"] = backend.Owner.Summary;
            facts["SQL_before_stop"] = ReadSqlCounts();
            Save("observed-real-host-and-listeners-before-SIGTERM");

            check(Kill(Environment.ProcessId, 15) == 0, "libc kill(SIGTERM) signals this actual Tool/application process");
            signalSent = true;
            exit = await JoinMain().ConfigureAwait(false);
            check(exit == 0 && stopped.IsCancellationRequested && stopping.IsCancellationRequested,
                "actual ConsoleLifetime joins World.Main exit0 and ApplicationStopped after SIGTERM");
        }
        catch (Exception error) { primary = error; }
        finally
        {
            if (workerView != null)
                try { await workerView.StopReadOnlyRingAsync().ConfigureAwait(false); } catch (Exception error) { cleanup.Add(error); }
            if (main != null && !main.IsCompleted)
            {
                try
                {
                    // Only failure cleanup uses StopApplication. It never
                    // substitutes for the required successful SIGTERM proof.
                    lifetime ??= SingletonContainer.ServiceProvider?.GetService(typeof(IHostApplicationLifetime)) as IHostApplicationLifetime;
                    lifetime?.StopApplication();
                    exit = await JoinMain().ConfigureAwait(false);
                }
                catch (Exception error) { cleanup.Add(error); }
            }
            else if (main != null && !exit.HasValue)
                try { exit = await main.ConfigureAwait(false); } catch (Exception error) { cleanup.Add(error); }
            try
            {
                facts["host_after_stop"] = backend == null ? null : new { backend.IsStarted, backend.IsStopped,
                    owner = backend.Owner?.Summary, player_session_count = backend.Registry?.PlayerSessionCount,
                    worker_completed = backend.Worker?.Completion.IsCompletedSuccessfully, worker_exit = backend.Worker?.ExitCode,
                    capture = backend.CaptureSchedule?.Summary };
                facts["World_after_stop"] = mainWorld == null ? null : new { mainWorld.Id, mainWorld.IsDisposed,
                    units = mainWorld.GetAllUnits().Count(), gate_present = mainWorld.MutationGate != null,
                    indexed_world_ids = worlds?.GetWorlds().Select(w => w.Id).ToArray() };
                facts["Game_listener_after_stop"] = game?.IsStarted;
                facts["Stream_listener_after_stop"] = stream?.IsStarted;
                facts["hooks_restored"] = new {
                    Player = ReferenceEquals(WorldIntegration.PreparePlayerBackendSession, beforePlayer),
                    Prepare = ReferenceEquals(WorldIntegration.PrepareWorldBackends, beforePrepare),
                    Start = ReferenceEquals(WorldIntegration.StartWorldBackendsBeforeGameListenersAsync, beforeStart),
                    Stop = ReferenceEquals(WorldIntegration.StopWorldBackendsAfterGameSessionsAsync, beforeStop) };
                if (lifetime != null) facts["SQL_after_stop"] = ReadSqlCounts();
                if (primary == null && cleanup.Count == 0)
                {
                    check(signalSent && main!.IsCompletedSuccessfully && exit == 0 && started.IsCancellationRequested && stopped.IsCancellationRequested,
                        "bootstrap and signal-driven shutdown both completed through the original consumer");
                    check(backend is { IsStopped: true, IsStarted: false, Worker: { } worker, Owner: { } owner,
                            Registry: { } registry, CaptureSchedule: { } capture } &&
                        worker.Completion.IsCompletedSuccessfully && worker.ExitCode == 0 &&
                        owner.Summary is { Births: 0, Live: 0, Closed: true } && registry.PlayerSessionCount == 0 &&
                        capture.Summary is { Disposed: true, Closed: true, Busy: false, Timeouts: 0 } &&
                        capture.Summary.Started == capture.Summary.Completed,
                        "actual backend/process/readers/owner and session leases joined empty");
                    check(mainWorld is { IsDisposed: true, MutationGate: not null } && worlds!.GetWorlds().Length == 0 &&
                        !game!.IsStarted && !stream!.IsStarted, "original WorldManager.Stop disposed/index-cleared Main0 after listeners stopped");
                    check(ReferenceEquals(WorldIntegration.PreparePlayerBackendSession, beforePlayer) &&
                        ReferenceEquals(WorldIntegration.PrepareWorldBackends, beforePrepare) &&
                        ReferenceEquals(WorldIntegration.StartWorldBackendsBeforeGameListenersAsync, beforeStart) &&
                        ReferenceEquals(WorldIntegration.StopWorldBackendsAfterGameSessionsAsync, beforeStop), "factory and all three application lifecycle hooks restored exactly");
                    facts["passed"] = true;
                }
            }
            catch (Exception error) { cleanup.Add(error); }
            if (workerView != null)
                try { await workerView.DisposeAsync().ConfigureAwait(false); } catch (Exception error) { cleanup.Add(error); }
            Save(primary == null && cleanup.Count == 0 ? "completed" : "failed");
        }
        if (primary != null || cleanup.Count != 0)
            throw new AggregateException("Actual application bootstrap/cleanup failed", (primary == null ? cleanup : cleanup.Prepend(primary)));
    }

    // Same productive App/World/owner/NPC life, with two original canonical
    // Characters in sequence. Only Player stimuli and lifecycle APIs are used;
    // neither home, NPC pose/HP nor gameplay timing is rewritten by the Tool.
    static async Task<Dictionary<string, object?>> RunRepeatedGuardCharactersAsync(string output, Server game,
        GoZoneBackendHost backend, WorldInstance world, GoZoneBackendHostBirth birth, HostedWorkerView view,
        CancellationToken ct, Action<bool, string> check, Dictionary<string, object?> progress)
    {
        var owner = backend.Owner; var worldId = world.Id; var workerPid = backend.Worker.ProcessId;
        var sessions = new List<Dictionary<string, object?>>(); var idleReceipts = new List<JsonElement>();
        var watermarks = new List<int>(); int[]? originalHomeBits = null;
        async Task<JsonElement> WaitEvent(Func<JsonElement, bool> predicate, int start, string description)
        {
            var clock = Stopwatch.StartNew();
            while (clock.Elapsed < TimeSpan.FromSeconds(10))
            {
                ct.ThrowIfCancellationRequested();
                var found = view.Events.Skip(start).FirstOrDefault(predicate);
                if (found.ValueKind == JsonValueKind.Object) return found.Clone();
                if (backend.Worker.HasExited) throw new IOException("Backend exited awaiting " + description + ": " + backend.Worker.StderrTail);
                await Task.Delay(10, ct).ConfigureAwait(false);
            }
            throw new TimeoutException(description);
        }
        bool SameNpcScene(JsonElement e, out JsonElement scene)
        {
            scene = default;
            return e.TryGetProperty("scene", out scene) && scene.ValueKind == JsonValueKind.Object &&
                scene.TryGetProperty("NPC", out var r) && Probe.SameCanonicalGoRef(r, birth.ActorRef);
        }
        bool ExactLife(JsonElement value, GoWorldDirectLifeHandle expected) =>
            value.GetProperty("Token").GetUInt64() == expected.Token && value.GetProperty("ID").GetUInt32() == expected.ObjId &&
            value.GetProperty("Kind").GetByte() == (byte)expected.Kind &&
            GoActorDigest.Read(value.GetProperty("SnapshotSHA256").EnumerateArray().Select(x => x.GetByte()).ToArray()) == expected.SnapshotSha256;
        for (var index = 0; index < 2; index++)
        {
            var encounter = (ulong)index + 1;
            var watermark = view.Events.Length; watermarks.Add(watermark);
            var spec = new CanonicalCharacterSession.Cohort(0, 0, 0x7f000001u + (uint)index,
                index == 0 ? "Probehero" : "Probeagain", new Vector2(15723.26171875f, 15086.3916015625f),
                "e82f208668867db2dd5f491943f8d003b93c3c8501c884bd687848923a9c1bca",
                "ded65d17dd3b0a7ecbdf5a87be9b0540078fdafc77bceaf09e7ed7e68f6fb04b", true,
                (_, _) => Task.CompletedTask, () => Task.CompletedTask, () => Task.CompletedTask, 0)
                { EventStart = watermark, ExpectedEncounter = encounter };
            var session = await CanonicalCharacterSession.RunAsync(Path.Combine(output, "encounter-" + encounter), game,
                backend, world, birth, ct, check, view, "/guard-route.json", spec).ConfigureAwait(false);
            check(session["passed"] is true, "each sequential canonical encounter joins its own original EOF and Character cleanup");
            sessions.Add(session); progress["completed_sessions"] = sessions.Count;
            var combat = (Dictionary<string, object?>)session["combat_journey"]!;
            var returned = JsonSerializer.SerializeToElement(combat["returned"]);
            var home = returned.GetProperty("home").EnumerateArray().Select(x => x.GetInt32()).ToArray();
            if (originalHomeBits == null) originalHomeBits = home;
            else check(home.SequenceEqual(originalHomeBits), "second encounter preserves the first H4 home anchor of the same full NPC life");
            var idle = await WaitEvent(e => SameNpcScene(e, out var scene) && scene.GetProperty("phase").GetString() == "idle" &&
                scene.GetProperty("encounter").GetUInt64() == encounter && scene.GetProperty("completed_encounters").GetUInt64() == encounter,
                watermark, "completed encounter -> known-empty idle").ConfigureAwait(false);
            idleReceipts.Add(idle); progress["last_completed_idle"] = idle;
            WorldMutationGate.Run(world, () => {
                check(ReferenceEquals(backend.Owner, owner) && ReferenceEquals(WorldManager.Instance.GetWorld(worldId), world) &&
                    !world.IsDisposed && backend.Worker.ProcessId == workerPid && backend.Registry.PlayerSessionCount == 0 &&
                    owner.TryGetNpc(birth.ObjId, out var npc, out var life) && life == birth.Life &&
                    ReferenceEquals(world.GetBaseUnit(birth.ObjId), npc) && npc.CurrentTarget == null && npc.CurrentAggroTarget == null &&
                    !npc.IsInBattle && npc.AggroTable.IsEmpty && npc.GameAggroFacts is { } source && !source.Summary.Unsynced,
                    "same World/worker/owner/NPC life is healthy, Player-free and canonically empty between encounters");
            });
        }
        var firstEntry = JsonSerializer.SerializeToElement(sessions[0]["canonical_entry"]);
        var secondEntry = JsonSerializer.SerializeToElement(sessions[1]["canonical_entry"]);
        check(firstEntry.GetProperty("character").GetProperty("Id").GetUInt32() != secondEntry.GetProperty("character").GetProperty("Id").GetUInt32(),
            "the second encounter uses a different original persistent Character, not a reused dead Avatar");
        Npc retiredNpc = null!;
        WorldMutationGate.Run(world, () => {
            check(owner.TryGetNpc(birth.ObjId, out retiredNpc, out var life) && life == birth.Life,
                "explicit NPC retirement borrows the exact same productive Unit/life after both idle receipts");
        });
        Vector3 livePosition = default, liveRotation = default; int liveHp = 0, liveMp = 0; object? liveSource = null;
        WorldMutationGate.Run(world, () => {
            livePosition = retiredNpc.Transform.World.Position; liveRotation = retiredNpc.Transform.World.Rotation;
            liveHp = retiredNpc.Hp; liveMp = retiredNpc.Mp; liveSource = retiredNpc.GameAggroFacts;
        });
        int BirthEvents(string kind) => view.Events.Count(e => e.TryGetProperty("kind", out var k) && k.GetString() == kind);
        var committedBeforePreflight = BirthEvents("birth_committed");
        var requestedBeforePreflight = BirthEvents("birth_requested");
        string? liveRecreationRejection = null;
        try { await backend.RecreateNpcAsync(0, birth, ct).ConfigureAwait(false); }
        catch (InvalidOperationException error) when (error.Message == "Rebirth requires completed exact World/Directory/normal retirement")
        { liveRecreationRejection = error.Message; }
        check(liveRecreationRejection != null, "host rejects recreation while the exact original NPC life remains live");
        var restoredInitial = await backend.RequestInitialNpcAsync(0, ct).ConfigureAwait(false);
        WorldMutationGate.Run(world, () => {
            var present = owner.TryGetNpc(birth.ObjId, out var npc, out var life);
            var unchanged = restoredInitial == birth && present && ReferenceEquals(npc, retiredNpc) && life == birth.Life &&
                ReferenceEquals(world.GetBaseUnit(birth.ObjId), retiredNpc) && ReferenceEquals(retiredNpc.GameAggroFacts, liveSource) &&
                retiredNpc.Transform.World.Position == livePosition && retiredNpc.Transform.World.Rotation == liveRotation &&
                retiredNpc.Hp == liveHp && retiredNpc.Mp == liveMp && !retiredNpc.GameActorLifeEnded &&
                owner.Summary is { Births: 1, Live: 1, Closed: false, Revoking: false } && backend.Registry.PlayerSessionCount == 0;
            var committedAfterPreflight = BirthEvents("birth_committed");
            var requestedAfterPreflight = BirthEvents("birth_requested");
            progress["live_recreation_preflight"] = new { rejection = liveRecreationRejection,
                initial_receipt_restored = restoredInitial == birth, same_Unit_life_source_pose_HP_MP = unchanged,
                committedBeforePreflight, committedAfterPreflight, requestedBeforePreflight, requestedAfterPreflight,
                no_control_send_is_source_preflight_guard_not_a_timing_inference = true };
            check(unchanged && committedAfterPreflight == committedBeforePreflight && requestedAfterPreflight == requestedBeforePreflight,
                "failed host recreation restores the cached receipt without a new birth/control or any live NPC mutation");
        });
        var retireWatermark = view.Events.Length;
        await owner.RetireNpcAsync(owner.Ticket, retiredNpc, birth.Life).WaitAsync(ct).ConfigureAwait(false);
        var retirement = await WaitEvent(e => e.TryGetProperty("actor", out var actor) &&
            actor.TryGetProperty("HasReceipt", out var has) && has.GetBoolean() && actor.GetProperty("Receipt") is var receipt &&
            receipt.GetProperty("Operation").GetUInt16() == 4 && receipt.GetProperty("Status").GetUInt16() == 1 &&
            receipt.GetProperty("Epoch").GetUInt64() == birth.Life.Assignment.Epoch && ExactLife(receipt, birth.Life),
            retireWatermark, "original exact NPC RETIRE ACK").ConfigureAwait(false);
        progress["NPC_A_RETIRE_ACK"] = retirement;
        WorldMutationGate.Run(world, () => {
            check(!owner.TryGetNpc(birth.ObjId, out _, out _) && world.GetBaseUnit(birth.ObjId) == null &&
                !backend.Directory.TryGetLive(birth.Life.Assignment.Endpoint, birth.ObjId, out _) &&
                owner.Summary is { Births: 0, Live: 0, Closed: false },
                "NPC retirement joins before recreation, releasing the exact actor/source/World binding while owner remains healthy");
        });
        progress["NPC_A_retirement_joined"] = true;
        var replacement = await backend.RecreateNpcAsync(0, birth, ct).ConfigureAwait(false);
        progress["NPC_B"] = replacement;
        check(replacement.Life != birth.Life && replacement.Life.Assignment == birth.Life.Assignment &&
            replacement.Life.Token != birth.Life.Token && replacement.ActorRef.GetProperty("Generation").GetUInt64() != birth.ActorRef.GetProperty("Generation").GetUInt64() &&
            replacement.ActorRef.GetProperty("LocalSession").GetUInt64() == birth.ActorRef.GetProperty("LocalSession").GetUInt64(),
            "original recreation publishes a distinct full life/generation in the same live actor session");
        check(await backend.RequestInitialNpcAsync(0, ct).ConfigureAwait(false) == replacement,
            "host's idempotent slot now returns the recreated life, not the previous cached receipt");
        var freshH4 = await WaitEvent(e => e.TryGetProperty("actor", out var a) && a.TryGetProperty("HasObservation", out var has) && has.GetBoolean() &&
            Probe.SameCanonicalGoRef(a.GetProperty("Actor").GetProperty("Ref"), replacement.ActorRef) &&
            a.GetProperty("ObservationAck").GetProperty("Epoch").GetUInt64() == replacement.Life.Assignment.Epoch &&
            a.GetProperty("ObservationAck").GetProperty("RuntimeWorldID").GetUInt32() == world.Id &&
            a.GetProperty("ObservationAck").GetProperty("WorldStateRevision").GetUInt64() > 0 &&
            ExactLife(a.GetProperty("ObservationAck").GetProperty("Actor"), replacement.Life), retireWatermark, "recreated exact-life H4 ACK").ConfigureAwait(false);
        progress["NPC_B_H4_ACK"] = freshH4;
        Npc beforeStaleNpc = null!; object? beforeStaleSource = null;
        Vector3 beforeStalePosition = default, beforeStaleRotation = default; int beforeStaleHp = 0, beforeStaleMp = 0;
        WorldMutationGate.Run(world, () => {
            check(owner.TryGetNpc(replacement.ObjId, out beforeStaleNpc, out var life) && life == replacement.Life,
                "stale-retire control starts from the confirmed recreated exact Unit/life");
            beforeStaleSource = beforeStaleNpc.GameAggroFacts;
            beforeStalePosition = beforeStaleNpc.Transform.World.Position; beforeStaleRotation = beforeStaleNpc.Transform.World.Rotation;
            beforeStaleHp = beforeStaleNpc.Hp; beforeStaleMp = beforeStaleNpc.Mp;
        });
        string? staleRejection = null;
        try { await owner.RetireNpcAsync(owner.Ticket, retiredNpc, birth.Life).WaitAsync(ct).ConfigureAwait(false); }
        catch (InvalidOperationException error) when (error.Message == "NPC retirement requires exact owner ticket/Unit/life") { staleRejection = error.Message; }
        check(staleRejection != null, "old Unit/life retirement is rejected before it can affect the recreated binding");
        object replacementState = null!;
        WorldMutationGate.Run(world, () => {
            check(owner.TryGetNpc(replacement.ObjId, out var npc, out var life) && life == replacement.Life &&
                !ReferenceEquals(npc, retiredNpc) && ReferenceEquals(npc, beforeStaleNpc) && ReferenceEquals(npc.GameAggroFacts, beforeStaleSource) &&
                npc.Transform.World.Position == beforeStalePosition && npc.Transform.World.Rotation == beforeStaleRotation &&
                npc.Hp == beforeStaleHp && npc.Mp == beforeStaleMp && !npc.GameActorLifeEnded &&
                ReferenceEquals(world.GetBaseUnit(replacement.ObjId), npc) &&
                backend.Directory.TryGetLive(replacement.Life.Assignment.Endpoint, replacement.ObjId, out var live) &&
                GoWorldDirectLifeHandle.From(live) == replacement.Life && owner.Summary is { Births: 1, Live: 1, Closed: false, Revoking: false } &&
                backend.Registry.PlayerSessionCount == 0,
                "stale retirement leaves the recreated exact Unit/source/life and productive owner intact");
            replacementState = new { replacement.ObjId, replacement.Life, replacement.ActorRef, NPC = OriginalGuardData.Describe(npc),
                same_object_id_observed = replacement.ObjId == birth.ObjId, distinct_Unit = !ReferenceEquals(npc, retiredNpc),
                pose_HP_MP_and_source_unchanged_by_stale_retire = true, no_allocator_pose_or_HP_override = true };
        });
        progress["passed"] = true; progress["stale_NPC_A_retire_rejection"] = staleRejection;
        progress["same_object_id_ABA_exercised"] = replacement.ObjId == birth.ObjId;
        return new() { ["passed"] = true, ["repeat_guard"] = true, ["character_sessions"] = sessions,
            ["encounter_watermarks"] = watermarks, ["completed_idle_events"] = idleReceipts, ["original_home_bits"] = originalHomeBits,
            ["NPC_A"] = birth, ["NPC_A_RETIRE_ACK"] = retirement, ["NPC_B"] = replacementState, ["NPC_B_H4_ACK"] = freshH4,
            ["stale_NPC_A_retire_rejection"] = staleRejection, ["same_object_id_ABA_exercised"] = replacement.ObjId == birth.ObjId,
            ["no_same_ID_ABA_claim_if_allocator_chooses_other_ID"] = true, ["no_third_combat_encounter_on_B"] = true,
            ["same_worker_pid"] = workerPid, ["same_World_id"] = worldId,
            ["combat_journey"] = new { passed = true, encounters = sessions.Select(s => s["combat_journey"]).ToArray() },
            ["manual_NPC_movement_HP_or_target"] = false, ["login_accepted"] = false };
    }

    // Two original canonical sessions share the existing Application/host/World.
    // These barriers order only external Player EOF; they never stop NPC capture,
    // movement, skills, immunity or the production scheduler.
    static async Task<Dictionary<string, object?>> RunMultiGuardCharactersAsync(string output, Server game,
        GoZoneBackendHost backend, WorldInstance world, GoZoneBackendHostBirth[] births, HostedWorkerView view,
        CancellationToken ct, Action<bool, string> check)
    {
        check(births.Length == 2 && births[0].Life != births[1].Life, "two distinct full NPC lives share one World/owner");
        var route = "/guard-route-second.json";
        var routeSha = Environment.GetEnvironmentVariable("AAEMU_ZONEGO_SECOND_ROUTE_SHA256") ?? "";
        var staticSha = Environment.GetEnvironmentVariable("AAEMU_ZONEGO_SECOND_STATIC_SHA256") ?? "";
        check(routeSha.Length == 64 && staticSha.Length == 64, "multi-guard has explicit frozen second route and configured static identities");
        using var witness = JsonDocument.Parse(File.ReadAllBytes(route));
        var points = witness.RootElement.GetProperty("Evidence").GetProperty("Route").GetProperty("Points");
        check(points.GetArrayLength() >= 2, "second guard uses an actual nonempty route query");
        var last = points[points.GetArrayLength() - 1];
        var goals = new[] { new Vector2(15723.26171875f, 15086.3916015625f), new Vector2(last.GetProperty("X").GetSingle(), last.GetProperty("Y").GetSingle()) };
        check(Vector2.Distance(goals[0], goals[1]) > 100, "canonical pairs are spatially separated without a second World or artificial NPC control");
        using var cohortStop = CancellationTokenSource.CreateLinkedTokenSource(ct);
        var token = cohortStop.Token;
        var entries = Enumerable.Range(0, 2).Select(_ => new TaskCompletionSource(TaskCreationOptions.RunContinuationsAsynchronously)).ToArray();
        var damages = Enumerable.Range(0, 2).Select(_ => new TaskCompletionSource(TaskCreationOptions.RunContinuationsAsynchronously)).ToArray();
        var firstReturned = new TaskCompletionSource(TaskCreationOptions.RunContinuationsAsynchronously);
        var players = new Character?[2]; var lives = new GoWorldDirectLifeHandle[2];
        object? independence = null;
        var started = new List<Task<Dictionary<string, object?>>>();
        async Task Entered(int slot, Character player, GoWorldDirectLifeHandle life)
        {
            players[slot] = player; lives[slot] = life;
            entries[slot].TrySetResult();
            await Task.WhenAll(entries.Select(e => e.Task)).WaitAsync(token).ConfigureAwait(false);
            WorldMutationGate.Run(world, () => {
                check(backend.Registry.PlayerSessionCount == 2 && players.All(p => p != null && ReferenceEquals(world.GetUnit(p.ObjId), p)) &&
                    lives[0] != lives[1], "both canonical Characters and exact Player leases coexist before either journey proceeds");
            });
        }
        async Task BeforeEOF(int slot)
        {
            damages[slot].TrySetResult();
            await Task.WhenAll(damages.Select(e => e.Task)).WaitAsync(token).ConfigureAwait(false);
            if (slot == 1) await firstReturned.Task.WaitAsync(token).ConfigureAwait(false);
        }
        Task Returned(int slot)
        {
            if (slot == 0)
            {
                WorldMutationGate.Run(world, () => {
                    var player = players[1]!; var expected = lives[1];
                    var npcPresent = backend.Owner.TryGetNpc(births[1].ObjId, out var npc, out var npcLife);
                    var sessionLeases = backend.Registry.PlayerSessionCount;
                    var worldPlayerExact = ReferenceEquals(world.GetUnit(player.ObjId), player);
                    var globalPlayerExact = ReferenceEquals(WorldManager.Instance.GetCharacterByObjId(player.ObjId), player);
                    var directoryPresent = backend.Directory.TryGetLive(expected.Assignment.Endpoint, player.ObjId, out var live);
                    GoWorldDirectLifeHandle? actualPlayerLife = directoryPresent ? GoWorldDirectLifeHandle.From(live) : null;
                    var directoryLifeExact = actualPlayerLife == expected;
                    var npcLifeExact = npcPresent && npcLife == births[1].Life;
                    var npcIndexExact = npcPresent && ReferenceEquals(world.GetBaseUnit(npc.ObjId), npc);
                    var phases = view.Events.Where(e => e.TryGetProperty("scene", out var scene) &&
                        scene.TryGetProperty("NPC", out var r) && Probe.SameCanonicalGoRef(r, births[1].ActorRef)).ToArray();
                    var hadChase = phases.Any(e => e.GetProperty("scene").GetProperty("phase").GetString() == "chasing");
                    var lastPhase = phases.Length == 0 ? null : phases[^1].GetProperty("scene").GetProperty("phase").GetString();
                    var completedEncounters = phases.Length != 0 && phases[^1].GetProperty("scene").TryGetProperty("completed_encounters", out var completed)
                        ? completed.GetUInt64() : 0;
                    var emptyCanonicalRelationships = npcPresent && npc.CurrentTarget == null && npc.CurrentAggroTarget == null &&
                        !npc.IsInBattle && npc.AggroTable.IsEmpty && npc.GameAggroFacts is { } source && !source.Summary.Unsynced;
                    var retainedPhase = hadChase && lastPhase != null && (lastPhase != "idle" || completedEncounters >= 1 && emptyCanonicalRelationships);
                    var retainedPair = sessionLeases == 1 && worldPlayerExact && globalPlayerExact && directoryPresent &&
                        directoryLifeExact && npcPresent && npcLifeExact && npcIndexExact;
                    independence = new { after_first_pair_return = true, passed = retainedPair && retainedPhase,
                        player.Id, player.ObjId, player.Hp, expected_Player_life = expected, actual_Player_life = actualPlayerLife,
                        remaining_session_leases = sessionLeases, World_Player_index_exact = worldPlayerExact,
                        global_Player_index_exact = globalPlayerExact, Directory_present = directoryPresent, Directory_life_exact = directoryLifeExact,
                        NPC_present = npcPresent, expected_NPC_life = births[1].Life, actual_NPC_life = npcLife,
                        NPC_life_exact = npcLifeExact, NPC_World_index_exact = npcIndexExact,
                        prior_chasing = hadChase, last_phase = lastPhase, completed_encounters = completedEncounters,
                        empty_canonical_relationships = emptyCanonicalRelationships, matching_scene_events = phases.Length,
                        last_scene = phases.Length == 0 ? (JsonElement?)null : phases[^1],
                        positive_HP_or_still_chasing_not_claimed = true };
                    // Persist every conjunct before either unchanged acceptance
                    // gate: failure is evidence, never replaced by an optimistic
                    // boolean after an assertion that may not have completed.
                    File.WriteAllText(Path.Combine(output, "canonical-pair-independence.json"), JsonSerializer.Serialize(independence, Json));
                    check(retainedPair, "first Player EOF/guard return does not retire or replace the other canonical pair");
                    check(retainedPhase,
                        "second full-life FSM retains prior chase and its phase, or completed/known-empty idle, through first-pair retirement");
                });
                firstReturned.TrySetResult();
            }
            return Task.CompletedTask;
        }
        Task<Dictionary<string, object?>> Start(int slot)
        {
            var spec = new CanonicalCharacterSession.Cohort(slot, slot == 1 ? 0 : 1, 0x7f000001u + (uint)slot,
                slot == 0 ? "Probehero" : "Probesentry", goals[slot],
                slot == 0 ? "e82f208668867db2dd5f491943f8d003b93c3c8501c884bd687848923a9c1bca" : routeSha,
                slot == 0 ? "ded65d17dd3b0a7ecbdf5a87be9b0540078fdafc77bceaf09e7ed7e68f6fb04b" : staticSha,
                slot == 0, (p, l) => Entered(slot, p, l), () => BeforeEOF(slot), () => Returned(slot), slot == 0 ? 1 : 0);
            return Run();
            async Task<Dictionary<string, object?>> Run()
            {
                try { return await CanonicalCharacterSession.RunAsync(Path.Combine(output, "guard-" + slot), game, backend, world,
                    births[slot], token, check, view, slot == 0 ? "/guard-route.json" : route, spec).ConfigureAwait(false); }
                catch { cohortStop.Cancel(); throw; }
            }
        }
        try
        {
            // Prepare the no-input pair first: creating another canonical Avatar
            // must not consume guard0's unchanged pre-Basic Player-input margin.
            started.Add(Start(1));
            await entries[1].Task.WaitAsync(token).ConfigureAwait(false); // Original Create/Load remains sequential.
            started.Add(Start(0));
            var sessions = (await Task.WhenAll(started).ConfigureAwait(false)).OrderBy(s => (int)s["cohort_slot"]!).ToArray();
            check(sessions.All(s => s["passed"] is true) && independence != null && backend.Registry.PlayerSessionCount == 0,
                "both independent original pairs finish their damage/EOF/return and release both leases");
            return new() { ["passed"] = true, ["multi_guard"] = true, ["character_sessions"] = sessions,
                ["independent_retirement"] = independence, ["goal_separation_metres"] = Vector2.Distance(goals[0], goals[1]),
                ["combat_journey"] = new { passed = true, cohorts = sessions.Select(s => s["combat_journey"]).ToArray() },
                ["manual_NPC_moves_or_skills"] = false, ["login_accepted"] = false };
        }
        catch (Exception primary)
        {
            cohortStop.Cancel();
            try { await Task.WhenAll(started).ConfigureAwait(false); } catch { /* All actual session cleanup is joined before collecting failures. */ }
            var failures = started.Where(task => task.IsFaulted).SelectMany(task => task.Exception!.InnerExceptions).ToList();
            if (!failures.Contains(primary)) failures.Insert(0, primary);
            // WhenAll's first task can be a sibling cancelled by the actual
            // failure. Preserve every child primary instead of reporting that
            // cancellation as the sole cause of the integrated failure.
            throw new AggregateException("Canonical multi-pair session/cleanup failed", failures);
        }
    }

    static object ObserveManagedMemory()
    {
        var utcBegin = DateTime.UtcNow;
        var maxGeneration = GC.MaxGeneration;
        var countsBefore = Enumerable.Range(0, maxGeneration + 1).Select(GC.CollectionCount).ToArray();
        var info = GC.GetGCMemoryInfo();
        var estimatedBytes = GC.GetTotalMemory(forceFullCollection: false);
        var allocatedBytes = GC.GetTotalAllocatedBytes(precise: false);
        var slots = new object[info.GenerationInfo.Length];
        for (var index = 0; index < slots.Length; ++index)
        {
            var slot = info.GenerationInfo[index];
            slots[index] = new { slot_index = index, slot.SizeBeforeBytes, slot.SizeAfterBytes,
                slot.FragmentationBeforeBytes, slot.FragmentationAfterBytes };
        }
        var isServer = System.Runtime.GCSettings.IsServerGC;
        var latency = System.Runtime.GCSettings.LatencyMode.ToString();
        var pauseSeconds = GC.GetTotalPauseDuration().TotalSeconds;
        var countsAfter = Enumerable.Range(0, maxGeneration + 1).Select(GC.CollectionCount).ToArray();
        var utcEnd = DateTime.UtcNow;
        // These APIs do not request collection. Estimated bytes can include
        // uncollected garbage; last-GC metadata is not an instantaneous live set
        // or OS resident accounting. Keep the collection identity and read window.
        return new { utc_begin = utcBegin, utc_end = utcEnd,
            forcing_collection = false, atomic_snapshot = false,
            estimated_managed_bytes_excluding_fragmentation = estimatedBytes,
            cumulative_allocated_bytes_approx = allocatedBytes,
            collection_counts_before = countsBefore, collection_counts_after = countsAfter,
            collections_changed_during_read = !countsBefore.SequenceEqual(countsAfter),
            MaxGeneration = maxGeneration, is_server_gc = isServer, latency_mode = latency,
            total_gc_pause_seconds = pauseSeconds,
            last_completed_collection = new { available = info.Index > 0,
                info.Index, info.Generation, info.Concurrent, info.Compacted,
                info.HeapSizeBytes, info.FragmentedBytes, info.TotalCommittedBytes,
                info.PromotedBytes, info.PinnedObjectsCount, info.FinalizationPendingCount,
                info.MemoryLoadBytes, info.TotalAvailableMemoryBytes, info.HighMemoryLoadThresholdBytes,
                generation_slots = slots } };
    }

    static object ObserveClientAsset(string relativePath, string expectedSha256, Action<bool, string> check)
    {
        var source = ClientFileManager.GetFileSource(relativePath)
            ?? throw new FileNotFoundException("Actual application ClientData source does not contain the accepted asset", relativePath);
        using var stream = ClientFileManager.GetFileStream(relativePath);
        var digest = Convert.ToHexString(SHA256.HashData(stream)).ToLowerInvariant();
        check(digest == expectedSha256, "actual application ClientData asset matches the accepted original: " + relativePath);
        return new { path = relativePath, source_path = source.PathName, source_type = source.SourceType.ToString(),
            sha256 = digest, expected_sha256 = expectedSha256, bytes = stream.CanSeek ? stream.Length : (long?)null,
            pak_read_only = source.GamePak?.readOnly,
            pak_index_entries = source.GamePak?.pakFiles.Count, pak_deleted_entries = source.GamePak?.extraFiles.Count,
            pak_FAT_length = source.GamePak?._header.FAT.Length, pak_FAT_capacity = source.GamePak?._header.FAT.Capacity,
            whole_package_hashed = false, probe_wrote_extracted_file = false };
    }

    static Server ServerOf(object network) => (Server)(network.GetType().GetField("_server", BindingFlags.Instance | BindingFlags.NonPublic)!
        .GetValue(network) ?? throw new InvalidOperationException("Original network has no server"));

    static async Task<object> ObserveListener(Server server, AppConfiguration.NetworkConfig config, CancellationToken ct, Action<bool, string> check, bool observeGuestAccount = false)
    {
        var address = IPAddress.Parse(config.Host);
        check(server.IsStarted && IPAddress.IsLoopback(address) && server.Endpoint is IPEndPoint bound && bound.Port == config.Port,
            "original listener is actually started at its explicit private endpoint");
        var accountsBefore = observeGuestAccount ? ReadAccountCount() : (long?)null;
        if (observeGuestAccount)
            check(accountsBefore == 0 && ReadAccountCount(0) == 0, "bare Game TCP starts without any account row or guest account zero");
        using var client = new TcpClient(address.AddressFamily);
        await client.ConnectAsync(address, config.Port, ct).ConfigureAwait(false);
        var local = client.Client.LocalEndPoint;
        Session? session = null;
        while ((session = server.GetSession(s => Equals(s.RemoteEndPoint, local))) == null)
            await Task.Delay(5, ct).ConfigureAwait(false);
        check(ReferenceEquals(session.ProtocolHandler, server.GetHandler()) && client.Connected,
            "actual TCP peer is accepted by the original Commons listener/handler");
        GameConnection? guest = null;
        Task? guestCompletion = null;
        if (observeGuestAccount)
        {
            while ((guest = GameConnectionTable.Instance.GetConnection(session.SessionId)) == null)
                await Task.Delay(5, ct).ConfigureAwait(false);
            check(guest != null && guest.AccountId == 0 && guest.ActiveChar == null && guest.BackendSession == null &&
                ReferenceEquals(typeof(GameConnection).GetField("_session", BindingFlags.Instance | BindingFlags.NonPublic)!.GetValue(guest), session),
                "bare TCP selects its exact original guest GameConnection without an authenticated account");
            guestCompletion = guest!.DisconnectCompletion;
            check(!guestCompletion.IsCompleted, "bare guest disconnect receipt is pending while transport is live");
        }
        client.Close();
        if (guestCompletion != null)
        {
            await guestCompletion.WaitAsync(ct).ConfigureAwait(false);
            check(guestCompletion.IsCompletedSuccessfully && GameConnectionTable.Instance.GetConnection(session.SessionId) == null,
                "bare Game TCP EOF joins its actual disconnect callback and removes the exact connection table entry");
            check(ReadAccountCount() == 0 && ReadAccountCount(0) == 0,
                "guest AccountId zero disconnect does not materialize any account row");
        }
        return new { endpoint = server.Endpoint.ToString(), client_endpoint = local!.ToString(), session_id = session.SessionId,
            actual_TCP_connected = true, protocol_bytes_sent = 0, protocol_bytes_read = 0, login_or_handshake_claimed = false,
            guest_account_observed = observeGuestAccount, accounts_before = accountsBefore,
            accounts_after_joined_EOF = observeGuestAccount ? ReadAccountCount() : (long?)null,
            account_zero_rows_after_joined_EOF = observeGuestAccount ? ReadAccountCount(0) : (long?)null,
            guest_disconnect_joined = guestCompletion?.IsCompletedSuccessfully };
    }

    static long ReadAccountCount(uint? accountId = null)
    {
        using var connection = AAEmu.Commons.Utils.DB.MySQL.CreateConnection();
        using var command = connection.CreateCommand();
        command.CommandText = "SELECT DATABASE()";
        if (Convert.ToString(command.ExecuteScalar()) != "zonego_full")
            throw new InvalidOperationException("Guest account diagnostics require the isolated zonego_full schema");
        command.CommandText = "SELECT COUNT(*) FROM accounts" + (accountId.HasValue ? " WHERE account_id=@id" : "");
        if (accountId.HasValue) command.Parameters.AddWithValue("@id", accountId.Value);
        return Convert.ToInt64(command.ExecuteScalar());
    }

    static object ReadSqlCounts()
    {
        using var connection = AAEmu.Commons.Utils.DB.MySQL.CreateConnection();
        using var command = connection.CreateCommand();
        command.CommandText = "SELECT DATABASE()";
        var database = Convert.ToString(command.ExecuteScalar());
        if (database != "zonego_full") throw new InvalidOperationException("Read-only bootstrap SQL diagnostics require the isolated zonego_full schema");
        command.CommandText = "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE()";
        var tables = Convert.ToInt64(command.ExecuteScalar());
        var rows = new Dictionary<string, long>();
        foreach (var table in new[] { "accounts", "characters", "items", "item_containers", "housings", "housing_ucc_slots", "updates" })
        {
            command.CommandText = "SELECT COUNT(*) FROM `" + table + "`";
            rows[table] = Convert.ToInt64(command.ExecuteScalar());
        }
        return new { database, tables, rows, read_only_diagnostics = true, manually_seeded_or_deleted = false };
    }
}
