#nullable enable
using System.Collections.ObjectModel;
using System.Threading;
using AAEmu.Game.Models.Game.NPChar;

namespace AAEmu.Game.Models.Game.Units;

public sealed record GameAggroFactsOptions(int OutboxCapacity = 16, int MaxRows = 128);
public readonly record struct GameAggroFactsRow(Unit Source, uint SourceObjId, int Damage, int Heal, int Direct);
public sealed record GameAggroFactsSnapshot(Unit Owner, uint OwnerObjId, ulong StreamId,
    ulong WorldRevision, bool Baseline, bool OwnerDead, ReadOnlyCollection<GameAggroFactsRow> Rows);
public readonly record struct GameAggroFactsSummary(ulong StreamId, ulong WorldRevision, bool OwnerDead,
    bool Capturing, bool Unsynced, string Reason, int Pending, bool AuthorityAttached);

/// <summary>
/// Pull-only absolute World facts. Unit references identify the original objects; components and IDs
/// are detached values. This is not a Go life binding, ACK, scheduler or gameplay authority transfer.
/// </summary>
public sealed class GameAggroFactsSource : IDisposable
{
    private static long _nextStream;
    private readonly Unit _owner;
    private readonly uint _ownerId;
    private readonly GameAggroFactsOptions _options;
    private readonly Queue<GameAggroFactsSnapshot> _outbox = new();
    private readonly Dictionary<int, int> _depth = new();
    private readonly EventHandler<OnDeathArgs> _death;
    private ulong _stream, _revision;
    private bool _dead, _capturing = true, _unsynced, _attached = true;
    private string _reason = "";
    internal object Gate { get; } = new();

    internal GameAggroFactsSource(Unit owner, GameAggroFactsOptions options)
    {
        _owner = owner;
        _ownerId = owner.ObjId;
        _options = options;
        _stream = NextStream();
        _death = (_, args) => { if (ReferenceEquals(args.Victim, _owner)) ObserveDeath(); };
        owner.AdoptGameAggroRelationships();
        // Observe before optional gameplay subscribers which may throw. No gameplay is invoked here.
        Unit.ChangeGameAggroHandler(ref owner.Events.OnDeath, _death, add: true, prepend: true);
        lock (Gate) Publish(baseline: true);
    }

    private static ulong NextStream()
    {
        var value = Interlocked.Increment(ref _nextStream);
        if (value <= 0) throw new InvalidOperationException("Game aggro facts stream counter exhausted");
        return (ulong)value;
    }

    public GameAggroFactsSummary Summary
    {
        get { lock (Gate) return new(_stream, _revision, _dead, _capturing, _unsynced, _reason, _outbox.Count, _attached); }
    }

    public bool TryDequeue(out GameAggroFactsSnapshot? snapshot)
    {
        lock (Gate)
        {
            snapshot = _outbox.Count == 0 ? null : _outbox.Dequeue();
            return snapshot != null;
        }
    }

    public bool TryDequeue(ulong expectedStream, out GameAggroFactsSnapshot? snapshot)
    {
        lock (Gate)
        {
            snapshot = null;
            if (!MatchesStreamLocked(expectedStream) || _outbox.Count == 0) return false;
            snapshot = _outbox.Dequeue();
            return true;
        }
    }

    public void MarkUnsynced(string reason)
    {
        ArgumentException.ThrowIfNullOrEmpty(reason);
        lock (Gate) Unsync(reason);
    }

    // A bridge must use its captured stream lease. A prior bridge cannot clear
    // the outbox of a new transport epoch between a Summary read and this call.
    public bool TryMarkUnsynced(ulong expectedStream, string reason)
    {
        ArgumentException.ThrowIfNullOrEmpty(reason);
        lock (Gate)
        {
            if (!MatchesStreamLocked(expectedStream)) return false;
            Unsync(reason);
            return true;
        }
    }

    private bool MatchesStreamLocked(ulong expectedStream)
        => _attached && expectedStream > 0 && expectedStream <= long.MaxValue && _stream == expectedStream;

    private void Unsync(string reason)
    {
        _unsynced = true;
        _reason = reason;
        _outbox.Clear();
    }

