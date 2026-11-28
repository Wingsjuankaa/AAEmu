using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Skills.Effects.SpecialEffects;
using AAEmu.Game.Models.Game.Skills.Static;
using AAEmu.Game.Models.Game.Skills.Templates;

namespace AAEmu.UnitTests.Game.Models.Game.Skills.Effects.SpecialEffects;

public class EscapeTests
{
    [Test]
    [Arguments(true, false, SkillResult.InvalidSkill)]
    [Arguments(true, true, SkillResult.InvalidSkill)]
    [Arguments(false, false, SkillResult.InvalidSkill)]
    [Arguments(false, true, SkillResult.InvalidLocation)]
    public async Task SuccessSkill_RequiresServerTriggerAndAvailableLanding(
        bool clientRequested, bool buffTriggered, SkillResult expected)
    {
        var character = new Character(null) { ObjId = 100 };
        var skill = new Skill(new SkillTemplate
        {
            Id = Escape.SuccessSkillId, CooldownTime = 1_800_000, CooldownTags = [5701]
        }) { IsBuffTriggered = buffTriggered };

        var result = skill.Use(character, new SkillCasterUnit(character.ObjId),
            new SkillCastUnitTarget(character.ObjId), new SkillObject(), false, out _, out _, clientRequested);

        await Assert.That(result).IsEqualTo(expected);
        await Assert.That(character.Cooldowns.CheckCooldown(Escape.StartSkillId)).IsFalse();
        await Assert.That(character.Cooldowns.CheckTagCooldown(skill.Template.CooldownTags)).IsFalse();
    }
}
