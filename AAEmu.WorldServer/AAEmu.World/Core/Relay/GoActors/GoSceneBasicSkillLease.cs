#nullable enable
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Skills.Static;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Tasks.Skills;
using AAEmu.Game.Utils;

namespace AAEmu.World.Core.Relay.GoActors;

// These are attempt outcomes, not damage/HP predictions. Once UseInvoked is
// true, cancellation/error cannot be relabelled RejectedBeforeCommit of Use.
// BodyEntered means the original application callback was invoked, not a hit.
// Cancelled does not undo an already admitted body. Error must be reported/
// fail-closed by the caller; terminal is not a claim of successful cleanup.
public readonly record struct GoSceneBasicSkillOutcome(bool UseInvoked, SkillResult? OriginalUseResult,
    bool BodyEntered, bool Cancelled, string Reason, string Error)
{
    public bool UseAccepted => UseInvoked && OriginalUseResult == SkillResult.Success;
}

/// <summary>
/// One NPC/target, one original Basic2 Use, one application. The injected
/// dispatcher is the same serial World authority and must stay alive through
/// Completion. Its actions must not await. This is not an owner FIFO, another
/// actor store, a scheduler replacement or a general skill framework.
/// </summary>
public sealed class GoSceneBasicSkillLease : IGameSkillApplicationLease
{
    private readonly object _gate = new();
    private readonly TaskCompletionSource<GoSceneBasicSkillOutcome> _completion = new(TaskCreationOptions.RunContinuationsAsynchronously);
    private readonly TaskCompletionSource<bool> _scheduleDone = new(TaskCreationOptions.RunContinuationsAsynchronously);
    private readonly TaskCompletionSource<bool> _callbackDone = new(TaskCreationOptions.RunContinuationsAsynchronously);
    private Npc? _caster;
    private Unit? _target;
    private Skill? _skill;
    private Func<Action, Task>? _dispatchWorld;
    private Action? _validateExact;
    private Action? _originalApplication;
    private ApplySkillTask? _application;
    private CancellationTokenRegistration _ownerRegistration;
    private bool _bound, _useActive, _useFinished, _useInvoked;
    private bool _scheduling, _scheduleClosed, _callbackSubmitted, _callbackActive, _applicationFinished;
    private bool _inlineActive, _bodyEntered, _closed, _cancelled, _finalizing, _terminal, _stopActive;
    private int _useThread, _bodyThread, _stopThread;
    private SkillResult? _useResult;
    private string _reason = "", _error = "", _callbackError = "";

    public GoSceneBasicSkillLease(Npc casterNpc, Unit targetUnit, Func<Action, Task> dispatchWorld,
        Action validateExactBothLivesOnWorld, CancellationToken ownerStop)
    {
        ArgumentNullException.ThrowIfNull(casterNpc);
        ArgumentNullException.ThrowIfNull(targetUnit);
        ArgumentNullException.ThrowIfNull(dispatchWorld);
        ArgumentNullException.ThrowIfNull(validateExactBothLivesOnWorld);
        _caster = casterNpc;
        _target = targetUnit;
        _dispatchWorld = dispatchWorld;
        _validateExact = validateExactBothLivesOnWorld;
        // Register may invoke inline for an already cancelled token. All fields
        // are initialized first; a registration returned after terminal is removed.
        var registration = ownerStop.UnsafeRegister(static (state, _) =>
            ((GoSceneBasicSkillLease)state!).RequestClose("owner stopped", true), this);
        var remove = false;
        lock (_gate)
        {
            if (_terminal) remove = true;
            else _ownerRegistration = registration;
        }
        if (remove) registration.Unregister();
    }

    public Task<GoSceneBasicSkillOutcome> Completion => _completion.Task;
    public bool IsClosedAndInactive
    {
        get { lock (_gate) return _closed && !_useActive && !_callbackActive && !_inlineActive && !_scheduling && !_stopActive; }
    }

