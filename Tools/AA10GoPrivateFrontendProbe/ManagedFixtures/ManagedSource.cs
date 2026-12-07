using System.Numerics;
using System.Reflection;
using System.Security.Cryptography;

internal static class ManagedSource
{
    private static readonly Assembly Game = Assembly.Load("AAEmu.Game");
    private static readonly Assembly Commons = Assembly.Load("AAEmu.Commons");
    private static object New(string name, params object?[] values)
    {
        var type = Game.GetType(name, true)!;
        foreach (var c in type.GetConstructors().OrderBy(c => c.GetParameters().Length))
        {
            var ps = c.GetParameters();
            if (ps.Length < values.Length || ps.Skip(values.Length).Any(p => !p.HasDefaultValue)) continue;
            try { return c.Invoke(ps.Select((p, i) => i < values.Length ? values[i] : p.DefaultValue).ToArray()); }
            catch (ArgumentException) { }
        }
        throw new MissingMethodException(name);
    }
    private static void Set(object target, string name, object value)
    {
        var p = target.GetType().GetProperty(name)!;
        var type = Nullable.GetUnderlyingType(p.PropertyType) ?? p.PropertyType;
        p.SetValue(target, type.IsInstanceOfType(value) ? value : type.IsEnum ? Enum.ToObject(type, value) : Convert.ChangeType(value, type));
    }
    private static float Get(object unit, string name) => Convert.ToSingle(unit.GetType().GetProperty(name)!.GetValue(unit));
    public static (byte[] Body, float Out, float In, object Provenance) Npc(uint id = 0x112233, uint group = 0)
    {
        var npc = New("AAEmu.Game.Models.Game.NPChar.Npc");
        var template = New("AAEmu.Game.Models.Game.NPChar.NpcTemplate");
        Set(template, "Id", 0xf0e1d2c3u); Set(template, "Scale", 1.25f); Set(template, "Level", (byte)55);
        Set(npc, "Template", template); Set(npc, "TemplateId", 0xf0e1d2c3u); Set(npc, "ObjId", id);
        Set(npc, "Name", "NPC puente"); Set(npc, "Level", (byte)55); Set(npc, "Hp", 12345); Set(npc, "Mp", 6789);
        Set(npc, "IsZoneMirror", true); Set(npc, "ModelId", 0x88776655u);
        Set(npc, "ModelParams", New("AAEmu.Game.Models.Game.Units.UnitCustomModelParams"));
        var world = Game.GetType("AAEmu.Game.WorldIntegration", true)!;
        var metadataType = world.GetNestedType("WzNpcSpawnMetadata", BindingFlags.NonPublic)!;
        var metadata = metadataType.GetConstructors(BindingFlags.Instance | BindingFlags.Public | BindingFlags.NonPublic)
            .Single(c => c.GetParameters().Length == 10).Invoke(new object?[] { 100200u, (byte)0, (byte)0, (ushort)0,
                Enum.ToObject(Game.GetType("AAEmu.Game.Models.Game.NPChar.NpcSpawnReasonType", true)!, 0), null, 0f, group, 0u, (byte)0 });
        var method = world.GetMethods(BindingFlags.NonPublic | BindingFlags.Static).Single(m => m.Name == "BuildWzNpcStateBody" &&
            m.GetParameters().Length == 10 && m.GetParameters()[1].ParameterType == metadataType);
        var body = (byte[])method.Invoke(null, new object?[] { npc, metadata, null, 0f, false, false,
            new Vector3(-123.25f, 456.5f, 78.125f), null, null, true })!;
        if (body is null || body.Length == 0) throw new InvalidOperationException("managed NPC writer returned no body");
        var il = method.GetMethodBody()!.GetILAsByteArray()!;
        return (body, Get(npc, "AggroMul"), Get(npc, "IncomingAggroMul"), new
        {
            method = "AAEmu.Game.WorldIntegration.private BuildWzNpcStateBody(Npc,WzNpcSpawnMetadata,...)",
            metadata_token = method.MetadataToken, method_IL_SHA256 = Convert.ToHexString(SHA256.HashData(il)).ToLowerInvariant(),
            obj_id = id, template_id = 0xf0e1d2c3u, spawner_id = 100200, member = 0, part = 0, table = 0, group_type = group,
            empty_creator_and_flags = true, lifetime = 0, group_id = 0, group_member = 0,
            explicit_LAB_placement = new[] { -123.25f, 456.5f, 78.125f }, bytes_modified_after_writer = false,
            Game_assembly_SHA256 = FileHash(Game.Location), Commons_assembly_SHA256 = FileHash(Commons.Location)
        });
    }
    public static byte[] Player(uint id)
    {
        var model = New("AAEmu.Game.Models.Game.Units.UnitCustomModelParams");
        var unit = New("AAEmu.Game.Models.Game.Char.Character", model);
        Set(unit, "Skills", New("AAEmu.Game.Models.Game.Char.CharacterSkills", unit));
        Set(unit, "Abilities", New("AAEmu.Game.Models.Game.Char.CharacterAbilities", unit));
        Set(unit, "VisualOptions", New("AAEmu.Game.Models.Game.Char.CharacterVisualOptions"));
        Set(unit, "Appellations", New("AAEmu.Game.Models.Game.Char.CharacterAppellations", unit));
        Set(unit, "ObjId", id); Set(unit, "Id", 0x87654321u); Set(unit, "Name", "Jugador puente"); Set(unit, "Level", (byte)55);
        Set(unit, "Hp", 12345); Set(unit, "Mp", 6789);
        var stream = Activator.CreateInstance(Commons.GetType("AAEmu.Commons.Network.PacketStream", true)!)!;
        var packetType = Game.GetType("AAEmu.Game.Core.Packets.G2C.SCUnitStatePacket", true)!;
        var packet = Activator.CreateInstance(packetType, unit)!;
        packetType.GetMethod("WriteWzBody")!.Invoke(packet, new object?[] { stream, new Vector3(-123.25f, 456.5f, 78.125f), null });
        return (byte[])stream.GetType().GetMethod("GetBytes", Type.EmptyTypes)!.Invoke(stream, null)!;
    }
    public static (float Out, float In) GetterContext(long outgoingBonus)
    {
        var unit = New("AAEmu.Game.Models.Game.Char.Character", New("AAEmu.Game.Models.Game.Units.UnitCustomModelParams"));
        var bonus = New("AAEmu.Game.Models.Game.Skills.Bonus");
        var template = New("AAEmu.Game.Models.Game.Skills.Templates.BonusTemplate");
        Set(template, "Attribute", 90u); Set(template, "ModifierType", 0); Set(bonus, "Template", template); Set(bonus, "Value", outgoingBonus);
        unit.GetType().GetMethod("AddBonus")!.Invoke(unit, new object[] { 0x100u, bonus });
        return (Get(unit, "AggroMul"), Get(unit, "IncomingAggroMul"));
    }
    private static string FileHash(string p) { using var f = File.OpenRead(p); return Convert.ToHexString(SHA256.HashData(f)).ToLowerInvariant(); }
}
