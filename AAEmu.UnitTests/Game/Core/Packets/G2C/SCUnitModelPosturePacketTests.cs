using AAEmu.Commons.Network;
using AAEmu.Game.Core.Network.Game;
using AAEmu.Game.Core.Packets.G2C;
using AAEmu.Game.Core.Packets.G2C.UnitState;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.Units;

namespace AAEmu.UnitTests.Game.Core.Packets.G2C;

public class SCUnitModelPosturePacketTests
{
    [Test]
    public async Task QualifiedSourceActionRechecksLifeAndKeepsOriginalWireWithoutTemplateSwitch()
    {
        var npc=new RecordingNpc { ObjId=0x123456,TemplateId=5329,Template=new NpcTemplate {
            Id=5329,NpcPostureSetId=99,NpcPostureSets=[new NpcPosture {
                NpcPostureSetId=99,AnimActionId=133,TalkAnim="fist_pos_stn_readbook_talk" }] }};
        var checks=0;
        await Assert.That(()=>GameNpcDefaultPostureLab.ApplyQualifiedDefaultPosture(npc,133,false,
            ()=>throw new InvalidOperationException("replaced source/life"))).Throws<InvalidOperationException>();
        await Assert.That(npc.Packets.Count).IsEqualTo(0);
        await Assert.That(()=>GameNpcDefaultPostureLab.ApplyQualifiedDefaultPosture(npc,0,false,()=>checks++)).Throws<InvalidOperationException>();
        await Assert.That(()=>GameNpcDefaultPostureLab.ApplyQualifiedDefaultPosture(npc,75,false,()=>checks++)).Throws<InvalidOperationException>();
        await Assert.That(npc.GameDefaultPostureActiveLab).IsTrue();
        await Assert.That(GameNpcDefaultPostureLab.ApplyQualifiedDefaultPosture(npc,133,true,()=>checks++)).IsFalse();
        await Assert.That(npc.Packets.Count).IsEqualTo(0);
        foreach(var enabled in new[]{false,false,true}){
            var before=checks;
            await Assert.That(GameNpcDefaultPostureLab.ApplyQualifiedDefaultPosture(npc,133,enabled,()=>checks++)).IsTrue();
            await Assert.That(checks).IsEqualTo(before+2);
            var packet=new PacketStream();npc.Packets[^1].Write(packet);
            await Assert.That(Convert.ToHexStringLower(packet.GetBytes())).IsEqualTo("563412040085000000"+(enabled?"01":"00"));
        }
        await Assert.That(npc.AnimActionId).IsEqualTo(133u);
    }
    private sealed class RecordingNpc : Npc
    {
        public List<GamePacket> Packets { get; } = [];
        public override void BroadcastPacket(GamePacket packet, bool self) => Packets.Add(packet);
    }

    private static RecordingNpc OriginalPosture(uint templateId = 3484)
    {
        var posture = templateId switch
        {
            7669 => new NpcPosture { NpcPostureSetId = 5, AnimActionId = 50, TalkAnim = "" },
            502 => new NpcPosture { NpcPostureSetId = 209, AnimActionId = 213, TalkAnim = "fist_pos_priest_resurrection_talk" },
            3484 => new NpcPosture { NpcPostureSetId = 49, AnimActionId = 75, TalkAnim = "fist_pos_sit_crouch_gang_talk" },
            3529 => new NpcPosture { NpcPostureSetId = 63, AnimActionId = 69, TalkAnim = "fist_pos_stn_soldier_archer_talk" },
            7651 => new NpcPosture { NpcPostureSetId = 53, AnimActionId = 70, TalkAnim = "fist_pos_sit_crouch_investigation_talk" },
            _ => throw new ArgumentOutOfRangeException(nameof(templateId))
        };
        return new RecordingNpc
        {
            ObjId = 0x123456, TemplateId = templateId,
            Template = new NpcTemplate { Id = templateId, NpcPostureSetId = (int)posture.NpcPostureSetId, NpcPostureSets = [posture] }
        };
    }

    private static RecordingNpc OriginalAbsentPosture() => new()
    {
        ObjId = 0x123456, TemplateId = 3597, ModelId = 10,
        Template = new NpcTemplate { Id = 3597, ModelId = 10, NpcPostureSetId = 0, NpcPostureSets = [] }
    };