    /// <summary>
    /// Call on World with a fresh Skill { GameApplicationLease = this }. The
    /// delegate must invoke that exact Skill.Use once, preserving its original
    /// template, RNG and UseAnimTime. This method never awaits its application.
    /// </summary>
    public SkillResult ExecuteUseOnWorld(Skill skill, Func<SkillResult> originalUse)
    {
        ArgumentNullException.ThrowIfNull(skill);
        ArgumentNullException.ThrowIfNull(originalUse);
        var invalidProfile = false;
        lock (_gate)
        {
            if (_bound) throw new InvalidOperationException("Basic2 lease already bound to an attempt");
            if (_closed) return SkillResult.InvalidSource;
            if (!ReferenceEquals(skill.GameApplicationLease, this) || skill.Id != 2 || skill.Template is not
                { Id: 2, CastingTime: 0, ChannelingTime: 0, Plot: null, PlotOnly: false, UseAnimTime: true } ||
                skill.ForcePlotGraphOnly || skill.PlayerAuthoredPlotCast)
                invalidProfile = true;
            else
            {
                _skill = skill;
                _bound = _useActive = true;
                _useThread = Environment.CurrentManagedThreadId;
            }
        }
        if (invalidProfile)
        {
            RequestClose("invalid Basic2 attempt profile", false);
            throw new InvalidOperationException("Basic2 lease requires its one-attempt original non-plot/non-channel profile");
        }
        try
        {
            if (!ValidateFrontOnWorld())
            {
                RequestClose("FrontOnly rejected before Use", false);
                return SkillResult.NoTarget;
            }
            lock (_gate)
            {
                if (_closed) return SkillResult.InvalidSource;
                _useInvoked = true;
            }
            var result = originalUse();
            lock (_gate) _useResult = result;
            return result;
        }
        catch (Exception e)
        {
            RecordFailure(e);
            RequestClose("original Use failed", true);
            throw;
        }
        finally
        {
            lock (_gate) { _useActive = false; _useFinished = true; _useThread = 0; }
            Progress();
        }
    }

    public void RegisterScheduled(ApplySkillTask application)
    {
        ArgumentNullException.ThrowIfNull(application);
        lock (_gate)
        {
            if (_closed || !_useActive || _application != null || _inlineActive || _applicationFinished ||
                !ReferenceEquals(application.Skill, _skill) || !ReferenceEquals(application.Caster, _caster) ||
                !ReferenceEquals(application.Target, _target))
                throw new InvalidOperationException("Basic2 application registration is closed, duplicate or not the exact pair");
            _application = application;
            _scheduling = true;
        }
    }

    public void ScheduleClosed(ApplySkillTask application, bool scheduled)
    {
        lock (_gate)
        {
            if (!ReferenceEquals(_application, application) || !_scheduling || _scheduleClosed || !application.GameSchedulingClosed)
                throw new InvalidOperationException("Basic2 ScheduleClosed does not match its registration");
            _scheduling = false;
            _scheduleClosed = true;
            if (!scheduled)
            {
                _closed = _cancelled = true;
                _reason = "original scheduler refused application";
            }
        }
        _scheduleDone.TrySetResult(true);
        Progress();
    }

    public Task ExecuteScheduledAsync(ApplySkillTask application, Action originalApplyAndEnd)
    {
        ArgumentNullException.ThrowIfNull(originalApplyAndEnd);
        var start = false;
        lock (_gate)
        {
            if (_terminal) return Task.CompletedTask;
            if (!ReferenceEquals(_application, application))
                throw new InvalidOperationException("Basic2 callback is not its registered application");
            if (!_callbackSubmitted)
            {
                _callbackSubmitted = start = true;
                if (!_closed) _originalApplication = originalApplyAndEnd;
            }
        }
        if (start) _ = RunScheduledAsync(); // The method observes every failure itself.
        return _callbackDone.Task;
    }

