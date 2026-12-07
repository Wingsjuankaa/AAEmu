using System.Collections.Concurrent;
using System.Net;
using System.Net.Sockets;
using System.Reflection;
using AAEmu.Commons.Network;
using AAEmu.Commons.Network.Core;
using AAEmu.Game;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Core.Managers.World;
using AAEmu.Game.Core.Network.Connections;
using AAEmu.Game.Core.Packets.G2C;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.Formulas;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Skills.Effects;
using AAEmu.Game.Models.Game.Skills.Templates;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.World;
using AAEmu.Game.Models.StaticValues;

// Original Game objects and methods; the only packet seam is ISession output.
// Catalog-free synthetic formula DATA is explicit; no Unit/Npc overrides.
static class OriginalGameFixtures
{
    internal sealed class PacketCapture : ISession
    {
        public readonly ConcurrentQueue<byte[]> Packets = new();
        public IPAddress Ip => IPAddress.Loopback;
        public uint SessionId => 8765;
        public Socket Socket => null!;
        public void SendPacket(byte[] packet) { if (Packets.Count >= 1024) throw new Exception("packet fixture capacity"); Packets.Enqueue(packet.ToArray()); }
        public void AddAttribute(string name, object attribute) { }
        public object GetAttribute(string name) => null!;
        public void ClearAttribute(string name) { }
        public void Close() { }
    }
    static readonly BindingFlags Private = BindingFlags.NonPublic | BindingFlags.Instance;
    internal static void Field(Type type, object target, string name, object value) => type.GetField(name, Private)!.SetValue(target, value);
    static T Manager<T>() where T : class
    {
        var type = typeof(T); var ctor = type.GetConstructors().OrderBy(c => c.GetParameters().Length).First();
        var manager = (T)ctor.Invoke(ctor.GetParameters().Select(_ => (object?)null).ToArray());
        type.BaseType!.GetField("s_instance", BindingFlags.Static | BindingFlags.NonPublic)!.SetValue(null, manager);
        foreach (var field in type.GetFields(Private | BindingFlags.Public))
            if (field.FieldType.IsGenericType && field.FieldType.GetGenericTypeDefinition() == typeof(Dictionary<,>) && field.GetValue(manager) == null)
                field.SetValue(manager, Activator.CreateInstance(field.FieldType));
        return manager;
    }
    internal static WorldInstance Initialize()
    {
        var worldManager = Manager<WorldManager>(); Manager<ZoneManager>(); Manager<QuestManager>(); Manager<SkillManager>(); Manager<ItemManager>(); Manager<ModelManager>();
        var formulas = Manager<FormulaManager>();
        var values = new Dictionary<UnitFormulaKind, UnitFormula>();
        foreach (var kind in Enum.GetValues<UnitFormulaKind>())
        {
            var formula = new UnitFormula { Id = (uint)kind, Owner = FormulaOwnerType.Npc, Kind = kind, TextFormula = kind == UnitFormulaKind.MaxHealth ? "1000" : "1" };
            if (!formula.Prepare()) throw new Exception("synthetic NPC formula failed"); values.Add(kind, formula);
        }
        Field(typeof(FormulaManager), formulas, "_unitFormulas", new Dictionary<FormulaOwnerType, Dictionary<UnitFormulaKind, UnitFormula>> { [FormulaOwnerType.Npc] = values });
        var world = new WorldInstance(new WorldTemplate { Id = 0, Name = "mirror-fixture" }, 0, true, 7);
        ((ConcurrentDictionary<uint, WorldInstance>)typeof(WorldManager).GetField("_worlds", Private)!.GetValue(worldManager)!).TryAdd(7, world);
        WorldIntegration.ZoneAuthority = false;
        return world;
    }
    static void Scope(Unit unit, WorldInstance world)
    {
        Field(typeof(GameObject), unit, "_parentWorld", world);
        Field(unit.Transform.GetType(), unit.Transform, "_instanceId", 7u);
        Field(unit.Transform.GetType(), unit.Transform, "_zoneId", 129u);
    }
    internal static Npc Npc(WorldInstance world, uint id = 0x112233)
    {
        var npc = new Npc { ObjId = id, TemplateId = 0xf0e1d2c3, Template = new NpcTemplate { Id = 0xf0e1d2c3, Scale = 1.25f, Level = 55 },
            Name = "NPC facts", Level = 55, Hp = 1000, Mp = 500, IsZoneMirror = true, ModelId = 0x88776655, ModelParams = new UnitCustomModelParams() };
        npc.Buffs = new Buffs(npc); Scope(npc, world); return npc;
    }
    internal static Character Player(WorldInstance world, PacketCapture packets, uint id = 1698)
    {
        var player = new Character(new UnitCustomModelParams()) { ObjId = id, Id = 0x87654321, Name = "Jugador facts", Level = 55, Hp = 1000, Mp = 500 };
        player.Skills = new CharacterSkills(player); player.Abilities = new CharacterAbilities(player);
        player.VisualOptions = new CharacterVisualOptions(); player.Appellations = new CharacterAppellations(player);
        player.Buffs = new Buffs(player); player.Connection = new GameConnection(packets) { ActiveChar = player }; Scope(player, world); return player;
    }
    internal static byte[] PlayerBody(Character player)
    {
        var stream = new PacketStream(); new SCUnitStatePacket(player).WriteWzBody(stream, new System.Numerics.Vector3(-123.25f, 456.5f, 78.125f), null); return stream.GetBytes();
    }
    internal static byte[] NpcBody(Npc npc)
    {
        var world = typeof(WorldIntegration); var metadataType = world.GetNestedType("WzNpcSpawnMetadata", BindingFlags.NonPublic)!;
        var metadata = metadataType.GetConstructors(BindingFlags.Instance | BindingFlags.Public | BindingFlags.NonPublic)
            .Single(c => c.GetParameters().Length == 10).Invoke([100200u, (byte)0, (byte)0, (ushort)0, NpcSpawnReasonType.Default, null, 0f, 0u, 0u, (byte)0]);
        var writer = world.GetMethods(BindingFlags.NonPublic | BindingFlags.Static).Single(m => m.Name == "BuildWzNpcStateBody" && m.GetParameters().Length == 10 && m.GetParameters()[1].ParameterType == metadataType);
        return (byte[])writer.Invoke(null, [npc, metadata, null, 0f, false, false, new System.Numerics.Vector3(-123.25f, 456.5f, 78.125f), null, null, true])!;
    }
    internal static Bonus Bonus(Unit unit, uint attribute, long value)
    {
        var bonus = new Bonus { Template = new BonusTemplate { Attribute = (UnitAttribute)attribute, ModifierType = 0 }, Value = value }; unit.AddBonus(attribute, bonus); return bonus;
    }
    internal static void Direct(Npc owner, Unit source, int value) => new AggroEffect { UseFixedAggro = true, FixedMin = value, FixedMax = value }.Apply(source,
        new SkillCasterUnit(source.ObjId), owner, new SkillCastUnitTarget(owner.ObjId), new CastSkill(1, 1), null!, null!, DateTime.UtcNow);
    internal static int FirstHitPackets(PacketCapture packets) => packets.Packets.Count(p => p.Length >= 8 && p[2] == 0xdd && p[3] == 1 &&
        System.Buffers.Binary.BinaryPrimitives.ReadUInt16LittleEndian(p.AsSpan(6)) == SCOffsets.SCCombatFirstHitPacket);
    internal static IDisposable StateTag(Unit unit, uint tag)
    {
        // Synthetic fixture DATA read by the original Buffs.CheckBuffTag. No
        // DispatchProxy, Unit override, buff timers, Start/Exit or DB load.
        const uint id = 0x00abc123;
        var tags = (Dictionary<uint, List<uint>>)typeof(SkillManager).GetField("_taggedBuffs", Private)!.GetValue(SkillManager.Instance)!;
        tags.TryGetValue(tag, out var old); tags[tag] = [id];
        var effects = (List<Buff>)typeof(Buffs).GetField("_effects", Private)!.GetValue(unit.Buffs)!;
        var buff = new Buff(unit, unit, new SkillCasterUnit(unit.ObjId), new BuffTemplate { Id = id }, null!, DateTime.UtcNow); effects.Add(buff);
        return new Cleanup(() => { effects.Remove(buff); if (old == null) tags.Remove(tag); else tags[tag] = old; });
    }
    sealed class Cleanup(Action action) : IDisposable { public void Dispose() => action(); }
}
