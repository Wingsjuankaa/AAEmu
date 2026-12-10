using AAEmu.Game.Utils.DB;

namespace AAEmu.Game.Models.Game.NPChar;

// Retain source presence separately from the legacy getters' default values.
// This is one small metadata fact per shared template, never per NPC life.
// It does not select an AI, grant aggression or certify a navigation source.
public static class GameNpcSoloRoamingSourceLab
{
    private static readonly string[] UnsignedFields =
        ["id", "model_id", "ai_file_id", "npc_ai_param_id", "npc_ai_client_param_id"];
    private static readonly string[] BooleanFields =
        ["aggression", "base_skill_strafe", "activate_ai_always"];

    public static void RetainSourcePresence(NpcTemplate template, SQLiteWrapperReader reader)
    {
        template.NativeRoamingSourceFieldsKnown = false;
        template.NpcAiClientParamId = null;
        template.NativeRoamingSourceWeaponPackId = null;
        template.NativeRoamingSourceMainhandId = null;
        try
        {
            // Pack presence is separate from idle eligibility; old schemas
            // retain idle behavior but cannot become an empty-hand source.
            try
            {
                if (reader.GetValue("equip_weapons_id") is long pack and > 0 and <= uint.MaxValue)
                    template.NativeRoamingSourceWeaponPackId = (uint)pack;
            }
            catch (Exception error) when (error is IndexOutOfRangeException or ArgumentOutOfRangeException) { }
            if (reader.GetValue("npc_ai_client_param_id") is long client and >= 0 and <= uint.MaxValue)
                template.NpcAiClientParamId = (uint)client;
            foreach (var name in UnsignedFields)
                if (reader.GetValue(name) is not long value || value < 0 || value > uint.MaxValue) return;
            if (reader.GetValue("base_skill_id") is not long skill || skill < 0 || skill > int.MaxValue) return;
            foreach (var name in BooleanFields)
                if (reader.GetValue(name) is not string flag || flag is not ("t" or "f")) return;
            if (reader.GetValue("ai_file_name") is not string nameValue || nameValue.Length == 0 ||
                reader.GetValue("roaming_zero_parameter_absent") is not long absent || absent != 1) return;
            var delay = reader.GetValue("base_skill_delay");
            var number = delay switch { long integer => (double)integer, double real => real, _ => double.NaN };
            if (!double.IsFinite(number) || !float.IsFinite((float)number) || (double)(float)number != number) return;
            template.NativeRoamingSourceFieldsKnown = true;
        }
        catch (Exception error) when (error is IndexOutOfRangeException or ArgumentOutOfRangeException)
        {
            // Older/incomplete source schemas remain unsupported for this opt-in
            // cohort. Existing runtime fields keep their legacy interpretation.
        }
    }
    public static void RetainWeaponSource(NpcTemplate template, SQLiteWrapperReader reader)
    {
        template.NativeRoamingSourceMainhandId = null;
        if (template.NativeRoamingSourceWeaponPackId is not { } source || source != template.EquipWeaponsId) return;
        if (reader.GetValue("id") is long pack && pack == source &&
            reader.GetValue("mainhand_id") is long mainhand and >= 0 and <= uint.MaxValue)
            template.NativeRoamingSourceMainhandId = (uint)mainhand;
    }

}
