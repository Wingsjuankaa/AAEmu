using AAEmu.Game.GameData;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Skills.Static;
using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Items;
using AAEmu.Game.Models.Game.Items.Templates;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.World;
using AAEmu.Game.Utils.DB;
using AAEmu.World.Core.Relay.GoActors;
using Microsoft.Data.Sqlite;

static partial class Probe
{
    // Explicit source-shaped fixture rows, not a live original-world scene.
    // RetainSourcePresence is the same method used by the original loader.
    static NpcTemplate SoloTemplate(uint id = 3626, Dictionary<string, object?>? changes = null, string? omit = null)
    {
        var fields = new Dictionary<string, object?> {
            ["id"] = (long)id, ["model_id"] = 10L, ["ai_file_id"] = 13L,
            ["npc_ai_param_id"] = 0L, ["npc_ai_client_param_id"] = 0L, ["base_skill_id"] = 2L,
            ["aggression"] = "f", ["base_skill_strafe"] = "t", ["activate_ai_always"] = "f",
            ["equip_weapons_id"] = 130L, ["base_skill_delay"] = 0d, ["ai_file_name"] = "roaming", ["roaming_zero_parameter_absent"] = 1L };
        if (changes != null) foreach (var row in changes) fields[row.Key] = row.Value;
        if (omit != null) fields.Remove(omit);
        using var connection = new SqliteConnection("Data Source=:memory:"); connection.Open();
        using var command = connection.CreateCommand();
        command.CommandText = "SELECT " + string.Join(",", fields.Keys.Select((key, i) => "$p" + i + " AS \"" + key + "\""));
        var index = 0; foreach (var value in fields.Values) command.Parameters.AddWithValue("$p" + index++, value ?? DBNull.Value);
        using var raw = command.ExecuteReader(); using var reader = new SQLiteWrapperReader(raw);
        Check(reader.Read(), "source presence fixture has its explicit row");
        var template = new NpcTemplate { Id = id, ModelId = 10, AiFileId = 13, AiFileName = "roaming", NpcAiParamId = 0,
            EquipWeaponsId = 130, BaseSkillId = 2, BaseSkillStrafe = true, BaseSkillDelay = 0f, Aggression = false, ActivateAiAlways = false };
        GameNpcSoloRoamingSourceLab.RetainSourcePresence(template, reader);
        return template;
    }

