using System.Diagnostics;
using AAEmu.World.Core.Relay.GoActors;

namespace AAEmu.World.Core.Network;

public sealed partial class GoPrivateActorFrontend
{
    private sealed partial class Owner : IGoWorldDirectOwner
    {
        private readonly object _queueGate = new();
        private readonly Queue<IQueued> _queue = new();
        private IQueued? _active;
        private bool _queueRunning, _queueClosed;
        private CancellationTokenSource? _directCancellation;
        private GoWorldDirectThreatView? _threat;
        private ulong _directSequence;
        private DirectPending? _directPending;
        private (GoWorldDirectCommand Command, GoActorDigest ResultHash)? _lastDirect;
        private GoActorReceipt? _heldBegin;
        private readonly HashSet<GoWorldDirectLifeHandle> _withdrawing = [];
        private (GoWorldDirectLifeHandle Owner, GoWorldDirectLifeHandle Source, TaskCompletionSource<bool> Wake)? _captureWait;
        private interface IQueued { Task Execute(); void Fail(Exception e); }
        private sealed class Queued<T>(Func<Task<T>> action) : IQueued
        {
            public readonly TaskCompletionSource<T> Completion = new(TaskCreationOptions.RunContinuationsAsynchronously);
            public async Task Execute()
            {
                if (Completion.Task.IsCompleted) return;
                try { Completion.TrySetResult(await action().ConfigureAwait(false)); }
                catch (Exception e) { Completion.TrySetException(e); }
            }
            public void Fail(Exception e) => Completion.TrySetException(e);
        }
        private sealed class DirectPending(GoWorldDirectCommand command, GoActorDigest request)
        {
            public readonly GoWorldDirectCommand Command = command;
            public readonly GoActorDigest RequestHash = request;
            public readonly long Started = Stopwatch.GetTimestamp();
            public readonly TaskCompletionSource<GoWorldDirectResult> Completion = new(TaskCreationOptions.RunContinuationsAsynchronously);
        }
        private void InitializeDirect()
        {
            if (_front._directory.Profile == GoActorProfile.WorldDirectV2) { _threat = new(); _directCancellation = new(); }
            else if (_front._directory.Profile is GoActorProfile.WorldThreatFactsV3 or GoActorProfile.WorldStateV4) _directCancellation = new();
        }
        private Task<T> Enqueue<T>(Func<Task<T>> action)
        {
            var work = new Queued<T>(action); bool start;
            lock (_queueGate)
            {
                if (_queueClosed || _directCancellation == null) return Task.FromException<T>(new GoPrivateActorClosedException("profile queue closed/unavailable"));
                if (_queue.Count >= 16) return Task.FromException<T>(new GoActorProtocolException("V2 pending submission queue full"));
                _queue.Enqueue(work); start = !_queueRunning; _queueRunning = true;
            }
            if (start) _ = Task.Run(Pump);
            return work.Completion.Task;
        }
        private async Task Pump()
        {
            while (true)
            {
                IQueued item;
                lock (_queueGate)
                {
                    if (_queue.Count == 0) { _active = null; _queueRunning = false; return; }
                    item = _queue.Dequeue(); _active = item;
                }
                await item.Execute().ConfigureAwait(false);
                lock (_queueGate) { if (ReferenceEquals(_active, item)) _active = null; }
            }
        }
        private async Task<T> OpenAwait<T>(Task<T> task)
        {
            try { return await task.WaitAsync(_front._options.ReceiptTimeout, _directCancellation!.Token).ConfigureAwait(false); }
            catch (OperationCanceledException) when (_directCancellation!.IsCancellationRequested) { throw new GoPrivateActorClosedException("V2 assignment closed"); }
            catch (TimeoutException) { Close("V2 queue/capture deadline"); throw; }
        }
        private GoActorContext Current(GoWorldDirectLifeHandle life, bool allowWithdrawing = false)
        {
            Require(life.Assignment);
            if (life.Assignment.Profile is not (GoActorProfile.WorldDirectV2 or GoActorProfile.WorldThreatFactsV3 or GoActorProfile.WorldStateV4) || !_peer!.TryGetActor(life.ObjId, out var a) || a.Status != GoActorLeaseStatus.Live || a.Acknowledged is not { } c || c.Token != life.Token || c.ActorKind != life.Kind || c.BodySha256 != life.SnapshotSha256 ||
                (!allowWithdrawing && _withdrawing.Contains(life)))
                throw new GoPrivateActorClosedException("V2 life no longer current/published");
            if (!(allowWithdrawing && _withdrawing.Contains(life)) &&
                (!_front._directory.TryGetLive(life.Assignment.Endpoint, life.ObjId, out var published) || published.Assignment != life.Assignment || published.Token != life.Token || published.Kind != life.Kind || published.SnapshotSha256 != life.SnapshotSha256))
                throw new GoPrivateActorClosedException("V2 life publication revoked");
            return c;
        }
        private Task<T> EnqueueLifecycle<T>(GoWorldDirectLifeHandle life, Func<Task<T>> action) => Run(actions =>
        {
            Require(life.Assignment);
            if (_withdrawing.Contains(life) || !_peer!.TryGetActor(life.ObjId, out var a) || a.Status is not (GoActorLeaseStatus.Live or GoActorLeaseStatus.PendingUpdate) || a.Acknowledged is not { } c || Handle(_ticket, c) != life)
                throw new GoPrivateActorClosedException("lifecycle life no longer current");
            var task = Enqueue(action);
            if (!task.IsFaulted)
            {
                _withdrawing.Add(life); _front._directory.Withdraw(this, _ticket, life.ObjId, life.Token); _lastDirect = null;
                WithdrawWorldFacts(life, actions);
                WithdrawObservation(life, actions);
                if (_captureWait is { } capture && (capture.Owner == life || capture.Source == life)) actions.Add(() => capture.Wake.TrySetResult(true));
                if (_directPending != null) CloseLocked("local lifecycle invalidates in-flight Direct", actions);
            }
            return task;
        });
        private static GoWorldDirectLifeHandle Handle(GoPrivateAssignment ticket, GoActorContext c) => new(ticket, c.ObjId, c.ActorKind, c.Token, c.BodySha256);
        private static GoWorldDirectLife Descriptor(GoActorContext c) => new(c.Token, c.Revision, c.ObjId, c.ActorKind, c.BodySha256, c.Stats);
        private static (float Outgoing, float Incoming) Getters(GoActorStatContext stats)
        {
            GoActorProtocolWire.ValidateContext(new(GoActorOperation.Begin, 1, 1, 1, 1, GoActorKind.Player, default, stats));
            return (BitConverter.UInt32BitsToSingle(stats.AggroGetter), BitConverter.UInt32BitsToSingle(stats.IncomingGetter));
        }
        public Task<GoPrivateActorCompletion> BeginQueued(GoPrivateAssignment ticket, GoActorKind kind, uint id, byte[] body, GoActorStatContext stats)
        {
            SnapshotBudget(body);
            var owned = body.ToArray();
            return Enqueue(async () => { var g = Getters(stats); var op = Begin(ticket, kind, id, owned, g.Outgoing, g.Incoming); return await OpenAwait(op.Completion).ConfigureAwait(false); });
        }
        public Task<GoPrivateActorCompletion> ReplaceQueued(GoWorldDirectLifeHandle old, GoActorKind kind, byte[] body, GoActorStatContext stats)
        {
            SnapshotBudget(body);
            var owned = body.ToArray();
            Getters(stats);
            return EnqueueLifecycle(old, async () =>
            {
                try
                {
                    Run(_ => Current(old, true)); var g = Getters(stats); var op = Replace(old.Assignment, kind, old.ObjId, owned, g.Outgoing, g.Incoming);
                    await OpenAwait(op.PreviousRetirement.Completion).ConfigureAwait(false);
                    return await OpenAwait(op.Current.Completion).ConfigureAwait(false);
                }
                catch { Close("V2 replacement uncertainty"); throw; }
            });
        }
        public Task<GoPrivateActorCompletion> UpdateQueued(GoWorldDirectLifeHandle life, Func<Task<GoActorStatContext>> capture) => Enqueue(async () =>
        {
            Run(_ => Current(life)); var sample = await OpenAwait(capture()).ConfigureAwait(false); var g = Getters(sample);
            var op = Run(_ => { Current(life); return Update(life.Assignment, life.Kind, life.ObjId, g.Outgoing, g.Incoming); });
            return await OpenAwait(op.Completion).ConfigureAwait(false);
        });
        public Task<GoPrivateActorCompletion> RetireQueued(GoWorldDirectLifeHandle life) => EnqueueLifecycle(life, async () =>
        {
            try
            {
                var op = Run(_ => { Current(life, true); return Retire(life.Assignment, life.Kind, life.ObjId); });
                return await OpenAwait(op.Completion).ConfigureAwait(false);
            }
            catch { Close("V2 retirement uncertainty"); throw; }
        });
        public Task<GoWorldDirectResult> DirectQueued(GoWorldDirectLifeHandle owner, GoWorldDirectLifeHandle source, int amount, Func<Task<GoWorldDirectStatsSample>> capture) => Enqueue(async () =>
        {
            if (_ticket.Profile != GoActorProfile.WorldDirectV2) throw new GoActorProtocolException("Direct requires V2 profile");
            var wake = Run(_ =>
            {
                Current(owner); Current(source); if (owner.Kind != GoActorKind.Npc || owner.Assignment != source.Assignment) throw new GoActorProtocolException("Direct ordinary NPC/same assignment required");
                var signal = new TaskCompletionSource<bool>(TaskCreationOptions.RunContinuationsAsynchronously); _captureWait = (owner, source, signal); return signal;
            });
            // Provider invocation and await are outside Monitor/Directory gates.
            // Provider must marshal to the actual World thread; buffs are not
            // globally frozen while awaiting network acknowledgements.
            GoWorldDirectStatsSample stats;
            Task<GoWorldDirectStatsSample>? sampling = null;
            try
            {
                sampling = capture(); var winner = await OpenAwait(Task.WhenAny(sampling, wake.Task)).ConfigureAwait(false);
                if (winner == wake.Task) throw new GoPrivateActorSupersededException();
                stats = await sampling.ConfigureAwait(false);
            }
            finally
            {
                // A preempted external provider may finish/fault later. Observe
                // its failure without retaining this owner or invoking user code.
                if (sampling != null) _ = sampling.ContinueWith(static t => { _ = t.Exception; }, CancellationToken.None, TaskContinuationOptions.OnlyOnFaulted | TaskContinuationOptions.ExecuteSynchronously, TaskScheduler.Default);
                Run(_ => { if (_captureWait is { } current && ReferenceEquals(current.Wake, wake)) _captureWait = null; return true; });
            }
            var og = Getters(stats.Owner); var sg = Getters(stats.Source);
            if (owner == source && stats.Owner != stats.Source) throw new GoActorProtocolException("self-life sampling must be identical");
            GoWorldDirectProtocolWire.Scale(amount, stats.Source, stats.Owner);
            var first = Run(_ => { Current(owner); Current(source); return Update(owner.Assignment, owner.Kind, owner.ObjId, og.Outgoing, og.Incoming); });
            await OpenAwait(first.Completion).ConfigureAwait(false);
            if (owner != source)
            {
                var second = Run(_ => { Current(owner); Current(source); return Update(source.Assignment, source.Kind, source.ObjId, sg.Outgoing, sg.Incoming); });
                await OpenAwait(second.Completion).ConfigureAwait(false);
            }
            var pending = Run(actions =>
            {
                var o = Current(owner); var s = Current(source);
                if (o.Stats != stats.Owner || s.Stats != stats.Source || o.Operation != GoActorOperation.Update || s.Operation != GoActorOperation.Update || _directPending != null || _directSequence >= GoActorProtocolWire.MaxSequence) throw new GoActorProtocolException("Direct fresh context/sequence");
                var before = _threat!.Before(owner, source);
                var command = new GoWorldDirectCommand(_ticket.Epoch, _directSequence + 1, before.Revision, _ticket.Endpoint, amount, Descriptor(o), Descriptor(s));
                var body = GoWorldDirectProtocolWire.EncodeCommand(command); var p = new DirectPending(command, GoActorDigest.Hash(body));
                _directPending = p; _directSequence = command.Sequence;
                try { SendBatch(GoActorProtocolWire.Frame(GoWorldDirectProtocolWire.CommandOpcode, body)); }
                catch { CloseLocked("Direct send uncertainty", actions); throw; }
                return p;
            });
            return await OpenAwait(pending.Completion.Task).ConfigureAwait(false);
        });
        public bool TryGetDirect(GoWorldDirectLifeHandle owner, GoWorldDirectLifeHandle source, out GoWorldDirectViewRow row)
        {
            GoWorldDirectViewRow value = default;
            var yes = Run(_ =>
            {
                if (_closed || _threat == null) return false;
                try { Current(owner); Current(source); return _threat.TryGet(owner, source, out value); }
                catch (GoPrivateActorClosedException) { return false; }
            });
            row = value; return yes;
        }
        private void DirectResult(ReadOnlySpan<byte> body, List<Action> actions)
        {
            if (_ticket.Profile != GoActorProfile.WorldDirectV2 || !_ready) throw new GoActorProtocolException("Direct result outside V2 ready phase");
            var result = GoWorldDirectProtocolWire.ReadResult(body); var hash = GoActorDigest.Hash(body);
            if (_directPending == null)
            {
                if (_lastDirect is { } last && last.Command.Sequence == result.Sequence && last.ResultHash == hash)
                {
                    var oh = new GoWorldDirectLifeHandle(_ticket, result.Owner.ObjId, result.Owner.Kind, result.Owner.Token, result.Owner.SnapshotSha256);
                    var sh = new GoWorldDirectLifeHandle(_ticket, result.Source.ObjId, result.Source.Kind, result.Source.Token, result.Source.SnapshotSha256);
                    if (Descriptor(Current(oh)) == result.Owner && Descriptor(Current(sh)) == result.Source && _threat!.Before(oh, sh).Revision == result.NewRevision) return;
                }
                throw new GoActorProtocolException("Direct result has no matching pending request");
            }
            var p = _directPending; var c = p.Command;
            if (Expired(p.Started, _front._options.ReceiptTimeout)) { CloseLocked("Direct result deadline", actions); return; }
            if (result.Epoch != c.Epoch || result.Sequence != c.Sequence || result.Endpoint != c.Endpoint || result.OldRevision != c.ExpectedTableRevision || result.RequestSha256 != p.RequestHash || result.Owner != c.Owner || result.Source != c.Source || result.Amount != c.Amount)
                throw new GoActorProtocolException("Direct result exact request agreement");
            var owner = new GoWorldDirectLifeHandle(_ticket, c.Owner.ObjId, c.Owner.Kind, c.Owner.Token, c.Owner.SnapshotSha256); var source = new GoWorldDirectLifeHandle(_ticket, c.Source.ObjId, c.Source.Kind, c.Source.Token, c.Source.SnapshotSha256);
            if (Descriptor(Current(owner)) != c.Owner || Descriptor(Current(source)) != c.Source) throw new GoActorProtocolException("Direct result stale live context");
            // Stop may revoke Directory concurrently; Current checks it before
            // mutation. A later revocation closes/purges this owner and view.
            _threat!.Commit(owner, source, result, _front._options.ActorCapacity);
            if (!_front._directory.IsCurrent(this, _ticket)) { CloseLocked("Direct publication lost assignment", actions); return; }
            _lastDirect = (c, hash); _directPending = null;
            actions.Add(() => p.Completion.TrySetResult(result));
        }
        private void DirectActorAcknowledged(GoActorContext context)
        {
            WorldFactsActorAcknowledged(context);
            ObservationActorAcknowledged(context);
            if (_threat == null) return;
            var life = Handle(_ticket, context);
            if (context.Operation == GoActorOperation.Retire)
            {
                _withdrawing.Remove(life);
                var affected = _threat.RemoveLife(life);
                if (_lastDirect is { } last)
                {
                    var owner = new GoWorldDirectLifeHandle(_ticket, last.Command.Owner.ObjId, last.Command.Owner.Kind, last.Command.Owner.Token, last.Command.Owner.SnapshotSha256);
                    var source = new GoWorldDirectLifeHandle(_ticket, last.Command.Source.ObjId, last.Command.Source.Kind, last.Command.Source.Token, last.Command.Source.SnapshotSha256);
                    if (affected.Contains(owner) || source == life) _lastDirect = null;
                }
            }
            else if (context.Operation == GoActorOperation.Update) _lastDirect = null;
        }
        private static void SnapshotBudget(byte[] body)
        {
            if (body.Length == 0 || body.Length > GoActorProtocolWire.MaxBodyBytes) throw new GoActorProtocolException("V2 snapshot byte budget");
        }
        private bool HoldV2Begin(GoActorReceipt receipt)
        {
            if (_ticket.Profile == GoActorProfile.ActorV1 || receipt.Operation != GoActorOperation.Begin || !_pending.ContainsKey(Key.Of(receipt)) ||
                !_pending.Keys.Any(k => k.Operation == GoActorOperation.Retire && k.Id == receipt.ObjId && k.Token != receipt.Token)) return false;
            if (_heldBegin is { } old && old != receipt) throw new GoActorProtocolException("V2 conflicting held Begin receipt");
            _heldBegin = receipt; return true;
        }
        private bool Withdrawing(GoActorContext context) => _withdrawing.Contains(Handle(_ticket, context));
        private void ReleaseV2Begin(uint id, List<Action> actions)
        {
            if (_heldBegin is { } held && held.ObjId == id) { _heldBegin = null; Receipt(held, actions); }
        }
        private bool DirectDeadline(long now, List<Action> actions)
        {
            if (_directPending == null || (double)(now - _directPending.Started) / Stopwatch.Frequency < _front._options.ReceiptTimeout.TotalSeconds) return false;
            CloseLocked("Direct result deadline", actions); return true;
        }
        private void CloseDirect(string reason, List<Action> actions)
        {
            _threat?.Clear(); _lastDirect = null; _heldBegin = null; _withdrawing.Clear(); _captureWait = null;
            if (_directPending is { } p) actions.Add(() => p.Completion.TrySetException(new GoPrivateActorClosedException(reason)));
            _directPending = null;
            List<IQueued> work;
            lock (_queueGate) { _queueClosed = true; work = _queue.ToList(); _queue.Clear(); if (_active != null) work.Add(_active); }
            actions.Add(() => { _directCancellation?.Cancel(); foreach (var item in work) item.Fail(new GoPrivateActorClosedException(reason)); });
        }
    }
}
