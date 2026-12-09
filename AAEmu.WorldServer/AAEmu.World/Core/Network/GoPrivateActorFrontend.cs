using System.Buffers.Binary;
using System.Diagnostics;
using System.Net.Sockets;
using AAEmu.Commons.Network;
using AAEmu.Commons.Network.Core;
using AAEmu.World.Core.Relay.GoActors;

namespace AAEmu.World.Core.Network;

public sealed record GoPrivateActorOptions
{
    public int MaxConnections { get; init; } = 4;
    public int ActorCapacity { get; init; } = 32;
    public int LifetimeSendBytes { get; init; } = 1024 * 1024;
    // Explicit host opt-in. NetCoreServer has separate main/flush buffers;
    // its atomic limit covers main only, so cap each at half the queue budget.
    public bool PersistentSendQueue { get; init; }
    public const int PersistentBufferLimit = 512 * 1024;
    public const int PersistentPendingLimit = 2 * PersistentBufferLimit;
    public TimeSpan HelloTimeout { get; init; } = TimeSpan.FromSeconds(5);
    public TimeSpan ReceiptTimeout { get; init; } = TimeSpan.FromSeconds(5);
    public TimeSpan DeadlinePoll { get; init; } = TimeSpan.FromMilliseconds(50);
    public TimeSpan ActionTimeout { get; init; }
    internal void Validate()
    {
        if (MaxConnections is < 1 or > 128 || ActorCapacity is < 1 or > 10000 || LifetimeSendBytes is < 36 or > 16 * 1024 * 1024 ||
            HelloTimeout <= TimeSpan.Zero || HelloTimeout > TimeSpan.FromMinutes(1) || ReceiptTimeout <= TimeSpan.Zero || ReceiptTimeout > TimeSpan.FromMinutes(1) ||
            DeadlinePoll < TimeSpan.FromMilliseconds(5) || DeadlinePoll > TimeSpan.FromSeconds(1))
            throw new ArgumentOutOfRangeException(nameof(GoPrivateActorOptions));
    }
}
public readonly record struct GoPrivateFrontendSummary(int Connections, int PendingOperations, int FrameBufferBytes, bool Stopped);

