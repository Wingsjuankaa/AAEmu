#nullable enable
using System.Diagnostics;
using AAEmu.World.Core.Relay.GoActors;

namespace AAEmu.World.Core.Network;

public sealed partial class GoPrivateActorFrontend
{
    private sealed partial class Owner
    {
        private sealed record PendingAction(GoZoneActionRequest Request, GoActorDigest Hash, long Started);
        private PendingAction? _actionPending;

        private void ActionRequest(ReadOnlySpan<byte> body, List<Action> actions)
        {
            if (!GoActorProfiles.Actions(_ticket.Profile) || !_ready) throw new GoActorProtocolException("action outside ready H5");
            var request = _ticket.Profile == GoActorProfile.SceneV6 ? GoSceneActionProtocolWire.DecodeRequest(body) : GoZoneActionProtocolWire.DecodeRequest(body); var hash = GoActorDigest.Hash(body);
            if (request.Ticket.ActorEpoch != _ticket.Epoch || request.Ticket.ActorInstanceId != _ticket.Endpoint.InstanceId || request.Ticket.OwnerZoneId != _ticket.Endpoint.ZoneId)
                throw new GoActorProtocolException("action assignment mismatch");
            if (_actionPending is { } prior)
            {
                if (prior.Request.Sequence == request.Sequence && prior.Hash == hash) return;
                throw new GoActorProtocolException("action pending/conflicting request");
            }
            var pending = new PendingAction(request, hash, Stopwatch.GetTimestamp()); _actionPending = pending;
            // The separate action worker is not the producer FIFO. Receive must
            // continue processing the RETIRE receipt awaited by a Remove.
            actions.Add(() => { _ = ProcessActionAsync(pending); });
        }
        private async Task ProcessActionAsync(PendingAction pending)
        {
            try
            {
                var ack = await _front._directory.DispatchActionAsync(_ticket, pending.Request)
                    .WaitAsync(_front._options.ActionTimeout, _directCancellation!.Token).ConfigureAwait(false);
                var r = pending.Request;
                if (ack.Kind != r.Kind || ack.Ticket != r.Ticket || ack.Sequence != r.Sequence || ack.Life != r.Life || ack.RequestSha256 != pending.Hash ||
                    ack.BaselineRevision != r.BaselineRevision || ack.BaselineDigest != r.BaselineDigest)
                    throw new GoActorProtocolException("action result/pending disagreement");
                var frame = GoActorProtocolWire.Frame(GoZoneActionProtocolWire.AckOpcode, _ticket.Profile == GoActorProfile.SceneV6 ? GoSceneActionProtocolWire.EncodeAck(ack) : GoZoneActionProtocolWire.EncodeAck(ack));
                Run(_ =>
                {
                    if (_closed || !ReferenceEquals(_actionPending, pending)) return false;
                    Require(_ticket); // Removed target need not still be live.
                    if (Expired(pending.Started, _front._options.ActionTimeout)) throw new TimeoutException("action response deadline");
                    _actionPending = null; SendBatch(frame); return true;
                });
            }
            catch (Exception e) { Close("action failed: " + e.GetType().Name); }
        }
        private bool ActionDeadline(long now, List<Action> actions)
        {
            if (_actionPending is not { } pending || (double)(now - pending.Started) / Stopwatch.Frequency < _front._options.ActionTimeout.TotalSeconds) return false;
            CloseLocked("action deadline", actions); return true;
        }
        private void CloseActions() => _actionPending = null;
    }
}
