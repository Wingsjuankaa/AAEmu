using AAEmu.Game.Models.Game.Char;

namespace AAEmu.Game.Core.Network.Connections;

/// <summary>One exact Character's backend membership, owned by its Game connection.</summary>
public interface IGameCharacterBackendSession
{
    Character Character { get; }
    Task Admission { get; }
    void NotifySpawned();
    Task RetireAsync();
    Task DispatchCleanupAsync(Action cleanup);
    void Release();
}
