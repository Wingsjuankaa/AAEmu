#nullable enable
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;

namespace AAEmu.World.Core.Relay.GoActors;

public readonly record struct GoWorldThreatFactsPumpResult(int AcknowledgedOwners, int CoalescedSnapshots,
    bool Busy, bool Closed, string Error);
public readonly record struct GoWorldThreatFactsBridgeSummary(int ActorBindings, int Sources,
    bool Pumping, bool Closed, string Error);

// Pull-only bridge. Gameplay has already completed synchronously in Game.
// It never recalculates components, invokes gameplay from an ACK, or grants AI
// readiness. One pump owns this assignment's bounded transport work at a time.
public sealed partial class GoWorldThreatFactsWorldBridge : IAsyncDisposable
{
    private sealed record ActorBinding(Unit Unit, uint ObjId, GoWorldDirectLifeHandle Life)
    {
        public ulong ObservationRevision;
        public bool Retiring;
        public bool Quarantined;
    }
    private sealed class SourceBinding(ActorBinding owner, GameAggroFactsSource source, ulong registeredStream)
    {
        public readonly ActorBinding Owner = owner;
        public readonly GameAggroFactsSource Source = source;
        public readonly ulong RegisteredStream = registeredStream;
        public ulong Stream;
    }
    private readonly object _gate = new();
    private readonly GoPrivateActorDirectory _directory;
    private readonly GoPrivateAssignment _assignment;
    private readonly GoWorldDirectWorldScope _scope;
    private readonly int _maxBindings, _maxSources;
    private readonly Dictionary<Unit, ActorBinding> _actors = new(ReferenceEqualityComparer.Instance);
    private readonly Dictionary<Unit, SourceBinding> _sources = new(ReferenceEqualityComparer.Instance);
    private readonly Queue<SourceBinding> _sourceOrder = new();
    private TaskCompletionSource<bool>? _pump;
    private TaskCompletionSource<GoActorBridgeRetirementResult>? _retirement;
    private ulong _membershipSerial;
    private bool _closed, _closeFinished;
    private bool _hasTransferredSources;
    private string _error = "";

    public GoWorldThreatFactsWorldBridge(GoPrivateActorDirectory directory, GoPrivateAssignment assignment,
        GoWorldDirectWorldScope scope, int maxBindings = 1024, int maxSources = 128)
    {
        ArgumentNullException.ThrowIfNull(directory);
        if (!GoActorProfiles.WorldFacts(directory.Profile) || assignment.Profile != directory.Profile ||
            assignment.Endpoint != scope.Endpoint || scope.ZoneId <= 0 ||
            (directory.Profile == GoActorProfile.WorldThreatFactsV3 && scope.ParentWorldId == 0) ||
            (GoActorProfiles.WorldState(directory.Profile) && (scope.ParentWorldId != scope.TransformInstanceId || scope.TransformInstanceId == uint.MaxValue)) ||
            maxBindings is < 1 or > 10000 || maxSources is < 1 or > 10000 || maxSources > maxBindings)
            throw new ArgumentOutOfRangeException(nameof(scope), "World facts bridge profile/scope/bounds");
        _directory = directory; _assignment = assignment; _scope = scope;
        _maxBindings = maxBindings; _maxSources = maxSources;
        if (GoActorProfiles.WorldState(directory.Profile))
            _observationActors = new(Math.Min(maxBindings, 16));
    }

    public GoWorldThreatFactsBridgeSummary Summary
    {
        get { lock (_gate) return new(_actors.Count, _sources.Count, _pump != null || _retirement != null, _closed, _error); }
    }

    public void RegisterActor(Unit unit, GoWorldDirectLifeHandle life)
    {
        ArgumentNullException.ThrowIfNull(unit);
        if (unit.GameActorLifeUnavailable || life.Assignment != _assignment || life.ObjId != unit.ObjId || life.Kind != Kind(unit) ||
            Scope(unit) != _scope || !Current(life)) throw new GoActorProtocolException("World facts actor binding/life/scope");
        lock (_gate)
        {
            if (_closed || _pump != null || _retirement != null || _actors.Count == _maxBindings || _actors.ContainsKey(unit) || _actors.Values.Any(b => b.ObjId == unit.ObjId || b.Life == life))
                throw new GoActorProtocolException("World facts actor binding capacity/occupancy");
            var binding = new ActorBinding(unit, unit.ObjId, life);
            AdvanceMembershipLocked();
            _actors.Add(unit, binding);
            _observationActors?.Enqueue(binding);
        }
    }

