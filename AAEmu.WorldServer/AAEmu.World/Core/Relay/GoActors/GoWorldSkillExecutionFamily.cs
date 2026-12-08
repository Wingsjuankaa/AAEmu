#nullable enable
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Skills.Plots.Tree;
using AAEmu.Game.Models.Game.Skills.Static;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.World;
using AAEmu.Game.Models.Tasks.Skills;

namespace AAEmu.World.Core.Relay.GoActors;

// Receipts describe the original root Use/application, not damage or the end of
// its descendants. Only Drain joins the complete registered execution tree.
public readonly record struct GoWorldSkillUseReceipt(uint SkillId, bool UseInvoked,
    SkillResult? OriginalUseResult, bool Cancelled, string Error)
{
    public bool UseAccepted => UseInvoked && OriginalUseResult == SkillResult.Success;
}
public readonly record struct GoWorldSkillApplicationReceipt(uint SkillId, bool BodyEntered,
    bool Cancelled, string Error);
public readonly record struct GoWorldSkillExecutionSummary(int Nodes, int Plots, int ActiveUses,
    int ActiveCallbacks, int OpenSchedules, int WorldSections, bool Closing, bool Terminal,
    bool Cancelled, bool CleanupSucceeded, string Error, long AdmittedNodes, long UsesInvoked,
    long ApplicationsEntered, long PlotsEntered, uint[] SkillIds, bool SkillIdsTruncated);

/// <summary>
/// One original root Skill and its registered child Uses/applications/Plots.
/// Dispatch executes synchronous original sections on the SAME World authority;
/// no owner FIFO, task-id cancellation, damage, RNG or timing replacement exists
/// here. The validator must fence exact full lives/indexed references, including
/// during cancellation cleanup before those lives are removed. Owner admission
/// for new work is an additional caller fence, not a cleanup precondition.
/// </summary>
public sealed class GoWorldSkillExecutionFamily
{
    private readonly object _gate = new();
    private readonly HashSet<SkillNode> _nodes = [];
    private readonly HashSet<PlotSlot> _plots = [];
    private readonly SkillNode _root;
    private readonly TaskCompletionSource<GoWorldSkillUseReceipt> _useReceipt = NewSource<GoWorldSkillUseReceipt>();
    private readonly TaskCompletionSource<GoWorldSkillApplicationReceipt> _applicationReceipt = NewSource<GoWorldSkillApplicationReceipt>();
    private readonly TaskCompletionSource<bool> _drain = NewSource<bool>();
    private TaskCompletionSource<bool> _changed = NewSource<bool>();
    private WorldInstance? _world;
    private Func<Action, Task>? _dispatch;
    private Action<BaseUnit, BaseUnit>? _validate;
    private CancellationTokenRegistration _ownerRegistration;
    private bool _closing, _cancelled, _terminal;
    private string _error = "";
    // Per-family scalar evidence survives detach. The bounded ID set contains
    // values only; summaries receive a copy, never the live set or Skill refs.
    private long _admittedNodes = 1, _usesInvoked, _applicationsEntered, _plotsEntered;
    private readonly HashSet<uint> _skillIds = [];
    private bool _skillIdsTruncated;

    public GoWorldSkillExecutionFamily(Npc caster, Unit target, Func<Action, Task> dispatch,
        Action<BaseUnit, BaseUnit> validateExactOnWorld, CancellationToken ownerStop)
    {
        ArgumentNullException.ThrowIfNull(caster);
        ArgumentNullException.ThrowIfNull(target);
        ArgumentNullException.ThrowIfNull(dispatch);
        ArgumentNullException.ThrowIfNull(validateExactOnWorld);
        _world = caster.ParentWorld ?? throw new ArgumentException("Caster requires its exact World", nameof(caster));
        if (!ReferenceEquals(_world, target.ParentWorld))
            throw new ArgumentException("Skill family cannot cross Worlds", nameof(target));
        _dispatch = dispatch;
        _validate = validateExactOnWorld;
        _root = new SkillNode(this, caster, target, true);
        _nodes.Add(_root);
        // Closing is synchronous even if cancellation runs inline here. The
        // returned registration is removed if the detached terminal won first.
        var registration = ownerStop.UnsafeRegister(static (state, _) =>
            ((GoWorldSkillExecutionFamily)state!).RequestClose(), this);
        bool remove;
        lock (_gate)
        {
            remove = _terminal;
            if (!remove) _ownerRegistration = registration;
        }
        if (remove) registration.Unregister();
        _ = PumpAsync(); // Contains its failures; _drain is the observed public join.
    }

