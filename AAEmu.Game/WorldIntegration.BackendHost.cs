#nullable enable
using AAEmu.Game.Models.Game.World;

namespace AAEmu.Game;

public static partial class WorldIntegration
{
    public static Action? PrepareWorldBackends { get; set; }
    public static Func<WorldInstance, CancellationToken, Task>? StartWorldBackendsBeforeGameListenersAsync { get; set; }
    public static Func<CancellationToken, Task>? StopWorldBackendsAfterGameSessionsAsync { get; set; }
}
