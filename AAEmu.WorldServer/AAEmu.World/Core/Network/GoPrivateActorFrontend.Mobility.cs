using AAEmu.World.Core.Relay.GoActors;

namespace AAEmu.World.Core.Network;

public sealed partial class GoPrivateActorFrontend
{
    private sealed partial class Owner : IGoNpcMobilityOwner
    {
        public Task SendNpcMobilityAsync(GoWorldDirectLifeHandle life, GoNpcMobility value)
            => Run(actions =>
            {
                Require(life.Assignment); Current(life);
                if (_ticket.Profile != GoActorProfile.SceneV6 || value.Epoch != _ticket.Epoch || value.Life != FactsLife(Current(life)))
                    throw new GoActorProtocolException("mobility exact assignment/life");
                var frame = GoActorProtocolWire.Frame(GoNpcMobilityProtocolWire.Opcode, GoNpcMobilityProtocolWire.Encode(value));
                return Enqueue(() =>
                {
                    try
                    {
                        return Task.FromResult(Run(_ =>
                        {
                            Require(life.Assignment); Current(life);
                            if (!_observationBooks.TryGetValue(life, out var book) || book.State != GoWorldThreatSyncState.Confirmed ||
                                book.Outstanding != 0 || book.Revision != value.ObservationRevision)
                                throw new GoActorProtocolException("mobility requires exact confirmed observation");
                            SendBatch(frame);
                            if (_closed || _peer!.Closed) throw new GoPrivateActorClosedException("mobility send closed");
                            return true;
                        }));
                    }
                    catch { Close("mobility facts send failed"); throw; }
                });
            });
    }
}