    public IGameSkillExecutionLease RootLease => _root;
    public Task<GoWorldSkillUseReceipt> UseReceipt => _useReceipt.Task;
    public Task<GoWorldSkillApplicationReceipt> ApplicationReceipt => _applicationReceipt.Task;
    public GoWorldSkillExecutionSummary Summary
    {
        get
        {
            lock (_gate)
                return new(_nodes.Count, _plots.Count, _nodes.Count(n => n.UseActive),
                    _nodes.Count(n => n.UseCallbackActive) + _nodes.Count(n => n.ApplyCallbackActive),
                    _nodes.Count(n => n.UseScheduling) + _nodes.Count(n => n.ApplyScheduling),
                    _plots.Sum(p => p.WorldSections), _closing, _terminal, _cancelled,
                    _terminal && _error.Length == 0, _error, _admittedNodes, _usesInvoked,
                    _applicationsEntered, _plotsEntered, _skillIds.Order().ToArray(), _skillIdsTruncated);
        }
    }

    public SkillResult ExecuteRootUseOnWorld(Skill skill, Func<SkillResult> originalUse) =>
        _root.UseOnWorld(skill, originalUse);

    public Task DrainAsync()
    {
        RequireOutsideWorld();
        return _drain.Task;
    }

    public Task CancelAndDrainAsync()
    {
        RequestClose();
        RequireOutsideWorld();
        return _drain.Task;
    }

    private void RequireOutsideWorld()
    {
        lock (_gate)
        {
            var thread = Environment.CurrentManagedThreadId;
            if (WorldMutationGate.IsAnyEnteredByCurrentThread ||
                _nodes.Any(n => n.UseThread == thread || n.BodyThread == thread || n.StopThread == thread) ||
                _plots.Any(p => p.WorldThread == thread))
                throw new InvalidOperationException("Skill family drain must be joined outside World/callbacks/gates");
        }
    }

    private static TaskCompletionSource<T> NewSource<T>() => new(TaskCreationOptions.RunContinuationsAsynchronously);
    private static void Increment(ref long counter) { if (counter != long.MaxValue) counter++; }
    // Caller holds _gate.
    private void RecordSkill(uint id)
    {
        if (_skillIds.Contains(id)) return;
        if (_skillIds.Count < 64) _skillIds.Add(id);
        else _skillIdsTruncated = true;
    }
    private void Signal()
    {
        TaskCompletionSource<bool> prior;
        lock (_gate) { prior = _changed; _changed = NewSource<bool>(); }
        prior.TrySetResult(true);
        PublishRootReceipts();
    }

    private void PublishRootReceipts()
    {
        GoWorldSkillUseReceipt? use = null;
        GoWorldSkillApplicationReceipt? application = null;
        lock (_gate)
        {
            if (_root.UseFinished)
            {
                use = new(_root.SkillId, _root.UseInvoked, _root.UseResult, _cancelled, _root.Error);
                if (_root.ApplicationFinished)
                    application = new(_root.SkillId, _root.BodyEntered, _cancelled, _root.Error);
            }
        }
        if (use is { } u) _useReceipt.TrySetResult(u);
        if (application is { } a) _applicationReceipt.TrySetResult(a);
    }

    private void RequestClose()
    {
        lock (_gate)
        {
            if (_terminal) return;
            _closing = _cancelled = true;
            foreach (var node in _nodes) node.Closed = true;
            foreach (var plot in _plots)
                if (!plot.Entered) plot.Producer = null;
        }
        Signal();
    }

    private bool ExpectedCancellation(Exception error)
    {
        lock (_gate) return _closing && error is OperationCanceledException;
    }

    private void Fail(Exception error, SkillNode? node = null)
    {
        if (ExpectedCancellation(error)) return;
        var text = Describe(error);
        lock (_gate)
        {
            if (_error.Length == 0) _error = text;
            if (node != null && node.Error.Length == 0) node.Error = text;
        }
        RequestClose();
    }

    private static string Describe(Exception error)
    {
        var text = error.GetType().Name + ": " + error.Message;
        return text.Length <= 1024 ? text : text[..1024];
    }

    private void ValidateOnWorld(BaseUnit caster, BaseUnit target)
    {
        WorldInstance world;
        Action<BaseUnit, BaseUnit> validate;
        lock (_gate)
        {
            world = _world ?? throw new InvalidOperationException("Skill World released prematurely");
            validate = _validate ?? throw new InvalidOperationException("Skill life validator released prematurely");
        }
        if (world.IsDisposed || !ReferenceEquals(caster.ParentWorld, world) ||
            !ReferenceEquals(target.ParentWorld, world) || caster.ObjId == 0 || target.ObjId == 0 ||
            !ReferenceEquals(world.GetBaseUnit(caster.ObjId), caster) ||
            !ReferenceEquals(world.GetBaseUnit(target.ObjId), target) ||
            caster is Unit { GameActorLifeUnavailable: true } || target is Unit { GameActorLifeUnavailable: true } ||
            world.MutationGate is { } gate && !gate.IsEnteredByCurrentThread)
            throw new InvalidOperationException("Skill family requires both exact indexed World lives before cleanup");
        validate(caster, target); // Full token/generation authority belongs to caller's exact-life guard.
    }

