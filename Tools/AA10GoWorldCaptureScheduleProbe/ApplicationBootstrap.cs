#nullable enable
using System.Diagnostics;
using System.Net;
using System.Net.Sockets;
using System.Numerics;
using System.Reflection;
using System.Runtime.InteropServices;
using System.Security.Cryptography;
using System.Text.Json;
using System.Text.Json.Nodes;
using AAEmu.World.Models;
using AAEmu.Commons.Network;
using AAEmu.Commons.Network.Core;
using AAEmu.Commons.Utils;
using AAEmu.Game;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Core.Managers.UnitManagers;
using AAEmu.Game.Core.Managers.World;
using AAEmu.Game.Core.Network.Game;
using AAEmu.Game.Core.Network.Connections;
using AAEmu.Game.Core.Network.Stream;
using AAEmu.Game.Core.Packets.C2G;
using AAEmu.Game.Models;
using AAEmu.Game.IO;
using AAEmu.Game.Models.Game.World;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.World.Core.Relay.GoActors;
using AAEmu.World.Core.Zone;
using Microsoft.Extensions.Hosting;

// Test-only fresh-process entry into the ACTUAL application consumer. No Scene,
// OriginalGuardData, singleton installation, hook replacement or manual World disposal.
static partial class ApplicationBootstrap
{
    [DllImport("libc", EntryPoint = "kill", SetLastError = true)]
    static extern int Kill(int pid, int signal);
    static readonly JsonSerializerOptions Json = new() { WriteIndented = true };

