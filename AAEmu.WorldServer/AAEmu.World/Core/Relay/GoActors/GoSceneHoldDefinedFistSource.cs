using System.Security.Cryptography;
using System.Text.Json;
using AAEmu.Game.GameData;
using AAEmu.Game.Models.Game.NPChar;

namespace AAEmu.World.Core.Relay.GoActors;

// The SAME compiler-qualified immutable source used by Go, embedded once.
// Membership grants no placement, actor life, hostility, damage or respawn.
internal static class GoSceneHoldDefinedFistSource
{
    internal const string Sha256 = "c390083e34743fcdc4b92bce7cb4a100321351745d178b0c15053bb522984267";
    internal sealed record Definition(uint Id, uint Model, byte Level, uint Faction, uint Pack, uint Set, uint Action, string Talk);
    private static readonly Dictionary<uint, Definition> Definitions = Load();

    private static Dictionary<uint, Definition> Load()
    {
        using var stream = typeof(GoSceneHoldDefinedFistSource).Assembly.GetManifestResourceStream("AAEmu.World.HoldDefinedFist3Source.v1.json")
            ?? throw new InvalidDataException("Original hold-position source resource missing");
        using var bytes = new MemoryStream();
        stream.CopyTo(bytes);
        var raw = bytes.ToArray();
        if (raw.Length > 512 * 1024 || Convert.ToHexStringLower(SHA256.HashData(raw)) != Sha256)
            throw new InvalidDataException("Original hold-position source identity changed");
        using var document = JsonDocument.Parse(raw);
        var root = document.RootElement;
        if (root.GetProperty("schema_version").GetInt32() != 1 ||
            root.GetProperty("scope").GetString() != "aa10-shared-hold-position-defined-fist3-v1")
            throw new InvalidDataException("Original hold-position source scope changed");
        var result = new Dictionary<uint, Definition>();
        foreach (var row in root.GetProperty("templates").EnumerateArray())
        {
            var d = new Definition(row.GetProperty("template_id").GetUInt32(), row.GetProperty("model_id").GetUInt32(),
                row.GetProperty("level").GetByte(), row.GetProperty("faction_id").GetUInt32(), row.GetProperty("weapon_pack_id").GetUInt32(),
                row.GetProperty("posture_set_id").GetUInt32(), row.GetProperty("default_anim_action_id").GetUInt32(),
                row.GetProperty("talk_anim").GetString()!);
            result.Add(d.Id, d);
        }
        if (result.Count != 332) throw new InvalidDataException("Original hold-position source population changed");
        return result;
    }

    internal static bool Contains(uint id) => Definitions.ContainsKey(id);
    internal static Definition? Find(uint id) => Definitions.GetValueOrDefault(id);

    internal static bool Matches(Npc npc)
    {
        if (Find(npc.TemplateId) is not { } d || npc.Template is not { } t || t.Id != npc.TemplateId ||
            npc.ModelId != d.Model || t.ModelId != d.Model || !t.NativeRoamingSourceFieldsKnown ||
            t.AiFileId != 15 || t.AiFileName != "hold_position" || t.NpcAiParamId != 0 || t.NpcAiClientParamId != 0 ||
            t.BaseSkillId != 2 || t.Aggression || !t.BaseSkillStrafe || BitConverter.SingleToUInt32Bits(t.BaseSkillDelay) != 0 ||
            t.ActivateAiAlways || t.Level != d.Level || (uint)t.FactionId != d.Faction || t.EquipWeaponsId != d.Pack ||
            t.NativeRoamingSourceWeaponPackId != d.Pack || t.NativeRoamingSourceMainhandId != 0 ||
            t.NpcPostureSetId != d.Set || npc.AnimActionId != d.Action || t.NpcPostureSets is not { Count: 1 } ||
            t.NpcPostureSets[0] is not { } posture || posture.NpcPostureSetId != d.Set || posture.AnimActionId != d.Action ||
            posture.StartTodTime != 0 || posture.TalkAnim != d.Talk ||
            !NpcGameData.Instance.TryGetNpcSkillCount(t.Id, out var count) || count != 0 || t.Skills == null)
            return false;
        foreach (var rows in t.Skills.Values)
            if (rows == null || rows.Count != 0) return false;
        return GoSceneSoloRoamingTemplateGuard.HasQualifiedEmptyMainhandSource(npc) &&
            GoSceneSoloRoamingTemplateGuard.TryGetQualifiedBasicRange(npc, out var band) && band.Min == 0 && band.Max == 3;
    }
}