    private static bool ProfileAllowed(Skill skill)
    {
        if (skill.Template is not { CastingTime: 0, ChannelingTime: 0, PlotOnly: false } ||
            skill.ForcePlotGraphOnly || skill.PlayerAuthoredPlotCast) return false;
        var root = skill.Template.Plot?.Tree?.RootNode;
        if (root == null) return true; // Original empty-tree cleanup is still tracked as a Plot job.
        var visited = new HashSet<PlotNode>(ReferenceEqualityComparer.Instance);
        var pending = new Stack<PlotNode>(); pending.Push(root);
        while (pending.TryPop(out var node))
        {
            if (!visited.Add(node)) continue;
            if (visited.Count > 4096 || node.ParentNextEvent?.Channeling == true ||
                node.Event?.NextEvents?.Any(edge => edge.Channeling) == true || node.Children == null)
                return false; // Explicit bounded opt-in profile, not a native graph-size limit.
            foreach (var child in node.Children)
            {
                if (child == null) return false;
                pending.Push(child);
            }
        }
        return true;
    }

    private async Task PumpAsync()
    {
        await Task.Yield(); // Never run Stop/release inline in original World Use/ownerStop stack.
        try
        {
            while (true)
            {
                SkillNode? stop = null, release = null;
                Task? changed = null;
                bool finish;
                lock (_gate)
                {
                    foreach (var node in _nodes)
                    {
                        if (!node.Inactive || _plots.Any(p => ReferenceEquals(p.Node, node) && p.WorldSections != 0)) continue;
                        var natural = node.UseFinished && node.ApplicationFinished && node.PlotCount == 0;
                        if (!node.StopStarted && (_closing || natural))
                        {
                            node.Closed = node.StopStarted = true;
                            if (_closing)
                            {
                                node.UseFinished = true;
                                node.ApplicationFinished = true;
                                node.OriginalUse = null; node.OriginalApplication = null;
                            }
                            stop = node; break;
                        }
                        if (node.StopDone && node.PlotCount == 0) { release = node; break; }
                    }
                    finish = _nodes.Count == 0 && _plots.Count == 0;
                    if (stop == null && release == null && !finish) changed = _changed.Task;
                }
                if (stop != null)
                {
                    await StopNodeAsync(stop).ConfigureAwait(false);
                    stop = null;
                    continue;
                }
                if (release != null)
                {
                    ReleaseNode(release); release = null;
                    continue;
                }
                if (finish) { FinishFamily(); return; }
                await changed!.ConfigureAwait(false);
                changed = null;
            }
        }
        catch (Exception error)
        {
            // Unexpected pump failure retains the family/fence, never publishes
            // a false successful drain. Exception objects cannot retain Units.
            Fail(error);
            var failure = new GoActorProtocolException(Describe(error));
            _drain.TrySetException(failure); _ = _drain.Task.Exception;
            _useReceipt.TrySetException(new GoActorProtocolException(Describe(error))); _ = _useReceipt.Task.Exception;
            _applicationReceipt.TrySetException(new GoActorProtocolException(Describe(error))); _ = _applicationReceipt.Task.Exception;
        }
    }

    private async Task StopNodeAsync(SkillNode node)
    {
        Func<Action, Task>? dispatch = null;
        ApplySkillTask? apply = null;
        UseSkillTask? use = null;
        try
        {
            lock (_gate) { use = node.UseTask; apply = node.ApplyTask; dispatch = _dispatch; }
            // Exact references only. Closed scheduling intervals and inactive
            // callbacks are prerequisites; a queued shell need not run to drain.
            if (use != null) { use.Cancelled = true; use.ReleaseCancelledUseReferences(); }
            if (apply != null) { apply.Cancelled = true; apply.ReleaseCancelledApplicationReferences(); }
            bool stop;
            lock (_gate) stop = node.UseInvoked && node.Skill != null;
            if (stop)
            {
                if (dispatch == null) throw new InvalidOperationException("Skill Stop lost its dispatcher");
                // This happens BEFORE joining Plot tasks: their cancellation
                // may require original Stop. Never await a Plot under World.
                await dispatch(node.StopOnWorld).ConfigureAwait(false);
            }
        }
        catch (Exception error) { Fail(error, node); }
        finally
        {
            apply = null; use = null; dispatch = null;
            lock (_gate) node.StopDone = true;
            Signal();
        }
    }

