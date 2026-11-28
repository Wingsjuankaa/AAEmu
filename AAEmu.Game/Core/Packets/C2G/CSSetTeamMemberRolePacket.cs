using AAEmu.Commons.Network;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Core.Network.Game;
using AAEmu.Game.Models.Game.Team;

namespace AAEmu.Game.Core.Packets.C2G;

public class CSSetTeamMemberRolePacket() : GamePacket(CSOffsets.CSSetTeamMemberRolePacket, 1)
{
    public override void Read(PacketStream stream)
    {
        var (teamId, memberId, role) = ReadBody(stream);
        if (memberId <= uint.MaxValue)
            TeamManager.Instance.SetTeamMemberRole(Connection.ActiveChar, teamId, (uint)memberId, role);
    }

    internal static (uint TeamId, ulong MemberId, MemberRole Role) ReadBody(PacketStream stream) =>
        (stream.ReadUInt32(), stream.ReadUInt64(), (MemberRole)stream.ReadByte());
}
