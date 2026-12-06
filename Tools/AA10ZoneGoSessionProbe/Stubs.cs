// Only the transport/logging surfaces are stubbed. The session registry and
// every method exercised by this probe are the linked production Server.cs.
namespace NetCoreServer
{
    public class TcpServer(System.Net.IPAddress address, int port)
    {
        public System.Net.EndPoint Endpoint { get; } = new System.Net.IPEndPoint(address, port);
        protected virtual TcpSession CreateSession() => throw new NotSupportedException();
        protected virtual void OnStarted() { }
        protected virtual void OnStopped() { }
        protected virtual void OnConnected(TcpSession session) { }
        protected virtual void OnDisconnected(TcpSession session) { }
        protected virtual void OnError(System.Net.Sockets.SocketError error) { }
    }
    public class EndpointSocket
    {
        public System.Net.EndPoint RemoteEndPoint { get; } = new System.Net.IPEndPoint(System.Net.IPAddress.Loopback, 1234);
    }
    public class TcpSession
    {
        public Guid Id { get; } = Guid.NewGuid();
        public EndpointSocket Socket { get; } = new();
    }
}
namespace NLog
{
    public class Logger { public void Info(string text) { } public void Error(string text) { } }
    public static class LogManager { public static Logger GetCurrentClassLogger() => new(); }
}
namespace AAEmu.Commons.Network
{
    public interface IBaseProtocolHandler { }
}
namespace AAEmu.Commons.Network.Core
{
    public class Session(Server server) : NetCoreServer.TcpSession
    {
        public Server Server { get; } = server;
    }
}