    private void ReleaseNode(SkillNode node)
    {
        TaskCompletionSource<bool> useDone, applyDone;
        lock (_gate)
        {
            if (!node.Inactive || !node.StopDone || node.PlotCount != 0)
                throw new InvalidOperationException("Skill node release raced active work");
            useDone = node.UseCallbackDone; applyDone = node.ApplyCallbackDone;
            node.Caster = null; node.Target = null; node.Skill = null;
            node.UseTask = null; node.ApplyTask = null;
            node.OriginalUse = null; node.OriginalApplication = null;
            node.Detached = true; node.Family = null;
            _nodes.Remove(node);
        }
        useDone.TrySetResult(true); applyDone.TrySetResult(true);
        Signal();
    }

    private void FinishFamily()
    {
        CancellationTokenRegistration registration;
        string error;
        lock (_gate)
        {
            if (_nodes.Count != 0 || _plots.Count != 0) throw new InvalidOperationException("Skill family drain raced work");
            _terminal = _closing = true;
            _world = null; _dispatch = null; _validate = null;
            registration = _ownerRegistration; _ownerRegistration = default;
            error = _error;
        }
        registration.Unregister();
        PublishRootReceipts();
        if (error.Length == 0) _drain.TrySetResult(true);
        else { _drain.TrySetException(new GoActorProtocolException(error)); _ = _drain.Task.Exception; }
    }

    private sealed class SkillNode : IGameSkillExecutionLease
    {
        internal GoWorldSkillExecutionFamily? Family;
        internal BaseUnit? Caster, Target;
        internal Skill? Skill;
        internal readonly bool Root;
        internal uint SkillId;
        internal bool Detached, Closed, Bound, UseStarted, UseActive, UseFinished, UseInvoked;
        internal bool UseScheduling, ApplyScheduling, UseScheduleDone, ApplyScheduleDone;
        internal bool UseCallbackSubmitted, UseCallbackActive, ApplyCallbackSubmitted, ApplyCallbackActive;
        internal bool InlineActive, ApplicationFinished, BodyEntered, StopStarted, StopDone;
        internal int UseThread, BodyThread, StopThread, PlotCount;
        internal SkillResult? UseResult;
        internal string Error = "";
        internal UseSkillTask? UseTask;
        internal ApplySkillTask? ApplyTask;
        internal Func<SkillResult>? OriginalUse;
        internal Action? OriginalApplication;
        internal readonly TaskCompletionSource<bool> UseSchedule = NewSource<bool>(), ApplySchedule = NewSource<bool>();
        internal readonly TaskCompletionSource<bool> UseCallbackDone = NewSource<bool>(), ApplyCallbackDone = NewSource<bool>();
        internal bool Inactive => !UseActive && !InlineActive && !UseCallbackActive && !ApplyCallbackActive && !UseScheduling && !ApplyScheduling && StopThread == 0;

        internal SkillNode(GoWorldSkillExecutionFamily family, BaseUnit caster, BaseUnit target, bool root)
        { Family = family; Caster = caster; Target = target; Root = root; }

        public bool IsClosedAndInactive
        {
            get { var f = Volatile.Read(ref Family); if (f == null) return Volatile.Read(ref Detached); lock (f._gate) return Closed && Inactive; }
        }

        public bool AcceptsOriginalSkill(Skill skill)
        {
            if (skill == null || !ReferenceEquals(skill.GameApplicationLease, this) || !ProfileAllowed(skill)) return false;
            var f = Volatile.Read(ref Family); if (f == null) return false;
            // This is a profile/identity check used again from inside original
            // Use. Close may race that already admitted producer; operational
            // admission below reports expected cancellation, not an unsupported
            // profile error after original Use has begun mutating state.
            lock (f._gate) return Skill == null || ReferenceEquals(Skill, skill);
        }

        internal SkillResult UseOnWorld(Skill skill, Func<SkillResult> originalUse)
        {
            ArgumentNullException.ThrowIfNull(skill); ArgumentNullException.ThrowIfNull(originalUse);
            var f = Volatile.Read(ref Family); if (f == null) return SkillResult.InvalidSource;
            if (!AcceptsOriginalSkill(skill))
            {
                lock (f._gate) if (f._closing || Closed) return SkillResult.InvalidSource;
                var error = new InvalidOperationException("Skill family profile or exact handle rejected");
                Abandon(error); throw error;
            }
            lock (f._gate)
            {
                if (f._closing || Closed) return SkillResult.InvalidSource;
                if (UseStarted || Bound && !ReferenceEquals(Skill, skill)) throw new InvalidOperationException("Skill node Use already started");
                Skill = skill; SkillId = skill.Id; Bound = UseStarted = UseActive = true;
                f.RecordSkill(SkillId);
                UseThread = Environment.CurrentManagedThreadId;
            }
            try
            {
                f.ValidateOnWorld(Caster!, Target!);
                lock (f._gate)
                {
                    if (f._closing || Closed) return SkillResult.InvalidSource;
                    UseInvoked = true;
                    Increment(ref f._usesInvoked);
                }
                var result = originalUse();
                lock (f._gate) UseResult = result;
                return result;
            }
            catch (Exception error) { f.Fail(error, this); throw; }
            finally
            {
                lock (f._gate)
                {
                    UseActive = false; UseThread = 0; UseFinished = true;
                    if (ApplyTask == null && !InlineActive) ApplicationFinished = true;
                }
                f.Signal();
            }
        }

