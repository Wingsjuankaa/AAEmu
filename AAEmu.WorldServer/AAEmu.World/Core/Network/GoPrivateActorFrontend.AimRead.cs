#nullable enable
using System.Diagnostics;
using AAEmu.World.Core.Relay.GoActors;

namespace AAEmu.World.Core.Network;

public sealed partial class GoPrivateActorFrontend
{
    private sealed partial class Owner
    {
        private sealed record PendingAimRead(GoActorAimPairRequestLab Request, GoActorDigest Hash, long Started);
        private PendingAimRead? _aimReadPending;
        private ulong _lastAimReadSequence;
        private void AimReadRequest(ReadOnlySpan<byte> body, List<Action> actions)
        {
            if (_ticket.Profile != GoActorProfile.SceneV6 || !_ready) throw new GoActorProtocolException("Aim read outside ready SceneV6");
            var request = GoActorAimProtocolWireLab.DecodeRequest(body); var hash = GoActorDigest.Hash(body);
            if (request.Ticket.ActorEpoch != _ticket.Epoch || request.Ticket.ActorInstanceId != _ticket.Endpoint.InstanceId || request.Ticket.OwnerZoneId != _ticket.Endpoint.ZoneId)
                throw new GoActorProtocolException("Aim read assignment mismatch");
            if (_aimReadPending is { } prior)
            {
                if (prior.Request.Sequence == request.Sequence && prior.Hash == hash) return;
                throw new GoActorProtocolException("Aim read pending/conflicting query");
            }
            if (request.Sequence <= _lastAimReadSequence) throw new GoActorProtocolException("Aim read stale sequence");
            var pending = new PendingAimRead(request, hash, Stopwatch.GetTimestamp());
            _aimReadPending = pending; _lastAimReadSequence = request.Sequence;
            // A read cannot block the receipt FIFO or hold its transport gate
            // while waiting for the existing World dispatcher.
            actions.Add(() => { _ = ProcessAimReadAsync(pending); });
        }
        private async Task ProcessAimReadAsync(PendingAimRead pending)
        {
            try
            {
                var response = await _front._directory.DispatchAimReadAsync(_ticket, pending.Request)
                    .WaitAsync(_front._options.ActionTimeout, _directCancellation!.Token).ConfigureAwait(false);
                if (response.Request != pending.Request || response.RequestSha256 != pending.Hash)
                    throw new GoActorProtocolException("Aim read result/pending disagreement");
                var frame = GoActorProtocolWire.Frame(GoActorAimProtocolWireLab.ResponseOpcode, GoActorAimProtocolWireLab.EncodeResponse(response));
                Run(_ =>
                {
                    if (_closed || !ReferenceEquals(_aimReadPending, pending)) return false;
                    Require(_ticket);
                    if (Expired(pending.Started, _front._options.ActionTimeout)) throw new TimeoutException("Aim read response deadline");
                    _aimReadPending = null; SendBatch(frame); return true;
                });
            }
            catch (Exception e) { Close("Aim read failed: " + e.GetType().Name); }
        }
        private bool AimReadDeadline(long now, List<Action> actions)
        {
            if (_aimReadPending is not { } pending || (double)(now - pending.Started) / Stopwatch.Frequency < _front._options.ActionTimeout.TotalSeconds) return false;
            CloseLocked("Aim read deadline", actions); return true;
        }
        private void CloseAimRead() { _aimReadPending = null; _lastAimReadSequence = 0; }
    }
}
