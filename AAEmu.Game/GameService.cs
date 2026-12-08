using System.Diagnostics;

using AAEmu.Commons.Utils;
using AAEmu.Commons.Utils.DB;
using AAEmu.Commons.Utils.Updater;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Core.Managers.Id;
using AAEmu.Game.Core.Managers.Stream;
using AAEmu.Game.Core.Managers.UnitManagers;
using AAEmu.Game.Core.Managers.World;
using AAEmu.Game.Core.Network.Game;
using AAEmu.Game.Core.Network.Login;
using AAEmu.Game.Core.Network.Stream;
using AAEmu.Game.GameData.Framework;
using AAEmu.Game.IO;
using AAEmu.Game.Models;
using AAEmu.Game.Models.Game;
using AAEmu.Game.Models.Tasks.Network;
using AAEmu.Game.Utils.Scripts;

using Microsoft.Extensions.Hosting;

using NLog;

namespace AAEmu.Game;

public sealed class GameService : IHostedService, IDisposable
{
    private static Logger Logger { get; } = LogManager.GetCurrentClassLogger();
    private static TimeProvider s_timeProvider = TimeProvider.System;
    private Timer _gameKeepaliveTimer;
    public static DateTime StartTime { get; private set; } = DateTime.UtcNow;
    public static TimeSpan TimeSinceStart => s_timeProvider.GetUtcNow().UtcDateTime.Subtract(StartTime);

    private readonly ManagerOrchestrator _orchestrator;

    public GameService(IServiceProvider serviceProvider, ManagerOrchestrator orchestrator, TimeProvider timeProvider)
    {
        SingletonContainer.ServiceProvider = serviceProvider;
        _orchestrator = orchestrator;
        s_timeProvider = timeProvider;
        StartTime = timeProvider.GetUtcNow().UtcDateTime;
    }