        public IGameSkillExecutionLease CreateChild(BaseUnit caster, BaseUnit target)
        {
            ArgumentNullException.ThrowIfNull(caster); ArgumentNullException.ThrowIfNull(target);
            var f = Volatile.Read(ref Family) ?? throw new OperationCanceledException("Skill family detached");
            f.ValidateOnWorld(caster, target);
            SkillNode child;
            lock (f._gate)
            {
                var thread = Environment.CurrentManagedThreadId;
                if (f._closing || Closed) throw new OperationCanceledException("Skill family closed");
                if (UseThread != thread && BodyThread != thread && !f._plots.Any(p => ReferenceEquals(p.Node, this) && p.WorldThread == thread))
                    throw new InvalidOperationException("Child requires its admitted original World producer");
                child = new SkillNode(f, caster, target, false); f._nodes.Add(child);
                Increment(ref f._admittedNodes);
            }
            f.Signal(); return child;
        }

        public void RegisterScheduledUse(UseSkillTask application)
        {
            ArgumentNullException.ThrowIfNull(application);
            var f = Volatile.Read(ref Family) ?? throw new OperationCanceledException("Skill family detached");
            var skill = application.Skill;
            if (skill == null || !AcceptsOriginalSkill(skill))
            {
                lock (f._gate) if (f._closing || Closed) throw new OperationCanceledException("Skill family closed");
                throw new InvalidOperationException("Child Use profile rejected");
            }
            lock (f._gate)
            {
                if (f._closing || Closed) throw new OperationCanceledException("Skill family closed");
                if (Root || Bound || UseTask != null || !ReferenceEquals(Caster, application.Caster) || !ReferenceEquals(Target, application.Target))
                    throw new InvalidOperationException("Child Use registration is duplicate or not its exact pair");
                Skill = skill; SkillId = skill.Id; Bound = true; UseTask = application; UseScheduling = true;
                f.RecordSkill(SkillId);
            }
            f.Signal();
        }

        public void UseScheduleClosed(UseSkillTask application, bool scheduled)
        {
            var f = Volatile.Read(ref Family) ?? throw new InvalidOperationException("Child schedule released prematurely");
            bool failed;
            lock (f._gate)
            {
                if (!ReferenceEquals(UseTask, application) || !UseScheduling || UseScheduleDone || !application.GameSchedulingClosed)
                    throw new InvalidOperationException("Child ScheduleClosed mismatch");
                UseScheduling = false; UseScheduleDone = true; failed = !scheduled && !f._closing;
            }
            UseSchedule.TrySetResult(true);
            if (failed) Abandon(new InvalidOperationException("Original child scheduler refused task"));
            f.Signal();
        }

        public Task ExecuteScheduledUseAsync(UseSkillTask application, Func<SkillResult> originalUse)
        {
            ArgumentNullException.ThrowIfNull(originalUse);
            var f = Volatile.Read(ref Family); if (f == null) return Task.CompletedTask;
            bool start;
            lock (f._gate)
            {
                if (f._closing || Closed) return Task.CompletedTask;
                if (!ReferenceEquals(UseTask, application)) throw new InvalidOperationException("Wrong child Use task");
                start = !UseCallbackSubmitted;
                if (start) { UseCallbackSubmitted = UseCallbackActive = true; OriginalUse = originalUse; }
            }
            if (start) _ = RunScheduledUseAsync();
            return UseCallbackDone.Task;
        }

        private async Task RunScheduledUseAsync()
        {
            GoWorldSkillExecutionFamily? f = Volatile.Read(ref Family);
            Func<Action, Task>? dispatch = null;
            string failure = "";
            try
            {
                if (f == null) return;
                await UseSchedule.Task.ConfigureAwait(false);
                lock (f._gate) { if (f._closing || Closed) return; dispatch = f._dispatch; }
                if (dispatch == null) throw new InvalidOperationException("Child Use lost World dispatcher");
                await dispatch(RunOriginalUseOnWorld).ConfigureAwait(false);
            }
            catch (Exception error)
            {
                if (f != null && !f.ExpectedCancellation(error)) failure = Describe(error);
                f?.Fail(error, this);
            }
            finally
            {
                dispatch = null;
                if (f != null)
                {
                    lock (f._gate) { UseCallbackActive = false; UseFinished = true; OriginalUse = null; if (ApplyTask == null) ApplicationFinished = true; }
                    CompleteCallback(UseCallbackDone, failure); f.Signal();
                }
                f = null;
            }
        }

