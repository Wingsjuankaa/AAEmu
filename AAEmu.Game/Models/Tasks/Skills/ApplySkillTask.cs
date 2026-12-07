using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.MechanicsSandbox;

namespace AAEmu.Game.Models.Tasks.Skills;

public class ApplySkillTask : Task
{
    private Skill _skill;
    private BaseUnit _caster;
    private SkillCaster _casterCaster;
    private BaseUnit _target;
    private SkillCastTarget _targetCaster;
    private SkillObject _skillObject;
    private MechanicsSandboxExecution.Stamp _sandboxExecution;
    // Captured once per application, cleared only at terminal release so a
    // retained completed task cannot root the World lease/owner.
    private IGameSkillApplicationLease _gameApplicationLease;
    private readonly bool _gameApplicationOptIn;
    // Opt-in only: 0=pending, 1=original body active, 2=references released.
    private int _gameApplicationState;
    private int _gameSchedulingClosed;

    public Skill Skill => _skill;
    public BaseUnit Caster => _caster;
    public BaseUnit Target => _target;
    public bool GameSchedulingClosed => Volatile.Read(ref _gameSchedulingClosed) != 0;

    public ApplySkillTask(Skill skill, BaseUnit caster, SkillCaster casterCaster,
        BaseUnit target, SkillCastTarget targetCaster, SkillObject skillObject)
    {
        _skill = skill;
        _caster = caster;
        _casterCaster = casterCaster;
        _target = target;
        _targetCaster = targetCaster;
        _skillObject = skillObject;
        // Capture per application: ordinary auto-attack Skills may be reused.
        _sandboxExecution = skill.SandboxExecutionStamp;
        _gameApplicationLease = skill.GameApplicationLease;
        _gameApplicationOptIn = _gameApplicationLease != null;
    }

    internal void MarkGameSchedulingClosed() => Volatile.Write(ref _gameSchedulingClosed, 1);

    public override System.Threading.Tasks.Task ExecuteAsync()
    {
        if (_gameApplicationOptIn)
        {
            if (Volatile.Read(ref _gameApplicationState) == 2)
                return System.Threading.Tasks.Task.CompletedTask;
            var applicationLease = Volatile.Read(ref _gameApplicationLease);
            // Release may clear the reference after the state read above. An
            // opt-in shell must never be reclassified as a legacy application.
            if (applicationLease == null)
                return System.Threading.Tasks.Task.CompletedTask;
            return applicationLease.ExecuteScheduledAsync(this, ExecuteGameApplication);
        }
        return base.ExecuteAsync();
    }

    public override void Execute()
    {
        // Real TaskManager due callbacks use ExecuteAsync. Opt-in tasks cannot
        // bypass the async World dispatch/drain protocol through this sync API.
        if (_gameApplicationOptIn)
        {
            if (Volatile.Read(ref _gameApplicationState) == 2)
                return;
            throw new InvalidOperationException("Game application task requires ExecuteAsync");
        }
        ExecuteOriginal();
    }

    private void ExecuteGameApplication()
    {
        if (Interlocked.CompareExchange(ref _gameApplicationState, 1, 0) != 0)
            return;
        try { ExecuteOriginal(); }
        finally
        {
            Volatile.Write(ref _gameApplicationState, 2);
            ClearGameApplicationReferences();
        }
    }

    /// <summary>
    /// Cancelled opt-in pending callback only: close admission, join ScheduleClosed
    /// and drain active Use/body work first. A late callback retains a detached
    /// shell and cannot apply to a reused Unit/ObjID. Never releases legacy/body-active refs.
    /// </summary>
    public void ReleaseCancelledApplicationReferences()
    {
        // A naturally completed opt-in application already released itself.
        // Legacy tasks never enter this terminal state.
        if (Volatile.Read(ref _gameApplicationState) == 2)
            return;
        var applicationLease = Volatile.Read(ref _gameApplicationLease);
        if (applicationLease == null || !GameSchedulingClosed || !applicationLease.IsClosedAndInactive)
            throw new InvalidOperationException("Application release requires closed inactive opt-in lease and ScheduleClosed");
        var before = Interlocked.CompareExchange(ref _gameApplicationState, 2, 0);
        if (before == 1)
            throw new InvalidOperationException("Cannot release an active application");
        if (before == 0)
            ClearGameApplicationReferences();
    }

    private void ClearGameApplicationReferences()
    {
        _skill = null;
        _caster = null;
        _casterCaster = null;
        _target = null;
        _targetCaster = null;
        _skillObject = null;
        _sandboxExecution = default;
        Volatile.Write(ref _gameApplicationLease, null);
    }

    private void ExecuteOriginal()
    {
        using var sandboxExecution = MechanicsSandboxExecution.EnterScheduled(_caster, _sandboxExecution);
        if (!sandboxExecution.Allowed)
            return;
        if (_skill.Cancelled)
        {
            if (_skill.TlId != 0)
            {
                AAEmu.Game.Core.Managers.Id.SkillTlIdManager.ReleaseId(_skill.TlId);
                _skill.TlId = 0;
            }
            return;
        }
        _skill.ApplyEffects(_caster, _casterCaster, _target, _targetCaster, _skillObject);
        _skill.EndCastUnlessPlotOwnsIt(_caster);
    }
}
