#nullable enable
using AAEmu.Game;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.StaticValues;

namespace AAEmu.World.Core.Relay.GoActors;

// ParentWorldId is a runtime WorldInstance.Id, NEVER Transform.WorldId/template.
public readonly record struct GoWorldDirectWorldScope(uint ParentWorldId, uint TransformInstanceId, int ZoneId)
{
    public GoActorEndpoint Endpoint => new(ZoneId, TransformInstanceId);
}
public readonly record struct GoWorldDirectWorldCompletion(long Operation, int Amount, bool Applied,
    GoWorldDirectLifeHandle Owner, GoWorldDirectLifeHandle Source, GoWorldDirectResult? Result,
    GoWorldDirectViewRow? ObservedView, string Error);
public readonly record struct GoWorldDirectWorldProducerSummary(int Registrations, int InFlight,
    int Completions, long Submitted, long Rejected, bool Closed, int LifetimeRegistrations, int RetainedFences, bool CloseFinished);

// Explicit lab adapter, not an automatic gameplay hook. The injected dispatcher
// MUST marshal Actions to the real caller-owned World scheduler; no Task.Run
// substitutes for that affinity. revokeAssignment MUST terminate that frontend
// owner/transport on uncertainty (a lab network.Stop is a conservative choice).
public sealed class GoWorldDirectWorldProducer : IDisposable
{
    private sealed record Binding(Unit Unit, GoWorldDirectLifeHandle Life, GoWorldDirectWorldScope Scope);
    private sealed class Operation(long id, Binding owner, Binding source, int amount)
    {
        public readonly long Id = id;
        public readonly Binding Owner = owner, Source = source;
        public readonly int Amount = amount;
        public readonly TaskCompletionSource<GoWorldDirectWorldCompletion> Completion = new(TaskCreationOptions.RunContinuationsAsynchronously);
    }

    private readonly object _gate = new();
    private readonly GoPrivateActorDirectory _directory;
    private readonly HashSet<GoWorldDirectWorldScope> _scopes;
    private readonly Func<Action, bool> _postWorld;
    private readonly Func<bool> _isWorldThread;
    private readonly Action<GoPrivateAssignment> _revokeAssignment;
    private readonly int _maxRegistrations, _maxInFlight, _maxCompletions;
    private readonly TimeSpan _timeout;
    private readonly Dictionary<Unit, Binding> _bindings = new(ReferenceEqualityComparer.Instance);
    private readonly HashSet<Unit> _fencedReferences = new(ReferenceEqualityComparer.Instance);
    private readonly Dictionary<GoWorldDirectLifeHandle, Unit> _byLife = [];
    private readonly Dictionary<long, Operation> _pending = [];
    private readonly Queue<GoWorldDirectWorldCompletion> _completions = [];
    private readonly CancellationTokenSource _stop = new();
    private IDisposable? _installation;
    private bool _closed, _disposed, _closeFinished;
    private long _submitted, _rejected;
    private int _lifetimeRegistrations;

    public GoWorldDirectWorldProducer(GoPrivateActorDirectory directory, IEnumerable<GoWorldDirectWorldScope> scopes,
        Func<Action, bool> postOnWorldThread, Func<bool> isWorldThread, Action<GoPrivateAssignment> revokeAssignment,
        int maxRegistrations = 1024, int maxInFlight = 16, int maxCompletions = 64, TimeSpan? timeout = null)
    {
        ArgumentNullException.ThrowIfNull(directory); ArgumentNullException.ThrowIfNull(scopes);
        ArgumentNullException.ThrowIfNull(postOnWorldThread); ArgumentNullException.ThrowIfNull(isWorldThread);
        ArgumentNullException.ThrowIfNull(revokeAssignment);
        _scopes = [];
        var endpoints = new HashSet<GoActorEndpoint>();
        foreach (var scope in scopes)
        {
            if (_scopes.Count == 1024 || !_scopes.Add(scope) || !endpoints.Add(scope.Endpoint))
                throw new ArgumentOutOfRangeException(nameof(scopes), "duplicate/ambiguous or excessive World scopes");
        }
        _timeout = timeout ?? TimeSpan.FromSeconds(10);
        if (directory.Profile != GoActorProfile.WorldDirectV2 || _scopes.Count is < 1 or > 1024 ||
            _scopes.Any(s => s.ParentWorldId == 0 || s.ZoneId <= 0) || maxRegistrations is < 1 or > 10000 ||
            maxInFlight is < 1 or > 16 || maxCompletions is < 1 or > 1024 || _timeout < TimeSpan.FromMilliseconds(1) || _timeout > TimeSpan.FromMinutes(1))
            throw new ArgumentOutOfRangeException(nameof(scopes), "World Direct producer profile/limits");
        _directory = directory; _postWorld = postOnWorldThread; _isWorldThread = isWorldThread;
        _revokeAssignment = revokeAssignment; _maxRegistrations = maxRegistrations; _maxInFlight = maxInFlight; _maxCompletions = maxCompletions;
    }