        private void RunOriginalUseOnWorld()
        {
            var f = Volatile.Read(ref Family); if (f == null) return;
            Skill skill; Func<SkillResult> use;
            lock (f._gate)
            {
                if (f._closing || Closed) return;
                skill = Skill ?? throw new InvalidOperationException("Child Skill released early");
                use = OriginalUse ?? throw new InvalidOperationException("Child original Use missing");
            }
            UseOnWorld(skill, use);
        }

        public void RegisterScheduled(ApplySkillTask application)
        {
            ArgumentNullException.ThrowIfNull(application);
            var f = Volatile.Read(ref Family) ?? throw new OperationCanceledException("Skill family detached");
            lock (f._gate)
            {
                if (f._closing || Closed) throw new OperationCanceledException("Skill family closed");
                if (!UseActive || UseThread != Environment.CurrentManagedThreadId || ApplyTask != null || InlineActive || ApplicationFinished ||
                    !ReferenceEquals(Skill, application.Skill) || !ReferenceEquals(Caster, application.Caster) || !ReferenceEquals(Target, application.Target))
                    throw new InvalidOperationException("Application registration is not its exact active Use");
                ApplyTask = application; ApplyScheduling = true;
            }
            f.Signal();
        }

        public void ScheduleClosed(ApplySkillTask application, bool scheduled)
        {
            var f = Volatile.Read(ref Family) ?? throw new InvalidOperationException("Application schedule released early");
            bool failed;
            lock (f._gate)
            {
                if (!ReferenceEquals(ApplyTask, application) || !ApplyScheduling || ApplyScheduleDone || !application.GameSchedulingClosed)
                    throw new InvalidOperationException("Application ScheduleClosed mismatch");
                ApplyScheduling = false; ApplyScheduleDone = true; failed = !scheduled && !f._closing;
            }
            ApplySchedule.TrySetResult(true);
            if (failed) Abandon(new InvalidOperationException("Original application scheduler refused task"));
            f.Signal();
        }

        public Task ExecuteScheduledAsync(ApplySkillTask application, Action originalApplyAndEnd)
        {
            ArgumentNullException.ThrowIfNull(originalApplyAndEnd);
            var f = Volatile.Read(ref Family); if (f == null) return Task.CompletedTask;
            bool start;
            lock (f._gate)
            {
                if (f._closing || Closed) return Task.CompletedTask;
                if (!ReferenceEquals(ApplyTask, application)) throw new InvalidOperationException("Wrong application task");
                start = !ApplyCallbackSubmitted;
                if (start) { ApplyCallbackSubmitted = ApplyCallbackActive = true; OriginalApplication = originalApplyAndEnd; }
            }
            if (start) _ = RunScheduledApplicationAsync();
            return ApplyCallbackDone.Task;
        }

        private async Task RunScheduledApplicationAsync()
        {
            GoWorldSkillExecutionFamily? f = Volatile.Read(ref Family);
            Func<Action, Task>? dispatch = null;
            string failure = "";
            try
            {
                if (f == null) return;
                await ApplySchedule.Task.ConfigureAwait(false);
                lock (f._gate) { if (f._closing || Closed) return; dispatch = f._dispatch; }
                if (dispatch == null) throw new InvalidOperationException("Application lost World dispatcher");
                await dispatch(RunOriginalApplicationOnWorld).ConfigureAwait(false);
            }
            catch (Exception error)
            {
                if (f != null && !f.ExpectedCancellation(error)) failure = Describe(error);
                f?.Fail(error, this);
            }
            finally
            {
                dispatch = null;
                if (f != null)
                {
                    lock (f._gate) { ApplyCallbackActive = false; ApplicationFinished = true; OriginalApplication = null; }
                    CompleteCallback(ApplyCallbackDone, failure); f.Signal();
                }
                f = null;
            }
        }

        private void RunOriginalApplicationOnWorld()
        {
            var f = Volatile.Read(ref Family); if (f == null) return;
            lock (f._gate) if (f._closing || Closed) return;
            f.ValidateOnWorld(Caster!, Target!);
            Action? apply = null;
            bool cancelled;
            lock (f._gate)
            {
                if (f._closing || Closed) return;
                cancelled = Skill?.Cancelled != false;
                if (!cancelled)
                {
                    apply = OriginalApplication ?? throw new InvalidOperationException("Original application missing");
                    BodyEntered = true; BodyThread = Environment.CurrentManagedThreadId;
                    Increment(ref f._applicationsEntered);
                }
            }
            if (cancelled) { f.RequestClose(); return; }
            try { apply!(); }
            finally { lock (f._gate) BodyThread = 0; }
        }