    private async Task RunScheduledAsync()
    {
        string? failure = null;
        Func<Action, Task>? dispatch = null;
        try
        {
            await _scheduleDone.Task.ConfigureAwait(false);
            lock (_gate)
            {
                if (_closed || _terminal) return;
                // Admission and Close share this gate. Close must join this
                // direct dispatcher call, not enqueue a mutually waiting FIFO.
                _callbackActive = true;
                dispatch = _dispatchWorld;
            }
            if (dispatch == null) throw new InvalidOperationException("Basic2 World dispatcher released before callback");
            await dispatch(RunOriginalApplicationOnWorld).ConfigureAwait(false);
        }
        catch (Exception e)
        {
            failure = Describe(e);
            lock (_gate) _callbackError = failure;
            RecordFailure(e);
            RequestClose("scheduled application failed", true);
        }
        finally
        {
            dispatch = null;
            lock (_gate)
            {
                _callbackActive = false;
                _applicationFinished = true;
                _originalApplication = null;
            }
            if (failure == null) _callbackDone.TrySetResult(true);
            else
            {
                _callbackDone.TrySetException(new GoActorProtocolException(failure));
                _ = _callbackDone.Task.Exception;
            }
            Progress();
        }
    }

    private void RunOriginalApplicationOnWorld()
    {
        lock (_gate) if (_closed) return;
        if (!ValidateFrontOnWorld())
        {
            RequestClose("FrontOnly rejected before application", true);
            return;
        }
        Action? original;
        lock (_gate)
        {
            if (_closed) return;
            if (_skill?.Cancelled != false)
            {
                _closed = _cancelled = true;
                _reason = "original Skill cancelled";
                return;
            }
            original = _originalApplication ?? throw new InvalidOperationException("Basic2 original application missing");
            _bodyEntered = true;
            _bodyThread = Environment.CurrentManagedThreadId;
        }
        try { original(); }
        finally { lock (_gate) _bodyThread = 0; }
    }

    public void ExecuteInline(Action originalApplyAndEnd)
    {
        ArgumentNullException.ThrowIfNull(originalApplyAndEnd);
        lock (_gate)
        {
            if (_closed || !_useActive || _useThread != Environment.CurrentManagedThreadId ||
                _application != null || _inlineActive || _applicationFinished)
                throw new InvalidOperationException("Basic2 inline application is not its active World Use");
            _inlineActive = true;
        }
        try
        {
            if (!ValidateFrontOnWorld())
            {
                RequestClose("FrontOnly rejected before application", true);
                return;
            }
            lock (_gate)
            {
                if (_closed) return;
                if (_skill?.Cancelled != false)
                {
                    _closed = _cancelled = true;
                    _reason = "original Skill cancelled";
                    return;
                }
                _bodyEntered = true;
                _bodyThread = Environment.CurrentManagedThreadId;
            }
            originalApplyAndEnd();
        }
        catch (Exception e)
        {
            RecordFailure(e);
            RequestClose("inline application failed", true);
            throw;
        }
        finally
        {
            lock (_gate) { _bodyThread = 0; _inlineActive = false; _applicationFinished = true; }
            Progress();
        }
    }

    private bool ValidateFrontOnWorld()
    {
        Action validate;
        Npc caster;
        Unit target;
        lock (_gate)
        {
            validate = _validateExact ?? throw new InvalidOperationException("Basic2 life guard released");
            caster = _caster ?? throw new InvalidOperationException("Basic2 caster released");
            target = _target ?? throw new InvalidOperationException("Basic2 target released");
        }
        validate(); // Includes both full lives/current World index/owner, supplied by Root.
        // EXACT operand order of Skill.ApplyEffectsCore Front/Back filters.
        return MathUtil.IsFront(caster, target);
    }

    /// <summary>
    /// Outside World dispatch/gates, before enqueueing any cleanup/RETIRE/reuse.
    /// A callback already admitted is joined. Pending work is logically cancelled
    /// by exact task reference; never call TaskManager.Cancel with a reusable Id.
    /// The scheduler may retain a scalar-only detached shell until TriggerTime:
    /// no dequeue-count-zero, whole-runtime RAM or global scheduler claim follows.
    /// </summary>
    public Task<GoSceneBasicSkillOutcome> CancelAndDrainAsync()
    {
        var self = false;
        lock (_gate)
        {
            var thread = Environment.CurrentManagedThreadId;
            self = (_useActive && _useThread == thread) || _bodyThread == thread || (_stopActive && _stopThread == thread);
        }
        RequestClose("cancel requested", true);
        if (self) throw new InvalidOperationException("Basic2 drain must be awaited outside its World callbacks");
        return _completion.Task;
    }

