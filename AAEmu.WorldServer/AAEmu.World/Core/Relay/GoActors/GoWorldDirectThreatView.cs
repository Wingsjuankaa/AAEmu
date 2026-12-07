namespace AAEmu.World.Core.Relay.GoActors;

// A life handle deliberately omits context revision: the SAME life may receive
// fresh stats. It never permits replacing the token/SHA/assignment implicitly.
public readonly record struct GoWorldDirectLifeHandle(GoPrivateAssignment Assignment, uint ObjId, GoActorKind Kind, ulong Token, GoActorDigest SnapshotSha256)
{
    public static GoWorldDirectLifeHandle From(GoPrivateLiveLease lease) => new(lease.Assignment, lease.ObjId, lease.Kind, lease.Token, lease.SnapshotSha256);
}
public readonly record struct GoWorldDirectStatsSample(GoActorStatContext Owner, GoActorStatContext Source);
public readonly record struct GoWorldDirectViewRow(GoWorldDirectLifeHandle Owner, GoWorldDirectLifeHandle Source, ulong TableRevision, GoWorldDirectComponents Components);

// Called only under the owning frontend gate. It contains detached values,
// no Units, callbacks, HP, quest/loot, event subscriptions or target selection.
internal sealed class GoWorldDirectThreatView
{
    private sealed class Table { public ulong Revision; public readonly Dictionary<GoWorldDirectLifeHandle, int> Rows = []; }
    private readonly Dictionary<GoWorldDirectLifeHandle, Table> _tables = [];
    private readonly Dictionary<GoWorldDirectLifeHandle, HashSet<GoWorldDirectLifeHandle>> _reverse = [];
    private int _relations;
    public int Relations => _relations;
    public int Owners => _tables.Count;
    public (ulong Revision, bool Present, GoWorldDirectComponents Components) Before(GoWorldDirectLifeHandle owner, GoWorldDirectLifeHandle source)
    {
        if (!_tables.TryGetValue(owner, out var t)) return default;
        return t.Rows.TryGetValue(source, out var value) ? (t.Revision, true, GoWorldDirectComponents.DirectOnly(value)) : (t.Revision, false, default);
    }
    public void Commit(GoWorldDirectLifeHandle owner, GoWorldDirectLifeHandle source, GoWorldDirectResult result, int capacity)
    {
        var before = Before(owner, source);
        if (before.Revision != result.OldRevision || before.Components != result.Before || result.Created == before.Present)
            throw new GoActorProtocolException("Direct quiet view before/Created agreement");
        if (!before.Present && (_relations >= 4096 || (_tables.TryGetValue(owner, out var existing) && existing.Rows.Count >= 128)))
            throw new GoActorProtocolException("Direct quiet view bounded rows");
        if (!_tables.TryGetValue(owner, out var t))
        {
            if (_tables.Count >= capacity) throw new GoActorProtocolException("Direct quiet view owners capacity");
            _tables.Add(owner, t = new());
        }
        if (!before.Present)
        {
            if (!_reverse.TryGetValue(source, out var owners)) _reverse.Add(source, owners = []);
            owners.Add(owner); _relations++;
        }
        t.Rows[source] = result.After.Direct; t.Revision = result.NewRevision;
    }
    public HashSet<GoWorldDirectLifeHandle> RemoveLife(GoWorldDirectLifeHandle life)
    {
        var affected = _reverse.TryGetValue(life, out var referring) ? referring.ToArray() : [];
        // All fallible revision checks precede mutation.
        if (_tables.TryGetValue(life, out var retiring) && retiring.Revision >= GoActorProtocolWire.MaxSequence) throw new GoActorProtocolException("Direct retiring owner revision exhausted");
        foreach (var owner in affected)
            if (owner != life && _tables[owner].Revision >= GoActorProtocolWire.MaxSequence) throw new GoActorProtocolException("Direct purge revision exhausted");
        if (_tables.Remove(life, out var owned))
        {
            foreach (var source in owned.Rows.Keys)
            {
                _relations--; var owners = _reverse[source]; owners.Remove(life); if (owners.Count == 0) _reverse.Remove(source);
            }
        }
        var changed = new HashSet<GoWorldDirectLifeHandle> { life };
        foreach (var owner in affected)
        {
            if (owner == life) continue;
            var t = _tables[owner];
            if (t.Rows.Remove(life)) { _relations--; t.Revision++; changed.Add(owner); }
        }
        _reverse.Remove(life); return changed;
    }
    public bool TryGet(GoWorldDirectLifeHandle owner, GoWorldDirectLifeHandle source, out GoWorldDirectViewRow row)
    {
        var before = Before(owner, source);
        if (before.Present) { row = new(owner, source, before.Revision, before.Components); return true; }
        row = default; return false;
    }
    public void Clear() { _tables.Clear(); _reverse.Clear(); _relations = 0; }
}