        public void ExecuteInline(Action originalApplyAndEnd)
        {
            ArgumentNullException.ThrowIfNull(originalApplyAndEnd);
            var f = Volatile.Read(ref Family) ?? throw new OperationCanceledException("Skill family detached");
            lock (f._gate)
            {
                if (f._closing || Closed) return;
                if (!UseActive || UseThread != Environment.CurrentManagedThreadId || ApplyTask != null || InlineActive || ApplicationFinished)
                    throw new InvalidOperationException("Inline application is not its active original Use");
                InlineActive = true;
            }
            try
            {
                f.ValidateOnWorld(Caster!, Target!);
                bool cancelled;
                lock (f._gate)
                {
                    if (f._closing || Closed) return;
                    cancelled = Skill?.Cancelled != false;
                    if (!cancelled)
                    {
                        BodyEntered = true; BodyThread = Environment.CurrentManagedThreadId;
                        Increment(ref f._applicationsEntered);
                    }
                }
                if (cancelled) { f.RequestClose(); return; }
                originalApplyAndEnd();
            }
            catch (Exception error) { f.Fail(error, this); throw; }
            finally { lock (f._gate) { BodyThread = 0; InlineActive = false; ApplicationFinished = true; } f.Signal(); }
        }

        public void Abandon(Exception failure)
        {
            ArgumentNullException.ThrowIfNull(failure);
            var f = Volatile.Read(ref Family); if (f == null) return;
            f.Fail(failure, this);
            lock (f._gate)
            {
                Closed = true;
                if (!UseActive && !UseScheduling && !UseCallbackActive) { UseFinished = true; ApplicationFinished = true; }
            }
            f.Signal();
        }

        public void SchedulePlot(Func<IGameSkillPlotExecutionLease, Task> originalPlot, Action completeOriginalTimelineAfterJoin)
        {
            ArgumentNullException.ThrowIfNull(originalPlot);
            ArgumentNullException.ThrowIfNull(completeOriginalTimelineAfterJoin);
            var f = Volatile.Read(ref Family) ?? throw new OperationCanceledException("Skill family detached");
            PlotSlot slot;
            lock (f._gate)
            {
                if (f._closing || Closed) throw new OperationCanceledException("Skill family closed");
                if (!UseActive || UseThread != Environment.CurrentManagedThreadId)
                    throw new InvalidOperationException("Plot requires its active original Skill.Use");
                slot = new PlotSlot(f, this, originalPlot, completeOriginalTimelineAfterJoin); f._plots.Add(slot); PlotCount++;
            }
            try
            {
                var task = Task.Run(slot.RunAsync);
                lock (f._gate) slot.Runner = task;
                slot.Published.TrySetResult(true);
                _ = f.ObservePlotAsync(slot);
            }
            catch (Exception error)
            {
                f.Fail(error, this);
                // The original timeline was reserved before Task.Run. Even a
                // failed launch owns its branch until World cleanup joins it.
                lock (f._gate) slot.Runner = Task.CompletedTask;
                slot.Published.TrySetResult(true);
                _ = f.ObservePlotAsync(slot);
                throw;
            }
            f.Signal();
        }

        internal void StopOnWorld()
        {
            var f = Volatile.Read(ref Family) ?? throw new InvalidOperationException("Skill Stop detached early");
            Skill? skill; BaseUnit? caster, target;
            lock (f._gate) { skill = Skill; caster = Caster; target = Target; StopThread = Environment.CurrentManagedThreadId; }
            try
            {
                if (skill == null || !UseInvoked) return;
                if (caster == null || target == null) throw new InvalidOperationException("Skill Stop released its pair");
                f.ValidateOnWorld(caster, target);
                if (skill.TlId != 0 || skill.ActivePlotState != null) skill.Stop(caster); // NOT StopSkill.
            }
            finally { lock (f._gate) StopThread = 0; }
        }

        private static void CompleteCallback(TaskCompletionSource<bool> source, string failure)
        {
            if (failure.Length == 0) source.TrySetResult(true);
            else { source.TrySetException(new GoActorProtocolException(failure)); _ = source.Task.Exception; }
        }
    }

