using System.Collections.Concurrent;
using System.Numerics;
using System.Reflection;
using System.Security.Cryptography;
using System.Xml;
using AAEmu.Commons.IO;
using AAEmu.Commons.Utils;
using AAEmu.Game;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Core.Managers.Id;
using AAEmu.Game.Core.Managers.UnitManagers;
using AAEmu.Game.Core.Managers.World;
using AAEmu.Game.GameData;
using AAEmu.Game.IO;
using AAEmu.Game.Models.Game.Items;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.World;
using AAEmu.Game.Models.StaticValues;
using AAEmu.Game.Utils.DB;

// Candidate-specific original DATA provisioning. No fake Npc, stat override,
// rewritten formula/mapper, synthetic equipment or manual buff/skill application.
static class OriginalGuardData
{
    internal const uint ZoneId = 179, TemplateId = 8172;
    internal const string CompactSHA = "c23213f4ab042b0db9938a94a3b892c0830bfbf33e874f533c78762b40a29285";
    internal const string WorldXmlSHA = "83b94752055ff1750a3af8cb49fd5c57a5ac0afca8a82c419655904e6665005b";
    internal const string TerrainSHA = "a84ba94deddb4d742af000139c6684879b62d7b071aa9171d986eedf5e27cec5";
    internal const string CombatSyncSHA = "9467bfbc2dc0d18af45fe33c891f691685238af18a506859f618bf0100a301f4";
    internal sealed record Provision(RuntimeGameFixtures.Context WorldData, uint SpatialZoneId,
        uint TemplateId, uint SpawnerId, uint SpawnerType, float Scale, Vector3 LocalSpawn,
        Vector3 WorldSpawn, float Heading, object SourceDiagnostics);