    [Test]
    [Arguments(true)]
    [Arguments(false)]
    public async Task NoAuthoredPostureSerializesOnlyNoneAndLootedRegardlessOfInactiveAnimationFlag(bool existingFlag)
    {
        var npc = OriginalAbsentPosture();
        npc.GameDefaultPostureActiveLab = existingFlag; // Serializer fixture only, not a World pose assignment.
        await Assert.That(npc.AnimActionId).IsEqualTo(0u);
        await Assert.That(npc.ModelPostureType).IsEqualTo(ModelPostureType.None);
        var nested = new PacketStream();
        Unit.ModelPosture(nested, npc, npc.AnimActionId, npc.GameDefaultPostureActiveLab);
        await Assert.That(Convert.ToHexStringLower(nested.GetBytes())).IsEqualTo("0000");
        var state = new PacketStream();
        UnitStateRelationSerializer.Write(state, new UnitStateWireContext(npc, BaseUnitType.Npc));
        var positive = new PacketStream();
        UnitStateRelationSerializer.Write(positive, new UnitStateWireContext(OriginalPosture(), BaseUnitType.Npc));
        await Assert.That(state.GetBytes().Length).IsEqualTo(positive.GetBytes().Length - 5);
        await Assert.That(state.GetBytes().AsSpan(0, state.GetBytes().Length - 2)
            .SequenceEqual(positive.GetBytes().AsSpan(0, positive.GetBytes().Length - 7))).IsTrue();
        await Assert.That(Convert.ToHexStringLower(state.GetBytes().AsSpan(^2))).IsEqualTo("0000");
        await Assert.That(npc.Packets.Count).IsEqualTo(0);
    }

    [Test]
    [Arguments(true)]
    [Arguments(false)]
    public async Task PositivePostureApplicationRejectsAbsentSourceBeforeMutationAndBroadcast(bool requestedEnabled)
    {
        var npc = OriginalAbsentPosture();
        var checks = 0;
        await Assert.That(() => GameNpcDefaultPostureLab.ApplyKnownHoldPosition(npc, requestedEnabled, () => checks++))
            .Throws<InvalidOperationException>();
        await Assert.That(checks).IsEqualTo(1);
        await Assert.That(npc.GameDefaultPostureActiveLab).IsTrue();
        await Assert.That(npc.ModelPostureType).IsEqualTo(ModelPostureType.None);
        await Assert.That(npc.Packets.Count).IsEqualTo(0);
        await Assert.That(() => GameNpcDefaultPostureLab.ApplyOriginal3484(npc, requestedEnabled, () => { }))
            .Throws<InvalidOperationException>();
        await Assert.That(npc.GameDefaultPostureActiveLab).IsTrue();
        await Assert.That(npc.Packets.Count).IsEqualTo(0);
    }

    [Test]
    [Arguments(3484u, 75u, true, "56341204004b00000001", "04004b00000001")]
    [Arguments(3484u, 75u, false, "56341204004b00000000", "04004b00000000")]
    [Arguments(3529u, 69u, true, "56341204004500000001", "04004500000001")]
    [Arguments(3529u, 69u, false, "56341204004500000000", "04004500000000")]
    [Arguments(7651u, 70u, true, "56341204004600000001", "04004600000001")]
    [Arguments(7651u, 70u, false, "56341204004600000000", "04004600000000")]
    [Arguments(502u, 213u, true, "5634120400d500000001", "0400d500000001")]
    [Arguments(502u, 213u, false, "5634120400d500000000", "0400d500000000")]
    [Arguments(7669u, 50u, true, "56341204003200000001", "04003200000001")]
    [Arguments(7669u, 50u, false, "56341204003200000000", "04003200000000")]
    public async Task NativeType4GoldenAndFullStateKeepDefaultIdentityAndCurrentActivation(uint templateId, uint action, bool enabled, string changedHex, string nestedHex)
    {
        var npc = OriginalPosture(templateId);
        // Test only the serializer's current value. This is not World authority
        // or a substitute for the separate full-life application integration.
        npc.GameDefaultPostureActiveLab = enabled;
        var changed = new PacketStream();
        new SCUnitModelPostureChangedPacket(npc, npc.AnimActionId, enabled).Write(changed);
        await Assert.That(Convert.ToHexStringLower(changed.GetBytes())).IsEqualTo(changedHex);
        var state = new PacketStream();
        UnitStateRelationSerializer.Write(state, new UnitStateWireContext(npc, BaseUnitType.Npc));
        await Assert.That(Convert.ToHexStringLower(state.GetBytes().AsSpan(^7))).IsEqualTo(nestedHex);
        await Assert.That(npc.AnimActionId).IsEqualTo(action);
        await Assert.That(npc.ModelPostureType).IsEqualTo(ModelPostureType.ActorModelState);
    }