    private sealed class PlotSlot : IGameSkillPlotExecutionLease
    {
        internal GoWorldSkillExecutionFamily? Family;
        internal SkillNode? Node;
        internal Func<IGameSkillPlotExecutionLease, Task>? Producer;
        internal Action? CompleteTimelineAfterJoin;
        internal Task? Runner, Inner;
        internal readonly TaskCompletionSource<bool> Published = NewSource<bool>();
        internal bool Entered;
        internal int WorldSections, WorldThread;
        internal PlotSlot(GoWorldSkillExecutionFamily family, SkillNode node,
            Func<IGameSkillPlotExecutionLease, Task> producer, Action completeTimelineAfterJoin)
        { Family = family; Node = node; Producer = producer; CompleteTimelineAfterJoin = completeTimelineAfterJoin; }
        public bool IsCancellationRequested
        {
            get { var f = Volatile.Read(ref Family); if (f == null) return true; lock (f._gate) return f._closing || Node?.Closed != false; }
        }
        internal async Task RunAsync()
        {
            GoWorldSkillExecutionFamily? f = Volatile.Read(ref Family);
            Func<IGameSkillPlotExecutionLease, Task>? producer = null;
            Task? inner = null;
            try
            {
                await Published.Task.ConfigureAwait(false);
                if (f == null) return;
                lock (f._gate)
                {
                    if (f._closing || Node?.Closed != false) return;
                    Entered = true; producer = Producer; Producer = null;
                    Increment(ref f._plotsEntered);
                }
                if (producer == null) throw new InvalidOperationException("Original Plot producer missing");
                inner = producer(this) ?? throw new InvalidOperationException("Original Plot returned no Task");
                lock (f._gate) Inner = inner;
                producer = null;
                await inner.ConfigureAwait(false);
            }
            catch (Exception error) { f?.Fail(error, Node); }
            finally
            {
                producer = null; inner = null;
                if (f != null) { lock (f._gate) { Producer = null; Inner = null; } }
                f = null;
            }
        }

        public Task RunWorldAsync(Action action, bool cleanup = false)
        {
            ArgumentNullException.ThrowIfNull(action);
            var f = Volatile.Read(ref Family);
            return f == null ? Task.FromException(new InvalidOperationException("Plot dispatcher detached")) : f.RunPlotWorldAsync(this, action, cleanup);
        }
        public void ReportFailure(Exception failure)
        {
            ArgumentNullException.ThrowIfNull(failure);
            Volatile.Read(ref Family)?.Fail(failure, Node);
        }
        internal void Detach() { Producer = null; CompleteTimelineAfterJoin = null; Runner = Inner = null; Node = null; Family = null; }
    }

    private async Task ObservePlotAsync(PlotSlot slot)
    {
        Task? runner = null;
        try
        {
            await slot.Published.Task.ConfigureAwait(false);
            lock (_gate) runner = slot.Runner;
            if (runner == null) throw new InvalidOperationException("Published Plot has no actual Task");
            await runner.ConfigureAwait(false);
            // RunAsync may never have entered/bound a PlotState. Its original
            // branch still needs completion, after every actual Plot callback
            // has joined and before the node can detach its Skill/Unit refs.
            Action complete;
            lock (_gate) complete = slot.CompleteTimelineAfterJoin ?? throw new InvalidOperationException("Plot timeline completion missing");
            await RunPlotWorldAsync(slot, complete, cleanup: true).ConfigureAwait(false);
            complete = null!;
        }
        catch (Exception error) { Fail(error, slot.Node); }
        finally
        {
            runner = null;
            bool reported = false;
            while (true)
            {
                Task? changed;
                lock (_gate)
                {
                    if (slot.WorldSections == 0)
                    {
                        if (_plots.Remove(slot) && slot.Node != null) slot.Node.PlotCount--;
                        slot.Detach();
                        break;
                    }
                    changed = _changed.Task;
                }
                // An ill-behaved original producer cannot make an outstanding
                // World section disappear merely by returning its outer Task.
                // Close admission, preserve the failure and join that section.
                if (!reported)
                {
                    reported = true;
                    Fail(new InvalidOperationException("Plot returned before joining World sections"), slot.Node);
                }
                await changed.ConfigureAwait(false);
                changed = null;
            }
            slot = null!;
            Signal();
        }
    }

    private async Task RunPlotWorldAsync(PlotSlot slot, Action action, bool cleanup)
    {
        Func<Action, Task>? dispatch = null;
        SkillNode? node = null;
        bool admitted = false;
        try
        {
            lock (_gate)
            {
                node = slot.Node;
                if (node == null || !_plots.Contains(slot)) throw new InvalidOperationException("Plot slot is not active");
                if (!cleanup && (_closing || node.Closed)) throw new OperationCanceledException("Skill family closed");
                slot.WorldSections++; admitted = true; dispatch = _dispatch;
            }
            if (dispatch == null) throw new InvalidOperationException("Plot lost its World dispatcher");
            await dispatch(() =>
            {
                lock (_gate)
                {
                    if (!cleanup && (_closing || node.Closed)) throw new OperationCanceledException("Skill family closed");
                    slot.WorldThread = Environment.CurrentManagedThreadId;
                }
                try
                {
                    ValidateOnWorld(node.Caster!, node.Target!);
                    lock (_gate) if (!cleanup && (_closing || node.Closed)) throw new OperationCanceledException("Skill family closed");
                    action();
                }
                finally { lock (_gate) slot.WorldThread = 0; }
            }).ConfigureAwait(false);
        }
        finally
        {
            action = null!; dispatch = null; node = null;
            if (admitted) { lock (_gate) slot.WorldSections--; Signal(); }
            slot = null!;
        }
    }
}
