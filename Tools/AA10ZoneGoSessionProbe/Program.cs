using System.Net;
using AAEmu.Commons.Network.Core;

var server = new ProbeServer();
var first = new Session(server);
server.Connect(first);
var snapshot = server.GetSessions();
snapshot.Clear();
Require(server.GetSessions().SetEquals([first]), "Returned set exposed the live registry");

var second = new Session(server);
server.Connect(second);
var filtered = server.GetSessions(_ => true);
server.Disconnect(first);
Require(filtered.ToHashSet().SetEquals([first, second]), "Filtered enumeration was not a stable snapshot");
Require(server.GetSession(s => ReferenceEquals(s, second)) == second, "Single lookup lost the live peer");

// A caller predicate is allowed to wait for another thread to close a peer.
// Holding the registry lock while calling it would deadlock this bounded test.
server.GetSession(s =>
{
    var close = Task.Run(() => server.Disconnect(s));
    Require(close.Wait(TimeSpan.FromSeconds(2)), "Predicate executed under the mutation lock");
    return true;
});
Require(server.GetSessions().Count == 0, "Predicate close left a peer");

const int writers = 16, perWriter = 256, cycles = 8;
for (var cycle = 0; cycle < cycles; cycle++)
{
    var peers = Enumerable.Range(0, writers * perWriter).Select(_ => new Session(server)).ToArray();
    using var stop = new CancellationTokenSource();
    var reader = Task.Run(() =>
    {
        while (!stop.IsCancellationRequested)
        {
            foreach (var s in server.GetSessions()) Require(s.Server == server, "Foreign peer in snapshot");
            foreach (var s in server.GetSessions(_ => true)) Require(s.Server == server, "Foreign filtered peer");
            server.GetSession(s => s.Id == Guid.Empty);
        }
    });
    try
    {
        Parallel.For(0, writers, new ParallelOptions { MaxDegreeOfParallelism = writers }, writer =>
        {
            var start = writer * perWriter;
            for (var i = start; i < start + perWriter; i++) server.Connect(peers[i]);
        });
        Require(server.GetSessions().SetEquals(peers), "Concurrent connects lost a peer");
        Parallel.For(0, peers.Length, new ParallelOptions { MaxDegreeOfParallelism = writers }, i => server.Disconnect(peers[i]));
        Require(server.GetSessions().Count == 0, "Concurrent disconnects left peers");
    }
    finally
    {
        stop.Cancel();
        Require(reader.Wait(TimeSpan.FromSeconds(5)), "Concurrent reader did not stop");
    }
}
Console.WriteLine($"Production session registry: {cycles * writers * perWriter} concurrent connects/disconnects; stable snapshots, detached sets and reentrant predicates passed. Transport/logging stubbed; no services started.");

static void Require(bool condition, string message)
{
    if (!condition) throw new InvalidOperationException(message);
}

sealed class ProbeServer() : Server(IPAddress.Loopback, 1234, null!)
{
    public void Connect(Session peer) => OnConnected(peer);
    public void Disconnect(Session peer) => OnDisconnected(peer);
}