    // Owner FIFO admission preflight, on the same quiescent World scheduler.
    // Before BEGIN there is no life yet; this checks only the existing binding
    // store and its bounds. RegisterActor still revalidates the accepted life.
    internal void PreflightActorAdmission(Unit unit)
    {
        ArgumentNullException.ThrowIfNull(unit);
        if (unit.GameActorLifeUnavailable || Kind(unit) != GoActorKind.Player || Scope(unit) != _scope)
            throw new GoActorProtocolException("World Player admission reference/scope");
        lock (_gate)
            if (_closed || _pump != null || _retirement != null || _actors.Count >= _maxBindings ||
                _membershipSerial >= long.MaxValue || _actors.ContainsKey(unit) || _actors.Values.Any(binding => binding.ObjId == unit.ObjId))
                throw new GoActorProtocolException("World Player admission capacity/occupancy");
    }

    public void RegisterSource(Npc owner, GameAggroFactsSource source)
    {
        ArgumentNullException.ThrowIfNull(owner); ArgumentNullException.ThrowIfNull(source);
        if (!ReferenceEquals(owner.GameAggroFacts, source)) throw new GoActorProtocolException("facts source is not attached to this owner");
        var status = source.Summary;
        if (!status.Capturing || status.Unsynced || !status.AuthorityAttached || status.StreamId == 0)
            throw new GoActorProtocolException("facts source requires an attached, capturing baseline stream");
        lock (_gate)
        {
            if (_closed || _pump != null || _retirement != null || _sources.Count == _maxSources || !_actors.TryGetValue(owner, out var binding) ||
                binding.Life.Kind != GoActorKind.Npc || _sources.ContainsKey(owner))
                throw new GoActorProtocolException("World facts source binding capacity/occupancy");
            AdvanceMembershipLocked();
            var registered = new SourceBinding(binding, source, status.StreamId);
            _sources.Add(owner, registered);
            _sourceOrder.Enqueue(registered);
        }
    }

    private bool Current(GoWorldDirectLifeHandle life) =>
        _directory.TryGetLive(_assignment.Endpoint, life.ObjId, out var live) && GoWorldDirectLifeHandle.From(live) == life;
    private static GoActorKind Kind(Unit unit) => unit switch
    {
        Character => GoActorKind.Player, Npc => GoActorKind.Npc,
        _ => throw new GoActorProtocolException("unsupported World facts actor class")
    };
    private static GoWorldDirectWorldScope Scope(Unit unit)
    {
        if (unit.ParentWorld == null || unit.Transform == null || unit.Transform.ZoneId > int.MaxValue)
            throw new GoActorProtocolException("World facts require actual runtime world/transform scope");
        return new(unit.ParentWorld.Id, unit.Transform.InstanceId, (int)unit.Transform.ZoneId);
    }
    private void Validate(ActorBinding binding, uint capturedId)
    {
        if (capturedId != binding.ObjId || binding.Unit.ObjId != binding.ObjId || Kind(binding.Unit) != binding.Life.Kind ||
            Scope(binding.Unit) != _scope || !Current(binding.Life))
            throw new GoActorProtocolException("World facts reference/life/scope changed");
    }

