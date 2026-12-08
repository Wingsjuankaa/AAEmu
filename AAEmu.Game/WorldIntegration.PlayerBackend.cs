using AAEmu.Game.Core.Network.Connections;
using AAEmu.Game.Models.Game.Char;

namespace AAEmu.Game;

public static partial class WorldIntegration
{
    /// <summary>
    /// Optional exact connection/Character preparation before native Zone routing.
    /// Null means Native. A selected but unavailable backend must reject, never
    /// return null to fall through to a Native owner of the same runtime scope.
    /// Preparation does not publish an actor or claim gameplay readiness.
    /// </summary>
    public static Func<GameConnection, Character, IGameCharacterBackendSession> PreparePlayerBackendSession { get; set; }
}
