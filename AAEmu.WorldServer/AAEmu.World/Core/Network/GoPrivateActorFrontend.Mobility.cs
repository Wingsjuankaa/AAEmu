using System.Diagnostics;
using AAEmu.World.Core.Relay.GoActors;

namespace AAEmu.World.Core.Network;

public sealed partial class GoPrivateActorFrontend
{
    private sealed partial class Owner : IGoNpcMobilityOwner
    {
        // One detached value for the existing serialized producer, not one
        // waiter/timer per NPC. The owner FIFO remains held until consumption.
        private sealed class MobilityPending(GoNpcMobility value)
        {
            internal readonly GoNpcMobility Value = value;
            internal readonly long Started = Stopwatch.GetTimestamp();
            internal readonly TaskCompletionSource<bool> Completion = new(TaskCreationOptions.RunContinuationsAsynchronously);
        }
        private MobilityPending? _mobilityPending;
        private GoNpcMobility? _lastMobilityAck;
        public Task SendNpcMobilityAsync(GoWorldDirectLifeHandle life, GoNpcMobility value)
            => Run(actions =>
            {
                Require(life.Assignment); Current(life);
                if (_ticket.Profile != GoActorProfile.SceneV6 || value.Epoch != _ticket.Epoch || value.Life != FactsLife(Current(life)))
                    throw new GoActorProtocolException("mobility exact assignment/life");
                var frame = GoActorProtocolWire.Frame(GoNpcMobilityProtocolWire.Opcode, GoNpcMobilityProtocolWire.Encode(value));
                return Enqueue(async () =>
                {
                    try
                    {
                        var pending = Run(_ =>
                        {
                            Require(life.Assignment); Current(life);
                            if (!_observationBooks.TryGetValue(life, out var book) || book.State != GoWorldThreatSyncState.Confirmed ||
                                book.Outstanding != 0 || book.Revision != value.ObservationRevision || _mobilityPending != null)
                                throw new GoActorProtocolException("mobility requires exact confirmed observation");
                            var current = new MobilityPending(value);
                            _mobilityPending = current; // Before any reentrant transport seam.
                            SendBatch(frame);
                            if (_closed || _peer!.Closed) throw new GoPrivateActorClosedException("mobility send closed");
                            return current;
                        });
                        return await OpenAwait(pending.Completion.Task).ConfigureAwait(false);
                    }
                    catch { Close("mobility facts send failed"); throw; }
                });
            });

        private void MobilityAck(ReadOnlySpan<byte> body, List<Action> actions)
        {
            if (_ticket.Profile != GoActorProfile.SceneV6 || !_ready)
                throw new GoActorProtocolException("mobility ACK outside ready SceneV6");
            var ack = GoNpcMobilityProtocolWire.Decode(body);
            var life = FactsHandle(ack.Life);
            if (_mobilityPending == null && _lastMobilityAck == ack && _observationBooks.TryGetValue(life, out var replay) &&
                replay.State == GoWorldThreatSyncState.Confirmed && replay.Revision == ack.ObservationRevision &&
                FactsLife(Current(life)) == ack.Life) return;
            var pending = _mobilityPending ?? throw new GoActorProtocolException("mobility ACK without pending capture");
            if (Expired(pending.Started, _front._options.ReceiptTimeout)) { CloseLocked("mobility ACK deadline", actions); return; }
            if (pending.Value != ack || FactsLife(Current(life)) != ack.Life ||
                !_front._directory.IsCurrent(this, _ticket) || !_observationBooks.TryGetValue(life, out var book) ||
                book.State != GoWorldThreatSyncState.Confirmed || book.Outstanding != 0 || book.Revision != ack.ObservationRevision)
                throw new GoActorProtocolException("mobility ACK exact capture/life/assignment agreement");
            // Receive's completion list preserves wire order: a preceding action
            // reserves its backend FIFO position before this releases the pump.
            _mobilityPending = null; _lastMobilityAck = ack;
            actions.Add(() => pending.Completion.TrySetResult(true));
        }
        private bool MobilityDeadline(long now, List<Action> actions)
        {
            if (_mobilityPending is not { } pending ||
                (double)(now - pending.Started) / Stopwatch.Frequency < _front._options.ReceiptTimeout.TotalSeconds) return false;
            CloseLocked("mobility ACK deadline", actions); return true;
        }
        private void WithdrawMobility(GoWorldDirectLifeHandle life, List<Action> actions)
        {
            if (_lastMobilityAck is { } last && FactsHandle(last.Life) == life) _lastMobilityAck = null;
            if (_mobilityPending is { } pending && FactsHandle(pending.Value.Life) == life)
                CloseLocked("lifecycle invalidates pending mobility", actions);
        }
        private void CloseMobility(string reason, List<Action> actions)
        {
            if (_mobilityPending is { } pending)
                actions.Add(() => pending.Completion.TrySetException(new GoPrivateActorClosedException(reason)));
            _mobilityPending = null; _lastMobilityAck = null;
        }
    }
}
