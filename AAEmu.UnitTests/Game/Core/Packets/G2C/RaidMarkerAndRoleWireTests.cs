using AAEmu.Commons.Network;
using AAEmu.Game.Core.Packets.C2G;
using AAEmu.Game.Core.Packets.G2C;
using AAEmu.Game.Models.Game.Team;

namespace AAEmu.UnitTests.Game.Core.Packets.G2C;

public class RaidMarkerAndRoleWireTests
{
    [Test]
    [Arguments(OverHeadMark.Number1, false, 0x12345678u, "1100000000000000017856341200000000")]
    [Arguments(OverHeadMark.Number2, true, 0x012345u, "110000000100000002452301")]
    [Arguments(OverHeadMark.Number1, false, 0u, "110000000000000000")]
    [Arguments(OverHeadMark.ResetAll, false, 0x12345678u, "11000000FEFFFFFF00")]
    public async Task MarkerResponse_WritesNativeTargetUnion(OverHeadMark index, bool isObjId, uint id, string expected)
    {
        var response = new SCOverHeadMarkerSetPacket(17, index, isObjId, id).Write(new PacketStream());
        await Assert.That(Convert.ToHexString(response.GetBytes())).IsEqualTo(expected);
    }

    [Test]
    [Arguments("1100000000000000018877665544332211", OverHeadMark.Number1, (byte)1, 0x1122334455667788UL)]
    [Arguments("110000000100000002452301", OverHeadMark.Number2, (byte)2, 0x012345UL)]
    [Arguments("11000000FEFFFFFF00", OverHeadMark.ResetAll, (byte)0, 0UL)]
    public async Task MarkerRequest_ReadsNativeTargetUnion(string hex, OverHeadMark index, byte type, ulong id)
    {
        var stream = new PacketStream(Convert.FromHexString(hex)) { StrictReads = true };
        var marker = CSSetOverHeadMarkerPacket.ReadBody(stream);
        await Assert.That(marker.TeamId).IsEqualTo(17u);
        await Assert.That(marker.Index).IsEqualTo(index);
        await Assert.That(marker.Type).IsEqualTo(type);
        await Assert.That(marker.TargetId).IsEqualTo(id);
        await Assert.That(stream.LeftBytes).IsEqualTo(0);
    }

    [Test]
    public async Task RoleRequest_ReadsRoleAfterAllEightIdentifierBytes()
    {
        const string hex = "11000000887766554433221104";
        var stream = new PacketStream(Convert.FromHexString(hex)) { StrictReads = true };
        var role = CSSetTeamMemberRolePacket.ReadBody(stream);
        await Assert.That(role.TeamId).IsEqualTo(17u);
        await Assert.That(role.MemberId).IsEqualTo(0x1122334455667788UL);
        await Assert.That(role.Role).IsEqualTo(MemberRole.RangedAttacker);
        await Assert.That(stream.LeftBytes).IsEqualTo(0);

        var response = new SCTeamMemberRoleChangedPacket(17, role.MemberId, role.Role).Write(new PacketStream());
        await Assert.That(Convert.ToHexString(response.GetBytes())).IsEqualTo(hex);
    }
}
