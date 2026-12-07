namespace AAEmu.World.Core.Relay.GoActors;

internal interface IGoNpcMobilityOwner
{
    Task SendNpcMobilityAsync(GoWorldDirectLifeHandle life, GoNpcMobility value);
}
public sealed partial class GoPrivateActorDirectory
{
    // Facts only: no ACK, extra actor store or gameplay callback.
    public Task SendNpcMobilityAsync(GoWorldDirectLifeHandle life, GoNpcMobility value)
    {
        if (life.Assignment.Profile != GoActorProfile.SceneV6) throw new GoActorProtocolException("mobility requires H6");
        return ((IGoNpcMobilityOwner)Find(life.Assignment, true)).SendNpcMobilityAsync(life, value);
    }
}
