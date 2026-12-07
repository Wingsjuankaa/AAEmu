using AAEmu.Game.Models.Tasks.Skills;

namespace AAEmu.Game.Models.Game.Skills;

/// <summary>
/// Explicit one-attempt Basic2 seam implemented by the World owner. Ordinary
/// skills keep their original path when absent. No damage/dispatcher/life policy
/// is implemented by this interface.
/// </summary>
public interface IGameSkillApplicationLease
{
    /// <summary>
    /// Register BEFORE Schedule, completely or throw without retaining an entry.
    /// Close/drain must join this scheduling interval, never wait for a cancelled
    /// queued task to execute.
    /// </summary>
    void RegisterScheduled(ApplySkillTask application);

    /// <summary>
    /// Always called after registration, including Schedule false/throw. Close
    /// between Register and Schedule cancels the resulting task here. A false or
    /// queued-cancelled entry becomes terminal without Execute. Publish outside gates.
    /// </summary>
    void ScheduleClosed(ApplySkillTask application, bool scheduled);

    /// <summary>
    /// Wait for ScheduleClosed; admit an active callback atomically against close;
    /// dispatch DIRECTLY to the same World dispatcher, not a retiring owner FIFO.
    /// There validate both exact Unit references/full lives/current World/owner
    /// and FrontOnly using MathUtil.IsFront(caster,target), then invoke the original
    /// action at most once without await. Drain includes the active callback and
    /// exceptions are observed. No target/damage result is synthesized here.
    /// </summary>
    System.Threading.Tasks.Task ExecuteScheduledAsync(ApplySkillTask application, Action originalApplyAndEnd);

    /// <summary>
    /// Original zero-delay path, already on the World dispatcher. Apply the same
    /// atomic admission and exact-life/FrontOnly validation synchronously. The
    /// World caller also holds an active-use lease around the entire Use call.
    /// </summary>
    void ExecuteInline(Action originalApplyAndEnd);

    /// <summary>
    /// Admission closed and no Use/application active. Drain runs OUTSIDE World
    /// dispatch/gates BEFORE enqueueing Skill.Stop (not StopSkill) and retirement.
    /// No cancelled pending callback may subsequently enter its original body.
    /// </summary>
    bool IsClosedAndInactive { get; }
}
