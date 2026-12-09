#nullable enable
using System.Diagnostics;
using AAEmu.World.Core.Relay.GoActors;

namespace AAEmu.World.Core.Network;

public sealed partial class GoPrivateActorFrontend
{
    private sealed partial class Owner
    {
        private sealed record PendingLevelRead(GoActorLevelPairRequestLab Request, GoActorDigest Hash, long Started);
        private PendingLevelRead? _levelReadPending;
        private ulong _lastLevelReadSequence;
        private void LevelReadRequest(ReadOnlySpan<byte> body, List<Action> actions)
        {
            if (_ticket.Profile != GoActorProfile.SceneV6 || !_ready) throw new GoActorProtocolException("Level read outside ready SceneV6");
            var request = GoActorLevelProtocolWireLab.DecodeRequest(body); var hash = GoActorDigest.Hash(body);
            if (request.Pair.Ticket.ActorEpoch != _ticket.Epoch || request.Pair.Ticket.ActorInstanceId != _ticket.Endpoint.InstanceId || request.Pair.Ticket.OwnerZoneId != _ticket.Endpoint.ZoneId)
                throw new GoActorProtocolException("Level read assignment mismatch");
            if (_levelReadPending is { } prior)
            {
                if (prior.Request.Pair.Sequence == request.Pair.Sequence && prior.Hash == hash) return;
                throw new GoActorProtocolException("Level read pending/conflicting query");
            }
            if (request.Pair.Sequence <= _lastLevelReadSequence) throw new GoActorProtocolException("Level read stale sequence");
            var pending = new PendingLevelRead(request, hash, Stopwatch.GetTimestamp());
            _levelReadPending = pending; _lastLevelReadSequence = request.Pair.Sequence;
            // A read cannot block the receipt FIFO or hold its transport gate
            // while waiting for the existing World dispatcher.
            actions.Add(() => { _ = ProcessLevelReadAsync(pending); });
        }
        private async Task ProcessLevelReadAsync(PendingLevelRead pending)
        {
            try
            {
                var response = await _front._directory.DispatchLevelReadAsync(_ticket, pending.Request)
                    .WaitAsync(_front._options.ActionTimeout, _directCancellation!.Token).ConfigureAwait(false);
                if (response.Request != pending.Request || response.RequestSha256 != pending.Hash)
                    throw new GoActorProtocolException("Level read result/pending disagreement");
                var frame = GoActorProtocolWire.Frame(GoActorLevelProtocolWireLab.ResponseOpcode, GoActorLevelProtocolWireLab.EncodeResponse(response));
                Run(_ =>
                {
                    if (_closed || !ReferenceEquals(_levelReadPending, pending)) return false;
                    Require(_ticket);
                    if (Expired(pending.Started, _front._options.ActionTimeout)) throw new TimeoutException("Level read response deadline");
                    _levelReadPending = null; SendBatch(frame); return true;
                });
            }
            catch (Exception e) { Close("Level read failed: " + e.GetType().Name); }
        }
        private bool LevelReadDeadline(long now, List<Action> actions)
        {
            if (_levelReadPending is not { } pending || (double)(now - pending.Started) / Stopwatch.Frequency < _front._options.ActionTimeout.TotalSeconds) return false;
            CloseLocked("Level read deadline", actions); return true;
        }
        private void CloseLevelRead() { _levelReadPending = null; _lastLevelReadSequence = 0; }
    }
}
