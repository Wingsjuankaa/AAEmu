using AAEmu.Game.Core.Network.Connections;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;

namespace AAEmu.UnitTests.Game.Models.Game.NPChar;

public class NpcKillRewardRecipientTests
{
    private static Character Connected(uint id)
    {
        var player = new Character(new UnitCustomModelParams()) { ObjId = id, Connection = new GameConnection(null) };
        player.Connection.ActiveChar = player;
        return player;
    }

    [Test]
    public async Task ActiveCharacterCanReceiveCreditEvenWithZeroHp()
    {
        var player = Connected(272);
        // Death is not EOF: do not silently remove an online dead player's rights.
        await Assert.That(player.Hp).IsEqualTo(0);
        await Assert.That(Npc.CanReceiveTaggedKillRewards(player)).IsTrue();
    }

    [Test]
    public async Task LobbyRetainsObjectButCannotAwardItsOldTag()
    {
        var player = Connected(272);
        player.Connection.ActiveChar = null;
        await Assert.That(player.GameActorLifeUnavailable).IsFalse();
        await Assert.That(Npc.CanReceiveTaggedKillRewards(player)).IsFalse();
        player.Connection = null;
        await Assert.That(Npc.CanReceiveTaggedKillRewards(player)).IsFalse();
    }

    [Test]
    public async Task ReusedIdCannotSubstituteForTheOriginalTaggedCharacter()
    {
        var tagged = Connected(272);
        var replacement = Connected(272);
        tagged.Connection.ActiveChar = replacement;
        await Assert.That(Npc.CanReceiveTaggedKillRewards(tagged)).IsFalse();
        await Assert.That(Npc.CanReceiveTaggedKillRewards(replacement)).IsTrue();
    }

    [Test]
    public async Task EndingAndEndedWorldLivesRemainUnavailableWithAnActiveConnection()
    {
        var player = Connected(272);
        await Assert.That(player.TryBeginGameActorLifeEnd(0)).IsTrue();
        await Assert.That(Npc.CanReceiveTaggedKillRewards(player)).IsFalse();
        await Assert.That(player.TryFinalizeGameActorLife(0)).IsTrue();
        await Assert.That(Npc.CanReceiveTaggedKillRewards(player)).IsFalse();
    }
}
