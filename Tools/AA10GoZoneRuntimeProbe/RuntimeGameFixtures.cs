using System.Collections.Concurrent;
using System.Reflection;
using AAEmu.Commons.Utils;
using AAEmu.Game;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Core.Managers.Id;
using AAEmu.Game.Core.Managers.UnitManagers;
using AAEmu.Game.Core.Managers.World;
using AAEmu.Game.GameData;
using AAEmu.Game.Models.Game.Faction;
using AAEmu.Game.Models.Game.Models;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.World;
using AAEmu.Game.Models.Game.World.Xml;
using AAEmu.Game.Models.Game.World.Zones;
using AAEmu.Game.Models.StaticValues;
using AAEmu.Game.Utils;

// Explicit ordinary content DATA, never a replacement implementation of Create,
// Spawn, MirrorZoneNpcSpawn, allocation, equipment, or Unit gameplay methods.
static class RuntimeGameFixtures
{
    internal const uint ZoneId = 129, TemplateId = 0xf0e1d2c3, ModelId = 0x88776655;
    internal sealed record Context(WorldManager Worlds, ZoneManager Zones, NpcManager Npcs,
        ObjectIdManager ObjectIds, WorldInstance First, WorldInstance Second);

    static T Singleton<T>(T value) where T : class
    {
        typeof(Singleton<T>).GetField("s_instance", BindingFlags.NonPublic | BindingFlags.Static)!.SetValue(null, value);
        return value;
    }
    static void Field(Type type, object? target, string name, object value)
    {
        const BindingFlags flags = BindingFlags.NonPublic | BindingFlags.Public | BindingFlags.Instance | BindingFlags.Static;
        if (type.GetField(name, flags) is { } field) field.SetValue(target, value);
        else if (type.GetProperty(name, flags) is { } property) property.SetValue(target, value);
        else throw new MissingMemberException(type.FullName, name);
    }
    internal static int FreeIds(ObjectIdManager ids) => (int)typeof(IdManager)
        .GetField("_freeIdCount", BindingFlags.NonPublic | BindingFlags.Instance)!.GetValue(ids)!;

    internal static Context Initialize()
    {
        // Reuse only the accepted common manager/formula initializer. Its Npc
        // helper is deliberately NEVER called: the relay must invoke Create.
        var first = OriginalGameFixtures.Initialize(); var worlds = WorldManager.Instance;
        var template = first.Template;
        template.Name = "runtime-owner-synthetic-data"; template.CellX = 2; template.CellY = 2;
        template.ZoneKeys = [ZoneId];
        template.ZoneKeyByRegions = new uint[2 * WorldManager.SECTORS_PER_CELL, 2 * WorldManager.SECTORS_PER_CELL];
        for (var x = 0; x < template.ZoneKeyByRegions.GetLength(0); x++)
            for (var y = 0; y < template.ZoneKeyByRegions.GetLength(1); y++) template.ZoneKeyByRegions[x, y] = ZoneId;
        template.XmlWorldZones = new ConcurrentDictionary<uint, XmlWorldZone>();
        template.XmlWorldZones[ZoneId] = new XmlWorldZone { Id = ZoneId, Name = "synthetic-zone", OriginX = 1, OriginY = 0 };
        template.GeoData = null!; // No terrain: do not fabricate a physical surface.
        first.Regions = new Region[template.ZoneKeyByRegions.GetLength(0), template.ZoneKeyByRegions.GetLength(1)];
        var second = new WorldInstance(template, 0, true, 8) { Regions = new Region[first.Regions.GetLength(0), first.Regions.GetLength(1)] };
        var copies = (ConcurrentDictionary<uint, WorldInstance>)typeof(WorldManager)
            .GetField("_worlds", BindingFlags.NonPublic | BindingFlags.Instance)!.GetValue(worlds)!;
        copies.TryAdd(8, second); worlds.MainWorld = first; WorldManager.DefaultInstanceId = first.Id;
        worlds.WorldTemplates = new() { [template.Name] = template };
        Field(typeof(WorldManager), worlds, "WorldTemplatesById", new Dictionary<uint, WorldTemplate> { [template.Id] = template });
        Field(typeof(WorldManager), worlds, "WorldNames", new List<string> { template.Name });
        Field(typeof(WorldManager), worlds, "_worldIdByZoneKey", new Dictionary<uint, uint> { [ZoneId] = template.Id });
        var zones = Singleton(new ZoneManager(worlds));
        Field(typeof(ZoneManager), zones, "_zones", new Dictionary<uint, Zone> { [1] = new Zone { Id = 1, ZoneKey = ZoneId, Name = "synthetic-zone" } });
        Field(typeof(ZoneManager), zones, "_zoneIdToKey", new Dictionary<uint, uint> { [1] = ZoneId });
        Field(typeof(ZoneManager), zones, "_groups", new Dictionary<uint, ZoneGroup>());
        Field(typeof(ZoneManager), zones, "_conflicts", new Dictionary<ushort, ZoneConflict>());

        var ids = new ObjectIdManager(); Field(typeof(ObjectIdManager), null, "_instance", ids);
        // ObjectIdManager's own table list is empty: Initialize takes the
        // original no-persisted-tables branch before opening any DB connection.
        if (!ids.Initialize()) throw new Exception("original ObjectIdManager initialization failed");
        var models = ModelManager.Instance;
        Field(typeof(ModelManager), models, "_models", new Dictionary<string, Dictionary<uint, Model>> {
            ["ActorModel"] = new() { [1] = new ActorModel { Id = 1, FlyMode = false, UnderwaterCreature = false } } });
        Field(typeof(ModelManager), models, "_modelTypes", new Dictionary<uint, ModelType> {
            [ModelId] = new ModelType { Id = ModelId, SubId = 1, SubType = "ActorModel" } });
        Field(typeof(ModelManager), models, "_loaded", true);
        var factions = Singleton(new FactionManager(null!));
        factions.AddFaction(new SystemFaction { Id = FactionsEnum.Monstrosity, Name = "Synthetic ordinary faction", OwnerName = "", Created = DateTime.UnixEpoch, RenameTime = DateTime.UnixEpoch });
        var tasks = Singleton(new TaskManager(null!)); // Never Start: no tick service or timer is substituted.
        var items = Singleton(new ItemManager(SkillManager.Instance, null!, null!, null!, tasks, worlds));
        var npcs = Singleton(new NpcManager(ids, models, factions, items, tasks));
        npcs.GetAllTemplates().Add(TemplateId, new NpcTemplate {
            Id = TemplateId, Name = "Synthetic ordinary NPC", ModelId = ModelId,
            FactionId = FactionsEnum.Monstrosity, Level = 55, Scale = 1.25f, Opacity = 1f,
            ModelParams = new UnitCustomModelParams() });
        Singleton(new TimeManager()); Singleton(new NpcGameData()); Singleton(new MonitorNpcGameData()); Singleton(new TowerDefGameData());
        WorldIntegration.ZoneAuthority = true;
        WorldIntegration.OnZoneNpcSpawn = WorldIntegration.MirrorZoneNpcSpawn;
        return new(worlds, zones, npcs, ids, first, second);
    }
}
