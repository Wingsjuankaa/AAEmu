using AAEmu.World.Core.Relay.GoActors;

namespace AAEmu.UnitTests.Game.Models.Game.Units;

public class GoActorObservationFreshnessTests
{
    [Test]
    public async Task ConfirmedHeaderPreservesSkippedPredecessorAndRejectsChangedSample()
    {
        var assignment = new GoPrivateAssignment(1, 1, new(179, 0), 7, GoActorProfile.SceneV6);
        var life = new GoWorldDirectLifeHandle(assignment, 268, GoActorKind.Npc, 1, GoActorDigest.Hash("original life"u8));
        var value = new GoActorObservationValue(0, 1, GoActorObservationFlags.Visible, 100, 50, 1, new(1, 2, 3), default);
        var body = GoActorObservationProtocolWire.EncodeObservation(new(7, 11, assignment.Endpoint, 9, 4,
            new(life.Token, life.ObjId, life.Kind, life.SnapshotSha256), value));
        var sync = new GoActorObservationSync(life, 9, 11, GoActorDigest.Hash(body), GoWorldThreatSyncState.Confirmed, 4);
        await Assert.That(sync.MatchesValue(value)).IsTrue();
        foreach (var changed in new[] { value with { Hp = 99 }, value with { Scale = 2 }, value with { WorldPosition = new(1, 2, 4) },
                     value with { WorldRotation = new(0, 0, 1) }, value with { Flags = GoActorObservationFlags.None } })
            await Assert.That(sync.MatchesValue(changed)).IsFalse();
        await Assert.That((sync with { PreviousStateRevision = 8 }).MatchesValue(value)).IsFalse();
        await Assert.That((sync with { State = GoWorldThreatSyncState.Pending }).MatchesValue(value)).IsFalse();
        await Assert.That((sync with { State = GoWorldThreatSyncState.Unsynced }).MatchesValue(value)).IsFalse();
        await Assert.That((sync with { Life = life with { Token = 2 } }).MatchesValue(value)).IsFalse();
        await Assert.That(default(GoActorObservationSync).MatchesValue(value)).IsFalse();
    }
}
