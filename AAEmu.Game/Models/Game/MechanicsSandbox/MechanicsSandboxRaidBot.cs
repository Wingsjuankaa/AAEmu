using System.Net;
using System.Net.Sockets;
using AAEmu.Commons.Network;
using AAEmu.Commons.Network.Core;
using AAEmu.Game.Core.Managers;
using AAEmu.Game.Core.Managers.Id;
using AAEmu.Game.Core.Managers.World;
using AAEmu.Game.Core.Network.Connections;
using AAEmu.Game.Core.Packets.G2C;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.Items;
using AAEmu.Game.Models.Game.Items.Containers;
using AAEmu.Game.Models.Game.Skills;
using AAEmu.Game.Models.Game.Team;
using AAEmu.Game.Models.Game.Units;
using AAEmu.Game.Models.Game.Units.Static;
using AAEmu.Game.Models.Game.World;
using AAEmu.Game.Models.Game.World.Transform;

namespace AAEmu.Game.Models.Game.MechanicsSandbox;

/// <summary>A transient raid participant with a local packet receiver and no login or character save.</summary>
internal sealed class MechanicsSandboxRaidBot : Character
{
    // Outside CharacterIdManager's allocation range. Each sandbox supports one active raid bot.
    private const uint BotCharacterId = 0x01000000;
    private readonly PacketReceiver _receiver;
    private AAEmu.Game.Models.Game.Team.Team _team;

    private MechanicsSandboxRaidBot(Character owner) : base(owner.ModelParams.Clone())
    {
        Id = BotCharacterId;
        Name = "Bot de raid";
        Race = owner.Race;
        Gender = owner.Gender;
        ModelId = owner.ModelId;
        Level = owner.Level;
        IsInGlobalWorld = owner.IsInGlobalWorld;
        Faction = owner.Faction;
        OriginFaction = owner.OriginFaction;
        Ability1 = Ability2 = Ability3 = AbilityType.None;
        Abilities = new CharacterAbilities(this);
        Skills = new CharacterSkills(this);
        Appellations = new CharacterAppellations(this);
        VisualOptions = new CharacterVisualOptions();
        Equipment = new ItemContainer(Id, SlotType.Equipment, false, this);
        LocalPingPosition = new WorldSpawnPosition();
        ParentWorld = owner.ParentWorld;
        // No login, native zone transfer or zone-chat subscription runs for this actor.
        Transform.KeepZoneQuietly(owner.Transform.ZoneId);
        var pose = owner.Transform.World;
        var point = pose.Position;
        var heading = pose.Rotation.Z;
        var x = point.X + 2f * MathF.Cos(heading);
        var y = point.Y + 2f * MathF.Sin(heading);
        if (WorldManager.Instance.GetZoneId(ParentWorld.Template, x, y) != Transform.ZoneId)
        {
            x = point.X;
            y = point.Y;
        }
        var floor = TerrainFloor.SampleHeightmap(ParentWorld, x, y);
        var z = floor != 0f && MathF.Abs(floor - point.Z) <= TerrainFloor.NearBandMetres ? floor : point.Z;
        Transform.Local.SetPosition(x, y, z, 0f, 0f, heading + MathF.PI);
        ObjId = ObjectIdManager.Instance.GetNextId();
        _receiver = new PacketReceiver(ObjId);
        Connection = new GameConnection(_receiver) { ActiveChar = this };
    }

    // This actor is for team diagnostics. Combat would require a native Zone actor.
    public override void ReduceCurrentHp(BaseUnit attacker, int value,
        KillReason killReason = KillReason.Damage, DamageType damageType = DamageType.Melee) { }

