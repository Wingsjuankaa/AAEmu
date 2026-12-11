using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;

namespace AAEmu.World.Core.Relay.GoActors;

public static partial class GoSceneSoloRoamingTemplateGuard
{
    internal const string GroundSourceSha256 = "eb1cb02b7365ca008536241e657a1e6bae42bb1dd67556bb1dae2bea34cd4904";
    internal sealed record GroundDefinition(uint Id, uint Model, byte Level, uint Faction, uint Pack);
    private static readonly Dictionary<uint, GroundDefinition> GroundDefinitions = LoadGroundDefinitions();

    private static Dictionary<uint, GroundDefinition> LoadGroundDefinitions()
    {
        using var stream = typeof(GoSceneSoloRoamingTemplateGuard).Assembly.GetManifestResourceStream("AAEmu.World.GroundRoamingFist3Source.v1.json")
            ?? throw new InvalidDataException("Original ground roaming resource missing");
        using var bytes = new MemoryStream(); stream.CopyTo(bytes); var raw = bytes.ToArray();
        if (raw.Length > 128 * 1024 || Convert.ToHexStringLower(SHA256.HashData(raw)) != GroundSourceSha256)
            throw new InvalidDataException("Original ground roaming source identity changed");
        using var document = JsonDocument.Parse(raw); var root = document.RootElement;
        if (root.GetProperty("schema_version").GetInt32() != 1 || root.GetProperty("scope").GetString() != "aa10-shared-solo-roaming-ground-basic3-v1")
            throw new InvalidDataException("Original ground roaming source scope changed");
        var result = new Dictionary<uint, GroundDefinition>();
        var templates = root.GetProperty("templates").EnumerateArray().ToDictionary(r => r.GetProperty("template_id").GetUInt32(), r => r.GetProperty("model_id").GetUInt32());
        foreach (var row in root.GetProperty("provenance").GetProperty("npc_rows").EnumerateArray())
        {
            var id = row.GetProperty("id").GetUInt32(); var model = row.GetProperty("model_id").GetUInt32();
            if (!templates.TryGetValue(id, out var expected) || model != expected)
                throw new InvalidDataException("Ground roaming source rows differ");
            result.Add(id, new(id, model, row.GetProperty("level").GetByte(), row.GetProperty("faction_id").GetUInt32(), row.GetProperty("equip_weapons_id").GetUInt32()));
        }
        if (result.Count != 3 || templates.Count != 3) throw new InvalidDataException("Original ground roaming definition count changed");
        return result;
    }

    internal static GroundDefinition? FindGroundDefinition(uint id) => GroundDefinitions.GetValueOrDefault(id);

    // Data membership cannot grant a placement, live target, credit or World skill.
    private static bool MatchesOriginalGroundDefinition(Npc npc)
    {
        if (FindGroundDefinition(npc.TemplateId) is not { } d || npc.Template is not { } t ||
            npc.ModelId != d.Model || t.ModelId != d.Model || t.Level != d.Level || (uint)t.FactionId != d.Faction ||
            t.EquipWeaponsId != d.Pack || t.NativeRoamingSourceWeaponPackId != d.Pack || t.NativeRoamingSourceMainhandId != 0 ||
            t.NpcPostureSetId != 0 || t.NpcPostureSets is not { Count: 0 } || npc.AnimActionId != 0 || npc.ModelPostureType != ModelPostureType.None)
            return false;
        return HasQualifiedEmptyMainhandSource(npc) && TryGetQualifiedBasicRange(npc, out var band) && band.Min == 0 && band.Max == 3;
    }
}
