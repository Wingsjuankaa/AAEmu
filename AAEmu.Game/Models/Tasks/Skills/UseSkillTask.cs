using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Skills.Static;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.MechanicsSandbox;

namespace AAEmu.Game.Models.Tasks.Skills;

public class UseSkillTask : Task
{
    private Skill _skill;
    private BaseUnit _caster;
    private BaseUnit _target;
    private SkillCaster _casterCaster;
    private SkillCastTarget _targetCaster;
    private SkillObject _skillObject;
    private MechanicsSandboxExecution.Stamp _sandboxExecution;
    private IGameSkillExecutionLease _gameExecutionLease;
    // An opt-in task remains opt-in even after cancellation clears the handle.
    private readonly bool _gameExecutionOptIn;
    // 0=pending, 1=original Use active, 2=references released.
    private int _gameExecutionState;
    private int _gameSchedulingClosed;

    public Skill Skill => _skill;
    public BaseUnit Caster => _caster;
    public BaseUnit Target => _target;
    public bool GameSchedulingClosed => Volatile.Read(ref _gameSchedulingClosed) != 0;
    internal void MarkGameSchedulingClosed() => Volatile.Write(ref _gameSchedulingClosed, 1);

    public UseSkillTask(Skill skill, BaseUnit caster, SkillCaster casterCaster, BaseUnit target, SkillCastTarget targetCaster, SkillObject skillObject)
    {
        _skill = skill;
        _caster = caster;
        _sandboxExecution = MechanicsSandboxExecution.Capture(caster);
        _casterCaster = casterCaster;
        _targetCaster = targetCaster;
        _skillObject = skillObject;
        _gameExecutionLease = skill?.GameApplicationLease as IGameSkillExecutionLease;
        _gameExecutionOptIn = _gameExecutionLease != null;
        // Legacy Use tasks never retained this extra Unit reference.
        _target = _gameExecutionOptIn ? target : null;
    }

    public override System.Threading.Tasks.Task ExecuteAsync()
    {
        if (!_gameExecutionOptIn) return base.ExecuteAsync();
        if (Volatile.Read(ref _gameExecutionState) == 2)
            return System.Threading.Tasks.Task.CompletedTask;
        var execution = Volatile.Read(ref _gameExecutionLease);
        if (execution == null) return System.Threading.Tasks.Task.CompletedTask;
        return execution.ExecuteScheduledUseAsync(this, ExecuteGameUseReturnSkillResult);
    }

    public override void Execute()
    {
        if (_gameExecutionOptIn)
        {
            if (Volatile.Read(ref _gameExecutionState) == 2) return;
            throw new InvalidOperationException("Game child Use task requires ExecuteAsync");
        }
        ExecuteOriginalUseReturnSkillResult();
    }

    private SkillResult ExecuteGameUseReturnSkillResult()
    {
        if (Interlocked.CompareExchange(ref _gameExecutionState, 1, 0) != 0)
            return SkillResult.InvalidSource;
        try { return ExecuteOriginalUseReturnSkillResult(); }
        finally
        {
            Volatile.Write(ref _gameExecutionState, 2);
            ClearGameUseReferences();
        }
    }

    // Called only after the node closed admission and joined its active Use.
    // Pending scheduler entries can retain this detached shell until their due.
    public void ReleaseCancelledUseReferences()
    {
        if (Volatile.Read(ref _gameExecutionState) == 2) return;
        var execution = Volatile.Read(ref _gameExecutionLease);
        if (execution == null || !GameSchedulingClosed || !execution.IsClosedAndInactive)
            throw new InvalidOperationException("Child Use release requires closed inactive lease and ScheduleClosed");
        var before = Interlocked.CompareExchange(ref _gameExecutionState, 2, 0);
        if (before == 1) throw new InvalidOperationException("Cannot release an active child Use");
        if (before == 0) ClearGameUseReferences();
    }

    private void ClearGameUseReferences()
    {
        _skill = null;
        _caster = null;
        _target = null;
        _casterCaster = null;
        _targetCaster = null;
        _skillObject = null;
        _sandboxExecution = default;
        Volatile.Write(ref _gameExecutionLease, null);
    }

    private SkillResult ExecuteOriginalUseReturnSkillResult()
    {
        using var execution = MechanicsSandboxExecution.EnterScheduled(_caster, _sandboxExecution);
        if (!execution.Allowed) return SkillResult.InvalidSource;
        return _skill.Use(_caster, _casterCaster, _targetCaster, _skillObject, true, out _);
    }
}
