using System.Net;
using System.Net.Sockets;
using NetCoreServer;
using NLog;

namespace AAEmu.Commons.Network.Core;

public class Server(IPAddress address, int port, IBaseProtocolHandler protocolHandler)
    : TcpServer(address, port)
{
    private static Logger Logger { get; } = LogManager.GetCurrentClassLogger();
    private readonly object _sessionsSync = new();
    private readonly HashSet<Session> _sessions = [];

    public IBaseProtocolHandler GetHandler() => protocolHandler;

    protected override TcpSession CreateSession() => new Session(this);

    protected override void OnStarted()
    {
        Logger.Info($"TCP server listening start on {Endpoint}");
    }

    protected override void OnStopped()
    {
        Logger.Info("TCP server listener stopped!");
    }

    protected override void OnConnected(TcpSession session)
    {
        Logger.Info(
            $"Connect from {session.Socket.RemoteEndPoint} established, session id: {session.Id}");
        lock (_sessionsSync)
            _sessions.Add((Session)session);
    }

    protected override void OnDisconnected(TcpSession session)
    {
        Logger.Info($"Connect from session id: {session.Id} disconnected");
        lock (_sessionsSync)
            _sessions.Remove((Session)session);
    }

    protected override void OnError(SocketError error)
    {
        Logger.Error($"TCP server SocketError: {error}");
    }

    public Session GetSession(Func<Session, bool> func)
    {
        // Run caller predicates outside the lock: a predicate may close a peer.
        return GetSessions().SingleOrDefault(func);
    }

    public HashSet<Session> GetSessions()
    {
        lock (_sessionsSync)
            return new HashSet<Session>(_sessions);
    }

    public IEnumerable<Session> GetSessions(Func<Session, bool> func)
    {
        return GetSessions().Where(func);
    }
}