    public static MechanicsSandboxRaidBot Add(Character owner)
    {
        var teams = TeamManager.Instance;
        if (teams.GetActiveTeamByUnit(owner.Id) != null)
            throw new InvalidOperationException("Sal de la raid o del grupo actual antes de crear la raid de prueba.");

        var bot = new MechanicsSandboxRaidBot(owner);
        try
        {
            bot.Hp = bot.MaxHp;
            bot.Mp = bot.MaxMp;
            bot.IsOnline = true;
            bot.Spawn();
            if (!teams.TryAddRecruitedMember(owner, bot, MemberRole.Undecided))
                throw new InvalidOperationException("No se pudo crear la raid de prueba.");
            bot._team = teams.GetActiveTeamByUnit(bot.Id);
            return bot;
        }
        catch
        {
            bot.Remove(owner);
            throw;
        }
    }

    public void Remove(Character owner)
    {
        try
        {
            var teams = TeamManager.Instance;
            var team = teams.GetActiveTeamByUnit(Id) ?? _team;
            if (team != null && ReferenceEquals(teams.GetActiveTeam(team.Id), team))
            {
                if (team.IsMember(Id))
                    teams.LeaveTeam(this, (int)team.Id);
                if (team.OwnerId == owner.Id && team.MembersCount() == 1)
                    teams.DismissTeam(owner, (int)team.Id);
            }
        }
        finally
        {
            Delete();
            IsOnline = false;
            Connection = null;
            ObjectIdManager.Instance.ReleaseId(ObjId);
        }
    }

    public bool ChangeRole(MemberRole role)
    {
        var teams = TeamManager.Instance;
        if (_team == null || !ReferenceEquals(teams.GetActiveTeamByUnit(Id), _team))
            return false;
        teams.SetTeamMemberRole(this, _team.Id, Id, role);
        return true;
    }

    public bool MarkOwner(Character owner)
    {
        var teams = TeamManager.Instance;
        if (_team is not { IsParty: false } || _team.OwnerId != owner.Id || _team.MembersCount() != 2 ||
            !ReferenceEquals(teams.GetActiveTeamByUnit(Id), _team))
            return false;

        if (!_team.IsOfficer(Id))
            teams.MakeTeamOfficer(owner, (int)_team.Id, Id);
        if (!_team.IsOfficer(Id))
            return false;

        teams.SetOverHeadMarker(this, _team.Id, OverHeadMark.Number1, 1, owner.Id);
        return true;
    }

    public object Snapshot()
    {
        var team = TeamManager.Instance.GetActiveTeamByUnit(Id);
        return new
        {
            Id,
            ObjId,
            Name,
            TeamId = team?.Id,
            IsRaid = team is { IsParty: false },
            Members = team?.Members.Where(member => member?.Character != null)
                .Select(member => new { member.Character.Id, member.Character.Name, Role = member.Role.ToString() }).ToArray(),
            Received = _receiver.Snapshot()
        };
    }

    private sealed class PacketReceiver(uint sessionId) : ISession
    {
        private readonly Queue<Receipt> _received = new();
        private int _sequence;

        public uint SessionId { get; } = sessionId;
        public IPAddress Ip => IPAddress.Loopback;
        public Socket Socket => null;
        public void AddAttribute(string name, object attribute) { }
        public object GetAttribute(string name) => null;
        public void ClearAttribute(string name) { }
        public void Close() { }

        public void SendPacket(byte[] packet)
        {
            var stream = new PacketStream(packet);
            if (stream.ReadUInt16() != packet.Length - sizeof(ushort) ||
                stream.ReadByte() != 0xdd || stream.ReadByte() != 1)
                return;
            stream.ReadUInt16(); // CRC and counter
            var opcode = stream.ReadUInt16();
            if (opcode is not (SCOffsets.SCOverHeadMarkerSetPacket or SCOffsets.SCTeamMemberRoleChangedPacket))
                return;

            var body = stream.ReadBytes(stream.LeftBytes);
            lock (_received)
            {
                if (_received.Count >= 16)
                    _received.Dequeue();
                _received.Enqueue(new Receipt(++_sequence, $"0x{opcode:X3}", Convert.ToHexString(body)));
            }
        }

        public Receipt[] Snapshot()
        {
            lock (_received)
                return _received.ToArray();
        }

        public sealed record Receipt(int Sequence, string Opcode, string BodyHex);
    }
}