// Separate private listener handler. It never calls ZoneProtocolHandler,
// ZoneSession, Units, PlayerEnterService or any World gameplay callback.
public sealed partial class GoPrivateActorFrontend : BaseProtocolHandler, IDisposable
{
    private readonly object _gate = new();
    private readonly Dictionary<ISession, Owner> _owners = new(ReferenceEqualityComparer.Instance);
    private readonly HashSet<ISession> _transportConnected = new(ReferenceEqualityComparer.Instance);
    private readonly HashSet<ISession> _transportKnown = new(ReferenceEqualityComparer.Instance);
    private readonly HashSet<ISession> _closeAfterConnected = new(ReferenceEqualityComparer.Instance);
    private readonly GoPrivateActorDirectory _directory;
    private readonly GoPrivateActorOptions _options;
    private readonly Func<ISession, byte[], bool>? _sendSeam;
    private readonly Timer _timer;
    private ulong _serial;
    private bool _stopped;
    public GoPrivateActorFrontend(GoPrivateActorDirectory directory, GoPrivateActorOptions? options = null)
        : this(directory, options ?? new(), null) { }
    // Linked-source probe seam only; the public path always uses concrete
    // Commons.Session.SendAsync and checks its bool. No test-only mutations.
    internal GoPrivateActorFrontend(GoPrivateActorDirectory directory, GoPrivateActorOptions options, Func<ISession, byte[], bool>? sendSeam)
    {
        ArgumentNullException.ThrowIfNull(directory); options.Validate();
        if (options.PersistentSendQueue && sendSeam != null)
            throw new ArgumentException("Persistent TX requires a real Session, without a send seam", nameof(sendSeam));
        if (GoActorProfiles.Actions(directory.Profile) ? options.ActionTimeout < TimeSpan.FromMilliseconds(1) || options.ActionTimeout > TimeSpan.FromHours(1) : options.ActionTimeout != TimeSpan.Zero)
            throw new ArgumentOutOfRangeException(nameof(options.ActionTimeout), "H5 requires bounded ActionTimeout; other profiles require zero");
        _directory = directory; _options = options; _sendSeam = sendSeam;
        _timer = new Timer(_ => CheckDeadlines(), null, options.DeadlinePoll, options.DeadlinePoll);
    }
    public GoPrivateFrontendSummary Summary
    {
        get
        {
            Owner[] owners; bool stopped;
            lock (_gate) { owners = _owners.Values.ToArray(); stopped = _stopped; }
            return new(owners.Length, owners.Sum(o => o.PendingCount), owners.Sum(o => o.FrameBufferBytes), stopped);
        }
    }
    public override void OnConnect(ISession session)
    {
        ArgumentNullException.ThrowIfNull(session);
        Owner? owner = null, duplicate = null;
        lock (_gate)
        {
            if (!_stopped && session is Session) _transportKnown.Add(session);
            if (_owners.TryGetValue(session, out duplicate)) { }
            else if (!_stopped && _owners.Count < _options.MaxConnections && _serial < GoActorProtocolWire.MaxSequence &&
                (session is Session || _sendSeam != null) &&
                (!_options.PersistentSendQueue || session is Session { Socket: not null }))
            {
                owner = new Owner(this, session, ++_serial); _owners.Add(session, owner);
            }
        }
        if (duplicate != null) duplicate.Close("duplicate OnConnect");
        else if (owner == null) CloseSocket(session);
    }
    public override void OnReceive(ISession session, byte[] buf, int offset, int bytes)
    {
        Owner? owner; lock (_gate) _owners.TryGetValue(session, out owner);
        if (owner == null) { CloseSocket(session); return; }
        if (buf == null || offset < 0 || bytes < 0 || offset > buf.Length || bytes > buf.Length - offset) { owner.Close("receive range"); return; }
        owner.Receive(buf, offset, bytes);
    }
    public override void OnDisconnect(ISession session)
    {
        Owner? owner; lock (_gate) { _owners.TryGetValue(session, out owner); _transportKnown.Remove(session); _transportConnected.Remove(session); _closeAfterConnected.Remove(session); }
        owner?.Disconnected();
    }
    // Called only after Commons.Server.OnConnected has finished touching its
    // socket. OnConnect/OnReceive may run earlier in NetCoreServer.Connect.
    internal void TransportConnected(Session session)
    {
        bool close;
        lock (_gate)
        {
            close = !_transportKnown.Contains(session) || _closeAfterConnected.Remove(session) || _stopped || !_owners.ContainsKey(session);
            if (close) { _transportKnown.Remove(session); _closeAfterConnected.Remove(session); }
            if (!close && session.IsConnected) _transportConnected.Add(session);
        }
        if (close) QueueSocketClose(session);
    }
    private void Remove(ISession session, Owner owner)
    {
        lock (_gate) if (_owners.TryGetValue(session, out var current) && ReferenceEquals(current, owner)) _owners.Remove(session);
    }
    private void CheckDeadlines()
    {
        Owner[] owners;
        lock (_gate) { if (_stopped) return; owners = _owners.Values.ToArray(); }
        var now = Stopwatch.GetTimestamp(); foreach (var owner in owners) owner.CheckDeadline(now);
    }
    public void Stop()
    {
        Owner[] owners;
        lock (_gate)
        {
            if (_stopped) return;
            // Set before taking the snapshot: a late OnConnect cannot escape it.
            _stopped = true; owners = _owners.Values.ToArray(); _closeAfterConnected.Clear(); _transportKnown.Clear();
        }
        _timer.Dispose(); _directory.Stop();
        foreach (var owner in owners) owner.Close("private frontend stopped");
    }
    public void Dispose() => Stop();
    private void CloseSocket(ISession session)
    {
        if (session is Session)
        {
            bool early;
            lock (_gate)
            {
                early = _transportKnown.Contains(session) && !_transportConnected.Contains(session);
                if (early && !_stopped) _closeAfterConnected.Add(session);
                if (!early) _transportKnown.Remove(session);
                _transportConnected.Remove(session);
            }
            if (early)
            {
                // Shutdown produces EOF even if Stop prevents OnConnected.
                // It leaves the socket object valid for Commons' endpoint log;
                // only the framework owns disposal during Connect callbacks.
                try { session.Socket.Shutdown(SocketShutdown.Both); } catch { }
                return;
            }
        }
        QueueSocketClose(session);
    }
    private static void QueueSocketClose(ISession session)
    {
        // Do not wait for a callback while Peer/Owner gates may be held.
        // OnConnecting can reject before Disconnect sees IsConnected; disposing
        // this exact socket also closes that early-rejection path.
        ThreadPool.QueueUserWorkItem(_ =>
        {
            try { session.Close(); } catch { }
            try { session.Socket?.Shutdown(SocketShutdown.Both); } catch { }
            if (session is not Session) try { session.Socket?.Dispose(); } catch { }
        });
    }