    private void RequestClose(string reason, bool cancelled)
    {
        lock (_gate)
        {
            if (_terminal || _finalizing) return;
            _closed = true;
            _cancelled |= cancelled;
            if (_reason.Length == 0) _reason = reason;
            if (!_callbackActive) _originalApplication = null;
        }
        Progress();
    }

    private void Progress()
    {
        lock (_gate)
        {
            if (_terminal || _finalizing || _useActive || _inlineActive || _callbackActive || _scheduling) return;
            if (!_closed && !(_useFinished && (_application == null || _applicationFinished))) return;
            _closed = _finalizing = true;
            _originalApplication = null;
        }
        _ = FinishAsync(); // Contains all cleanup failures and publishes a value outcome.
    }

    private async Task FinishAsync()
    {
        ApplySkillTask? application = null;
        Func<Action, Task>? dispatch = null;
        try
        {
            bool stop;
            lock (_gate)
            {
                application = _application;
                dispatch = _dispatchWorld;
                stop = _useInvoked && _skill != null;
            }
            if (application != null)
            {
                if (_cancelled) application.Cancelled = true;
                application.ReleaseCancelledApplicationReferences();
            }
            if (stop)
            {
                if (dispatch == null) throw new InvalidOperationException("Basic2 cleanup lost dispatcher");
                await dispatch(StopOriginalOnWorld).ConfigureAwait(false);
            }
        }
        catch (Exception e) { RecordFailure(e); }
        finally
        {
            application = null;
            dispatch = null;
            CancellationTokenRegistration registration;
            GoSceneBasicSkillOutcome outcome;
            string callbackError;
            lock (_gate)
            {
                registration = _ownerRegistration;
                _ownerRegistration = default;
                _caster = null; _target = null; _skill = null;
                _dispatchWorld = null; _validateExact = null; _originalApplication = null; _application = null;
                _terminal = true;
                outcome = new(_useInvoked, _useResult, _bodyEntered, _cancelled, _reason, _error);
                callbackError = _callbackError;
            }
            // Unregister does not wait on its own synchronous stop callback.
            // An already running callback now sees only this detached shell.
            registration.Unregister();
            if (callbackError.Length == 0) _callbackDone.TrySetResult(true);
            else
            {
                _callbackDone.TrySetException(new GoActorProtocolException(callbackError));
                _ = _callbackDone.Task.Exception;
            }
            _completion.TrySetResult(outcome);
        }
    }

    private void StopOriginalOnWorld()
    {
        Skill? skill;
        Npc? caster;
        Unit? target;
        lock (_gate)
        {
            skill = _skill; caster = _caster; target = _target;
            _stopActive = true; _stopThread = Environment.CurrentManagedThreadId;
        }
        try
        {
            if (skill == null || skill.TlId == 0) return; // Original EndSkill already closed it.
            // Teardown is allowed after ownerStop, but must precede World-life
            // removal. Never emit Stop packets against an ObjID's new reference.
            if (caster == null || target == null || caster.GameActorLifeUnavailable || target.GameActorLifeUnavailable ||
                !ReferenceEquals(caster.ParentWorld?.GetBaseUnit(caster.ObjId), caster) ||
                !ReferenceEquals(target.ParentWorld?.GetBaseUnit(target.ObjId), target))
                throw new InvalidOperationException("Basic2 drain/Stop must precede both World-life cleanups");
            skill.Stop(caster); // NOT StopSkill; do not refund/invent effects here.
        }
        finally { lock (_gate) { _stopActive = false; _stopThread = 0; } }
    }

    private void RecordFailure(Exception error)
    {
        lock (_gate) if (_error.Length == 0) _error = Describe(error);
    }
    private static string Describe(Exception error)
    {
        var value = error.GetType().Name + ": " + error.Message;
        return value.Length <= 1024 ? value : value[..1024];
    }
}
