using AAEmu.Game.Core.Managers;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Tasks.Skills;

namespace AAEmu.Game.Models.Game.Skills.Effects.SpecialEffects;

public class SkillUse : SpecialEffectAction
{
    protected override SpecialType SpecialEffectActionType => SpecialType.SkillUse;

    public override void Execute(BaseUnit caster,
        SkillCaster casterObj,
        BaseUnit target,
        SkillCastTarget targetObj,
        CastAction castObj,
        Skill skill,
        SkillObject skillObject,
        DateTime time,
        int skillId,
        int delay,
        int chance,
        int value4)
    {
        Logger.Debug("Special effects: SkillUse skillId {0}, delay {1}, value3 {2}, value4 {3} caster={4}",
            skillId, delay, chance, value4, caster?.ObjId ?? 0);

        if (Random.Shared.Next(0, 100) > chance && chance != 0)
        {
            ((Unit)caster).ConditionChance = false;
            return;
        }
        else
        {
            ((Unit)caster).ConditionChance = true;
        }

        var parentExecution = skill?.GameApplicationLease as IGameSkillExecutionLease;
        IGameSkillExecutionLease child = null;
        try
        {
            // Reservation precedes every producer operation that can throw.
            // The original chance/remove-on/delay path is otherwise unchanged.
            child = parentExecution?.CreateChild(caster, target);
            var useSkill = new Skill(SkillManager.Instance.GetSkillTemplate((uint)skillId))
            {
                IsBuffTriggered = castObj?.Type is CastType.Buff or CastType.BuffTarget || skill?.IsBuffTriggered == true,
                GameApplicationLease = child,
                SuppressZoneSkillRelay = parentExecution != null && skill.SuppressZoneSkillRelay
            };
            targetObj = new SkillCastUnitTarget(target?.ObjId ?? 0);
            // Buff-tick SkillUse (Romance cadence, etc.) must not wipe remove_on_use_skill performances.
            if (!useSkill.IsBackgroundProc && SkillUseRemoveOnRules.ShouldTriggerRemoveOnUseSkill(castObj))
                caster.Buffs.TriggerRemoveOn(Buffs.BuffRemoveOn.UseSkill);
            var task = new UseSkillTask(useSkill, caster, casterObj, target, targetObj, skillObject);
            if (child == null)
                TaskManager.Instance.Schedule(task, TimeSpan.FromMilliseconds(delay));
            else
            {
                child.RegisterScheduledUse(task);
                var scheduled = false;
                Exception schedulingFailure = null;
                try { scheduled = TaskManager.Instance.Schedule(task, TimeSpan.FromMilliseconds(delay)); }
                catch (Exception failure) { schedulingFailure = failure; throw; }
                finally
                {
                    task.MarkGameSchedulingClosed();
                    try { child.UseScheduleClosed(task, scheduled); }
                    catch (Exception closeFailure)
                    {
                        if (schedulingFailure != null)
                            throw new AggregateException("Original child Schedule and admission close failed", schedulingFailure, closeFailure);
                        throw;
                    }
                }
            }
        }
        catch (Exception failure)
        {
            if (child != null)
                try { child.Abandon(failure); }
                catch (Exception abandonFailure)
                {
                    throw new AggregateException("Original SkillUse producer and child abandonment failed", failure, abandonFailure);
                }
            throw;
        }
    }
}