    public async Task StartAsync(CancellationToken cancellationToken)
    {
        Logger.Info("Starting daemon: AAEmu.Game");
        Models.Game.StreamAoi.StreamAoiTable.ReplaceConfig(AppConfiguration.Instance.StreamAoi);

        // Check for updates
        using (var connection = MySQL.CreateConnection())
        {
            if (!MySqlDatabaseUpdater.Run(connection, "aaemu_game", AppConfiguration.Instance.Connections.MySQLProvider.Database,
                    AppConfiguration.Instance.Connections.AutoApplyUpdates))
            {
                Logger.Fatal("Failed to update database!");
                throw new InvalidOperationException("Game database updates did not complete");
            }
        }

        ClientFileManager.Initialize();
        if (ClientFileManager.Sources.Count == 0)
        {
            Logger.Fatal($"Failed up load client files! ({string.Join(", ", AppConfiguration.Instance.ClientData.Sources)})");
            throw new InvalidOperationException("No valid client data sources were loaded");
        }

        var stopWatch = new Stopwatch();
        stopWatch.Start();

        // --- Auto-Attack system: ensure compact.sqlite3 has the 6 weapon-anim columns ---
        // The shipped ArcheAge compact.sqlite3 already contains these. This is a defensive
        // check for stripped/custom DBs and is a no-op if the columns are already present.
        Utils.DB.HoldablesSchemaCheck.EnsureColumns();

        // --- ID managers ---
        // All ID managers implement ILoadable and are handled by the orchestrator in Stage 2.
        // SkillTlIdManager.Instance.Initialize(); // static class, not migrated

        // --- Stage 2: Orchestrated parallel Load() ---
        // Managers implementing ILoadable are sorted by constructor dep graph and run in parallel batches.
        await _orchestrator.RunLoadAsync();
        cancellationToken.ThrowIfCancellationRequested();

        // --- Stage 3: Post-load special steps ---
        GameDataManager.Instance.PostLoadGameData();
        // The per-day vendor sale counts of the items that carry a sale limit, so a restart inside
        // a day does not hand the day's allowance back out.
        if (CashShopManager.Instance.HasCatalog)
            CashShopManager.Instance.EnabledShop();
        else
            CashShopManager.Instance.DisableShop();

        // --- Scripts ---
        if (AppConfiguration.Instance.Scripts.LoadStrategy == ScriptsConfig.LoadStrategyType.Compilation)
        {
            ScriptCompiler.Compile();
        }
        else
        {
            // (Preferred for debugging)
            // Use reflection to load scripts
            ScriptReflector.Reflect();
        }

        TaskManager.Instance.Start();

        // Conflict zones that have conflict_zone_realtime_schedules rows start their wall-clock
        // state cycle here: the game data (Stage 3) is loaded and the task manager is running.
        ZoneManager.Instance.StartConflictCycles();

        // --- Stage 4: Orchestrated parallel Initialize() ---
        await _orchestrator.RunInitializeAsync();
        cancellationToken.ThrowIfCancellationRequested();

        // --- Stage 5: World creation + network ---
        // Start main_world and other static instances
        WorldIntegration.PrepareWorldBackends?.Invoke();
        WorldManager.Instance.CreateStaticInstances();
        WorldManager.Instance.Initialize();
        FactionPowerManager.Instance.Start();
        FactionExileManager.Instance.Start();

        CharacterManager.Instance.CheckForDeletedCharacters();
        CharacterManager.Instance.StartOnlineTracking();

        // A restart can strand a departure that was journaled but never settled
        // (character_transfer_journals.state = parked). Resolve every one of those back to its
        // departure snapshot, in character-id order, before the game channel opens.
        var recoveredCrossServerTransfers = CrossServerTransferManager.Instance.RecoverInterruptedTransfers();
        if (recoveredCrossServerTransfers > 0)
            Logger.Info("Recovered {0} interrupted cross-server transfer(s)", recoveredCrossServerTransfers);

        var startBackends = WorldIntegration.StartWorldBackendsBeforeGameListenersAsync;
        if (startBackends != null)
            await startBackends(WorldManager.Instance.MainWorld, cancellationToken);

        try
        {
            if (startBackends != null) cancellationToken.ThrowIfCancellationRequested();
            GameNetwork.Instance.Start();
            StreamNetwork.Instance.Start();
            LoginNetwork.Instance.Start();
        }
        catch (Exception startupFailure) when (startBackends != null)
        {
            // A later listener can fail after Game has accepted a session.
            // Join canonical logout while World and its dispatcher remain live;
            // the cancelled startup token must not abandon that cleanup.
            var failures = new List<Exception> { startupFailure };
            try { await GameNetwork.Instance.StopAsync(CancellationToken.None); }
            catch (Exception error) { failures.Add(error); }
            if (WorldIntegration.StopWorldBackendsAfterGameSessionsAsync is { } cleanupBackends)
                try { await cleanupBackends(CancellationToken.None); }
                catch (Exception error) { failures.Add(error); }
            try { StreamNetwork.Instance.Stop(); }
            catch (Exception error) { failures.Add(error); }
            try { LoginNetwork.Instance.Stop(); }
            catch (Exception error) { failures.Add(error); }
            throw new AggregateException("Game listener startup and backend cleanup", failures);
        }

        // Keep this independent from TaskManager: initial world/doodad work can saturate its queue long
        // enough for the 10.0.2.13 client's game-channel receive watchdog to expire. The retail server's
        // ping scheduler is likewise a network timer, and advances every 1000 ms.
        var gamePingTask = new GamePingTask();
        _gameKeepaliveTimer = new Timer(
            _ =>
            {
                try
                {
                    gamePingTask.Execute();
                }
                catch (Exception exception)
                {
                    Logger.Error(exception, "Game-channel keepalive tick failed");
                }
            },
            null,
            TimeSpan.Zero,
            TimeSpan.FromSeconds(1));

        // Mirror interest: AOI cull + flush pending UnitStates (retail; not 1/s drip).
        TaskManager.Instance.Schedule(new MirrorSpawnStreamTask(), TimeSpan.FromSeconds(1), TimeSpan.FromMilliseconds(250));

        // MirrorMovementStreamTask (synthetic idle SCUnitMovements self-stands) is INTENTIONALLY NOT scheduled.
        // Verified 2026-07-19: those stands cause clean System:Quit; Ping/Pong alone keeps the channel alive.
        // Commercial movement comes from real ZWUnitMovements (0x08) for units that actually move — re-enable
        // that relay separately (see MovementRelay / AAEMU_DISABLE_ZONE_MOVE_RELAY).

        stopWatch.Stop();
        Logger.Info($"Server started! Took {stopWatch.Elapsed}");
    }

    public async Task StopAsync(CancellationToken cancellationToken)
    {
        Logger.Info("Stopping daemon...");


        await SaveManager.Instance.StopAsync();
        FactionPowerManager.Instance.Save();

        if (_gameKeepaliveTimer != null)
        {
            await _gameKeepaliveTimer.DisposeAsync();
            _gameKeepaliveTimer = null;
        }

        // SpawnManager.Instance.Stop(); Moved to World Instance
        var stopBackends = WorldIntegration.StopWorldBackendsAfterGameSessionsAsync;
        // Once teardown begins, a host shutdown timeout cannot abandon an
        // admitted Game logout/Go retirement and then dispose its World.
        var backendCleanupToken = stopBackends == null ? cancellationToken : CancellationToken.None;
        await GameNetwork.Instance.StopAsync(backendCleanupToken);
        if (stopBackends != null)
            await stopBackends(backendCleanupToken);
        // Backend retirement/cleanup may need the live World dispatcher. Join
        // Game sessions before stopping its scheduler and World managers.
        await TaskManager.Instance.StopAsync(cancellationToken);
        StreamNetwork.Instance.Stop();
        LoginNetwork.Instance.Stop();

        /*
        HousingManager.Instance.Save();
        MailManager.Instance.Save();
        ItemManager.Instance.Save();
        */
        WorldManager.Instance.Stop();

        TickManager.Instance.Stop();
        ClientFileManager.ClearSources();
    }

    public void Dispose()
    {
        Logger.Info("Disposing...");

        LogManager.Flush();
    }
}
