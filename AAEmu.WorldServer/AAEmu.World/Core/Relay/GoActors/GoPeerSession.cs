namespace AAEmu.World.Core.Relay.GoActors;

// A dedicated Go frontend must inject the exact endpoint and this transport.
// No ZoneSession/Primary/Joined/Loaded lookup is performed in this owner.
public interface IGoActorBatchTransport
{
    void SendBatch(byte[] encodedBatch);
    void Close();
}
public enum GoActorLeaseStatus { PendingBegin, Live, PendingUpdate, PendingRetire }
public enum GoReceiptDisposition { IgnoredStale, Accepted, Rejected }
public readonly record struct GoActorLeaseView(GoActorLeaseStatus Status, GoActorContext? Acknowledged, GoActorContext? Pending);

// This is the World-side receipt book, not a Go actor registry or native AI.
// One gate covers allocation, encoding, state transition and the void send call.
public sealed class GoPeerSession : IDisposable
{
    private sealed class Entry(GoActorLeaseStatus status, GoActorContext? acknowledged, GoActorContext pending)
    {
        public GoActorLeaseStatus Status = status;
        public GoActorContext? Acknowledged = acknowledged;
        public GoActorContext? Pending = pending;
    }
    private readonly object _gate = new();
    private readonly IGoActorBatchTransport _transport;
    private readonly Dictionary<uint, Entry> _actors = new();
    private readonly Dictionary<(uint Id, ulong Token), GoActorContext> _oldRetirements = new();
    private readonly int _capacity;
    private readonly ulong _epoch;
    private ulong _lastToken;
    private bool _ready, _closed;
    public GoActorEndpoint Endpoint { get; }
    public GoActorProfile Profile { get; }

    public GoPeerSession(GoActorEndpoint endpoint, ulong worldEpoch, int capacity, IGoActorBatchTransport transport, GoActorProfile profile = GoActorProfile.ActorV1)
    {
        ArgumentNullException.ThrowIfNull(transport);
        if (endpoint.ZoneId <= 0 || worldEpoch == 0 || worldEpoch > GoActorProtocolWire.MaxSequence || capacity is < 1 or > 10000)
            throw new GoActorProtocolException("session scope/epoch/capacity");
        if (!GoActorProfiles.Known(profile)) throw new GoActorProtocolException("unknown actor profile");
        Endpoint = endpoint; _epoch = worldEpoch; _capacity = capacity; _transport = transport; Profile = profile;
    }
    public ulong Epoch { get { lock (_gate) return _ready && !_closed ? _epoch : 0; } }
    public bool Closed { get { lock (_gate) return _closed; } }
    public int ActorCount { get { lock (_gate) return _actors.Count; } }
    public int OldRetirementCount { get { lock (_gate) return _oldRetirements.Count; } }