    // New transport epoch, never a reuse of an earlier wire baseline. World revision never resets.
    // A dead owner's baseline remains dead even if its HP is later changed on the same object.
    public void ResyncBaseline()
    {
        lock (Gate)
        {
            if (!_attached || !_capturing || _depth.Count != 0)
                throw new InvalidOperationException("Baseline requires attached, capturing, quiescent authority");
            _outbox.Clear();
            _stream = NextStream();
            _unsynced = false;
            _reason = "";
            Publish(baseline: true);
        }
    }

    // This NEVER restores relay/V2 routing, including on overflow or provider failure.
    public void StopCapturing()
    {
        lock (Gate) { _capturing = false; Unsync("capturing-stopped"); }
    }

    public bool TryStopCapturing(ulong expectedStream)
    {
        lock (Gate)
        {
            if (!MatchesStreamLocked(expectedStream)) return false;
            _capturing = false;
            Unsync("capturing-stopped");
            return true;
        }
    }

    public void Dispose() => StopCapturing();

    /// <summary>
    /// Caller attests bridge deprovisioning (all accepted lives withdrawn and transport stopped).
    /// Game cannot inspect Directory. It additionally enforces local stopped/quiescent/empty state.
    /// Call on the owner scheduler, before returning the object to any legacy backend.
    /// </summary>
    public void DetachAuthority(bool bridgeDeprovisioned)
        => _owner.DetachGameAggroFacts(this, bridgeDeprovisioned);

    public bool DetachAuthority(ulong expectedStream, bool bridgeDeprovisioned)
        => _owner.DetachGameAggroFacts(this, expectedStream, bridgeDeprovisioned);

    internal bool DetachCore(bool bridgeDeprovisioned, ulong? expectedStream)
    {
        lock (Gate)
        {
            if (expectedStream.HasValue && !MatchesStreamLocked(expectedStream.Value)) return false;
            if (!_attached) return false;
            if (!bridgeDeprovisioned || _capturing || _depth.Count != 0 || _outbox.Count != 0)
                throw new InvalidOperationException("Detach requires bridge deprovisioning and stopped quiescent source");
            Unit.ChangeGameAggroHandler(ref _owner.Events.OnDeath, _death, add: false);
            _owner.ReleaseGameAggroRelationships();
            _attached = false;
            return true;
        }
    }

    internal IDisposable BeginMutation()
    {
        lock (Gate)
        {
            var thread = Environment.CurrentManagedThreadId;
            if (_depth.TryGetValue(thread, out var depth)) _depth[thread] = depth + 1;
            else
            {
                _depth.Add(thread, 1);
            }
            return new Mutation(this, thread);
        }
    }

    private sealed class Mutation(GameAggroFactsSource source, int thread) : IDisposable
    {
        private GameAggroFactsSource? _source = source;
        public void Dispose()
        {
            var current = Interlocked.Exchange(ref _source, null);
            if (current == null) return;
            lock (current.Gate)
            {
                var remaining = current._depth[thread] - 1;
                if (remaining != 0) current._depth[thread] = remaining;
                else
                {
                    current._depth.Remove(thread);
                    // Finally records actual state even if a synchronous gameplay callback threw.
                    if (current._depth.Count == 0) current.Publish(baseline: false);
                }
            }
        }
    }

    private void ObserveDeath()
    {
        lock (Gate)
        {
            if (_dead) return;
            _dead = true;
            _owner.MarkGameAggroFactsTerminal();
            if (_depth.Count == 0) Publish(baseline: false);
        }
    }

    private void Publish(bool baseline)
    {
        _dead |= _owner.GameAggroFactsTerminal || _owner.IsDead || _owner.Hp <= 0;
        if (_dead) _owner.MarkGameAggroFactsTerminal();
        if (!_capturing || _unsynced || !_attached) return;
        if (_revision == long.MaxValue) { Unsync("world-revision-exhausted"); return; }
        if (_owner.ObjId != _ownerId) { Unsync("owner-identity-changed"); return; }
        var count = _owner.AggroTable.Count;
        if (count > _options.MaxRows) { Unsync("row-capacity"); return; }
        if (_outbox.Count == _options.OutboxCapacity) { Unsync("outbox-capacity"); return; }
        var rows = new List<GameAggroFactsRow>(count);
        foreach (var entry in _owner.AggroTable)
        {
            // Bypass writers are outside this protocol, but cannot force an unbounded
            // OrderBy/copy allocation between the Count guard and enumeration.
            if (rows.Count == _options.MaxRows) { Unsync("row-capacity"); return; }
            var source = entry.Value.Owner;
            if (source == null || source.ObjId != entry.Key) { Unsync("source-identity-changed"); return; }
            var value = entry.Value.GetComponents();
            rows.Add(new(source, source.ObjId, value.Damage, value.Heal, value.Direct));
        }
        rows.Sort(static (left, right) => left.SourceObjId.CompareTo(right.SourceObjId));
        ++_revision;
        _outbox.Enqueue(new(_owner, _ownerId, _stream, _revision, baseline, _dead, rows.AsReadOnly()));
    }
}