    public async Task<GoWorldThreatFactsPumpResult> PumpAsync(int maxOwners = 16, int maxSnapshotsPerOwner = 1024)
    {
        if (maxOwners is < 1 or > 10000 || maxSnapshotsPerOwner is < 1 or > 1024)
            throw new ArgumentOutOfRangeException(nameof(maxOwners));
        SourceBinding[] selected;
        TaskCompletionSource<bool> pump;
        ulong membership;
        lock (_gate)
        {
            if (_closed) return new(0, 0, false, true, _error);
            if (_pump != null || _retirement != null) return new(0, 0, true, false, "");
            membership = _membershipSerial;
            var count = Math.Min(maxOwners, _sourceOrder.Count);
            selected = new SourceBinding[count];
            for (var i = 0; i < count; i++)
            {
                selected[i] = _sourceOrder.Dequeue();
                _sourceOrder.Enqueue(selected[i]);
            }
            _pump = pump = new(TaskCreationOptions.RunContinuationsAsynchronously);
        }
        int acknowledged = 0, coalesced = 0;
        var transportPending = false;
        try
        {
            foreach (var binding in selected)
            {
                if (MembershipInterrupted(membership)) break;
                var status = binding.Source.Summary;
                if (!status.Capturing || !status.AuthorityAttached || status.Unsynced || status.StreamId != binding.RegisteredStream)
                    throw new GoActorProtocolException("Game facts source is stopped, detached or unsynced: " + status.Reason);
                GameAggroFactsSnapshot? latest = null;
                var count = 0;
                while (count < maxSnapshotsPerOwner && binding.Source.TryDequeue(binding.RegisteredStream, out var next))
                {
                    if (next == null || (latest != null && next.StreamId != latest.StreamId))
                        throw new GoActorProtocolException("World source stream changed inside one pump batch");
                    latest = next; count++;
                }
                if (latest == null) continue;
                coalesced += Math.Max(0, count - 1);
                if (!ReferenceEquals(latest.Owner, binding.Owner.Unit) || !ReferenceEquals(latest.Owner.GameAggroFacts, binding.Source))
                    throw new GoActorProtocolException("World snapshot owner reference changed");
                Validate(binding.Owner, latest.OwnerObjId);
                if (latest.StreamId != binding.RegisteredStream || (binding.Stream != 0 && latest.StreamId != binding.Stream) ||
                    binding.Source.Summary.StreamId != latest.StreamId)
                    throw new GoActorProtocolException("baseline resync requires a new replica/epoch");
                var flags = binding.Stream == 0 ? GoWorldThreatFactsFlags.Baseline : GoWorldThreatFactsFlags.None;
                if (latest.Baseline && binding.Stream != 0)
                    throw new GoActorProtocolException("second baseline cannot rebase an existing replica");
                GoWorldThreatFactsRow[] rows;
                if (latest.OwnerDead)
                {
                    // A terminal operational replica is empty. World rows and
                    // credit remain exactly as its synchronous pipeline left them.
                    flags |= GoWorldThreatFactsFlags.OwnerDead;
                    rows = [];
                }
                else
                {
                    if (latest.Rows.Count > 128) throw new GoActorProtocolException("World facts row bound");
                    rows = new GoWorldThreatFactsRow[latest.Rows.Count];
                    for (var i = 0; i < rows.Length; i++)
                    {
                        var row = latest.Rows[i]; ActorBinding actor;
                        lock (_gate)
                            if (!_actors.TryGetValue(row.Source, out actor!)) throw new GoActorProtocolException("World row has no exact admitted actor binding");
                        Validate(actor, row.SourceObjId);
                        rows[i] = new(actor.Life, row.Damage, row.Heal, row.Direct, row.AdditionEvidence);
                    }
                }
                if (MembershipInterrupted(membership)) break;
                transportPending = true;
                var ack = await _directory.ApplyWorldThreatSnapshotAsync(binding.Owner.Life, latest.WorldRevision, flags, rows).ConfigureAwait(false);
                transportPending = false;
                // The exact frontend ACK consumed a first baseline even when
                // a membership barrier now suppresses Unit diagnostics. Keep
                // surviving source framing correct for its next full snapshot.
                lock (_gate)
                    if (!binding.Owner.Retiring && _sources.TryGetValue(binding.Owner.Unit, out var currentSource) &&
                        ReferenceEquals(currentSource, binding) && binding.RegisteredStream == latest.StreamId)
                        binding.Stream = latest.StreamId;
                if (MembershipInterrupted(membership)) break;
                // These reads only determine replica diagnostics. There is no
                // numerical/gameplay continuation to replay or roll back.
                Validate(binding.Owner, latest.OwnerObjId);
                status = binding.Source.Summary;
                if (status.Unsynced || status.StreamId != latest.StreamId || !status.Capturing || !status.AuthorityAttached)
                    throw new GoActorProtocolException("World source withdrawn while replica ACK was pending");
                if (ack.WorldRevision != latest.WorldRevision || ack.Owner.Token != binding.Owner.Life.Token ||
                    ack.Owner.ObjId != binding.Owner.ObjId || ack.Flags != flags || ack.RowCount != rows.Length)
                    throw new GoActorProtocolException("World facts ACK does not confirm this snapshot");
                if (!latest.OwnerDead)
                    foreach (var row in latest.Rows)
                    {
                        ActorBinding actor;
                        lock (_gate)
                            if (!_actors.TryGetValue(row.Source, out actor!)) throw new GoActorProtocolException("World row binding withdrawn after ACK");
                        Validate(actor, row.SourceObjId);
                    }
                if (!_directory.TryGetWorldThreatSync(binding.Owner.Life, out var sync) ||
                    sync.State != GoWorldThreatSyncState.Confirmed || sync.WorldRevision != ack.WorldRevision ||
                    sync.Sequence != ack.Sequence || sync.SnapshotSha256 != ack.SnapshotSha256)
                    throw new GoActorProtocolException("World facts confirmation withdrawn before local publication");
                lock (_gate)
                {
                    if (_closed || _membershipSerial != membership) break;
                    binding.Stream = latest.StreamId; acknowledged++;
                }
            }
        }
        catch (Exception e)
        {
            // A membership barrier can invalidate Unit/scope diagnostics after
            // an already valid ACK. Core/transport errors are NEVER suppressed.
            if (transportPending || !MembershipInterrupted(membership)) Close(e.GetType().Name + ": " + e.Message);
        }
        finally
        {
            lock (_gate)
            {
                pump.TrySetResult(true); // Async continuations only; terminal before unindexing.
                _pump = null;
            }
        }
        lock (_gate) return new(acknowledged, coalesced, false, _closed, _error);
    }