    static void SoloRoamingTemplateControls(WorldInstance world, string output)
    {
        var plan = new AAEmu.World.Models.GoZoneBackendHostPlan(new(179, 0), new(179, 0, 0, 0, 179, 0), 4, 2,
            new System.Net.IPEndPoint(System.Net.IPAddress.Loopback, 38410), new System.Net.IPEndPoint(System.Net.IPAddress.Loopback, 38412))
            { DeathRespawn = true, DeathRespawnSlots = Array.AsReadOnly(new[] { false, true }) };
        Check(!plan.IsDeathRespawnSlot(-1) && !plan.IsDeathRespawnSlot(0) && plan.IsDeathRespawnSlot(1) && !plan.IsDeathRespawnSlot(2),
            "bound roaming population cannot activate its disabled sibling slot or an invalid slot");
        Check(!(plan with { DeathRespawn = false, DeathRespawnSlots = null }).IsDeathRespawnSlot(1) &&
            (plan with { DeathRespawnSlots = null }).IsDeathRespawnSlot(0),
            "unbound explicit population/default-disabled plans preserve existing slot semantics");
        var fist = SkillRangeRules.WeaponRange(null);
        var armed = SkillRangeRules.WeaponRange(new WeaponTemplate { HoldableTemplate = new Holdable { MinRange = 0, MaxRange = 4 } });
        Check(fist == (0f, 3f) && armed == (0f, 4f) &&
            SkillRangeRules.Check(3, SkillRangeRules.Band.Of(fist.Min, fist.Max)) == null &&
            SkillRangeRules.Check(Math.BitIncrement(3d), SkillRangeRules.Band.Of(fist.Min, fist.Max)) == SkillResult.TooFarRange,
            "shared original Game weapon branch preserves fist/armed bands and exact outer boundary");
        Reject<NullReferenceException>(() => _ = SkillRangeRules.WeaponRange(new WeaponTemplate()),
            "malformed actual weapon cannot become a fist default");
        var npc = OriginalGameFixtures.Npc(world, 0x112260); npc.TemplateId = 3626; npc.ModelId = 10; npc.Template = SoloTemplate();
        var data = new NpcGameData();
        Check(!GoSceneSoloRoamingTemplateGuard.HasQualifiedEmptyMainhandSource(npc),
            "missing original weapon-pack row cannot borrow Items.Mainhand CLR zero");
        void WeaponSource(object pack, object mainhand)
        {
            using var sql = new SqliteConnection("Data Source=:memory:"); sql.Open();
            using var query = sql.CreateCommand(); query.CommandText = "SELECT @id AS id,@hand AS mainhand_id";
            query.Parameters.AddWithValue("@id",pack);query.Parameters.AddWithValue("@hand",mainhand);
            using var raw = query.ExecuteReader();using var reader = new SQLiteWrapperReader(raw);
            Check(reader.Read(),"explicit original weapon source fixture row");
            GameNpcSoloRoamingSourceLab.RetainWeaponSource(npc.Template, reader);
        }
        WeaponSource(130L,0L);
        Check(GoSceneSoloRoamingTemplateGuard.HasQualifiedEmptyMainhandSource(npc),
            "positive source pack and exact explicit mainhand0 can qualify an actually empty slot");
        npc.Template.Items.Mainhand=1;
        Check(!GoSceneSoloRoamingTemplateGuard.HasQualifiedEmptyMainhandSource(npc),"changed current template item revokes empty source");
        npc.Template.Items.Mainhand=0;npc.Template.EquipWeaponsId=131;
        Check(!GoSceneSoloRoamingTemplateGuard.HasQualifiedEmptyMainhandSource(npc),"changed current pack revokes original source");
        npc.Template.EquipWeaponsId=130;
        foreach(var value in new object[]{DBNull.Value,0d,-1L})
        {
            WeaponSource(130L,value);
            Check(!GoSceneSoloRoamingTemplateGuard.HasQualifiedEmptyMainhandSource(npc),"NULL/real/negative mainhand is not an explicit original zero");
        }
        WeaponSource(131L,0L);
        Check(!GoSceneSoloRoamingTemplateGuard.HasQualifiedEmptyMainhandSource(npc),"wrong original pack row cannot grant a fist");
        Check(!GoSceneSoloRoamingTemplateGuard.HasExplicitBasic4Weapon(npc),
            "idle source membership cannot manufacture an equipped Basic4 weapon or fist fallback");
        Check(GoSceneSoloRoamingTemplateGuard.CreditProtocolAllowed(3497, false) &&
            !GoSceneSoloRoamingTemplateGuard.CreditProtocolAllowed(3626, false) &&
            GoSceneSoloRoamingTemplateGuard.CreditProtocolAllowed(3626, true),
            "new template membership cannot inherit original3497 unfenced protocol compatibility");
        Check(!data.TryGetNpcSkillCount(3626, out _) && !GoSceneSoloRoamingTemplateGuard.Matches(npc, data),
            "an unloaded skills dictionary does not prove absence");
        using var connection = new SqliteConnection("Data Source=:memory:"); connection.Open();
        using var command = connection.CreateCommand();
        command.CommandText = "CREATE TABLE np_skills(id INTEGER,owner_id INTEGER,owner_type TEXT,skill_id INTEGER,skill_use_condition_id INTEGER,skill_use_param1 REAL,skill_use_param2 REAL);" +
            "CREATE TABLE np_passive_buffs(id INTEGER);CREATE TABLE npc_spawners(id INTEGER);CREATE TABLE npc_spawner_npcs(id INTEGER);";
        command.ExecuteNonQuery(); data.Load(connection);
        Check(data.TryGetNpcSkillCount(3626, out var count) && count == 0 && GoSceneSoloRoamingTemplateGuard.Matches(npc, data),
            "actual complete original-loader empty skill SELECT plus explicit metadata qualifies source");
        foreach (var id in new uint[] { 3497, 3626 })
        {
            npc.TemplateId = id; npc.Template = SoloTemplate(id);
            Check(GoSceneSoloRoamingTemplateGuard.Matches(npc, data), "source qualification is shared rather than fixed to one NPC ID");
        }
        npc.TemplateId = 8172; npc.Template = SoloTemplate(8172); npc.Template.AiFileId = 27;
        Check(!GoSceneSoloRoamingTemplateGuard.Matches(npc, data), "guard8172 is not reclassified as reactive solo roaming");
        npc.TemplateId = 3626; npc.Template = SoloTemplate();
        Check(!GoSceneSoloRoamingTemplateGuard.Matches(npc, null), "missing skill source is not a known-empty catalog");
        foreach (var change in new Action<NpcTemplate>[] {
            t => t.Id = 3497, t => t.ModelId = 11, t => t.AiFileId = 27, t => t.AiFileName = "",
            t => t.NpcAiParamId = 1, t => t.BaseSkillId = 3, t => t.Aggression = true,
            t => t.BaseSkillStrafe = false, t => t.BaseSkillDelay = BitConverter.UInt32BitsToSingle(0x80000000),
            t => t.BaseSkillDelay = 1, t => t.ActivateAiAlways = true })
        {
            var template = SoloTemplate(); change(template); npc.Template = template;
            Check(!GoSceneSoloRoamingTemplateGuard.Matches(npc, data), "changed current template field revokes eligibility before action admission");
        }
        npc.Template = SoloTemplate(); npc.ModelId = 11;
        Check(!GoSceneSoloRoamingTemplateGuard.Matches(npc, data), "different current NPC model cannot borrow template eligibility");
        npc.ModelId = 10;
        foreach (var field in new[] { "id", "model_id", "ai_file_id", "npc_ai_param_id", "npc_ai_client_param_id", "base_skill_id",
            "aggression", "base_skill_strafe", "activate_ai_always", "base_skill_delay", "ai_file_name", "roaming_zero_parameter_absent" })
        {
            npc.Template = SoloTemplate(changes: new() { [field] = null });
            Check(!GoSceneSoloRoamingTemplateGuard.Matches(npc, data), "NULL source field never becomes a valid default: " + field);
            npc.Template = SoloTemplate(omit: field);
            Check(!GoSceneSoloRoamingTemplateGuard.Matches(npc, data), "absent source field never becomes a valid default: " + field);
        }
        foreach (var changes in new Dictionary<string, object?>[] {
            new() { ["npc_ai_client_param_id"] = 1L }, new() { ["aggression"] = "unknown" },
            new() { ["model_id"] = 4294967306L }, new() { ["npc_ai_param_id"] = 0d },
            new() { ["base_skill_delay"] = 1e-100 }, new() { ["roaming_zero_parameter_absent"] = 0L } })
        {
            npc.Template = SoloTemplate(changes: changes);
            Check(!GoSceneSoloRoamingTemplateGuard.Matches(npc, data), "unsupported type/range/parameter source cannot be normalized into compatibility");
        }
        npc.Template = new NpcTemplate { Id = 3626, ModelId = 10, AiFileId = 13, AiFileName = "roaming", BaseSkillId = 2, BaseSkillStrafe = true };
        Check(!GoSceneSoloRoamingTemplateGuard.Matches(npc, data), "matching default CLR fields without original-source presence are unknown");
        npc.Template = SoloTemplate(); npc.Template.Skills[SkillUseConditionKind.None] = [new NpcSkill()];
        Check(!GoSceneSoloRoamingTemplateGuard.Matches(npc, data), "current bound template skills also revoke the empty-source cohort");
        npc.Template = SoloTemplate();
        command.CommandText = "INSERT INTO np_skills VALUES(1,3626,'Npc',2,1,0,0);"; command.ExecuteNonQuery(); data.Load(connection);
        Check(data.TryGetNpcSkillCount(3626, out count) && count == 1 && !GoSceneSoloRoamingTemplateGuard.Matches(npc, data),
            "an actual original-loader skill row revokes admission regardless of condition");

        var player = OriginalGameFixtures.Player(world, new OriginalGameFixtures.PacketCapture(), 1730);
        var source = npc.AttachGameAggroFacts(new(16, 8, true, FreshUngroupedOwner: true));
        try
        {
            npc.AddUnitAggro(AggroKind.Damage, player, 10);
            npc.Template.AiFileId = 27;
            Check(!GoSceneSoloRoamingTemplateGuard.Matches(npc, data) &&
                GoSceneSoloRoamingTemplateGuard.HasAttachedRelationshipForCleanup(npc, source, player),
                "template/skill eligibility loss must not strand an attached exact Player credit");
            Check(!GoSceneSoloRoamingTemplateGuard.HasAttachedRelationshipForCleanup(npc, null, player),
                "cleanup still requires the attached owned source");
            npc.ClearAggroOfUnit(player);
            Check(!GoSceneSoloRoamingTemplateGuard.HasAttachedRelationshipForCleanup(npc, source, player),
                "original removal terminates the exact cleanup relationship");
        }
        finally { npc.ClearAllAggro(); source.StopCapturing(); source.DetachAuthority(true); }
        command.CommandText = "DROP TABLE np_skills;"; command.ExecuteNonQuery();
        Reject<SqliteException>(() => data.Load(connection), "source reload failure remains an actual loader error");
        Check(!data.TryGetNpcSkillCount(3626, out _), "failed reload cannot retain an old known-empty certificate");
        Save(Path.Combine(output, "solo-roaming-template-controls.json"), new { passed = true,
            scope = "source presence, actual original skills-loader absence and independent cleanup eligibility; no geometry/faction/combat-scene acceptance" });
    }
}