public partial class Unit
{
    private static readonly System.Runtime.CompilerServices.ConditionalWeakTable<Unit, object> GameAggroAuthorityGates = new();
    private GameAggroFactsSource? _gameAggroFacts;
    private int _gameAggroFactsTerminal;
    private Dictionary<Aggro, (EventHandler<OnHealedArgs> Heal, EventHandler<OnDeathArgs> Death)>? _gameAggroRelationships;
    private static readonly System.Runtime.CompilerServices.ConditionalWeakTable<Unit, object> GameAggroReverseGates = new();
    public GameAggroFactsSource? GameAggroFacts => Volatile.Read(ref _gameAggroFacts);
    internal bool GameAggroFactsTerminal => Volatile.Read(ref _gameAggroFactsTerminal) != 0;
    internal void MarkGameAggroFactsTerminal() => Volatile.Write(ref _gameAggroFactsTerminal, 1);

    // Attach/detach require caller-owned scheduler quiescence, not a concurrent gameplay hot swap.
    public GameAggroFactsSource AttachGameAggroFacts(GameAggroFactsOptions options)
    {
        ArgumentNullException.ThrowIfNull(options);
        if (this is not Npc) throw new InvalidOperationException("Game aggro facts owner must be an NPC");
        if (options.OutboxCapacity is < 1 or > 128 || options.MaxRows is < 1 or > 128)
            throw new ArgumentOutOfRangeException(nameof(options));
        lock (GameAggroAuthorityGates.GetOrCreateValue(this))
        {
            if (_gameAggroFacts != null) throw new InvalidOperationException("Game aggro facts already attached");
            WorldIntegration.ReserveGameAggroFactsAuthority();
            try
            {
                var source = new GameAggroFactsSource(this, options);
                Volatile.Write(ref _gameAggroFacts, source);
                return source;
            }
            catch { WorldIntegration.ReleaseGameAggroFactsAuthority(); throw; }
        }
    }

    internal void DetachGameAggroFacts(GameAggroFactsSource source, bool bridgeDeprovisioned)
        => DetachGameAggroFactsCore(source, null, bridgeDeprovisioned);

    internal bool DetachGameAggroFacts(GameAggroFactsSource source, ulong expectedStream, bool bridgeDeprovisioned)
        => DetachGameAggroFactsCore(source, expectedStream, bridgeDeprovisioned);

    private bool DetachGameAggroFactsCore(GameAggroFactsSource source, ulong? expectedStream, bool bridgeDeprovisioned)
    {
        lock (GameAggroAuthorityGates.GetOrCreateValue(this))
        {
            if (!ReferenceEquals(_gameAggroFacts, source)) return false;
            if (!source.DetachCore(bridgeDeprovisioned, expectedStream)) return false;
            Volatile.Write(ref _gameAggroFacts, null);
            WorldIntegration.ReleaseGameAggroFactsAuthority();
            return true;
        }
    }

    protected IDisposable? BeginGameAggroFactsMutation() => GameAggroFacts?.BeginMutation();
    private Aggro[] SnapshotGameAggroRows()
    {
        using (LockGameAggroFactsRows()) return AggroTable.Values.ToArray();
    }

    private bool IsCurrentGameAggroRelationship(Aggro row)
    {
        using (LockGameAggroFactsRows())
            return AggroTable.TryGetValue(row.Owner.ObjId, out var current) && ReferenceEquals(current, row);
    }

    private void SubscribeGameAggroRelationship(Aggro row, bool force = false)
    {
        if (!force && GameAggroFacts == null)
        {
            row.Owner.Events.OnHealed += OnAbuserHealed;
            row.Owner.Events.OnDeath += OnAbuserDied;
            return;
        }
        EventHandler<OnHealedArgs> heal = (sender, args) =>
        {
            if (!args.IgnoreHealAggro && IsCurrentGameAggroRelationship(row))
                AddUnitAggroObserved(AggroKind.Heal, args.Healer, args.HealAmount, row);
        };
        EventHandler<OnDeathArgs> death = (_, args) =>
        {
            if (ReferenceEquals(args.Victim, row.Owner)) ClearExpectedGameAggroRelationship(row);
        };
        (_gameAggroRelationships ??= new()).Add(row, (heal, death));
        ChangeGameAggroHandler(ref row.Owner.Events.OnHealed, heal, true);
        ChangeGameAggroHandler(ref row.Owner.Events.OnDeath, death, true);
    }

