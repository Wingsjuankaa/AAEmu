using System.Security.Cryptography;
using System.Text;
using AAEmu.World.Core.Relay.GoActors;

namespace AAEmu.UnitTests.World.Core.Relay;

public class GoScenePostureProtocolTests
{
    [Test]
    public async Task RawDamageBattleFlagDoesNotGrantAttackWithIdlePostureStillActive()
    {
        var npc = new AAEmu.Game.Models.Game.NPChar.Npc { TemplateId = 3484 };
        await Assert.That(GoSceneHoldPositionTemplateGuard.AttackPostureReady(npc)).IsFalse();
        npc.IsInBattle = true;
        await Assert.That(GoSceneHoldPositionTemplateGuard.AttackPostureReady(npc)).IsFalse();
        npc.GameDefaultPostureActiveLab = false;
        await Assert.That(GoSceneHoldPositionTemplateGuard.AttackPostureReady(npc)).IsTrue();
    }

    [Test]
    [Arguments(false, "dfec2e375e1a8d3f57b5d3f78a97d8b338e9be46b73ba10af99bdab7ddde5f0a")]
    [Arguments(true, "970b7a29666e86cefa299a52ad5ca09b954fa710d839aaa7bc4ed321f8091d7b")]
    public async Task PostureIntentMatchesIndependentGoGoldenAndKeepsH5Closed(bool enabled, string golden)
    {
        var ticket = new GoZoneActionTicket(129, 0, 7, 7, 7, 129, 7, 19, 1, 9, 77);
        var life = new GoWorldThreatLife(1, 257, GoActorKind.Npc, GoActorDigest.Hash(Encoding.UTF8.GetBytes("birth")));
        var r = new GoZoneActionRequest(GoZoneActionKind.DefaultPosture, ticket, 1, life, 3,
            GoActorDigest.Hash(Encoding.UTF8.GetBytes("baseline")), default, 0) { DefaultPostureEnabled = enabled };
        var body = GoSceneActionProtocolWire.EncodeRequest(r);
        await Assert.That(Convert.ToHexStringLower(SHA256.HashData(body))).IsEqualTo(golden);
        await Assert.That(GoSceneActionProtocolWire.DecodeRequest(body)).IsEqualTo(r);
        await Assert.That(() => GoZoneActionProtocolWire.EncodeRequest(r)).Throws<GoActorProtocolException>();
        await Assert.That(() => GoZoneActionProtocolWire.DecodeRequest(body)).Throws<GoActorProtocolException>();
        foreach (var status in new[] { GoZoneActionStatus.Applied, GoZoneActionStatus.NoChange, GoZoneActionStatus.RejectedBeforeCommit })
        {
            var effect = status == GoZoneActionStatus.Applied ? GoZoneActionEffects.PostureCommitted : GoZoneActionEffects.None;
            var a = new GoZoneActionAck(r.Kind, ticket, r.Sequence, life, GoActorDigest.Hash(body), 3, r.BaselineDigest, status, effect, default, 0, 0, 0);
            var ack = GoSceneActionProtocolWire.EncodeAck(a);
            await Assert.That(GoSceneActionProtocolWire.DecodeAck(ack)).IsEqualTo(a);
            await Assert.That(() => GoZoneActionProtocolWire.DecodeAck(ack)).Throws<GoActorProtocolException>();
            ack[202] = (byte)GoZoneActionEffects.SkillAccepted;
            await Assert.That(() => GoSceneActionProtocolWire.DecodeAck(ack)).Throws<GoActorProtocolException>();
        }
        foreach (var offset in new[] { 172, 177, 215 })
        {
            var bad = body.ToArray(); bad[offset] = 1;
            await Assert.That(() => GoSceneActionProtocolWire.DecodeRequest(bad)).Throws<GoActorProtocolException>();
        }
        var badFlag = body.ToArray(); badFlag[176] = 2;
        await Assert.That(() => GoSceneActionProtocolWire.DecodeRequest(badFlag)).Throws<GoActorProtocolException>();
        var oldEnvelope = body.ToArray(); "AA10ZSR1"u8.CopyTo(oldEnvelope);
        await Assert.That(() => GoSceneActionProtocolWire.DecodeRequest(oldEnvelope)).Throws<GoActorProtocolException>();
    }
}
