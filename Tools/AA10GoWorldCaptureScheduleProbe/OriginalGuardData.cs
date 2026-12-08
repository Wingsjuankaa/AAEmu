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

    // contentRoot/Data/compact.sqlite3 is the bounded derived original closure;
    // extractedRoot contains pinned extracted World XML/terrain and combat-sync data.
    internal static Provision Initialize(string contentRoot, string extractedRoot, bool serializeMutations = false)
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
        var worlds = Singleton(new WorldManager(ticks, null!, null!, null!, null!));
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
        // This isolated no-login fixture has no persistent user inventory.
        // Keep all original static mappers and runtime policy validation;
        // skip only the final unrelated MySQL user-cache load.
        Field(typeof(ItemManager), items, "_loadedUserItems", true);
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

        var xml = new XmlDocument { XmlResolver = null };
        using (var reader = XmlReader.Create(worldXmlPath, new XmlReaderSettings { DtdProcessing = DtdProcessing.Prohibit, XmlResolver = null })) xml.Load(reader);
        // Id0 is main_world's original WorldNames index, NOT a renamed fixture.
        var worldTemplate = new WorldTemplate { Id = 0 };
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
        var first = Make(7); var second = Make(8);
        var copies = (ConcurrentDictionary<uint, WorldInstance>)typeof(WorldManager)
            .GetField("_worlds", BindingFlags.NonPublic | BindingFlags.Instance)!.GetValue(worlds)!;
        if (!copies.TryAdd(7, first) || !copies.TryAdd(8, second)) throw new InvalidOperationException("duplicate fixture World instances");
        worlds.MainWorld = first;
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
                productive_scheduler = false, serialize_mutations_at_construction = serializeMutations, geometry_clearance_accepted = false });
    }

    // Invoke ONLY on the provisioned World dispatcher, before any movement.
    internal static object Describe(Npc npc)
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
                new(npc.ParentWorld.Id, npc.Transform.InstanceId, ZoneId)),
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
