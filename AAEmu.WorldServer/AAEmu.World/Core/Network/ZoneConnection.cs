using AAEmu.Commons.Network;
using AAEmu.Commons.Network.Core;
using AAEmu.World.Core.Packets;
using AAEmu.World.Core.Zone;
using AAEmu.World.Core.Relay.GoActors;

namespace AAEmu.World.Core.Network;

public class ZoneConnection
{
    private readonly ISession _session;
    private GoZoneBackendReservation? _goSelection;
    private int _goClosing;
    private Func<ZoneConnection, GoZoneBackendKey, GoZoneBackendReservation>? _goJoinSelector;
    private ZoneConnectionState _state = ZoneConnectionState.Connected;
    internal bool GoBackendClosing => Volatile.Read(ref _goClosing) != 0;
    public GoZoneBackendReservation? GoBackendSelection => Volatile.Read(ref _goSelection);
    public bool IsGoBackendSelected => GoBackendSelection != null || _goJoinSelector != null;
    internal void SetGoJoinSelector(Func<ZoneConnection, GoZoneBackendKey, GoZoneBackendReservation> selector)
        => _goJoinSelector = selector;
    internal GoZoneBackendReservation? ResolveGoJoin(uint zoneId, uint instanceId)
    {
        if (_goJoinSelector == null) return null;
        if (ZoneId != zoneId || InstanceId != instanceId || State != ZoneConnectionState.Connected || GoBackendSelection != null)
            throw new InvalidOperationException("Opt-in Join is single-use and requires the exact decoded key");
        var reservation = _goJoinSelector(this, new(zoneId, instanceId));
        if (reservation.Key != new GoZoneBackendKey(zoneId, instanceId))
            throw new InvalidOperationException("Join selector returned a different reservation key");
        return reservation;
    }
    public bool AllowsLegacyMutation => !IsGoBackendSelected &&
        !(ZoneSession.Instance.GoBackends?.IsLegacyKeyFenced(new(ZoneId, InstanceId)) ?? false);
    internal bool SelectGoBackend(GoZoneBackendReservation reservation)
        => Interlocked.CompareExchange(ref _goSelection, reservation, null) == null;

    public uint Id => _session.SessionId;
    public string Ip => _session.Ip.ToString();
    public DateTime ConnectedAtUtc { get; } = DateTime.UtcNow;
    public DateTime? JoinedAtUtc { get; set; }
    public DateTime? LoadedAtUtc { get; set; }
    public DateTime? LastHeartbeatAtUtc { get; set; }
    public PacketStream? LastPacket { get; set; }
    public ZoneConnectionState State
    {
        get => _state;
        set
        {
            if (IsGoBackendSelected && value == ZoneConnectionState.ZoneLoaded)
                throw new InvalidOperationException("Combined Go backend does not admit ZoneLoaded");
            _state = value;
        }
    }
    /// <summary>Zone key from ZWJoin.id (e.g. 129 = w_gweonid_forest_1).</summary>
    public uint ZoneId { get; set; }
    /// <summary>ZWJoin.iid — 0 = main-world default; non-zero reserved for instances.</summary>
    public uint InstanceId { get; set; }
    public UnitRegistry Units { get; } = new();
    public ZoneNpcLifetime NpcLifetime { get; } = new();

    public ZoneConnection(ISession session)
    {
        _session = session;
    }

    public void SendPacket(ZonePacket packet) => SendRaw(packet.Encode());

    public void SendRaw(byte[] data)
    {
        if (!IsGoBackendSelected) { _session.SendPacket(data); return; }
        if (_session is not Session actual || !actual.SendAsync(data))
            throw new IOException("Combined backend normal transport rejected send");
    }

    public void Close()
    {
        if (IsGoBackendSelected)
        {
            if (Interlocked.Exchange(ref _goClosing, 1) != 0) return;
            GoBackendSelection?.Registry.NormalLost(this, "normal connection closing");
        }
        _session.Close();
    }
}
