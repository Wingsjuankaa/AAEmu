namespace AAEmu.World.Core.Relay.GoActors;

// Infrastructure only. Real World producers must supply their current typed
// object, exact serialized snapshot and getter results through this facade.
// It never resolves an ID, guesses native stats, selects a route, admits Go
// actors locally or changes Joined/Loaded. The frontend/route hooks are absent.
public sealed class GoActorLeaseBridge
{
    private readonly GoPeerSession _peer;
    public GoActorLeaseBridge(GoPeerSession peer, GoActorEndpoint exactOwner)
    {
        ArgumentNullException.ThrowIfNull(peer);
        if (peer.Endpoint != exactOwner) throw new GoActorProtocolException("bridge exact owner mismatch");
        _peer = peer;
    }
    public GoActorContext Begin(GoActorKind kind, uint objId, ReadOnlySpan<byte> currentWorldBody, float aggroGetter, float incomingGetter) =>
        _peer.Begin(kind, objId, currentWorldBody, GoActorStatContext.FromWorldGetters(aggroGetter, incomingGetter), false);
    public GoActorContext Replace(GoActorKind kind, uint objId, ReadOnlySpan<byte> currentWorldBody, float aggroGetter, float incomingGetter) =>
        _peer.Begin(kind, objId, currentWorldBody, GoActorStatContext.FromWorldGetters(aggroGetter, incomingGetter), true);
    public GoActorContext Update(GoActorKind kind, uint objId, float aggroGetter, float incomingGetter) =>
        _peer.Update(kind, objId, GoActorStatContext.FromWorldGetters(aggroGetter, incomingGetter));
    public GoActorContext Retire(GoActorKind kind, uint objId) => _peer.Retire(kind, objId);
}
