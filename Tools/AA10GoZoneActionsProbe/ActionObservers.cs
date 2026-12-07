using System.Collections.Concurrent;
using System.Net;
using System.Net.Sockets;
using AAEmu.Commons.Network;
using AAEmu.Commons.Network.Core;
using AAEmu.Game.Core.Network.Connections;
using AAEmu.Game.Core.Packets.G2C;
using AAEmu.Game.Models.Game.Char;
using AAEmu.Game.Models.Game.NPChar;
using AAEmu.Game.Models.Game.World;

// A concrete Character/GameConnection and original writers/interest predicate.
// Only the final ISession transport is a packet-recording/failure seam. No login,
// ZoneLoaded, automatic regional client ingress or retail-client claim is made.
sealed class ActionObservers : IDisposable
{
    internal sealed class PacketSink(uint sessionId) : ISession
    {
        readonly ConcurrentQueue<byte[]> packets = new();
        public IPAddress Ip => IPAddress.Loopback;
        public uint SessionId => sessionId;
        public Socket Socket => null!;
        internal bool FailNextMovement;
        internal byte[][] Packets => packets.ToArray();
        internal byte[][] Movements => Packets.Where(IsMovement).ToArray();
        internal static bool IsMovement(byte[] p) => p.Length >= 8 && p[2] == 0xdd && p[3] == 1 &&
            System.Buffers.Binary.BinaryPrimitives.ReadUInt16LittleEndian(p.AsSpan(6)) == SCOffsets.SCUnitMovementsPacket;
        public void SendPacket(byte[] packet)
        {
            if (FailNextMovement && IsMovement(packet)) { FailNextMovement = false; throw new IOException("explicit client transport failure"); }
            if (packets.Count >= 1024) throw new IOException("observer packet budget");
            packets.Enqueue((byte[])packet.Clone());
        }
        public void AddAttribute(string name, object attribute) { }
        public object GetAttribute(string name) => null!;
        public void ClearAttribute(string name) { }
        public void Close() { }
    }
    internal sealed record Client(string Role, Character Character, PacketSink Sink);
    readonly List<Client> clients = [];
    readonly List<(Npc Npc, Character Character)> painted = [];
    bool disposed;
    internal IReadOnlyList<Client> Clients => clients;
    internal Client Near => clients.Single(c => c.Role == "near-painted");
    internal Client Far => clients.Single(c => c.Role == "far-pending");
    internal Client NotReady => clients.Single(c => c.Role == "not-ready");
    internal Client OtherWorld => clients.Single(c => c.Role == "other-world");
    static Character Player(WorldInstance world, PacketSink sink, uint objId)
    {
        // The accepted initializer's helper creates real Character components.
        // Its constant-id packet sink is NOT registered/used for fanout.
        var player = OriginalGameFixtures.Player(world, new OriginalGameFixtures.PacketCapture(), objId);
        player.Transform.InstanceId = world.Id; // public original setter; helper's7 is not assumed for copy8.
        player.Connection = new GameConnection(sink) { ActiveChar = player, EncryptionActive = false };
        return player;
    }
    internal ActionObservers(WorldInstance world, WorldInstance otherWorld, Npc npc)
    {
        try
        {
        var position = npc.Transform.World.Position;
        foreach (var (role, scope, ready, distance) in new[] {
            ("near-painted", world, true, 1f),
            ("far-pending", world, true, MathF.Sqrt(npc.MirrorStreamAoiRadiusSq) + 100f),
            ("not-ready", world, false, 1f),
            ("other-world", otherWorld, true, 1f) })
        {
            var sink = new PacketSink((uint)(0x770001 + clients.Count));
            var player = Player(scope, sink, (uint)(0x700001 + clients.Count));
            player.Transform.Local.SetPosition(position.X + distance, position.Y, position.Z);
            // Characters are provisioned observers, not gameplay admissions.
            // No Show/Finalize on the Character (which would invoke productive managers).
            if (ready) player.ArmMirrorNpcStream();
            GameConnectionTable.Instance.AddConnection(player.Connection);
            if (!ReferenceEquals(GameConnectionTable.Instance.GetConnection(sink.SessionId), player.Connection))
                throw new InvalidOperationException("observer session IDs require one exact private cohort");
            clients.Add(new(role, player, sink));
        }
        foreach (var client in clients.Where(c => ReferenceEquals(c.Character.ParentWorld, world)))
        {
            painted.Add((npc, client.Character));
            npc.AddVisibleObject(client.Character); // original distance/readiness/paint path; rollback even if it throws midway.
        }
        }
        catch (Exception original)
        {
            try { Dispose(); }
            catch (Exception cleanup) { throw new AggregateException("observer construction and cleanup failed", original, cleanup); }
            throw;
        }
    }
    internal object[] Summary() => clients.Select(c => (object)new { c.Role, c.Character.ObjId,
        runtime_world_id = c.Character.ParentWorld.Id, ready = c.Character.MirrorNpcStreamReady,
        streamed_ids = c.Character.MirrorNpcStatesSentIds.Keys.Order().ToArray(),
        packets = c.Sink.Packets.Select(Convert.ToHexString).ToArray(), movements = c.Sink.Movements.Length }).ToArray();
    public void Dispose()
    {
        if (disposed) return; disposed = true;
        var failures = new List<Exception>();
        foreach (var pair in painted)
            try { pair.Npc.RemoveVisibleObject(pair.Character); } catch (Exception e) { failures.Add(e); }
        foreach (var client in clients)
        {
            try
            {
                if (ReferenceEquals(GameConnectionTable.Instance.GetConnection(client.Sink.SessionId), client.Character.Connection))
                    GameConnectionTable.Instance.RemoveConnection(client.Sink.SessionId);
            }
            catch (Exception e) { failures.Add(e); }
            try { client.Character.ResetMirrorNpcStreaming(); } catch (Exception e) { failures.Add(e); }
        }
        painted.Clear(); clients.Clear();
        if (failures.Count > 0) throw new AggregateException("observer cleanup failed after all connections were attempted", failures);
    }
}
