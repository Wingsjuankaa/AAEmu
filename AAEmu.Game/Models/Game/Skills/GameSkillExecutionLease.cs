using AAEmu.Game.Models.Game.Skills.Static;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Tasks.Skills;

namespace AAEmu.Game.Models.Game.Skills;

/// <summary>
/// Optional per-Skill handle belonging to one World-owned execution family.
/// A handle owns one original Use/application; child handles are reserved before
/// their original scheduler admission. Ordinary skills and the Basic2 lease keep
/// their existing paths. This seam supplies no damage, cooldown or AI permission.
/// </summary>
public interface IGameSkillExecutionLease : IGameSkillApplicationLease
{
    bool AcceptsOriginalSkill(Skill skill);

    /// <summary>Reserve a distinct child handle before constructing/scheduling its Use task.</summary>
    IGameSkillExecutionLease CreateChild(BaseUnit caster, BaseUnit target);

    void RegisterScheduledUse(UseSkillTask application);
    void UseScheduleClosed(UseSkillTask application, bool scheduled);

    /// <summary>
    /// Join ScheduleClosed, dispatch the exact original Use through World and
    /// report its original result. Never enqueue through a retiring owner's FIFO.
    /// </summary>
    System.Threading.Tasks.Task ExecuteScheduledUseAsync(UseSkillTask application,
        Func<SkillResult> originalUse);

    /// <summary>Observe a failed producer, including a child reserved but not scheduled.</summary>
    void Abandon(Exception failure);

    /// <summary>
    /// Reserve before the original Task.Run. The implementation retains and joins
    /// its real Task; a cancelled not-yet-entered holder must detach the producer.
    /// Complete the original timeline branch on World only after that real Task
    /// joins, including when cancellation prevented PlotState from being bound.
    /// </summary>
    void SchedulePlot(Func<IGameSkillPlotExecutionLease, System.Threading.Tasks.Task> originalPlot,
        Action completeOriginalTimelineAfterJoin);
}

/// <summary>
/// One original Plot job. Dispatch only synchronous sections; its original
/// waits remain outside World. Cleanup is allowed while closing, before actor
/// removal, and must not admit new gameplay effects.
/// </summary>
public interface IGameSkillPlotExecutionLease
{
    bool IsCancellationRequested { get; }
    System.Threading.Tasks.Task RunWorldAsync(Action action, bool cleanup = false);
    void ReportFailure(Exception failure);
}