    private void UnsubscribeGameAggroRelationship(Aggro row, Unit legacySource)
    {
        if (_gameAggroRelationships != null && _gameAggroRelationships.Remove(row, out var handlers))
        {
            ChangeGameAggroHandler(ref row.Owner.Events.OnHealed, handlers.Heal, false);
            ChangeGameAggroHandler(ref row.Owner.Events.OnDeath, handlers.Death, false);
        }
        else
        {
            legacySource.Events.OnHealed -= OnAbuserHealed;
            legacySource.Events.OnDeath -= OnAbuserDied;
        }
    }

    internal void AdoptGameAggroRelationships()
    {
        foreach (var row in AggroTable.Values)
        {
            ChangeGameAggroHandler(ref row.Owner.Events.OnHealed, OnAbuserHealed, false);
            ChangeGameAggroHandler(ref row.Owner.Events.OnDeath, OnAbuserDied, false);
            SubscribeGameAggroRelationship(row, force: true);
        }
    }

    internal void ReleaseGameAggroRelationships()
    {
        if (_gameAggroRelationships == null) return;
        foreach (var entry in _gameAggroRelationships.ToArray())
        {
            UnsubscribeGameAggroRelationship(entry.Key, entry.Key.Owner);
            ChangeGameAggroHandler(ref entry.Key.Owner.Events.OnHealed, OnAbuserHealed, true);
            ChangeGameAggroHandler(ref entry.Key.Owner.Events.OnDeath, OnAbuserDied, true);
        }
    }

    private void ClearExpectedGameAggroRelationship(Aggro expected)
    {
        using var mutation = BeginGameAggroFactsMutation();
        using (LockGameAggroFactsRows())
        {
            if (!AggroTable.TryGetValue(expected.Owner.ObjId, out var current) || !ReferenceEquals(current, expected)) return;
            if (!AggroTable.TryRemove(expected.Owner.ObjId, out var removed)) return;
            UnsubscribeGameAggroRelationship(removed, removed.Owner);
        }
        RemoveGameAggroReverse(expected.Owner);
        (this as Npc)?.CheckIfEmptyAggroToReturn(expected.Owner);
    }

    private void AddGameAggroReverse(AAEmu.Game.Models.Game.Char.Character player)
    {
        lock (GameAggroReverseGates.GetOrCreateValue(player))
            if (!player.IsInAggroListOf.ContainsKey(ObjId)) player.IsInAggroListOf.Add(ObjId, this);
    }

    private void RemoveGameAggroReverse(Unit source)
    {
        if (source is not AAEmu.Game.Models.Game.Char.Character player) return;
        lock (GameAggroReverseGates.GetOrCreateValue(player))
            if (GameAggroFacts == null ||
                (player.IsInAggroListOf.TryGetValue(ObjId, out var owner) && ReferenceEquals(owner, this)))
                player.IsInAggroListOf.Remove(ObjId);
    }
    private IDisposable? LockGameAggroFactsRows()
    {
        var source = GameAggroFacts;
        return source == null ? null : new GameAggroRowsLock(source.Gate);
    }
    private sealed class GameAggroRowsLock : IDisposable
    {
        private readonly object _gate;
        internal GameAggroRowsLock(object gate) { _gate = gate; Monitor.Enter(gate); }
        public void Dispose() => Monitor.Exit(_gate);
    }

    internal static void ChangeGameAggroHandler<T>(ref EventHandler<T> field, EventHandler<T> handler,
        bool add, bool prepend = false) where T : EventArgs
    {
        EventHandler<T> before, after;
        do
        {
            before = Volatile.Read(ref field);
            after = (EventHandler<T>)(add
                ? (prepend ? Delegate.Combine(handler, before) : Delegate.Combine(before, handler))
                : Delegate.Remove(before, handler))!;
        } while (!ReferenceEquals(Interlocked.CompareExchange(ref field, after, before), before));
    }
}
