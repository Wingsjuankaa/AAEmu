using System.Reflection;
using AAEmu.Game.Core.Managers.Id;
using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Skills.Plots;
using AAEmu.Game.Models.Game.Skills.Static;
using AAEmu.Game.Models.Game.Skills.Templates;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Tasks.Skills;

namespace AAEmu.UnitTests.Game.Models.Game.Skills;

[NotInParallel]
public class GamePlotJoinTests
{
    private sealed class UnstartedPlotLease : IGameSkillExecutionLease
    {
        private Func<IGameSkillPlotExecutionLease, Task> _producer;
        private Action _completeTimeline;
        public bool IsClosedAndInactive => true;
        public bool AcceptsOriginalSkill(Skill skill) => true;
        public void SchedulePlot(Func<IGameSkillPlotExecutionLease, Task> originalPlot, Action completeOriginalTimelineAfterJoin)
        { _producer = originalPlot; _completeTimeline = completeOriginalTimelineAfterJoin; }
        public void JoinWithoutStarting()
        {
            _producer = null; // A cancelled scheduler shell never starts/binds PlotState.
            _completeTimeline();
        }
        public IGameSkillExecutionLease CreateChild(BaseUnit caster, BaseUnit target) => throw new NotSupportedException();
        public void RegisterScheduledUse(UseSkillTask application) => throw new NotSupportedException();
        public void UseScheduleClosed(UseSkillTask application, bool scheduled) => throw new NotSupportedException();
        public Task ExecuteScheduledUseAsync(UseSkillTask application, Func<SkillResult> originalUse) => throw new NotSupportedException();
        public void Abandon(Exception failure) => throw new NotSupportedException();
        public void RegisterScheduled(ApplySkillTask application) => throw new NotSupportedException();
        public void ScheduleClosed(ApplySkillTask application, bool scheduled) => throw new NotSupportedException();
        public Task ExecuteScheduledAsync(ApplySkillTask application, Action originalApplyAndEnd) => throw new NotSupportedException();
        public void ExecuteInline(Action originalApplyAndEnd) => throw new NotSupportedException();
    }

    [Test]
    public async Task CancelledChildShell_LateCallbacksCannotReenterLegacyUse()
    {
        var caster = new Unit { ObjId = 1047 };
        var target = new Unit { ObjId = 1048 };
        var skill = new Skill(new SkillTemplate { Id = 39550 })
            { GameApplicationLease = new UnstartedPlotLease() };
        var task = new UseSkillTask(skill, caster, new SkillCasterUnit(caster.ObjId), target,
            new SkillCastUnitTarget(target.ObjId), null);
        task.MarkGameSchedulingClosed();
        task.ReleaseCancelledUseReferences();
        await Assert.That(task.Skill).IsNull();
        await Assert.That(task.Caster).IsNull();
        await Assert.That(task.Target).IsNull();
        // The lease's callback throws if reached. Released opt-in shells must
        // stay inert through both scheduler APIs, including repeated callbacks.
        await task.ExecuteAsync();
        task.Execute();
        await task.ExecuteAsync();
    }

    [Test]
    public async Task CancelledBeforePlotState_BranchStaysOwnedUntilRealJobJoin()
    {
        var caster = new Unit { ObjId = 1047 };
        var lease = new UnstartedPlotLease();
        var skill = new Skill(new SkillTemplate { Id = 20276, Plot = new Plot() })
            { GameApplicationLease = lease, TlId = SkillTlIdManager.GetNextId(caster) };
        var timeline = skill.TlId;
        try
        {
            skill.BeginPlotLifetime(hasNormalExecution: true);
            typeof(Skill).GetMethod("ScheduleOriginalPlot", BindingFlags.Instance | BindingFlags.NonPublic)!
                .Invoke(skill, [caster, null, caster, null, null, timeline]);
            skill.CompleteTimelineBranch(); // Original normal side ends while the Plot never entered.
            await Assert.That(skill.ActivePlotState).IsNull();
            await Assert.That(skill.TlId).IsEqualTo(timeline);
            lease.JoinWithoutStarting();
            await Assert.That(skill.TlId).IsEqualTo((ushort)0);
            lease.JoinWithoutStarting(); // Repeated terminal observation cannot release a reused id.
            await Assert.That(skill.TlId).IsEqualTo((ushort)0);
        }
        finally { if (skill.TlId != 0) SkillTlIdManager.ReleaseId(skill.TlId); }
    }
}