    static T Singleton<T>(T value) where T : class
    {
        typeof(Singleton<T>).GetField("s_instance", BindingFlags.NonPublic | BindingFlags.Static)!.SetValue(null, value);
        return value;
    }
    static void Field(Type type, object? target, string name, object value)
    {
        const BindingFlags flags = BindingFlags.Public | BindingFlags.NonPublic | BindingFlags.Static | BindingFlags.Instance;
        if (type.GetField(name, flags) is { } f) f.SetValue(target, value);
        else if (type.GetProperty(name, flags) is { } p) p.SetValue(target, value);
        else throw new MissingMemberException(type.FullName, name);
    }
    static string Hash(string path) => Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(path))).ToLowerInvariant();

    // The real FinalizeTransform player path calls this original analyzer.
    // Register only for the explicit input mode, using its actual WorldManager.
    internal static SusManager InitializePlayerMovementAnalysis(WorldManager worlds)
    {
        ArgumentNullException.ThrowIfNull(worlds);
        if (!ReferenceEquals(WorldManager.Instance, worlds))
            throw new InvalidOperationException("Player analysis requires the provisioned original WorldManager");
        return Singleton(new SusManager(worlds));
    }

    // Only the Main0 socket case reaches the original account/logout path.
    // These are fresh original services, with no domain Load/Initialize calls,
    // account authentication, rewards, guild/family population or fake methods.
    internal static object InitializeGameSocketServices(RuntimeGameFixtures.Context data)
    {
        if (!ReferenceEquals(WorldManager.Instance, data.Worlds) || data.First.Id != 0)
            throw new InvalidOperationException("Game socket services require the actual provisioned Main0");
        using (var connection = AAEmu.Commons.Utils.DB.MySQL.CreateConnection())
        using (var command = connection.CreateCommand())
        {
            command.CommandText = "SELECT account_id,access_level,last_login FROM accounts";
            using var reader = command.ExecuteReader();
            if (!reader.Read() || reader.GetUInt32(0) != 0x7f000001u || reader.GetInt32(1) != 0 ||
                reader.GetDateTime(2) != new DateTime(2000, 1, 1) || reader.Read())
                throw new InvalidOperationException("the isolated real account seed must exist before any Game session");
        }
        var tasks = TaskManager.Instance;
        var ticks = TickManager.Instance;
        var chat = ChatManager.Instance;
        var rewards = Singleton(new TimedRewardsManager(tasks));
        Singleton(new AccountManager(ticks, rewards));
        Singleton(new MusicManager(MusicIdManager.Instance, ItemManager.Instance));
        Singleton(new FamilyManager(data.Worlds, chat, FamilyIdManager.Instance));
        var teams = Singleton(new TeamManager(data.Worlds, chat, TeamIdManager.Instance, ticks));
        Singleton(new ExpeditionManager(ExpeditionIdManager.Instance, teams, data.Worlds, chat));
        Singleton(new PortalManager(LocalizationManager.Instance, data.Worlds, data.Zones,
            SubZoneManager.Instance, data.Npcs, data.ObjectIds, tasks));
        var names = Singleton(new NameManager());
        Singleton(new MailManager(MailIdManager.Instance, names, ItemManager.Instance, tasks, data.Worlds,
            new Lazy<IHousingManager>(() => HousingManager.Instance), LocalizationManager.Instance));
        _ = ScheduleItemManager.Instance; _ = DuelManager.Instance; _ = InstantGameManager.Instance;
        _ = JusticeManager.Instance; _ = TrialManager.Instance; _ = RadarManager.Instance;
        _ = StreamManager.Instance; _ = AccountAttendanceManager.Instance; _ = ArchePassManager.Instance;
        return new { original_service_constructors = true, social_mail_or_account_Load_or_Initialize_called = false,
            ephemeral_account_id = 0x7f000001u, authenticated_login = false,
            original_LoadUserItems_executed = true, main0_user_cache_bypass = false,
            original_ItemTimerTask_scheduled = true, required_empty_Character_inventory_constructor = "Inventory(Character)",
            empty_domains = new[] { "music ensemble", "duel", "matchmaking", "family", "expedition", "trial", "portal", "attendance", "schedule reward", "ArchePass", "mail", "persistent item rows before the scene" } };
    }

    // Fresh-process factory case: no Scene, fixture copies, housing cache flag,
    // static NPC provisioning, client connection, Tick loop or Go worker.
    internal static async Task<object> RunColdFactory(string outputPath, string contentRoot, string extractedRoot,
        bool gated, Action<bool, string> check)
    {
        var db = Path.Combine(contentRoot, "Data", "compact.sqlite3");
        var xml = Path.Combine(extractedRoot, "game/worlds/main_world/world.xml");
        var terrain = Path.Combine(extractedRoot, "game/worlds/main_world/cells/015_014/client/terrain/heightmap.dat");
        check(Hash(db) == CompactSHA && Hash(xml) == WorldXmlSHA && Hash(terrain) == TerrainSHA,
            "cold factory uses the existing bounded DATA and unmodified main_world XML/terrain");
        FileManager.SetAppPath(contentRoot);
        ClientFileManager.ClearSources();
        check(ClientFileManager.AddSource(extractedRoot), "original extracted client source opened");
        var configuration = AAEmu.Game.Models.AppConfiguration.Instance;
        configuration.World.GeoDataMode = false;
        configuration.World.PreLoadTerrain = false;
        configuration.World.PreLoadNavmesh = false;
        configuration.World.SpawnDoodads = false; // Explicit no-persistent-doodads cohort.
        AAEmu.Commons.Utils.DB.MySQL.SetConfiguration(new AAEmu.Commons.Models.MySqlConnectionSettings {
            Host = "127.0.0.1", Port = 3306, User = "root", Password = "", Database = "zonego_factory",
            SslMode = MySql.Data.MySqlClient.MySqlSslMode.Disabled });
        var ticks = Singleton(new TickManager());
        var tasks = Singleton(new TaskManager(ticks));
        var worldIds = WorldIdManager.Instance;
        check(worldIds.Initialize(), "original WorldId allocator initialized without persistent object tables");
        var objects = ObjectIdManager.Instance;
        check(objects.Initialize(), "original unit ObjectId allocator initialized");
        var worlds = Singleton(new WorldManager(ticks, worldIds, null!, null!, null!));
        // Empty original housing tables execute both original SELECT paths. Only
        // these two dependencies are reached with zero rows; other constructor
        // dependencies remain explicitly absent, never stubs or loaded caches.
        var housing = Singleton(new HousingManager(null!, null!, null!, worlds, tasks,
            null!, null!, null!, null!, null!, null!, null!, null!, null!, null!, null!, null!));
        check(worlds.GetWorlds().Length == 0, "no World was constructed or published before the cold factory");
        worlds.Load(); // Original XML, static World data and terrain loader.
        var template = worlds.GetWorldTemplateByName("main_world");
        check(template != null && template.Id == 0 && template.Name == "main_world" &&
            template.XmlWorld.IsInstance == 0 && template.XmlWorld.Zones.Count > 1 &&
            template.CellX == 35 && template.CellY == 38,
            "real non-instanced main_world template0 loaded without renaming or IsInstance mutation");
        check(worlds.GetWorlds().Length == 0, "template loading does not publish a World instance");
        WorldManager.DefaultInstanceId = 0;

        int Free(AAEmu.Game.Utils.IdManager manager) => (int)typeof(AAEmu.Game.Utils.IdManager)
            .GetField("_freeIdCount", BindingFlags.NonPublic | BindingFlags.Instance)!.GetValue(manager)!;
        long CountRows(string table)
        {
            if (table is not ("housings" or "housing_ucc_slots")) throw new ArgumentException(nameof(table));
            using var connection = AAEmu.Commons.Utils.DB.MySQL.CreateConnection();
            using var command = connection.CreateCommand(); command.CommandText = "SELECT COUNT(*) FROM " + table;
            return Convert.ToInt64(command.ExecuteScalar());
        }
        bool loggingEnabled; string loggingOutput; uint sqlServerPort;
        using (var connection = AAEmu.Commons.Utils.DB.MySQL.CreateConnection())
        using (var command = connection.CreateCommand())
        {
            command.CommandText = "SELECT @@GLOBAL.general_log, @@GLOBAL.log_output, @@port";
            using var reader = command.ExecuteReader();
            if (!reader.Read()) throw new InvalidOperationException("factory SQL server settings returned no row");
            loggingEnabled = reader.GetBoolean(0); loggingOutput = reader.GetString(1); sqlServerPort = reader.GetUInt32(2);
        }
        check(loggingEnabled && loggingOutput == "TABLE" && sqlServerPort == 3306,
            "final TCP SQL server has general_log enabled with TABLE output before the original housing load");
        object[] SqlTrace()
        {
            using var connection = AAEmu.Commons.Utils.DB.MySQL.CreateConnection();
            using var command = connection.CreateCommand();
            command.CommandText = "SELECT event_time, thread_id, command_type, argument FROM mysql.general_log " +
                "WHERE command_type IN ('Query','Execute') AND (argument = 'SELECT * FROM housings' OR " +
                "argument = 'SELECT house_id, slot, ucc_id, ucc_kind, ucc_position FROM housing_ucc_slots') ORDER BY event_time, thread_id";
            using var reader = command.ExecuteReader(); var rows = new List<object>();
            while (reader.Read()) rows.Add(new { time = reader.GetDateTime(0), thread_id = reader.GetUInt64(1),
                command_type = reader.GetString(2), argument_hex = Convert.ToHexString((byte[])reader.GetValue(3)) });
            return rows.ToArray();
        }
        object[] RawSqlTrace()
        {
            using var connection = AAEmu.Commons.Utils.DB.MySQL.CreateConnection();
            using var command = connection.CreateCommand();
            // Keep the server's command kind and exact argument bytes. Do not
            // infer or strip driver wrappers before evidence establishes them.
            command.CommandText = "SELECT event_time, thread_id, command_type, HEX(argument) FROM mysql.general_log " +
                "ORDER BY event_time, thread_id LIMIT 4097";
            using var reader = command.ExecuteReader(); var rows = new List<object>(); var bytes = 0;
            while (reader.Read())
            {
                var hex = reader.GetString(3); bytes = checked(bytes + hex.Length / 2);
                if (rows.Count == 4096 || bytes > 4 * 1024 * 1024)
                    throw new InvalidOperationException("factory raw SQL witness exceeded its explicit bounds");
                rows.Add(new { time = reader.GetDateTime(0), thread_id = reader.GetUInt64(1),
                    command_type = reader.GetString(2), argument_hex = hex });
            }
            return rows.ToArray();
        }
        void SaveSqlWitness(string stage, object[] before, object[]? after)
        {
            var witness = new { stage, sql_acceptance = "unchanged exact server equality filter; Query/Execute only; no wrapper canonicalization",
                server_settings = new { general_log = loggingEnabled, log_output = loggingOutput, port = sqlServerPort },
                expected_added_housing_selects = 2, filtered_before = before, filtered_after = after,
                raw_general_log = RawSqlTrace(), raw_argument_encoding = "HEX of original mysql.general_log.argument bytes",
                limits = new { max_rows = 4096, max_argument_bytes = 4 * 1024 * 1024 } };
            File.WriteAllText(Path.Combine(outputPath, "factory-sql-trace.json"),
                System.Text.Json.JsonSerializer.Serialize(witness, new System.Text.Json.JsonSerializerOptions { WriteIndented = true }));
        }
        var freeWorldBefore = Free(worldIds); var freeObjectBefore = Free(objects);
        check(CountRows("housings") == 0 && CountRows("housing_ucc_slots") == 0,
            "isolated original housing schemas have zero persistent rows");
        var traceBefore = SqlTrace();
        SaveSqlWitness("before-cold", traceBefore, null);
        var packets = new OriginalGameFixtures.PacketCapture();
        var notificationWitness = new AAEmu.Game.Models.Game.Char.Character(new UnitCustomModelParams());
        notificationWitness.Connection = new AAEmu.Game.Core.Network.Connections.GameConnection(packets) { ActiveChar = notificationWitness };
        var legacySignature = new[] { typeof(WorldTemplate), typeof(uint), typeof(bool), typeof(uint), typeof(AAEmu.Game.Models.Game.Char.Character) };
        check(typeof(WorldManager).GetMethod(nameof(WorldManager.CreateWorldInstance), legacySignature) != null &&
            typeof(IWorldManager).GetMethod(nameof(IWorldManager.CreateWorldInstance), legacySignature) != null,
            "original five-argument public and interface factory signatures remain present");
        WorldInstance? world = null;
        object? initialized = null; object? reused = null;
        int[] coldCallerThreads = [];
        try
        {
            // The gated case calls the new explicit overload. The legacy case
            // genuinely calls the old overload before any live World exists.
            // Both real callers reach the common start barrier while the index
            // is empty; inspect population only after BOTH API calls finish.
            using var coldStart = new ManualResetEventSlim();
            var readyA = new TaskCompletionSource<int>(TaskCreationOptions.RunContinuationsAsynchronously);
            var readyB = new TaskCompletionSource<int>(TaskCreationOptions.RunContinuationsAsynchronously);
            WorldInstance ColdCall(TaskCompletionSource<int> ready)
            {
                ready.SetResult(Environment.CurrentManagedThreadId); coldStart.Wait();
                return gated ? worlds.CreateWorldInstance(template!, 0, true, 0, notificationWitness, true)
                    : worlds.CreateWorldInstance(template!, 0, true, 0, notificationWitness);
            }
            var coldA = Task.Run(() => ColdCall(readyA)); var coldB = Task.Run(() => ColdCall(readyB));
            Exception? startFailure = null;
            try
            {
                coldCallerThreads = await Task.WhenAll(readyA.Task, readyB.Task).WaitAsync(TimeSpan.FromSeconds(6));
                check(worlds.GetWorlds().Length == 0 && coldCallerThreads[0] != coldCallerThreads[1],
                    "two distinct cold callers are waiting at the common barrier with no indexed World");
            }
            catch (Exception ex) { startFailure = ex; }
            finally { coldStart.Set(); }
            var created = await Task.WhenAll(coldA, coldB);
            if (startFailure != null) System.Runtime.ExceptionServices.ExceptionDispatchInfo.Capture(startFailure).Throw();
            world = created[0];
            check(ReferenceEquals(created[0], created[1]), "both concurrently started cold factory calls return the same World0");
            var gate = world.MutationGate;
            check(world.Id == 0 && ReferenceEquals(world.Template, template) && ReferenceEquals(worlds.GetWorld(0), world) &&
                worlds.GetWorlds().Length == 1 && (gate != null) == gated,
                "actual cold factory publishes Main0 with its requested construction-time gate");
            check(world.Regions.GetLength(0) == 560 && world.Regions.GetLength(1) == 608 &&
                world.Regions.Cast<Region>().All(region => region != null), "all 340480 original Region instances initialized at factory return");
            check(world.SphereQuestManager != null && world.SpawnManager != null && world.GimmickManager != null &&
                world.SlaveManager != null && world.MateManager != null && world.TransferManager != null && world.Water != null,
                "all remaining original factory managers and water are initialized at return");
            check(tasks.GetQueueCount() == 2 && BitConverter.SingleToInt32Bits(world.Water!.OceanLevel) ==
                BitConverter.SingleToInt32Bits(template!.OceanLevel),
                "original housing/slave tasks are queued and original ocean-level initialization completed");
            check(packets.Packets.Count == 1 && Free(worldIds) == freeWorldBefore && Free(objects) == freeObjectBefore,
                "cold fixed0 notification sent once without consuming dynamic or unit IDs");
            var traceCold = SqlTrace();
            SaveSqlWitness("after-cold-before-sql-assert", traceBefore, traceCold);
            check(traceCold.Length == traceBefore.Length + 2, "full cold housing loader executed both original SQL SELECTs once");
            initialized = new { world.Id, template_id = template!.Id, template.Name, template.CellX, template.CellY,
                regions_x = world.Regions.GetLength(0), regions_y = world.Regions.GetLength(1), regions = world.Regions.Length,
                gate_present = gate != null, indexed_exact = ReferenceEquals(worlds.GetWorld(0), world),
                housing_rows = CountRows("housings"), housing_ucc_rows = CountRows("housing_ucc_slots"),
                sql_trace = traceCold, packets = packets.Packets.Select(p => Convert.ToHexString(p)).ToArray(),
                cold_caller_threads = coldCallerThreads, original_scheduled_tasks = tasks.GetQueueCount(),
                world_free_ids = Free(worldIds), unit_free_ids = Free(objects),
                ocean_level_bits = BitConverter.SingleToInt32Bits(world.Water!.OceanLevel) };
            check(ReferenceEquals(worlds.CreateWorldInstance(template, 0, true, 0, notificationWitness), world),
                "legacy overload reuses the existing World preserving its gate selection");
            check(ReferenceEquals(worlds.CreateWorldInstance(template, 0, true, 0, notificationWitness, gated), world),
                "explicit matching reuse returns the same original instance");
            configuration.Dungeons = new AAEmu.Game.Models.Game.DungeonsConfig();
            configuration.World.SerializeMainWorldMutations = gated;
            worlds.CreateStaticInstances();
            check(ReferenceEquals(worlds.MainWorld, world) && ReferenceEquals(world.MutationGate, gate),
                "real static-world startup consumes the selected configuration and preserves the exact Main0 gate");
            configuration.World.SerializeMainWorldMutations = !gated;
            var startupMismatchRejected = false;
            try { worlds.CreateStaticInstances(); }
            catch (InvalidOperationException ex) when (ex.Message == "An existing World cannot change its construction-time mutation selection")
            { startupMismatchRejected = true; }
            finally { configuration.World.SerializeMainWorldMutations = gated; }
            check(startupMismatchRejected && ReferenceEquals(worlds.MainWorld, world) && ReferenceEquals(world.MutationGate, gate),
                "changed startup configuration cannot hot-change the existing Main0 selection");
            RejectMismatch();
            // Real concurrent calls after cold initialization: no duplicated
            // population initialization, no readiness claim during publication.
            using var start = new ManualResetEventSlim();
            var matching = Task.Run(() => { start.Wait(); return worlds.CreateWorldInstance(template, 0, false, 0, notificationWitness, gated); });
            var contrary = Task.Run(() => { start.Wait(); RejectMismatch(); });
            start.Set(); await Task.WhenAll(matching, contrary);
            check(ReferenceEquals(await matching, world), "concurrent matching factory reuse preserves the exact World");
            check(ReferenceEquals(world.MutationGate, gate) && worlds.GetWorlds().Length == 1 &&
                Free(worldIds) == freeWorldBefore && Free(objects) == freeObjectBefore && packets.Packets.Count == 1 &&
                SqlTrace().Length == traceCold.Length,
                "all reuse/mismatch calls leave gate, index, ID counters, notification and housing loads unchanged");
            reused = new { concurrent_matching_and_mismatch = true, gate_identity_preserved = true,
                actual_CreateStaticInstances_executed = true, configured_serialization = gated, startupMismatchRejected,
                world_free_ids = Free(worldIds), unit_free_ids = Free(objects), packets = packets.Packets.Count,
                sql_trace = SqlTrace() };
            void RejectMismatch()
            {
                try { worlds.CreateWorldInstance(template!, 0, false, 0, notificationWitness, !gated); }
                catch (InvalidOperationException ex) when (ex.Message == "An existing World cannot change its construction-time mutation selection")
                { check(true, "explicit incompatible reuse rejects before dynamic ID allocation, notification or population effects"); return; }
                throw new Exception("incompatible factory reuse did not reject");
            }
        }
        finally
        {
            try
            {
                // A failed factory may already have published its partial World.
                // Dispose that actual index entry too; never create a substitute.
                foreach (var published in worlds.GetWorlds()) published.Dispose();
            }
            finally { await tasks.StopAsync(CancellationToken.None); ticks.Stop(); }
        }
        check(world is { IsDisposed: true } && Free(worldIds) == freeWorldBefore && Free(objects) == freeObjectBefore,
            "original World disposal and TaskManager drain preserve fixed0 and unit ID accounting");
        check(tasks.GetQueueCount() == 0, "original TaskManager.StopAsync drains the original scheduled tasks");
        return new { passed = true, factory_case = gated ? "gated" : "legacy", cold_Main0_original_factory = true,
            initialized, reused, disposed = world!.IsDisposed, spawn_doodads = false,
            housing_manager = housing.GetType().FullName, housing_tables_empty = true,
            housing_constructor_dependencies_present = new[] { "WorldManager", "TaskManager" },
            other_housing_dependencies = "explicitly absent, unreachable for zero houses; no stand-ins or loaded-cache flags",
            scheduler_started = false, scheduled_tasks_cancelled_by_original_StopAsync = true,
            respawn_thread = "original factory starts it; Dispose invokes Stop; no Join API or join assertion",
            cold_concurrent_selection_tested = true, cold_caller_threads = coldCallerThreads,
            cold_concurrency_limit = "two callers released together; no forced pause between original lookup and publication, no stress campaign",
            concurrent_reuse_after_initialization_tested = true,
            scene_or_gameplay_started = false, original_source_only = true, gameplay_ready = false };
    }

    // contentRoot/Data/compact.sqlite3 is the bounded derived original closure;
    // extractedRoot contains pinned extracted World XML/terrain and combat-sync data.
    internal static Provision Initialize(string contentRoot, string extractedRoot, bool serializeMutations = false,
        bool mainWorldFactory = false)
    {
        var db = Path.Combine(contentRoot, "Data", "compact.sqlite3");
        if (!File.Exists(db) || new FileInfo(db).Length > 16 * 1024 * 1024 || Hash(db) != CompactSHA)
            throw new InvalidOperationException("bounded original guard compact required");
        var worldXmlPath = Path.Combine(extractedRoot, "game/worlds/main_world/world.xml");
        var terrainPath = Path.Combine(extractedRoot, "game/worlds/main_world/cells/015_014/client/terrain/heightmap.dat");
        var combatSyncPath = Path.Combine(extractedRoot, "game/combat_sync_event_list.g");
        if (Hash(worldXmlPath) != WorldXmlSHA || Hash(terrainPath) != TerrainSHA || Hash(combatSyncPath) != CombatSyncSHA)
            throw new InvalidOperationException("original World XML/terrain identity changed");
        FileManager.SetAppPath(contentRoot);
        ClientFileManager.ClearSources();
        if (!ClientFileManager.AddSource(extractedRoot)) throw new InvalidOperationException("original extracted source unavailable");
        // Original heightmap path, not navigation semantics or missing-file zero.
        AAEmu.Game.Models.AppConfiguration.Instance.World.GeoDataMode = false;

        // A fresh process/manager set: do NOT call the older fixture initializer
        // which installs synthetic MaxHealth=1000 and another template/zone.
        var ticks = Singleton(new TickManager()); // Original object, never Initialize/Start.
        var worlds = Singleton(new WorldManager(ticks, mainWorldFactory ? WorldIdManager.Instance : null!, null!, null!, null!));
        var tasks = Singleton(new TaskManager(ticks)); // Never Start a service.
        Singleton(new TimeManager());
        var localization = Singleton(new LocalizationManager());
        var models = Singleton(new ModelManager());
        var formulas = Singleton(new FormulaManager());
        var animations = Singleton(new AnimationManager());
        var plots = Singleton(new PlotManager());
        var skills = Singleton(new SkillManager(animations, plots));
        var factions = Singleton(new FactionManager(localization));
        var items = Singleton(new ItemManager(skills, ItemIdManager.Instance, ContainerIdManager.Instance, localization, tasks, worlds));
        if (mainWorldFactory)
        {
            // The real socket logout saves through ItemManager. Let its
            // ORIGINAL LoadUserItems initialize every persistent cache/monitor,
            // over isolated empty original tables, before any NPC/Character.
            AAEmu.Commons.Utils.DB.MySQL.SetConfiguration(new AAEmu.Commons.Models.MySqlConnectionSettings {
                Host = "127.0.0.1", Port = 3306, User = "root", Password = "", Database = "zonego_factory",
                SslMode = MySql.Data.MySqlClient.MySqlSslMode.Disabled });
            using var connection = AAEmu.Commons.Utils.DB.MySQL.CreateConnection();
            using var command = connection.CreateCommand();
            command.CommandText = "SELECT (SELECT COUNT(*) FROM items), (SELECT COUNT(*) FROM item_containers)";
            using var reader = command.ExecuteReader();
            if (!reader.Read() || reader.GetInt64(0) != 0 || reader.GetInt64(1) != 0)
                throw new InvalidOperationException("Main0 requires empty original persistent item/container tables before loading");
            if (!ContainerIdManager.Instance.Initialize())
                throw new InvalidOperationException("original persistent container allocator failed to initialize");
        }
        else
        {
            // Historical no-login/no-Save cases retain their accepted scope.
            Field(typeof(ItemManager), items, "_loadedUserItems", true);
        }
        var ids = new ObjectIdManager(); Field(typeof(ObjectIdManager), null, "_instance", ids);
        if (!ids.Initialize()) throw new InvalidOperationException("original ObjectId initialization failed");
        var npcs = Singleton(new NpcManager(ids, models, factions, items, tasks));
        var zones = Singleton(new ZoneManager(worlds));
        // Character.OnZoneChange queries this original manager. Its World/Zone
        // dependencies are the same provisioned instances, not a housing stub.
        // Housing/subzone XML is outside this fixture's loaded catalog scope.
        Singleton(new SubZoneManager(worlds, zones));
        Singleton(new QuestManager(tasks, zones));
        var npcData = Singleton(new NpcGameData());
        var buffData = Singleton(new BuffGameData());
        var itemData = Singleton(new ItemGameData());
        var limits = Singleton(new UnitAttributeLimitGameData());
        var requirements = Singleton(new UnitRequirementsGameData());
        var monitors = Singleton(new MonitorNpcGameData());
        Singleton(new TowerDefGameData());

        localization.Load(); models.Load(); formulas.Load(); animations.Load(); plots.Load();
        skills.Load(); items.Load(); factions.Load(); zones.Load();
        if (skills.GetLinearFunc(283) == null || animations.GetAnimation(1) == null || animations.GetAnimation(2) == null)
            throw new InvalidOperationException("original basic-skill animation/linear function closure incomplete");
        foreach (var tag in new uint[] { 27, 145, 156, 160 })
            if (skills.GetBuffsByTagId(tag) is not { Count: > 0 })
                throw new InvalidOperationException($"original equip/CC tag group {tag} absent");
        using (var connection = SQLite.CreateConnection())
        {
            limits.Load(connection);
            requirements.Load(connection);
            buffData.Load(connection); itemData.Load(connection);
            npcs.LoadStaticDataLab(connection);
            npcData.Load(connection); monitors.Load(connection);
            buffData.PostLoad(); itemData.PostLoad(); npcData.PostLoad();
            if (connection.State != System.Data.ConnectionState.Open)
                throw new InvalidOperationException("NPC static loader disposed caller-owned connection");
        }
        var template = npcs.GetTemplate(TemplateId) ?? throw new InvalidOperationException("original NPC8172 absent");
        if (template.ModelId != 10 || template.EquipWeaponsId != 225 || template.EquipClothsId != 533 ||
            template.BaseSkillId != 2 || template.PassiveBuffs.All(p => p.PassiveBuffId != 173) ||
            npcData.GetNpSkills(TemplateId).All(s => s.SkillId != 40917))
            throw new InvalidOperationException("original NPC8172 equipment/passive/kit closure incomplete");

        WorldTemplate worldTemplate;
        WorldInstance first, second;
        if (mainWorldFactory)
        {
            if (!serializeMutations || worlds.GetWorlds().Length != 0 || !WorldIdManager.Instance.Initialize())
                throw new InvalidOperationException("Main0 factory scene requires cold construction and mutation serialization");
            var config = AAEmu.Game.Models.AppConfiguration.Instance;
            config.World.PreLoadTerrain = false; config.World.PreLoadNavmesh = false;
            config.World.SpawnDoodads = false;
            AAEmu.Commons.Utils.DB.MySQL.SetConfiguration(new AAEmu.Commons.Models.MySqlConnectionSettings {
                Host = "127.0.0.1", Port = 3306, User = "root", Password = "", Database = "zonego_factory",
                SslMode = MySql.Data.MySqlClient.MySqlSslMode.Disabled });
            // Actual housing loader and tasks, over the empty isolated schemas.
            // Available dependencies are the same original managers as the NPC;
            // unused house/account branches remain explicitly unprovisioned.
            Singleton(new HousingManager(ids, factions, localization, worlds, tasks, skills,
                null!, null!, items, null!, null!, zones, null!, null!, null!, null!, null!));
            using (var connection = AAEmu.Commons.Utils.DB.MySQL.CreateConnection())
            using (var command = connection.CreateCommand())
            {
                command.CommandText = "SELECT (SELECT COUNT(*) FROM housings), (SELECT COUNT(*) FROM housing_ucc_slots), " +
                    "@@GLOBAL.general_log, @@GLOBAL.log_output, @@port";
                using var reader = command.ExecuteReader();
                if (!reader.Read() || reader.GetInt64(0) != 0 || reader.GetInt64(1) != 0 ||
                    !reader.GetBoolean(2) || reader.GetString(3) != "TABLE" || reader.GetUInt32(4) != 3306)
                    throw new InvalidOperationException("Main0 scene requires the empty isolated housing tables and final-server SQL witness");
            }
            WorldManager.DefaultInstanceId = 0;
            try
            {
                worlds.Load();
                worldTemplate = worlds.GetWorldTemplateByName("main_world")
                    ?? throw new InvalidOperationException("original main_world template absent after Load");
                if (config.World.SerializeMainWorldMutations)
                    throw new InvalidOperationException("MainWorld serialization must default to false before explicit startup selection");
                config.World.SerializeMainWorldMutations = true;
                config.Dungeons = new AAEmu.Game.Models.Game.DungeonsConfig();
                var previousAuthority = WorldIntegration.ZoneAuthority;
                var previousReady = WorldIntegration.OnMainWorldReady;
                var readyCalls = 0; var readySawExactGatedMain0 = false;
                try
                {
                    WorldIntegration.ZoneAuthority = true;
                    WorldIntegration.OnMainWorldReady = () => {
                        readyCalls++;
                        var actual = worlds.MainWorld;
                        readySawExactGatedMain0 = actual?.Id == 0 && actual.MutationGate != null &&
                            ReferenceEquals(worlds.GetWorld(0), actual) && worlds.GetWorlds().Length == 1;
                    };
                    worlds.CreateStaticInstances();
                }
                finally
                {
                    WorldIntegration.OnMainWorldReady = previousReady;
                    WorldIntegration.ZoneAuthority = previousAuthority;
                }
                if (readyCalls != 1 || !readySawExactGatedMain0)
                    throw new InvalidOperationException("original static startup must publish the gated Main0 before its ready callback");
                first = worlds.MainWorld;
                if (first.Id != 0 || first.MutationGate == null || !ReferenceEquals(worlds.GetWorld(0), first) ||
                    worlds.GetWorlds().Length != 1 || first.Regions.GetLength(0) != 560 || first.Regions.GetLength(1) != 608)
                    throw new InvalidOperationException("actual Main0 factory instance and population initialization required");
            }
            catch (Exception primary)
            {
                // Factory may publish before a later initialization failure.
                // Stop its actual managers before propagating that failure.
                var cleanup = new List<Exception>();
                foreach (var published in worlds.GetWorlds())
                    try { published.Dispose(); } catch (Exception error) { cleanup.Add(error); }
                try { tasks.StopAsync(CancellationToken.None).GetAwaiter().GetResult(); }
                catch (Exception error) { cleanup.Add(error); }
                ticks.Stop();
                if (cleanup.Count > 0) throw new AggregateException("Main0 factory primary and cleanup failures", new[] { primary }.Concat(cleanup));
                throw;
            }
            // Compatibility with the historical Context record only. Scene's
            // authoritative AllWorlds is [first], never [first, first].
            second = null!;
        }
        else
        {
            var xml = new XmlDocument { XmlResolver = null };
            using (var reader = XmlReader.Create(worldXmlPath, new XmlReaderSettings { DtdProcessing = DtdProcessing.Prohibit, XmlResolver = null })) xml.Load(reader);
            // Id0 is main_world's original WorldNames index, NOT a renamed fixture.
            worldTemplate = new WorldTemplate { Id = 0 };
            worldTemplate.XmlWorld.ReadNode(xml.SelectSingleNode("/World")!, worldTemplate);
            if (worldTemplate.Name != "main_world" || worldTemplate.CellX != 35 || worldTemplate.CellY != 38 ||
                !worldTemplate.XmlWorldZones.TryGetValue(ZoneId, out var zone) || zone.OriginX != 14 || zone.OriginY != 13)
                throw new InvalidOperationException("original XML179 mapping mismatch");
            worldTemplate.GeoData = new GeoDataManager(worldTemplate);
            Field(typeof(WorldManager), worlds, "WorldNames", new List<string> { worldTemplate.Name });
            worlds.WorldTemplates = new() { [worldTemplate.Name] = worldTemplate };
            Field(typeof(WorldManager), worlds, "WorldTemplatesById", new Dictionary<uint, WorldTemplate> { [0] = worldTemplate });
            Field(typeof(WorldManager), worlds, "_worldIdByZoneKey", worldTemplate.ZoneKeys.ToDictionary(k => k, _ => 0u));
            Field(typeof(WorldManager), worlds, "_zoneKeysByWorldId", new Dictionary<uint, List<uint>> { [0] = worldTemplate.ZoneKeys });
            Field(typeof(WorldManager), null, "DefaultWorldTemplateId", 0u);
            WorldManager.DefaultInstanceId = 7;
            WorldInstance Make(uint id) => new(worldTemplate, 0, true, id, serializeMutations) {
                Regions = new Region[worldTemplate.ZoneKeyByRegions.GetLength(0), worldTemplate.ZoneKeyByRegions.GetLength(1)] };
            first = Make(7); second = Make(8);
            var copies = (ConcurrentDictionary<uint, WorldInstance>)typeof(WorldManager)
                .GetField("_worlds", BindingFlags.NonPublic | BindingFlags.Instance)!.GetValue(worlds)!;
            if (!copies.TryAdd(7, first) || !copies.TryAdd(8, second)) throw new InvalidOperationException("duplicate fixture World instances");
        }
        if (!mainWorldFactory) worlds.MainWorld = first;
        if (worldTemplate.Id != 0 || worldTemplate.Name != "main_world" || worldTemplate.CellX != 35 || worldTemplate.CellY != 38 ||
            !worldTemplate.XmlWorldZones.TryGetValue(ZoneId, out var actualZone) || actualZone.OriginX != 14 || actualZone.OriginY != 13)
            throw new InvalidOperationException("original XML179 mapping mismatch");
        var local = new Vector3(1387.93f, 1768.73f, 126.146f);
        var spawn = zones.ConvertToWorldCoordinates(ZoneId, local);
        if (zones.GetZoneByKey(ZoneId) == null || worlds.GetZoneId(worldTemplate, spawn.X, spawn.Y) != ZoneId)
            throw new InvalidOperationException("source placement does not resolve to original XML179");
        var heights = new[] { spawn, spawn + new Vector3(1, 0, 0), spawn + new Vector3(0, 1, 0) }
            .Select(p => worldTemplate.GeoData.GetHeight(p)).ToArray();
        if (heights.Any(h => !float.IsFinite(h) || h == 0f)) throw new InvalidOperationException("original source terrain samples missing/invalid");
        WorldIntegration.ZoneAuthority = true;
        WorldIntegration.OnZoneNpcSpawn = WorldIntegration.MirrorZoneNpcSpawn;
        return new(new(worlds, zones, npcs, ids, first, second), ZoneId, TemplateId, 100200, 9075,
            1.05f, local, spawn, -3.03687f, new { compact_bytes = new FileInfo(db).Length, compact_sha256 = Hash(db),
                world_xml_sha256 = WorldXmlSHA, terrain_sha256 = TerrainSHA, combat_sync_sha256 = CombatSyncSHA, heights,
                basic_animations = new[] { 1u, 2u }.Select(id => animations.GetAnimation(id)).Select(a => new { a.Id, a.Name, a.Duration, a.CombatSyncTime }).ToArray(),
                formula_source = "original FormulaManager.Load, not synthetic values", initial_stance = "original Combat0",
                appearance_candidates = "all original model10 TotalCharacterCustoms and body parts",
                merchant_purchase_runtime_cache_loaded = false, persistent_user_inventory_cache_loaded = false,
                original_subzone_manager_constructed = true, housing_subzone_catalog_loaded = false,
                productive_scheduler = false, serialize_mutations_at_construction = serializeMutations, geometry_clearance_accepted = false,
                actual_Main0_factory = mainWorldFactory, actual_CreateStaticInstances_executed = mainWorldFactory,
                startup_config_key = mainWorldFactory ? "World:SerializeMainWorldMutations" : null,
                original_ready_callback_saw_gated_Main0 = mainWorldFactory,
                Context_Second_is_null_legacy_adapter = mainWorldFactory,
                actual_world_ids = mainWorldFactory ? new uint[] { 0 } : new uint[] { 7, 8 } });
    }

    // Invoke ONLY on the provisioned World dispatcher, before any movement.
    internal static object Describe(Npc npc, uint expectedSpatialZone = ZoneId)
    {
        var effects = npc.Buffs.GetEffectsMatchingCondition(_ => true).Select(b => b.Template.Id).Order().ToArray();
        var equipment = npc.Equipment.Items.Where(i => i != null).Select(i => new { i.TemplateId, i.Slot, i.Grade, type = i.Template.GetType().Name }).ToArray();
        var basic = SkillManager.Instance.GetSkillTemplate(2);
        var rawRange61 = npc.CalculateWithBonuses(0, UnitAttribute.AggroRangeMul);
        var rawRange61Float = (float)rawRange61;
        // World composes a double; the native getter has a signed32 ABI. A
        // representable integral result is only a validated proxy, not proof
        // that World and native bonus composition have identical semantics.
        var exactRange61Float = double.IsFinite(rawRange61) && float.IsFinite(rawRange61Float) &&
            (double)rawRange61Float == rawRange61;
        var signedRange61 = exactRange61Float && rawRange61Float >= -2147483648f && rawRange61Float < 2147483648f &&
            Math.Truncate(rawRange61) == rawRange61;
        int? nativeInput61 = signedRange61 ? (int)rawRange61Float : null;
        return new { npc.ObjId, npc.TemplateId, npc.ModelId, npc.Scale, npc.Level,
            runtime_world_id = npc.ParentWorld.Id, instance_id = npc.Transform.InstanceId, spatial_zone = npc.Transform.ZoneId,
            xyz = new[] { npc.Transform.World.Position.X, npc.Transform.World.Position.Y, npc.Transform.World.Position.Z },
            npc.Hp, npc.MaxHp, npc.Mp, npc.MaxMp, npc.BaseMoveSpeed, npc.MoveSpeedMul,
            effective_move_speed = npc.BaseMoveSpeed * npc.MoveSpeedMul,
            aggro_range_mod = new { unit_attribute_id = 61,
                world_getter_f64_bits = BitConverter.DoubleToInt64Bits(rawRange61).ToString("x16"),
                world_getter_f32_projection_bits = BitConverter.SingleToUInt32Bits(rawRange61Float),
                f32_projection_exact = exactRange61Float,
                signed32_integral_supported = signedRange61, signed32_value = nativeInput61,
                signed32_to_f32_bits = nativeInput61 is { } stat ? (uint?)BitConverter.SingleToUInt32Bits((float)stat) : null,
                native_bonus_composition_equivalence_claimed = false },
            current_stance = (byte)npc.CurrentGameStance, npc.IsInBattle,
            movement_eligibility = GameNpcMovementEligibilityLab.Capture(npc,
                new(npc.ParentWorld.Id, npc.Transform.InstanceId, expectedSpatialZone)),
            no_fight = npc.Buffs.CheckBuffTag((uint)TagsEnum.NoFight), returning = npc.Buffs.CheckBuffTag((uint)TagsEnum.Returning),
            live_buffs = effects, equipment,
            has_passive3590 = effects.Contains(3590u),
            mainhand_original23644 = npc.Equipment.GetItemBySlot((int)EquipmentItemSlot.Mainhand)?.TemplateId == 23644,
            npc.Template.EquipWeaponsId, npc.Template.EquipClothsId, npc.Template.AiFileName, npc.Template.NpcAiParamId,
            kit = NpcGameData.Instance.GetNpSkills(TemplateId).Select(s => new { s.SkillId, s.SkillUseCondition }).ToArray(),
            basic_skill = new { basic.Id, basic.WeaponSlotForRangeId, basic.MinRange, basic.MaxRange },
            movement_or_attack_executed = false, complete_native_ai_parity = false };
    }
}
