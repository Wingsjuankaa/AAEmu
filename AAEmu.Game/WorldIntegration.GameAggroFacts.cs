#nullable enable
namespace AAEmu.Game;

public static partial class WorldIntegration
{
    // Only registration bookkeeping lives here. Never invoke a provider under this gate.
    private static readonly object GameAggroRegistrationGate = new();
    private static int _gameAggroFactsAuthorities;

    internal static void ReserveGameAggroFactsAuthority()
    {
        lock (GameAggroRegistrationGate)
        {
            if (_worldDirectLabRegistration != null)
                throw new InvalidOperationException("World Direct V2 and Game absolute facts are mutually exclusive");
            if (_gameAggroFactsAuthorities == 10000)
                throw new InvalidOperationException("Game aggro facts authority capacity");
            ++_gameAggroFactsAuthorities;
        }
    }

    internal static void ReleaseGameAggroFactsAuthority()
    {
        lock (GameAggroRegistrationGate)
        {
            if (_gameAggroFactsAuthorities <= 0)
                throw new InvalidOperationException("Game aggro facts authority accounting");
            --_gameAggroFactsAuthorities;
        }
    }
}