    internal static async Task RunAsync(string output, Action<bool, string> check)
    {
        Directory.CreateDirectory(output);
        var continuousCombat = Environment.GetEnvironmentVariable("AAEMU_ZONEGO_CONTINUOUS_COMBAT") == "1";
        var skillFamilies = Environment.GetEnvironmentVariable("AAEMU_ZONEGO_SKILL_FAMILIES") == "1";
        var twoZones = Environment.GetEnvironmentVariable("AAEMU_ZONEGO_TWO_ZONES") == "1";
        var roaming3497 = Environment.GetEnvironmentVariable("AAEMU_ZONEGO_ROAMING3497") == "1";
        var otherSoloRoaming = OtherSoloRoamingEnabled;
        var multiGuard = Environment.GetEnvironmentVariable("AAEMU_ZONEGO_MULTI_GUARD") == "1";
        var repeatGuard = Environment.GetEnvironmentVariable("AAEMU_ZONEGO_REPEAT_GUARD") == "1";
        var deathRespawn = Environment.GetEnvironmentVariable("AAEMU_ZONEGO_NPC_DEATH_RESPAWN") == "1";
        var roamingDeathRespawn = Environment.GetEnvironmentVariable("AAEMU_ZONEGO_ROAMING_DEATH_RESPAWN") == "1";
        var focusScenario = Environment.GetEnvironmentVariable("AAEMU_ZONEGO_FOCUS_SCENARIO");
        if (focusScenario is not (null or "roaming-lifecycle" or "reactive-roaming" or "aggro-two-players" or "other-roaming" or "aggressive-roaming" or "hold-position" or "hold-lifecycle"))
            throw new ArgumentException("Unknown focused scenario");
        if (roamingDeathRespawn && !roaming3497) throw new ArgumentException("Roaming lifecycle requires the original roaming scene");
        var corpseStop = Environment.GetEnvironmentVariable("AAEMU_ZONEGO_NPC_CORPSE_STOP") == "1";
        var forcedRetireDeath = Environment.GetEnvironmentVariable("AAEMU_ZONEGO_NPC_FORCED_RETIRE_DEATH") == "1";
        var liveRetireAuto = Environment.GetEnvironmentVariable("AAEMU_ZONEGO_NPC_LIVE_RETIRE_AUTO") == "1";
        if (skillFamilies && (continuousCombat || multiGuard || repeatGuard || deathRespawn || corpseStop || forcedRetireDeath || liveRetireAuto))
            throw new ArgumentException("Skill-family controls require the existing single original canonical session");
        if (continuousCombat && (multiGuard || repeatGuard || deathRespawn || corpseStop || forcedRetireDeath || liveRetireAuto))
            throw new ArgumentException("Continuous combat requires the normal single canonical profile without lifecycle variants");
        if (liveRetireAuto && (!deathRespawn || corpseStop || forcedRetireDeath)) throw new ArgumentException("Live retirement/automatic birth requires deathRespawn and excludes corpse Stop/forced death controls");
        if (forcedRetireDeath && (!deathRespawn || corpseStop)) throw new ArgumentException("Forced retirement/death requires deathRespawn and excludes the corpse Stop control");
        if (corpseStop && !deathRespawn) throw new ArgumentException("Corpse Stop control requires the explicit GM death/respawn consumer");
        if (deathRespawn && !repeatGuard) throw new ArgumentException("NPC death/automatic respawn requires the existing repeated canonical consumer");
        if (multiGuard && repeatGuard) throw new ArgumentException("Repeated encounters and simultaneous two-guard cohorts are distinct bounded consumers");
        if (roaming3497 && (!twoZones || multiGuard || repeatGuard || skillFamilies || continuousCombat || deathRespawn)) throw new ArgumentException("Roaming3497 uses the existing two-source application and its normal journeys");
        if (otherSoloRoaming && !roaming3497) throw new ArgumentException("Other solo source extends the existing original roaming/two-zone application");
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
            ["two_zones"] = twoZones, ["other_solo_roaming_enabled"] = otherSoloRoaming,
            ["ApplicationStarted"] = false, ["passed"] = false, ["multi_guard"] = multiGuard, ["repeat_guard"] = repeatGuard, ["npc_death_respawn"] = deathRespawn, ["npc_corpse_stop"] = corpseStop, ["npc_forced_retire_death"] = forcedRetireDeath, ["npc_live_retire_auto"] = liveRetireAuto,
            ["continuous_combat_enabled"] = continuousCombat,
            ["skill_families_control_enabled"] = skillFamilies,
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
        var beforeCorpse = WorldIntegration.TryHandleGoZoneNpcCorpse;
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
            facts["host_plan_controls"]=ValidateHostPlanControls(check);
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
            // The same reactive3497 control now walks its canonical Player out
            // along a qualified destination before EOF, requiring a translated
            // NPC return. This is only its isolated test deadline, not AI time.
            var longReturn3497 = roaming3497 && Environment.GetEnvironmentVariable("AAEMU_ZONEGO_REACTIVE_ROAMING3497") == "1";
            // Third owner adds its22s idle observation, <=30s natural range wait and joined EOF.
            var consumerSeconds = deathRespawn || roamingDeathRespawn || focusScenario == "hold-lifecycle" ? 600 : skillFamilies ? 300 : repeatGuard ? 180 : otherSoloRoaming ? 210 : longReturn3497 ? 150 : 90;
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
                check(backend.Plan.InitialNpcSlots == (GroundSoloRoamingEnabled?GroundSoloInitialSlots:2) && backend.Plan.InitialNpcSpawns.Count == (GroundSoloRoamingEnabled?GroundSoloInitialSlots:2),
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
            GoZoneBackendHostBirth? roamingBirth = null;
            if (roaming3497)
            {
                var initialSlots=focusScenario is "hold-position" or "hold-lifecycle"?OriginalHoldInitialSlots():GroundSoloRoamingEnabled?GroundSoloInitialSlots:2;
                check(backend.Plan.InitialNpcSlots == initialSlots && backend.Plan.InitialNpcSpawns.Count == initialSlots,
                    "original3497 shares the179 owner with its guard and optional distinct original3484 slot");
                var second = await backend.RequestInitialNpcAsync(1, startup.Token).ConfigureAwait(false);
                check(second != birth && second == await backend.RequestInitialNpcAsync(1, startup.Token).ConfigureAwait(false),
                    "original3497 has its own idempotent source slot and full life");
                births.Add(second); roamingBirth = second;
            }
            if(focusScenario is "hold-position" or "hold-lifecycle")births.Add(await backend.RequestInitialNpcAsync(2,startup.Token).ConfigureAwait(false));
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
            if (skillFamilies)
            {
                // These controls use real per-session H4 events and World
                // receipts, not the Scene FSM transcript. Keep the observer's
                // original bound; do not retain seven idle sessions of history.
                await workerView.StopReadOnlyRingAsync().ConfigureAwait(false);
                facts["skill_family_worker_observer_scope"] = "startup H4/mobility only; each canonical session separately stores its real Player H4 event; no full gameplay transcript";
            }
            Save("original-host-observed-before-canonical-Character");
            facts["metrics_idle_window_seconds"] = 5;
            // Observe five idle seconds before Create/4C, consuming no LoggedOn immunity.
            Save("metrics-idle-before-Character");
            await Task.Delay(TimeSpan.FromSeconds(5), consumer.Token).ConfigureAwait(false);
            Save("metrics-Character-start");
            var repeatProgress = new Dictionary<string, object?> { ["passed"] = false, ["completed_sessions"] = 0 };
            if (repeatGuard) facts["repeated_guard_lifecycle_progress"] = repeatProgress;
            var source137Cohort = focusScenario == null && !skillFamilies && !repeatGuard && !multiGuard ? ReadSource137ApplicationCohort("/guard-route.json", check) : null;
            Dictionary<string,object?> canonical;
            facts["focus_scenario"] = focusScenario;
            if (focusScenario != null)
            {
                canonical = focusScenario == "roaming-lifecycle"
                    ? await RunRoamingDeathRespawnCharacterAsync(output,game,backend,mainWorld!,roamingBirth!.Value,workerView,consumer.Token,check).ConfigureAwait(false)
                    : focusScenario == "hold-lifecycle"
                    ? await RunHoldDeathRespawnCharacterAsync(output,game,backend,mainWorld!,births[2],workerView,consumer.Token,check).ConfigureAwait(false)
                    : focusScenario == "hold-position"
                    ? await RunHoldPositionCharacterAsync(output,game,backend,mainWorld!,workerView,consumer.Token,check,Save).ConfigureAwait(false)
                    : focusScenario == "aggressive-roaming"
                    ? await RunAggressiveRoamingCharacterAsync(output,game,backend,mainWorld!,workerView,consumer.Token,check,Save).ConfigureAwait(false)
                    : focusScenario == "other-roaming"
                    ? await RunOtherSoloRoamingCharacterAsync(output,game,backend,mainWorld!,workerView,consumer.Token,check,Save).ConfigureAwait(false)
                    : await RunRoaming3497CharacterAsync(output,game,backend,mainWorld!,roamingBirth!.Value,workerView,consumer.Token,check).ConfigureAwait(false);
                if(focusScenario=="hold-position"&&File.Exists("/hold-crossarm-route.json")){
                    var crossarm=await RunHoldPositionCharacterAsync(output,game,backend,mainWorld!,workerView,consumer.Token,check,Save,crossarm:true).ConfigureAwait(false);
                    check(crossarm["passed"] is true,"original7669 own canonical session completes after legacy hold regression");
                    canonical["crossarm_character"]=crossarm;
                }
                check(canonical["passed"] is true,"selected focused canonical scenario completed with EOF/SQL");
                facts["canonical_character"] = canonical;
                facts["scenarios_executed"] = new[] { focusScenario };
            }
            else
            {
            if (source137Cohort != null)
            {
                using var setup = JsonDocument.Parse(File.ReadAllBytes("/guard-route.json"));
                var rejectedGoal = setup.RootElement.GetProperty("RouteUnavailableControlGoal");
                check(setup.RootElement.GetProperty("RouteUnavailableControlReason").GetString() == "no_route",
                    "negative route setup was rejected by the same original-source Go proof");
                var eventStart = workerView.Events.Length;
                var heldCohort = source137Cohort with { AccountId = 0x7f000002, CharacterName = "Routehold",
                    Goal = new Vector2(rejectedGoal[0].GetSingle(), rejectedGoal[1].GetSingle()),
                    ExpectedEncounter = 0, EventStart = eventStart,
                    EntryControl = (player, life, eof) => ObserveUnavailableRouteAsync(backend, mainWorld!, birth,
                        workerView, player, life, eventStart, eof, consumer.Token, check) };
                facts["route_unavailable_character"] = await CanonicalCharacterSession.RunAsync(Path.Combine(output, "route-unavailable"),
                    game, backend, mainWorld!, birth, consumer.Token, check, workerView, "/guard-route.json", cohort: heldCohort).ConfigureAwait(false);
                check(((Dictionary<string, object?>)facts["route_unavailable_character"]!)["passed"] is true,
                    "unreachable route retained worker and joined original Character EOF/SQL");
                source137Cohort = source137Cohort with { EventStart = workerView.Events.Length };
            }
            if (otherSoloRoaming)
                facts["other_solo_roaming_character"] = await RunOtherSoloRoamingCharacterAsync(output, game, backend, mainWorld!,
                    workerView, consumer.Token, check, Save).ConfigureAwait(false);
            if (roamingBirth is { } actualRoaming)
                facts["roaming3497_character"] = await RunRoaming3497CharacterAsync(output,game,backend,mainWorld!,
                    actualRoaming,workerView,consumer.Token,check).ConfigureAwait(false);
            canonical = twoZones
                ? (await RunTwoZoneCharactersAsync(output,game,backend,mainWorld!,birth,workerView,
                    source137Cohort ?? throw new InvalidOperationException("Two-zone control requires the existing original137 setup"),
                    consumer.Token,check).ConfigureAwait(false))
                : skillFamilies
                ? await RunSkillFamilyCharactersAsync(output, game, backend, mainWorld!, birth, workerView, consumer.Token, check).ConfigureAwait(false)
                : repeatGuard
                ? await RunRepeatedGuardCharactersAsync(output, game, backend, mainWorld!, birth, workerView, consumer.Token, check, repeatProgress, deathRespawn, corpseStop, forcedRetireDeath, liveRetireAuto).ConfigureAwait(false)
                : multiGuard
                ? await RunMultiGuardCharactersAsync(output, game, backend, mainWorld!, births.ToArray(), workerView, consumer.Token, check).ConfigureAwait(false)
                : await CanonicalCharacterSession.RunAsync(output, game, backend, mainWorld!, birth, consumer.Token, check,
                    workerView, "/guard-route.json", cohort: source137Cohort, continuousCombat: continuousCombat).ConfigureAwait(false);
            check(canonical["passed"] is true, "canonical Character entry, configured combat journey and actual EOF completed through the original consumers");
            if(twoZones)
            {
                facts["secondary_zone_character"]=canonical["secondary_zone_character"];
                facts["two_zone_composition"]=canonical["two_zone_composition"];
                canonical.Remove("secondary_zone_character");canonical.Remove("two_zone_composition");
            }
            facts["canonical_character"] = canonical;
            if (roamingDeathRespawn)
                facts["roaming_death_respawn_character"] = await RunRoamingDeathRespawnCharacterAsync(output, game, backend, mainWorld!,
                    roamingBirth ?? throw new InvalidOperationException("Original roaming birth missing"), workerView, consumer.Token, check).ConfigureAwait(false);
            }
            if (source137Cohort != null)
            {
                var events = workerView.Events;
                var blockedIndex = Array.FindIndex(events, e => e.TryGetProperty("scene", out var scene) &&
                    scene.GetProperty("phase").GetString() == "acquiring" &&
                    scene.TryGetProperty("source_static_blocked", out var blocked) && blocked.GetBoolean());
                check(blockedIndex >= 0, "actual source137 geometry blocks the initial acquired Actor pair");
                var readIndex = Enumerable.Range(0, blockedIndex).Where(i => events[i].TryGetProperty("aim_read", out var read) &&
                    read.GetProperty("Available").GetBoolean() && read.TryGetProperty("snapshot", out _)).DefaultIfEmpty(-1).Last();
                check(readIndex >= 0, "source137 blocker follows an accepted real World Aim read through the existing worker");
                var snapshot = events[readIndex].GetProperty("aim_read").GetProperty("snapshot");
                var pair = snapshot.GetProperty("Pair"); var blockedScene = events[blockedIndex].GetProperty("scene");
                check(Probe.SameCanonicalGoRef(pair.GetProperty("Caster"), blockedScene.GetProperty("NPC")) &&
                    Probe.SameCanonicalGoRef(pair.GetProperty("Target"), blockedScene.GetProperty("Target")),
                    "the actual static blocker and preceding World read retain both exact full lives");
                check(snapshot.GetProperty("CasterFacts").GetProperty("ModelID").GetUInt32() == 10 &&
                    snapshot.GetProperty("TargetFacts").GetProperty("ModelID").GetUInt32() == 18,
                    "the actual setup preserves the original NPC/Player model definitions without a shape override");
                facts["source137_actual_acquisition"] = new { passed = true, source_setup = "/guard-route.json",
                    accepted_World_Go_Aim_read = events[readIndex], source_blocked_acquisition = events[blockedIndex],
                    full_life_pair_matched = true, actor_poses_from_original_factory_and_character_entry = true,
                    global_native_physics_or_full_AI_claimed = false };
            }
            facts["Character_provisioned"] = true;
            if (!corpseStop)
            {
                // Observe five seconds with the real host/capture live after joined EOF/return.
                Save("metrics-idle-after-return");
                await Task.Delay(TimeSpan.FromSeconds(5), consumer.Token).ConfigureAwait(false);
                Save("metrics-idle-after-return-finished");
            }
            else Save("corpse-Stop-control-joined-with-World-still-live-before-SIGTERM");
            await workerView.StopReadOnlyRingAsync().ConfigureAwait(false);
            facts["worker_event_observer"] = new { read_only_original_ring = true, events = workerView.Events.Length,
                no_ring_overrun = true, scope = roamingDeathRespawn ? "through fresh B cycle and original canonical EOF/SQL; Tool sampler ends before unchanged loot expiry, which is checked by exact World corpse ownership; productive capture/worker remain live"
                    : skillFamilies ? "startup H4/mobility only; per-session canonical H4 events and World family receipts are separate evidence"
                    : corpseStop ? "through exact corpse claim/ReplicaRETIRE and canonical EOF, not B combat/return" : "bounded observations through canonical combat/return; not raw private TCP or worker EOF" };
            facts["resource_snapshot_timing"] = corpseStop ? "after explicit Host Stop, before application SIGTERM" : "before application SIGTERM/Host Stop";
            facts["capture_before_stop"] = backend.CaptureSchedule.Summary;
            facts["worker_pid"] = backend.Worker.ProcessId;
            facts["owner_before_stop"] = backend.Owner.Summary;
            facts["zone_owners_before_stop"]=backend.ZoneHosts.Select(z=>new{z.Plan.Mapping,z.Plan.Key,owner=z.Owner.Summary,capture=z.CaptureSchedule.Summary}).ToArray();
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
                facts["zone_owners_after_stop"]=backend?.ZoneHosts.Select(z=>new{z.Plan.Mapping,z.IsStarted,z.IsStopped,owner=z.Owner.Summary,capture=z.CaptureSchedule.Summary}).ToArray();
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
                    Corpse = ReferenceEquals(WorldIntegration.TryHandleGoZoneNpcCorpse, beforeCorpse),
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
                    check(backend!.ZoneHosts.All(z=>z.IsStopped && !z.IsStarted && z.Owner.Summary is {Births:0,Live:0,Pending:0,Closed:true} &&
                        z.CaptureSchedule.Summary is {Disposed:true,Closed:true,Busy:false,Timeouts:0} &&
                        z.CaptureSchedule.Summary.Started==z.CaptureSchedule.Summary.Completed),
                        "all selected zones join exact owner/capture teardown before shared registry and hooks detach");
                    check(mainWorld is { IsDisposed: true, MutationGate: not null } && worlds!.GetWorlds().Length == 0 &&
                        !game!.IsStarted && !stream!.IsStarted, "original WorldManager.Stop disposed/index-cleared Main0 after listeners stopped");
                    check(ReferenceEquals(WorldIntegration.TryHandleGoZoneNpcCorpse, beforeCorpse) &&
                        ReferenceEquals(WorldIntegration.PreparePlayerBackendSession, beforePlayer) &&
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

    // Original percent damage in these skills can kill even a fully loaded
    // level55 Character. Fresh canonical sessions preserve the original damage
    // and death rules while qualifying every root, rather than rewriting HP.
    static async Task<Dictionary<string, object?>> RunSkillFamilyCharactersAsync(string output, Server game,
        GoZoneBackendHost backend, WorldInstance world, GoZoneBackendHostBirth birth, HostedWorkerView view,
        CancellationToken ct, Action<bool, string> check)
    {
        var sessions = new List<Dictionary<string, object?>>();
        var cases = new[] { "20276", "39547", "39549", "39552", "cancel-apply", "cancel-plot", "EOF-child" };
        for (var index = 0; index < cases.Length; index++)
        {
            Vector2 goal = default;
            WorldMutationGate.Run(world, () => {
                check(backend.Owner.TryGetNpc(birth.ObjId, out var npc, out var life) && life == birth.Life,
                    "all skill controls reuse one original NPC life");
                goal = new(npc.Transform.World.Position.X + (cases[index] is "20276" or "cancel-plot" ? 14f : 2f),
                    npc.Transform.World.Position.Y);
            });
            var spec = new CanonicalCharacterSession.Cohort(0, 0, 0x7f000001u + (uint)index, "Skillhero" + (char)('a' + index), goal,
                "e82f208668867db2dd5f491943f8d003b93c3c8501c884bd687848923a9c1bca",
                "ded65d17dd3b0a7ecbdf5a87be9b0540078fdafc77bceaf09e7ed7e68f6fb04b", false,
                (_, _) => Task.CompletedTask, () => Task.CompletedTask, () => Task.CompletedTask, 0)
                { SkillFamilyCase = cases[index] };
            sessions.Add(await CanonicalCharacterSession.RunAsync(Path.Combine(output, "skill-" + cases[index]), game,
                backend, world, birth, ct, check, view, "/guard-route.json", spec).ConfigureAwait(false));
        }
        return new() { ["passed"] = true, ["character_sessions"] = sessions,
            ["skill_families_control"] = new { passed = true, all_four_original_templates = true,
                real_EOF_joined = true, cases, independent_original_Characters = sessions.Count,
                original_percent_damage_and_death_preserved = true, AI_selection_activated = false, Leap_movement_accepted = false } };
    }

    // A encounter1 completes, then canonical session2 retires active A and
    // completes against B with the same Player. No NPC pose/HP/target is assigned.
    static async Task<Dictionary<string, object?>> RunRepeatedGuardCharactersAsync(string output, Server game,
        GoZoneBackendHost backend, WorldInstance world, GoZoneBackendHostBirth birth, HostedWorkerView view,
        CancellationToken ct, Action<bool, string> check, Dictionary<string, object?> progress, bool deathRespawn = false, bool corpseStop = false, bool forcedRetireDeath = false, bool liveRetireAuto = false)
    {
        var owner = backend.Owner; var worldId = world.Id; var workerPid = backend.Worker.ProcessId;
        var currentBirth = birth; Npc? retainedCorpse = null;
        var sessions = new List<Dictionary<string, object?>>(); var idleReceipts = new List<JsonElement>(); var watermarks = new List<int>();
        var active = new Dictionary<string, object?> { ["passed"] = false, ["NPC_A"] = birth };
        progress["active_NPC_retirement"] = active;
        async Task<GoZoneBackendHostBirth> ReplaceActive(Character player, GoWorldDirectLifeHandle playerLife)
        {
            currentBirth = await RetireActiveNpcAsync(backend, world, birth, player, playerLife, view, active, ct, check, automatic: liveRetireAuto).ConfigureAwait(false);
            return currentBirth;
        }
        async Task<GoZoneBackendHostBirth> KillActive(Character player, GoWorldDirectLifeHandle playerLife,
            Func<ushort, PacketStream, Task<long>> send)
        {
            WorldMutationGate.Run(world, () => {
                check(owner.TryGetNpc(birth.ObjId, out var actual, out var life) && life == birth.Life,
                    "GM death retains the exact original A reference, never a synthetic actor");
                retainedCorpse = actual;
            });
            currentBirth = await KillAndAutomaticallyRespawnNpcAsync(backend, world, birth, player, playerLife,
                send, view, active, ct, check, forcedRetireDeath: forcedRetireDeath).ConfigureAwait(false)
                ?? throw new InvalidOperationException("Productive automatic birth returned a Stop-only result");
            return currentBirth;
        }
        async Task<Dictionary<string, object?>> StopCorpseControl(Character player, GoWorldDirectLifeHandle playerLife,
            Func<ushort, PacketStream, Task<long>> send, Func<Task> closeAndJoinEOF)
        {
            WorldMutationGate.Run(world, () => {
                check(owner.TryGetNpc(birth.ObjId, out var actual, out var life) && life == birth.Life,
                    "Stop control retains the exact original A before original GM death");
                retainedCorpse = actual;
            });
            var noReplacement = await KillAndAutomaticallyRespawnNpcAsync(backend, world, birth, player, playerLife,
                send, view, active, ct, check, closeAndJoinEOF).ConfigureAwait(false);
            check(noReplacement == null && active["corpse_stop_EOF_ready"] is true,
                "Stop control explicitly ends its canonical session at real EOF without claiming B combat or return");
            return new() { ["passed"] = true, ["corpse_stop_control"] = active,
                ["completed_B_combat_or_return"] = false };
        }
        for (var index = 0; index < 2; index++)
        {
            var watermark = view.Events.Length; watermarks.Add(watermark);
            var spec = new CanonicalCharacterSession.Cohort(0, 0, 0x7f000001u + (uint)index,
                index == 0 ? "Probehero" : "Probeagain", new Vector2(15723.26171875f, 15086.3916015625f),
                "e82f208668867db2dd5f491943f8d003b93c3c8501c884bd687848923a9c1bca",
                "ded65d17dd3b0a7ecbdf5a87be9b0540078fdafc77bceaf09e7ed7e68f6fb04b", true,
                (_, _) => Task.CompletedTask, () => Task.CompletedTask, () => Task.CompletedTask, 0)
                { EventStart = watermark, ExpectedEncounter = (ulong)index + 1,
                    AfterActiveTarget = index == 1 && (!deathRespawn || liveRetireAuto) ? ReplaceActive : null,
                    AfterActiveTargetWithInput = index == 1 && deathRespawn && !corpseStop && !liveRetireAuto ? KillActive : null,
                    ActiveTargetControlWithInput = index == 1 && corpseStop ? StopCorpseControl : null,
                    ExpectedAccessLevel = deathRespawn ? 50 : 0, ForcedRetireDeath = index == 1 && forcedRetireDeath, LiveRetireAutomatic = index == 1 && liveRetireAuto };
            var session = await CanonicalCharacterSession.RunAsync(Path.Combine(output, "encounter-" + (index + 1)), game,
                backend, world, birth, ct, check, view, "/guard-route.json", spec).ConfigureAwait(false);
            check(session["passed"] is true, "each canonical session joins its original EOF after configured productive combat");
            sessions.Add(session); progress["completed_sessions"] = sessions.Count;
            if (corpseStop && index == 1)
            {
                check(retainedCorpse != null && active["corpse_stop_EOF_ready"] is true,
                    "Stop begins only after real canonical EOF plus the common SQL/table/token/session checks");
                var corpse = retainedCorpse!;
                var normal = ZoneSession.Instance.All.Single(n => n.Id == owner.Ticket.NormalSessionId);
                var priorPlayerFactory = WorldIntegration.PreparePlayerBackendSession;
                var priorCorpseHandler = WorldIntegration.TryHandleGoZoneNpcCorpse;
                var expiredBefore = owner.CorpseSummary.Expired;
                WorldMutationGate.Run(world, () => {
                    var snapshot = owner.GetCorpseSnapshots().Single(x => x.Life == birth.Life);
                    check(snapshot.GoReplicaRetired && !snapshot.GameLifeEnded && !snapshot.Released &&
                        owner.CorpseSummary.Count == 1 && DateTime.UtcNow < corpse.Despawn &&
                        ReferenceEquals(world.GetBaseUnit(birth.ObjId), corpse) && !corpse.GameActorLifeEnded &&
                        normal.Units.TryGet(birth.ObjId, out _) && backend.Registry.PlayerSessionCount == 0 &&
                        !backend.Directory.TryGetLive(birth.Life.Assignment.Endpoint, birth.ObjId, out _),
                        "exact retired replica remains a pending World corpse before its unchanged original deadline");
                    active["before_Stop"] = new { utc = DateTime.UtcNow, snapshot, owner = owner.Summary,
                        corpse_summary = owner.CorpseSummary, World_still_live = !world.IsDisposed,
                        automatic_birth_may_be_pending_or_already_committed = true };
                });
                await view.StopReadOnlyRingAsync().ConfigureAwait(false);
                await backend.StopAsync(ct).ConfigureAwait(false); // Never while holding the World gate.
                WorldMutationGate.Run(world, () => {
                    check(!world.IsDisposed && ReferenceEquals(WorldManager.Instance.GetWorld(world.Id), world) &&
                        backend.IsStopped && !backend.IsStarted && owner.Summary is { Closed: true, Births: 0, Live: 0, Pending: 0 } &&
                        owner.CorpseSummary is { Count: 0, Retired: 0, Pending: 0 } && owner.CorpseSummary.Expired == expiredBefore &&
                        corpse.GameActorLifeEnded && world.GetBaseUnit(birth.ObjId) == null && !normal.Units.TryGet(birth.ObjId, out _) &&
                        !owner.HasClaimedNpcCorpse(birth.Life) && !backend.Registry.IsKeyFenced(owner.Ticket.Key) &&
                        backend.Registry.PlayerSessionCount == 0 && backend.Worker.Completion.IsCompletedSuccessfully && backend.Worker.ExitCode == 0 &&
                        backend.CaptureSchedule.Summary is { Disposed: true, Closed: true, Busy: false } &&
                        !ReferenceEquals(WorldIntegration.PreparePlayerBackendSession, priorPlayerFactory) &&
                        !ReferenceEquals(WorldIntegration.TryHandleGoZoneNpcCorpse, priorCorpseHandler),
                        "Host Stop joins process/readers/automatic-birth operations and exact corpse cleanup before global World disposal");
                    active["after_Stop_before_SIGTERM"] = new { passed = true, utc = DateTime.UtcNow, A_life = birth.Life,
                        corpse.GameActorLifeEnded, owner = owner.Summary, corpse_summary = owner.CorpseSummary,
                        worker_exit = backend.Worker.ExitCode, automatic_operation_join = "Host Stop awaits Finished and observes Completion",
                        World_still_live = true, raw_A_absent = true, index_A_absent = true,
                        ID_release_once_runtime_counter_available = false,
                        ID_release_once_scope = "Birth.Released source guard; no public allocator read-only counter; repeated Stop control below",
                        no_B_combat_or_return_claim = true };
                });
                var afterFirstStop = owner.CorpseSummary;
                await backend.StopAsync(ct).ConfigureAwait(false);
                WorldMutationGate.Run(world, () => check(owner.CorpseSummary == afterFirstStop && world.GetBaseUnit(birth.ObjId) == null,
                    "repeated joined Host Stop preserves the terminal corpse result without another expiry"));
                active["passed"] = true; progress["passed"] = true;
                return new() { ["passed"] = true, ["repeat_guard"] = true, ["npc_death_respawn"] = true, ["npc_corpse_stop"] = true,
                    ["character_sessions"] = sessions, ["corpse_stop_control"] = active, ["NPC_A"] = birth,
                    ["NPC_A_RETIRE_ACK"] = active["NPC_A_RETIRE_ACK"], ["completed_idle_events"] = idleReceipts,
                    ["combat_journey"] = new { passed = true, completed_encounters = 1, second_session_is_Stop_control = true },
                    ["scope"] = "A1 complete; canonical GM session2 original death/ReplicaRETIRE/EOF, Host Stop before original corpse deadline; no B combat/return or natural-expiry acceptance" };
            }
            JsonElement idle = default;
            var timer = Stopwatch.StartNew();
            while (idle.ValueKind != JsonValueKind.Object && timer.Elapsed < TimeSpan.FromSeconds(10))
            {
                ct.ThrowIfCancellationRequested();
                idle = view.Events.Skip(watermark).FirstOrDefault(e => e.TryGetProperty("scene", out var scene) &&
                    Probe.SameCanonicalGoRef(scene.GetProperty("NPC"), currentBirth.ActorRef) && scene.GetProperty("phase").GetString() == "idle" &&
                    scene.GetProperty("encounter").GetUInt64() == 1 && scene.GetProperty("completed_encounters").GetUInt64() == 1);
                if (idle.ValueKind != JsonValueKind.Object) await Task.Delay(10, ct).ConfigureAwait(false);
            }
            check(idle.ValueKind == JsonValueKind.Object, "current full-life encounter1 reaches known-empty idle");
            idleReceipts.Add(idle); progress["last_completed_idle"] = idle;
            WorldMutationGate.Run(world, () => {
                check(ReferenceEquals(backend.Owner, owner) && ReferenceEquals(WorldManager.Instance.GetWorld(worldId), world) &&
                    !world.IsDisposed && backend.Worker.ProcessId == workerPid && backend.Registry.PlayerSessionCount == 0 &&
                    owner.TryGetNpc(currentBirth.ObjId, out var npc, out var life) && life == currentBirth.Life &&
                    ReferenceEquals(world.GetBaseUnit(currentBirth.ObjId), npc) && npc.CurrentTarget == null && npc.CurrentAggroTarget == null &&
                    !npc.IsInBattle && npc.AggroTable.IsEmpty && npc.GameAggroFacts is { } source && !source.Summary.Unsynced,
                    "same World/worker/owner is healthy after each actual A or B full-life completed encounter");
            });
        }
        var firstEntry = JsonSerializer.SerializeToElement(sessions[0]["canonical_entry"]);
        var secondEntry = JsonSerializer.SerializeToElement(sessions[1]["canonical_entry"]);
        check(firstEntry.GetProperty("character").GetProperty("Id").GetUInt32() != secondEntry.GetProperty("character").GetProperty("Id").GetUInt32(),
            "both sessions use distinct original persistent Characters");
        check(currentBirth.Life != birth.Life && active.ContainsKey("RETIRE_event_index"), "session2 exercised the configured active A lifecycle and productive B birth");
        var oldSceneAfterRetire = view.Events.Skip((int)active["RETIRE_event_index"]! + 1).Count(e =>
            e.TryGetProperty("scene", out var scene) && Probe.SameCanonicalGoRef(scene.GetProperty("NPC"), birth.ActorRef));
        check(oldSceneAfterRetire == 0, "captured retired A generates no further Scene FSM phases after its exact RETIRE receipt through B return");
        active["old_A_Scene_events_after_RETIRE"] = oldSceneAfterRetire;
        if (deathRespawn && !forcedRetireDeath && !liveRetireAuto)
        {
            // Keep the existing 16k/16MiB transcript bound. The host reader,
            // capture schedule and original corpse clock continue independently.
            await view.StopReadOnlyRingAsync().ConfigureAwait(false);
            active["Tool_transcript_coverage"] = "ends after A death, automatic B birth, B combat/EOF and return; natural corpse expiry is World/Owner evidence, not a complete subsequent wire transcript";
            active["Tool_transcript_stopped_utc"] = DateTime.UtcNow;
            check(retainedCorpse != null, "GM variant retains the original dead A only for exact lifecycle evidence, without a weak-reference/RAM claim");
            var corpse = retainedCorpse!;
            var expiryClock = Stopwatch.StartNew();
            while (owner.CorpseSummary.LastExpiredLife != birth.Life)
            {
                ct.ThrowIfCancellationRequested();
                if (backend.Worker.HasExited || owner.Summary.Revoking) throw new IOException("Host failed while awaiting original corpse expiry");
                await Task.Delay(100, ct).ConfigureAwait(false);
            }
            WorldMutationGate.Run(world, () => {
                var summary = owner.CorpseSummary;
                var presentB = owner.TryGetNpc(currentBirth.ObjId, out var liveB, out var lifeB);
                check(summary.Count == 0 && summary.Pending == 0 && summary.Retired == 0 && summary.Expired == 1 &&
                    summary.LastExpiredLife == birth.Life && corpse.GameActorLifeEnded && DateTime.UtcNow >= corpse.Despawn &&
                    world.GetBaseUnit(birth.ObjId) == null && !owner.HasClaimedNpcCorpse(birth.Life) &&
                    presentB && lifeB == currentBirth.Life &&
                    ReferenceEquals(world.GetBaseUnit(currentBirth.ObjId), liveB) && liveB.Hp > 0 && !liveB.GameActorLifeEnded &&
                    owner.Summary.Live == 1 && owner.Summary.Births == 1 && backend.Registry.PlayerSessionCount == 0 &&
                    !backend.Directory.TryGetLive(birth.Life.Assignment.Endpoint, birth.ObjId, out _),
                    "original corpse expiry releases A exactly once while the same B life remains the sole operational NPC");
                var normal = ZoneSession.Instance.All.Single(c => c.Id == owner.Ticket.NormalSessionId);
                check(!normal.Units.TryGet(birth.ObjId, out _) && normal.Units.TryGet(currentBirth.ObjId, out _),
                    "A normal bookkeeping is removed only at natural expiry, without a second B population release");
                active["natural_corpse_expiry"] = new { passed = true, observed_utc = DateTime.UtcNow,
                    wait_seconds_after_B_return = expiryClock.Elapsed.TotalSeconds, original_deadline = corpse.Despawn,
                    A_life = birth.Life, corpse.GameActorLifeEnded, corpse.Hp, summary, same_B_life = lifeB,
                    B = OriginalGuardData.Describe(liveB), owner = owner.Summary, no_full_wire_coverage_after_B_return = true };
            });
        }
        active["passed"] = true; progress["passed"] = true;
        return new() { ["passed"] = true, ["repeat_guard"] = true, ["character_sessions"] = sessions,
            ["active_NPC_retirement"] = active, ["npc_death_respawn"] = deathRespawn, ["npc_forced_retire_death"] = forcedRetireDeath, ["npc_live_retire_auto"] = liveRetireAuto, ["encounter_watermarks"] = watermarks, ["completed_idle_events"] = idleReceipts,
            ["NPC_A"] = birth, ["NPC_A_RETIRE_ACK"] = active["NPC_A_RETIRE_ACK"], ["NPC_B"] = currentBirth, ["NPC_B_H4_ACK"] = active["NPC_B_H4_ACK"],
            ["same_object_id_ABA_exercised"] = currentBirth.ObjId == birth.ObjId, ["same_worker_pid"] = workerPid, ["same_World_id"] = worldId,
            ["combat_journey"] = new { passed = true, encounters = sessions.Select(x => x["combat_journey"]).ToArray() },
            ["scope"] = liveRetireAuto
                ? "explicit config GM50 without kill: A1 complete; A2 live exact Owner retirement/cleanup then Go automatic birth B, same canonical Player combat/EOF/return; no Recreate/request_birth/death/corpse/natural-expiry stimulus"
                : forcedRetireDeath
                ? "GM50 A1 complete; A2 original054TCP then same-World-gate RetireNpcAsync reservation followed by original098 body Decode/Command/Kill; full A retirement/dead-H4-before-RETIRE, automatic B combat/EOF/return; no098TCP, corpse-coexistence or natural-expiry claim in this control"
                : deathRespawn
                ? "explicit original-config GM50: A encounter1 complete; session2 original ChangeTarget/Chat /kill, completed Game death and Native-qualified automatic B birth, B encounter1 with SAME Player; natural A corpse expiry, no ordinary-player lethal-skill claim"
                : "A encounter1 complete; session2 sees A active retirement then B encounter1 complete with the SAME live Player; two completed A encounters remain prior86/87 evidence",
            ["manual_NPC_movement_HP_or_target"] = false, ["login_accepted"] = false };
    }

    // Explicit GM fixture, through the SAME original Game TCP/parser/permission
    // path. No direct command Execute, NPC health setter or lifecycle shortcut.
    static async Task<GoZoneBackendHostBirth?> KillAndAutomaticallyRespawnNpcAsync(GoZoneBackendHost backend, WorldInstance world,
        GoZoneBackendHostBirth original, Character player, GoWorldDirectLifeHandle playerLife,
        Func<ushort, PacketStream, Task<long>> send, HostedWorkerView view, Dictionary<string, object?> facts,
        CancellationToken ct, Action<bool, string> check, Func<Task>? closeAndJoinEOF = null, bool forcedRetireDeath = false)
    {
        var owner = backend.Owner; var connection = player.Connection;
        var session = connection.BackendSession; var disconnect = connection.DisconnectCompletion;
        var ticket = owner.Ticket;
        var normal = ZoneSession.Instance.All.Single(c => c.Id == ticket.NormalSessionId);
        Npc oldNpc = null!;
        bool PlayerStillLive() => player.Hp > 0 && ReferenceEquals(connection.ActiveChar, player) &&
            ReferenceEquals(connection.BackendSession, session) && session != null && ReferenceEquals(session.Character, player) &&
            !connection.IsClosing && !disconnect.IsCompleted && ReferenceEquals(world.GetUnit(player.ObjId), player) &&
            ReferenceEquals(WorldManager.Instance.GetCharacterByObjId(player.ObjId), player) &&
            backend.Directory.TryGetLive(playerLife.Assignment.Endpoint, player.ObjId, out var live) &&
            GoWorldDirectLifeHandle.From(live) == playerLife && backend.Registry.PlayerSessionCount == 1;
        bool ExactLife(JsonElement value, GoWorldDirectLifeHandle life) =>
            value.GetProperty("Token").GetUInt64() == life.Token && value.GetProperty("ID").GetUInt32() == life.ObjId &&
            value.GetProperty("Kind").GetByte() == (byte)life.Kind &&
            GoActorDigest.Read(value.GetProperty("SnapshotSHA256").EnumerateArray().Select(x => x.GetByte()).ToArray()) == life.SnapshotSha256;
        async Task Wait(Func<bool> condition, string message)
        {
            var timer = Stopwatch.StartNew();
            while (!condition())
            {
                ct.ThrowIfCancellationRequested();
                if (backend.Worker.HasExited || owner.Summary.Revoking) throw new IOException("Host failed awaiting " + message);
                if (timer.Elapsed > TimeSpan.FromSeconds(60)) throw new TimeoutException(message);
                await Task.Delay(10, ct).ConfigureAwait(false);
            }
        }
        WorldMutationGate.Run(world, () => {
            check(owner.TryGetNpc(original.ObjId, out oldNpc, out var life) && life == original.Life && PlayerStillLive() &&
                CharacterManager.Instance.GetEffectiveAccessLevel(player) == 50 && AccessLevelManager.Instance.GetLevel("kill") == 50 &&
                ReferenceEquals(world.GetBaseUnit(original.ObjId), oldNpc) && oldNpc.Hp > 0 &&
                ReferenceEquals(oldNpc.CurrentTarget, player) && ReferenceEquals(oldNpc.CurrentAggroTarget, player) && oldNpc.IsInBattle &&
                oldNpc.AggroTable.TryGetValue(player.ObjId, out var row) && ReferenceEquals(row.Owner, player) && row.GetComponents().Direct > 0 &&
                player.IsInAggroListOf.TryGetValue(oldNpc.ObjId, out var reverse) && ReferenceEquals(reverse, oldNpc),
                "GM50 death starts at the exact real active A/Player pair with original configured command permission");
            facts["before_GM_death"] = new { NPC = OriginalGuardData.Describe(oldNpc), NPC_life = life,
                Player = new { player.Id, player.ObjId, player.Hp, player.AccessLevel, life = playerLife },
                original_command = "/kill", required_access = 50, ordinary_player_skill_damage_claimed = false,
                Tool_NPC_HP_pose_or_manual_DoDie = false, corpse = owner.CorpseSummary };
        });
        var start = view.Events.Length;
        var targetBody = new PacketStream().WriteBc(original.ObjId);
        var targetSequence = await send(CSOffsets.CSChangeTargetPacket, targetBody).ConfigureAwait(false);
        await Wait(() => { var exact = false; WorldMutationGate.Run(world, () => exact =
            PlayerStillLive() && ReferenceEquals(player.CurrentTarget, oldNpc)); return exact; }, "original 054 target selection").ConfigureAwait(false);
        var chatBody = new PacketStream().Write((byte)0).Write((ulong)0).Write("").Write((byte)0).Write("/kill").Write((byte)0).Write(0);
        long? chatSequence = null; Task? forcedRetirement = null; Exception? forcedDecodeFailure = null;
        if (forcedRetireDeath)
        {
            WorldMutationGate.Run(world, () => {
                check(PlayerStillLive() && ReferenceEquals(player.CurrentTarget, oldNpc) &&
                    ReferenceEquals(world.GetBaseUnit(original.ObjId), oldNpc) && oldNpc.Hp > 0,
                    "forced race starts with the selected exact live A and same canonical Player inside one World gate");
                forcedRetirement = owner.RetireNpcAsync(ticket, oldNpc, original.Life);
                // The original packet body Decode is the existing Game seam,
                // deliberately injected under the SAME gate after reservation.
                // This control does not attribute opcode098 to TCP ingress.
                try { new CSSendChatMessagePacket { Connection = connection }.Decode(new PacketStream(chatBody.GetBytes())); }
                catch (Exception error) { forcedDecodeFailure = error; } // Join the reserved Task before preserving this primary.
                facts["forced_retire_death_inside_gate"] = new { passed = false, phase = "reserved-retire-then-original-Decode-under-one-gate",
                    A_life = original.Life, body098_TCP = false, original_body_Decode = true,
                    retire_task_status = forcedRetirement.Status.ToString(), Decode_error = forcedDecodeFailure?.ToString(), oldNpc.Hp, oldNpc.GameActorLifeEnded,
                    completed_death_claim_present = owner.HasClaimedNpcCorpse(original.Life),
                    corpse_snapshot = owner.GetCorpseSnapshots().SingleOrDefault(c => c.Life == original.Life),
                    owner = owner.Summary, corpse = owner.CorpseSummary, observed_utc = DateTime.UtcNow };
            });
        }
        else chatSequence = await send(CSOffsets.CSSendChatMessagePacket, chatBody).ConfigureAwait(false);
        facts["GM_054_TCP_stimulus"] = new { target_sequence = targetSequence, target_opcode = CSOffsets.CSChangeTargetPacket,
            target_body_hex = Convert.ToHexString(targetBody.GetBytes()) };
        facts[forcedRetireDeath ? "GM_Game_Decode_stimulus" : "GM_Game_TCP_stimulus"] = new { target_sequence = targetSequence, target_opcode = CSOffsets.CSChangeTargetPacket,
            target_body_hex = Convert.ToHexString(targetBody.GetBytes()), chat_sequence = chatSequence,
            chat_opcode = CSOffsets.CSSendChatMessagePacket, chat_body_hex = Convert.ToHexString(chatBody.GetBytes()),
            original_GamePacket_World_gate = true, original_CommandManager_permission = true,
            body098_TCP = !forcedRetireDeath, injected_original_body_Decode_under_reserved_retire_gate = forcedRetireDeath,
            original_Kill_side_effects_include_target_clear_and_Player_battle_false = true };
        if (forcedRetireDeath)
        {
            Exception? retirementFailure = null, drainFailure = null;
            try { await (forcedRetirement ?? throw new InvalidOperationException("No retirement reservation Task")).WaitAsync(ct).ConfigureAwait(false); }
            catch (Exception error) { retirementFailure = error; }
            try { await owner.DrainAsync().WaitAsync(ct).ConfigureAwait(false); }
            catch (Exception error) { drainFailure = error; }
            facts["forced_retire_death"] = new { passed = false, phase = "retirement-and-owner-drain-joined",
                A_life = original.Life, retire_task_status = forcedRetirement?.Status.ToString(),
                Decode_error = forcedDecodeFailure?.ToString(), retirement_error = retirementFailure?.ToString(), drain_error = drainFailure?.ToString(),
                owner = owner.Summary, corpse = owner.CorpseSummary, observed_utc = DateTime.UtcNow,
                successful_RetireTask_alone_is_not_acceptance = true };
            if (forcedDecodeFailure != null || retirementFailure != null || drainFailure != null)
                throw new AggregateException("Reserved retirement/death must join without owner failure",
                    new[] { forcedDecodeFailure, retirementFailure, drainFailure }.OfType<Exception>());
            check(!owner.Summary.Revoking && !owner.Summary.Closed,
                "reserved-retire/death leaves the owner healthy even when the retirement Task itself succeeds");
            WorldMutationGate.Run(world, () => {
                check(oldNpc.Hp == 0 && oldNpc.GameActorLifeEnded && world.GetBaseUnit(original.ObjId) == null &&
                    !owner.TryGetNpc(original.ObjId, out _, out _) && !normal.Units.TryGet(original.ObjId, out _) &&
                    !backend.Directory.TryGetLive(original.Life.Assignment.Endpoint, original.ObjId, out _) &&
                    owner.CorpseSummary is { Count: 0, Pending: 0, Retired: 0, Expired: 0 } && PlayerStillLive(),
                    "forced full retirement ends/deletes exact dead A without a corpse lease/expiry and preserves the same admitted Player");
                facts["forced_full_removal_completed"] = new { passed = true, exactLife = original.Life, NPC_Hp = oldNpc.Hp, oldNpc.GameActorLifeEnded,
                    A_World_index_and_normal_raw_absent = true, Player_life = playerLife, Player_Hp = player.Hp,
                    owner = owner.Summary, corpse = owner.CorpseSummary, no_explicit_recreate_or_request_birth = true };
            });
        }
        else
        {
            await Wait(() => { var claimed = false; WorldMutationGate.Run(world, () => claimed = oldNpc.Hp == 0 &&
                owner.HasClaimedNpcCorpse(original.Life) && owner.GetCorpseSnapshots().Any(c => c.Life == original.Life &&
                    c.DeathCompletedTimestamp > 0 && c.DeathCompletedUtc.Kind == DateTimeKind.Utc)); return claimed; },
                "completed original Game DoDie corpse claim, not merely a command log").ConfigureAwait(false);
            facts["completed_Game_death"] = owner.GetCorpseSnapshots().Single(c => c.Life == original.Life);
        }
        bool IsRetirement(JsonElement e) => e.TryGetProperty("actor", out var a) && a.TryGetProperty("HasReceipt", out var h) && h.GetBoolean() &&
            a.GetProperty("Receipt") is var r && r.GetProperty("Operation").GetUInt16() == 4 && r.GetProperty("Status").GetUInt16() == 1 &&
            r.GetProperty("Epoch").GetUInt64() == original.Life.Assignment.Epoch && ExactLife(r, original.Life);
        if (closeAndJoinEOF != null)
        {
            JsonElement stopDeadH4 = default;
            await Wait(() => {
                var corpse = owner.GetCorpseSnapshots().SingleOrDefault(c => c.Life == original.Life);
                if (!corpse.GoReplicaRetired || corpse.DeadObservationRevision == 0) return false;
                stopDeadH4 = view.Events.Skip(start).FirstOrDefault(e => e.TryGetProperty("actor", out var a) &&
                    a.TryGetProperty("HasObservation", out var h) && h.GetBoolean() &&
                    Probe.SameCanonicalGoRef(a.GetProperty("Actor").GetProperty("Ref"), original.ActorRef) &&
                    a.GetProperty("ObservationAck").GetProperty("Epoch").GetUInt64() == original.Life.Assignment.Epoch &&
                    a.GetProperty("ObservationAck").GetProperty("RuntimeWorldID").GetUInt32() == world.Id &&
                    ExactLife(a.GetProperty("ObservationAck").GetProperty("Actor"), original.Life) &&
                    a.GetProperty("ObservationAck").GetProperty("WorldStateRevision").GetUInt64() == corpse.DeadObservationRevision &&
                    a.GetProperty("Observation").GetProperty("State").GetProperty("HP").GetInt32() == 0);
                return stopDeadH4.ValueKind == JsonValueKind.Object && view.Events.Skip(start).Any(IsRetirement);
            }, "Stop control exact final dead H4 and ReplicaRETIRE").ConfigureAwait(false);
            WorldMutationGate.Run(world, () => {
                check(PlayerStillLive() && owner.CorpseSummary.Count == 1 && DateTime.UtcNow < oldNpc.Despawn &&
                    ReferenceEquals(world.GetBaseUnit(original.ObjId), oldNpc) && !oldNpc.GameActorLifeEnded &&
                    normal.Units.TryGet(original.ObjId, out _) && !backend.Directory.TryGetLive(original.Life.Assignment.Endpoint, original.ObjId, out _),
                    "Stop control crosses real replica retirement with same live Player and a pending original corpse");
            });
            facts["NPC_A_DEAD_H4_ACK"] = stopDeadH4;
            facts["NPC_A_RETIRE_ACK"] = view.Events.Skip(start).First(IsRetirement);
            facts["RETIRE_event_index"] = Array.FindIndex(view.Events, start, IsRetirement);
            await closeAndJoinEOF().ConfigureAwait(false);
            check(disconnect.IsCompletedSuccessfully && connection.BackendSession == null &&
                backend.Registry.PlayerSessionCount == 0 && connection.ActiveChar == null,
                "original EOF joins Player retirement/logout before Host Stop");
            facts["corpse_stop_EOF_ready"] = true;
            return null; // Explicit control outcome, not a fabricated B birth.
        }
        // Only the original death scheduler may request the new life. No extra
        // retirement, recreate, control or sleep is used to manufacture its due.
        var replacement = await backend.WaitForAutomaticNpcBirthAsync(0, original, ct).ConfigureAwait(false);
        check((forcedRetireDeath || replacement.ObjId != original.ObjId) && replacement.Life != original.Life &&
            replacement.Life.Assignment == original.Life.Assignment && replacement.Life.Token != original.Life.Token &&
            replacement.ActorRef.GetProperty("Generation").GetUInt64() != original.ActorRef.GetProperty("Generation").GetUInt64(),
            "automatic B has a fresh full life; only the corpse variant requires a different ID while A reserves its ID");
        JsonElement firstH4 = default;
        await Wait(() => {
            firstH4 = view.Events.Skip(start).FirstOrDefault(e => e.TryGetProperty("actor", out var a) &&
                a.TryGetProperty("HasObservation", out var h) && h.GetBoolean() &&
                Probe.SameCanonicalGoRef(a.GetProperty("Actor").GetProperty("Ref"), replacement.ActorRef) &&
                a.GetProperty("ObservationAck").GetProperty("Epoch").GetUInt64() == replacement.Life.Assignment.Epoch &&
                a.GetProperty("ObservationAck").GetProperty("RuntimeWorldID").GetUInt32() == world.Id &&
                ExactLife(a.GetProperty("ObservationAck").GetProperty("Actor"), replacement.Life));
            return firstH4.ValueKind == JsonValueKind.Object && view.Events.Skip(start).Any(IsRetirement);
        }, "automatic B first full-life H4 and A exact RETIRE ACK").ConfigureAwait(false);
        var expectedDeadRevision = forcedRetireDeath ? 0UL : owner.GetCorpseSnapshots().Single(c => c.Life == original.Life).DeadObservationRevision;
        var retirementEventIndex = Array.FindIndex(view.Events, start, IsRetirement);
        var deadH4 = view.Events.Take(retirementEventIndex).Skip(start).LastOrDefault(e => e.TryGetProperty("actor", out var a) &&
            a.TryGetProperty("HasObservation", out var h) && h.GetBoolean() &&
            Probe.SameCanonicalGoRef(a.GetProperty("Actor").GetProperty("Ref"), original.ActorRef) &&
            a.GetProperty("ObservationAck").GetProperty("Epoch").GetUInt64() == original.Life.Assignment.Epoch &&
            a.GetProperty("ObservationAck").GetProperty("RuntimeWorldID").GetUInt32() == world.Id &&
            ExactLife(a.GetProperty("ObservationAck").GetProperty("Actor"), original.Life) &&
            a.GetProperty("ObservationAck").GetProperty("WorldStateRevision").GetUInt64() > 0 &&
            (expectedDeadRevision == 0 || a.GetProperty("ObservationAck").GetProperty("WorldStateRevision").GetUInt64() == expectedDeadRevision) &&
            ((GoActorObservationFlags)a.GetProperty("Observation").GetProperty("State").GetProperty("Flags").GetUInt32() & GoActorObservationFlags.Dead) != 0 &&
            a.GetProperty("Observation").GetProperty("State").GetProperty("HP").GetInt32() == 0);
        check(deadH4.ValueKind == JsonValueKind.Object, forcedRetireDeath
            ? "full retirement has an exact-life final dead A H4 ACK"
            : "original dead A final H4 ACK matches the corpse's exact completed death revision");
        facts["NPC_A_DEAD_H4_ACK"] = deadH4;
        facts["death_timestamp_frequency"] = Stopwatch.Frequency;
        facts["NPC_A_RETIRE_ACK"] = view.Events.Skip(start).First(IsRetirement);
        facts["RETIRE_event_index"] = Array.FindIndex(view.Events, start, IsRetirement);
        facts["NPC_B"] = replacement; facts["NPC_B_H4_ACK"] = firstH4;
        if (forcedRetireDeath)
        {
            var deadIndex = Array.FindIndex(view.Events, start, e => e.Equals(deadH4));
            check(deadIndex >= start && deadIndex < (int)facts["RETIRE_event_index"]!,
                "forced full retirement publishes exact final dead H4 ACK before exact A RETIRE ACK");
            WorldMutationGate.Run(world, () => {
                var presentB = owner.TryGetNpc(replacement.ObjId, out var liveB, out var lifeB);
                check(presentB && lifeB == replacement.Life && !ReferenceEquals(liveB, oldNpc) &&
                    ReferenceEquals(world.GetBaseUnit(replacement.ObjId), liveB) && oldNpc.GameActorLifeEnded &&
                    owner.CorpseSummary.Count == 0 && owner.CorpseSummary.Expired == 0 && owner.Summary.Live == 1 &&
                    !owner.Summary.Revoking && !owner.Summary.Closed && PlayerStillLive() &&
                    player.IsInAggroListOf.Values.All(n => !ReferenceEquals(n, oldNpc)),
                    "automatic B is a new operational life with old A ended and the same live canonical Player, even if original allocator reused A ID");
                facts["forced_retire_death"] = new { passed = true, A_life = original.Life, B_life = lifeB,
                    A_dead_H4_event_index = deadIndex, A_RETIRE_event_index = facts["RETIRE_event_index"],
                    same_object_id_observed = replacement.ObjId == original.ObjId, B = OriginalGuardData.Describe(liveB),
                    same_Player_life = playerLife, player.Hp, owner = owner.Summary, corpse = owner.CorpseSummary,
                    body098_TCP = false, no_explicit_recreate_or_request_birth = true };
            });
            return replacement;
        }
        WorldMutationGate.Run(world, () => {
            var corpse = owner.GetCorpseSnapshots().Single(c => c.Life == original.Life);
            var presentB = owner.TryGetNpc(replacement.ObjId, out var liveB, out var lifeB);
            check(corpse.GoReplicaRetired && corpse.DeadObservationRevision > 0 && !corpse.GameLifeEnded && !corpse.Released &&
                !oldNpc.GameActorLifeEnded && oldNpc.Hp == 0 && ReferenceEquals(world.GetBaseUnit(original.ObjId), oldNpc) &&
                oldNpc.CurrentTarget == null && oldNpc.CurrentAggroTarget == null && oldNpc.AggroTable.IsEmpty &&
                !backend.Directory.TryGetLive(original.Life.Assignment.Endpoint, original.ObjId, out _) &&
                normal.Units.TryGet(original.ObjId, out _) && ZoneSession.Instance.All.Any(c => ReferenceEquals(c, normal)) &&
                presentB && lifeB == replacement.Life &&
                ReferenceEquals(world.GetBaseUnit(replacement.ObjId), liveB) && PlayerStillLive() &&
                player.IsInAggroListOf.Values.All(n => !ReferenceEquals(n, oldNpc)) && owner.Summary.Live == 1 &&
                !owner.Summary.Closed && !owner.Summary.Revoking,
                "dead A corpse/ID coexists with operational B while the same live canonical Player remains admitted without EOF");
            facts["corpse_A_and_live_B_coexistence"] = new { passed = true, observed_utc = DateTime.UtcNow,
                seconds_from_completed_Game_death = (Stopwatch.GetTimestamp() - corpse.DeathCompletedTimestamp) / (double)Stopwatch.Frequency,
                corpse, A_life = original.Life, B_life = lifeB, A = OriginalGuardData.Describe(oldNpc), B = OriginalGuardData.Describe(liveB),
                Player_life = playerLife, player.Hp, normal_A_ID_reserved = true,
                respawn_anchor = "Native-qualified death callback + original10s, not corpse removal; exact Host control/receipt evidence required",
                expiry_deadline_not_modified = oldNpc.Despawn, no_explicit_Tool_retire_or_recreate = true };
        });
        return replacement;
    }

    static async Task<GoZoneBackendHostBirth> RetireActiveNpcAsync(GoZoneBackendHost backend, WorldInstance world,
        GoZoneBackendHostBirth original, Character player, GoWorldDirectLifeHandle playerLife, HostedWorkerView view,
        Dictionary<string, object?> facts, CancellationToken ct, Action<bool, string> check, bool automatic = false)
    {
        var owner = backend.Owner; var connection = player.Connection;
        var normalTicket = owner.Ticket;
        // Raw public enumeration is intentional: filtered Native routing APIs
        // correctly exclude this Go connection and cannot identify this witness.
        var normal = ZoneSession.Instance.All.Single(c => c.Id == normalTicket.NormalSessionId);
        check(normal.ZoneId == normalTicket.Key.OwnerZoneId && normal.InstanceId == normalTicket.Key.JoinInstanceId,
            "active retirement captures the actual public normal-session identity from the exact owner ticket");
        var session = connection.BackendSession; var disconnect = connection.DisconnectCompletion;
        Npc oldNpc = null!; AAEmu.Game.Models.Game.Units.GameAggroFactsSource? oldSource = null;
        bool ExactLife(JsonElement value, GoWorldDirectLifeHandle expected) =>
            value.GetProperty("Token").GetUInt64() == expected.Token && value.GetProperty("ID").GetUInt32() == expected.ObjId &&
            value.GetProperty("Kind").GetByte() == (byte)expected.Kind &&
            GoActorDigest.Read(value.GetProperty("SnapshotSHA256").EnumerateArray().Select(x => x.GetByte()).ToArray()) == expected.SnapshotSha256;
        async Task<JsonElement> WaitEvent(Func<JsonElement, bool> predicate, int start, string description)
        {
            var clock = Stopwatch.StartNew();
            while (clock.Elapsed < TimeSpan.FromSeconds(10))
            {
                ct.ThrowIfCancellationRequested(); var found = view.Events.Skip(start).FirstOrDefault(predicate);
                if (found.ValueKind == JsonValueKind.Object) return found.Clone();
                if (backend.Worker.HasExited) throw new IOException("Backend exited awaiting " + description + ": " + backend.Worker.StderrTail);
                await Task.Delay(10, ct).ConfigureAwait(false);
            }
            throw new TimeoutException(description);
        }
        (DateTime LastLogin, int Hp, int Mp, uint Zone) ReadSql()
        {
            using var sql = AAEmu.Commons.Utils.DB.MySQL.CreateConnection(); using var command = sql.CreateCommand();
            command.CommandText = "SELECT c.hp,c.mp,c.zone_id,a.last_login FROM characters c JOIN accounts a ON a.account_id=c.account_id WHERE c.id=@id AND c.account_id=@account";
            command.Parameters.AddWithValue("@id", player.Id); command.Parameters.AddWithValue("@account", player.AccountId);
            using var row = command.ExecuteReader(); check(row.Read(), "active retirement retains original canonical Character/account SQL rows");
            return (DateTime.SpecifyKind(row.GetDateTime("last_login"), DateTimeKind.Utc), row.GetInt32("hp"), row.GetInt32("mp"), row.GetUInt32("zone_id"));
        }
        object PlayerSnapshot() => new { player.Id, player.ObjId, player.AccountId, player.Hp, player.Mp, player.IsVisible,
            player.IsOnline, player.WorldEntryCompleted, player.IsInBattle, player.Transform.InstanceId, player.Transform.ZoneId,
            exact_life = playerLife, exact_backend_session = ReferenceEquals(connection.BackendSession, session),
            disconnect_pending = !disconnect.IsCompleted, closing = connection.IsClosing,
            reverse = player.IsInAggroListOf.Select(pair => new { pair.Key, pair.Value.ObjId }).ToArray() };
        WorldMutationGate.Run(world, () => {
            var playerLive = backend.Directory.TryGetLive(playerLife.Assignment.Endpoint, player.ObjId, out var live);
            check(owner.TryGetNpc(original.ObjId, out oldNpc, out var life) && life == original.Life &&
                ReferenceEquals(world.GetBaseUnit(oldNpc.ObjId), oldNpc) && player.Hp > 0 &&
                ReferenceEquals(oldNpc.CurrentTarget, player) && ReferenceEquals(oldNpc.CurrentAggroTarget, player) && oldNpc.IsInBattle &&
                oldNpc.AggroTable.TryGetValue(player.ObjId, out var row) && ReferenceEquals(row.Owner, player) && row.GetComponents().Direct > 0 &&
                player.IsInAggroListOf.TryGetValue(oldNpc.ObjId, out var reverse) && ReferenceEquals(reverse, oldNpc) &&
                session != null && ReferenceEquals(session.Character, player) && ReferenceEquals(connection.ActiveChar, player) &&
                ReferenceEquals(world.GetUnit(player.ObjId), player) && !disconnect.IsCompleted && !connection.IsClosing &&
                playerLive && GoWorldDirectLifeHandle.From(live) == playerLife && backend.Registry.PlayerSessionCount == 1,
                "hot retirement starts at actual target/aggro/reverse/battle with exact live canonical Player and lease");
            oldSource = oldNpc.GameAggroFacts; check(oldSource != null, "active A has its original facts authority");
            if (automatic)
            {
                check(oldNpc.Hp > 0 && owner.CorpseSummary is { Count: 0, Expired: 0 },
                    "automatic live-retire variant starts from alive A without a corpse or expiry");
                facts["live_retire_before"] = new { original.Life, NPC_Hp = oldNpc.Hp, oldNpc.GameActorLifeEnded,
                    Player = PlayerSnapshot(), owner = owner.Summary, corpse = owner.CorpseSummary,
                    no_kill_HP_set_DoDie_or_Injected_chat = true };
            }
            facts["before_retire"] = new { NPC = OriginalGuardData.Describe(oldNpc), NPC_life = life, Player = PlayerSnapshot(),
                direct = oldNpc.AggroTable[player.ObjId].GetComponents().Direct, source = oldSource!.Summary };
        });
        var sqlBefore = ReadSql(); facts["SQL_before_retire"] = new { sqlBefore.LastLogin, sqlBefore.Hp, sqlBefore.Mp, sqlBefore.Zone };
        var retireStart = view.Events.Length;
        var retirementTask = owner.RetireNpcAsync(owner.Ticket, oldNpc, original.Life);
        await retirementTask.WaitAsync(ct).ConfigureAwait(false);
        if (automatic) await owner.DrainAsync().WaitAsync(ct).ConfigureAwait(false);
        bool IsRetirement(JsonElement e) => e.TryGetProperty("actor", out var a) && a.TryGetProperty("HasReceipt", out var h) && h.GetBoolean() &&
            a.GetProperty("Receipt") is var r && r.GetProperty("Operation").GetUInt16() == 4 && r.GetProperty("Status").GetUInt16() == 1 &&
            r.GetProperty("Epoch").GetUInt64() == original.Life.Assignment.Epoch && ExactLife(r, original.Life);
        var retirement = await WaitEvent(IsRetirement, retireStart, "active A exact RETIRE ACK").ConfigureAwait(false);
        facts["NPC_A_RETIRE_ACK"] = retirement; facts["RETIRE_event_index"] = Array.FindIndex(view.Events, IsRetirement);
        WorldMutationGate.Run(world, () => {
            var playerLive = backend.Directory.TryGetLive(playerLife.Assignment.Endpoint, player.ObjId, out var live);
            check(oldNpc.GameActorLifeEnded && oldNpc.CurrentTarget == null && oldNpc.CurrentAggroTarget == null && !oldNpc.IsInBattle &&
                oldNpc.AggroTable.IsEmpty && oldNpc.GameAggroFacts == null && oldSource is { Summary: { Capturing: false, AuthorityAttached: false } } &&
                !owner.TryGetNpc(original.ObjId, out _, out _) && world.GetBaseUnit(original.ObjId) == null &&
                !backend.Directory.TryGetLive(original.Life.Assignment.Endpoint, original.ObjId, out _) &&
                ZoneSession.Instance.All.Any(c => ReferenceEquals(c, normal)) && normal.Id == normalTicket.NormalSessionId &&
                normal.ZoneId == normalTicket.Key.OwnerZoneId && normal.InstanceId == normalTicket.Key.JoinInstanceId &&
                owner.Ticket == normalTicket && !owner.Summary.Revoking && !owner.Summary.Closed && !normal.Units.TryGet(original.ObjId, out _) &&
                player.IsInAggroListOf.Values.All(unit => !ReferenceEquals(unit, oldNpc)) && player.Hp > 0 &&
                ReferenceEquals(world.GetUnit(player.ObjId), player) && ReferenceEquals(WorldManager.Instance.GetCharacterByObjId(player.ObjId), player) &&
                ReferenceEquals(connection.ActiveChar, player) && ReferenceEquals(connection.BackendSession, session) &&
                !connection.IsClosing && !disconnect.IsCompleted && backend.Registry.PlayerSessionCount == 1 &&
                playerLive && GoWorldDirectLifeHandle.From(live) == playerLife,
                "A retirement joins target/facts/reverse cleanup while the SAME Player stays alive, indexed and admitted without EOF");
            facts["after_retire_before_recreate"] = new { original.Life, oldNpc.GameActorLifeEnded, old_targets_and_aggro_empty = true,
                old_source = oldSource!.Summary, Player = PlayerSnapshot(), no_Player_RETIRE_or_EOF = true,
                retained_normal_identity = new { normal.Id, normal.ZoneId, normal.InstanceId, ticket = normalTicket },
                HP_unchanged_since_invocation_not_claimed = true };
        });
        var sqlAfter = ReadSql(); check(sqlAfter.LastLogin == sqlBefore.LastLogin, "active NPC retirement does not perform positive-account logout timestamp persistence");
        facts["SQL_after_retire_before_recreate"] = new { sqlAfter.LastLogin, sqlAfter.Hp, sqlAfter.Mp, sqlAfter.Zone, row_still_present = true };
        if (automatic)
        {
            WorldMutationGate.Run(world, () => {
                check(oldNpc.Hp > 0 && oldNpc.GameActorLifeEnded && retirementTask.IsCompletedSuccessfully &&
                    !owner.Summary.Revoking && !owner.Summary.Closed && owner.CorpseSummary is { Count: 0, Expired: 0 },
                    "exact live A full retirement completes healthy without death/corpse/expiry before automatic birth observation");
                facts["live_retire_after_full_retire"] = new { original.Life, NPC_Hp = oldNpc.Hp, oldNpc.GameActorLifeEnded,
                    retirement_Task_joined = true, owner_Drain_joined = true, Player = PlayerSnapshot(),
                    owner = owner.Summary, corpse = owner.CorpseSummary };
            });
            facts["live_retire_automatic"] = new { passed = false, phase = "awaiting-original-Go-automatic-birth",
                A_life = original.Life, explicit_Recreate_or_request_birth = false };
        }
        var replacement = automatic
            ? await backend.WaitForAutomaticNpcBirthAsync(0, original, ct).ConfigureAwait(false)
            : await backend.RecreateNpcAsync(0, original, ct).ConfigureAwait(false);
        check(replacement.Life != original.Life && replacement.Life.Assignment == playerLife.Assignment && replacement.Life.Token != original.Life.Token &&
            replacement.ActorRef.GetProperty("Generation").GetUInt64() != original.ActorRef.GetProperty("Generation").GetUInt64(),
            "B is a new full NPC life in the unchanged Player's productive assignment");
        var firstH4 = await WaitEvent(e => e.TryGetProperty("actor", out var a) && a.TryGetProperty("HasObservation", out var h) && h.GetBoolean() &&
            Probe.SameCanonicalGoRef(a.GetProperty("Actor").GetProperty("Ref"), replacement.ActorRef) &&
            a.GetProperty("ObservationAck").GetProperty("Epoch").GetUInt64() == replacement.Life.Assignment.Epoch &&
            a.GetProperty("ObservationAck").GetProperty("RuntimeWorldID").GetUInt32() == world.Id &&
            ExactLife(a.GetProperty("ObservationAck").GetProperty("Actor"), replacement.Life), retireStart, "B first exact-life H4 ACK").ConfigureAwait(false);
        facts["NPC_B"] = replacement; facts["NPC_B_H4_ACK"] = firstH4;
        WorldMutationGate.Run(world, () => {
            check(owner.TryGetNpc(replacement.ObjId, out var npc, out var life) && life == replacement.Life,
                "stale-A control starts from the actual B binding");
            var position = npc.Transform.World.Position; var rotation = npc.Transform.World.Rotation; var hp = npc.Hp; var mp = npc.Mp; var source = npc.GameAggroFacts;
            var rejected = false;
            try { _ = owner.RetireNpcAsync(owner.Ticket, oldNpc, original.Life); }
            catch (InvalidOperationException error) when (error.Message == "NPC retirement requires exact owner ticket/Unit/life") { rejected = true; }
            var present = owner.TryGetNpc(replacement.ObjId, out var after, out var afterLife);
            check(rejected && present && ReferenceEquals(after, npc) && afterLife == replacement.Life && ReferenceEquals(after.GameAggroFacts, source) &&
                after.Transform.World.Position == position && after.Transform.World.Rotation == rotation && after.Hp == hp && after.Mp == mp && !after.GameActorLifeEnded &&
                ReferenceEquals(connection.BackendSession, session) && !disconnect.IsCompleted && backend.Registry.PlayerSessionCount == 1,
                "synchronous stale A retirement cannot mutate B or the surviving canonical session");
            facts["B_before_continued_combat"] = new { replacement.ObjId, replacement.Life, replacement.ActorRef,
                NPC = OriginalGuardData.Describe(after), Player = PlayerSnapshot(), same_object_id_observed = replacement.ObjId == original.ObjId,
                stale_A_retire_rejected = rejected, comparison_and_rejection_share_one_World_gate = true };
        });
        if (automatic)
        {
            WorldMutationGate.Run(world, () => {
                var present = owner.TryGetNpc(replacement.ObjId, out var npc, out var life);
                check(present && life == replacement.Life && !ReferenceEquals(npc, oldNpc) &&
                    oldNpc.Hp > 0 && oldNpc.GameActorLifeEnded && owner.CorpseSummary is { Count: 0, Expired: 0 } &&
                    !owner.Summary.Revoking && !owner.Summary.Closed,
                    "automatic B is a fresh full life after alive A retirement, including permitted original ID reuse");
                facts["live_retire_automatic"] = new { passed = true, A_life = original.Life, A_Hp_after_full_retire = oldNpc.Hp,
                    B_life = life, NPC_A_RETIRE_ACK = retirement, NPC_B_H4_ACK = firstH4, Player = PlayerSnapshot(),
                    same_object_id_observed = replacement.ObjId == original.ObjId, owner = owner.Summary, corpse = owner.CorpseSummary,
                    explicit_Recreate_or_request_birth = false, death_or_chat_Decode_stimulus = false };
            });
        }
        return replacement;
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
    // Source geometry witness for the same existing application Scene. It only
    // provisions the canonical Character before Save/Load/entry; gameplay and
    // movement remain the original production owner/World/Game operations.
    static object ValidateHostPlanControls(Action<bool,string> check)
    {
        var original=File.ReadAllBytes("/out/application-inputs/runtime.json");
        var path=Path.Combine(Path.GetTempPath(),"zonego-host-plan-controls.json");
        var config=new GoZoneBackendHostConfig{Enabled=true,WorkerExecutable="/zoneworker",
            WorkerSha256=Convert.ToHexString(SHA256.HashData(File.ReadAllBytes("/zoneworker"))).ToLowerInvariant(),RuntimeConfigPath=path};
        IReadOnlyList<GoZoneBackendHostPlan> Read(JsonNode root){var bytes=System.Text.Encoding.UTF8.GetBytes(root.ToJsonString());File.WriteAllBytes(path,bytes);
            config.RuntimeConfigSha256=Convert.ToHexString(SHA256.HashData(bytes)).ToLowerInvariant();return config.ReadPlans();}
        var node=JsonNode.Parse(original)!;var plans=Read(node);
        check(plans.Count==node["zones"]!.AsArray().Count,"all explicit owner plans validate before any shared resource is created");
        var controls=new List<string>();
        if(plans.Count>=2)
        {
            foreach(var name in new[]{"duplicate_scope","wrong_runtime","empty_spawns","too_many_owners"})
            {
                var bad=JsonNode.Parse(original)!;var zones=bad["zones"]!.AsArray();
                if(name=="duplicate_scope"){zones[1]!["owner_zone_id"]=plans[0].Key.OwnerZoneId;zones[1]!["spatial_zone_id"]=plans[0].Mapping.SpatialZoneId;}
                if(name=="wrong_runtime")zones[1]!["runtime_world_id"]=7;
                if(name=="empty_spawns")zones[1]!["expected_npc_spawns"]=new JsonArray();
                if(name=="too_many_owners")while(zones.Count<33)zones.Add(zones[0]!.DeepClone());
                var rejected=false;try{Read(bad);}catch(InvalidOperationException){rejected=true;}
                check(rejected,"invalid second/aggregate plan rejected before any process, registry or hook");controls.Add(name);
            }
        }
        if(SelfAreaSoloPopulationEnabled)
        {
            var cohort=plans.Single(p=>p.Mapping.SpatialZoneId==179);
            check(cohort.InitialNpcSpawns.Count(s=>s.SpawnerId==4905)==SelfAreaSoloPopulationCount &&
                Enumerable.Range(2,SelfAreaSoloPopulationCount).All(i=>!cohort.IsDeathRespawnSlot(i)),
                "one authenticated source binding preserves both original cohort slots without death rights");
            foreach(var name in new[]{"self_area_absent","self_area_wrong_placements","self_area_wrong_idle_source","self_area_wrong_origin","self_area_respawn","self_area_duplicate_binding"})
            {
                var bad=JsonNode.Parse(original)!;
                var zone=bad["zones"]!.AsArray().Single(z=>z!["owner_zone_id"]!.GetValue<uint>()==179)!;
                var bindings=zone["spawn_scenes"]!.AsArray();
                var binding=bindings.Single(b=>b!["spawner_id"]!.GetValue<uint>()==4905)!;
                var scene=binding["scene"]!;
                if(name=="self_area_absent")scene["roaming"]!.AsObject().Remove("self_area");
                if(name=="self_area_wrong_placements")scene["roaming"]!["self_area"]!["placements"]!["sha256"]=new string('0',64);
                if(name=="self_area_wrong_idle_source")scene["roaming"]!["idle_source"]!["sha256"]=new string('0',64);
                if(name=="self_area_wrong_origin")scene["roaming"]!["self_area"]!["zone_origin"]![0]=0;
                if(name=="self_area_respawn")scene["death_respawn"]=true;
                if(name=="self_area_duplicate_binding")bindings.Add(binding.DeepClone());
                var rejected=false;try{Read(bad);}catch(InvalidOperationException){rejected=true;}
                check(rejected,"invalid repeated source binding rejected before World/worker startup: "+name);controls.Add(name);
            }
        }
        File.Delete(path);
        return new {passed=true,valid_owner_count=plans.Count,rejected=controls.ToArray(),no_runtime_resources_created=true};
    }

    static async Task<Dictionary<string,object?>> RunTwoZoneCharactersAsync(string output, Server game, GoZoneBackendHost root,
        WorldInstance world, GoZoneBackendHostBirth firstBirth, HostedWorkerView view, CanonicalCharacterSession.Cohort first,
        CancellationToken ct, Action<bool,string> check)
    {
        using var stop=CancellationTokenSource.CreateLinkedTokenSource(ct);var token=stop.Token;
        using var setup=JsonDocument.Parse(File.ReadAllBytes("/guard-second-zone.json"));var data=setup.RootElement;
        check(data.GetProperty("zone_key").GetUInt32()==142 && data.GetProperty("World").GetUInt32()==0 && root.ZoneHosts.Count==(OtherSoloRoamingEnabled&&!GroundSoloRoamingEnabled?3:2)+OriginalHoldDefinedFistSpawns().Select(s=>s.Owner).Where(owner=>owner is not (179 or 142 or 149)).Distinct().Count(),
            "composition retains original Main0 spatial179/142 and the explicitly selected owner count");
        var other=root.ForZone(142);
        check(ReferenceEquals(root.ForZone(179),root) && !ReferenceEquals(other,root) &&
            ReferenceEquals(other.Worker,root.Worker) && ReferenceEquals(other.Registry,root.Registry) && ReferenceEquals(other.Directory,root.Directory) &&
            !ReferenceEquals(other.Owner,root.Owner) && other.Owner.Ticket.ActorAssignment.Endpoint.ZoneId==142 &&
            root.Owner.Ticket.ActorAssignment.Endpoint.ZoneId==179,
            "two distinct exact owners share one productive worker/registry/directory");
        var secondBirth=await other.RequestInitialNpcAsync(0,token).ConfigureAwait(false);
        check(secondBirth.Life!=firstBirth.Life && secondBirth.ObjId!=firstBirth.ObjId,
            "zone-local slot0 publishes separate canonical NPC lives");
        if(Environment.GetEnvironmentVariable("AAEMU_ZONEGO_SECOND_SCENE")=="1")
            return await RunTwoQualifiedZoneScenesAsync(output,game,root,other,world,firstBirth,secondBirth,view,first,
                token,check).ConfigureAwait(false);
        var entered=new TaskCompletionSource(TaskCreationOptions.RunContinuationsAsynchronously);
        var damage=new TaskCompletionSource(TaskCreationOptions.RunContinuationsAsynchronously);
        var eofDone=new TaskCompletionSource(TaskCreationOptions.RunContinuationsAsynchronously);
        var goal=data.GetProperty("Player");
        var second=new CanonicalCharacterSession.Cohort(0,0,0x7f000003,"Probezoned",new Vector2(goal[0].GetSingle(),goal[1].GetSingle()),
            Convert.ToHexString(SHA256.HashData(File.ReadAllBytes("/guard-second-zone.json"))).ToLowerInvariant(),"",false,
            (_,_)=>Task.CompletedTask,()=>Task.CompletedTask,()=>Task.CompletedTask,1) {
            EntryControl=async(player,life,eof)=> {
                int hp=0;Vector3 npcPose=default;
                WorldMutationGate.Run(world,()=> {
                    check(other.Owner.TryGetNpc(secondBirth.ObjId,out var npc,out var current) && current==secondBirth.Life &&
                        !root.Owner.TryGetNpc(secondBirth.ObjId,out _,out _) && !other.Owner.TryGetNpc(firstBirth.ObjId,out _,out _) &&
                        ReferenceEquals(npc.ParentWorld,world) && player.Transform.ZoneId==142 && life.Assignment==secondBirth.Life.Assignment,
                        "same World actors retain separate zone authority and exact current assignments");
                    hp=player.Hp;npcPose=npc.Transform.World.Position;
                });
                entered.TrySetResult();
                await damage.Task.WaitAsync(token).ConfigureAwait(false);
                WorldMutationGate.Run(world,()=> {
                    check(root.Registry.PlayerSessionCount==2 && player.Hp==hp && hp>0 &&
                        other.Owner.TryGetNpc(secondBirth.ObjId,out var npc,out var current) && current==secondBirth.Life &&
                        npc.Transform.World.Position==npcPose && npc.CurrentTarget==null && npc.AggroTable.IsEmpty &&
                        root.Owner.TryGetNpc(firstBirth.ObjId,out _,out var firstLife) && firstLife==firstBirth.Life,
                        "179 World attack leaves142 Player HP/NPC pose and authority intact while both sessions coexist");
                });
                var events=view.Events.Where(e=>e.TryGetProperty("owner_zone_id",out var z)&&z.GetUInt32()==142).ToArray();
                var h4=events.Where(e=>e.TryGetProperty("actor",out var a)&&a.TryGetProperty("HasObservation",out var h)&&h.GetBoolean()).ToArray();
                check(h4.Length>=10 && !events.Any(e=>e.TryGetProperty("scene",out _)||e.TryGetProperty("action_ack",out _)),
                    "142 has advancing original World observations with Scene explicitly absent pending static physics admission");
                await eof().ConfigureAwait(false);
                check(root.Registry.PlayerSessionCount==1 && !root.Worker.HasExited && root.Owner.Summary.Live==1 && other.Owner.Summary.Live==1,
                    "142 canonical EOF releases only its Player while179 NPC/Player remain live");
                return new Dictionary<string,object?>{["passed"]=true,["real_EOF_joined"]=true,["World_H4_observations"]=h4.Length,
                    ["Player_HP_unchanged_through_other_zone_attack"]=true,["secondary_Scene_enabled"]=false,
                    ["secondary_AI_or_collision_clearance_accepted"]=false,["NPC_life"]=secondBirth,["Player_life"]=life};
            }};
        Task<Dictionary<string,object?>>? secondary=null;
        try {
            secondary=RunSecond();
            async Task<Dictionary<string,object?>> RunSecond(){try{return await CanonicalCharacterSession.RunAsync(Path.Combine(output,"zone142"),game,other,world,secondBirth,
                token,check,view,"/guard-route.json",second).ConfigureAwait(false);}finally{eofDone.TrySetResult();}}
            await entered.Task.WaitAsync(token).ConfigureAwait(false);
            first=first with {EntryOrder=1,BeforeEOF=async()=>{damage.TrySetResult();await eofDone.Task.WaitAsync(token).ConfigureAwait(false);}};
            var primary=await CanonicalCharacterSession.RunAsync(output,game,root,world,firstBirth,token,check,view,"/guard-route.json",first).ConfigureAwait(false);
            var secondResult=await secondary.ConfigureAwait(false);
            check(primary["passed"] is true && secondResult["passed"] is true,"both original canonical zone sessions and SQL/EOF complete");
            primary["secondary_zone_character"]=secondResult;
            primary["two_zone_composition"]=new {passed=true,same_Main0=true,same_worker=true,root.Worker.ProcessId,owner_count=root.ZoneHosts.Count,
                keys=root.ZoneHosts.Select(z=>z.Plan.Key).ToArray(),independent_EOF=true,
                primary_original137_chase_World_damage_return=true,secondary_Scene_enabled=false,
                two_zone_AI_physics_or_functional_RAM_equivalence=false};
            return primary;
        }
        catch {stop.Cancel();if(secondary!=null){try{await secondary.ConfigureAwait(false);}catch{}}throw;}
    }

    // Reuse the same canonical combat journey for BOTH original source scopes.
    // Neither actor pose/HP nor relationship/skill methods are assigned here.
    static async Task<Dictionary<string,object?>> RunTwoQualifiedZoneScenesAsync(string output, Server game,
        GoZoneBackendHost root, GoZoneBackendHost other, WorldInstance world, GoZoneBackendHostBirth firstBirth,
        GoZoneBackendHostBirth secondBirth, HostedWorkerView view, CanonicalCharacterSession.Cohort first,
        CancellationToken ct, Action<bool,string> check)
    {
        using var stop=CancellationTokenSource.CreateLinkedTokenSource(ct);var token=stop.Token;
        using var route=JsonDocument.Parse(File.ReadAllBytes("/guard-route-zone142.json"));
        using var runtime=JsonDocument.Parse(File.ReadAllBytes("/out/application-inputs/runtime.json"));
        var input=route.RootElement.GetProperty("Input");var goal=input.GetProperty("Goal");
        var source=input.GetProperty("StaticSceneSHA").GetString()!;
        var installed=runtime.RootElement.GetProperty("zones")[1].GetProperty("scene");
        check(route.RootElement.GetProperty("schema").GetString()=="source142-scene-motion-corridor-v1" &&
            installed.GetProperty("static_source").GetProperty("sha256").GetString()==source &&
            installed.GetProperty("static_spec").GetProperty("QueryEntityMask").GetUInt32()==0x10107,
            "second canonical journey uses the actual installed channel-qualified original static source and Go route");
        var entered=new TaskCompletionSource(TaskCreationOptions.RunContinuationsAsynchronously);
        var firstDamage=new TaskCompletionSource(TaskCreationOptions.RunContinuationsAsynchronously);
        var secondDone=new TaskCompletionSource(TaskCreationOptions.RunContinuationsAsynchronously);
        GoWorldDirectLifeHandle firstPlayer=default,secondPlayer=default;
        GoWorldThreatLife Life(GoWorldDirectLifeHandle life)=>new(life.Token,life.ObjId,life.Kind,life.SnapshotSha256);
        var second=new CanonicalCharacterSession.Cohort(0,0,0x7f000003,"Probezoned",
            new Vector2(goal[0].GetSingle(),goal[1].GetSingle()),
            Convert.ToHexString(SHA256.HashData(File.ReadAllBytes("/guard-route-zone142.json"))).ToLowerInvariant(),source,false,
            (player,life)=>{secondPlayer=life;check(player.Transform.ZoneId==142 && life.Assignment==secondBirth.Life.Assignment,
                "second original Character enters its exact142 owner before both canonical journeys");entered.TrySetResult();return Task.CompletedTask;},
            async()=>{await firstDamage.Task.WaitAsync(token).ConfigureAwait(false);WorldMutationGate.Run(world,()=>{
                var a=root.Owner.LastSceneSkill;var b=other.Owner.LastSceneSkill;
                check(root.Registry.PlayerSessionCount==2 && a.Available && b.Available &&
                    a.Caster==Life(firstBirth.Life) && a.Target==Life(firstPlayer) &&
                    b.Caster==Life(secondBirth.Life) && b.Target==Life(secondPlayer) &&
                    a.Outcome.UseAccepted && a.Outcome.BodyEntered && b.Outcome.UseAccepted && b.Outcome.BodyEntered,
                    "both original World skill reports retain their own exact caster/target pair while both canonical sessions coexist");
            });},()=>Task.CompletedTask,1) {EventStart=view.Events.Length};
        Task<Dictionary<string,object?>>? running=null;
        try
        {
            async Task<Dictionary<string,object?>> RunSecond(){try{return await CanonicalCharacterSession.RunAsync(
                Path.Combine(output,"zone142"),game,other,world,secondBirth,token,check,view,"/guard-route-zone142.json",second).ConfigureAwait(false);}
                finally{secondDone.TrySetResult();}}
            running=RunSecond();await entered.Task.WaitAsync(token).ConfigureAwait(false);
            var before=first.BeforeEOF;var afterEntry=first.AfterEntry;
            first=first with {EntryOrder=1,AfterEntry=async(player,life)=>{firstPlayer=life;await afterEntry(player,life).ConfigureAwait(false);},
                BeforeEOF=async()=>{await before().ConfigureAwait(false);firstDamage.TrySetResult();await secondDone.Task.WaitAsync(token).ConfigureAwait(false);}};
            var primary=await CanonicalCharacterSession.RunAsync(output,game,root,world,firstBirth,token,check,view,"/guard-route.json",first).ConfigureAwait(false);
            var secondary=await running.ConfigureAwait(false);
            check(primary["passed"] is true && secondary["passed"] is true && root.Registry.PlayerSessionCount==0 && !root.Worker.HasExited,
                "both source scenes complete their original movement/damage/EOF/return/SQL through one live worker");
            primary["secondary_zone_character"]=secondary;
            primary["two_zone_composition"]=new {passed=true,same_Main0=true,same_worker=true,root.Worker.ProcessId,owner_count=root.ZoneHosts.Count,
                keys=root.ZoneHosts.Select(z=>z.Plan.Key).ToArray(),independent_EOF=true,primary_original137_chase_World_damage_return=true,
                secondary_Scene_enabled=true,two_original_source_scenes_executed=true,secondary_motion_entity_mask=0x10107,
                secondary_static_source_sha256=source,full_native_AI_physics_or_functional_RAM_equivalence=false};
            return primary;
        }
        catch {stop.Cancel();if(running!=null){try{await running.ConfigureAwait(false);}catch{}}throw;}
    }

    // Same original application and controller. The first canonical Character
    // is unreachable through the ORIGINAL directed mesh. Observe only; neither
    // actor pose/HP nor Game relationships are assigned by this control.
    static async Task<Dictionary<string, object?>> ObserveUnavailableRouteAsync(GoZoneBackendHost backend,
        WorldInstance world, GoZoneBackendHostBirth birth, HostedWorkerView view, Character player,
        GoWorldDirectLifeHandle playerLife, int eventStart, Func<Task> eof, CancellationToken ct, Action<bool,string> check)
    {
        float[]? baseline = null;
        float[] Current()
        {
            float[] values = [];
            WorldMutationGate.Run(world, () => {
                check(backend.Owner.TryGetNpc(birth.ObjId, out var npc, out var life) && life == birth.Life &&
                    ReferenceEquals(world.GetBaseUnit(birth.ObjId), npc) && npc.CurrentTarget == null && npc.CurrentAggroTarget == null &&
                    npc.AggroTable.IsEmpty && !npc.IsInBattle && player.IsInAggroListOf.Count == 0,
                    "unavailable route preserves exact NPC life and empty original relationships");
                var p = npc.Transform.World.Position;
                values = [p.X,p.Y,p.Z,npc.Hp,player.Hp];
                check(player.Hp > 0 && backend.Registry.PlayerSessionCount == 1 && !backend.Worker.HasExited,
                    "blocked route keeps original Player session, NPC and worker alive");
            });
            return values;
        }
        JsonElement[] Events() => view.Events.Skip(eventStart).ToArray();
        bool IsNpcObservation(JsonElement e) => e.TryGetProperty("actor", out var a) &&
            a.TryGetProperty("HasObservation", out var h) && h.GetBoolean() &&
            Probe.SameCanonicalGoRef(a.GetProperty("Actor").GetProperty("Ref"), birth.ActorRef);
        var blocked = await view.WaitWhere(e => e.TryGetProperty("scene", out var s) &&
            Probe.SameCanonicalGoRef(s.GetProperty("NPC"), birth.ActorRef) &&
            s.TryGetProperty("route_block", out var b) && b.GetProperty("reason").GetString() == "no_route" &&
            b.GetProperty("target").GetProperty("ID").GetUInt32() == player.ObjId &&
            b.GetProperty("target").GetProperty("WorldToken").GetUInt64() == playerLife.Token,
            "original unreachable directed route remains held").ConfigureAwait(false);
        var targetRef = Events().Where(e => e.TryGetProperty("actor", out var a) &&
            a.TryGetProperty("HasObservation", out var h) && h.GetBoolean() &&
            a.GetProperty("Actor").GetProperty("Ref").GetProperty("ID").GetUInt32() == player.ObjId &&
            a.GetProperty("Actor").GetProperty("Ref").GetProperty("WorldToken").GetUInt64() == playerLife.Token)
            .Last().GetProperty("actor").GetProperty("Actor").GetProperty("Ref");
        check(Probe.SameCanonicalGoRef(targetRef, blocked.GetProperty("scene").GetProperty("route_block").GetProperty("target")),
            "route refusal identifies the current full canonical Player life");
        baseline = Current();
        var initial = Events().Where(IsNpcObservation).Last().GetProperty("actor").GetProperty("Observation").GetProperty("WorldStateRevision").GetUInt64();
        var watch = Stopwatch.StartNew();
        while(watch.Elapsed < TimeSpan.FromSeconds(5))
        {
            await Task.Delay(50,ct).ConfigureAwait(false);
            check(Current().SequenceEqual(baseline), "held route has no original NPC movement or HP mutation");
        }
        var observations = Events().Where(IsNpcObservation).ToArray();
        var last = observations.Last().GetProperty("actor").GetProperty("Observation").GetProperty("WorldStateRevision").GetUInt64();
        check(last > initial && observations.Length >= 10 && !view.HasExited && !backend.IsStopped,
            "World H4 capture and Go worker keep progressing across an unreachable route");
        check(!Events().Any(e => e.TryGetProperty("action_ack",out var action) &&
                MatchesObservedNpcActionLife(action,birth) || e.TryGetProperty("aim_read",out _)),
            "blocked guard full life emits no gameplay action or repeated Aim read");
        var blocks=Events().Where(e => e.TryGetProperty("scene",out var sc) &&
            Probe.SameCanonicalGoRef(sc.GetProperty("NPC"),birth.ActorRef) && sc.TryGetProperty("route_block",out _)).ToArray();
        check(blocks.Length == 1, "unchanged failed route has one bounded status event rather than a per-H4 retry flood");
        await eof().ConfigureAwait(false);
        check(!view.HasExited && backend.Registry.PlayerSessionCount == 0, "blocked canonical EOF keeps the same worker available for a reachable next Player");
        return new() { ["passed"]=true,["route_block"]=blocked.Clone(),["npc_full_life"]=birth.ActorRef,
            ["player_full_life"]=targetRef.Clone(),["hold_seconds"]=watch.Elapsed.TotalSeconds,
            ["H4_revision_before"]=initial,["H4_revision_after"]=last,["H4_observations"]=observations.Length,
            ["original_pose_and_HP_unchanged"]=true,["gameplay_actions"]=0,["blocked_status_events"]=blocks.Length,
            ["real_EOF_joined"]=true,["worker_still_running"]=true };
    }

    static CanonicalCharacterSession.Cohort? ReadSource137ApplicationCohort(string routePath, Action<bool, string> check)
    {
        const string sourceStaticSha = "ded65d17dd3b0a7ecbdf5a87be9b0540078fdafc77bceaf09e7ed7e68f6fb04b";
        var bytes = File.ReadAllBytes(routePath);
        using var document = JsonDocument.Parse(bytes); var root = document.RootElement;
        if (!root.TryGetProperty("schema", out var schema) || schema.GetString() != "source137-scene-corridor-v1") return null;
        var input = root.GetProperty("Input"); var goal = input.GetProperty("Goal");
        check(root.GetProperty("ConfiguredStaticSetSeparated").GetBoolean() && root.GetProperty("Source137OpaquePositive").GetBoolean() &&
            !root.GetProperty("ObservedActorsOrWorldEncounter").GetBoolean() && root.GetProperty("AcquisitionDistance").GetDouble() <= 25 &&
            input.GetProperty("TemplateID").GetUInt32() == 8172 && input.GetProperty("ModelID").GetUInt32() == 10 &&
            input.GetProperty("StaticSceneSHA").GetString() == sourceStaticSha,
            "source137 setup is admitted original-source data, not a claim of already-observed Actors");
        return new(0, 0, 0x7f000001, "Probehero", new Vector2(goal[0].GetSingle(), goal[1].GetSingle()),
            Convert.ToHexString(SHA256.HashData(bytes)).ToLowerInvariant(), sourceStaticSha, false,
            (_, _) => Task.CompletedTask, () => Task.CompletedTask, () => Task.CompletedTask, 0) { ExpectedEncounter = 1 };
    }
}
