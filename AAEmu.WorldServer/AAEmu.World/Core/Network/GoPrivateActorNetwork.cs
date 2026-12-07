using System.Net;
using AAEmu.Commons.Network.Core;
using AAEmu.World.Core.Relay.GoActors;
using NetCoreServer;

namespace AAEmu.World.Core.Network;

// Explicit private host; no Program startup/config hook or legacy registration.
public sealed class GoPrivateActorNetwork : IDisposable
{
    private sealed class PrivateServer(IPAddress address, int port, GoPrivateActorFrontend frontend) : Server(address, port, frontend)
    {
        protected override void OnConnected(TcpSession session)
        {
            try { base.OnConnected(session); }
            catch (ObjectDisposedException)
            {
                // Stop may disconnect an accepted socket before the framework
                // delivers this callback. Commons logs RemoteEndPoint here.
                frontend.OnDisconnect((Session)session); return;
            }
            frontend.TransportConnected((Session)session);
        }
    }
    private readonly Server _server;
    private readonly object _gate = new();
    private bool _started, _stopped;
    public GoPrivateActorFrontend Frontend { get; }
    public GoPrivateActorNetwork(IPAddress address, int port, GoPrivateActorDirectory directory, GoPrivateActorOptions? options = null)
    {
        if (!IPAddress.IsLoopback(address) || port is < 1024 or > 65535) throw new ArgumentOutOfRangeException(nameof(port), "private explicit loopback endpoint required");
        Frontend = new GoPrivateActorFrontend(directory, options);
        _server = new PrivateServer(address, port, Frontend);
    }
    public void Start()
    {
        lock (_gate)
        {
            if (_stopped || _started) throw new InvalidOperationException("private listener phase");
            try
            {
                if (!_server.Start()) throw new IOException("private Server.Start returned false");
                _started = true;
            }
            catch { _stopped = true; Frontend.Stop(); _server.Stop(); throw; }
        }
    }
    public void Stop()
    {
        lock (_gate)
        {
            if (_stopped) return;
            _stopped = true; Frontend.Stop();
            if (_started) _server.Stop();
        }
    }
    public void Dispose() { Stop(); _server.Dispose(); }
}
