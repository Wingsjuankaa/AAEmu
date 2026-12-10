using AAEmu.Commons.Network;
using AAEmu.Game.Core.Packets.G2C;
using AAEmu.Game.Core.Packets.G2C.UnitState;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;

namespace AAEmu.UnitTests.Game.Core.Packets.G2C;

public class SCUnitModelPosturePacketTests
{
    private static Npc OriginalPosture() => new()
    {
        ObjId = 0x123456, TemplateId = 3484,
        Template = new NpcTemplate { Id = 3484, NpcPostureSetId = 49,
            NpcPostureSets = [new NpcPosture { NpcPostureSetId = 49, AnimActionId = 75, StartTodTime = 0, TalkAnim = "fist_pos_sit_crouch_gang_talk" }] }
    };

    [Test]
    [Arguments(true, "56341204004b00000001", "04004b00000001")]
    [Arguments(false, "56341204004b00000000", "04004b00000000")]
    public async Task NativeType4GoldenAndFullStateKeepDefaultIdentityAndCurrentActivation(bool enabled, string changedHex, string nestedHex)
    {
        var npc = OriginalPosture();
        // Test only the serializer's current value. This is not World authority
        // or a substitute for the separate full-life application integration.
        npc.GameDefaultPostureActiveLab = enabled;
        var changed = new PacketStream();
        new SCUnitModelPostureChangedPacket(npc, npc.AnimActionId, enabled).Write(changed);
        await Assert.That(Convert.ToHexStringLower(changed.GetBytes())).IsEqualTo(changedHex);
        var state = new PacketStream();
        UnitStateRelationSerializer.Write(state, new UnitStateWireContext(npc, BaseUnitType.Npc));
        await Assert.That(Convert.ToHexStringLower(state.GetBytes().AsSpan(^7))).IsEqualTo(nestedHex);
        await Assert.That(npc.AnimActionId).IsEqualTo(75u);
        await Assert.That(npc.ModelPostureType).IsEqualTo(ModelPostureType.ActorModelState);
    }

    [Test]
    public async Task ReplacedLifeGuardThrowsBeforePostureMutationOrBroadcast()
    {
        var npc = OriginalPosture();
        await Assert.That(() => GameNpcDefaultPostureLab.ApplyOriginal3484(npc, false,
            () => throw new InvalidOperationException("replaced full life"))).Throws<InvalidOperationException>();
        await Assert.That(npc.GameDefaultPostureActiveLab).IsTrue();
    }
}
