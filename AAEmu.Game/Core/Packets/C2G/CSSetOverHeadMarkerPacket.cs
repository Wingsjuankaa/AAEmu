using AAEmu.Commons.Network;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Core.Network.Game;
using AAEmu.Game.Core.Packets.G2C;
using AAEmu.Game.Models.Game.Team;

namespace AAEmu.Game.Core.Packets.C2G;

public class CSSetOverHeadMarkerPacket() : GamePacket(CSOffsets.CSSetOverHeadMarkerPacket, 1)
{
    public override void Read(PacketStream stream)
    {
        var (teamId, index, type, targetId) = ReadBody(stream);
        if (!Enum.IsDefined(index) || type > 2 || targetId > uint.MaxValue)
            return;

        var id = index == OverHeadMark.ResetAll ? 0u : (uint)targetId;
        var owner = Connection.ActiveChar;
        if (teamId > 0)
        {
            TeamManager.Instance.SetOverHeadMarker(owner, teamId, index, type, id);
        }
        else
        {
            owner.SendPacket(new SCOverHeadMarkerSetPacket(0, index, type == 2, id));
        }
    }

    internal static (uint TeamId, OverHeadMark Index, byte Type, ulong TargetId) ReadBody(PacketStream stream)
    {
        var teamId = stream.ReadUInt32();
        var index = (OverHeadMark)stream.ReadInt32();
        var type = stream.ReadByte();
        var targetId = type switch
        {
            1 => stream.ReadUInt64(),
            2 => stream.ReadBc(),
            _ => 0UL
        };
        return (teamId, index, type, targetId);
    }
}