    public void AcceptHello(ReadOnlySpan<byte> body)
    {
        var hello = Profile switch
        {
            GoActorProfile.ActorV1 => GoActorProtocolWire.ReadHello(body),
            GoActorProfile.WorldDirectV2 => GoWorldDirectProtocolWire.ReadHello(body),
            GoActorProfile.WorldThreatFactsV3 => GoWorldThreatFactsProtocolWire.ReadHello(body),
            GoActorProfile.WorldActionsV5 => GoZoneActionProtocolWire.ReadHello(body),
            GoActorProfile.SceneV6 => GoSceneActionProtocolWire.ReadHello(body),
            _ => GoActorObservationProtocolWire.ReadHello(body)
        };
        lock (_gate)
        {
            if (_closed || _ready || hello.Kind != 1 || hello.Endpoint != Endpoint) throw new GoActorProtocolException("Hello wrong session/scope/phase");
            var ack = GoActorProtocolWire.Frame(GoActorProtocolWire.HelloOpcode,
                Profile switch
                {
                    GoActorProfile.ActorV1 => GoActorProtocolWire.EncodeHello(new(2, Endpoint, GoActorProtocolWire.RequiredFeatures, _epoch)),
                    GoActorProfile.WorldDirectV2 => GoWorldDirectProtocolWire.EncodeHello(new(2, Endpoint, GoWorldDirectProtocolWire.Features, _epoch)),
                    GoActorProfile.WorldThreatFactsV3 => GoWorldThreatFactsProtocolWire.EncodeHello(new(2, Endpoint, GoWorldThreatFactsProtocolWire.Features, _epoch)),
                    GoActorProfile.WorldActionsV5 => GoZoneActionProtocolWire.EncodeHello(new(2, Endpoint, GoZoneActionProtocolWire.Features, _epoch)),
                    GoActorProfile.SceneV6 => GoSceneActionProtocolWire.EncodeHello(new(2, Endpoint, GoSceneActionProtocolWire.Features, _epoch)),
                    _ => GoActorObservationProtocolWire.EncodeHello(new(2, Endpoint, GoActorObservationProtocolWire.Features, _epoch))
                });
            _ready = true; Send(ack);
        }
    }
    public bool TryGetActor(uint id, out GoActorLeaseView value)
    {
        lock (_gate)
        {
            if (_actors.TryGetValue(id, out var a)) { value = new(a.Status, a.Acknowledged, a.Pending); return true; }
            value = default; return false;
        }
    }
    internal GoActorContext Begin(GoActorKind kind, uint id, ReadOnlySpan<byte> snapshot, GoActorStatContext stats, bool replace)
    {
        lock (_gate)
        {
            Ready();
            if (snapshot.Length == 0 || snapshot.Length > GoActorProtocolWire.MaxBodyBytes) throw new GoActorProtocolException("snapshot byte budget");
            var ownedSnapshot = snapshot.ToArray();
            var token = NextToken();
            var begin = new GoActorContext(GoActorOperation.Begin, _epoch, token, 1, id, kind, GoActorDigest.Hash(ownedSnapshot), stats);
            GoActorProtocolWire.ValidateContext(begin);
            if (kind == GoActorKind.Player && (ownedSnapshot.Length < 3 || (uint)(ownedSnapshot[0] | ownedSnapshot[1] << 8 | ownedSnapshot[2] << 16) != id))
                throw new GoActorProtocolException("Player body/source ObjID mismatch");
            var exists = _actors.TryGetValue(id, out var old);
            if (replace != exists || (!exists && _actors.Count >= _capacity)) throw new GoActorProtocolException("Begin/Replace occupancy/capacity");
            GoActorContext? retirement = null;
            if (replace)
            {
                if (old!.Status == GoActorLeaseStatus.PendingRetire || _oldRetirements.Count >= _capacity) throw new GoActorProtocolException("Replace retirement capacity/phase");
                retirement = RetireContext(old);
            }
            var contextFrame = GoActorProtocolWire.Frame(GoActorProtocolWire.ContextOpcode, GoActorProtocolWire.EncodeContext(begin));
            var stateFrame = GoActorProtocolWire.Frame(kind == GoActorKind.Player ? (ushort)7 : (ushort)2, ownedSnapshot);
            var batch = retirement is { } r
                ? GoActorProtocolWire.Batch(GoActorProtocolWire.Frame(GoActorProtocolWire.ContextOpcode, GoActorProtocolWire.EncodeContext(r)), contextFrame, stateFrame)
                : GoActorProtocolWire.Batch(contextFrame, stateFrame);
            // All fallible validation/encoding precedes mutation. A send failure
            // invalidates the session; potentially sent tokens are never reused.
            _lastToken = token;
            if (retirement is { } pendingOld) _oldRetirements.Add((id, pendingOld.Token), pendingOld);
            _actors[id] = new(GoActorLeaseStatus.PendingBegin, null, begin);
            Send(batch); return begin;
        }
    }
    internal GoActorContext Update(GoActorKind kind, uint id, GoActorStatContext stats)
    {
        lock (_gate)
        {
            Ready();
            if (!_actors.TryGetValue(id, out var a) || a.Status != GoActorLeaseStatus.Live || a.Pending != null || a.Acknowledged is not { } old || old.ActorKind != kind)
                throw new GoActorProtocolException("Update requires acknowledged matching actor");
            var next = old with { Operation = GoActorOperation.Update, Revision = NextRevision(old.Revision, false), Stats = stats };
            var batch = GoActorProtocolWire.Frame(GoActorProtocolWire.ContextOpcode, GoActorProtocolWire.EncodeContext(next));
            a.Status = GoActorLeaseStatus.PendingUpdate; a.Pending = next; Send(batch); return next;
        }
    }
    internal GoActorContext Retire(GoActorKind kind, uint id)
    {
        lock (_gate)
        {
            Ready();
            if (!_actors.TryGetValue(id, out var a) || a.Status == GoActorLeaseStatus.PendingRetire) throw new GoActorProtocolException("Retire occupancy/phase");
            var next = RetireContext(a);
            if (next.ActorKind != kind) throw new GoActorProtocolException("Retire actor kind");
            var batch = GoActorProtocolWire.Frame(GoActorProtocolWire.ContextOpcode, GoActorProtocolWire.EncodeContext(next));
            a.Status = GoActorLeaseStatus.PendingRetire; a.Pending = next; a.Acknowledged = null;
            Send(batch); return next;
        }
    }
    public GoReceiptDisposition ApplyReceipt(ReadOnlySpan<byte> body)
    {
        var receipt = GoActorProtocolWire.ReadReceipt(body);
        lock (_gate)
        {
            Ready();
            if (receipt.Epoch != _epoch) return GoReceiptDisposition.IgnoredStale;
            if (_oldRetirements.TryGetValue((receipt.ObjId, receipt.Token), out var old) && Matches(receipt, old))
            {
                _oldRetirements.Remove((receipt.ObjId, receipt.Token));
                // An old retirement receipt can never remove/promote the new
                // actor with this same ObjID, including a rejected old receipt.
                return receipt.Status == GoActorReceiptStatus.Accepted ? GoReceiptDisposition.Accepted : GoReceiptDisposition.Rejected;
            }
            if (!_actors.TryGetValue(receipt.ObjId, out var a) || a.Pending is not { } pending || !Matches(receipt, pending)) return GoReceiptDisposition.IgnoredStale;
            if (receipt.Status == GoActorReceiptStatus.Rejected)
            {
                CloseCore(); return GoReceiptDisposition.Rejected;
            }
            if (pending.Operation == GoActorOperation.Retire) _actors.Remove(receipt.ObjId);
            else { a.Acknowledged = pending; a.Pending = null; a.Status = GoActorLeaseStatus.Live; }
            return GoReceiptDisposition.Accepted;
        }
    }
    private static bool Matches(GoActorReceipt r, GoActorContext c) => r.Operation == c.Operation && r.Epoch == c.Epoch && r.Token == c.Token && r.Revision == c.Revision && r.ObjId == c.ObjId && r.ActorKind == c.ActorKind && r.BodySha256 == c.BodySha256;
    private GoActorContext RetireContext(Entry a)
    {
        var old = a.Pending ?? a.Acknowledged ?? throw new GoActorProtocolException("missing actor context");
        var next = old with { Operation = GoActorOperation.Retire, Revision = NextRevision(old.Revision, true), Stats = default };
        GoActorProtocolWire.ValidateContext(next); return next;
    }
    private static ulong NextRevision(ulong old, bool retire)
    {
        var limit = retire ? GoActorProtocolWire.MaxSequence : GoActorProtocolWire.MaxSequence - 1;
        if (old >= limit) throw new GoActorProtocolException("revision exhausted");
        return old + 1;
    }
    private ulong NextToken()
    {
        if (_lastToken >= GoActorProtocolWire.MaxSequence) throw new GoActorProtocolException("token exhausted");
        return _lastToken + 1;
    }
    private void Ready() { if (_closed || !_ready) throw new GoActorProtocolException("Go Hello not ready/closed"); }
    private void Send(byte[] batch)
    {
        try { _transport.SendBatch(batch); }
        catch { CloseCore(); throw; }
    }
    private void CloseCore()
    {
        if (_closed) return;
        _closed = true; _ready = false; _actors.Clear(); _oldRetirements.Clear();
        try { _transport.Close(); } catch { /* State is invalidated even if transport cleanup fails. */ }
    }
    public void Dispose() { lock (_gate) CloseCore(); }
}