    public void Install()
    {
        lock (_gate)
        {
            if (_closed || _installation != null) throw new InvalidOperationException("producer installation phase");
            _installation = WorldIntegration.RegisterWorldDirectLabProducer(Submit);
        }
    }
    public GoWorldDirectWorldProducerSummary Summary
    {
        get { lock (_gate) return new(_bindings.Count, _pending.Count, _completions.Count, _submitted, _rejected, _closed, _lifetimeRegistrations, _fencedReferences.Count, _closeFinished); }
    }
    public bool TryDequeueCompletion(out GoWorldDirectWorldCompletion completion)
    {
        lock (_gate) return _completions.TryDequeue(out completion);
    }
    public async Task DrainAsync()
    {
        Task[] tasks;
        lock (_gate) tasks = _pending.Values.Select(o => (Task)o.Completion.Task).ToArray();
        await Task.WhenAll(tasks).WaitAsync(_timeout + TimeSpan.FromSeconds(1)).ConfigureAwait(false);
    }

    public void Register(Unit unit, GoWorldDirectLifeHandle life)
    {
        ArgumentNullException.ThrowIfNull(unit);
        RequireWorldThread();
        var scope = ReadScope(unit);
        if (!_scopes.Contains(scope) || scope.Endpoint != life.Assignment.Endpoint || life.Assignment.Profile != GoActorProfile.WorldDirectV2 ||
            life.ObjId != unit.ObjId || Kind(unit) != life.Kind || !Current(life))
            throw new GoActorProtocolException("producer registration scope/reference/live identity");
        lock (_gate)
        {
            if (_closed || _lifetimeRegistrations >= _maxRegistrations || _bindings.ContainsKey(unit) || _byLife.ContainsKey(life))
                throw new GoActorProtocolException("producer registration capacity/occupancy");
            _bindings.Add(unit, new(unit, life, scope)); _byLife.Add(life, unit);
            _fencedReferences.Add(unit); _lifetimeRegistrations++;
        }
    }

    // Prefer Directory.RetireAsync first. If still live/inflight, withdrawing a
    // binding is uncertain and therefore revokes its whole exact assignment.
    public bool Unregister(Unit unit)
    {
        Binding? binding; bool inflight;
        lock (_gate)
        {
            if (!_bindings.Remove(unit, out binding)) return false;
            _byLife.Remove(binding.Life);
            inflight = _pending.Values.Any(o => ReferenceEquals(o.Owner, binding) || ReferenceEquals(o.Source, binding));
        }
        if (inflight || Current(binding.Life))
        {
            try { _revokeAssignment(binding.Life.Assignment); }
            catch { Close(); throw; }
        }
        return true;
    }

    private WorldDirectLabOutcome Reject()
    {
        lock (_gate) { if (_rejected != long.MaxValue) _rejected++; }
        return WorldDirectLabOutcome.Rejected;
    }
    private WorldDirectLabOutcome Submit(WorldDirectLabRequest request)
    {
        lock (_gate) if (_disposed) return Reject(); // stale callback captured before CAS deprovisioning
        bool claimed;
        try { claimed = _scopes.Contains(ReadScope(request.Owner)); }
        catch { return Reject(); } // Unknown scope is not evidence for legacy/native ownership.
        lock (_gate) claimed |= _fencedReferences.Contains(request.Owner);
        if (!claimed) return WorldDirectLabOutcome.NotHandled;
        try
        {
            RequireWorldThread();
            int amount;
            if (request.Amount is { } integer && request.Sample == null) amount = integer;
            else if (request.Sample is { } sample && request.Amount == null)
            {
                if (!float.IsFinite(sample) || (double)sample < -2147483648d || (double)sample >= 2147483648d) return Reject();
                amount = (int)sample;
            }
            else return Reject();
            Binding owner, source;
            lock (_gate)
            {
                if (_closed || _pending.Count >= _maxInFlight || !_bindings.TryGetValue(request.Owner, out owner!) ||
                    !_bindings.TryGetValue(request.Source, out source!) || _submitted == long.MaxValue) return Reject();
            }
            ValidatePair(owner, source);
            Operation operation;
            lock (_gate)
            {
                if (_closed || _pending.Count >= _maxInFlight || !Bound(owner) || !Bound(source) || _submitted == long.MaxValue) return Reject();
                operation = new(++_submitted, owner, source, amount); _pending.Add(operation.Id, operation);
            }
            _ = Process(operation);
            return WorldDirectLabOutcome.Submitted;
        }
        catch { return Reject(); }
    }