    public Task DrainAsync()
    {
        lock (_gate)
        {
            if (_retirement != null) return _retirement.Task;
            return _pump?.Task ?? Task.CompletedTask;
        }
    }

    public void Close(string reason)
    {
        ArgumentException.ThrowIfNullOrEmpty(reason);
        SourceBinding[] sources;
        lock (_gate)
        {
            if (_closed) return;
            _closed = true; _error = reason.Length > 1024 ? reason[..1024] : reason;
            sources = _sources.Values.ToArray();
        }
        try
        {
            foreach (var source in sources)
                source.Source.TryMarkUnsynced(source.RegisteredStream, _error);
            _directory.MarkWorldThreatUnsynced(_assignment, _error);
        }
        catch (Exception e)
        {
            lock (_gate)
            {
                var detail = _error + "; replica revocation failed: " + e.GetType().Name;
                _error = detail.Length > 1024 ? detail[..1024] : detail;
            }
        }
        finally { lock (_gate) _closeFinished = true; }
    }

    public async ValueTask DisposeAsync()
    {
        Close("World facts bridge disposed");
        try { await DrainAsync().ConfigureAwait(false); }
        finally { StopOwnedSourcesAfterDrain(); }
    }

    private void StopOwnedSourcesAfterDrain()
    {
        SourceBinding[] sources;
        lock (_gate) sources = _sources.Values.ToArray();
        foreach (var source in sources)
        {
            if (source.Source.TryStopCapturing(source.RegisteredStream)) continue;
            // A newer source stream is another bridge's lease. Release our
            // reference instead of retaining or stopping that actor forever.
            lock (_gate)
                if (_sources.TryGetValue(source.Owner.Unit, out var current) && ReferenceEquals(current, source) && !source.Owner.Quarantined)
                {
                    _hasTransferredSources = true;
                    _sources.Remove(source.Owner.Unit);
                }
        }
        lock (_gate)
        {
            _sourceOrder.Clear();
            _observationActors?.Clear();
            foreach (var actor in _actors.Values.Where(actor => !actor.Quarantined).ToArray()) _actors.Remove(actor.Unit);
        }
    }

    public void DetachGameAuthorityAfterQuiescence()
    {
        SourceBinding[] sources;
        lock (_gate)
        {
            if (!_closed || !_closeFinished || _pump != null || _retirement != null || !_directory.Summary.Stopped)
                throw new InvalidOperationException("Game authority release requires stopped Directory and terminal bridge pump");
            if (_hasTransferredSources)
                throw new InvalidOperationException("Source ownership was transferred; this bridge cannot attest its authority release");
            sources = _sources.Values.ToArray();
        }
        if (sources.Any(source => source.Source.Summary.StreamId != source.RegisteredStream))
            throw new InvalidOperationException("A newer source stream belongs to another replica; old bridge cannot detach its authority");
        foreach (var source in sources)
            if (!source.Source.DetachAuthority(source.RegisteredStream, bridgeDeprovisioned: true))
                throw new InvalidOperationException("Source stream changed before its authority could be detached");
        lock (_gate) { _sources.Clear(); _sourceOrder.Clear(); _actors.Clear(); _observationActors?.Clear(); }
    }
}
