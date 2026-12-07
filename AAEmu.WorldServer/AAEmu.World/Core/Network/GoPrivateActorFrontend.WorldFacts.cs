using System.Diagnostics;
using AAEmu.World.Core.Relay.GoActors;

namespace AAEmu.World.Core.Network;

public sealed partial class GoPrivateActorFrontend
{
    private sealed partial class Owner : IGoWorldThreatFactsOwner
    {
        private sealed class FactsBook
        {
            public ulong Revision, Sequence;
            public GoActorDigest Hash;
            public bool Dead;
            public int Outstanding;
            public GoWorldThreatSyncState State = GoWorldThreatSyncState.Unsynced;
        }
        private sealed class FactsPending(GoWorldThreatSnapshot snapshot, GoActorDigest hash)
        {
            public readonly GoWorldThreatSnapshot Snapshot = snapshot;
            public readonly GoActorDigest Hash = hash;
            public readonly long Started = Stopwatch.GetTimestamp();
            public readonly TaskCompletionSource<GoWorldThreatAck> Completion = new(TaskCreationOptions.RunContinuationsAsynchronously);
        }
        // Bounded by actor capacity, and contains no rows or Game references.
        private readonly Dictionary<GoWorldDirectLifeHandle, FactsBook> _factsBooks = [];
        private FactsPending? _factsPending;
        private GoWorldThreatAck? _lastFactsAck;
        private ulong _factsSequence;
        private static GoWorldThreatLife FactsLife(GoActorContext context) => new(context.Token, context.ObjId, context.ActorKind, context.BodySha256);
        private GoWorldDirectLifeHandle FactsHandle(GoWorldThreatLife life) => new(_ticket, life.ObjId, life.Kind, life.Token, life.SnapshotSha256);