    private async Task Process(Operation operation)
    {
        GoWorldDirectWorldCompletion completion;
        Task<GoWorldDirectResult>? remote = null;
        try
        {
            remote = _directory.ApplyDirectAsync(operation.Owner.Life, operation.Source.Life, operation.Amount, () => Capture(operation));
            var result = await remote.WaitAsync(_timeout, _stop.Token).ConfigureAwait(false);
            lock (_gate)
                if (_closed || !Bound(operation.Owner) || !Bound(operation.Source)) throw new GoPrivateActorClosedException("producer binding withdrawn during operation");
            if (!_directory.TryGetDirect(operation.Owner.Life, operation.Source.Life, out var view) || view.TableRevision < result.NewRevision)
                throw new GoActorProtocolException("applied result without current quiet view");
            completion = new(operation.Id, operation.Amount, true, operation.Owner.Life, operation.Source.Life, result, view, "");
        }
        catch (Exception e)
        {
            var reason = e.GetType().Name + ": " + e.Message;
            try { Close(); }
            catch (Exception revoke) { reason += "; assignment revocation failed: " + revoke.GetType().Name + ": " + revoke.Message; }
            completion = new(operation.Id, operation.Amount, false, operation.Owner.Life, operation.Source.Life, null, null, reason);
        }
        finally
        {
            if (remote != null) _ = remote.ContinueWith(static t => { _ = t.Exception; }, CancellationToken.None,
                TaskContinuationOptions.OnlyOnFaulted | TaskContinuationOptions.ExecuteSynchronously, TaskScheduler.Default);
        }
        lock (_gate)
        {
            // This is the publication point. The earlier check after the remote
            // await was only a preflight: Close/Unregister can win afterward.
            if (completion.Applied)
            {
                bool eligible = false;
                GoWorldDirectViewRow latest = default;
                try
                {
                    eligible = !_closed && Bound(operation.Owner) && Bound(operation.Source) &&
                        Current(operation.Owner.Life) && Current(operation.Source.Life) &&
                        _directory.TryGetDirect(operation.Owner.Life, operation.Source.Life, out latest) &&
                        latest.TableRevision >= completion.Result!.Value.NewRevision;
                }
                catch (Exception) { /* revocation/disposal racing publication is a failed eligibility check */ }
                completion = eligible ? completion with { ObservedView = latest } : completion with
                {
                    Applied = false, Result = null, ObservedView = null, Error = "producer life/quiet view revoked before local publication"
                };
            }
            if (_completions.Count == _maxCompletions) _completions.Dequeue();
            _completions.Enqueue(completion);
            // RunContinuationsAsynchronously is mandatory on this private TCS.
            // No user continuation runs under this gate. Keep pending indexed
            // until its task is terminal, so Drain/Uninstall cannot miss it.
            operation.Completion.TrySetResult(completion);
            _pending.Remove(operation.Id);
        }
    }

