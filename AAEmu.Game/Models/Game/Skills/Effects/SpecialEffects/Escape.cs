using AAEmu.Game.Core.Managers;
using AAEmu.Game.Core.Managers.World;
using AAEmu.Game.Core.Packets.G2C;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.Teleport;
using AAEmu.Game.Models.Game.Units;
using Portal = AAEmu.Game.Models.Game.Portal;

namespace AAEmu.Game.Models.Game.Skills.Effects.SpecialEffects;

public class Escape : SpecialEffectAction
{
    internal const uint StartSkillId = 20297;
    internal const uint CountdownBuffId = 4840;
    internal const uint SuccessSkillId = 49423;

    protected override SpecialType SpecialEffectActionType => SpecialType.Escape;
    public override void Execute(BaseUnit caster,
        SkillCaster casterObj,
        BaseUnit target,
        SkillCastTarget targetObj,
        CastAction castObj,
        Skill skill,
        SkillObject skillObject,
        DateTime time,
        int value1,
        int value2,
        int value3,
        int value4)
    {
        if (caster is not Character character || GetLanding(character) == null)
            return;

        var buff = SkillManager.Instance.GetBuffTemplate(CountdownBuffId);
        // const_buff_types.escape drives ESCAPE_START/END. Its timeout row 17739 casts 49423;
        // cancelling via CSRemoveBuff takes the regular dispel path and never runs that row.
        buff?.Apply(character, casterObj, character, new SkillCastUnitTarget(character.ObjId),
            castObj, new EffectSource(skill), skillObject, time);
    }

    internal static bool CanComplete(Character character) => GetLanding(character) != null;

    internal static void Complete(Character character, Skill success)
    {
        var portal = GetLanding(character);
        if (portal == null || !SkillTeleportLanding.TryApplyToWorld(character, character.ParentWorld,
                portal.ZoneId, portal.X, portal.Y, portal.Z, portal.Yaw, TeleportReason.Resurrect))
            return;

        if (!character.IgnoreSkillCooldowns)
        {
            // The duration and shared tag come from 49423, while the skill book displays 20297.
            character.Cooldowns.AddCooldown(StartSkillId, (uint)success.Template.CooldownTime,
                success.Template.CooldownTags);
            character.SendPacket(new SCCooldownsPacket(character.Cooldowns));
        }
        Logger.Info("Escape completed for {0} in zone {1}, cooldownMs={2:F0}", character.Name, portal.ZoneId,
            character.Cooldowns.GetRemaining(StartSkillId, success.Template.CooldownTags).TotalMilliseconds);
    }

    private static Portal GetLanding(Character character)
    {
        if (character is not { IsOnline: true, WorldEntryCompleted: true, IsDead: false, DisabledSetPosition: false } ||
            character.ParentWorld?.Template is not { } world)
            return null;

        var portal = MechanicsSandboxManager.GetEscapeTestLanding(character);
        if (portal == null && character.Transform.InstanceId == WorldManager.DefaultInstanceId)
        {
            portal = PortalManager.Instance.GetClosestReturnPortal(character);
            if (portal.Id == 0)
                return null;
        }
        else if (portal == null)
        {
            var spawn = world.SpawnPosition;
            portal = new Portal
            {
                ZoneId = WorldManager.Instance.GetZoneId(world, spawn.X, spawn.Y),
                X = spawn.X, Y = spawn.Y, Z = spawn.Z, Yaw = spawn.Yaw
            };
        }

        return portal.ZoneId != 0 && ReturnTeleportRules.HasValidDestination(portal.X, portal.Y, portal.Z) &&
               TeleportLandingRules.CanLandInZone(WorldIntegration.ZoneAuthority, WorldIntegration.IsZoneLoaded, portal.ZoneId)
            ? portal
            : null;
    }
}
