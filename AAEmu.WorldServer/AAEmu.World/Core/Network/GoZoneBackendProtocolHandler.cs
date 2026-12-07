#nullable enable
using AAEmu.Commons.Network.Core;
using AAEmu.World.Core.Relay;
using AAEmu.World.Core.Relay.GoActors;
using AAEmu.World.Core.Zone;
using System.Net.Sockets;
using System.Net;
using NetCoreServer;
using AAEmu.Commons.Network;
using AAEmu.World.Core.Packets.Zw;

namespace AAEmu.World.Core.Network;

// Opt-in wrapper only; original Join/bootstrap bodies and packet dispatch are
// executed from the inherited handler. No global Program installation.
public sealed class GoZoneBackendProtocolHandler(GoZoneBackendRegistry registry,
    Func<ZoneConnection, GoZoneBackendKey, GoZoneBackendReservation> select) : ZoneProtocolHandler
{
    private readonly object _gate = new();
    private sealed class ConnectionState(ZoneConnection connection)
    {
        internal readonly ZoneConnection Connection = connection;
        internal readonly object ReceiveGate = new();
        internal PacketStream? Pending;
        internal bool Closed, Receiving;
    }
    private const int MaxFrameBytes = ushort.MaxValue + sizeof(ushort);
    private readonly Dictionary<ISession, ConnectionState> _connections = new(ReferenceEqualityComparer.Instance);
    private readonly ZoneSession _sessions = ZoneSession.Instance;

    public Server CreateServer(IPAddress address, int port)
    {
        if (!IPAddress.IsLoopback(address) || port is < 1024 or > 65535)
            throw new ArgumentOutOfRangeException(nameof(port), "Explicit lab loopback listener required");
        return new BackendServer(address, port, this);
    }
    private sealed class BackendServer(IPAddress address, int port, GoZoneBackendProtocolHandler handler)
        : Server(address, port, handler)
    {
        protected override void OnConnected(TcpSession session)
        {
            try { base.OnConnected(session); }
            catch (ObjectDisposedException) { handler.OnDisconnect((Session)session); return; }
            handler.TransportConnected((Session)session);
        }
    }

    public bool TryGetConnection(ISession exactSession, out ZoneConnection connection)
    {
        lock (_gate)
        {
            if (_connections.TryGetValue(exactSession, out var state)) { connection = state.Connection; return true; }
            connection = null!; return false;
        }
    }

    public override void OnConnect(ISession session)
    {
        try
        {
            var connection = new ZoneConnection(session);
            connection.SetGoJoinSelector((exact, key) =>
            {
                var selected = select(exact, key);
                if (!ReferenceEquals(selected.Registry, registry)) throw new InvalidOperationException("Wrong backend registry");
                return selected;
            });
            lock (_gate)
            {
                if (_connections.Count >= 1024 || !_connections.TryAdd(session, new(connection)))
                    throw new InvalidOperationException("Go backend connection budget/identity");
            }
            _sessions.Add(connection);
        }
        catch
        {
            // Commons may still be in OnConnecting. Shutdown gives the peer
            // EOF without disposing the socket used by its endpoint logger.
            try { session.Socket?.Shutdown(SocketShutdown.Both); } catch { }
            lock (_gate) _connections.Remove(session);
        }
    }
    // The normal listener must call this AFTER Commons.Server.OnConnected has
    // finished endpoint logging. Early rejection only Shutdowns, not Dispose.
    public void TransportConnected(ISession session)
    {
        if (!TryGetConnection(session, out _))
            ThreadPool.QueueUserWorkItem(_ => { try { session.Close(); } catch { } });
    }
    public override void OnReceive(ISession session, byte[] buf, int offset, int bytes)
    {
        ConnectionState? state;
        lock (_gate) _connections.TryGetValue(session, out state);
        if (state == null) { session.Close(); return; }
        try
        {
            lock (state.ReceiveGate)
            {
                if (state.Receiving) throw new InvalidOperationException("Reentrant normal Receive");
                state.Receiving = true;
                try
                {
                    if (buf == null || offset < 0 || bytes < 0 || offset > buf.Length || bytes > buf.Length - offset)
                        throw new InvalidOperationException("Normal receive range");
                    while (bytes > 0)
                    {
                        CheckReceiveCurrent(state);
                        var stream = state.Pending ?? new PacketStream();
                        var take = Math.Min(bytes, MaxFrameBytes - stream.Count);
                        if (take <= 0) throw new InvalidOperationException("Normal pending frame exceeds profile bound");
                        stream.Insert(stream.Count, buf, offset, take); offset += take; bytes -= take;
                        PacketStream? pending = stream;
                        state.Pending = null;
                        while (pending is { Count: > 0 })
                        {
                            var result = LengthPrefixedFrames.TryTake(ref pending, LengthPrefixedFrames.MinOpcodePayloadBytes, out var frame);
                            if (result == LengthPrefixedFrameResult.NeedMore) { state.Pending = pending; break; }
                            if (result != LengthPrefixedFrameResult.GotFrame)
                                throw new InvalidOperationException("Malformed normal length prefix");
                            CheckReceiveCurrent(state);
                            frame!.ReadUInt16();
                            var opcode = frame.ReadUInt16();
                            if (opcode is not (ZwOpcodes.Join or ZwOpcodes.Heartbeat or ZwOpcodes.SpawnNpc))
                                throw new InvalidOperationException("Normal opcode outside bootstrap/population profile");
                            var fullFrame = frame.GetBytes();
                            // Original parser/Join sees only complete allowed
                            // frames. Its LastPacket is never our pending buffer.
                            using (_sessions.UseExactConnection(state.Connection))
                                base.OnReceive(session, fullFrame, 0, fullFrame.Length);
                        }
                    }
                }
                finally { state.Receiving = false; }
            }
        }
        catch
        {
            lock (state.ReceiveGate) { state.Pending = null; state.Closed = true; }
            state.Connection.Close();
        }
    }
    private void CheckReceiveCurrent(ConnectionState state)
    {
        var exact = state.Connection;
        if (state.Closed || exact.GoBackendClosing || !ReferenceEquals(_sessions.GetUnscoped(exact.Id), exact) ||
            (exact.GoBackendSelection is { } selected && !selected.Registry.AllowsReceive(selected, exact)))
            throw new InvalidOperationException("Stale/revoked normal session or backend reservation");
    }
    public override void OnDisconnect(ISession session)
    {
        ConnectionState? state;
        lock (_gate) _connections.Remove(session, out state);
        if (state == null) return;
        lock (state.ReceiveGate) { state.Closed = true; state.Pending = null; }
        var exact = state.Connection;
        // This opt-in profile never sends legacy ZoneLoaded/player admission.
        // Original disconnect resets by logical key and would touch a newer
        // generation; exact removal and owner teardown replace that path.
        _sessions.RemoveExact(exact);
        exact.GoBackendSelection?.Registry.NormalLost(exact, "exact normal socket disconnected");
    }
}