    private async Task<GoWorldDirectStatsSample> Capture(Operation operation)
    {
        var sampled = new TaskCompletionSource<GoWorldDirectStatsSample>(TaskCreationOptions.RunContinuationsAsynchronously);
        using var canceled = _stop.Token.Register(() => sampled.TrySetCanceled(_stop.Token));
        if (!_postWorld(() =>
        {
            if (sampled.Task.IsCompleted) return;
            try
            {
                RequireWorldThread(); ValidatePair(operation.Owner, operation.Source);
                var owner = Stats(operation.Owner.Unit);
                var source = ReferenceEquals(operation.Owner.Unit, operation.Source.Unit) ? owner : Stats(operation.Source.Unit);
                ValidatePair(operation.Owner, operation.Source);
                sampled.TrySetResult(new(owner, source));
            }
            catch (Exception e) { sampled.TrySetException(e); }
        })) sampled.TrySetException(new GoPrivateActorClosedException("World dispatcher rejected capture"));
        try { return await sampled.Task.WaitAsync(_timeout, _stop.Token).ConfigureAwait(false); }
        finally { sampled.TrySetCanceled(); }
    }
    private void RequireWorldThread()
    {
        if (!_isWorldThread()) throw new GoActorProtocolException("producer requires actual World dispatcher thread");
    }
    private bool Bound(Binding binding) => _bindings.TryGetValue(binding.Unit, out var current) && ReferenceEquals(current, binding);
    private bool Current(GoWorldDirectLifeHandle life) => _directory.TryGetLive(life.Assignment.Endpoint, life.ObjId, out var live) && GoWorldDirectLifeHandle.From(live) == life;
    private static GoActorKind Kind(Unit unit) => unit switch
    {
        Character => GoActorKind.Player,
        Npc n when n.GetType() == typeof(Npc) => GoActorKind.Npc,
        _ => throw new GoActorProtocolException("unsupported World Direct actor class")
    };
    private static GoWorldDirectWorldScope ReadScope(Unit unit)
    {
        if (unit?.ParentWorld == null || unit.Transform == null || unit.Transform.ZoneId > int.MaxValue)
            throw new GoActorProtocolException("missing actual World/transform scope");
        return new(unit.ParentWorld.Id, unit.Transform.InstanceId, (int)unit.Transform.ZoneId);
    }
    private void ValidatePair(Binding owner, Binding source)
    {
        lock (_gate)
            if (_closed || !Bound(owner) || !Bound(source)) throw new GoPrivateActorClosedException("producer binding withdrawn");
        if (owner.Life.Kind != GoActorKind.Npc || owner.Scope != source.Scope || owner.Life.Assignment != source.Life.Assignment || ReadScope(owner.Unit) != owner.Scope ||
            ReadScope(source.Unit) != source.Scope || Kind(owner.Unit) != owner.Life.Kind || Kind(source.Unit) != source.Life.Kind ||
            owner.Unit.ObjId != owner.Life.ObjId || source.Unit.ObjId != source.Life.ObjId || !Current(owner.Life) || !Current(source.Life))
            throw new GoActorProtocolException("producer reference/scope/life changed");
        State(owner.Unit); if (!ReferenceEquals(owner.Unit, source.Unit)) State(source.Unit);
    }
    private static void State(Unit unit)
    {
        if (unit.IsDead || unit.Buffs == null || unit is Npc { ZoneDespawnSignaled: true } ||
            unit.Buffs.CheckBuffTag((uint)TagsEnum.NoFight) || unit.Buffs.CheckBuffTag((uint)TagsEnum.Returning))
            throw new GoActorProtocolException("unsupported World Direct state NoFight/Returning/dead/despawn");
    }
    private static GoActorStatContext Stats(Unit unit)
    {
        var stats = GoActorStatContext.FromWorldGetters(unit.AggroMul, unit.IncomingAggroMul);
        GoActorProtocolWire.ValidateStats(stats); return stats;
    }

    // Close keeps the installed scope fence until Dispose explicitly removes
    // provisioning. It never silently resumes native/standalone routing.
    public void Close()
    {
        GoPrivateAssignment[] assignments;
        lock (_gate)
        {
            if (_closed) return;
            _closed = true;
            assignments = _bindings.Values.Select(b => b.Life.Assignment).Concat(_pending.Values.Select(o => o.Owner.Life.Assignment)).Distinct().ToArray();
            _bindings.Clear(); _byLife.Clear();
        }
        Exception? failure = null;
        try
        {
            _stop.Cancel();
            foreach (var assignment in assignments)
            {
                try { _revokeAssignment(assignment); }
                catch (Exception e) { failure ??= e; }
            }
        }
        finally { lock (_gate) _closeFinished = true; }
        if (failure != null) throw new InvalidOperationException("producer assignment revocation failed; scope fence retained", failure);
    }
    // Removing the CAS registration is an explicit deprovisioning step. Until
    // directory Stop AND terminal local work, every configured scope keeps its
    // Rejected route, including Units that were never in the binding map.
    public void UninstallAfterQuiescence()
    {
        IDisposable? installation;
        lock (_gate)
        {
            if (_disposed) return;
            if (!_closed || !_closeFinished || _pending.Count != 0 || _bindings.Count != 0 || !_directory.Summary.Stopped)
                throw new InvalidOperationException("producer deprovisioning requires stopped directory and quiescent local work; scope fence retained");
            _disposed = true; installation = _installation; _installation = null;
        }
        installation?.Dispose();
        lock (_gate) _fencedReferences.Clear();
        _stop.Dispose();
    }
    public void Dispose() { Close(); UninstallAfterQuiescence(); }
}
