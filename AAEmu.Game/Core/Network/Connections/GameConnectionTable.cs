using System.Collections.Concurrent;
using AAEmu.Commons.Utils;

namespace AAEmu.Game.Core.Network.Connections;

public class GameConnectionTable : Singleton<GameConnectionTable>
{
    private readonly ConcurrentDictionary<uint, GameConnection> _connections;
    private readonly object _lifecycleGate = new();

    private GameConnectionTable()
    {
        _connections = new ConcurrentDictionary<uint, GameConnection>();
    }

    public void AddConnection(GameConnection con)
    {
        TryAddConnection(con);
    }

    public bool TryAddConnection(GameConnection con)
    {
        ArgumentNullException.ThrowIfNull(con);
        lock (_lifecycleGate) return _connections.TryAdd(con.Id, con);
    }

    public GameConnection GetConnection(uint id)
    {
        _connections.TryGetValue(id, out var con);
        return con;
    }

    public GameConnection RemoveConnection(uint id)
    {
        lock (_lifecycleGate)
        {
            _connections.TryRemove(id, out var con);
            return con;
        }
    }

    /// <summary>Remove transport resources only while this exact connection still owns the key.</summary>
    internal bool CompleteDisconnect(GameConnection exact)
    {
        lock (_lifecycleGate)
        {
            if (!_connections.TryGetValue(exact.Id, out var current) || !ReferenceEquals(current, exact)) return false;
            try { AAEmu.Game.Core.Managers.World.StreamManager.Instance.RemoveToken(exact.Id); }
            finally { ((ICollection<KeyValuePair<uint, GameConnection>>)_connections).Remove(new(exact.Id, exact)); }
            return true;
        }
    }

    public List<GameConnection> GetConnections()
    {
        return [.. _connections.Values];
    }

    public GameConnection GetConnectionByAccount(uint accountId)
    {
        var connectionInfo = _connections.Where(c => c.Value.AccountId == accountId).ToList();
        if (connectionInfo.Count >= 1)
            return connectionInfo[0].Value;
        return null;
    }
}
