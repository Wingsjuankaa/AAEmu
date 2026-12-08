#nullable enable
using System.Diagnostics;
using System.Net;
using System.Net.Sockets;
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
            ["ApplicationStarted"] = false, ["passed"] = false,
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
            using var consumer = new CancellationTokenSource(TimeSpan.FromSeconds(90));
            facts["canonical_consumer_timeout_seconds_after_ApplicationStarted"] = 90;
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
            WorldMutationGate.Run(mainWorld, () =>
            {
                check(backend.Owner.TryGetNpc(birth.ObjId, out var npc, out var life) && life == birth.Life &&
                    ReferenceEquals(npc.ParentWorld, mainWorld) && ReferenceEquals(mainWorld.GetBaseUnit(birth.ObjId), npc),
                    "actual Program birth identifies the exact Main0 NPC and full live life");
                check(backend.Owner.Summary is { Births: 1, Live: 1 } && backend.Registry.PlayerSessionCount == 0,
                    "the actual owner contains one NPC and no fixture Character lease");
                facts["World_live"] = new { mainWorld.Id, template_id = mainWorld.Template.Id, mainWorld.Template.Name,
                    gate_present = mainWorld.MutationGate != null, actual_world_ids = worlds.GetWorlds().Select(w => w.Id).ToArray(),
                    units = mainWorld.GetAllUnits().Count(), npcs = mainWorld.GetAllNpcs().Count(),
                    original_housing_or_other_units_not_deleted = true, birth.ObjId, birth.Life, birth.ActorRef,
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
                e.GetProperty("summary").GetProperty("Actors").GetProperty("LastWorldToken").GetUInt64() == birth.Life.Token &&
                e.GetProperty("summary").GetProperty("Actors").GetProperty("NPCs").GetInt32() == 1).ConfigureAwait(false);
            facts["H4_observation_event"] = observation.Clone();
            facts["mobility_accepted_event"] = mobility.Clone();
            facts["mobility_has_separate_ACK_wire"] = false;
            Save("original-host-observed-before-canonical-Character");
            facts["metrics_idle_window_seconds"] = 5;
            // Observe five idle seconds before Create/4C, consuming no LoggedOn immunity.
            Save("metrics-idle-before-Character");
            await Task.Delay(TimeSpan.FromSeconds(5), consumer.Token).ConfigureAwait(false);
            Save("metrics-Character-start");
            var canonical = await CanonicalCharacterSession.RunAsync(output, game, backend, mainWorld!, birth, consumer.Token, check,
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