        public Task<GoWorldThreatAck> WorldThreatSnapshotQueued(GoWorldDirectLifeHandle owner, ulong worldRevision,
            GoWorldThreatFactsFlags flags, IReadOnlyList<GoWorldThreatFactsRow> rows)
        {
            // Access caller-owned collections outside every Owner/Directory gate.
            // The detached value array is retained only until this operation ends.
            GoWorldThreatFactsRow[] owned;
            try
            {
                var count = rows.Count;
                if (count > GoWorldThreatFactsProtocolWire.MaxRows || count < 0) throw new GoActorProtocolException("facts row budget");
                owned = new GoWorldThreatFactsRow[count];
                for (var i = 0; i < owned.Length; i++) owned[i] = rows[i];
                Array.Sort(owned, (a, b) => a.Source.ObjId.CompareTo(b.Source.ObjId));
            }
            catch { MarkWorldThreatUnsynced("facts copy/row budget failure"); throw; }
            return Run(actions =>
            {
                Require(owner.Assignment);
                if (_ticket.Profile is not (GoActorProfile.WorldThreatFactsV3 or GoActorProfile.WorldStateV4)) throw new GoActorProtocolException("facts require H3/H4");
                Current(owner);
                if (!_factsBooks.TryGetValue(owner, out var book))
                {
                    if (_factsBooks.Count >= _front._options.ActorCapacity) { CloseLocked("facts owner metadata capacity", actions); throw new GoPrivateActorClosedException("facts owner capacity"); }
                    _factsBooks.Add(owner, book = new());
                }
                var task = Enqueue(async () =>
                {
                    try
                    {
                        var pending = Run(_ => SendWorldFacts(owner, worldRevision, flags, owned));
                        return await OpenAwait(pending.Completion.Task).ConfigureAwait(false);
                    }
                    catch { Close("facts replication failed; World remains committed"); throw; }
                    finally
                    {
                        Run(_ =>
                        {
                            if (_factsBooks.TryGetValue(owner, out var currentBook))
                            {
                                currentBook.Outstanding--;
                                if (currentBook.Outstanding == 0 && currentBook.State == GoWorldThreatSyncState.Pending && currentBook.Revision != 0)
                                    currentBook.State = GoWorldThreatSyncState.Confirmed;
                            }
                            return true;
                        });
                    }
                });
                if (task.IsFaulted) { CloseLocked("facts queue full/unavailable", actions); return task; }
                book.Outstanding++; book.State = GoWorldThreatSyncState.Pending; return task;
            });
        }
        private FactsPending SendWorldFacts(GoWorldDirectLifeHandle owner, ulong revision,
            GoWorldThreatFactsFlags flags, GoWorldThreatFactsRow[] rows)
        {
            var ownerContext = Current(owner);
            var book = _factsBooks[owner];
            var baseline = (flags & GoWorldThreatFactsFlags.Baseline) != 0;
            var dead = (flags & GoWorldThreatFactsFlags.OwnerDead) != 0;
            if (_factsPending != null || _factsSequence == GoActorProtocolWire.MaxSequence || baseline != (book.Revision == 0) ||
                revision <= book.Revision || (book.Dead && !dead)) throw new GoActorProtocolException("facts sequence/baseline/revision/terminal");
            var wireRows = new GoWorldThreatRow[rows.Length];
            for (var i = 0; i < rows.Length; i++)
            {
                if (rows[i].Source.Assignment != owner.Assignment) throw new GoActorProtocolException("facts cross-assignment row");
                var source = Current(rows[i].Source);
                wireRows[i] = new(FactsLife(source), rows[i].Damage, rows[i].Heal, rows[i].Direct);
            }
            var snapshot = new GoWorldThreatSnapshot(_ticket.Epoch, _factsSequence + 1, _ticket.Endpoint,
                revision, book.Revision, flags, FactsLife(ownerContext), Array.AsReadOnly(wireRows));
            var body = GoWorldThreatFactsProtocolWire.EncodeWorldThreatSnapshot(snapshot);
            var pending = new FactsPending(snapshot, GoActorDigest.Hash(body));
            // Reserve before send: the transport seam may deliver an inline ACK.
            _factsSequence = snapshot.Sequence; _factsPending = pending;
            SendBatch(GoActorProtocolWire.Frame(GoWorldThreatFactsProtocolWire.SnapshotOpcode, body));
            if (_closed || _peer!.Closed) throw new GoPrivateActorClosedException("facts send closed");
            return pending;
        }
        private void WorldFactsAck(ReadOnlySpan<byte> body, List<Action> actions)
        {
            if (_ticket.Profile is not (GoActorProfile.WorldThreatFactsV3 or GoActorProfile.WorldStateV4) || !_ready) throw new GoActorProtocolException("facts ACK outside H3/H4 ready phase");
            var ack = GoWorldThreatFactsProtocolWire.DecodeWorldThreatAck(body);
            var owner = FactsHandle(ack.Owner);
            // A repeated last ACK can be queued in TCP when the next full
            // snapshot has already been sent. It must not complete that one.
            if (_lastFactsAck == ack && _factsBooks.TryGetValue(owner, out var replayBook) && replayBook.Revision == ack.WorldRevision &&
                FactsLife(Current(owner)) == ack.Owner) return;
            if (_factsPending == null)
            {
                throw new GoActorProtocolException("facts ACK has no matching pending snapshot");
            }
            var pending = _factsPending; var snapshot = pending.Snapshot;
            if (Expired(pending.Started, _front._options.ReceiptTimeout)) { CloseLocked("facts ACK deadline", actions); return; }
            if (ack.Epoch != snapshot.Epoch || ack.Sequence != snapshot.Sequence || ack.Endpoint != snapshot.Endpoint ||
                ack.WorldRevision != snapshot.WorldRevision || ack.PreviousRevision != snapshot.PreviousRevision || ack.Owner != snapshot.Owner ||
                ack.SnapshotSha256 != pending.Hash || ack.RowCount != snapshot.Rows.Count || ack.Flags != snapshot.Flags)
                throw new GoActorProtocolException("facts ACK exact snapshot agreement");
            if (FactsLife(Current(owner)) != snapshot.Owner) throw new GoActorProtocolException("facts ACK stale owner life");
            foreach (var row in snapshot.Rows)
                if (FactsLife(Current(FactsHandle(row.Source))) != row.Source) throw new GoActorProtocolException("facts ACK stale row life");
            if (!_front._directory.IsCurrent(this, _ticket)) { CloseLocked("facts ACK lost assignment", actions); return; }
            var book = _factsBooks[owner];
            book.Revision = ack.WorldRevision; book.Sequence = ack.Sequence; book.Hash = pending.Hash;
            book.Dead |= (ack.Flags & GoWorldThreatFactsFlags.OwnerDead) != 0;
            book.State = book.Outstanding > 1 ? GoWorldThreatSyncState.Pending : GoWorldThreatSyncState.Confirmed;
            _lastFactsAck = ack;
            // Remove only after every validation and metadata publication.
            _factsPending = null; actions.Add(() => pending.Completion.TrySetResult(ack));
        }
        public bool TryGetWorldThreatSync(GoWorldDirectLifeHandle owner, out GoWorldThreatSync sync)
        {
            GoWorldThreatSync value = default;
            var found = Run(_ =>
            {
                if (_closed || _ticket != owner.Assignment || !_front._directory.IsCurrent(this, _ticket) || !_factsBooks.TryGetValue(owner, out var book)) return false;
                Current(owner);
                value = new(owner, book.Revision, book.Sequence, book.Hash, book.Dead, book.State); return true;
            });
            sync = value; return found;
        }
        public void MarkWorldThreatUnsynced(string reason) => Close("World facts Unsynced: " + reason);
        private void InvalidateWorldFacts()
        {
            foreach (var book in _factsBooks.Values) book.State = GoWorldThreatSyncState.Unsynced;
            _lastFactsAck = null;
        }
        private void WithdrawWorldFacts(GoWorldDirectLifeHandle life, List<Action> actions)
        {
            if (_ticket.Profile is not (GoActorProfile.WorldThreatFactsV3 or GoActorProfile.WorldStateV4)) return;
            InvalidateWorldFacts();
            if (_factsPending != null) CloseLocked("lifecycle invalidates in-flight facts", actions);
        }
        private void WorldFactsActorAcknowledged(GoActorContext context)
        {
            if (_ticket.Profile is not (GoActorProfile.WorldThreatFactsV3 or GoActorProfile.WorldStateV4)) return;
            if (context.Operation == GoActorOperation.Retire)
            {
                var life = Handle(_ticket, context); _withdrawing.Remove(life); _factsBooks.Remove(life); InvalidateWorldFacts();
            }
            // H3 Life48 deliberately excludes ContextRevision and stats.
            // UPDATE preserves these absolute facts and their exact replay ACK.
        }
        private bool WorldFactsDeadline(long now, List<Action> actions)
        {
            if (_factsPending == null || (double)(now - _factsPending.Started) / Stopwatch.Frequency < _front._options.ReceiptTimeout.TotalSeconds) return false;
            CloseLocked("facts ACK deadline", actions); return true;
        }
        private void CloseWorldFacts(string reason, List<Action> actions)
        {
            if (_factsPending is { } pending) actions.Add(() => pending.Completion.TrySetException(new GoPrivateActorClosedException(reason)));
            _factsPending = null; _lastFactsAck = null; _factsBooks.Clear();
        }
    }
}