    private sealed partial class Owner : IGoPrivateActorOwner, IGoActorBatchTransport
    {
        private readonly GoPrivateActorFrontend _front;
        private readonly ISession _session;
        private readonly ulong _serial;
        private readonly object _gate = new();
        private byte[] _frame = new byte[84];
        private int _used, _target = 2, _sent;
        private readonly long _created = Stopwatch.GetTimestamp();
        private readonly Dictionary<Key, Pending> _pending = [];
        private readonly Queue<GoActorReceipt> _deferred = new();
        private GoPrivateAssignment _ticket;
        private GoPeerSession? _peer;
        private GoActorLeaseBridge? _bridge;
        private bool _ready, _closed, _producerInFlight;
        private int _socketCloseQueued;
        private int _runDepth;
        private List<Action> _completions = [];
        private readonly record struct Key(GoActorOperation Operation, ulong Epoch, ulong Token, ulong Revision, uint Id, GoActorKind Kind, GoActorDigest Digest)
        {
            public static Key Of(GoActorContext c) => new(c.Operation, c.Epoch, c.Token, c.Revision, c.ObjId, c.ActorKind, c.BodySha256);
            public static Key Of(GoActorReceipt r) => new(r.Operation, r.Epoch, r.Token, r.Revision, r.ObjId, r.ActorKind, r.BodySha256);
        }
        private sealed class Pending(GoActorContext context)
        {
            public readonly GoActorContext Context = context;
            public readonly long Started = Stopwatch.GetTimestamp();
            public readonly TaskCompletionSource<GoPrivateActorCompletion> Waiter = new(TaskCreationOptions.RunContinuationsAsynchronously);
            public GoPrivateActorOperation Operation => new(Context, Waiter.Task);
        }
        public Owner(GoPrivateActorFrontend frontend, ISession session, ulong serial)
        {
            _front = frontend; _session = session; _serial = serial;
            if (frontend._options.PersistentSendQueue)
                ((Session)session).OptionSendBufferLimit = GoPrivateActorOptions.PersistentBufferLimit;
            InitializeDirect();
        }
        public int PendingCount { get { lock (_gate) return _pending.Count + (_directPending == null ? 0 : 1) + (_factsPending == null ? 0 : 1) + (_observationPending == null ? 0 : 1) + (_actionPending == null ? 0 : 1); } }
        public int FrameBufferBytes { get { lock (_gate) return _frame.Length; } }
        private T Run<T>(Func<List<Action>, T> work)
        {
            List<Action>? outside = null;
            try
            {
                lock (_gate)
                {
                    _runDepth++;
                    try { return work(_completions); }
                    finally
                    {
                        if (--_runDepth == 0) { outside = _completions; _completions = []; }
                    }
                }
            }
            finally { if (outside != null) foreach (var complete in outside) complete(); }
        }
        public void Receive(byte[] source, int offset, int bytes)
        {
            Run(actions =>
            {
                if (_closed) return false;
                try
                {
                    while (bytes > 0 && !_closed)
                    {
                        var n = Math.Min(bytes, _target - _used); source.AsSpan(offset, n).CopyTo(_frame.AsSpan(_used));
                        _used += n; offset += n; bytes -= n;
                        if (_used != _target) continue;
                        if (_target == 2)
                        {
                            var length = BinaryPrimitives.ReadUInt16LittleEndian(_frame);
                            if (_peer == null ? length != 34 : length != 82 && !(_ticket.Profile == GoActorProfile.WorldDirectV2 && length == 290) &&
                                !(GoActorProfiles.WorldFacts(_ticket.Profile) && length == GoWorldThreatFactsProtocolWire.AckBytes + 2) &&
                                !(GoActorProfiles.Actions(_ticket.Profile) && length == GoZoneActionProtocolWire.RequestBytes + 2) &&
                                !(_ticket.Profile == GoActorProfile.SceneV6 && length == GoActorAimProtocolWireLab.RequestBytes + 2)) throw new GoActorProtocolException("private exact frame length");
                            _target = 4; continue;
                        }
                        if (_target == 4)
                        {
                            var opcode = BinaryPrimitives.ReadUInt16LittleEndian(_frame.AsSpan(2));
                            var length = BinaryPrimitives.ReadUInt16LittleEndian(_frame);
                            var allowed = _peer == null ? opcode == GoActorProtocolWire.HelloOpcode : length == 82 ? opcode == GoActorProtocolWire.ReceiptOpcode :
                                _ticket.Profile == GoActorProfile.WorldDirectV2 ? opcode == GoWorldDirectProtocolWire.ResultOpcode :
                                length == GoActorAimProtocolWireLab.RequestBytes + 2 ? _ticket.Profile == GoActorProfile.SceneV6 && (opcode == GoActorAimProtocolWireLab.RequestOpcode || opcode == GoActorLevelProtocolWireLab.RequestOpcode) :
                                length == GoZoneActionProtocolWire.RequestBytes + 2 ? GoActorProfiles.Actions(_ticket.Profile) && opcode == GoZoneActionProtocolWire.RequestOpcode :
                                // H3, H4 and mobility ACK bodies are all 144 bytes.
                                opcode == GoWorldThreatFactsProtocolWire.AckOpcode || (GoActorProfiles.WorldState(_ticket.Profile) && opcode == GoActorObservationProtocolWire.AckOpcode) ||
                                (_ticket.Profile == GoActorProfile.SceneV6 && opcode == GoNpcMobilityProtocolWire.Opcode);
                            if (!allowed) throw new GoActorProtocolException("private opcode/phase");
                            _target = BinaryPrimitives.ReadUInt16LittleEndian(_frame) + 2; continue;
                        }
                        var bodyLength = _target - 4;
                        var receivedOpcode = BinaryPrimitives.ReadUInt16LittleEndian(_frame.AsSpan(2));
                        // Reset framing before a transport seam could reenter.
                        _used = 0; _target = 2;
                        if (_peer == null) Hello(_frame.AsSpan(4, bodyLength), actions);
                        else if (receivedOpcode == GoActorAimProtocolWireLab.RequestOpcode) AimReadRequest(_frame.AsSpan(4, bodyLength), actions);
                        else if (receivedOpcode == GoActorLevelProtocolWireLab.RequestOpcode) LevelReadRequest(_frame.AsSpan(4, bodyLength), actions);
                        else if (receivedOpcode == GoZoneActionProtocolWire.RequestOpcode) ActionRequest(_frame.AsSpan(4, bodyLength), actions);
                        else if (receivedOpcode == GoNpcMobilityProtocolWire.Opcode) MobilityAck(_frame.AsSpan(4, bodyLength), actions);
                        else if (bodyLength == GoWorldDirectProtocolWire.ResultBytes) DirectResult(_frame.AsSpan(4, bodyLength), actions);
                        else if (receivedOpcode == GoActorObservationProtocolWire.AckOpcode) ObservationAck(_frame.AsSpan(4, bodyLength), actions);
                        else if (receivedOpcode == GoWorldThreatFactsProtocolWire.AckOpcode) WorldFactsAck(_frame.AsSpan(4, bodyLength), actions);
                        else
                        {
                            var r = GoActorProtocolWire.ReadReceipt(_frame.AsSpan(4, bodyLength));
                            if (_producerInFlight)
                            {
                                if (_deferred.Count >= 2 * _front._options.ActorCapacity + 8) throw new GoActorProtocolException("deferred receipt budget");
                                _deferred.Enqueue(r);
                            }
                            else Receipt(r, actions);
                        }
                    }
                }
                catch (Exception e) { CloseLocked("private receive: " + e.Message, actions); }
                return true;
            });
        }
        private void Hello(ReadOnlySpan<byte> body, List<Action> actions)
        {
            if (Expired(_created, _front._options.HelloTimeout)) throw new GoPrivateActorClosedException("Hello deadline");
            var profile = _front._directory.Profile;
            var request = profile switch
            {
                GoActorProfile.ActorV1 => GoActorProtocolWire.ReadHello(body),
                GoActorProfile.WorldDirectV2 => GoWorldDirectProtocolWire.ReadHello(body),
                GoActorProfile.WorldThreatFactsV3 => GoWorldThreatFactsProtocolWire.ReadHello(body),
                GoActorProfile.WorldActionsV5 => GoZoneActionProtocolWire.ReadHello(body),
                GoActorProfile.SceneV6 => GoSceneActionProtocolWire.ReadHello(body),
                _ => GoActorObservationProtocolWire.ReadHello(body)
            };
            if (request.Kind != 1) throw new GoActorProtocolException("client Hello required");
            _ticket = _front._directory.Bind(this, _serial, request.Endpoint);
            _peer = new GoPeerSession(request.Endpoint, _ticket.Epoch, _front._options.ActorCapacity, this, profile);
            _bridge = new GoActorLeaseBridge(_peer, request.Endpoint);
            _producerInFlight = true;
            try { _peer.AcceptHello(body); }
            finally { _producerInFlight = false; }
            if (_closed || _peer.Closed) throw new GoPrivateActorClosedException("Hello send failed");
            if (profile == GoActorProfile.WorldDirectV2) _frame = new byte[292];
            else if (profile == GoActorProfile.SceneV6) _frame = new byte[GoActorAimProtocolWireLab.RequestBytes + 4];
            else if (GoActorProfiles.Actions(profile)) _frame = new byte[GoZoneActionProtocolWire.RequestBytes + 4];
            else if (GoActorProfiles.WorldFacts(profile)) _frame = new byte[GoWorldThreatFactsProtocolWire.AckBytes + 4];
            _ready = true; actions.Add(_front._directory.MarkReady(this, _ticket)); Drain(actions);
        }
        private void Require(GoPrivateAssignment ticket)
        {
            if (_closed || !_ready || _peer == null || _peer.Closed || _ticket != ticket || !_front._directory.IsCurrent(this, ticket)) throw new GoPrivateActorClosedException("owner assignment not ready/current");
            if (_producerInFlight) throw new GoActorProtocolException("reentrant producer command");
        }
        private Pending Add(GoActorContext context)
        {
            var p = new Pending(context); _pending.Add(Key.Of(context), p); return p;
        }
        private void Supersede(uint id, List<Action> actions)
        {
            foreach (var pair in _pending.Where(p => p.Key.Id == id && p.Key.Operation != GoActorOperation.Retire).ToArray())
            {
                _pending.Remove(pair.Key); var p = pair.Value; actions.Add(() => p.Waiter.TrySetException(new GoPrivateActorSupersededException()));
            }
        }
        private void RestoreOrClose(uint id, Exception failure, List<Action> actions)
        {
            if (_peer == null || _peer.Closed || _closed) { CloseLocked("private send: " + failure.Message, actions); return; }
            if (_peer.TryGetActor(id, out var a) && a.Status == GoActorLeaseStatus.Live && a.Acknowledged is { } old)
                _front._directory.Publish(this, _ticket, old, out _);
        }
        private void Drain(List<Action> actions)
        {
            while (!_closed && !_producerInFlight && _deferred.Count > 0) Receipt(_deferred.Dequeue(), actions);
        }
        public GoPrivateActorOperation Begin(GoPrivateAssignment ticket, GoActorKind kind, uint id, byte[] body, float outgoing, float incoming) => Run(actions =>
        {
            Require(ticket); _producerInFlight = true;
            try
            {
                var c = _bridge!.Begin(kind, id, body, outgoing, incoming);
                if (_closed || _peer!.Closed) throw new GoPrivateActorClosedException("Begin send closed");
                var p = Add(c); _producerInFlight = false; Drain(actions); return p.Operation;
            }
            catch (Exception e) { _producerInFlight = false; RestoreOrClose(id, e, actions); throw; }
        });
        public GoPrivateActorReplacement Replace(GoPrivateAssignment ticket, GoActorKind kind, uint id, byte[] body, float outgoing, float incoming) => Run(actions =>
        {
            Require(ticket);
            if (!_peer!.TryGetActor(id, out var old) || (old.Pending ?? old.Acknowledged) is not { } prior) throw new GoActorProtocolException("Replace actor missing");
            _front._directory.Withdraw(this, ticket, id); _producerInFlight = true;
            try
            {
                var c = _bridge!.Replace(kind, id, body, outgoing, incoming);
                if (_closed || _peer.Closed) throw new GoPrivateActorClosedException("Replace send closed");
                var retirement = prior with { Operation = GoActorOperation.Retire, Revision = checked(prior.Revision + 1), Stats = default };
                Supersede(id, actions); var p = Add(c); var r = Add(retirement);
                _producerInFlight = false; Drain(actions); return new GoPrivateActorReplacement(p.Operation, r.Operation);
            }
            catch (Exception e) { _producerInFlight = false; RestoreOrClose(id, e, actions); throw; }
        });
        public GoPrivateActorOperation Update(GoPrivateAssignment ticket, GoActorKind kind, uint id, float outgoing, float incoming) => Run(actions =>
        {
            Require(ticket); _front._directory.Withdraw(this, ticket, id); _producerInFlight = true;
            try
            {
                var c = _bridge!.Update(kind, id, outgoing, incoming);
                if (_closed || _peer!.Closed) throw new GoPrivateActorClosedException("Update send closed");
                var p = Add(c); _producerInFlight = false; Drain(actions); return p.Operation;
            }
            catch (Exception e) { _producerInFlight = false; RestoreOrClose(id, e, actions); throw; }
        });
        public GoPrivateActorOperation Retire(GoPrivateAssignment ticket, GoActorKind kind, uint id) => Run(actions =>
        {
            Require(ticket); _front._directory.Withdraw(this, ticket, id); _producerInFlight = true;
            try
            {
                var c = _bridge!.Retire(kind, id);
                if (_closed || _peer!.Closed) throw new GoPrivateActorClosedException("Retire send closed");
                Supersede(id, actions); var p = Add(c); _producerInFlight = false; Drain(actions); return p.Operation;
            }
            catch (Exception e) { _producerInFlight = false; RestoreOrClose(id, e, actions); throw; }
        });
        private void Receipt(GoActorReceipt receipt, List<Action> actions)
        {
            var key = Key.Of(receipt);
            if (HoldV2Begin(receipt)) return;
            if (_pending.TryGetValue(key, out var overdue) && Expired(overdue.Started, _front._options.ReceiptTimeout))
            {
                if (_peer!.TryGetActor(key.Id, out var currentActor) && currentActor.Pending is { } current && Key.Of(current) == key)
                { CloseLocked("current receipt deadline", actions); return; }
                _pending.Remove(key);
                actions.Add(() => overdue.Waiter.TrySetException(new TimeoutException("old retirement receipt deadline")));
            }
            var disposition = _peer!.ApplyReceipt(GoActorProtocolWire.EncodeReceipt(receipt));
            if (_peer.Closed) { CloseLocked("current operation rejected", actions); return; }
            if (disposition == GoReceiptDisposition.IgnoredStale || !_pending.TryGetValue(key, out var pending)) return;
            if (disposition == GoReceiptDisposition.Rejected)
            {
                if (_ticket.Profile != GoActorProfile.ActorV1) { CloseLocked("profile retirement rejected", actions); return; }
                _pending.Remove(key);
                actions.Add(() => pending.Waiter.TrySetException(new GoActorProtocolException("old retirement rejected"))); return;
            }
            if (receipt.Operation == GoActorOperation.Retire)
            {
                DirectActorAcknowledged(pending.Context);
                _front._directory.Withdraw(this, _ticket, receipt.ObjId, receipt.Token);
                _pending.Remove(key);
                var result = new GoPrivateActorCompletion(pending.Context, null, true);
                actions.Add(() => pending.Waiter.TrySetResult(result)); ReleaseV2Begin(receipt.ObjId, actions); return;
            }
            // Accepted can be an old retirement. Publish only the current exact
            // acknowledged Live context, never the disposition alone.
            if (!_peer.TryGetActor(receipt.ObjId, out var actor) || actor.Status != GoActorLeaseStatus.Live || actor.Acknowledged is not { } ack || Key.Of(ack) != key)
                throw new GoActorProtocolException("receipt/current acknowledged context disagreement");
            GoPrivateLiveLease? live = null;
            if (!Withdrawing(ack))
            {
                if (!_front._directory.Publish(this, _ticket, ack, out var published)) { CloseLocked("assignment revoked before publication", actions); return; }
                live = published;
            }
            else if (!_front._directory.IsCurrent(this, _ticket)) { CloseLocked("assignment revoked before acknowledgement", actions); return; }
            DirectActorAcknowledged(ack);
            _pending.Remove(key);
            var completion = new GoPrivateActorCompletion(ack, live, false);
            actions.Add(() => pending.Waiter.TrySetResult(completion));
        }
        public void CheckDeadline(long now) => Run(actions =>
        {
            if (_closed) return false;
            if (AimReadDeadline(now, actions) || LevelReadDeadline(now, actions)) return true;
            if (ActionDeadline(now, actions)) return true;
            if (WorldFactsDeadline(now, actions)) return true;
            if (ObservationDeadline(now, actions)) return true;
            if (MobilityDeadline(now, actions)) return true;
            if (DirectDeadline(now, actions)) return true;
            if (!_ready && (double)(now - _created) / Stopwatch.Frequency >= _front._options.HelloTimeout.TotalSeconds)
            { CloseLocked("Hello deadline", actions); return true; }
            foreach (var pair in _pending.ToArray())
            {
                if ((double)(now - pair.Value.Started) / Stopwatch.Frequency < _front._options.ReceiptTimeout.TotalSeconds) continue;
                if (_peer!.TryGetActor(pair.Key.Id, out var actor) && actor.Pending is { } current && Key.Of(current) == pair.Key)
                { CloseLocked("current receipt deadline", actions); return true; }
                // A superseded retirement timeout does not close/delete a new
                // token. Peer retains its bounded old book until an actual ACK.
                _pending.Remove(pair.Key); var old = pair.Value;
                actions.Add(() => old.Waiter.TrySetException(new TimeoutException("old retirement receipt deadline")));
            }
            return true;
        });
        private static bool Expired(long started, TimeSpan timeout) =>
            (double)(Stopwatch.GetTimestamp() - started) / Stopwatch.Frequency >= timeout.TotalSeconds;
        public void Close(string reason) => Run(actions => { CloseLocked(reason, actions); return true; });
        public void Disconnected() => Run(actions =>
        {
            Interlocked.Exchange(ref _socketCloseQueued, 1);
            CloseLocked("TCP disconnected", actions); return true;
        });
        private void CloseLocked(string reason, List<Action> actions)
        {
            if (_closed) return;
            _closed = true; _ready = false; _used = 0; _target = 2; _deferred.Clear();
            CloseDirect(reason, actions);
            CloseWorldFacts(reason, actions);
            CloseObservations(reason, actions);
            CloseMobility(reason, actions);
            CloseActions();
            CloseAimRead(); CloseLevelRead();
            if (_ticket != default && _front._directory.Revoke(this, _ticket) is { } ready) actions.Add(ready);
            foreach (var p in _pending.Values) actions.Add(() => p.Waiter.TrySetException(new GoPrivateActorClosedException(reason)));
            _pending.Clear(); _front.Remove(_session, this); _peer?.Dispose(); QueueSocketClose();
        }
        public void SendBatch(byte[] batch)
        {
            if (_front._options.PersistentSendQueue)
            {
                if (_closed || _front._sendSeam != null || _session is not Session session ||
                    session.OptionSendBufferLimit != GoPrivateActorOptions.PersistentBufferLimit ||
                    batch.Length > GoPrivateActorOptions.PersistentBufferLimit)
                    throw new IOException("private persistent TX buffer budget/closed");
                // These are separate, non-atomic snapshots; conservative refusal
                // is permitted. They are NOT the proof of the hard queue bound.
                // NetCoreServer.SendAsync checks main+batch under _sendLock;
                // flush only receives a bounded main buffer under that same
                // lock. Hence main/flush each <=512KiB, combined logical queued
                // bytes <=1MiB, irrespective of lifetime traffic. This excludes
                // socket/kernel buffers, batch callers and total process RSS.
                var pending = session.BytesPending;
                var sending = session.BytesSending;
                const long limit = GoPrivateActorOptions.PersistentPendingLimit;
                if (pending < 0 || sending < 0 || pending > limit || sending > limit - pending ||
                    batch.Length > limit - pending - sending)
                    throw new IOException("private persistent TX pending queue budget");
            }
            else
            {
                if (_closed || batch.Length > _front._options.LifetimeSendBytes - _sent) throw new IOException("private lifetime TX budget/closed");
                _sent += batch.Length;
            }
            var sent = _front._sendSeam != null ? _front._sendSeam(_session, batch) : ((Session)_session).SendAsync(batch);
            if (!sent) throw new IOException("Session.SendAsync returned false");
        }
        void IGoActorBatchTransport.Close() => QueueSocketClose();
        private void QueueSocketClose()
        {
            if (Interlocked.Exchange(ref _socketCloseQueued, 1) == 0) _front.CloseSocket(_session);
        }
    }
}