    [Test]
    [Arguments(3484u)]
    [Arguments(3529u)]
    [Arguments(7651u)]
    [Arguments(502u)]
    [Arguments(7669u)]
    public async Task ReplacedLifeGuardThrowsBeforePostureMutationOrBroadcast(uint templateId)
    {
        var npc = OriginalPosture(templateId);
        await Assert.That(() => GameNpcDefaultPostureLab.ApplyKnownHoldPosition(npc, false,
            () => throw new InvalidOperationException("replaced full life"))).Throws<InvalidOperationException>();
        await Assert.That(npc.GameDefaultPostureActiveLab).IsTrue();
        await Assert.That(npc.Packets.Count).IsEqualTo(0);
    }

    [Test]
    [Arguments(3484u)]
    [Arguments(3529u)]
    [Arguments(7651u)]
    [Arguments(502u)]
    [Arguments(7669u)]
    public async Task KnownDefaultAppliesOriginalNoOpAndRepeatedDisableWithMatchingFullState(uint templateId)
    {
        var npc = OriginalPosture(templateId);
        var checks = 0;
        await Assert.That(GameNpcDefaultPostureLab.ApplyKnownHoldPosition(npc, true, () => checks++)).IsFalse();
        await Assert.That(checks).IsEqualTo(1);
        await Assert.That(npc.Packets.Count).IsEqualTo(0);
        foreach (var enabled in new[] { false, false, true })
        {
            var before = checks;
            await Assert.That(GameNpcDefaultPostureLab.ApplyKnownHoldPosition(npc, enabled, () => checks++)).IsTrue();
            await Assert.That(checks).IsEqualTo(before + 2);
            await Assert.That(npc.GameDefaultPostureActiveLab).IsEqualTo(enabled);
            var changed = new PacketStream();
            npc.Packets[^1].Write(changed);
            var state = new PacketStream();
            UnitStateRelationSerializer.Write(state, new UnitStateWireContext(npc, BaseUnitType.Npc));
            await Assert.That(Convert.ToHexStringLower(changed.GetBytes().AsSpan(3)))
                .IsEqualTo(Convert.ToHexStringLower(state.GetBytes().AsSpan(^7)));
        }
        await Assert.That(npc.Packets.Count).IsEqualTo(3);
        await Assert.That(GameNpcDefaultPostureLab.ApplyKnownHoldPosition(npc, true, () => checks++)).IsFalse();
        await Assert.That(npc.Packets.Count).IsEqualTo(3);
        // A fresh life starts active even if another object with the same ID was disabled.
        GameNpcDefaultPostureLab.ApplyKnownHoldPosition(npc, false, () => checks++);
        await Assert.That(OriginalPosture(templateId).GameDefaultPostureActiveLab).IsTrue();
    }

    [Test]
    [Arguments(3484u)]
    [Arguments(3529u)]
    [Arguments(7651u)]
    [Arguments(502u)]
    [Arguments(7669u)]
    public async Task UnknownOrMismatchedActionIsRejectedWithoutMutationOrBroadcast(uint templateId)
    {
        var npc = OriginalPosture(templateId);
        npc.Template.NpcPostureSets[0].AnimActionId = templateId == 3484 ? 69u : 75u;
        await Assert.That(() => GameNpcDefaultPostureLab.ApplyKnownHoldPosition(npc, false, () => { })).Throws<InvalidOperationException>();
        await Assert.That(npc.GameDefaultPostureActiveLab).IsTrue();
        await Assert.That(npc.Packets.Count).IsEqualTo(0);
        npc.TemplateId = npc.Template.Id = 999999;
        await Assert.That(() => GameNpcDefaultPostureLab.ApplyKnownHoldPosition(npc, false, () => { })).Throws<InvalidOperationException>();
        await Assert.That(npc.GameDefaultPostureActiveLab).IsTrue();
        await Assert.That(npc.Packets.Count).IsEqualTo(0);
    }

    [Test]
    public async Task Original3484WrapperKeepsItsOriginalScope()
    {
        var original = OriginalPosture();
        await Assert.That(GameNpcDefaultPostureLab.ApplyOriginal3484(original, false, () => { })).IsTrue();
        foreach (var templateId in new[] { 3529u, 7651u, 502u })
        {
            var npc = OriginalPosture(templateId);
            await Assert.That(() => GameNpcDefaultPostureLab.ApplyOriginal3484(npc, false, () => { })).Throws<InvalidOperationException>();
            await Assert.That(npc.GameDefaultPostureActiveLab).IsTrue();
            await Assert.That(npc.Packets.Count).IsEqualTo(0);
        }
    }
}
