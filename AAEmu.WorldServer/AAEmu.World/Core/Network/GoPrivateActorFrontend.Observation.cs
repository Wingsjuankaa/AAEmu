using System.Diagnostics;
using AAEmu.World.Core.Relay.GoActors;

namespace AAEmu.World.Core.Network;

public sealed partial class GoPrivateActorFrontend
{
    private sealed partial class Owner : IGoActorObservationOwner
    {
        private sealed class ObservationBook
        {
            public ulong Revision, Sequence, PreviousRevision;
            public GoActorDigest Hash;
            public int Outstanding;
            public GoWorldThreatSyncState State = GoWorldThreatSyncState.Pending;
        }
        private sealed class ObservationPending(GoActorObservation observation, GoActorDigest hash)
        {
            public readonly GoActorObservation Observation = observation;
            public readonly GoActorDigest Hash = hash;
            public readonly long Started = Stopwatch.GetTimestamp();
            public readonly TaskCompletionSource<GoActorObservationAck> Completion = new(TaskCreationOptions.RunContinuationsAsynchronously);
        }
        private readonly Dictionary<GoWorldDirectLifeHandle, ObservationBook> _observationBooks = [];
        private ObservationPending? _observationPending;
        private GoActorObservationAck? _lastObservationAck;
        private ulong _observationSequence;
        public Task<GoActorObservationAck> ObservationQueued(GoWorldDirectLifeHandle life, ulong revision, GoActorObservationValue value)
            => Run(actions =>
            {
                Require(life.Assignment);
                if (!GoActorProfiles.WorldState(_ticket.Profile)) throw new GoActorProtocolException("observations require H4");
                Current(life);
                if (!_observationBooks.TryGetValue(life, out var book))
                {
                    if (_observationBooks.Count >= _front._options.ActorCapacity) { CloseLocked("observation metadata capacity", actions); throw new GoPrivateActorClosedException("observation capacity"); }
                    _observationBooks.Add(life, book = new());
                }
                // All DTO members are detached scalar/record-struct values.
                var captured = value;
                var task = Enqueue(async () =>
                {
                    try
                    {
                        var pending = Run(_ => SendObservation(life, revision, captured));
                        return await OpenAwait(pending.Completion.Task).ConfigureAwait(false);
                    }
                    catch { Close("observation failed; no World gameplay continuation"); throw; }
                    finally
                    {
                        Run(_ =>
                        {
                            if (_observationBooks.TryGetValue(life, out var current))
                            {
                                current.Outstanding--;
                                if (current.Outstanding == 0 && current.Revision != 0 && current.State == GoWorldThreatSyncState.Pending) current.State = GoWorldThreatSyncState.Confirmed;
                            }
                            return true;
                        });
                    }
                });
                if (task.IsFaulted) { CloseLocked("observation queue full/unavailable", actions); return task; }
                book.Outstanding++; book.State = GoWorldThreatSyncState.Pending; return task;
            });
        private ObservationPending SendObservation(GoWorldDirectLifeHandle life, ulong revision, GoActorObservationValue value)
        {
            var context = Current(life); var book = _observationBooks[life];
            if (_observationPending != null || _observationSequence == GoActorProtocolWire.MaxSequence || revision <= book.Revision)
                throw new GoActorProtocolException("observation sequence/revision");
            var observation = new GoActorObservation(_ticket.Epoch, _observationSequence + 1, _ticket.Endpoint, revision, book.Revision, FactsLife(context), value);
            var body = GoActorObservationProtocolWire.EncodeObservation(observation);
            var pending = new ObservationPending(observation, GoActorDigest.Hash(body));
            _observationSequence = observation.Sequence; _observationPending = pending; // Before a reentrant transport seam.
            SendBatch(GoActorProtocolWire.Frame(GoActorObservationProtocolWire.ObservationOpcode, body));
            if (_closed || _peer!.Closed) throw new GoPrivateActorClosedException("observation send closed"); return pending;
        }
        private void ObservationAck(ReadOnlySpan<byte> body, List<Action> actions)
        {
            if (!GoActorProfiles.WorldState(_ticket.Profile) || !_ready) throw new GoActorProtocolException("observation ACK outside ready H4");
            var ack = GoActorObservationProtocolWire.DecodeAck(body); var life = FactsHandle(ack.Life);
            if (_lastObservationAck == ack && _observationBooks.TryGetValue(life, out var replay) && replay.Revision == ack.WorldStateRevision && FactsLife(Current(life)) == ack.Life) return;
            var pending = _observationPending ?? throw new GoActorProtocolException("observation ACK without matching pending request");
            var observation = pending.Observation;
            if (Expired(pending.Started, _front._options.ReceiptTimeout)) { CloseLocked("observation ACK deadline", actions); return; }
            if (ack.Epoch != observation.Epoch || ack.Sequence != observation.Sequence || ack.Endpoint != observation.Endpoint || ack.Life != observation.Life ||
                ack.WorldStateRevision != observation.WorldStateRevision || ack.PreviousStateRevision != observation.PreviousStateRevision ||
                ack.RuntimeWorldId != observation.Value.RuntimeWorldId || ack.CoordinateFrame != observation.Value.CoordinateFrame || ack.ObservationSha256 != pending.Hash)
                throw new GoActorProtocolException("observation ACK exact request agreement");
            if (FactsLife(Current(life)) != observation.Life || !_front._directory.IsCurrent(this, _ticket)) throw new GoPrivateActorClosedException("observation ACK lost current life/assignment");
            var book = _observationBooks[life]; book.PreviousRevision = ack.PreviousStateRevision;
            book.Revision = ack.WorldStateRevision; book.Sequence = ack.Sequence; book.Hash = pending.Hash;
            book.State = book.Outstanding > 1 ? GoWorldThreatSyncState.Pending : GoWorldThreatSyncState.Confirmed;
            _lastObservationAck = ack; _observationPending = null; actions.Add(() => pending.Completion.TrySetResult(ack));
        }
        public bool TryGetObservationSync(GoWorldDirectLifeHandle life, out GoActorObservationSync sync)
        {
            GoActorObservationSync value = default;
            var found = Run(_ =>
            {
                if (_closed || _ticket != life.Assignment || !_front._directory.IsCurrent(this, _ticket) || !_observationBooks.TryGetValue(life, out var book)) return false;
                Current(life); value = new(life, book.Revision, book.Sequence, book.Hash, book.State, book.PreviousRevision); return true;
            });
            sync = value; return found;
        }
        private void WithdrawObservation(GoWorldDirectLifeHandle life, List<Action> actions)
        {
            WithdrawMobility(life, actions);
            if (!GoActorProfiles.WorldState(_ticket.Profile)) return;
            if (_observationBooks.TryGetValue(life, out var book)) book.State = GoWorldThreatSyncState.Unsynced;
            if (_lastObservationAck is { } last && FactsHandle(last.Life) == life) _lastObservationAck = null;
            if (_observationPending is { } pending && FactsHandle(pending.Observation.Life) == life) CloseLocked("lifecycle invalidates pending observation", actions);
        }
        private void ObservationActorAcknowledged(GoActorContext context)
        {
            if (!GoActorProfiles.WorldState(_ticket.Profile) || context.Operation != GoActorOperation.Retire) return;
            var life = Handle(_ticket, context); _observationBooks.Remove(life);
            if (_lastObservationAck is { } last && FactsHandle(last.Life) == life) _lastObservationAck = null;
        }
        private bool ObservationDeadline(long now, List<Action> actions)
        {
            if (_observationPending == null || (double)(now - _observationPending.Started) / Stopwatch.Frequency < _front._options.ReceiptTimeout.TotalSeconds) return false;
            CloseLocked("observation ACK deadline", actions); return true;
        }
        private void CloseObservations(string reason, List<Action> actions)
        {
            if (_observationPending is { } pending) actions.Add(() => pending.Completion.TrySetException(new GoPrivateActorClosedException(reason)));
            _observationPending = null; _lastObservationAck = null; _observationBooks.Clear();
        }
    }
}
